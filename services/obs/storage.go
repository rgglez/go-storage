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
package obs

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/huaweicloud/huaweicloud-sdk-go-obs/obs"

	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/pkg/headers"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) create(path string, opt pairStorageCreate) (o *types.Object) {
	rp := s.getAbsPath(path)

	if opt.HasMultipartID {
		return s.multipartObject(path, rp, opt.MultipartID)
	}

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
	rp := s.getAbsPath(path)

	client, err := s.clientFor(ctx)
	if err != nil {
		return err
	}
	defer s.release(client)
	if opt.HasMultipartID {
		if opt.MultipartID == "" {
			return services.ErrRestrictionDissatisfied
		}
		_, err = client.AbortMultipartUpload(&obs.AbortMultipartUploadInput{
			Bucket: s.bucket, Key: rp, UploadId: opt.MultipartID,
		})
		if e, ok := err.(obs.ObsError); ok && e.Code == "NoSuchUpload" {
			return nil
		}
		return err
	}

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			err = services.PairUnsupportedError{Pair: ps.WithObjectMode(opt.ObjectMode)}
			return err
		}

		rp += "/"
	}

	input := &obs.DeleteObjectInput{
		Bucket: s.bucket,
		Key:    rp,
	}

	// obs DeleteObject is idempotent, so we don't need to check NoSuchKey error.
	//
	// References
	// - [GSP-46](https://github.com/rgglez/specs/blob/master/rfcs/46-idempotent-delete.md)
	// - https://support.huaweicloud.com/api-obs/obs_04_0085.html#section0
	_, err = client.DeleteObject(input)
	if err != nil {
		return err
	}

	return nil
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	input := &objectPageStatus{
		maxKeys: 200,
		marker:  opt.ContinuationToken,
		prefix:  s.getAbsPath(path),
	}

	if !opt.HasListMode {
		// Support `ListModePrefix` as the default `ListMode`.
		// ref: [GSP-46](https://github.com/rgglez/go-storage/blob/master/docs/rfcs/654-unify-list-behavior.md)
		opt.ListMode = types.ListModePrefix
	}

	var nextFn types.NextObjectFunc

	switch {
	case opt.ListMode.IsPart():
		input.uploads = true
		input.marker, input.uploadIDMarker, err = continuation.UploadMarkers(opt.ContinuationToken)
		if err != nil {
			return nil, err
		}
		nextFn = s.nextUploadPage
	case opt.ListMode.IsDir():
		if input.prefix != "" && !strings.HasSuffix(input.prefix, "/") {
			input.prefix += "/"
		}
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
	meta.SetWriteSizeMaximum(writeSizeMaximum)
	meta.SetMultipartNumberMaximum(obs.MAX_PART_NUM)
	meta.SetMultipartSizeMaximum(obs.MAX_PART_SIZE)
	meta.SetMultipartSizeMinimum(obs.MIN_PART_SIZE)
	return meta
}

func (s *Storage) nextObjectPageByDir(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)

	listInput := &obs.ListObjectsInput{
		Bucket: s.bucket,
		Marker: input.marker,
	}
	listInput.Delimiter = input.delimiter
	listInput.Prefix = input.prefix
	listInput.MaxKeys = input.maxKeys

	output, err := s.client.ListObjects(listInput)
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

	listInput := &obs.ListObjectsInput{
		Bucket: s.bucket,
		Marker: input.marker,
	}
	listInput.Delimiter = input.delimiter
	listInput.Prefix = input.prefix
	listInput.MaxKeys = input.maxKeys

	output, err := s.client.ListObjects(listInput)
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

	// Some S3-compatible endpoints only return NextMarker for delimited listings.
	marker := output.NextMarker
	if marker == "" && len(output.Contents) != 0 {
		marker = output.Contents[len(output.Contents)-1].Key
		if marker <= input.marker {
			return io.ErrNoProgress
		}
	}
	return continuation.Advance(&input.marker, marker)
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if opt.Offset < 0 || opt.Size < 0 {
		return 0, services.ErrRestrictionDissatisfied
	}
	if opt.HasSize && opt.Size == 0 {
		return 0, nil
	}

	client, err := s.clientFor(ctx)
	if err != nil {
		return 0, err
	}
	defer s.release(client)
	input := &obs.GetObjectInput{}
	input.Bucket = s.bucket
	input.Key = s.getAbsPath(path)
	var output *obs.GetObjectOutput
	if opt.Offset > 0 || opt.HasSize {
		// The SDK omits Range for open-ended and single-byte requests.
		output, err = client.GetObject(input, obs.WithCustomHeader("Range", headers.FormatRange(opt.Offset, opt.Size)))
		if e, ok := err.(obs.ObsError); ok && e.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			return 0, nil
		}
	} else {
		output, err = client.GetObject(input)
	}
	if err != nil {
		return 0, err
	}
	if opt.HasIoCallback {
		w = iowrap.CallbackWriter(w, opt.IoCallback)
	}
	// The SDK lowercases response header keys.
	resp := &http.Response{
		StatusCode: output.StatusCode,
		Header:     http.Header{"Content-Range": output.ResponseHeaders["content-range"]},
		Body:       output.Body,
	}
	return iowrap.CopyHTTPRange(w, resp, opt.Offset, opt.Size)
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	rp := s.getAbsPath(path)

	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	defer s.release(client)
	if opt.HasMultipartID {
		if opt.MultipartID == "" {
			return nil, services.ErrRestrictionDissatisfied
		}
		_, err = client.ListParts(&obs.ListPartsInput{Bucket: s.bucket, Key: rp, UploadId: opt.MultipartID, MaxParts: 1})
		if err != nil {
			return nil, err
		}
		return s.multipartObject(path, rp, opt.MultipartID), nil
	}

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			err = services.PairUnsupportedError{Pair: ps.WithObjectMode(opt.ObjectMode)}
			return nil, err
		}

		rp += "/"
	}

	output, err := client.GetObjectMetadata(&obs.GetObjectMetadataInput{Bucket: s.bucket, Key: rp})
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
	o.SetLastModified(output.LastModified)

	if output.ContentType != "" {
		o.SetContentType(output.ContentType)
	}
	if output.ETag != "" {
		o.SetEtag(output.ETag)
	}

	var sm ObjectSystemMetadata
	if v := output.StorageClass; v != "" {
		sm.StorageClass = string(v)
	}

	o.SetSystemMetadata(sm)

	return
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	if size < 0 || size > writeSizeMaximum {
		err = fmt.Errorf("size limit exceeded: %w", services.ErrRestrictionDissatisfied)
		return 0, err
	}

	if r == nil && size != 0 {
		return 0, services.ErrRestrictionDissatisfied
	}
	client, err := s.clientFor(ctx)
	if err != nil {
		return 0, err
	}
	defer s.release(client)
	input := &obs.PutObjectInput{}
	input.Bucket = s.bucket
	input.Key = s.getAbsPath(path)
	input.ContentLength = size
	// A non-nil empty reader makes net/http send a chunked PUT without
	// Content-Length. An absent body produces an explicit zero length.
	if size > 0 {
		if opt.HasIoCallback {
			r = iowrap.CallbackReader(r, opt.IoCallback)
		}
		input.Body = io.LimitReader(r, size)
	}

	if opt.HasContentMd5 {
		input.ContentMD5 = opt.ContentMd5
	}
	if opt.HasContentType {
		input.ContentType = opt.ContentType
	}
	if opt.HasStorageClass {
		input.StorageClass = obs.StorageClassType(opt.StorageClass)
	}

	_, err = client.PutObject(input)
	if err != nil {
		return 0, err
	}

	return size, nil
}

func (s *Storage) multipartObject(path, key, id string) *types.Object {
	o := s.newObject(true)
	o.ID = key
	o.Path = path
	o.Mode = types.ModePart
	return o.SetMultipartID(id)
}

func uploadID(o *types.Object) (string, error) {
	if o == nil || !o.Mode.IsPart() {
		return "", services.ErrObjectModeInvalid
	}
	id, ok := o.GetMultipartID()
	if !ok || id == "" || o.ID == "" {
		return "", services.ErrRestrictionDissatisfied
	}
	return id, nil
}

func (s *Storage) createMultipart(ctx context.Context, path string, opt pairStorageCreateMultipart) (*types.Object, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	defer s.release(client)
	input := &obs.InitiateMultipartUploadInput{ContentType: opt.ContentType}
	input.Bucket = s.bucket
	input.Key = s.getAbsPath(path)
	input.StorageClass = obs.StorageClassType(opt.StorageClass)
	output, err := client.InitiateMultipartUpload(input)
	if err != nil {
		return nil, err
	}
	if output.UploadId == "" {
		return nil, fmt.Errorf("OBS did not return an upload ID")
	}
	return s.multipartObject(path, input.Key, output.UploadId), nil
}

func (s *Storage) writeMultipart(ctx context.Context, o *types.Object, r io.Reader, size int64, index int, opt pairStorageWriteMultipart) (int64, *types.Part, error) {
	id, err := uploadID(o)
	if err != nil {
		return 0, nil, err
	}
	if index < 0 || index >= obs.MAX_PART_NUM || size < 0 || size > obs.MAX_PART_SIZE || (r == nil && size != 0) {
		return 0, nil, services.ErrRestrictionDissatisfied
	}
	client, err := s.clientFor(ctx)
	if err != nil {
		return 0, nil, err
	}
	defer s.release(client)
	input := &obs.UploadPartInput{
		Bucket: s.bucket, Key: o.ID, UploadId: id, PartNumber: index + 1,
		PartSize: size, ContentMD5: opt.ContentMd5,
	}
	// Bound reads before invoking the callback. The SDK's reader can request
	// more than PartSize and truncates only after reading the source.
	body := &io.LimitedReader{R: r, N: size}
	if size > 0 {
		input.Body = body
		if opt.HasIoCallback {
			input.Body = iowrap.CallbackReader(body, opt.IoCallback)
		}
	}
	// The SDK cannot infer Content-Length from its internal part reader.
	output, err := client.UploadPart(input, obs.WithCustomHeader("Content-Length", strconv.FormatInt(size, 10)))
	if err != nil {
		return 0, nil, err
	}
	if body.N != 0 {
		return size - body.N, nil, io.ErrUnexpectedEOF
	}
	if output.ETag == "" {
		return size, nil, fmt.Errorf("OBS did not return a part ETag")
	}
	return size, &types.Part{Index: index, Size: size, ETag: output.ETag}, nil
}

func (s *Storage) listMultipart(ctx context.Context, o *types.Object, opt pairStorageListMultipart) (*types.PartIterator, error) {
	id, err := uploadID(o)
	if err != nil {
		return nil, err
	}
	marker, err := continuation.PartNumber(opt.ContinuationToken, obs.MAX_PART_NUM)
	if err != nil {
		return nil, err
	}
	return types.NewPartIterator(ctx, s.nextPartPage, &partPageStatus{key: o.ID, uploadID: id, marker: marker}), nil
}

func (s *Storage) nextPartPage(ctx context.Context, page *types.PartPage) error {
	status := page.Status.(*partPageStatus)
	client, err := s.clientFor(ctx)
	if err != nil {
		return err
	}
	defer s.release(client)
	output, err := client.ListParts(&obs.ListPartsInput{
		Bucket: s.bucket, Key: status.key, UploadId: status.uploadID,
		MaxParts: 200, PartNumberMarker: status.marker,
	})
	if err != nil {
		return formatError(err)
	}
	for _, p := range output.Parts {
		if p.PartNumber < 1 || p.PartNumber > obs.MAX_PART_NUM || p.ETag == "" {
			return fmt.Errorf("invalid OBS part %d", p.PartNumber)
		}
		page.Data = append(page.Data, &types.Part{Index: p.PartNumber - 1, Size: p.Size, ETag: p.ETag})
	}
	if !output.IsTruncated {
		return types.IterateDone
	}
	if output.NextPartNumberMarker <= status.marker || output.NextPartNumberMarker >= obs.MAX_PART_NUM {
		return io.ErrNoProgress
	}
	status.marker = output.NextPartNumberMarker
	return nil
}

func (s *Storage) nextUploadPage(ctx context.Context, page *types.ObjectPage) error {
	status := page.Status.(*objectPageStatus)
	client, err := s.clientFor(ctx)
	if err != nil {
		return err
	}
	defer s.release(client)
	output, err := client.ListMultipartUploads(&obs.ListMultipartUploadsInput{
		Bucket: s.bucket, Prefix: status.prefix, MaxUploads: status.maxKeys,
		KeyMarker: status.marker, UploadIdMarker: status.uploadIDMarker,
	})
	if err != nil {
		return formatError(err)
	}
	for _, u := range output.Uploads {
		if u.Key == "" || u.UploadId == "" {
			return fmt.Errorf("invalid OBS multipart upload")
		}
		page.Data = append(page.Data, s.multipartObject(s.getRelPath(u.Key), u.Key, u.UploadId))
	}
	if !output.IsTruncated {
		return types.IterateDone
	}
	if output.NextKeyMarker == "" || (output.NextKeyMarker == status.marker && output.NextUploadIdMarker == status.uploadIDMarker) {
		return io.ErrNoProgress
	}
	status.marker, status.uploadIDMarker = output.NextKeyMarker, output.NextUploadIdMarker
	return nil
}

func (s *Storage) completeMultipart(ctx context.Context, o *types.Object, parts []*types.Part, opt pairStorageCompleteMultipart) error {
	id, err := uploadID(o)
	if err != nil {
		return err
	}
	if len(parts) == 0 || len(parts) > obs.MAX_PART_NUM {
		return services.ErrRestrictionDissatisfied
	}
	input := &obs.CompleteMultipartUploadInput{Bucket: s.bucket, Key: o.ID, UploadId: id}
	seen := make(map[int]bool, len(parts))
	for _, p := range parts {
		if p == nil || p.Index < 0 || p.Index >= obs.MAX_PART_NUM || seen[p.Index] || p.ETag == "" {
			return services.ErrRestrictionDissatisfied
		}
		seen[p.Index] = true
		// The SDK sorts this slice and embeds the ETags directly in XML.
		input.Parts = append(input.Parts, obs.Part{PartNumber: p.Index + 1, ETag: obs.XmlTranscoding(p.ETag)})
	}
	client, err := s.clientFor(ctx)
	if err != nil {
		return err
	}
	defer s.release(client)
	output, err := client.CompleteMultipartUpload(input)
	if err != nil {
		return err
	}
	o.Mode.Del(types.ModePart)
	o.Mode.Add(types.ModeRead)
	if output.ETag != "" {
		o.SetEtag(output.ETag)
	}
	return nil
}
