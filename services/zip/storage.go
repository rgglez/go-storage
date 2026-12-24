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
	"context"
	"errors"
	"io"
	"io/fs"
	"strings"

	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) metadata(opt pairStorageMetadata) *types.StorageMeta {
	m := types.NewStorageMeta()
	m.Service, m.Name, m.WorkDir = Type, s.name, "/"+s.prefix
	return m
}

func (s *Storage) check(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.closed.Load() {
		return fs.ErrClosed
	}
	return nil
}

// Return a fresh object so changes by the caller cannot alter the index.
func (s *Storage) object(name string) *types.Object {
	o := types.NewObject(s, true)
	o.Path, o.ID, o.Mode = name, s.prefix+name, types.ModeRead
	if strings.HasSuffix(name, "/") {
		o.Mode = types.ModeDir
	}
	if f := s.entries[name]; f != nil {
		o.SetContentLength(int64(f.UncompressedSize64))
		o.SetLastModified(f.Modified)
	}
	return o
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (*types.Object, error) {
	if err := s.check(ctx); err != nil {
		return nil, err
	}
	name := strings.TrimPrefix(path, "/")
	if opt.ObjectMode.IsDir() && !strings.HasSuffix(name, "/") {
		name += "/"
	}
	if _, ok := s.entries[name]; !ok {
		if _, ok := s.entries[name+"/"]; !ok {
			return nil, services.ErrObjectNotExist
		}
		name += "/"
	}
	return s.object(name), nil
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (*types.ObjectIterator, error) {
	if err := s.check(ctx); err != nil {
		return nil, err
	}
	prefix := strings.TrimPrefix(path, "/")
	var seen map[string]bool
	if opt.HasListMode {
		switch opt.ListMode {
		case types.ListModePrefix:
		case types.ListModeDir:
			if prefix != "" && !strings.HasSuffix(prefix, "/") {
				prefix += "/"
			}
			seen = make(map[string]bool)
		default:
			return nil, services.ListModeInvalidError{Actual: opt.ListMode}
		}
	}
	pos := 0
	return types.NewObjectIterator(ctx, func(ctx context.Context, page *types.ObjectPage) error {
		for pos < len(s.names) {
			if err := s.check(ctx); err != nil {
				return s.formatError("list", err, path)
			}
			name := s.names[pos]
			pos++
			rest, ok := strings.CutPrefix(name, prefix)
			if !ok {
				continue
			}
			if seen != nil {
				if rest == "" {
					continue
				}
				if i := strings.IndexByte(rest, '/'); i >= 0 {
					name = prefix + rest[:i+1]
					if seen[name] {
						continue
					}
					seen[name] = true
				}
			}
			page.Data = append(page.Data, s.object(name))
			if len(page.Data) == 256 {
				return nil
			}
		}
		return types.IterateDone
	}, &types.ObjectPathCursor{After: opt.ContinuationToken}), nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	if err = s.check(ctx); err != nil {
		return 0, err
	}
	if w == nil || opt.Offset < 0 || opt.Size < 0 {
		return 0, services.ErrRestrictionDissatisfied
	}
	name := strings.TrimPrefix(path, "/")
	f, ok := s.entries[name]
	if !ok {
		if _, dir := s.entries[name+"/"]; dir {
			return 0, services.ErrObjectModeInvalid
		}
		return 0, services.ErrObjectNotExist
	}
	if f == nil || f.FileInfo().IsDir() {
		return 0, services.ErrObjectModeInvalid
	}
	length := int64(f.UncompressedSize64)
	if opt.Offset > length || opt.HasSize && opt.Size == 0 {
		return 0, nil
	}
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, rc.Close()) }()
	var r io.Reader = contextReader{ctx, rc}
	if opt.Offset > 0 {
		if _, err = io.CopyN(io.Discard, r, opt.Offset); err != nil {
			return 0, err
		}
	}
	// Read through EOF when the range reaches the end. CopyN or a size
	// limit here would hide the ZIP reader's final checksum error.
	if opt.HasSize && opt.Size < length-opt.Offset {
		r = io.LimitReader(r, opt.Size)
	}
	if opt.IoCallback != nil {
		w = iowrap.CallbackWriter(w, opt.IoCallback)
	}
	return io.Copy(w, r)
}
