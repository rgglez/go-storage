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
package fswrap

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

var (
	_ http.FileSystem = httpFsWrapper{}

	_ http.File = &httpFileWrapper{}
)

// HttpFs convert a Storager to http.FileSystem
func HttpFs(s types.Storager) http.FileSystem {
	return httpFsWrapper{s}
}

type httpFsWrapper struct {
	store types.Storager
}

func (h httpFsWrapper) Open(name string) (http.File, error) {
	name = strings.TrimPrefix(path.Clean("/"+name), "/")
	if name == "" {
		name = "."
	}
	o, err := h.store.Stat(name)
	if err != nil {
		return nil, err
	}
	return &httpFileWrapper{fileWrapper: fileWrapper{store: h.store, object: o}}, nil
}

type httpFileWrapper struct {
	fileWrapper
	entries *types.ObjectIterator
}

func (h *httpFileWrapper) Seek(offset int64, whence int) (int64, error) {
	var base int64
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		base = h.offset
	case io.SeekEnd:
		size, ok := h.object.GetContentLength()
		if !ok {
			return h.offset, os.ErrInvalid
		}
		base = size
	default:
		return h.offset, os.ErrInvalid
	}
	pos := base + offset
	if pos < 0 {
		return h.offset, os.ErrInvalid
	}
	if pos == 0 {
		h.entries = nil
	}
	h.offset = pos
	return pos, nil
}

func (h *httpFileWrapper) Readdir(count int) ([]os.FileInfo, error) {
	if !h.object.Mode.IsDir() {
		return nil, os.ErrInvalid
	}
	if h.entries == nil {
		it, err := h.store.List(h.object.Path, pairs.WithListMode(types.ListModeDir))
		if err != nil {
			return nil, err
		}
		h.entries = it
	}
	fi := make([]os.FileInfo, 0)
	for count <= 0 || len(fi) < count {
		o, err := h.entries.Next()
		if errors.Is(err, types.IterateDone) {
			if count > 0 && len(fi) == 0 {
				return fi, io.EOF
			}
			break
		}
		if err != nil {
			return fi, err
		}
		fi = append(fi, fileInfoWrapper{o})
	}
	return fi, nil
}
