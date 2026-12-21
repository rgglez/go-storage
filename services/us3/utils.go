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
package us3

import (
	"errors"
	"fmt"
	"strings"

	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// Service manages buckets in a region. All handles share the same signer.
type Service struct {
	f            Factory
	client       *client
	defaultPairs types.DefaultServicePairs
	features     types.ServiceFeatures
	types.UnimplementedServicer
}

func (s *Service) String() string { return "Servicer us3" }

type Storage struct {
	client         *client
	bucket, prefix string
	defaultPairs   types.DefaultStoragePairs
	features       types.StorageFeatures
	types.UnimplementedStorager
}

func (s *Storage) String() string {
	return fmt.Sprintf("Storager us3 {Name: %s, WorkDir: /%s}", s.bucket, s.prefix)
}

// NewServicer opens the US3 bucket management API for a regional endpoint.
func NewServicer(opts ...types.Pair) (types.Servicer, error) {
	var f Factory
	if err := f.WithPairs(opts...); err != nil {
		return nil, err
	}
	return f.NewServicer()
}

// NewStorager opens a bucket handle without contacting US3.
func NewStorager(opts ...types.Pair) (types.Storager, error) {
	var f Factory
	if err := f.WithPairs(opts...); err != nil {
		return nil, err
	}
	return f.NewStorager()
}

// New opens both handles from the same configuration without network I/O.
func New(opts ...types.Pair) (types.Servicer, types.Storager, error) {
	var f Factory
	if err := f.WithPairs(opts...); err != nil {
		return nil, nil, err
	}
	st, err := f.newStorage()
	if err != nil {
		return nil, nil, err
	}
	return f.serviceFor(st.(*Storage).client), st, nil
}

func (f *Factory) newService() (types.Servicer, error) {
	c, err := newClient(f)
	if err != nil {
		return nil, services.InitError{Op: "new_servicer", Type: Type, Err: err}
	}
	return f.serviceFor(c), nil
}

func (f *Factory) serviceFor(c *client) *Service {
	return &Service{client: c, f: *f, defaultPairs: f.serviceDefaults(), features: f.serviceFeatures()}
}

func (f *Factory) newStorage() (types.Storager, error) {
	if !bucketName.MatchString(f.Name) {
		return nil, services.InitError{Op: "new_storager", Type: Type, Err: services.ErrRestrictionDissatisfied}
	}
	c, err := newClient(f)
	if err != nil {
		return nil, services.InitError{Op: "new_storager", Type: Type, Err: err}
	}
	return f.storageFor(c, f.Name), nil
}

func (f *Factory) storageFor(c *client, name string) *Storage {
	dir := strings.Trim(f.WorkDir, "/")
	if dir != "" {
		dir += "/"
	}
	return &Storage{
		client: c, bucket: name, prefix: dir,
		features: f.storageFeatures(), defaultPairs: f.storageDefaults(),
	}
}

func (s *Storage) key(path string) string {
	if strings.HasPrefix(path, "/") {
		return path[1:]
	}
	return s.prefix + path
}

func (s *Storage) relative(key string) string {
	// A leading slash denotes a bucket-relative path. Preserve doubled
	// separators in keys by returning an absolute path in that case.
	if rel, ok := strings.CutPrefix(key, s.prefix); ok && !strings.HasPrefix(rel, "/") {
		return rel
	}
	return "/" + key
}

func (s *Storage) formatError(op string, err error, path ...string) error {
	if err == nil {
		return nil
	}
	return services.StorageError{Op: op, Err: objectError(err), Storager: s, Path: path}
}

func (s *Service) formatError(op string, err error, name string) error {
	if err == nil {
		return nil
	}
	return services.ServiceError{Op: op, Err: err, Servicer: s, Name: name}
}

func ignoreMissing(err error) error {
	if errors.Is(err, services.ErrObjectNotExist) {
		return nil
	}
	return err
}
