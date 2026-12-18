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
	"context"
	"io"
	"strings"

	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) create(path string, opt pairStorageCreate) (o *types.Object) {
	panic("not implemented")
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) (err error) {
	panic("not implemented")
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	next := func(ctx context.Context, page *types.ObjectPage) error {
		for _, o := range s.objects {
			if strings.HasPrefix(o.Path, path) {
				page.Data = append(page.Data, o)
			}
		}
		return types.IterateDone
	}
	return types.NewObjectIterator(ctx, next, nil), nil
}

func (s *Storage) metadata(opt pairStorageMetadata) (meta *types.StorageMeta) {
	panic("not implemented")
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	idx, ok := s.objectsIndex[path]
	if !ok {
		return 0, services.ErrObjectNotExist
	}
	if opt.Offset < 0 || opt.Size < 0 {
		return 0, services.ErrRestrictionDissatisfied
	}
	length := s.objects[idx].MustGetContentLength()
	if opt.Offset >= length {
		return 0, nil
	}
	length -= opt.Offset
	if opt.HasSize && opt.Size < length {
		length = opt.Size
	}
	if opt.HasIoCallback {
		w = iowrap.CallbackWriter(w, opt.IoCallback)
	}
	r := io.NewSectionReader(s.file, s.objectsOffset[path]+opt.Offset, length)
	return io.CopyN(w, r, length)
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	idx, ok := s.objectsIndex[path]
	if !ok {
		return nil, services.ErrObjectNotExist
	}

	return s.objects[idx], nil
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	panic("not implemented")
}
