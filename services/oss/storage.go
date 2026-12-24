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
package oss

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"

	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/pkg/headers"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/pkg/multipart"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) commitAppend(ctx context.Context, o *types.Object, opt pairStorageCommitAppend) (err error) {
	// AppendObject stores the empty object and publishes each append. Nothing is left to do.
	return
}

func (s *Storage) completeMultipart(ctx context.Context, o *types.Object, parts []*types.Part, opt pairStorageCompleteMultipart) (err error) {
	imur := oss.InitiateMultipartUploadResult{
		Bucket:   s.bucket.BucketName,
		Key:      o.ID,
		UploadID: o.MustGetMultipartID(),
	}

	var uploadParts []oss.UploadPart
	for _, v := range parts {
		uploadParts = append(uploadParts, oss.UploadPart{
			// For user the `PartNumber` is zero-based. But for OSS, the effective `PartNumber` is [1, 10000].
			// Set PartNumber=v.Index+1 here to ensure pass in the effective `PartNumber` for `UploadPart`.
			PartNumber: v.Index + 1,
			ETag:       v.ETag,
		})
	}

	_, err = s.bucket.CompleteMultipartUpload(imur, uploadParts)
	if err != nil {
		return
	}

	o.Mode &= ^types.ModePart
	o.Mode |= types.ModeRead
	return
}

func (s *Storage) create(path string, opt pairStorageCreate) (o *types.Object) {
	rp := s.getAbsPath(path)

	// Handle create multipart object separately.
	if opt.HasMultipartID {
		o = s.newObject(true)
		o.Mode = types.ModePart
		o.SetMultipartID(opt.MultipartID)
	} else {
		if opt.HasObjectMode && opt.ObjectMode.IsDir() {
			if !s.features.VirtualDir {
				return
			}
			rp += "/"
			o = s.newObject(true)
			o.Mode = types.ModeDir
		} else {
			o = s.newObject(false)
			o.Mode = types.ModeRead
		}
	}
	o.ID = rp
	o.Path = path
	return o
}

func (s *Storage) createAppend(ctx context.Context, path string, opt pairStorageCreateAppend) (o *types.Object, err error) {
	rp := s.getAbsPath(path)

	// oss `append` doesn't support `overwrite`, so we need to check and delete the object if exists.
	// ref: [GSP-134](https://github.com/rgglez/go-storage/blob/master/docs/rfcs/134-write-behavior-consistency.md)
	isExist, err := s.bucket.IsObjectExist(rp)
	if err != nil {
		return
	}

	if isExist {
		err = s.bucket.DeleteObject(rp)
		if err != nil {
			return
		}
	}

	options := make([]oss.Option, 0, 2)
	options = append(options, oss.ContentLength(0))
	if opt.HasContentType {
		options = append(options, oss.ContentType(opt.ContentType))
	}
	if opt.HasStorageClass {
		options = append(options, oss.StorageClass(oss.StorageClassType(opt.StorageClass)))
	}
	if opt.HasServerSideEncryption {
		options = append(options, oss.ServerSideEncryption(opt.ServerSideEncryption))
	}

	offset, err := s.bucket.AppendObject(rp, nil, 0, options...)
	if err != nil {
		return
	}

	o = s.newObject(true)
	o.Mode = types.ModeRead | types.ModeAppend
	o.ID = rp
	o.Path = path
	o.SetAppendOffset(offset)
	// set metadata
	if opt.HasContentType {
		o.SetContentType(opt.ContentType)
	}
	var sm ObjectSystemMetadata
	if opt.HasStorageClass {
		sm.StorageClass = opt.StorageClass
	}
	if opt.HasServerSideEncryption {
		sm.ServerSideEncryption = opt.ServerSideEncryption
	}
	o.SetSystemMetadata(sm)

	return o, nil
}

func (s *Storage) createDir(ctx context.Context, path string, opt pairStorageCreateDir) (o *types.Object, err error) {
	if !s.features.VirtualDir {
		err = types.NewOperationNotImplementedError("create_dir")
		return
	}
	rp := s.getAbsPath(path)

	// Add `/` at the end of path to simulate directory.
	// ref: https://help.aliyun.com/document_detail/31978.html#title-gkg-amg-aes
	rp += "/"

	options := make([]oss.Option, 0)
	options = append(options, oss.ContentLength(0))
	if opt.HasStorageClass {
		options = append(options, oss.StorageClass(oss.StorageClassType(opt.StorageClass)))
	}

	err = s.bucket.PutObject(rp, nil, options...)
	if err != nil {
		return
	}

	o = s.newObject(true)
	o.Path = path
	o.ID = rp
	o.Mode |= types.ModeDir
	return
}

func (s *Storage) createLink(ctx context.Context, path string, target string, opt pairStorageCreateLink) (o *types.Object, err error) {
	rt := s.getAbsPath(target)
	rp := s.getAbsPath(path)

	// oss `symlink` supports `overwrite`, so we don't need to check if path exists.
	err = s.bucket.PutSymlink(rp, rt)
	if err != nil {
		return nil, err
	}

	o = s.newObject(true)
	o.ID = rp
	o.Path = path
	// oss does not have an absolute path, so when we call `getAbsPath`, it will remove the prefix `/`.
	// To ensure that the path matches the one the user gets, we should re-add `/` here.
	o.SetLinkTarget("/" + rt)
	o.Mode |= types.ModeLink

	return
}

func (s *Storage) createMultipart(ctx context.Context, path string, opt pairStorageCreateMultipart) (o *types.Object, err error) {
	rp := s.getAbsPath(path)

	options := make([]oss.Option, 0, 3)
	if opt.HasContentType {
		options = append(options, oss.ContentType(opt.ContentType))
	}
	if opt.HasStorageClass {
		options = append(options, oss.StorageClass(oss.StorageClassType(opt.StorageClass)))
	}
	if opt.HasServerSideEncryption {
		options = append(options, oss.ServerSideEncryption(opt.ServerSideEncryption))
	}
	if opt.HasServerSideDataEncryption {
		options = append(options, oss.ServerSideDataEncryption(opt.ServerSideDataEncryption))
	}
	if opt.HasServerSideEncryptionKeyID {
		options = append(options, oss.ServerSideEncryptionKeyID(opt.ServerSideEncryptionKeyID))
	}

	output, err := s.bucket.InitiateMultipartUpload(rp, options...)
	if err != nil {
		return
	}

	o = s.newObject(true)
	o.ID = rp
	o.Path = path
	o.Mode |= types.ModePart
	o.SetMultipartID(output.UploadID)

	return o, nil
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) (err error) {
	rp := s.getAbsPath(path)

	if opt.HasMultipartID {
		err = s.bucket.AbortMultipartUpload(oss.InitiateMultipartUploadResult{
			Bucket:   s.bucket.BucketName,
			Key:      rp,
			UploadID: opt.MultipartID,
		})
		if err != nil && checkError(err, responseCodeNoSuchUpload) {
			// Omit `NoSuchUpdate` error here
			// ref: [GSP-46](https://github.com/rgglez/specs/blob/master/rfcs/46-idempotent-delete.md)
			err = nil
		}
		if err != nil {
			return
		}
		return
	}

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			err = services.PairUnsupportedError{Pair: ps.WithObjectMode(opt.ObjectMode)}
			return
		}

		rp += "/"
	}

	// OSS DeleteObject is idempotent, so we don't need to check NoSuchKey error.
	//
	// References
	// - [GSP-46](https://github.com/rgglez/specs/blob/master/rfcs/46-idempotent-delete.md)
	// - https://help.aliyun.com/document_detail/31982.html
	err = s.bucket.DeleteObject(rp)
	if err != nil {
		return err
	}
	return nil
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	if !opt.HasListMode {
		// Support `ListModePrefix` as the default `ListMode`.
		// ref: [GSP-654](https://github.com/rgglez/go-storage/blob/master/docs/rfcs/654-unify-list-behavior.md)
		opt.ListMode = types.ListModePrefix
	}

	if opt.ListMode.IsDir() {
		if path != "" && !strings.HasSuffix(path, "/") {
			path += "/"
		}
	}

	input := &objectPageStatus{
		maxKeys: 200,
		marker:  opt.ContinuationToken,
		prefix:  s.getAbsPath(path),
	}

	var nextFn types.NextObjectFunc

	switch {
	case opt.ListMode.IsPart():
		input.uploads = true
		input.marker, input.partIdMarker, err = continuation.UploadMarkers(opt.ContinuationToken)
		if err != nil {
			return nil, err
		}
		nextFn = s.nextPartObjectPageByPrefix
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

func (s *Storage) listMultipart(ctx context.Context, o *types.Object, opt pairStorageListMultipart) (pi *types.PartIterator, err error) {
	id, err := multipart.ID(o)
	if err != nil {
		return nil, err
	}
	marker, err := continuation.PartNumber(opt.ContinuationToken, multipartNumberMaximum)
	if err != nil {
		return nil, err
	}
	input := &partPageStatus{
		partNumberMarker: marker,
		maxParts:         200,
		key:              o.ID,
		uploadId:         id,
	}

	return types.NewPartIterator(ctx, s.nextPartPage, input), nil
}

func (s *Storage) metadata(opt pairStorageMetadata) (meta *types.StorageMeta) {
	meta = types.NewStorageMeta()
	meta.Name = s.bucket.BucketName
	meta.WorkDir = s.workDir
	// set write restriction
	meta.SetWriteSizeMaximum(writeSizeMaximum)
	// set append restriction
	meta.SetAppendTotalSizeMaximum(appendTotalSizeMaximum)
	// set multipart restrictions
	meta.SetMultipartNumberMaximum(multipartNumberMaximum)
	meta.SetMultipartSizeMaximum(multipartSizeMaximum)
	meta.SetMultipartSizeMinimum(multipartSizeMinimum)
	return
}

// A truncated page containing only objects can resume after its last key
// when a compatible server omits NextMarker. Mixed pages need the server marker.
func advanceObjectMarker(input *objectPageStatus, output oss.ListObjectsResult) error {
	marker := output.NextMarker
	if marker == "" && len(output.CommonPrefixes) == 0 && len(output.Objects) != 0 {
		marker = output.Objects[len(output.Objects)-1].Key
		if marker <= input.marker {
			return io.ErrNoProgress
		}
	}
	return continuation.Advance(&input.marker, marker)
}

func (s *Storage) nextObjectPageByDir(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)

	output, err := s.bucket.ListObjects(
		oss.Marker(input.marker),
		oss.MaxKeys(input.maxKeys),
		oss.Prefix(input.prefix),
		oss.Delimiter(input.delimiter),
	)
	if err != nil {
		return err
	}

	for _, v := range output.CommonPrefixes {
		o := s.newObject(true)
		o.ID = v
		o.Path = s.getRelPath(v)
		o.Mode |= types.ModeDir

		page.Data = append(page.Data, o)
	}

	for _, v := range output.Objects {
		o, err := s.formatFileObject(v)
		if err != nil {
			return err
		}

		page.Data = append(page.Data, o)
	}

	if !output.IsTruncated {
		return types.IterateDone
	}

	return advanceObjectMarker(input, output)
}

func (s *Storage) nextObjectPageByPrefix(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)

	output, err := s.bucket.ListObjects(
		oss.Marker(input.marker),
		oss.MaxKeys(input.maxKeys),
		oss.Prefix(input.prefix),
	)
	if err != nil {
		return err
	}

	for _, v := range output.Objects {
		o, err := s.formatFileObject(v)
		if err != nil {
			return err
		}

		page.Data = append(page.Data, o)
	}

	if !output.IsTruncated {
		return types.IterateDone
	}

	return advanceObjectMarker(input, output)
}

func (s *Storage) nextPartObjectPageByPrefix(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)

	options := make([]oss.Option, 0, 5)
	options = append(options, oss.Delimiter(input.delimiter))
	options = append(options, oss.MaxUploads(input.maxKeys))
	options = append(options, oss.Prefix(input.prefix))
	options = append(options, oss.KeyMarker(input.marker))
	options = append(options, oss.UploadIDMarker(input.partIdMarker))

	output, err := s.bucket.ListMultipartUploads(options...)
	if err != nil {
		return err
	}

	for _, v := range output.Uploads {
		o := s.newObject(true)
		o.ID = v.Key
		o.Path = s.getRelPath(v.Key)
		o.Mode |= types.ModePart
		o.SetMultipartID(v.UploadID)

		page.Data = append(page.Data, o)
	}

	if !output.IsTruncated {
		return types.IterateDone
	}

	if output.NextKeyMarker == "" || (output.NextKeyMarker == input.marker && output.NextUploadIDMarker == input.partIdMarker) {
		return io.ErrNoProgress
	}
	input.marker = output.NextKeyMarker
	input.partIdMarker = output.NextUploadIDMarker
	return nil
}

func (s *Storage) nextPartPage(ctx context.Context, page *types.PartPage) error {
	input := page.Status.(*partPageStatus)

	imur := oss.InitiateMultipartUploadResult{
		Bucket:   s.bucket.BucketName,
		Key:      input.key,
		UploadID: input.uploadId,
	}

	options := make([]oss.Option, 0, 2)
	options = append(options, oss.MaxParts(input.maxParts))
	options = append(options, oss.PartNumberMarker(input.partNumberMarker))

	output, err := s.bucket.ListUploadedParts(imur, options...)
	if err != nil {
		return err
	}

	for _, v := range output.UploadedParts {
		p := &types.Part{
			// The returned `PartNumber` is [1, 10000].
			// Set Index=v.PartNumber-1 here to make the `PartNumber` zero-based for user.
			Index: v.PartNumber - 1,
			ETag:  v.ETag,
			Size:  int64(v.Size),
		}

		page.Data = append(page.Data, p)
	}

	if !output.IsTruncated {
		return types.IterateDone
	}

	partNumberMarker, err := continuation.PartNumber(output.NextPartNumberMarker, multipartNumberMaximum)
	if err != nil || partNumberMarker <= input.partNumberMarker {
		return io.ErrNoProgress
	}

	input.partNumberMarker = partNumberMarker
	return nil
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	rp := s.getAbsPath(path)

	options := make([]oss.Option, 0)
	if opt.HasOffset && !opt.HasSize {
		nr := fmt.Sprintf("%d-", opt.Offset)
		options = append(options, oss.NormalizedRange(nr))
	} else if !opt.HasOffset && opt.HasSize {
		options = append(options, oss.Range(0, opt.Size-1))
	} else if opt.HasOffset && opt.HasSize {
		options = append(options, oss.Range(opt.Offset, opt.Offset+opt.Size-1))
	}
	output, err := s.bucket.GetObject(rp, options...)
	if err != nil {
		return 0, err
	}
	defer output.Close()

	rc := output
	if opt.HasIoCallback {
		rc = iowrap.CallbackReadCloser(output, opt.IoCallback)
	}

	return io.Copy(w, rc)
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	rp := s.getAbsPath(path)

	if symlink, err := s.bucket.GetSymlink(rp); err == nil {
		// The path is a symlink.
		o = s.newObject(true)
		o.ID = rp
		o.Path = path

		target := symlink.Get(oss.HTTPHeaderOssSymlinkTarget)
		o.SetLinkTarget("/" + target)

		o.Mode |= types.ModeLink

		return o, nil
	}

	if opt.HasMultipartID {
		_, err = s.bucket.ListUploadedParts(oss.InitiateMultipartUploadResult{
			Bucket:   s.bucket.BucketName,
			Key:      rp,
			UploadID: opt.MultipartID,
		})
		if err != nil {
			return nil, err
		}

		o = s.newObject(true)
		o.ID = rp
		o.Path = path
		o.Mode |= types.ModePart
		o.SetMultipartID(opt.MultipartID)
		return o, nil
	}

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			err = services.PairUnsupportedError{Pair: ps.WithObjectMode(opt.ObjectMode)}
			return
		}

		rp += "/"
	}

	output, err := s.bucket.GetObjectMeta(rp)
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

	if v := output.Get(headers.ContentLength); v != "" {
		size, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, err
		}
		o.SetContentLength(size)
	}

	if v := output.Get(headers.LastModified); v != "" {
		lastModified, err := time.Parse(time.RFC1123, v)
		if err != nil {
			return nil, err
		}
		o.SetLastModified(lastModified)
	}

	// OSS advise us don't use Etag as Content-MD5.
	//
	// ref: https://help.aliyun.com/document_detail/31965.html
	if v := output.Get(headers.ETag); v != "" {
		o.SetEtag(v)
	}

	if v := output.Get(headers.ContentType); v != "" {
		o.SetContentType(v)
	}

	var sm ObjectSystemMetadata
	if v := output.Get(storageClassHeader); v != "" {
		sm.StorageClass = v
	}
	if v := output.Get(serverSideEncryptionHeader); v != "" {
		sm.ServerSideEncryption = v
	}
	if v := output.Get(serverSideEncryptionKeyIdHeader); v != "" {
		sm.ServerSideEncryptionKeyID = v
	}
	o.SetSystemMetadata(sm)

	return o, nil
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	if size > writeSizeMaximum {
		err = fmt.Errorf("size limit exceeded: %w", services.ErrRestrictionDissatisfied)
		return
	}

	// According to GSP-751, we should allow the user to pass in a nil io.Reader.
	// Since oss supports reader passed in as nil, we do not need to determine the case where the reader is nil and the size is 0.
	// ref: https://github.com/rgglez/go-storage/blob/master/docs/rfcs/751-write-empty-file-behavior.md
	if r == nil && size != 0 {
		return 0, fmt.Errorf("reader is nil but size is not 0")
	} else {
		r = io.LimitReader(r, size)
	}

	if opt.HasIoCallback {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}

	rp := s.getAbsPath(path)

	options := make([]oss.Option, 0, 9)
	options = append(options, oss.ContentLength(size))
	if opt.HasCacheControl {
		options = append(options, oss.CacheControl(opt.CacheControl))
	}
	if opt.HasContentDisposition {
		options = append(options, oss.ContentDisposition(opt.ContentDisposition))
	}
	if opt.HasContentEncoding {
		options = append(options, oss.ContentEncoding(opt.ContentEncoding))
	}
	if opt.HasContentLanguage {
		options = append(options, oss.ContentLanguage(opt.ContentLanguage))
	}
	if opt.HasContentMd5 {
		options = append(options, oss.ContentMD5(opt.ContentMd5))
	}
	if opt.HasContentType {
		options = append(options, oss.ContentType(opt.ContentType))
	}
	if opt.HasStorageClass {
		options = append(options, oss.StorageClass(oss.StorageClassType(opt.StorageClass)))
	}
	if opt.HasServerSideEncryption {
		options = append(options, oss.ServerSideEncryption(opt.ServerSideEncryption))
	}
	if opt.HasServerSideDataEncryption {
		options = append(options, oss.ServerSideDataEncryption(opt.ServerSideDataEncryption))
	}
	if opt.HasServerSideEncryptionKeyID {
		options = append(options, oss.ServerSideEncryptionKeyID(opt.ServerSideEncryptionKeyID))
	}

	err = s.bucket.PutObject(rp, r, options...)
	if err != nil {
		return
	}
	return size, nil
}

func (s *Storage) writeAppend(ctx context.Context, o *types.Object, r io.Reader, size int64, opt pairStorageWriteAppend) (n int64, err error) {
	rp := o.GetID()

	if opt.HasIoCallback {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}

	offset, _ := o.GetAppendOffset()

	options := make([]oss.Option, 0, 1)
	options = append(options, oss.ContentLength(size))
	if opt.HasContentMd5 {
		options = append(options, oss.ContentMD5(opt.ContentMd5))
	}

	offset, err = s.bucket.AppendObject(rp, r, offset, options...)
	if err != nil {
		return
	}

	o.SetAppendOffset(offset)

	return size, err
}

func (s *Storage) querySignHTTPRead(ctx context.Context, path string, expire time.Duration, opt pairStorageQuerySignHTTPRead) (req *http.Request, err error) {
	rp := s.getAbsPath(path)
	signedURL, err := s.bucket.SignURL(rp, oss.HTTPGet, int64(expire.Seconds()))
	if err != nil {
		return
	}
	req, err = http.NewRequest("GET", signedURL, nil)
	return
}

func (s *Storage) querySignHTTPWrite(ctx context.Context, path string, size int64, expire time.Duration, opt pairStorageQuerySignHTTPWrite) (req *http.Request, err error) {
	rp := s.getAbsPath(path)

	options := make([]oss.Option, 0, 2)
	if opt.HasContentMd5 {
		options = append(options, oss.ContentMD5(opt.ContentMd5))
	}
	if opt.HasContentType {
		options = append(options, oss.ContentType(opt.ContentType))
	}

	signedURL, err := s.bucket.SignURL(rp, oss.HTTPPut, int64(expire.Seconds()), options...)
	if err != nil {
		return
	}
	req, err = http.NewRequest("PUT", signedURL, nil)
	if err != nil {
		return
	}
	// OSS v1 signatures include Content-MD5 and Content-Type in the string to
	// sign, so the client must replay these headers verbatim, and must not send
	// them at all when they were not signed.
	if opt.HasContentMd5 {
		req.Header.Set("Content-MD5", opt.ContentMd5)
	}
	if opt.HasContentType {
		req.Header.Set("Content-Type", opt.ContentType)
	}
	req.ContentLength = size
	return
}

func (s *Storage) writeMultipart(ctx context.Context, o *types.Object, r io.Reader, size int64, index int, opt pairStorageWriteMultipart) (n int64, part *types.Part, err error) {
	if index < 0 || index >= multipartNumberMaximum {
		err = fmt.Errorf("multipart number limit exceeded: %w", services.ErrRestrictionDissatisfied)
		return
	}
	if size > multipartSizeMaximum {
		err = fmt.Errorf("size limit exceeded: %w", services.ErrRestrictionDissatisfied)
		return
	}

	imur := oss.InitiateMultipartUploadResult{
		Bucket:   s.bucket.BucketName,
		Key:      o.ID,
		UploadID: o.MustGetMultipartID(),
	}

	options := make([]oss.Option, 0, 1)
	options = append(options, oss.ContentLength(size))
	if opt.HasContentMd5 {
		options = append(options, oss.ContentMD5(opt.ContentMd5))
	}

	// For OSS, the `partNumber` is [1, 10000]. But for user, the `partNumber` is zero-based.
	// Set partNumber=index+1 here to ensure pass in the effective `partNumber` for `UpdatePart`.
	// ref: https://help.aliyun.com/document_detail/31993.html
	output, err := s.bucket.UploadPart(imur, r, size, index+1, options...)
	if err != nil {
		return
	}

	part = &types.Part{
		// Set part.Index=index instead of part.Index=output.PartNumber to maintain `partNumber` consistency for user.
		Index: index,
		Size:  size,
		ETag:  output.ETag,
	}
	return size, part, nil
}
