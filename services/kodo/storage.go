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
package kodo

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	qs "github.com/qiniu/go-sdk/v7/storage"
	"github.com/qiniu/go-sdk/v7/storagev2/apis"
	complete "github.com/qiniu/go-sdk/v7/storagev2/apis/resumable_upload_v2_complete_multipart_upload"
	"github.com/qiniu/go-sdk/v7/storagev2/uptoken"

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
		o.Mode = types.ModeDir
	} else {
		o = s.newObject(false)
		o.Mode = types.ModeRead
	}

	o.ID = rp
	o.Path = path
	return o
}

func (s *Storage) createDir(ctx context.Context, path string, opt pairStorageCreateDir) (o *types.Object, err error) {
	if !s.features.VirtualDir {
		err = types.NewOperationNotImplementedError("create_dir")
		return
	}

	rp := s.getAbsPath(path)

	// Add `/` at the end of `path` to simulate a directory.
	// ref: https://developer.qiniu.com/kodo/kb/1705/how-to-create-the-folder-under-the-space
	rp += "/"

	// kodo `put` doesn't support `overwrite`, so we need to check whether the dir exists.
	// ref: [GSP-134](https://github.com/rgglez/go-storage/blob/master/docs/rfcs/134-write-behavior-consistency.md)
	fi, err := s.bucket.Stat(s.name, rp)
	if err == nil {
		// The dir is exist.
		o = s.newObject(true)
		o.SetLastModified(convertUnixTimestampToTime(fi.PutTime))
		o.SetContentLength(fi.Fsize)

		var sm ObjectSystemMetadata
		sm.StorageClass = fi.Type
		o.SetSystemMetadata(sm)
	} else if !checkError(err, responseCodeResourceNotExist) {
		// Something error other then ResourceNotExist happened, return directly.
		return
	} else {
		// The dir is not exist, we should create the dir.
		uploader := qs.NewFormUploader(s.bucket.Cfg)
		ret := qs.PutRet{}
		err = uploader.Put(ctx,
			&ret, s.putPolicy.UploadToken(s.bucket.Mac), rp, io.LimitReader(nil, 0), 0, nil)
		if err != nil {
			return
		}

		o = s.newObject(false)
	}

	o.Path = path
	o.ID = rp
	o.Mode = types.ModeDir
	return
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

	err = s.bucket.Delete(s.name, rp)
	if err != nil && checkError(err, responseCodeResourceNotExist) {
		// Omit `612`(resource to be deleted dose not exist) error code here
		//
		// References
		// - [GSP-46](https://github.com/rgglez/specs/blob/master/rfcs/46-idempotent-delete.md)
		// - https://developer.qiniu.com/kodo/1257/delete
		err = nil
	}
	if err != nil {
		return err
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
		// ref: [GSP-654](https://github.com/rgglez/go-storage/blob/master/docs/rfcs/654-unify-list-behavior.md)
		opt.ListMode = types.ListModePrefix
	}

	if opt.ListMode.IsDir() {
		// If ListMode is dir, we need to add suffix for it.
		if path != "" && !strings.HasSuffix(path, "/") {
			path += "/"
		}
	}

	input := &objectPageStatus{
		marker: opt.ContinuationToken,
		limit:  1000,
		prefix: s.getAbsPath(path),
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
	meta.Name = s.name
	meta.WorkDir = s.workDir
	meta.SetMultipartNumberMaximum(maxParts)
	meta.SetMultipartSizeMaximum(maxPartSize)
	meta.SetMultipartSizeMinimum(minPartSize)
	return meta
}

func (s *Storage) nextObjectPageByDir(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)

	entries, commonPrefix, nextMarker, _, err := s.bucket.ListFiles(
		s.name,
		input.prefix,
		input.delimiter,
		input.marker,
		input.limit,
	)
	if err != nil {
		return err
	}

	for _, v := range commonPrefix {
		o := s.newObject(true)
		o.ID = v
		o.Path = s.getRelPath(v)
		o.Mode |= types.ModeDir

		page.Data = append(page.Data, o)
	}

	for _, v := range entries {
		o, err := s.formatFileObject(v)
		if err != nil {
			return err
		}

		page.Data = append(page.Data, o)
	}

	if nextMarker == "" {
		return types.IterateDone
	}

	return continuation.Advance(&input.marker, nextMarker)
}

func (s *Storage) nextObjectPageByPrefix(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)

	entries, _, nextMarker, _, err := s.bucket.ListFiles(
		s.name,
		input.prefix,
		input.delimiter,
		input.marker,
		input.limit,
	)
	if err != nil {
		return err
	}

	for _, v := range entries {
		o, err := s.formatFileObject(v)
		if err != nil {
			return err
		}

		page.Data = append(page.Data, o)
	}

	if nextMarker == "" {
		return types.IterateDone
	}

	return continuation.Advance(&input.marker, nextMarker)
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	rp := s.getAbsPath(path)

	deadline := time.Now().Add(time.Hour).Unix()
	url := qs.MakePrivateURL(s.bucket.Mac, s.domain, rp, deadline)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}

	// ref: https://developer.qiniu.com/kodo/1232/download-process
	if opt.HasOffset && !opt.HasSize {
		rangeBytes := fmt.Sprintf("bytes=%d-", opt.Offset)
		req.Header.Add("Range", rangeBytes)
	} else if !opt.HasOffset && opt.HasSize {
		rangeBytes := fmt.Sprintf("bytes=0-%d", opt.Size-1)
		req.Header.Add("Range", rangeBytes)
	} else if opt.HasOffset && opt.HasSize {
		rangeBytes := fmt.Sprintf("bytes=%d-%d", opt.Offset, opt.Offset+opt.Size-1)
		req.Header.Add("Range", rangeBytes)
	}

	resp, err := s.bucket.Client.Do(ctx, req)
	if err != nil {
		return 0, err
	}

	defer func() {
		cerr := resp.Body.Close()
		if cerr != nil && err == nil {
			err = cerr
		}
	}()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		err = qs.ResponseError(resp)
		return 0, err
	}

	rc := resp.Body

	if opt.HasIoCallback {
		rc = iowrap.CallbackReadCloser(resp.Body, opt.IoCallback)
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
			return
		}

		rp += "/"
	}

	fi, err := s.bucket.Stat(s.name, rp)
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

	o.SetLastModified(convertUnixTimestampToTime(fi.PutTime))
	o.SetContentLength(fi.Fsize)

	if fi.Hash != "" {
		o.SetEtag(fi.Hash)
	}
	if fi.MimeType != "" {
		o.SetContentType(fi.MimeType)
	}

	var sm ObjectSystemMetadata
	sm.StorageClass = fi.Type
	o.SetSystemMetadata(sm)

	return o, nil
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	rp := s.getAbsPath(path)

	// According to GSP-751, we should allow the user to pass in a nil io.Reader.
	// ref: https://github.com/rgglez/go-storage/blob/master/docs/rfcs/751-write-empty-file-behavior.md
	if r == nil && size == 0 {
		r = bytes.NewReader([]byte{})
	} else if r == nil && size != 0 {
		return 0, fmt.Errorf("reader is nil but size is not 0")
	} else {
		r = io.LimitReader(r, size)
	}

	// kodo `put` doesn't support `overwrite`, so we need to check and delete the object if exists.
	// ref: [GSP-134](https://github.com/rgglez/go-storage/blob/master/docs/rfcs/134-write-behavior-consistency.md)
	_, err = s.bucket.Stat(s.name, rp)
	if err == nil {
		err = s.bucket.Delete(s.name, rp)
		if err != nil {
			return
		}
	} else if !checkError(err, responseCodeResourceNotExist) {
		return
	}

	if opt.HasIoCallback {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}

	uploader := qs.NewFormUploader(s.bucket.Cfg)
	ret := qs.PutRet{}
	policy, extra := s.uploadOptions(opt)
	err = uploader.Put(ctx,
		&ret, policy.UploadToken(s.bucket.Mac), rp, r, size, extra)
	if err != nil {
		return
	}
	return size, nil
}

// Each upload needs its own policy so overrides cannot affect other writes.
func (s *Storage) uploadOptions(opt pairStorageWrite) (qs.PutPolicy, *qs.PutExtra) {
	policy := s.putPolicy
	if opt.HasStorageClass {
		policy.FileType = opt.StorageClass
	}
	var extra *qs.PutExtra
	if opt.HasContentType {
		extra = &qs.PutExtra{MimeType: opt.ContentType}
	}
	return policy, extra
}

const (
	minPartSize = 1 << 20
	maxPartSize = 1 << 30
	maxParts    = 10000
)

type partSizeKey struct{}

// v7.21.1 builds part-number_marker, but ListParts expects part-number-marker.
type uploadClient struct{ *http.Client }

func (c uploadClient) Do(r *http.Request) (*http.Response, error) {
	if q := r.URL.Query(); q.Has("part-number_marker") {
		q.Set("part-number-marker", q.Get("part-number_marker"))
		q.Del("part-number_marker")
		r = r.Clone(r.Context())
		r.URL.RawQuery = q.Encode()
	}
	// The SDK wraps seekable readers so net/http cannot infer their size.
	if n, ok := r.Context().Value(partSizeKey{}).(int64); ok && r.Method == http.MethodPut {
		r = r.Clone(r.Context())
		r.ContentLength = n
		if n == 0 {
			r.Body = http.NoBody
		}
		r.Header.Set("Content-Type", "application/octet-stream")
	}
	return c.Client.Do(r)
}

type uploadKey struct{ key, id string }

func validUpload(key, id string) bool {
	// The SDK interpolates the ID directly into a URL path segment.
	return key != "" && id != "" && id != "." && id != ".." && !strings.ContainsAny(id, "/?#%\\")
}

func (s *Storage) token(key string) uptoken.Provider {
	policy := s.putPolicy
	policy.Scope = s.name + ":" + key
	return uptoken.NewParser(policy.UploadToken(s.bucket.Mac))
}

func (s *Storage) createMultipart(ctx context.Context, path string, opt pairStorageCreateMultipart) (*types.Object, error) {
	key := s.getAbsPath(path)
	if key == "" {
		return nil, services.ErrRestrictionDissatisfied
	}
	res, err := s.multipartAPI.ResumableUploadV2InitiateMultipartUpload(ctx, &apis.ResumableUploadV2InitiateMultipartUploadRequest{
		BucketName: s.name, ObjectName: &key, UpToken: s.token(key),
	}, nil)
	if err != nil {
		return nil, err
	}
	if !validUpload(key, res.UploadId) {
		return nil, fmt.Errorf("invalid Kodo upload ID")
	}
	s.pending.Store(uploadKey{key, res.UploadId}, res.ExpiredAt)
	return multipart.Object(s, path, key, res.UploadId), nil
}

func (s *Storage) abort(ctx context.Context, key, id string) error {
	if !validUpload(key, id) {
		return services.ErrRestrictionDissatisfied
	}
	_, err := s.multipartAPI.ResumableUploadV2AbortMultipartUpload(ctx, &apis.ResumableUploadV2AbortMultipartUploadRequest{
		BucketName: s.name, ObjectName: &key, UploadId: id, UpToken: s.token(key),
	}, nil)
	if err != nil && !checkError(err, responseCodeResourceNotExist) {
		return err
	}
	s.pending.Delete(uploadKey{key, id})
	return nil
}

func (s *Storage) partPage(ctx context.Context, key, id string, marker, limit int64) (*apis.ResumableUploadV2ListPartsResponse, error) {
	if !validUpload(key, id) {
		return nil, services.ErrRestrictionDissatisfied
	}
	res, err := s.multipartAPI.ResumableUploadV2ListParts(ctx, &apis.ResumableUploadV2ListPartsRequest{
		BucketName: s.name, ObjectName: &key, UploadId: id, UpToken: s.token(key), MaxParts: limit, PartNumberMarker: marker,
	}, nil)
	if err != nil {
		if checkError(err, responseCodeResourceNotExist) {
			s.pending.Delete(uploadKey{key, id})
		}
		return nil, formatError(err)
	}
	if res.UploadId != "" && res.UploadId != id {
		return nil, fmt.Errorf("unexpected Kodo upload ID")
	}
	s.pending.Store(uploadKey{key, id}, res.ExpiredAt)
	return res, nil
}

func (s *Storage) statUpload(ctx context.Context, path, id string) (*types.Object, error) {
	key := s.getAbsPath(path)
	if _, err := s.partPage(ctx, key, id, 0, 1); err != nil {
		return nil, err
	}
	return multipart.Object(s, path, key, id), nil
}

// Kodo v2 lists parts by upload ID only. Discover uploads created or
// resumed on this client and check each ID with Kodo before returning it.
func (s *Storage) uploads(ctx context.Context, prefix string) (*types.ObjectIterator, error) {
	var candidates []uploadKey
	now := time.Now().Unix()
	s.pending.Range(func(k, v any) bool {
		u := k.(uploadKey)
		if expiry := v.(int64); expiry > 0 && expiry <= now {
			s.pending.Delete(u)
		} else if strings.HasPrefix(u.key, prefix) {
			candidates = append(candidates, u)
		}
		return true
	})
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].key == candidates[j].key {
			return candidates[i].id < candidates[j].id
		}
		return candidates[i].key < candidates[j].key
	})
	return types.NewObjectIterator(ctx, func(ctx context.Context, page *types.ObjectPage) error {
		for len(candidates) > 0 {
			u := candidates[0]
			candidates = candidates[1:]
			_, err := s.partPage(ctx, u.key, u.id, 0, 1)
			if errors.Is(err, services.ErrObjectNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			page.Data = append(page.Data, multipart.Object(s, s.getRelPath(u.key), u.key, u.id))
			return nil
		}
		return types.IterateDone
	}, nil), nil
}

type partBody struct{ io.ReadSeeker }

func (b partBody) Close() error { return nil } // SDK retries reuse the body.

func (s *Storage) writeMultipart(ctx context.Context, o *types.Object, r io.Reader, size int64, index int, opt pairStorageWriteMultipart) (int64, *types.Part, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return 0, nil, err
	}
	key := o.ID
	if !validUpload(key, id) || index < 0 || index >= maxParts {
		return 0, nil, services.ErrRestrictionDissatisfied
	}
	var md5 string
	if opt.HasContentMd5 {
		digest, err := multipart.MD5(opt.ContentMd5)
		if err != nil {
			return 0, nil, err
		}
		md5 = hex.EncodeToString(digest)
	}
	body, err := multipart.Prepare(ctx, r, size, maxPartSize, opt.IoCallback)
	if err != nil {
		return 0, nil, err
	}
	defer body.Close()
	ctx = context.WithValue(ctx, partSizeKey{}, size)
	res, err := s.multipartAPI.ResumableUploadV2UploadPart(ctx, &apis.ResumableUploadV2UploadPartRequest{
		BucketName: s.name, ObjectName: &key, UploadId: id, UpToken: s.token(key), PartNumber: int64(index + 1), Body: partBody{body}, Md5: md5,
	}, nil)
	if err != nil {
		return 0, nil, err
	}
	if res.Etag == "" {
		return size, nil, fmt.Errorf("Kodo returned an empty ETag")
	}
	return size, &types.Part{Index: index, Size: size, ETag: res.Etag}, nil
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
		result, err := s.partPage(ctx, key, id, int64(marker), 1000)
		if err != nil {
			return err
		}
		for _, p := range result.Parts {
			if p.PartNumber <= int64(marker) || p.PartNumber > maxParts || p.Etag == "" {
				return fmt.Errorf("invalid Kodo part %d", p.PartNumber)
			}
			page.Data = append(page.Data, &types.Part{Index: int(p.PartNumber) - 1, ETag: p.Etag, Size: p.Size})
		}
		if result.PartNumberMarker == 0 {
			return types.IterateDone
		}
		if result.PartNumberMarker <= int64(marker) || result.PartNumberMarker >= maxParts {
			return io.ErrNoProgress
		}
		marker = int(result.PartNumberMarker)
		return nil
	}, continuation.TokenFunc(func() string { return strconv.Itoa(marker) })), nil
}

func (s *Storage) completeMultipart(ctx context.Context, o *types.Object, parts []*types.Part, opt pairStorageCompleteMultipart) error {
	id, err := multipart.ID(o)
	if err != nil {
		return err
	}
	key := o.ID
	if !validUpload(key, id) {
		return services.ErrRestrictionDissatisfied
	}
	ordered, err := multipart.Sorted(parts, maxParts, minPartSize, maxPartSize)
	if err != nil {
		return err
	}
	args := &apis.ResumableUploadV2CompleteMultipartUploadRequest{
		BucketName: s.name, ObjectName: &key, UploadId: id, UpToken: s.token(key), MimeType: opt.ContentType,
	}
	for _, p := range ordered {
		args.Parts = append(args.Parts, complete.PartInfo{PartNumber: int64(p.Index + 1), Etag: p.ETag})
	}
	if _, err = s.multipartAPI.ResumableUploadV2CompleteMultipartUpload(ctx, args, nil); err != nil {
		return err
	}
	s.pending.Delete(uploadKey{key, id})
	o.Mode = types.ModeRead
	return nil
}
