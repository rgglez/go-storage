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
package storj

import (
	"context"
	"errors"
	"io"
	"strings"

	"storj.io/uplink"

	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) create(path string, opt pairStorageCreate) (o *types.Object) {
	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		path += "/"
		o = types.NewObject(s, true)
		o.Mode = types.ModeDir
	} else {
		o = types.NewObject(s, false)
		o.Mode = types.ModeRead
	}
	o.ID = s.getAbsPath(path)
	o.Path = path
	return o
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) (err error) {
	rp := s.getAbsPath(path)

	_, err = s.project.DeleteObject(ctx, s.name, rp)
	return err
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	if opt.HasListMode && !opt.ListMode.IsDir() {
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}
	if path != "" && !strings.HasSuffix(path, "/") {
		path += "/"
	}
	prefix := s.getAbsPath(path)
	opts := uplink.ListObjectsOptions{Prefix: prefix, System: true, Cursor: opt.ContinuationToken}
	it := s.project.ListObjects(ctx, s.name, &opts)
	// Uplink accepts the last delivered key relative to the requested prefix.
	cursor := opts.Cursor
	return types.NewObjectIterator(ctx, func(ctx context.Context, page *types.ObjectPage) error {
		for it.Next() {
			item := it.Item()
			if item.Key == prefix {
				continue
			}
			name, ok := strings.CutPrefix(item.Key, prefix)
			if !ok {
				return services.ErrUnexpected
			}
			if err := continuation.Advance(&cursor, name); err != nil {
				return err
			}
			o := types.NewObject(s, true)
			o.Path = path + name
			if item.IsPrefix {
				o.Mode |= types.ModeDir
			} else {
				o.Mode |= types.ModeRead
			}
			o.SetContentLength(item.System.ContentLength)
			page.Data = append(page.Data, o)
			return nil
		}
		if err := it.Err(); err != nil {
			return s.formatError("list", err, path)
		}
		return types.IterateDone
	}, continuation.TokenFunc(func() string { return cursor })), nil
}

func (s *Storage) metadata(opt pairStorageMetadata) (meta *types.StorageMeta) {
	meta = types.NewStorageMeta()
	meta.WorkDir = s.workDir
	meta.Name = s.name
	return meta
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	rp := s.getAbsPath(path)
	downloadOptions := &uplink.DownloadOptions{
		Offset: 0,
		Length: -1,
	}
	if opt.HasOffset {
		downloadOptions.Offset = opt.Offset
	}
	if opt.HasSize {
		downloadOptions.Length = opt.Size
	}
	download, err := s.project.DownloadObject(ctx, s.name, rp, downloadOptions)
	if err != nil {
		return 0, services.ErrObjectNotExist
	}
	defer download.Close()

	var rc io.ReadCloser
	rc = download
	if opt.HasIoCallback {
		rc = iowrap.CallbackReadCloser(rc, opt.IoCallback)
	}
	n, err = io.Copy(w, rc)
	return n, err
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	rp := s.getAbsPath(path)
	object, err := s.project.StatObject(ctx, s.name, rp)
	if err != nil {
		return nil, services.ErrObjectNotExist
	}
	o = types.NewObject(s, true)
	o.Path = path
	if object.IsPrefix {
		o.Mode |= types.ModeDir
	} else {
		o.Mode |= types.ModeRead
	}
	o.SetContentLength(object.System.ContentLength)
	o.SetSystemMetadata(object.System)
	o.SetUserMetadata(object.Custom)
	return o, nil
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	if size < 0 || (size > 0 && r == nil) {
		return 0, services.ErrRestrictionDissatisfied
	}
	if opt.HasIoCallback && r != nil {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}

	upload, err := s.project.UploadObject(ctx, s.name, s.getAbsPath(path), nil)
	if err != nil {
		return 0, err
	}
	if size > 0 {
		n, err = io.CopyN(upload, r, size)
		if err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return 0, errors.Join(err, upload.Abort())
		}
	}
	if err = upload.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}
