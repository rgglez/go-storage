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
	"io"
	"net/http"
	"path"
	"strconv"

	"github.com/upyun/go-sdk/v3/upyun"

	"github.com/rgglez/go-storage/v5/pkg/headers"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) create(path string, opt pairStorageCreate) (o *types.Object) {
	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		o = s.newObject(true)
		o.Mode = types.ModeDir
	} else {
		o = s.newObject(false)
		o.Mode = types.ModeRead
	}

	o.ID = s.getAbsPath(path)
	o.Path = path
	return o
}

func (s *Storage) createDir(ctx context.Context, path string, opt pairStorageCreateDir) (o *types.Object, err error) {
	rp := s.getAbsPath(path)

	err = s.withContext(ctx).Mkdir(rp)
	if err != nil && checkErrorCode(err, responseCodeFolderAlreadyExist) {
		// Omit `folder already exists` error here.
		err = nil
	}
	if err != nil {
		return
	}

	o = s.newObject(false)
	o.Mode = types.ModeDir
	o.ID = rp
	o.Path = path
	return o, nil
}

// delete implements Storager.Delete
//
// USS requires a short time between PUT and DELETE, or we will get this error:
// DELETE 429 {"msg":"concurrent put or delete","code":42900007,"id":"xxx"}
//
// Due to this problem, uss can't pass the storager integration tests.
func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) (err error) {
	rp := s.getAbsPath(path)

	config := &upyun.DeleteObjectConfig{
		Path: rp,
	}

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		config.Folder = true
	}

	err = s.withContext(ctx).Delete(config)
	if err != nil && checkErrorCode(err, responseCodeFileOrDirectoryNotFound) {
		// Omit `file or directory not found` error here.
		// ref: [GSP-46](https://github.com/rgglez/specs/blob/master/rfcs/46-idempotent-delete.md)
		err = nil
	}
	if err != nil {
		return err
	}
	return
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	dir := s.getAbsPath(path)
	if !opt.HasListMode {
		// Support `ListModePrefix` as the default `ListMode`.
		// ref: [GSP-654](https://github.com/rgglez/go-storage/blob/master/docs/rfcs/654-unify-list-behavior.md)
		opt.ListMode = types.ListModePrefix
	}

	switch {
	case opt.ListMode.IsDir():
		input := &directoryPage{dir: dir, iter: opt.ContinuationToken}
		return types.NewObjectIterator(ctx, s.nextObjectPageByDir, input), nil
	case opt.ListMode.IsPrefix():
		input := &prefixStatus{
			ObjectPathCursor: types.ObjectPathCursor{After: opt.ContinuationToken},
			stack:            []walkFrame{{directoryPage: directoryPage{dir: dir}}},
		}
		return types.NewObjectIterator(ctx, s.nextObjectPageByPrefix, input), nil
	default:
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}
}

func (s *Storage) metadata(opt pairStorageMetadata) (meta *types.StorageMeta) {
	meta = types.NewStorageMeta()
	meta.Name = s.name
	meta.WorkDir = s.workDir
	return meta
}

// ListObjects fetches exactly one page. The SDK translates its end marker
// into an empty string, even when the last page still contains entries.
func (s *Storage) fetchDirectory(ctx context.Context, d *directoryPage) ([]*upyun.FileInfo, error) {
	files, next, err := s.withContext(ctx).ListObjects(&upyun.ListObjectsConfig{Path: d.dir, Iter: d.iter, Limit: 50})
	if err != nil {
		return nil, err
	}
	if next != "" && next == d.iter {
		return nil, io.ErrNoProgress
	}
	for _, file := range files {
		file.Name = path.Join(d.dir, file.Name)
	}
	d.iter = next
	return files, nil
}

func (s *Storage) nextObjectPageByDir(ctx context.Context, page *types.ObjectPage) error {
	d := page.Status.(*directoryPage)
	entries, err := s.fetchDirectory(ctx, d)
	if err != nil {
		return err
	}
	for _, v := range entries {
		o, err := s.formatFileObject(v)
		if err != nil {
			return err
		}
		page.Data = append(page.Data, o)
	}
	if d.iter == "" {
		return types.IterateDone
	}
	return nil
}

func (s *Storage) nextObjectPageByPrefix(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*prefixStatus)
	for len(input.stack) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		last := len(input.stack) - 1
		d := &input.stack[last]
		if len(d.entries) == 0 {
			if d.done {
				input.stack = input.stack[:last]
				continue
			}
			if len(page.Data) > 0 {
				return nil
			}
			files, err := s.fetchDirectory(ctx, &d.directoryPage)
			if err != nil {
				return err
			}
			d.entries = files
			d.done = d.iter == ""
			if len(files) == 0 && !d.done {
				return nil
			}
			continue
		}
		v := d.entries[0]
		d.entries = d.entries[1:]
		if v.IsDir {
			input.stack = append(input.stack, walkFrame{directoryPage: directoryPage{dir: v.Name}})
			continue
		}
		o, err := s.formatFileObject(v)
		if err != nil {
			return err
		}
		page.Data = append(page.Data, o)
	}
	return types.IterateDone
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if opt.Offset < 0 || opt.Size < 0 {
		return 0, services.ErrRestrictionDissatisfied
	}
	if opt.HasSize && opt.Size == 0 {
		return 0, nil
	}
	cfg := &upyun.GetRequestConfig{Path: s.getAbsPath(path)}
	if opt.Offset > 0 || opt.HasSize {
		cfg.Headers = map[string]string{"Range": headers.FormatRange(opt.Offset, opt.Size)}
	}
	resp, err := s.withContext(ctx).GetRequest(cfg)
	var apiErr *upyun.Error
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if opt.HasIoCallback {
		w = iowrap.CallbackWriter(w, opt.IoCallback)
	}
	return iowrap.CopyHTTPRange(w, resp, opt.Offset, opt.Size)
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	rp := s.getAbsPath(path)

	output, err := s.withContext(ctx).GetInfo(rp)
	if err != nil {
		return nil, err
	}

	if opt.HasObjectMode && opt.ObjectMode.IsDir() != output.IsDir {
		return nil, services.ErrObjectModeInvalid
	}
	return s.formatFileObject(output)
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	if size < 0 || (size > 0 && r == nil) {
		return 0, services.ErrRestrictionDissatisfied
	}
	if opt.HasIoCallback && r != nil {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	reader := &io.LimitedReader{R: r, N: size}
	cfg := &upyun.PutObjectConfig{
		Path:    s.getAbsPath(path),
		Reader:  reader,
		Headers: map[string]string{headers.ContentLength: strconv.FormatInt(size, 10)},
	}
	if opt.HasContentType {
		cfg.Headers[headers.ContentType] = opt.ContentType
	}
	if opt.HasContentMd5 {
		cfg.Headers["Content-MD5"] = opt.ContentMd5
	}
	err = s.withContext(ctx).Put(cfg)
	if err == nil && reader.N != 0 {
		err = io.ErrUnexpectedEOF
	}
	return size - reader.N, err
}
