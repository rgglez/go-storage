// Copyright The go-storage Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
//go:build go1.16
// +build go1.16

package fswrap

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path"
	"sort"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

var (
	_ fs.FS         = fsWrapper{}
	_ fs.GlobFS     = fsWrapper{}
	_ fs.ReadDirFS  = fsWrapper{}
	_ fs.ReadFileFS = fsWrapper{}
	_ fs.StatFS     = fsWrapper{}
	_ fs.SubFS      = fsWrapper{}

	_ fs.File = &fileWrapper{}

	_ fs.FileInfo = &fileInfoWrapper{}

	_ fs.DirEntry = &dirEntryWrapper{}
)

// Fs convert a Storager to fs.FS
func Fs(s types.Storager) fs.FS {
	return fsWrapper{s}
}

type fsWrapper struct {
	store types.Storager
}

func (w fsWrapper) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	o, err := w.store.Stat(name)
	if err != nil {
		return nil, err
	}
	return &fileWrapper{store: w.store, object: o}, nil
}

func (w fsWrapper) Glob(name string) ([]string, error) {
	// Hide GlobFS to let the standard library walk nested directories.
	return fs.Glob(struct{ fs.ReadDirFS }{w}, name)
}

func (w fsWrapper) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	it, err := w.store.List(name, pairs.WithListMode(types.ListModeDir))
	if err != nil {
		return nil, err
	}

	ds := make([]fs.DirEntry, 0)
	for {
		o, err := it.Next()
		if err != nil && errors.Is(err, types.IterateDone) {
			break
		}
		if err != nil {
			return nil, err
		}

		ds = append(ds, dirEntryWrapper{o})
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i].Name() < ds[j].Name() })
	return ds, nil
}

func (w fsWrapper) ReadFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: fs.ErrInvalid}
	}
	var buf bytes.Buffer

	_, err := w.store.Read(name, &buf)
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (w fsWrapper) Stat(name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrInvalid}
	}
	o, err := w.store.Stat(name)
	if err != nil {
		return nil, err
	}
	return &fileInfoWrapper{object: o}, nil
}

func (w fsWrapper) Sub(dir string) (fs.FS, error) {
	// Hide SubFS to delegate validation and path translation to io/fs.
	return fs.Sub(struct{ fs.ReadDirFS }{w}, dir)
}

type fileWrapper struct {
	store  types.Storager
	object *types.Object

	offset int64
	buf    bytes.Buffer
}

func (o *fileWrapper) Stat() (fs.FileInfo, error) {
	return &fileInfoWrapper{o.object}, nil
}

func (o *fileWrapper) Read(bs []byte) (int, error) {
	if len(bs) == 0 {
		return 0, nil
	}
	if o.object.Mode.IsDir() {
		return 0, fs.ErrInvalid
	}
	size := int64(len(bs))
	if length, ok := o.object.GetContentLength(); ok {
		if o.offset >= length {
			return 0, io.EOF
		}
		size = min(size, length-o.offset)
	}
	o.buf.Reset()
	_, err := o.store.Read(o.object.Path, &o.buf, pairs.WithSize(size), pairs.WithOffset(o.offset))
	n := copy(bs, o.buf.Bytes())
	o.offset += int64(n)
	if n == 0 && err == nil {
		err = io.EOF
	}
	return n, err
}

func (o *fileWrapper) Close() error {
	return nil
}

type dirEntryWrapper struct {
	object *types.Object
}

func (d dirEntryWrapper) Name() string {
	return path.Base(d.object.Path)
}

func (d dirEntryWrapper) IsDir() bool {
	return d.object.Mode.IsDir()
}

func (d dirEntryWrapper) Type() fs.FileMode {
	return formatFileMode(d.object.Mode)
}

func (d dirEntryWrapper) Info() (fs.FileInfo, error) {
	return &fileInfoWrapper{d.object}, nil
}
