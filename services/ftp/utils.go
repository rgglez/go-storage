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
package ftp

import (
	"fmt"
	"net/textproto"
	"path/filepath"
	"strings"
	"time"

	"github.com/jlaffaye/ftp"
	mime "github.com/qingstor/go-mime"

	credential "github.com/rgglez/go-storage/credential"
	endpoint "github.com/rgglez/go-storage/endpoint"
	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// Service is the ftp service (not used, but required by the generated code).
type Service struct {
	defaultPairs DefaultServicePairs
	features     ServiceFeatures

	types.UnimplementedServicer
}

// String implements Servicer.String
func (s *Service) String() string {
	return "Servicer ftp"
}

// Storage is the ftp client.
type Storage struct {
	connection *ftp.ServerConn
	user       string
	password   string
	url        string
	workDir    string

	defaultPairs DefaultStoragePairs
	features     StorageFeatures

	types.UnimplementedStorager
}

// String implements Storager.String
func (s *Storage) String() string {
	return fmt.Sprintf("Storager ftp {URL: %s, User: %s, WorkDir: %s}", s.url, s.user, s.workDir)
}

// NewStorager will create Storager only.
func NewStorager(pairs ...types.Pair) (types.Storager, error) {
	f := Factory{}
	err := f.WithPairs(pairs...)
	if err != nil {
		return nil, err
	}
	return f.NewStorager()
}

func (f *Factory) newService() (srv *Service, err error) {
	srv = &Service{defaultPairs: f.serviceDefaults()}
	return
}

func (f *Factory) newStorage() (store *Storage, err error) {
	defer func() {
		if err != nil {
			err = services.InitError{Op: "new_storager", Type: Type, Err: formatError(err), Pairs: nil}
		}
	}()

	store = &Storage{
		defaultPairs: f.storageDefaults(),
		features:     f.storageFeatures(),
		connection:   nil,
		user:         "anonymous",
		password:     "anonymous",
		url:          "localhost:21",
		workDir:      "/",
	}

	if f.Endpoint != "" {
		ep, err := endpoint.Parse(f.Endpoint)
		if err != nil {
			return nil, err
		}
		var host string
		var port int
		switch ep.Protocol() {
		case endpoint.ProtocolTCP:
			_, host, port = ep.TCP()
		default:
			return nil, services.PairUnsupportedError{Pair: ps.WithEndpoint(f.Endpoint)}
		}
		url := fmt.Sprintf("%s:%d", host, port)
		store.url = url
	}

	if f.WorkDir != "" {
		store.workDir = filepath.ToSlash(f.WorkDir)
	}

	if f.Credential != "" {
		cp, err := credential.Parse(f.Credential)
		if err != nil {
			return nil, err
		}
		switch cp.Protocol() {
		case credential.ProtocolBasic:
			user, pass := cp.Basic()
			store.password = pass
			store.user = user
		default:
			return nil, services.PairUnsupportedError{Pair: ps.WithCredential(f.Credential)}
		}
	}

	err = store.connect()
	if err != nil {
		return nil, err
	}
	return
}

func (s *Storage) connect() error {
	c, err := ftp.Dial(s.url, ftp.DialWithTimeout(5*time.Second))
	if err != nil {
		return err
	}

	err = c.Login(s.user, s.password)
	if err != nil {
		return err
	}

	err = c.ChangeDir(s.workDir)
	if err != nil {
		return err
	}

	s.connection = c
	return nil
}

// LIST on a directory returns its children. Look in its parent to stat
// the directory itself, even when it is empty.
func (s *Storage) lookup(rp string) (*ftp.Entry, error) {
	rp = filepath.Clean(rp)
	entries, err := s.connection.List(filepath.Dir(rp))
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.Name == filepath.Base(rp) {
			return entry, nil
		}
	}
	return nil, services.ErrObjectNotExist
}

func (s *Storage) makeDir(rp string) error {
	rp = filepath.Clean(rp)
	parent := filepath.Dir(rp)
	if rp == filepath.Clean(s.workDir) || rp == parent {
		return nil
	}
	if err := s.makeDir(parent); err != nil {
		return err
	}
	if err := s.connection.MakeDir(rp); err != nil {
		entry, lookupErr := s.lookup(rp)
		if lookupErr != nil {
			return err
		}
		if entry.Type != ftp.EntryTypeFolder {
			return services.ErrObjectModeInvalid
		}
	}
	return nil
}

// getAbsPath will calculate object storage's abs path(include workDir).
func (s *Storage) getAbsPath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	absPath := filepath.Join(s.workDir, path)

	// Join will clean the trailing "/", we need to append it back.
	if strings.HasSuffix(path, string(filepath.Separator)) {
		absPath += string(filepath.Separator)
	}
	return absPath
}

// getRelPath will get object storage's rel path(exclude workDir).
func (s *Storage) getRelPath(path string) string {
	prefix := strings.TrimSuffix(s.workDir, "/") + "/"
	return strings.TrimPrefix(path, prefix)
}

func (s *Storage) getNameList(path string) (namelist []string, err error) {
	namelist, err = s.connection.NameList(s.getAbsPath(path))
	if err != nil {
		return nil, err
	}
	return
}

func (s *Storage) newObject(done bool) *types.Object {
	return types.NewObject(s, done)
}

func (s *Storage) mapMode(fet ftp.EntryType) types.ObjectMode {
	switch fet {
	case ftp.EntryTypeFile:
		return types.ModeRead
	case ftp.EntryTypeFolder:
		return types.ModeDir
	case ftp.EntryTypeLink:
		return types.ModeLink
	}
	return types.ModeRead
}

func (s *Storage) formatFileObject(fe *ftp.Entry, parent string) (obj *types.Object, err error) {
	path := filepath.Join(parent, fe.Name)
	obj = types.NewObject(s, false)
	obj.SetID(path)
	obj.SetMode(s.mapMode(fe.Type))
	obj.SetPath(s.getRelPath(path))
	if fe.Type == ftp.EntryTypeFile {
		obj.SetContentLength(int64(fe.Size))
		obj.SetContentType(mime.DetectFilePath(path))
	}
	obj.SetLastModified(fe.Time)
	return
}

func formatError(err error) error {
	if _, ok := err.(services.InternalError); ok {
		return err
	}
	switch errX := err.(type) {
	case *textproto.Error:
		switch errX.Code {
		case ftp.StatusInvalidCredentials,
			ftp.StatusLoginNeedAccount,
			ftp.StatusStorNeedAccount:
			return fmt.Errorf("%w, %v", services.ErrPermissionDenied, err)
		case ftp.StatusFileUnavailable,
			ftp.StatusFileActionIgnored:
			return fmt.Errorf("%w, %v", services.ErrObjectNotExist, err)
		default:
			return fmt.Errorf("%w, %v", services.ErrServiceInternal, err)
		}
	}
	return fmt.Errorf("%w, %v", services.ErrUnexpected, err)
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
