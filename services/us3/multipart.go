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
package us3

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/pkg/multipart"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

const (
	partSize = 8 << 20
	maxParts = 10000
)

func (s *Storage) createMultipart(ctx context.Context, path string, opt pairStorageCreateMultipart) (*types.Object, error) {
	key := s.key(path)
	in := &s3.CreateMultipartUploadInput{Bucket: &s.bucket, Key: &key}
	if opt.HasContentType {
		in.ContentType = &opt.ContentType
	}
	out, err := s.client.objects.CreateMultipartUpload(ctx, in)
	if err != nil {
		return nil, err
	}
	if aws.ToString(out.UploadId) == "" {
		return nil, services.ErrUnexpected
	}
	return multipart.Object(s, path, key, *out.UploadId), nil
}

func (s *Storage) uploads(ctx context.Context, prefix, token string) (*types.ObjectIterator, error) {
	key, id, err := continuation.UploadMarkers(token)
	if err != nil {
		return nil, err
	}
	in := &s3.ListMultipartUploadsInput{Bucket: &s.bucket, Prefix: &prefix}
	if key != "" {
		in.KeyMarker = &key
	}
	if id != "" {
		in.UploadIdMarker = &id
	}
	return types.NewObjectIterator(ctx, func(ctx context.Context, page *types.ObjectPage) error {
		out, err := s.client.objects.ListMultipartUploads(ctx, in)
		if err != nil {
			return s.formatError("list", err, prefix)
		}
		for _, item := range out.Uploads {
			key, id := aws.ToString(item.Key), aws.ToString(item.UploadId)
			if key == "" || id == "" || !strings.HasPrefix(key, prefix) {
				return services.ErrUnexpected
			}
			page.Data = append(page.Data, multipart.Object(s, s.relative(key), key, id))
		}
		if !aws.ToBool(out.IsTruncated) {
			return types.IterateDone
		}
		if err := continuation.AdvanceUpload(&key, &id, aws.ToString(out.NextKeyMarker), aws.ToString(out.NextUploadIdMarker)); err != nil {
			return err
		}
		in.KeyMarker, in.UploadIdMarker = out.NextKeyMarker, out.NextUploadIdMarker
		return nil
	}, continuation.TokenFunc(func() string { return continuation.UploadToken(key, id) })), nil
}

func (s *Storage) writeMultipart(ctx context.Context, o *types.Object, r io.Reader, size int64, index int, opt pairStorageWriteMultipart) (n int64, p *types.Part, err error) {
	id, err := multipart.ID(o)
	if err != nil {
		return 0, nil, err
	}
	if index < 0 || index >= maxParts {
		return 0, nil, services.ErrRestrictionDissatisfied
	}
	body, err := multipart.Prepare(ctx, r, size, partSize, opt.IoCallback)
	if err != nil {
		return 0, nil, err
	}
	defer func() { err = errors.Join(err, body.Close()) }()
	out, err := s.client.objects.UploadPart(ctx, &s3.UploadPartInput{
		Bucket: &s.bucket, Key: &o.ID, UploadId: &id, PartNumber: aws.Int32(int32(index + 1)), Body: body, ContentLength: &size,
	})
	if err != nil {
		return 0, nil, err
	}
	if aws.ToString(out.ETag) == "" {
		return 0, nil, services.ErrUnexpected
	}
	return size, &types.Part{Index: index, Size: size, ETag: *out.ETag}, nil
}

func (s *Storage) listMultipart(ctx context.Context, o *types.Object, opt pairStorageListMultipart) (*types.PartIterator, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return nil, err
	}
	in := &s3.ListPartsInput{Bucket: &s.bucket, Key: &o.ID, UploadId: &id}
	marker, err := continuation.PartNumber(opt.ContinuationToken, maxParts)
	if err != nil {
		return nil, err
	}
	if marker != 0 {
		in.PartNumberMarker = &opt.ContinuationToken
	}
	return types.NewPartIterator(ctx, func(ctx context.Context, page *types.PartPage) error {
		out, err := s.client.objects.ListParts(ctx, in)
		if err != nil {
			return s.formatError("list_multipart", err, o.Path)
		}
		for _, item := range out.Parts {
			number := int(aws.ToInt32(item.PartNumber))
			if number <= marker || number > maxParts || item.Size == nil || *item.Size < 0 || *item.Size > partSize || aws.ToString(item.ETag) == "" {
				return services.ErrUnexpected
			}
			page.Data = append(page.Data, &types.Part{Index: number - 1, Size: *item.Size, ETag: *item.ETag})
		}
		if !aws.ToBool(out.IsTruncated) {
			return types.IterateDone
		}
		next, err := continuation.PartNumber(aws.ToString(out.NextPartNumberMarker), maxParts)
		if err != nil || next <= marker {
			return io.ErrNoProgress
		}
		marker = next
		in.PartNumberMarker = out.NextPartNumberMarker
		return nil
	}, continuation.TokenFunc(func() string { return strconv.Itoa(marker) })), nil
}

func (s *Storage) completeMultipart(ctx context.Context, o *types.Object, parts []*types.Part, opt pairStorageCompleteMultipart) error {
	id, err := multipart.ID(o)
	if err != nil {
		return err
	}
	sorted, err := multipart.Sorted(parts, maxParts, partSize, partSize)
	if err != nil {
		return err
	}
	var total int64
	selected := make([]s3types.CompletedPart, len(sorted))
	for i, p := range sorted {
		selected[i] = s3types.CompletedPart{PartNumber: aws.Int32(int32(p.Index + 1)), ETag: &p.ETag}
		total += p.Size
	}
	out, err := s.client.objects.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket: &s.bucket, Key: &o.ID, UploadId: &id, MultipartUpload: &s3types.CompletedMultipartUpload{Parts: selected},
	})
	if err != nil {
		return err
	}
	o.Mode = types.ModeRead
	o.SetContentLength(total)
	if out.ETag != nil {
		o.SetEtag(*out.ETag)
	}
	return nil
}
