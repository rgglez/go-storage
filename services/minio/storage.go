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
package minio

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/minio/minio-go/v7"

	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// S3 multipart limits. Every part except the last needs at least 5 MiB.
const (
	maxParts    = 10000
	minPartSize = 5 << 20
	maxPartSize = 5 << 30
)

func (s *Storage) copy(ctx context.Context, src string, dst string, opt pairStorageCopy) (err error) {
	srcOpts := minio.CopySrcOptions{
		Bucket: s.bucket,
		Object: s.getAbsPath(src),
	}
	dstOpts := minio.CopyDestOptions{
		Bucket: s.bucket,
		Object: s.getAbsPath(dst),
	}
	_, err = s.client.CopyObject(ctx, dstOpts, srcOpts)
	return err
}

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
		o.Mode = types.ModeDir
	} else {
		o = s.newObject(false)
		o.Mode = types.ModeRead
	}
	o.ID = rp
	o.Path = path
	return o
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) (err error) {
	rp := s.getAbsPath(path)
	if opt.HasMultipartID {
		if opt.MultipartID == "" {
			return services.ErrRestrictionDissatisfied
		}
		err = s.core().AbortMultipartUpload(ctx, s.bucket, rp, opt.MultipartID)
		if minio.ToErrorResponse(err).Code == "NoSuchUpload" {
			return nil
		}
		return err
	}
	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			err = services.PairUnsupportedError{Pair: ps.WithObjectMode(opt.ObjectMode)}
			return
		}
		rp += "/"
	}
	err = s.client.RemoveObject(ctx, s.bucket, rp, minio.RemoveObjectOptions{})
	return err
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	rp := s.getAbsPath(path)
	if opt.ListMode.IsPart() {
		key, id, err := continuation.UploadMarkers(opt.ContinuationToken)
		if err != nil {
			return nil, err
		}
		return types.NewObjectIterator(ctx, s.nextUploadPage, &uploadPageStatus{prefix: rp, keyMarker: key, uploadIDMarker: id}), nil
	}
	input := &objectPageStatus{prefix: rp, token: opt.ContinuationToken}
	if opt.ListMode.IsDir() {
		input.delimiter = "/"
		if rp != "" && !strings.HasSuffix(rp, "/") {
			input.prefix += "/"
		}
	} else if opt.HasListMode && !opt.ListMode.IsPrefix() {
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}
	input.core = s.core()
	if ctx.Done() != nil {
		opts := s.options
		opts.Transport = listingTransport{ctx: ctx, base: opts.Transport}
		input.core.Client, err = minio.New(s.client.EndpointURL().Host, &opts)
		if err != nil {
			return nil, err
		}
	}
	return types.NewObjectIterator(ctx, s.nextObjectPage, input), nil
}

func (s *Storage) metadata(opt pairStorageMetadata) (meta *types.StorageMeta) {
	meta = types.NewStorageMeta()
	meta.Name = s.bucket
	meta.WorkDir = s.workDir
	meta.SetMultipartNumberMaximum(maxParts)
	meta.SetMultipartSizeMaximum(maxPartSize)
	meta.SetMultipartSizeMinimum(minPartSize)
	return meta
}

func (s *Storage) nextObjectPage(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)
	// The high-level channel merges pages and emits prefixes after files.
	// Only a complete ListObjectsV2 response has a safe boundary for both.
	out, err := input.core.ListObjectsV2(s.bucket, input.prefix, "", input.token, input.delimiter, 200)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if err != nil {
		return formatError(err)
	}
	for _, v := range out.Contents {
		v.ETag = strings.Trim(v.ETag, `"`)
		o, err := s.formatFileObject(v)
		if err != nil {
			return err
		}
		page.Data = append(page.Data, o)
	}
	for _, dir := range out.CommonPrefixes {
		o, err := s.formatFileObject(minio.ObjectInfo{Key: dir.Prefix})
		if err != nil {
			return err
		}
		page.Data = append(page.Data, o)
	}
	if !out.IsTruncated {
		return types.IterateDone
	}
	return continuation.Advance(&input.token, out.NextContinuationToken)
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	rp := s.getAbsPath(path)
	output, err := s.client.GetObject(ctx, s.bucket, rp, minio.GetObjectOptions{})
	if err != nil {
		return 0, err
	}
	defer func() {
		// Keep the read error; report Close only when the copy succeeded.
		if cerr := output.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	if opt.HasOffset {
		_, err = output.Seek(opt.Offset, 0)
		if err != nil {
			return 0, err
		}
	}
	var rc io.ReadCloser = output
	if opt.HasSize {
		rc = iowrap.LimitReadCloser(rc, opt.Size)
	}
	if opt.HasIoCallback {
		rc = iowrap.CallbackReadCloser(rc, opt.IoCallback)
	}
	return io.Copy(w, rc)
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	rp := s.getAbsPath(path)
	if opt.HasMultipartID {
		if opt.MultipartID == "" {
			return nil, services.ErrRestrictionDissatisfied
		}
		if _, err = s.core().ListObjectParts(ctx, s.bucket, rp, opt.MultipartID, 0, 1); err != nil {
			return nil, err
		}
		return s.multipartObject(path, rp, opt.MultipartID), nil
	}
	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			err = services.PairUnsupportedError{Pair: ps.WithObjectMode(opt.ObjectMode)}
			return
		}
		rp += "/"
	}
	output, err := s.client.StatObject(ctx, s.bucket, rp, minio.StatObjectOptions{})
	if err != nil {
		return nil, err
	}
	o, err = s.formatFileObject(output)
	if err != nil {
		return nil, err
	}
	// Object.Path is either the absolute path or the relative path based on the working directory depends on the input.
	o.Path = path
	return
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	// According to GSP-751, we should allow the user to pass in a nil io.Reader.
	// ref: https://github.com/rgglez/go-storage/blob/master/docs/rfcs/751-write-empty-file-behavior.md
	if r == nil && size != 0 {
		return 0, fmt.Errorf("reader is nil but size is not 0")
	}

	rp := s.getAbsPath(path)
	r = io.LimitReader(r, size)
	if opt.HasIoCallback {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	options := minio.PutObjectOptions{}
	if opt.HasContentType {
		options.ContentType = opt.ContentType
	}
	if opt.HasStorageClass {
		options.StorageClass = opt.StorageClass
	}
	if opt.HasContentMd5 {
		// A single PUT carries the caller's digest. S3 limits it to 5 GiB.
		if err = checkMD5(opt.ContentMd5); err != nil {
			return 0, err
		}
		_, err = s.core().PutObject(ctx, s.bucket, rp, r, size, opt.ContentMd5, "", options)
	} else {
		_, err = s.client.PutObject(ctx, s.bucket, rp, r, size, options)
	}
	if err != nil {
		return 0, err
	}
	return size, nil
}

func (s *Storage) core() minio.Core {
	return minio.Core{Client: s.client}
}

func checkMD5(v string) error {
	if md5, err := base64.StdEncoding.DecodeString(v); err != nil || len(md5) != 16 {
		return services.ErrRestrictionDissatisfied
	}
	return nil
}

func (s *Storage) multipartObject(path, key, id string) *types.Object {
	o := s.newObject(true)
	o.ID, o.Path, o.Mode = key, path, types.ModePart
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
	key := s.getAbsPath(path)
	id, err := s.core().NewMultipartUpload(ctx, s.bucket, key, minio.PutObjectOptions{
		ContentType: opt.ContentType, StorageClass: opt.StorageClass,
	})
	if err != nil {
		return nil, err
	}
	if id == "" {
		return nil, fmt.Errorf("MinIO did not return an upload ID")
	}
	return s.multipartObject(path, key, id), nil
}

func (s *Storage) writeMultipart(ctx context.Context, o *types.Object, r io.Reader, size int64, index int, opt pairStorageWriteMultipart) (int64, *types.Part, error) {
	id, err := uploadID(o)
	if err != nil {
		return 0, nil, err
	}
	if index < 0 || index >= maxParts || size < 0 || size > maxPartSize || (r == nil && size != 0) {
		return 0, nil, services.ErrRestrictionDissatisfied
	}
	if opt.HasContentMd5 {
		if err = checkMD5(opt.ContentMd5); err != nil {
			return 0, nil, err
		}
	}
	if r == nil {
		r = bytes.NewReader(nil)
	}
	body := &io.LimitedReader{R: r, N: size}
	var data io.Reader = body
	if opt.HasIoCallback {
		data = iowrap.CallbackReader(body, opt.IoCallback)
	}
	// S3 part numbers start at one.
	part, err := s.core().PutObjectPart(ctx, s.bucket, o.ID, id, index+1, data, size, minio.PutObjectPartOptions{Md5Base64: opt.ContentMd5})
	if err != nil {
		return 0, nil, err
	}
	if body.N != 0 {
		return size - body.N, nil, io.ErrUnexpectedEOF
	}
	if part.ETag == "" {
		return size, nil, fmt.Errorf("MinIO did not return a part ETag")
	}
	return size, &types.Part{Index: index, Size: size, ETag: part.ETag}, nil
}

func (s *Storage) listMultipart(ctx context.Context, o *types.Object, opt pairStorageListMultipart) (*types.PartIterator, error) {
	id, err := uploadID(o)
	if err != nil {
		return nil, err
	}
	marker, err := continuation.PartNumber(opt.ContinuationToken, maxParts)
	if err != nil {
		return nil, err
	}
	return types.NewPartIterator(ctx, s.nextPartPage, &partPageStatus{key: o.ID, uploadID: id, marker: marker}), nil
}

func (s *Storage) nextPartPage(ctx context.Context, page *types.PartPage) error {
	status := page.Status.(*partPageStatus)
	output, err := s.core().ListObjectParts(ctx, s.bucket, status.key, status.uploadID, status.marker, 1000)
	if err != nil {
		return formatError(err)
	}
	for _, p := range output.ObjectParts {
		if p.PartNumber <= status.marker || p.PartNumber > maxParts || p.ETag == "" {
			return fmt.Errorf("invalid MinIO part %d", p.PartNumber)
		}
		page.Data = append(page.Data, &types.Part{Index: p.PartNumber - 1, Size: p.Size, ETag: p.ETag})
	}
	if !output.IsTruncated {
		return types.IterateDone
	}
	if output.NextPartNumberMarker <= status.marker || output.NextPartNumberMarker >= maxParts {
		return io.ErrNoProgress
	}
	status.marker = output.NextPartNumberMarker
	return nil
}

func (s *Storage) nextUploadPage(ctx context.Context, page *types.ObjectPage) error {
	status := page.Status.(*uploadPageStatus)
	output, err := s.core().ListMultipartUploads(ctx, s.bucket, status.prefix, status.keyMarker, status.uploadIDMarker, "", 1000)
	if err != nil {
		return formatError(err)
	}
	for _, u := range output.Uploads {
		if u.Key == "" || u.UploadID == "" {
			return fmt.Errorf("invalid MinIO multipart upload")
		}
		page.Data = append(page.Data, s.multipartObject(s.getRelPath(u.Key), u.Key, u.UploadID))
	}
	if !output.IsTruncated {
		return types.IterateDone
	}
	return continuation.AdvanceUpload(&status.keyMarker, &status.uploadIDMarker, output.NextKeyMarker, output.NextUploadIDMarker)
}

func (s *Storage) completeMultipart(ctx context.Context, o *types.Object, parts []*types.Part, opt pairStorageCompleteMultipart) error {
	id, err := uploadID(o)
	if err != nil {
		return err
	}
	if len(parts) == 0 || len(parts) > maxParts {
		return services.ErrRestrictionDissatisfied
	}
	complete := make([]minio.CompletePart, 0, len(parts))
	seen := make(map[int]bool, len(parts))
	for _, p := range parts {
		if p == nil || p.Index < 0 || p.Index >= maxParts || seen[p.Index] || p.ETag == "" {
			return services.ErrRestrictionDissatisfied
		}
		seen[p.Index] = true
		complete = append(complete, minio.CompletePart{PartNumber: p.Index + 1, ETag: p.ETag})
	}
	// S3 requires ascending part numbers. The caller's slice stays unchanged.
	sort.Slice(complete, func(i, j int) bool { return complete[i].PartNumber < complete[j].PartNumber })
	info, err := s.core().CompleteMultipartUpload(ctx, s.bucket, o.ID, id, complete, minio.PutObjectOptions{})
	if err != nil {
		return err
	}
	o.Mode.Del(types.ModePart)
	o.Mode.Add(types.ModeRead)
	if info.ETag != "" {
		o.SetEtag(info.ETag)
	}
	return nil
}
