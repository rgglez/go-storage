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
package dropbox

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox"
	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox/auth"
	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox/files"

	"github.com/rgglez/go-storage/credential"
	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	typ "github.com/rgglez/go-storage/v5/types"
)

// Service is the dropbox config.
// It is not usable, only for generate code
type Service struct {
	f Factory

	defaultPairs typ.DefaultServicePairs
	features     typ.ServiceFeatures

	typ.UnimplementedServicer
}

// String implements Servicer.String
func (s *Service) String() string {
	return fmt.Sprintf("Servicer azfile")
}

// NewServicer is not usable, only for generate code
func NewServicer(pairs ...typ.Pair) (typ.Servicer, error) {
	f := Factory{}
	err := f.WithPairs(pairs...)
	if err != nil {
		return nil, err
	}
	return f.NewServicer()
}

// newService is not usable, only for generate code
func (f *Factory) newService() (srv *Service, err error) {
	srv = &Service{
		defaultPairs: f.serviceDefaults(),
		f:            *f,
		features:     f.serviceFeatures(),
	}
	return
}

// Storage is the dropbox client.
type Storage struct {
	f Factory

	config dropbox.Config

	workDir string

	defaultPairs DefaultStoragePairs
	features     StorageFeatures

	typ.UnimplementedStorager
}

// String implements Storager.String
func (s *Storage) String() string {
	return fmt.Sprintf(
		"Storager dropbox {WorkDir: %s}",
		s.workDir,
	)
}

// NewStorager will create Storager only.
func NewStorager(pairs ...typ.Pair) (typ.Storager, error) {
	f := Factory{}
	err := f.WithPairs(pairs...)
	if err != nil {
		return nil, err
	}
	return f.newStorage()
}

// New will create a new client.
func (f *Factory) newStorage() (store *Storage, err error) {
	defer func() {
		if err != nil {
			err = services.InitError{Op: "new_storager", Type: Type, Err: formatError(err)}
		}
	}()

	var cfg dropbox.Config

	cred, err := credential.Parse(f.Credential)
	if err != nil {
		return nil, err
	}

	switch cred.Protocol() {
	case credential.ProtocolAPIKey:
		cfg.Token = cred.APIKey()
	default:
		return nil, services.PairUnsupportedError{Pair: ps.WithCredential(f.Credential)}
	}

	cfg.Client = dropbox.NewContext(cfg).Client
	store = &Storage{
		defaultPairs: f.storageDefaults(),
		f:            *f,
		features:     f.storageFeatures(),
		config:       cfg,

		workDir: "/",
	}

	if f.WorkDir != "" {
		store.workDir = f.WorkDir
	}
	return
}

// The SDK constructs requests without a context. Bind each operation to its
// own client while sharing the authenticated transport and connection pool.
type contextTransport struct {
	ctx  context.Context
	base http.RoundTripper
}

func (t contextTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return t.base.RoundTrip(req.WithContext(t.ctx))
}

func (s *Storage) client(ctx context.Context) files.Client {
	cfg := s.config
	cfg.Client = &http.Client{Transport: contextTransport{ctx, cfg.Client.Transport}}
	return files.New(cfg)
}

func formatError(err error) error {
	var internal services.InternalError
	if errors.As(err, &internal) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	switch e := err.(type) {
	case files.GetMetadataAPIError, files.DownloadAPIError:
		if strings.HasPrefix(e.Error(), "path/not_found") {
			return fmt.Errorf("%w: %w", services.ErrObjectNotExist, err)
		}
	case files.CopyV2APIError, files.MoveV2APIError:
		if strings.HasPrefix(e.Error(), "from_lookup/not_found") {
			return fmt.Errorf("%w: %w", services.ErrObjectNotExist, err)
		}
	case auth.AccessAPIError:
		return fmt.Errorf("%w: %w", services.ErrPermissionDenied, err)
	}
	return fmt.Errorf("%w: %w", services.ErrUnexpected, err)
}

func checkError(err error, codes ...string) bool {
	var s strings.Builder
	for _, code := range codes {
		s.WriteString(code)
		s.WriteString("/")
	}
	return strings.Contains(err.Error(), s.String())
}

func (s *Storage) getAbsPath(path string) string {
	if strings.HasPrefix(path, "/") {
		return path
	}
	if path == "" {
		return s.workDir
	}
	return strings.TrimRight(s.workDir, "/") + "/" + path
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

// getRelPath will get object storage's rel path.
func (s *Storage) getRelPath(path string) string {
	prefix := strings.TrimRight(s.workDir, "/") + "/"
	return strings.TrimPrefix(path, prefix)
}

func (s *Storage) newObject(done bool) *typ.Object {
	return typ.NewObject(s, done)
}

func (s *Storage) formatFolderObject(path string, v *files.FolderMetadata) (o *typ.Object) {
	o = s.newObject(true)
	o.ID = v.Id
	o.Path = s.getRelPath(path)
	o.Mode |= typ.ModeDir

	return o
}

func (s *Storage) formatFileObject(path string, v *files.FileMetadata) (o *typ.Object) {
	o = s.newObject(true)
	o.ID = v.Id
	o.Path = s.getRelPath(path) + v.Metadata.Name
	o.Mode |= typ.ModeRead

	o.SetContentLength(int64(v.Size))
	o.SetLastModified(v.ServerModified)
	o.SetEtag(v.ContentHash)

	return o
}

const (
	// WriteSizeMaximum is the maximum size for write operation, 150MB.
	// ref: https://www.dropbox.com/developers/documentation/http/documentation#files-upload
	writeSizeMaximum = 150 * 1024 * 1024
	// AppendTotalSizeMaximum is the max append total size in append operation, 350GB.
	// ref: https://www.dropbox.com/developers/documentation/http/documentation#files-upload_session-append
	appendTotalSizeMaximum = 350 * 1024 * 1024 * 1024
)
