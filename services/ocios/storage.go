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
package ocios

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/pkg/multipart"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) metadata(opt pairStorageMetadata) *types.StorageMeta {
	m := types.NewStorageMeta()
	m.Service, m.Name, m.WorkDir = Type, s.bucket, "/"+s.prefix
	m.SetLocation(s.location)
	m.SetWriteSizeMaximum(maxPartSize)
	m.SetMultipartNumberMaximum(maxParts)
	m.SetMultipartSizeMaximum(maxPartSize)
	return m
}

func (s *Storage) object(path string, dir, done bool) *types.Object {
	o := types.NewObject(s, done)
	o.ID, o.Path, o.Mode = s.key(path), path, types.ModeRead
	if dir {
		o.Mode = types.ModeDir
		o.ID = strings.TrimSuffix(o.ID, "/") + "/"
	}
	return o
}

func (s *Storage) create(path string, opt pairStorageCreate) *types.Object {
	if opt.HasMultipartID {
		return multipart.Object(s, path, s.key(path), opt.MultipartID)
	}
	if opt.ObjectMode.IsDir() && !s.features.VirtualDir {
		return nil
	}
	return s.object(path, opt.ObjectMode.IsDir(), opt.ObjectMode.IsDir())
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) error {
	key := s.key(path)
	if opt.HasMultipartID {
		if opt.MultipartID == "" {
			return services.ErrRestrictionDissatisfied
		}
		base, err := s.path(ctx, "/u/"+escape(key))
		if err != nil {
			return err
		}
		_, err = s.client.json(ctx, http.MethodDelete, base, url.Values{"uploadId": {opt.MultipartID}}, nil, nil)
		return ignoreMissing(err)
	}
	if opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			return services.ErrObjectModeInvalid
		}
		key = strings.TrimSuffix(key, "/") + "/"
	}
	base, err := s.path(ctx, "/o/"+escape(key))
	if err != nil {
		return err
	}
	_, err = s.client.json(ctx, http.MethodDelete, base, nil, nil, nil)
	return ignoreMissing(err)
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (*types.Object, error) {
	if opt.HasMultipartID {
		if opt.MultipartID == "" {
			return nil, services.ErrRestrictionDissatisfied
		}
		o := multipart.Object(s, path, s.key(path), opt.MultipartID)
		// List one part to validate an upload even if it is still empty.
		base, err := s.path(ctx, "/u/"+escape(o.ID))
		if err != nil {
			return nil, err
		}
		_, err = s.client.json(ctx, http.MethodGet, base, url.Values{"uploadId": {opt.MultipartID}, "limit": {"1"}}, nil, nil)
		if err != nil {
			return nil, err
		}
		return o, nil
	}
	if opt.ObjectMode.IsDir() && !s.features.VirtualDir {
		return nil, services.ErrObjectModeInvalid
	}
	o := s.object(path, opt.ObjectMode.IsDir(), true)
	base, err := s.path(ctx, "/o/"+escape(o.ID))
	if err != nil {
		return nil, err
	}
	resp, err := s.client.send(ctx, http.MethodHead, base, nil, nil, 0, nil)
	if err != nil {
		return nil, err
	}
	if err = resp.Body.Close(); err != nil {
		return nil, err
	}
	h := resp.Header
	if resp.ContentLength >= 0 {
		o.SetContentLength(resp.ContentLength)
	}
	if v := h.Get("Content-Type"); v != "" {
		o.SetContentType(v)
	}
	if v := h.Get("Content-MD5"); v != "" {
		o.SetContentMd5(v)
	}
	if v := h.Get("ETag"); v != "" {
		o.SetEtag(v)
	}
	if v, err := http.ParseTime(h.Get("Last-Modified")); err == nil {
		o.SetLastModified(v)
	}
	return o, nil
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (*types.ObjectIterator, error) {
	if opt.ListMode.IsPart() {
		return s.uploads(ctx, s.key(path), opt.ContinuationToken)
	}
	q := url.Values{"fields": {"name,size,etag,md5,timeModified"}}
	prefix := s.key(path)
	if opt.ListMode.IsDir() {
		q.Set("delimiter", "/")
		if prefix != "" && !strings.HasSuffix(prefix, "/") {
			prefix += "/"
		}
	} else if opt.HasListMode && !opt.ListMode.IsPrefix() {
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}
	if prefix != "" {
		q.Set("prefix", prefix)
	}
	base, err := s.path(ctx, "/o")
	if err != nil {
		return nil, err
	}
	marker := newPageMarker(q, "start", opt.ContinuationToken)
	return types.NewObjectIterator(ctx, func(ctx context.Context, page *types.ObjectPage) error {
		var result struct {
			NextStartWith string
			Prefixes      []string
			Objects       []struct {
				Name, Etag, Md5 string
				Size            int64
				TimeModified    time.Time
			}
		}
		if _, err := s.client.json(ctx, http.MethodGet, base, q, nil, &result); err != nil {
			return s.formatError("list", err, path)
		}
		for _, k := range result.Prefixes {
			page.Data = append(page.Data, s.object(s.relative(k), true, true))
		}
		for _, item := range result.Objects {
			o := s.object(s.relative(item.Name), false, true)
			o.SetContentLength(item.Size)
			if item.Etag != "" {
				o.SetEtag(item.Etag)
			}
			if item.Md5 != "" {
				o.SetContentMd5(item.Md5)
			}
			if !item.TimeModified.IsZero() {
				o.SetLastModified(item.TimeModified)
			}
			page.Data = append(page.Data, o)
		}
		return marker.advance(result.NextStartWith)
	}, marker), nil
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	if w == nil || opt.Offset < 0 || opt.Size < 0 || opt.Size > 0 && opt.Offset > math.MaxInt64-(opt.Size-1) {
		return 0, services.ErrRestrictionDissatisfied
	}
	if opt.HasSize && opt.Size == 0 {
		return 0, ctx.Err()
	}
	h := http.Header{"Accept-Encoding": {"identity"}}
	if opt.HasSize {
		h.Set("Range", fmt.Sprintf("bytes=%d-%d", opt.Offset, opt.Offset+(opt.Size-1)))
	} else if opt.Offset > 0 {
		h.Set("Range", fmt.Sprintf("bytes=%d-", opt.Offset))
	}
	base, err := s.path(ctx, "/o/"+escape(s.key(path)))
	if err != nil {
		return 0, err
	}
	resp, err := s.client.send(ctx, http.MethodGet, base, nil, nil, 0, h)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if h.Get("Range") != "" && (resp.StatusCode != http.StatusPartialContent || !strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", opt.Offset))) {
		return 0, errors.New("OCI returned an unexpected byte range")
	}
	var r io.Reader = resp.Body
	if opt.HasSize {
		r = io.LimitReader(r, opt.Size)
	}
	if opt.IoCallback != nil {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	return io.Copy(w, r)
}

type callback func([]byte)

func (s *Storage) put(ctx context.Context, suffix string, q url.Values, r io.Reader, size int64, fn callback, contentType, md5 string) (http.Header, error) {
	if size < 0 || size > maxPartSize || size > 0 && r == nil {
		return nil, services.ErrRestrictionDissatisfied
	}
	h := http.Header{}
	if contentType != "" {
		h.Set("Content-Type", contentType)
	}
	if md5 != "" {
		if _, err := multipart.MD5(md5); err != nil {
			return nil, err
		}
		h.Set("Content-MD5", md5)
	}
	if size == 0 {
		r = http.NoBody
	} else {
		r = io.LimitReader(r, size)
		if fn != nil {
			r = iowrap.CallbackReader(r, fn)
		}
	}
	base, err := s.path(ctx, suffix)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.send(ctx, http.MethodPut, base, q, r, size, h)
	if err != nil {
		return nil, err
	}
	return resp.Header, resp.Body.Close()
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (int64, error) {
	_, err := s.put(ctx, "/o/"+escape(s.key(path)), nil, r, size, opt.IoCallback, opt.ContentType, opt.ContentMd5)
	if err != nil {
		return 0, err
	}
	return size, nil
}
