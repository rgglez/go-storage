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
package tar

import (
	"archive/tar"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/rgglez/go-storage/endpoint"
	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// Service is the tar config.
// It is not usable, only for generate code
type Service struct {
	f Factory

	defaultPairs types.DefaultServicePairs
	features     types.ServiceFeatures

	types.UnimplementedServicer
}

// String implements Servicer.String
func (s *Service) String() string {
	return fmt.Sprintf("Servicer tar")
}

// NewServicer is not usable, only for generate code
func NewServicer(pairs ...types.Pair) (types.Servicer, error) {
	f := Factory{}
	err := f.WithPairs(pairs...)
	if err != nil {
		return nil, err
	}
	return f.NewServicer()
}

// newService is not usable, only for generate code
func (f *Factory) newService() (srv *Service, err error) {
	srv = &Service{defaultPairs: f.serviceDefaults()}
	return
}

// Storage is the example client.
type Storage struct {
	f Factory

	path string
	file *os.File
	r    *tar.Reader

	objects       []*types.Object
	objectsIndex  map[string]uint  // path -> index map.
	objectsOffset map[string]int64 // path -> object offset map.

	defaultPairs DefaultStoragePairs
	features     StorageFeatures

	types.UnimplementedStorager
}

// String implements Storager.String
func (s *Storage) String() string {
	return fmt.Sprintf(
		"Storager tar {Path: %s}", s.path,
	)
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

// A TAR connection contains an absolute archive path and an optional prefix.
func (f *Factory) parseStoragePath(path string) {
	name, dir, found := strings.Cut(path, ".tar/")
	if found {
		f.Name, f.WorkDir = name+".tar", dir
		return
	}
	f.Name = path
}

// Close releases the open archive.
func (s *Storage) Close() error { return s.file.Close() }

func (f *Factory) newStorage() (store types.Storager, err error) {
	defer func() {
		if err != nil {
			err = services.InitError{Op: "new_storager", Type: Type, Err: formatError(err)}
		}
	}()

	location := f.Endpoint
	if location == "" && f.Name != "" {
		location = endpoint.NewFile(f.Name).String()
	}
	ep, err := endpoint.Parse(location)
	if err != nil {
		return
	}
	if ep.Protocol() != endpoint.ProtocolFile {
		return nil, services.PairUnsupportedError{Pair: ps.WithEndpoint(f.Endpoint)}
	}

	file, err := os.Open(ep.File())
	if err != nil {
		return
	}

	s := &Storage{
		defaultPairs: f.storageDefaults(),
		f:            *f,
		features:     f.storageFeatures(),
		path:         location,
		file:         file,
		r:            tar.NewReader(file),

		objectsIndex:  make(map[string]uint),
		objectsOffset: make(map[string]int64),
	}
	err = s.parse()
	if err != nil {
		s.Close()
		return
	}

	return s, nil
}

// formatError converts errors returned by SDK into errors defined in go-storage and go-service-*.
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

func (s *Storage) parse() (err error) {
	defer func() {
		if err != nil {
			err = services.InitError{Op: "parse", Type: Type, Err: formatError(err)}
		}
	}()

	prefix := strings.Trim(s.f.WorkDir, "/")
	if prefix != "" {
		prefix += "/"
	}

	for {
		h, err := s.r.Next()
		if err != nil && err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}

		if !strings.HasPrefix(h.Name, prefix) || h.Name == prefix {
			continue
		}
		o, err := s.formatTarHeader(h)
		if err != nil {
			return err
		}

		o.Path = strings.TrimPrefix(h.Name, prefix)
		index := uint(len(s.objects))
		s.objects = append(s.objects, o)
		s.objectsIndex[o.Path] = index
		s.objectsOffset[o.Path], err = s.file.Seek(0, io.SeekCurrent)
		if err != nil {
			return err
		}
	}
}

func (s *Storage) formatTarHeader(h *tar.Header) (o *types.Object, err error) {
	o = s.newObject(true)
	o.Path = h.Name
	o.ID = h.Name
	o.Mode = types.ModeRead
	if h.FileInfo().IsDir() {
		o.Mode = types.ModeDir
	}
	o.SetLastModified(h.ModTime)

	o.SetContentLength(h.Size)
	return
}

func (s *Storage) newObject(done bool) *types.Object {
	return types.NewObject(s, done)
}

func formatError(err error) error {
	if _, ok := err.(services.InternalError); ok {
		return err
	}

	return fmt.Errorf("%w: %w", services.ErrUnexpected, err)
}
