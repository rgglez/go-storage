// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package oss

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/pkg/multipart"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// Pass the same headers to the SDK and the HTTP client. OSS signs subresources
// such as uploads, uploadId and partNumber as part of the resource.
func (s *Storage) signRequest(ctx context.Context, key string, method oss.HTTPMethod, expire time.Duration, headers http.Header, body io.Reader, opts ...oss.Option) (*http.Request, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// OSS accepts V4 URLs for seven days at most.
	if expire < time.Second || s.bucket.GetConfig().AuthVersion == oss.AuthV4 && expire > 7*24*time.Hour {
		return nil, services.ErrRestrictionDissatisfied
	}
	for name := range headers {
		opts = append(opts, oss.SetHeader(name, headers.Get(name)))
	}
	url, err := s.bucket.SignURL(key, method, int64(expire/time.Second), opts...)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, string(method), url, body)
	if err != nil {
		return nil, err
	}
	if headers != nil {
		req.Header = headers
	}
	return req, nil
}

func (s *Storage) querySignHTTPDelete(ctx context.Context, path string, expire time.Duration, opt pairStorageQuerySignHTTPDelete) (*http.Request, error) {
	key := s.getAbsPath(path)
	if opt.HasMultipartID {
		if opt.MultipartID == "" {
			return nil, services.ErrRestrictionDissatisfied
		}
		return s.signRequest(ctx, key, oss.HTTPDelete, expire, nil, nil, oss.AddParam("uploadId", opt.MultipartID))
	}
	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			return nil, services.PairUnsupportedError{Pair: ps.WithObjectMode(opt.ObjectMode)}
		}
		key += "/"
	}
	return s.signRequest(ctx, key, oss.HTTPDelete, expire, nil, nil)
}

func (s *Storage) querySignHTTPCreateMultipart(ctx context.Context, path string, expire time.Duration, opt pairStorageQuerySignHTTPCreateMultipart) (*http.Request, error) {
	h := make(http.Header)
	if opt.HasContentType {
		h.Set("Content-Type", opt.ContentType)
	}
	if opt.HasStorageClass {
		h.Set(oss.HTTPHeaderOssStorageClass, opt.StorageClass)
	}
	return s.signRequest(ctx, s.getAbsPath(path), oss.HTTPPost, expire, h, nil, oss.AddParam("uploads", ""))
}

func (s *Storage) querySignHTTPWriteMultipart(ctx context.Context, o *types.Object, size int64, index int, expire time.Duration, opt pairStorageQuerySignHTTPWriteMultipart) (*http.Request, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return nil, err
	}
	if index < 0 || index >= multipartNumberMaximum || size < 0 || size > multipartSizeMaximum {
		return nil, services.ErrRestrictionDissatisfied
	}
	h := make(http.Header)
	if opt.HasContentMd5 {
		h.Set("Content-MD5", opt.ContentMd5)
	}
	req, err := s.signRequest(ctx, o.ID, oss.HTTPPut, expire, h, nil, oss.AddParam("uploadId", id), oss.AddParam("partNumber", strconv.Itoa(index+1)))
	if err != nil {
		return nil, err
	}
	req.ContentLength = size
	return req, nil
}

func (s *Storage) querySignHTTPListMultipart(ctx context.Context, o *types.Object, expire time.Duration, opt pairStorageQuerySignHTTPListMultipart) (*http.Request, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return nil, err
	}
	marker, err := continuation.PartNumber(opt.ContinuationToken, multipartNumberMaximum)
	if err != nil {
		return nil, err
	}
	opts := []oss.Option{oss.AddParam("uploadId", id)}
	if marker != 0 {
		opts = append(opts, oss.PartNumberMarker(marker))
	}
	return s.signRequest(ctx, o.ID, oss.HTTPGet, expire, nil, nil, opts...)
}

func (s *Storage) querySignHTTPCompleteMultipart(ctx context.Context, o *types.Object, parts []*types.Part, expire time.Duration, _ pairStorageQuerySignHTTPCompleteMultipart) (*http.Request, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return nil, err
	}
	sorted, err := multipart.Sorted(parts, multipartNumberMaximum, 0, multipartSizeMaximum)
	if err != nil {
		return nil, err
	}
	var manifest struct {
		XMLName xml.Name         `xml:"CompleteMultipartUpload"`
		Parts   []oss.UploadPart `xml:"Part"`
	}
	for _, p := range sorted {
		manifest.Parts = append(manifest.Parts, oss.UploadPart{PartNumber: p.Index + 1, ETag: p.ETag})
	}
	body, err := xml.Marshal(manifest)
	if err != nil {
		return nil, err
	}
	return s.signRequest(ctx, o.ID, oss.HTTPPost, expire, http.Header{"Content-Type": {"application/xml"}}, bytes.NewReader(body), oss.AddParam("uploadId", id))
}
