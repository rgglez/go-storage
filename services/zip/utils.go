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
package zip

import (
	archive "archive/zip"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// Service is present for the generated API. ZIP has no service operations.
type Service struct {
	features types.ServiceFeatures
	types.UnimplementedServicer
}

func (s *Service) String() string { return "Servicer zip" }

func NewServicer(opts ...types.Pair) (types.Servicer, error) {
	var f Factory
	if err := f.WithPairs(opts...); err != nil {
		return nil, err
	}
	return f.NewServicer()
}

// Storage holds the central directory and a read-only handle to one archive.
type Storage struct {
	name, prefix string
	archive      *archive.ReadCloser
	entries      map[string]*archive.File // A nil value denotes an inferred directory.
	names        []string                 // Explicit members in archive order.
	closed       atomic.Bool
	closeOnce    sync.Once
	closeErr     error

	defaultPairs types.DefaultStoragePairs
	features     types.StorageFeatures
	types.UnimplementedStorager
}

func (s *Storage) String() string {
	return fmt.Sprintf("Storager zip {Name: %s, WorkDir: /%s}", s.name, s.prefix)
}

// Close releases the archive. It is safe to call more than once.
func (s *Storage) Close() error {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		s.closeErr = s.archive.Close()
	})
	return s.closeErr
}

// NewStorager opens a local ZIP file. The caller owns the returned handle.
func NewStorager(opts ...types.Pair) (types.Storager, error) {
	var f Factory
	if err := f.WithPairs(opts...); err != nil {
		return nil, err
	}
	return f.NewStorager()
}

func (f *Factory) parseStoragePath(path string) {
	f.Name = path
	f.WorkDir = ""
	// Match only the extension. Unicode case conversion can change byte offsets.
	for i := 4; i < len(path); i++ {
		if path[i] == '/' && strings.EqualFold(path[i-4:i], ".zip") {
			f.Name, f.WorkDir = path[:i], path[i+1:]
			break
		}
	}
}

func (f *Factory) newStorage() (store types.Storager, err error) {
	defer func() {
		if err != nil {
			err = services.InitError{Op: "new_storager", Type: Type, Err: err}
		}
	}()
	name := f.Name
	if f.Endpoint != "" {
		var ok bool
		name, ok = strings.CutPrefix(f.Endpoint, "file:")
		if !ok {
			return nil, services.ErrCapabilityInsufficient
		}
		name = strings.TrimPrefix(name, "//")
	}
	if name == "" {
		return nil, services.ErrRestrictionDissatisfied
	}
	prefix := strings.Trim(f.WorkDir, "/")
	if prefix != "" {
		if !validPath(prefix) {
			return nil, services.ErrRestrictionDissatisfied
		}
		prefix += "/"
	}
	r, err := archive.OpenReader(name)
	if err != nil {
		// OpenReader can return a non-nil reader together with ErrInsecurePath.
		if r != nil {
			err = errors.Join(err, r.Close())
		}
		return nil, err
	}
	s := &Storage{
		name:         name,
		prefix:       prefix,
		archive:      r,
		entries:      make(map[string]*archive.File),
		features:     f.storageFeatures(),
		defaultPairs: f.storageDefaults(),
	}
	if err := s.index(); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

func validPath(name string) bool {
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\\x00") {
		return false
	}
	// Any component can become the first one when a work directory is selected.
	for part := range strings.SplitSeq(name, "/") {
		if len(part) >= 2 && part[1] == ':' && ('A' <= part[0] && part[0] <= 'Z' || 'a' <= part[0] && part[0] <= 'z') {
			return false
		}
	}
	return true
}

func (s *Storage) index() error {
	for _, f := range s.archive.File {
		name := f.Name
		if !validPath(strings.TrimSuffix(name, "/")) {
			return fmt.Errorf("%w: %q", archive.ErrInsecurePath, name)
		}
		mode := f.Mode()
		if mode.IsDir() && !strings.HasSuffix(name, "/") {
			name += "/"
		}
		rel, ok := strings.CutPrefix(name, s.prefix)
		if !ok || rel == "" {
			continue
		}
		if f.UncompressedSize64 > math.MaxInt64 || f.CompressedSize64 > math.MaxInt64 {
			return archive.ErrFormat
		}
		// A trailing slash adds ModeDir even on a symbolic link.
		if f.Flags&1 != 0 || !mode.IsRegular() && mode.Type() != fs.ModeDir {
			return fmt.Errorf("%w: %q", services.ErrCapabilityInsufficient, name)
		}
		if s.entries[rel] != nil {
			return fmt.Errorf("%w: duplicate ZIP member %q", archive.ErrFormat, name)
		}
		s.entries[rel] = f
		s.names = append(s.names, rel)
		// ZIP writers can omit parent entries. Infer them for Stat and directory
		// listings, keeping prefix listings faithful to the central directory.
		for dir := strings.TrimSuffix(rel, "/"); ; {
			i := strings.LastIndexByte(dir, '/')
			if i < 0 {
				break
			}
			if _, exists := s.entries[dir[:i+1]]; exists {
				break
			}
			s.entries[dir[:i+1]] = nil
			dir = dir[:i]
		}
	}
	return nil
}

func (s *Storage) formatError(op string, err error, path ...string) error {
	if err == nil {
		return nil
	}
	return services.StorageError{Op: op, Err: err, Storager: s, Path: path}
}
