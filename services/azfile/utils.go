// Copyright The go-storage Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package azfile

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/Azure/azure-storage-file-go/azfile"

	"github.com/rgglez/go-storage/credential"
	"github.com/rgglez/go-storage/endpoint"
	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// Service is the azfile config.
type Service struct {
	client azfile.ServiceURL
	f      Factory

	defaultPairs types.DefaultServicePairs
	features     types.ServiceFeatures

	types.UnimplementedServicer
}

// String implements Servicer.String
func (s *Service) String() string {
	return fmt.Sprintf("Servicer azfile")
}

// Storage is the azfile client.
type Storage struct {
	f      Factory
	client azfile.DirectoryURL
	root   azfile.DirectoryURL

	workDir string

	defaultPairs types.DefaultStoragePairs
	features     types.StorageFeatures

	types.UnimplementedStorager
}

// String implements Storager.String
func (s *Storage) String() string {
	return fmt.Sprintf("Storager azfile {WorkDir: %s}", s.workDir)
}

// NewServicer creates a service client.
func NewServicer(pairs ...types.Pair) (types.Servicer, error) {
	f := Factory{}
	err := f.WithPairs(pairs...)
	if err != nil {
		return nil, err
	}
	return f.NewServicer()
}

// NewStorager will create Storager only.
func NewStorager(pairs ...types.Pair) (types.Storager, error) {
	f := Factory{}
	err := f.WithPairs(pairs...)
	if err != nil {
		return nil, err
	}
	return f.newStorage()
}

func (f *Factory) newService() (types.Servicer, error) {
	srv, err := f.serviceClient()
	if err != nil {
		return nil, services.InitError{Op: "new_servicer", Type: Type, Err: formatError(err)}
	}
	return srv, nil
}

func (f *Factory) serviceClient() (*Service, error) {
	ep, err := endpoint.Parse(f.Endpoint)
	if err != nil {
		return nil, err
	}

	var uri string
	switch ep.Protocol() {
	case endpoint.ProtocolHTTP:
		uri, _, _ = ep.HTTP()
	case endpoint.ProtocolHTTPS:
		uri, _, _ = ep.HTTPS()
	default:
		return nil, services.PairUnsupportedError{Pair: ps.WithEndpoint(f.Endpoint)}
	}

	primaryURL, err := url.Parse(uri)
	if err != nil {
		return nil, err
	}

	cred, err := credential.Parse(f.Credential)
	if err != nil {
		return nil, err
	}
	if cred.Protocol() != credential.ProtocolHmac {
		return nil, services.PairUnsupportedError{Pair: ps.WithCredential("")}
	}

	credValue, err := azfile.NewSharedKeyCredential(cred.Hmac())
	if err != nil {
		return nil, err
	}

	p := azfile.NewPipeline(credValue, azfile.PipelineOptions{
		Retry: azfile.RetryOptions{},
	})

	serviceURL := azfile.NewServiceURL(*primaryURL, p)

	return &Service{f: *f, client: serviceURL, defaultPairs: f.serviceDefaults(), features: f.serviceFeatures()}, nil
}

func (s *Service) storageFor(name string) *Storage {
	f := s.f
	f.Name = name
	root := s.client.NewShareURL(name).NewRootDirectoryURL()
	st := &Storage{f: f, defaultPairs: f.storageDefaults(), features: f.storageFeatures(), root: root, client: root, workDir: "/"}
	if dir := strings.Trim(f.WorkDir, "/"); dir != "" {
		st.workDir = "/" + dir + "/"
		st.client = root.NewDirectoryURL(dir)
	}
	return st
}

func (f *Factory) newStorage() (types.Storager, error) {
	srv, err := f.serviceClient()
	if err == nil {
		err = checkShare(context.Background(), f.Name)
	}
	if err == nil {
		st := srv.storageFor(f.Name)
		if err = st.mkDirs(context.Background(), "."); err == nil {
			return st, nil
		}
	}
	return nil, services.InitError{Op: "new_storager", Type: Type, Err: formatError(err)}
}

func (s *Service) formatError(op string, err error, name string) error {
	if err == nil {
		return nil
	}
	return services.ServiceError{Op: op, Servicer: s, Name: name, Err: formatError(err)}
}

func (s *Storage) formatError(op string, err error, path ...string) error {
	if err == nil {
		return nil
	}

	return services.StorageError{
		Op:       op,
		Err:      formatError(err),
		Storager: s,
		Path:     path,
	}
}

// formatError converts errors returned by SDK into errors defined in go-storage and go-service-*.
func formatError(err error) error {
	var internal services.InternalError
	if errors.As(err, &internal) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var e azfile.StorageError
	if errors.As(err, &e) && e.Response() != nil {
		switch e.Response().StatusCode {
		case 404:
			return fmt.Errorf("%w: %w", services.ErrObjectNotExist, err)
		case 401, 403:
			return fmt.Errorf("%w: %w", services.ErrPermissionDenied, err)
		}
	}
	return fmt.Errorf("%w: %w", services.ErrUnexpected, err)
}

// getAbsPath will calculate object storage's abs path
func (s *Storage) getAbsPath(path string) string {
	if strings.HasPrefix(path, s.workDir) {
		return strings.TrimPrefix(path, "/")
	}

	prefix := strings.TrimPrefix(s.workDir, "/")
	return prefix + path
}

// getRelPath will get object storage's rel path.
func (s *Storage) getRelPath(path string) string {
	prefix := strings.TrimPrefix(s.workDir, "/")
	return strings.TrimPrefix(path, prefix)
}

// getRelativePath will get relative path(fileName or directoryName) based on workDir for DirectoryURL or FileURL.
func (s *Storage) getRelativePath(path string) string {
	relativePath := path
	if strings.HasPrefix(path, s.workDir) {
		relativePath = strings.TrimPrefix(path, s.workDir)
		return strings.TrimPrefix(relativePath, "/")
	}

	return relativePath
}

func (s *Storage) mkDirs(ctx context.Context, path string) (err error) {
	if path == "." {
		path = ""
	}
	path = strings.Trim(s.workDir+path, "/")
	if path == "" {
		return nil
	}

	subDirs := strings.Split(path, "/")
	i := len(subDirs)
	existedDir := ""
	for i > 0 {
		existedDir = strings.Join(subDirs[0:i], "/")
		_, err = s.root.NewDirectoryURL(existedDir).GetProperties(ctx)
		if err == nil {
			// dir already exists
			break
		} else if !checkError(err, fileNotFound) {
			// Something error other then file not found, return directly.
			return err
		} else {
			// dir does not exist
			i--
			existedDir = ""
		}
	}

	currentDir := existedDir
	for _, v := range subDirs[i:] {
		if currentDir == "" {
			currentDir = v
		} else {
			currentDir += "/" + v
		}

		_, err = s.root.NewDirectoryURL(currentDir).Create(ctx, azfile.Metadata{}, azfile.SMBProperties{})
		if err != nil {
			var e azfile.StorageError
			if !errors.As(err, &e) || azfile.StorageErrorCodeType(e.ServiceCode()) != azfile.StorageErrorCodeResourceAlreadyExists {
				return err
			}
			if _, err = s.root.NewDirectoryURL(currentDir).GetProperties(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Storage) newObject(done bool) *types.Object {
	return types.NewObject(s, done)
}

func (s *Storage) formatFileObject(v azfile.FileItem) (o *types.Object, err error) {
	o = s.newObject(true)
	o.ID = v.Name
	o.Mode |= types.ModeRead

	if v.Properties != nil && v.Properties.ContentLength != 0 {
		o.SetContentLength(v.Properties.ContentLength)
	}

	return
}

func (s *Storage) formatDirObject(v azfile.DirectoryItem) (o *types.Object, err error) {
	o = s.newObject(true)
	o.ID = v.Name
	o.Mode |= types.ModeDir

	return
}

const (
	// File not found error.
	fileNotFound = 404
)

func checkError(err error, expect int) bool {
	e, ok := err.(azfile.StorageError)
	if !ok {
		return false
	}

	return e.Response().StatusCode == expect
}
