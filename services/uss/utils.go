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
package uss

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/upyun/go-sdk/v3/upyun"

	"github.com/rgglez/go-storage/credential"
	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	typ "github.com/rgglez/go-storage/v5/types"
)

// Service is the uss config.
// It is not usable, only for generate code
type Service struct {
	f Factory

	defaultPairs typ.DefaultServicePairs
	features     typ.ServiceFeatures

	typ.UnimplementedServicer
}

// String implements Servicer.String
func (s *Service) String() string {
	return fmt.Sprintf("Servicer uss")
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

// Storage is the uss service.
type Storage struct {
	f Factory

	bucket    *upyun.UpYun
	transport http.RoundTripper

	name    string
	workDir string

	defaultPairs DefaultStoragePairs
	features     StorageFeatures

	typ.UnimplementedStorager
	typ.UnimplementedDirer
}

// String implements Storager.String
func (s *Storage) String() string {
	return fmt.Sprintf("Storager uss {Name: %s, WorkDir: %s}",
		s.name, s.workDir)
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

func (f *Factory) newStorage() (store *Storage, err error) {
	defer func() {
		if err != nil {
			err = services.InitError{Op: "new_storager", Type: Type, Err: formatError(err)}
		}
	}()

	store = &Storage{
		defaultPairs: f.storageDefaults(),
		f:            *f,
		features:     f.storageFeatures(),
	}

	cp, err := credential.Parse(f.Credential)
	if err != nil {
		return nil, err
	}
	if cp.Protocol() != credential.ProtocolHmac {
		return nil, services.PairUnsupportedError{Pair: ps.WithCredential(f.Credential)}
	}

	operator, password := cp.Hmac()
	cfg := &upyun.UpYunConfig{
		Bucket:   f.Name,
		Operator: operator,
		Password: password,
	}
	store.bucket = upyun.NewUpYun(cfg)
	store.transport = http.DefaultTransport
	store.name = f.Name
	store.workDir = "/"

	if f.WorkDir != "" {
		store.workDir = f.WorkDir
	}
	return
}

// The SDK creates requests without a context. Give each operation its own
// client and reuse the underlying transport across concurrent operations.
type contextTransport struct {
	ctx  context.Context
	base http.RoundTripper
}

func (t contextTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := t.ctx.Err(); err != nil {
		return nil, err
	}
	return t.base.RoundTrip(r.WithContext(t.ctx))
}

func (s *Storage) withContext(ctx context.Context) *upyun.UpYun {
	bucket := *s.bucket
	bucket.SetHTTPClient(&http.Client{Transport: contextTransport{ctx, s.transport}})
	return &bucket
}

// ref: https://help.upyun.com/knowledge-base/errno/
func formatError(err error) error {
	var internal services.InternalError
	if errors.As(err, &internal) {
		return err
	}

	if ae, ok := err.(*upyun.Error); ok {
		switch ae.Code {
		case responseCodeFileOrDirectoryNotFound, responseCodeNotFoundMarkAsDeleted, responseCodeNotFoundBlockDeleted:
			// responseCodeFileOrDirectoryNotFound: 40400001, file or directory not found
			// responseCodeNotFoundMarkAsDeleted:   40401004, not found, mark as deleted
			// responseCodeNotFoundBlockDeleted:    40401005: not found, block deleted
			return fmt.Errorf("%w: %w", services.ErrObjectNotExist, err)
		case responseCodeUserNeedPermission, responseCodeAccountForbidden, responseCodeHasNoPermissionToDelete:
			// responseCodeUserNeedPermission:      40100017, user need permission
			// responseCodeAccountForbidden:        40100019, account forbidden
			// responseCodeHasNoPermissionToDelete: 40300011, has no permission to delete
			return fmt.Errorf("%w: %w", services.ErrPermissionDenied, err)
		default:
			return fmt.Errorf("%w, %w", services.ErrUnexpected, err)
		}
	}

	return fmt.Errorf("%w, %w", services.ErrUnexpected, err)
}

// getAbsPath will calculate object storage's abs path
func (s *Storage) getAbsPath(path string) string {
	if strings.HasPrefix(path, "/") {
		return strings.TrimPrefix(path, "/")
	}
	return s.prefix() + path
}

func (s *Storage) prefix() string {
	dir := strings.Trim(s.workDir, "/")
	if dir == "" {
		return ""
	}
	return dir + "/"
}

func (s *Storage) getRelPath(path string) string {
	return strings.TrimPrefix(path, s.prefix())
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

func (s *Storage) formatFileObject(v *upyun.FileInfo) (o *typ.Object, err error) {
	o = s.newObject(true)
	o.ID = v.Name
	o.Path = s.getRelPath(v.Name)

	o.SetContentLength(v.Size)
	o.SetLastModified(v.Time)
	// v.Meta means all the k-v in header with key which has prefix `x-upyun-meta-`
	// so we consider it as user's metadata
	// see more details at: https://github.com/upyun/go-sdk/blob/master/upyun/fileinfo.go#L39
	o.SetUserMetadata(v.Meta)

	if v.MD5 != "" {
		o.SetContentMd5(v.MD5)
	}
	if v.ContentType != "" {
		o.SetContentType(v.ContentType)
	}
	if v.IsDir {
		o.Mode |= typ.ModeDir
	} else {
		o.Mode |= typ.ModeRead
	}

	return o, nil
}

func (s *Storage) newObject(stated bool) *typ.Object {
	return typ.NewObject(s, stated)
}

// uss service response error code
//
// ref: http://docs.upyun.com/api/errno/
const (
	// responseCodeFileOrDirectoryNotFound file or directory not found
	responseCodeFileOrDirectoryNotFound = 40400001
	// responseCodeNotFoundMarkAsDeleted not found, mark as deleted
	responseCodeNotFoundMarkAsDeleted = 40401004
	// responseCodeNotFoundBlockDeleted not found, block deleted
	responseCodeNotFoundBlockDeleted = 40401005
	// responseCodeFolderAlreadyExist folder already exists
	responseCodeFolderAlreadyExist = 40600002
	// responseCodeUserNeedPermission user need permission
	responseCodeUserNeedPermission = 40100017
	// responseCodeAccountForbidden account forbidden
	responseCodeAccountForbidden = 40100019
	// responseCodeHasNoPermissionToDelete has no permission to delete
	responseCodeHasNoPermissionToDelete = 40300011
)

func checkErrorCode(err error, code int) bool {
	if ae, ok := err.(*upyun.Error); ok {
		return ae.Code == code
	}

	return false
}
