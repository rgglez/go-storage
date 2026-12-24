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
package memory

import (
	"bytes"
	"context"
	"io"
	"path"
	"strings"

	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) commitAppend(ctx context.Context, o *types.Object, opt pairStorageCommitAppend) (err error) {
	// WriteAppend updates the stored object directly. Nothing is left to do.
	return
}

func (s *Storage) copy(ctx context.Context, src string, dst string, opt pairStorageCopy) (err error) {
	rs := s.absPath(src)
	rd := s.absPath(dst)

	ro := s.root.getObjectByPath(rs)
	if ro == nil {
		return services.ErrObjectNotExist
	}

	r := s.root.getObjectByPath(rd)
	if r != nil && r.mode.IsDir() {
		return services.ErrObjectModeInvalid
	}

	o := s.root.insertChildByPath(rd)
	if o == nil {
		return services.ErrObjectModeInvalid
	}

	o.length = ro.length
	o.mode = ro.mode

	o.data = make([]byte, ro.length)
	copy(o.data, ro.data)
	return nil
}

func (s *Storage) create(path string, opt pairStorageCreate) (o *types.Object) {
	o = types.NewObject(s, true)
	o.ID = s.absPath(path)
	o.Path = path
	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		o.Mode = types.ModeDir
	}
	return o
}

func (s *Storage) createAppend(ctx context.Context, path string, opt pairStorageCreateAppend) (o *types.Object, err error) {
	child := s.root.insertChildByPath(s.absPath(path))
	if child == nil {
		return nil, services.ErrObjectModeInvalid
	}
	child.mode = types.ModeRead | types.ModeAppend

	o = types.NewObject(s, true)
	o.ID = s.absPath(path)
	o.Path = path
	o.Mode = types.ModeRead | types.ModeAppend
	o.SetAppendOffset(0)

	return o, nil
}

func (s *Storage) createDir(ctx context.Context, path string, opt pairStorageCreateDir) (o *types.Object, err error) {
	if s.root.makeDirAll(strings.Split(s.absPath(path), "/")) == nil {
		return nil, services.ErrObjectModeInvalid
	}

	o = types.NewObject(s, true)
	o.ID = s.absPath(path)
	o.Path = path
	o.Mode |= types.ModeDir
	return o, nil
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) (err error) {
	o := s.root.getObjectByPath(s.absPath(path))
	if o == nil {
		return nil
	}
	o.parent.removeChild(o.name)
	return nil
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	fn := types.NextObjectFunc(func(ctx context.Context, page *types.ObjectPage) error {
		o := s.root.getObjectByPath(s.absPath(path))
		if o == nil {
			// If the object is not exist, we should return IterateDone instead.
			return types.IterateDone
		}
		if !o.mode.IsDir() {
			// If the object mode is not dir, we should return directly.
			return services.ErrObjectModeInvalid
		}

		o.mu.Lock()
		defer o.mu.Unlock()

		for k, v := range o.child {
			xo := types.NewObject(s, true)
			xo.ID = s.absPath(path + "/" + k)
			xo.Path = s.relPath(path + "/" + k)
			xo.Mode = v.mode
			xo.SetContentLength(v.length)

			page.Data = append(page.Data, xo)
		}
		return types.IterateDone
	})
	return types.NewObjectIterator(ctx, fn, nil), nil
}

func (s *Storage) metadata(opt pairStorageMetadata) (meta *types.StorageMeta) {
	return &types.StorageMeta{
		Name:    "memory",
		WorkDir: "/",
	}
}

func (s *Storage) move(ctx context.Context, src string, dst string, opt pairStorageMove) (err error) {
	rs := s.absPath(src)
	rd := s.absPath(dst)

	rso := s.root.getObjectByPath(rs)
	if rso == nil {
		return services.ErrObjectNotExist
	}

	rdo := s.root.getObjectByPath(rd)
	if rdo != nil && rdo.mode.IsDir() {
		return services.ErrObjectModeInvalid
	}

	if rs == "/" || strings.HasPrefix(rd, rs+"/") {
		return services.ErrObjectModeInvalid
	}
	if rs == rd {
		return nil
	}
	dir, name := path.Split(rd)
	parent := s.root.makeDirAll(strings.Split(dir, "/"))
	if parent == nil {
		return services.ErrObjectModeInvalid
	}
	rso.parent.removeChild(rso.name)
	rso.parent, rso.name = parent, name
	parent.insertChild(name, rso)
	return nil
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	o := s.root.getObjectByPath(s.absPath(path))
	if o == nil {
		return 0, services.ErrObjectNotExist
	}

	if opt.Offset < 0 || opt.Size < 0 {
		return 0, services.ErrRestrictionDissatisfied
	}
	if opt.Offset >= int64(len(o.data)) {
		return 0, nil
	}
	data := o.data[opt.Offset:]
	if opt.HasSize && opt.Size < int64(len(data)) {
		data = data[:opt.Size]
	}
	if opt.HasIoCallback {
		w = iowrap.CallbackWriter(w, opt.IoCallback)
	}
	return bytes.NewReader(data).WriteTo(w)
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	ro := s.root.getObjectByPath(s.absPath(path))
	if ro == nil {
		return nil, services.ErrObjectNotExist
	}

	o = types.NewObject(s, true)
	o.ID = s.absPath(path)
	o.Path = path
	o.Mode = ro.mode
	o.SetContentLength(ro.length)
	return o, nil
}

// Buffer the complete input before publishing a replacement or extending an object.
func readInput(r io.Reader, size int64) ([]byte, error) {
	if size < 0 || (size > 0 && r == nil) {
		return nil, services.ErrRestrictionDissatisfied
	}
	if size == 0 {
		return nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(r, size))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != size {
		return nil, io.ErrUnexpectedEOF
	}
	return data, nil
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	if opt.HasIoCallback && r != nil {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	data, err := readInput(r, size)
	if err != nil {
		return 0, err
	}
	o := s.root.insertChildByPath(s.absPath(path))
	if o == nil {
		return 0, services.ErrObjectModeInvalid
	}
	o.data, o.length = data, size
	return size, nil
}

func (s *Storage) writeAppend(ctx context.Context, o *types.Object, r io.Reader, size int64, opt pairStorageWriteAppend) (n int64, err error) {
	data, err := readInput(r, size)
	if err != nil {
		return 0, err
	}
	ro := s.root.getObjectByPath(o.ID)
	if ro == nil {
		ro = s.root.insertChildByPath(o.ID)
	}
	if ro == nil || ro.mode.IsDir() {
		return 0, services.ErrObjectModeInvalid
	}
	ro.data = append(ro.data, data...)
	ro.length = int64(len(ro.data))
	o.SetAppendOffset(ro.length)
	return size, nil
}
