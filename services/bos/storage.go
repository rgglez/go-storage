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
package bos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/baidubce/bce-sdk-go/bce"
	"github.com/baidubce/bce-sdk-go/services/bos/api"

	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/pkg/multipart"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) create(path string, opt pairStorageCreate) (o *types.Object) {
	if opt.HasMultipartID {
		return multipart.Object(s, path, s.getAbsPath(path), opt.MultipartID)
	}

	rp := s.getAbsPath(path)

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			return
		}

		rp += "/"
		o = s.newObject(true)
		o.Mode |= types.ModeDir
	} else {
		o = s.newObject(false)
		o.Mode |= types.ModeRead
	}
	o.ID = rp
	o.Path = path

	return o
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) (err error) {
	if opt.HasMultipartID {
		return s.abort(ctx, s.getAbsPath(path), opt.MultipartID)
	}

	rp := s.getAbsPath(path)

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			err = services.PairUnsupportedError{Pair: ps.WithObjectMode(opt.ObjectMode)}
			return
		}
		rp += "/"
	}

	if err := acquireSDK(ctx); err != nil {
		return err
	}
	defer releaseSDK()
	err = s.client.DeleteObject(s.bucket, rp)
	if err != nil {
		if e, ok := err.(*bce.BceServiceError); ok && e.Code == "NoSuchKey" {
			// bos DeleteObject is not idempotent, so we need to check object_not_exists error.
			//
			// - [GSP-46](https://github.com/rgglez/specs/blob/master/rfcs/46-idempotent-delete.md)
			// - https://cloud.baidu.com/doc/BOS/s/bkc5tsslq
			err = nil
		} else {
			return err
		}
	}

	return nil
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	if opt.ListMode.IsPart() {
		if opt.ContinuationToken != "" {
			return nil, types.ErrInvalidContinuationToken
		}
		return s.uploads(ctx, s.getAbsPath(path))
	}

	if !opt.HasListMode {
		// Support `ListModePrefix` as the default `ListMode`.
		// ref: [GSP-46](https://github.com/rgglez/go-storage/blob/master/docs/rfcs/654-unify-list-behavior.md)
		opt.ListMode = types.ListModePrefix
	}

	if opt.ListMode.IsDir() {
		if path != "" && !strings.HasSuffix(path, "/") {
			path += "/"
		}
	}

	input := &objectPageStatus{
		marker:  opt.ContinuationToken,
		maxKeys: 200,
		prefix:  s.getAbsPath(path),
	}

	var nextFn types.NextObjectFunc

	switch {
	case opt.ListMode.IsDir():
		input.delimiter = "/"
		nextFn = s.nextObjectPageByDir
	case opt.ListMode.IsPrefix():
		nextFn = s.nextObjectPageByPrefix
	default:
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}

	return types.NewObjectIterator(ctx, nextFn, input), nil
}

func (s *Storage) metadata(opt pairStorageMetadata) (meta *types.StorageMeta) {
	meta = types.NewStorageMeta()
	meta.Name = s.bucket
	meta.WorkDir = s.workDir
	meta.SetAppendSizeMaximum(writeSizeMaximum)
	meta.SetMultipartNumberMaximum(maxParts)
	meta.SetMultipartSizeMaximum(maxPartSize)
	meta.SetMultipartSizeMinimum(minPartSize)
	return meta
}

func (s *Storage) nextObjectPageByDir(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)

	listArgs := &api.ListObjectsArgs{
		Delimiter: input.delimiter,
		MaxKeys:   input.maxKeys,
		Prefix:    input.prefix,
		Marker:    input.marker,
	}

	if err := acquireSDK(ctx); err != nil {
		return err
	}
	defer releaseSDK()
	output, err := s.client.ListObjects(s.bucket, listArgs)
	if err != nil {
		return err
	}

	for _, v := range output.CommonPrefixes {
		o := s.newObject(true)
		o.ID = v.Prefix
		o.Path = s.getRelPath(v.Prefix)
		o.Mode |= types.ModeDir

		page.Data = append(page.Data, o)
	}

	for _, v := range output.Contents {
		o, err := s.formatFileObject(v)
		if err != nil {
			return err
		}

		page.Data = append(page.Data, o)
	}

	if !output.IsTruncated {
		return types.IterateDone
	}

	return continuation.Advance(&input.marker, output.NextMarker)
}

func (s *Storage) nextObjectPageByPrefix(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)

	listArgs := &api.ListObjectsArgs{
		Delimiter: input.delimiter,
		MaxKeys:   input.maxKeys,
		Prefix:    input.prefix,
		Marker:    input.marker,
	}

	if err := acquireSDK(ctx); err != nil {
		return err
	}
	defer releaseSDK()
	output, err := s.client.ListObjects(s.bucket, listArgs)
	if err != nil {
		return err
	}

	for _, v := range output.Contents {
		o, err := s.formatFileObject(v)
		if err != nil {
			return err
		}

		page.Data = append(page.Data, o)
	}

	if !output.IsTruncated {
		return types.IterateDone
	}

	return continuation.Advance(&input.marker, output.NextMarker)
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	rp := s.getAbsPath(path)

	var ranges []int64
	if opt.HasSize {
		ranges = []int64{opt.Offset, opt.Offset + opt.Size - 1}
	} else if opt.HasOffset {
		ranges = []int64{opt.Offset}
	}
	if err := acquireSDK(ctx); err != nil {
		return 0, err
	}
	output, err := s.client.GetObject(s.bucket, rp, nil, ranges...)
	releaseSDK()
	if err != nil {
		return 0, err
	}

	defer func() {
		if closeErr := output.Body.Close(); err == nil {
			err = closeErr
		}
	}()
	rc := output.Body
	if opt.HasIoCallback {
		rc = iowrap.CallbackReadCloser(rc, opt.IoCallback)
	}

	return io.Copy(w, rc)
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	if opt.HasMultipartID {
		return s.statUpload(ctx, path, opt.MultipartID)
	}

	rp := s.getAbsPath(path)

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			err = services.PairUnsupportedError{Pair: ps.WithObjectMode(opt.ObjectMode)}
			return nil, err
		}

		rp += "/"
	}

	if err := acquireSDK(ctx); err != nil {
		return nil, err
	}
	defer releaseSDK()
	output, err := s.client.GetObjectMeta(s.bucket, rp)
	if err != nil {
		return nil, err
	}

	o = s.newObject(true)
	o.ID = rp
	o.Path = path

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		o.Mode |= types.ModeDir
	} else {
		o.Mode |= types.ModeRead
	}

	o.SetContentLength(output.ContentLength)
	// Last-Modified returns a format of :
	// Fri, 28 Jan 2011 20:10:32 GMT
	// ref:https://cloud.baidu.com/doc/BOS/s/xkc5pcmcj#%E7%A4%BA%E4%BE%8B
	lastModified, err := time.Parse(time.RFC1123, output.LastModified)
	if err != nil {
		return nil, err
	}
	o.SetLastModified(lastModified)

	if output.ContentType != "" {
		o.SetContentType(output.ContentType)
	}
	if output.ETag != "" {
		o.SetEtag(output.ETag)
	}

	var sm ObjectSystemMetadata
	if v := output.StorageClass; v != "" {
		sm.StorageClass = v
	}

	o.SetSystemMetadata(sm)

	return
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	if size > writeSizeMaximum {
		err = fmt.Errorf("size limit exceeded: %w", services.ErrRestrictionDissatisfied)
		return 0, err
	}

	// According to GSP-751, we should allow the user to pass in a nil io.Reader.
	// ref: https://github.com/rgglez/go-storage/blob/master/docs/rfcs/751-write-empty-file-behavior.md
	if r == nil && size != 0 {
		return 0, fmt.Errorf("reader is nil but size is not 0")
	}

	rp := s.getAbsPath(path)

	if opt.HasIoCallback {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}

	body, err := bce.NewBodyFromSizedReader(r, size)
	if err != nil {
		return 0, err
	}
	putArgs := &api.PutObjectArgs{
		ContentLength: size,
	}

	if opt.HasContentMd5 {
		putArgs.ContentMD5 = opt.ContentMd5
	}
	if opt.HasContentType {
		putArgs.ContentType = opt.ContentType
	}
	if opt.HasStorageClass {
		putArgs.StorageClass = opt.StorageClass
	}

	if err := acquireSDK(ctx); err != nil {
		return 0, err
	}
	defer releaseSDK()
	_, err = s.client.PutObject(s.bucket, rp, body, putArgs)
	if err != nil {
		return 0, err
	}

	return size, nil
}

const (
	maxParts    = 10000
	minPartSize = 100 << 10
	maxPartSize = 5 << 30
)

func (s *Storage) createMultipart(ctx context.Context, path string, opt pairStorageCreateMultipart) (*types.Object, error) {
	key := s.getAbsPath(path)
	if key == "" {
		return nil, services.ErrRestrictionDissatisfied
	}
	if err := acquireSDK(ctx); err != nil {
		return nil, err
	}
	defer releaseSDK()
	result, err := s.uploadOperation().InitiateMultipartUpload(s.bucket, key, opt.ContentType, &api.InitiateMultipartUploadArgs{StorageClass: opt.StorageClass})
	if err != nil {
		return nil, err
	}
	if result.UploadId == "" {
		return nil, fmt.Errorf("BOS returned an empty upload ID")
	}
	return multipart.Object(s, path, key, result.UploadId), nil
}

func (s *Storage) abort(ctx context.Context, key, id string) error {
	if id == "" || key == "" {
		return services.ErrRestrictionDissatisfied
	}
	if err := acquireSDK(ctx); err != nil {
		return err
	}
	defer releaseSDK()
	err := s.client.AbortMultipartUpload(s.bucket, key, id)
	var e *bce.BceServiceError
	if errors.As(err, &e) && (e.Code == "NoSuchUpload" || e.Code == "NoSuchKey") {
		return nil
	}
	return err
}

func (s *Storage) statUpload(ctx context.Context, path, id string) (*types.Object, error) {
	key := s.getAbsPath(path)
	if id == "" || key == "" {
		return nil, services.ErrRestrictionDissatisfied
	}
	if err := acquireSDK(ctx); err != nil {
		return nil, err
	}
	defer releaseSDK()
	if _, err := s.client.ListParts(s.bucket, key, id, &api.ListPartsArgs{MaxParts: 1}); err != nil {
		return nil, err
	}
	return multipart.Object(s, path, key, id), nil
}

type bodyCallback func([]byte)

func bosBody(ctx context.Context, r io.Reader, size int64, callback bodyCallback, md5 string) (*bce.Body, io.Closer, error) {
	if md5 != "" {
		if _, err := multipart.MD5(md5); err != nil {
			return nil, nil, err
		}
	}
	input, err := multipart.Prepare(ctx, r, size, maxPartSize, callback)
	if err != nil {
		return nil, nil, err
	}
	var body *bce.Body
	if file, ok := input.(multipart.FilePart); ok {
		body, err = bce.NewBodyFromSectionFile(file.File, 0, size)
	} else {
		body, err = bce.NewBodyFromSizedReader(input, size)
	}
	if err == nil && md5 != "" && body.ContentMD5() != md5 {
		err = fmt.Errorf("content MD5 mismatch: %w", services.ErrRestrictionDissatisfied)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		input.Close()
		return nil, nil, err
	}
	return body, input, nil
}

func (s *Storage) writeMultipart(ctx context.Context, o *types.Object, r io.Reader, size int64, index int, opt pairStorageWriteMultipart) (int64, *types.Part, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return 0, nil, err
	}
	if index < 0 || index >= maxParts {
		return 0, nil, services.ErrRestrictionDissatisfied
	}
	body, input, err := bosBody(ctx, r, size, opt.IoCallback, opt.ContentMd5)
	if err != nil {
		return 0, nil, err
	}
	defer input.Close()
	if err := acquireSDK(ctx); err != nil {
		return 0, nil, err
	}
	defer releaseSDK()
	etag, err := s.uploadOperation().BasicUploadPart(s.bucket, o.ID, id, index+1, body)
	if err != nil {
		return 0, nil, err
	}
	if etag == "" {
		return size, nil, fmt.Errorf("BOS returned an empty ETag")
	}
	return size, &types.Part{Index: index, Size: size, ETag: etag}, nil
}

func (s *Storage) listMultipart(ctx context.Context, o *types.Object, opt pairStorageListMultipart) (*types.PartIterator, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return nil, err
	}
	key := o.ID
	marker, err := continuation.PartNumber(opt.ContinuationToken, maxParts)
	if err != nil {
		return nil, err
	}
	return types.NewPartIterator(ctx, func(ctx context.Context, page *types.PartPage) error {
		if err := acquireSDK(ctx); err != nil {
			return err
		}
		defer releaseSDK()
		args := &api.ListPartsArgs{MaxParts: 1000}
		if marker > 0 {
			args.PartNumberMarker = strconv.Itoa(marker)
		}
		result, err := s.client.ListParts(s.bucket, key, id, args)
		if err != nil {
			return formatError(err)
		}
		for _, p := range result.Parts {
			if p.PartNumber <= marker || p.PartNumber > maxParts || p.ETag == "" {
				return fmt.Errorf("invalid BOS part %d", p.PartNumber)
			}
			page.Data = append(page.Data, &types.Part{Index: p.PartNumber - 1, ETag: p.ETag, Size: int64(p.Size)})
		}
		if !result.IsTruncated {
			return types.IterateDone
		}
		if result.NextPartNumberMarker <= marker || result.NextPartNumberMarker >= maxParts {
			return io.ErrNoProgress
		}
		marker = result.NextPartNumberMarker
		return nil
	}, continuation.TokenFunc(func() string { return strconv.Itoa(marker) })), nil
}

func (s *Storage) uploads(ctx context.Context, prefix string) (*types.ObjectIterator, error) {
	args := &api.ListMultipartUploadsArgs{Prefix: prefix, MaxUploads: 1000}
	return types.NewObjectIterator(ctx, func(ctx context.Context, page *types.ObjectPage) error {
		if err := acquireSDK(ctx); err != nil {
			return err
		}
		defer releaseSDK()
		result, err := s.client.ListMultipartUploads(s.bucket, args)
		if err != nil {
			return formatError(err)
		}
		for _, u := range result.Uploads {
			if u.Key == "" || u.UploadId == "" {
				return fmt.Errorf("invalid BOS upload")
			}
			page.Data = append(page.Data, multipart.Object(s, s.getRelPath(u.Key), u.Key, u.UploadId))
		}
		if !result.IsTruncated {
			return types.IterateDone
		}
		if result.NextKeyMarker <= args.KeyMarker {
			return io.ErrNoProgress
		}
		args.KeyMarker = result.NextKeyMarker
		return nil
	}, nil), nil
}

func (s *Storage) completeMultipart(ctx context.Context, o *types.Object, parts []*types.Part, opt pairStorageCompleteMultipart) error {
	id, err := multipart.ID(o)
	if err != nil {
		return err
	}
	ordered, err := multipart.Sorted(parts, maxParts, minPartSize, maxPartSize)
	if err != nil {
		return err
	}
	args := &api.CompleteMultipartUploadArgs{}
	for _, p := range ordered {
		args.Parts = append(args.Parts, api.UploadInfoType{PartNumber: p.Index + 1, ETag: p.ETag})
	}
	if err := acquireSDK(ctx); err != nil {
		return err
	}
	defer releaseSDK()
	result, err := s.uploadOperation().CompleteMultipartUploadFromStruct(s.bucket, o.ID, id, args)
	if err != nil {
		return err
	}
	o.Mode = types.ModeRead
	if result.ETag != "" {
		o.SetEtag(result.ETag)
	}
	return nil
}

func (s *Storage) createAppend(ctx context.Context, path string, opt pairStorageCreateAppend) (*types.Object, error) {
	key := s.getAbsPath(path)
	if key == "" {
		return nil, services.ErrRestrictionDissatisfied
	}
	empty, err := bce.NewBodyFromBytes(nil)
	if err != nil {
		return nil, err
	}
	// Only creation omits offset. BOS replaces the previous object in this request.
	if err := acquireSDK(ctx); err != nil {
		return nil, err
	}
	defer releaseSDK()
	_, err = s.uploadOperation().AppendObject(s.bucket, key, empty, &api.AppendObjectArgs{ContentType: opt.ContentType})
	if err != nil {
		return nil, err
	}
	o := s.newObject(true)
	o.ID, o.Path, o.Mode = key, path, types.ModeAppend
	return o.SetAppendOffset(0), nil
}

// The SDK omits offset=0. Force an explicit offset before signing so a stale
// first write cannot truncate data that another writer has already appended.
type appendClient struct {
	bce.Client
	offset int64
}

func (c appendClient) SendRequest(req *bce.BceRequest, resp *bce.BceResponse) error {
	req.SetParam("offset", strconv.FormatInt(c.offset, 10))
	return c.Client.SendRequest(req, resp)
}

func (s *Storage) writeAppend(ctx context.Context, o *types.Object, r io.Reader, size int64, opt pairStorageWriteAppend) (int64, error) {
	if o == nil || !o.Mode.IsAppend() {
		return 0, services.ErrObjectModeInvalid
	}
	offset, ok := o.GetAppendOffset()
	if !ok || offset < 0 || o.ID == "" {
		return 0, services.ErrRestrictionDissatisfied
	}
	body, input, err := bosBody(ctx, r, size, opt.IoCallback, opt.ContentMd5)
	if err != nil {
		return 0, err
	}
	defer input.Close()
	if err := acquireSDK(ctx); err != nil {
		return 0, err
	}
	defer releaseSDK()
	c := s.uploadOperation()
	result, err := api.AppendObject(appendClient{c, offset}, s.bucket, o.ID, body, nil, c.BosContext)
	if err != nil {
		return 0, err
	}
	if result.NextAppendOffset != offset+size {
		return 0, fmt.Errorf("unexpected BOS append offset %d", result.NextAppendOffset)
	}
	o.SetAppendOffset(result.NextAppendOffset)
	return size, nil
}

func (s *Storage) commitAppend(ctx context.Context, o *types.Object, opt pairStorageCommitAppend) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if o == nil || !o.Mode.IsAppend() {
		return services.ErrObjectModeInvalid
	}
	// Each AppendObject is immediately visible.
	o.Mode = types.ModeRead
	return nil
}
