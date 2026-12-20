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

// Package multipart implements common checks for multipart storage adapters.
package multipart

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"sort"

	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// Object represents an open upload, distinct from any published object.
func Object(s types.Storager, path, key, id string) *types.Object {
	o := types.NewObject(s, true)
	o.ID, o.Path, o.Mode = key, path, types.ModePart
	return o.SetMultipartID(id)
}

// ID rejects ordinary files and already completed uploads.
func ID(o *types.Object) (string, error) {
	if o == nil || !o.Mode.IsPart() {
		return "", services.ErrObjectModeInvalid
	}
	id, ok := o.GetMultipartID()
	if !ok || id == "" || o.ID == "" {
		return "", services.ErrRestrictionDissatisfied
	}
	return id, nil
}

// Sorted validates the selected parts without changing the caller's slice.
func Sorted(parts []*types.Part, limit int, minimum, maximum int64) ([]*types.Part, error) {
	if len(parts) == 0 || len(parts) > limit {
		return nil, services.ErrRestrictionDissatisfied
	}
	ordered := append([]*types.Part(nil), parts...)
	for _, p := range ordered {
		if p == nil || p.Index < 0 || p.Index >= limit || p.ETag == "" || p.Size < 0 || p.Size > maximum {
			return nil, services.ErrRestrictionDissatisfied
		}
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Index < ordered[j].Index })
	for i := 1; i < len(ordered); i++ {
		if ordered[i-1].Index == ordered[i].Index || ordered[i-1].Size < minimum {
			return nil, services.ErrRestrictionDissatisfied
		}
	}
	return ordered, nil
}

// MD5 decodes a Content-MD5 header for providers that expect hex instead.
func MD5(value string) ([]byte, error) {
	digest, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(digest) != 16 {
		return nil, services.ErrRestrictionDissatisfied
	}
	return digest, nil
}

type memoryPart struct{ *bytes.Reader }

func (memoryPart) Close() error { return nil }

// FilePart is the disk-backed result of Prepare. Close removes the temporary file.
type FilePart struct{ *os.File }

func (p FilePart) Close() error {
	return errors.Join(p.File.Close(), os.Remove(p.Name()))
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(b)
}

// Prepare reads exactly size bytes once for SDKs requiring a seekable or
// checksummed body. Closing the result releases any temporary storage.
func Prepare(ctx context.Context, r io.Reader, size, maximum int64, callback func([]byte)) (io.ReadSeekCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if size < 0 || size > maximum || (r == nil && size != 0) {
		return nil, services.ErrRestrictionDissatisfied
	}
	if callback != nil {
		r = iowrap.CallbackReader(r, callback)
	}
	var buf bytes.Buffer
	var dst io.Writer = &buf
	var file *os.File
	if size > 8<<20 {
		var err error
		file, err = os.CreateTemp("", "go-storage-part-*")
		if err != nil {
			return nil, err
		}
		dst = file
	}
	_, err := io.CopyN(dst, contextReader{ctx, r}, size)
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	if err == nil {
		err = ctx.Err()
	}
	if file != nil {
		part := FilePart{file}
		if err == nil {
			_, err = file.Seek(0, io.SeekStart)
		}
		if err == nil {
			return part, nil
		}
		part.Close()
	}
	if err != nil {
		return nil, err
	}
	return memoryPart{bytes.NewReader(buf.Bytes())}, nil
}
