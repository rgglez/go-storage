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
package webdav

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"

	"github.com/rgglez/go-storage/v5/pkg/headers"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/pkg/multipart"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) metadata(opt pairStorageMetadata) *types.StorageMeta {
	m := types.NewStorageMeta()
	m.Service, m.Name, m.WorkDir = Type, s.base.String(), s.workDir
	return m
}

func (s *Storage) create(path string, opt pairStorageCreate) *types.Object {
	name, err := s.relative(path)
	if err != nil {
		return nil
	}
	o := types.NewObject(s, false)
	o.Path, o.ID, o.Mode = name, s.workDir+name, types.ModeRead
	if opt.ObjectMode.IsDir() {
		o.Mode = types.ModeDir
	}
	return o
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (*types.Object, error) {
	name, err := s.relative(path)
	if err != nil {
		return nil, err
	}
	o, _, err := s.find(ctx, name, false)
	if err != nil {
		return nil, err
	}
	if opt.HasObjectMode && opt.ObjectMode != 0 && o.Mode&opt.ObjectMode == 0 {
		return nil, services.ErrObjectModeInvalid
	}
	return o, nil
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (*types.ObjectIterator, error) {
	if opt.HasListMode && opt.ListMode != types.ListModeDir {
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}
	name, err := s.relative(path)
	if err != nil {
		return nil, err
	}
	dir, entries, err := s.find(ctx, name, true)
	if err != nil {
		return nil, err
	}
	if !dir.Mode.IsDir() {
		return nil, services.ErrObjectModeInvalid
	}
	return types.NewObjectIterator(ctx, func(ctx context.Context, page *types.ObjectPage) error {
		page.Data = entries
		return types.IterateDone
	}, nil), nil
}

// Only create collections below the configured working directory.
func (s *Storage) mkdirAll(ctx context.Context, name string) error {
	for i, c := range name + "/" {
		if c != '/' || i == 0 {
			continue
		}
		dir := name[:i]
		req, err := s.request(ctx, "MKCOL", dir+"/", nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusCreated:
		case http.StatusMethodNotAllowed, http.StatusConflict:
			// MKCOL may fail for either a directory or a conflicting file.
			o, _, err := s.find(ctx, dir, false)
			if err != nil {
				if errors.Is(err, services.ErrObjectNotExist) {
					return statusError(resp.StatusCode)
				}
				return err
			}
			if !o.Mode.IsDir() {
				return services.ErrObjectModeInvalid
			}
		default:
			return statusError(resp.StatusCode)
		}
	}
	return nil
}

func (s *Storage) createDir(ctx context.Context, path string, opt pairStorageCreateDir) (*types.Object, error) {
	name, err := s.relative(path)
	if err != nil {
		return nil, err
	}
	if err := s.mkdirAll(ctx, name); err != nil {
		return nil, err
	}
	return s.stat(ctx, name, pairStorageStat{HasObjectMode: true, ObjectMode: types.ModeDir})
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) error {
	name, err := s.relative(path)
	if err != nil || name == "" {
		return services.ErrRestrictionDissatisfied
	}
	dir := opt.ObjectMode.IsDir()
	// WebDAV DELETE is recursive on collections. Refuse a non-empty one.
	o, entries, err := s.find(ctx, name, dir)
	if errors.Is(err, services.ErrObjectNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if dir != o.Mode.IsDir() {
		return services.ErrObjectModeInvalid
	}
	if len(entries) > 0 {
		return services.ErrRestrictionDissatisfied
	}
	if dir {
		name += "/"
	}
	req, err := s.request(ctx, http.MethodDelete, name, nil)
	if err != nil {
		return err
	}
	err = send(req, 200, 204)
	if errors.Is(err, services.ErrObjectNotExist) {
		return nil
	}
	return err
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (int64, error) {
	if w == nil || opt.Offset < 0 || opt.Size < 0 {
		return 0, services.ErrRestrictionDissatisfied
	}
	o, err := s.stat(ctx, path, pairStorageStat{HasObjectMode: true, ObjectMode: types.ModeRead})
	if err != nil {
		return 0, err
	}
	if opt.HasSize && opt.Size == 0 {
		return 0, nil
	}
	req, err := s.request(ctx, http.MethodGet, o.Path, nil)
	if err != nil {
		return 0, err
	}
	if opt.Offset > 0 || opt.HasSize {
		req.Header.Set("Range", headers.FormatRange(opt.Offset, opt.Size))
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	switch resp.StatusCode {
	case http.StatusOK, http.StatusPartialContent, http.StatusRequestedRangeNotSatisfiable:
		if opt.IoCallback != nil {
			w = iowrap.CallbackWriter(w, opt.IoCallback)
		}
		return iowrap.CopyHTTPRange(w, resp, opt.Offset, opt.Size)
	default:
		resp.Body.Close()
		return 0, statusError(resp.StatusCode)
	}
}

// Validate the target before any method that can replace a resource.
func (s *Storage) destination(ctx context.Context, name string) (bool, error) {
	if name == "" {
		return false, services.ErrObjectModeInvalid
	}
	o, _, err := s.find(ctx, name, false)
	if errors.Is(err, services.ErrObjectNotExist) {
		if i := strings.LastIndexByte(name, '/'); i >= 0 {
			return false, s.mkdirAll(ctx, name[:i])
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if o.Mode.IsDir() {
		return false, services.ErrObjectModeInvalid
	}
	return true, nil
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	name, err := s.relative(path)
	if err != nil {
		return 0, err
	}
	// Check the complete input before PUT can truncate an existing file.
	src, err := multipart.Prepare(ctx, r, size, math.MaxInt64, opt.IoCallback)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, src.Close()) }()
	if _, err = s.destination(ctx, name); err != nil {
		return 0, err
	}
	var body io.Reader
	if size != 0 {
		body = io.LimitReader(src, size)
	}
	req, err := s.request(ctx, http.MethodPut, name, body)
	if err != nil {
		return 0, err
	}
	req.ContentLength = size
	if opt.HasContentType {
		req.Header.Set("Content-Type", opt.ContentType)
	}
	if err = send(req, 200, 201, 204); err != nil {
		return 0, err
	}
	return size, nil
}

func (s *Storage) transfer(ctx context.Context, method, src, dst string) error {
	from, err := s.stat(ctx, src, pairStorageStat{HasObjectMode: true, ObjectMode: types.ModeRead})
	if err != nil {
		return err
	}
	to, err := s.relative(dst)
	if err != nil {
		return err
	}
	if from.Path == to {
		return services.ErrRestrictionDissatisfied
	}
	exists, err := s.destination(ctx, to)
	if err != nil {
		return err
	}
	req, err := s.request(ctx, method, from.Path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Destination", s.address(to))
	req.Header.Set("Overwrite", "F")
	if exists {
		req.Header.Set("Overwrite", "T")
	}
	return send(req, 201, 204)
}

func (s *Storage) copy(ctx context.Context, src, dst string, opt pairStorageCopy) error {
	return s.transfer(ctx, "COPY", src, dst)
}

func (s *Storage) move(ctx context.Context, src, dst string, opt pairStorageMove) error {
	return s.transfer(ctx, "MOVE", src, dst)
}
