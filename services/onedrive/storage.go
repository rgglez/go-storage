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
package onedrive

import (
	"context"
	"io"
	"path/filepath"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/pkg/headers"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) create(path string, opt pairStorageCreate) (o *types.Object) {
	o = s.newObject(false)
	o.Mode = types.ModeRead
	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		o.Mode = types.ModeDir
	}
	o.ID = s.getAbsPath(path)
	o.Path = path

	return o
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) (err error) {
	absPath := s.getAbsPath(path)
	if opt.HasObjectMode {
		item, err := s.client.GetItem(ctx, absPath)
		if isNotFoundError(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if opt.ObjectMode.IsDir() != (item.Folder != nil) {
			return services.ErrObjectModeInvalid
		}
	}
	err = s.client.DeleteItem(ctx, absPath)
	if err != nil {
		if isNotFoundError(err) {
			err = nil
		}

		return err
	}

	return
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	input := &objectPageStatus{
		limit: 200,
		rp:    s.getAbsPath(path),
		dir:   filepath.ToSlash(path),

		continuationToken: opt.ContinuationToken,
	}

	if !opt.HasListMode || opt.ListMode.IsDir() {
		return types.NewObjectIterator(ctx, s.nextObjectPage, input), nil
	} else {
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}
}

func (s *Storage) metadata(opt pairStorageMetadata) (meta *types.StorageMeta) {
	meta = types.NewStorageMeta()
	meta.WorkDir = s.workDir

	return
}

func (s *Storage) nextObjectPage(ctx context.Context, page *types.ObjectPage) error {
	iteratorObj := page.Status.(*objectPageStatus)

	items, continuationToken, err := s.client.List(ctx, iteratorObj.rp, iteratorObj.continuationToken, iteratorObj.limit)
	if err != nil {
		// empty dir
		if isNotFoundError(err) {
			return types.IterateDone
		}
		return err
	}

	// set skipToken(continuationToken)
	iteratorObj.continuationToken = continuationToken

	// make a new buffer at one time
	// avoid extra spending(append)
	page.Data = make([]*types.Object, len(items))
	for k, v := range items {
		page.Data[k] = s.formatObject(v, iteratorObj.dir, iteratorObj.rp)
	}

	if continuationToken == "" {
		return types.IterateDone
	}

	return nil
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
	var byteRange string
	if opt.Offset > 0 || opt.HasSize {
		byteRange = headers.FormatRange(opt.Offset, opt.Size)
	}
	resp, err := s.client.DownloadItem(ctx, s.getAbsPath(path), byteRange)
	if err != nil {
		return 0, err
	}
	if opt.HasIoCallback {
		w = iowrap.CallbackWriter(w, opt.IoCallback)
	}
	return iowrap.CopyHTTPRange(w, resp, opt.Offset, opt.Size)
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	uniquePath := s.getAbsPath(path)
	objInfo, err := s.client.GetItem(ctx, uniquePath)
	if err != nil {
		return o, err
	}

	o = s.newObject(true)
	o.ID = uniquePath
	o.Path = path
	if opt.HasObjectMode && opt.ObjectMode.IsDir() != (objInfo.Folder != nil) {
		return nil, services.ErrObjectModeInvalid
	}
	if objInfo.Folder != nil {
		o.Mode = types.ModeDir
		return o, nil
	}
	o.Mode |= types.ModeRead
	o.SetEtag(objInfo.Etag)
	o.SetLastModified(objInfo.LastModifiedDateTime)
	o.SetContentLength(objInfo.Size)

	return
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	if size < 0 || (size > 0 && r == nil) {
		return 0, services.ErrRestrictionDissatisfied
	}
	if opt.HasContentMd5 {
		// A whole-file checksum cannot be applied to individual upload fragments.
		return 0, services.PairUnsupportedError{Pair: pairs.WithContentMd5(opt.ContentMd5)}
	}
	rp := s.getAbsPath(path)
	if size == 0 {
		if opt.HasDescription {
			return 0, services.PairUnsupportedError{Pair: WithDescription(opt.Description)}
		}
		return 0, s.client.uploadEmpty(ctx, rp, opt.ContentType)
	}
	if opt.HasIoCallback {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	return s.client.Upload(ctx, rp, size, r, opt.Description, opt.ContentType)
}
