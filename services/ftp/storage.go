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
package ftp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/textproto"
	stdpath "path"
	"path/filepath"
	"strconv"

	"github.com/jlaffaye/ftp"
	mime "github.com/qingstor/go-mime"

	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

type listDirInput struct {
	rp      string
	objList []*ftp.Entry
	counter int
}

func (input *listDirInput) ContinuationToken() string {
	return strconv.Itoa(input.counter)
}

func (s *Storage) create(path string, opt pairStorageCreate) (o *types.Object) {
	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		o = s.newObject(false)
		o.Mode = types.ModeDir
	} else {
		o = s.newObject(false)
		o.Mode = types.ModeRead
	}
	path = filepath.ToSlash(path)
	o.ID = stdpath.Join(s.workDir, path)
	o.Path = path
	return o
}

func (s *Storage) createDir(ctx context.Context, path string, opt pairStorageCreateDir) (o *types.Object, err error) {
	rp := s.getAbsPath(path)
	err = s.makeDir(rp)
	if err != nil {
		return nil, err
	}
	o = s.newObject(true)
	o.ID = rp
	o.Path = path
	o.Mode |= types.ModeDir
	return
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) (err error) {
	rp := s.getAbsPath(path)
	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		err = s.connection.RemoveDir(rp)
	} else {
		err = s.connection.Delete(rp)
	}
	var reply *textproto.Error
	if errors.As(err, &reply) && (reply.Code == ftp.StatusFileUnavailable || reply.Code == ftp.StatusFileActionIgnored) {
		// 550 can also mean permission denied or directory not empty.
		if _, lookupErr := s.lookup(rp); errors.Is(lookupErr, services.ErrObjectNotExist) {
			return nil
		}
	}
	return err
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	if !opt.HasListMode || opt.ListMode.IsDir() {
		input := listDirInput{rp: s.getAbsPath(path)}
		if opt.ContinuationToken != "" {
			input.counter, err = strconv.Atoi(opt.ContinuationToken)
			if err != nil || input.counter < 0 {
				return nil, types.ErrInvalidContinuationToken
			}
		}
		return types.NewObjectIterator(ctx, s.listDirNext, &input), nil
	} else {
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}
}

func (s *Storage) metadata(opt pairStorageMetadata) (meta *types.StorageMeta) {
	meta = types.NewStorageMeta()
	meta.WorkDir = s.workDir
	return meta
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	rp := s.getAbsPath(path)
	var offset uint64 = 0
	if opt.HasOffset {
		offset = uint64(opt.Offset)
	}
	r, err := s.connection.RetrFrom(rp, offset)
	if err != nil {
		return n, err
	}
	defer func() {
		closeErr := r.Close()
		if err == nil {
			err = closeErr
		}
	}()

	var rc io.ReadCloser
	rc = r
	if opt.HasIoCallback {
		rc = iowrap.CallbackReadCloser(rc, opt.IoCallback)
	}
	if opt.HasSize {
		return io.CopyN(w, rc, opt.Size)
	}

	return io.Copy(w, rc)
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	rp := s.getAbsPath(path)
	fe, err := s.lookup(rp)
	if err != nil {
		return nil, err
	}
	if opt.HasObjectMode && opt.ObjectMode.IsDir() && fe.Type != ftp.EntryTypeFolder {
		return nil, services.ErrObjectModeInvalid
	}
	o = s.newObject(true)
	o.ID = rp
	o.Path = path
	switch fe.Type {
	case ftp.EntryTypeFolder:
		o.Mode |= types.ModeDir
		return
	case ftp.EntryTypeLink:
		o.Mode |= types.ModeLink
		o.SetLinkTarget(fe.Target)
	default:
		o.Mode |= types.ModeRead | types.ModePage | types.ModeAppend
		o.SetContentLength(int64(fe.Size))
		o.SetLastModified(fe.Time)
		if v := mime.DetectFilePath(path); v != "" {
			o.SetContentType(v)
		}
	}
	return o, nil
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	rp := s.getAbsPath(path)
	if size < 0 {
		return 0, services.ErrRestrictionDissatisfied
	}
	if size == 0 {
		r = bytes.NewReader(nil)
	} else if r == nil {
		return 0, services.ErrObjectNotExist
	}
	if err = s.makeDir(stdpath.Dir(rp)); err != nil {
		return 0, err
	}
	if opt.HasIoCallback {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	lr := &io.LimitedReader{R: r, N: size}
	err = s.connection.Stor(rp, lr)
	return size - lr.N, err
}
