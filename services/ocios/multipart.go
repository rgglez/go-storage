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
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/rgglez/go-storage/v5/pkg/multipart"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// https://docs.oracle.com/en-us/iaas/Content/Object/Concepts/objectstorageoverview.htm
const (
	maxParts      = 10000
	maxPartSize   = 50 << 30
	maxObjectSize = 10 << 40
)

type upload struct{ Object, UploadID string }

func (s *Storage) createMultipart(ctx context.Context, path string, opt pairStorageCreateMultipart) (*types.Object, error) {
	key := s.key(path)
	base, err := s.path(ctx, "/u")
	if err != nil {
		return nil, err
	}
	data := map[string]string{"object": key}
	if opt.ContentType != "" {
		data["contentType"] = opt.ContentType
	}
	var result upload
	if _, err := s.client.json(ctx, http.MethodPost, base, nil, data, &result); err != nil {
		return nil, err
	}
	if result.UploadID == "" || result.Object != key {
		return nil, services.ErrUnexpected
	}
	return multipart.Object(s, path, key, result.UploadID), nil
}

// ListMultipartUploads accepts a page token but no prefix.
func (s *Storage) uploads(ctx context.Context, prefix, token string) (*types.ObjectIterator, error) {
	base, err := s.path(ctx, "/u")
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	marker := newPageMarker(q, "page", token)
	return types.NewObjectIterator(ctx, func(ctx context.Context, page *types.ObjectPage) error {
		var items []upload
		h, err := s.client.json(ctx, http.MethodGet, base, q, nil, &items)
		if err != nil {
			return s.formatError("list", err, prefix)
		}
		for _, item := range items {
			if strings.HasPrefix(item.Object, prefix) {
				if item.UploadID == "" {
					return services.ErrUnexpected
				}
				page.Data = append(page.Data, multipart.Object(s, s.relative(item.Object), item.Object, item.UploadID))
			}
		}
		return marker.advance(h.Get("opc-next-page"))
	}, marker), nil
}

func (s *Storage) writeMultipart(ctx context.Context, o *types.Object, r io.Reader, size int64, index int, opt pairStorageWriteMultipart) (int64, *types.Part, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return 0, nil, err
	}
	if index < 0 || index >= maxParts {
		return 0, nil, services.ErrRestrictionDissatisfied
	}
	q := url.Values{"uploadId": {id}, "uploadPartNum": {strconv.Itoa(index + 1)}}
	h, err := s.put(ctx, "/u/"+escape(o.ID), q, r, size, opt.IoCallback, "", opt.ContentMd5)
	if err != nil {
		return 0, nil, err
	}
	tag := h.Get("ETag")
	if tag == "" {
		return 0, nil, services.ErrUnexpected
	}
	return size, &types.Part{Index: index, Size: size, ETag: tag}, nil
}

func (s *Storage) listMultipart(ctx context.Context, o *types.Object, opt pairStorageListMultipart) (*types.PartIterator, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return nil, err
	}
	base, err := s.path(ctx, "/u/"+escape(o.ID))
	if err != nil {
		return nil, err
	}
	q := url.Values{"uploadId": {id}}
	marker := newPageMarker(q, "page", opt.ContinuationToken)
	return types.NewPartIterator(ctx, func(ctx context.Context, page *types.PartPage) error {
		var items []struct {
			PartNumber int
			Etag       string
			Size       int64
		}
		h, err := s.client.json(ctx, http.MethodGet, base, q, nil, &items)
		if err != nil {
			return s.formatError("list_multipart", err, o.Path)
		}
		for _, item := range items {
			if item.PartNumber < 1 || item.PartNumber > maxParts || item.Etag == "" || item.Size < 0 || item.Size > maxPartSize {
				return services.ErrUnexpected
			}
			page.Data = append(page.Data, &types.Part{Index: item.PartNumber - 1, ETag: item.Etag, Size: item.Size})
		}
		return marker.advance(h.Get("opc-next-page"))
	}, marker), nil
}

type commitPart struct {
	Number int    `json:"partNum"`
	ETag   string `json:"etag"`
}

func (s *Storage) completeMultipart(ctx context.Context, o *types.Object, parts []*types.Part, opt pairStorageCompleteMultipart) error {
	id, err := multipart.ID(o)
	if err != nil {
		return err
	}
	sorted, err := multipart.Sorted(parts, maxParts, 0, maxPartSize)
	if err != nil {
		return err
	}
	var total int64
	selected := make([]commitPart, len(sorted))
	for i, p := range sorted {
		total += p.Size
		if total > maxObjectSize {
			return services.ErrRestrictionDissatisfied
		}
		selected[i] = commitPart{Number: p.Index + 1, ETag: p.ETag}
	}
	base, err := s.path(ctx, "/u/"+escape(o.ID))
	if err != nil {
		return err
	}
	h, err := s.client.json(ctx, http.MethodPost, base, url.Values{"uploadId": {id}}, map[string][]commitPart{"partsToCommit": selected}, nil)
	if err != nil {
		return err
	}
	o.Mode = types.ModeRead
	o.SetContentLength(total)
	if etag := h.Get("ETag"); etag != "" {
		o.SetEtag(etag)
	}
	return nil
}
