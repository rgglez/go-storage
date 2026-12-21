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
package cephfs

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) metadata(pairStorageMetadata) *types.StorageMeta {
	m := types.NewStorageMeta()
	m.WorkDir = s.workDir
	return m
}

func (s *Storage) create(path string, opt pairStorageCreate) *types.Object {
	path = strings.ReplaceAll(path, "\\", "/")
	name, err := s.relative(path)
	if err != nil {
		return nil
	}
	o := types.NewObject(s, false)
	o.Path, o.ID, o.Mode = path, filepath.Join(s.workDir, name), types.ModeRead
	if opt.ObjectMode.IsDir() {
		o.Mode = types.ModeDir
	}
	return o
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (*types.Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name, err := s.relative(path)
	if err != nil {
		return nil, err
	}
	info, err := s.root.Lstat(name)
	if err != nil {
		return nil, err
	}
	o := types.NewObject(s, true)
	o.Path, o.ID = path, filepath.Join(s.workDir, name)
	o.SetLastModified(info.ModTime())
	switch {
	case info.IsDir():
		o.Mode = types.ModeDir
	case info.Mode().IsRegular():
		o.Mode = types.ModeRead
		o.SetContentLength(info.Size())
	case info.Mode()&os.ModeSymlink != 0:
		target, err := s.root.Readlink(name)
		if err != nil {
			return nil, err
		}
		dest := filepath.Join(filepath.Dir(name), target)
		if filepath.IsAbs(target) || !filepath.IsLocal(dest) {
			return nil, services.ErrRestrictionDissatisfied
		}
		o.Mode = types.ModeLink
		o.SetLinkTarget(filepath.Join(s.workDir, dest))
	default:
		return nil, services.ErrObjectModeInvalid
	}
	if opt.HasObjectMode && opt.ObjectMode != o.Mode {
		return nil, services.ErrObjectModeInvalid
	}
	return o, nil
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) error {
	name, err := s.entry(ctx, path)
	if err != nil {
		return err
	}
	if opt.HasObjectMode {
		_, err = s.stat(ctx, path, pairStorageStat{HasObjectMode: true, ObjectMode: opt.ObjectMode})
	}
	if err == nil {
		err = s.root.Remove(name)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Storage) createDir(ctx context.Context, path string, _ pairStorageCreateDir) (*types.Object, error) {
	name, err := s.entry(ctx, path)
	if err != nil {
		return nil, err
	}
	if err = s.root.MkdirAll(name, 0700); err != nil {
		return nil, err
	}
	return s.stat(ctx, path, pairStorageStat{HasObjectMode: true, ObjectMode: types.ModeDir})
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (*types.ObjectIterator, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if opt.HasListMode && opt.ListMode != types.ListModeDir {
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}
	name, err := s.relative(path)
	if err != nil {
		return nil, err
	}
	next := func(ctx context.Context, page *types.ObjectPage) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := fs.ReadDir(s.root.FS(), name)
		if err != nil {
			return s.formatError("list", err, path)
		}
		for _, entry := range entries {
			child := filepath.Join(path, entry.Name())
			o, err := s.stat(ctx, child, pairStorageStat{})
			if err != nil {
				return s.formatError("list", err, child)
			}
			page.Data = append(page.Data, o)
		}
		return types.IterateDone
	}
	return types.NewObjectIterator(ctx, next, &types.ObjectPathCursor{After: opt.ContinuationToken}), nil
}

// A regular file may replace a regular file, and a link may replace a link.
func (s *Storage) destination(ctx context.Context, path string, kind fs.FileMode) (string, error) {
	name, err := s.entry(ctx, path)
	if err != nil {
		return "", err
	}
	info, err := s.root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		err = s.root.MkdirAll(filepath.Dir(name), 0700)
	} else if err == nil && info.Mode().Type() != kind {
		return "", services.ErrObjectModeInvalid
	}
	return name, err
}

func (s *Storage) createLink(ctx context.Context, path, target string, _ pairStorageCreateLink) (*types.Object, error) {
	dest, err := s.relative(target)
	if err != nil {
		return nil, err
	}
	name, err := s.destination(ctx, path, os.ModeSymlink)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(name)
	rel, err := filepath.Rel(dir, dest)
	if err != nil {
		return nil, err
	}
	temp := filepath.Join(dir, ".go-storage-"+uuid.NewString())
	if err = s.root.Symlink(rel, temp); err != nil {
		return nil, err
	}
	if err = s.root.Rename(temp, name); err != nil {
		s.root.Remove(temp)
		return nil, err
	}
	return s.stat(ctx, path, pairStorageStat{})
}

func (s *Storage) regular(ctx context.Context, path string) (string, fs.FileInfo, error) {
	name, err := s.entry(ctx, path)
	if err != nil {
		return "", nil, err
	}
	info, err := s.root.Lstat(name)
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() {
		return "", nil, services.ErrObjectModeInvalid
	}
	return name, info, nil
}

func (s *Storage) move(ctx context.Context, src, dst string, _ pairStorageMove) error {
	name, _, err := s.regular(ctx, src)
	if err != nil {
		return err
	}
	target, err := s.destination(ctx, dst, 0)
	if err != nil {
		return err
	}
	return s.root.Rename(name, target)
}

func (s *Storage) copy(ctx context.Context, src, dst string, _ pairStorageCopy) error {
	name, info, err := s.regular(ctx, src)
	if err != nil {
		return err
	}
	f, err := s.root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = s.write(ctx, dst, f, info.Size(), pairStorageWrite{})
	return err
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (int64, error) {
	if w == nil || opt.Offset < 0 || opt.Size < 0 {
		return 0, services.ErrRestrictionDissatisfied
	}
	name, err := s.entry(ctx, path)
	if err != nil {
		return 0, err
	}
	info, err := s.root.Stat(name)
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, services.ErrObjectModeInvalid
	}
	f, err := s.root.Open(name)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	if _, err = f.Seek(opt.Offset, io.SeekStart); err != nil {
		return 0, err
	}
	var r io.Reader = contextReader{ctx, f}
	if opt.HasSize {
		r = io.LimitReader(r, opt.Size)
	}
	if opt.IoCallback != nil {
		w = iowrap.CallbackWriter(w, opt.IoCallback)
	}
	return io.Copy(w, r)
}

func writeBytes(ctx context.Context, f *os.File, r io.Reader, size int64) (int64, error) {
	if size == 0 {
		return 0, ctx.Err()
	}
	n, err := io.CopyN(f, contextReader{ctx, r}, size)
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	if err == nil {
		err = ctx.Err()
	}
	return n, err
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (int64, error) {
	if size < 0 || size > 0 && r == nil {
		return 0, services.ErrRestrictionDissatisfied
	}
	name, err := s.destination(ctx, path, 0)
	if err != nil {
		return 0, err
	}
	// Publish only after the full input and a successful close.
	temp := filepath.Join(filepath.Dir(name), ".go-storage-"+uuid.NewString())
	f, err := s.root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return 0, err
	}
	if opt.IoCallback != nil && size > 0 {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	n, err := writeBytes(ctx, f, r, size)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = s.root.Rename(temp, name)
	}
	if err != nil {
		s.root.Remove(temp)
	}
	return n, err
}

func (s *Storage) createAppend(ctx context.Context, path string, _ pairStorageCreateAppend) (*types.Object, error) {
	if _, err := s.write(ctx, path, nil, 0, pairStorageWrite{}); err != nil {
		return nil, err
	}
	o, err := s.stat(ctx, path, pairStorageStat{})
	if err != nil {
		return nil, err
	}
	o.Mode |= types.ModeAppend
	o.SetAppendOffset(0)
	return o, nil
}

// Append sessions require a single writer. Reject stale offsets before opening the file.
func (s *Storage) appendFile(ctx context.Context, o *types.Object) (*os.File, int64, error) {
	if o == nil || !o.Mode.IsAppend() {
		return nil, 0, services.ErrObjectModeInvalid
	}
	name, info, err := s.regular(ctx, o.Path)
	if err != nil {
		return nil, 0, err
	}
	if o.ID != filepath.Join(s.workDir, name) {
		return nil, 0, services.ErrObjectModeInvalid
	}
	offset, ok := o.GetAppendOffset()
	if !ok || offset != info.Size() {
		return nil, 0, services.ErrRestrictionDissatisfied
	}
	f, err := s.root.OpenFile(name, os.O_WRONLY|os.O_APPEND, 0)
	return f, offset, err
}

func (s *Storage) writeAppend(ctx context.Context, o *types.Object, r io.Reader, size int64, opt pairStorageWriteAppend) (int64, error) {
	if size < 0 || size > 0 && r == nil {
		return 0, services.ErrRestrictionDissatisfied
	}
	f, offset, err := s.appendFile(ctx, o)
	if err != nil {
		return 0, err
	}
	if opt.IoCallback != nil && size > 0 {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	n, err := writeBytes(ctx, f, r, size)
	if n > 0 {
		o.SetAppendOffset(offset + n).SetContentLength(offset + n)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return n, err
}

func (s *Storage) commitAppend(ctx context.Context, o *types.Object, _ pairStorageCommitAppend) error {
	f, _, err := s.appendFile(ctx, o)
	if err != nil {
		return err
	}
	if err = errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	o.Mode = types.ModeRead
	return nil
}
