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
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/pkg/multipart"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

const maxWriteSize = 1 << 30

func (s *Storage) metadata(opt pairStorageMetadata) *types.StorageMeta {
	m := types.NewStorageMeta()
	m.Service, m.Name, m.WorkDir = Type, s.bucket, "/"+s.prefix
	m.SetLocation(s.client.region)
	m.SetWriteSizeMaximum(maxWriteSize)
	m.SetMultipartSizeMinimum(partSize)
	m.SetMultipartNumberMaximum(maxParts)
	m.SetMultipartSizeMaximum(partSize)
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
	var err error
	if opt.HasMultipartID {
		if opt.MultipartID == "" {
			return services.ErrRestrictionDissatisfied
		}
		_, err = s.client.objects.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{Bucket: &s.bucket, Key: &key, UploadId: &opt.MultipartID})
	} else {
		if opt.ObjectMode.IsDir() {
			if !s.features.VirtualDir {
				return services.ErrObjectModeInvalid
			}
			key = strings.TrimSuffix(key, "/") + "/"
		}
		_, err = s.client.objects.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &key})
	}
	// Only the requested object or upload may be absent. A wrong bucket
	// must remain visible to the caller.
	var api smithy.APIError
	if errors.As(err, &api) && (api.ErrorCode() == "NoSuchKey" || api.ErrorCode() == "NoSuchUpload") {
		return nil
	}
	return err
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (*types.Object, error) {
	if opt.HasMultipartID {
		if opt.MultipartID == "" {
			return nil, services.ErrRestrictionDissatisfied
		}
		key := s.key(path)
		_, err := s.client.objects.ListParts(ctx, &s3.ListPartsInput{Bucket: &s.bucket, Key: &key, UploadId: &opt.MultipartID, MaxParts: aws.Int32(1)})
		if err != nil {
			return nil, err
		}
		return multipart.Object(s, path, key, opt.MultipartID), nil
	}
	if opt.ObjectMode.IsDir() && !s.features.VirtualDir {
		return nil, services.ErrObjectModeInvalid
	}
	o := s.object(path, opt.ObjectMode.IsDir(), true)
	out, err := s.client.objects.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &s.bucket, Key: &o.ID})
	if err != nil {
		return nil, err
	}
	if out.ContentLength != nil {
		o.SetContentLength(*out.ContentLength)
	}
	if out.ContentType != nil {
		o.SetContentType(*out.ContentType)
	}
	if out.ETag != nil {
		o.SetEtag(*out.ETag)
	}
	if out.LastModified != nil {
		o.SetLastModified(*out.LastModified)
	}
	return o, nil
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (*types.ObjectIterator, error) {
	prefix := s.key(path)
	if opt.ListMode.IsPart() {
		return s.uploads(ctx, prefix, opt.ContinuationToken)
	}
	in := &s3.ListObjectsV2Input{Bucket: &s.bucket, Prefix: &prefix, MaxKeys: aws.Int32(200)}
	if opt.ContinuationToken != "" {
		in.ContinuationToken = &opt.ContinuationToken
	}
	if opt.ListMode.IsDir() {
		in.Delimiter = aws.String("/")
		if prefix != "" && !strings.HasSuffix(prefix, "/") {
			prefix += "/"
		}
	} else if opt.HasListMode && !opt.ListMode.IsPrefix() {
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}
	return types.NewObjectIterator(ctx, func(ctx context.Context, page *types.ObjectPage) error {
		out, err := s.client.objects.ListObjectsV2(ctx, in)
		if err != nil {
			return s.formatError("list", err, path)
		}
		for _, p := range out.CommonPrefixes {
			if p.Prefix == nil || !strings.HasPrefix(*p.Prefix, prefix) {
				return services.ErrUnexpected
			}
			page.Data = append(page.Data, s.object(s.relative(*p.Prefix), true, true))
		}
		for _, item := range out.Contents {
			if item.Key == nil || !strings.HasPrefix(*item.Key, prefix) {
				return services.ErrUnexpected
			}
			if opt.ListMode.IsDir() && *item.Key == prefix {
				continue
			}
			dir := s.features.VirtualDir && strings.HasSuffix(*item.Key, "/")
			o := s.object(s.relative(*item.Key), dir, dir)
			if item.Size != nil {
				o.SetContentLength(*item.Size)
			}
			if item.ETag != nil {
				o.SetEtag(*item.ETag)
			}
			if item.LastModified != nil {
				o.SetLastModified(*item.LastModified)
			}
			page.Data = append(page.Data, o)
		}
		if !aws.ToBool(out.IsTruncated) {
			return types.IterateDone
		}
		if next := aws.ToString(out.NextContinuationToken); next == "" || next == aws.ToString(in.ContinuationToken) {
			return io.ErrNoProgress
		}
		in.ContinuationToken = out.NextContinuationToken
		return nil
	}, continuation.TokenFunc(func() string { return aws.ToString(in.ContinuationToken) })), nil
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	if w == nil || opt.Offset < 0 || opt.Size < 0 || opt.Size > 0 && opt.Offset > math.MaxInt64-(opt.Size-1) {
		return 0, services.ErrRestrictionDissatisfied
	}
	if opt.HasSize && opt.Size == 0 {
		return 0, ctx.Err()
	}
	in := &s3.GetObjectInput{Bucket: &s.bucket, Key: aws.String(s.key(path))}
	if opt.HasSize {
		in.Range = aws.String(fmt.Sprintf("bytes=%d-%d", opt.Offset, opt.Offset+(opt.Size-1)))
	} else if opt.Offset > 0 {
		in.Range = aws.String(fmt.Sprintf("bytes=%d-", opt.Offset))
	}
	out, err := s.client.objects.GetObject(ctx, in)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, out.Body.Close()) }()
	if in.Range != nil && !strings.HasPrefix(aws.ToString(out.ContentRange), fmt.Sprintf("bytes %d-", opt.Offset)) {
		return 0, services.ErrUnexpected
	}
	var r io.Reader = out.Body
	if opt.HasSize {
		r = io.LimitReader(r, opt.Size)
	}
	if opt.IoCallback != nil {
		w = iowrap.CallbackWriter(w, opt.IoCallback)
	}
	return io.Copy(w, r)
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	body, err := multipart.Prepare(ctx, r, size, maxWriteSize, opt.IoCallback)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, body.Close()) }()
	in := &s3.PutObjectInput{Bucket: &s.bucket, Key: aws.String(s.key(path)), Body: body, ContentLength: &size}
	if opt.HasContentType {
		in.ContentType = &opt.ContentType
	}
	if _, err = s.client.objects.PutObject(ctx, in); err != nil {
		return 0, err
	}
	return size, nil
}
