// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package qingstor

import (
	"context"
	"net/http"
	"time"

	"github.com/qingstor/qingstor-sdk-go/v4/request"
	"github.com/qingstor/qingstor-sdk-go/v4/service"

	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/pkg/multipart"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// The SDK's Bucket interface exposes execution but not request builders.
func (s *Storage) signingBucket() *service.Bucket {
	return &service.Bucket{Config: s.config, Properties: s.properties}
}

func signRequest(ctx context.Context, expire time.Duration, r *request.Request, err error) (*http.Request, error) {
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if expire < time.Second {
		return nil, services.ErrRestrictionDissatisfied
	}
	if err := r.BuildWithContext(ctx); err != nil {
		return nil, err
	}
	if err := r.SignQuery(int(expire / time.Second)); err != nil {
		return nil, err
	}
	return r.HTTPRequest, nil
}

func (s *Storage) querySignHTTPDelete(ctx context.Context, path string, expire time.Duration, opt pairStorageQuerySignHTTPDelete) (*http.Request, error) {
	key := s.getAbsPath(path)
	if opt.HasMultipartID {
		if opt.MultipartID == "" {
			return nil, services.ErrRestrictionDissatisfied
		}
		r, _, err := s.signingBucket().AbortMultipartUploadRequest(key, &service.AbortMultipartUploadInput{UploadID: &opt.MultipartID})
		return signRequest(ctx, expire, r, err)
	}
	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			return nil, services.PairUnsupportedError{Pair: ps.WithObjectMode(opt.ObjectMode)}
		}
		key += "/"
	}
	r, _, err := s.signingBucket().DeleteObjectRequest(key)
	return signRequest(ctx, expire, r, err)
}

func (s *Storage) querySignHTTPCreateMultipart(ctx context.Context, path string, expire time.Duration, _ pairStorageQuerySignHTTPCreateMultipart) (*http.Request, error) {
	r, _, err := s.signingBucket().InitiateMultipartUploadRequest(s.getAbsPath(path), &service.InitiateMultipartUploadInput{})
	return signRequest(ctx, expire, r, err)
}

func (s *Storage) querySignHTTPWriteMultipart(ctx context.Context, o *types.Object, size int64, index int, expire time.Duration, opt pairStorageQuerySignHTTPWriteMultipart) (*http.Request, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return nil, err
	}
	if index < multipartNumberMinimum || index > multipartNumberMaximum || size < 0 || size > multipartSizeMaximum {
		return nil, services.ErrRestrictionDissatisfied
	}
	input := &service.UploadMultipartInput{UploadID: &id, PartNumber: &index, ContentLength: &size}
	if opt.HasContentMd5 {
		input.ContentMD5 = &opt.ContentMd5
	}
	r, _, err := s.signingBucket().UploadMultipartRequest(o.ID, input)
	return signRequest(ctx, expire, r, err)
}

func (s *Storage) querySignHTTPListMultipart(ctx context.Context, o *types.Object, expire time.Duration, _ pairStorageQuerySignHTTPListMultipart) (*http.Request, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return nil, err
	}
	r, _, err := s.signingBucket().ListMultipartRequest(o.ID, &service.ListMultipartInput{UploadID: &id})
	return signRequest(ctx, expire, r, err)
}

func (s *Storage) querySignHTTPCompleteMultipart(ctx context.Context, o *types.Object, parts []*types.Part, expire time.Duration, _ pairStorageQuerySignHTTPCompleteMultipart) (*http.Request, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return nil, err
	}
	sorted, err := multipart.Sorted(parts, multipartNumberMaximum+1, 0, multipartSizeMaximum)
	if err != nil {
		return nil, err
	}
	input := &service.CompleteMultipartUploadInput{UploadID: &id}
	for _, p := range sorted {
		input.ObjectParts = append(input.ObjectParts, &service.ObjectPartType{PartNumber: &p.Index, Size: &p.Size, Etag: &p.ETag})
	}
	r, _, err := s.signingBucket().CompleteMultipartUploadRequest(o.ID, input)
	return signRequest(ctx, expire, r, err)
}
