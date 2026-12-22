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
package azblob

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azure-storage-blob-go/azblob"
	"github.com/google/uuid"

	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) copy(ctx context.Context, src, dst string, opt pairStorageCopy) error {
	_, err := s.copyBlob(ctx, s.getAbsPath(src), s.getAbsPath(dst), azblob.ETagNone, azblob.AccessTierType(opt.AccessTier))
	return err
}

// StartCopyFromURL can return before the data is available. Only the copy
// started by this call can satisfy the synchronous Storager.Copy contract.
func (s *Storage) copyBlob(ctx context.Context, src, dst string, match azblob.ETag, tier azblob.AccessTierType) (azblob.ETag, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	target := s.bucket.NewBlobURL(dst)
	source := s.bucket.NewBlobURL(src).URL()
	copy, err := target.StartCopyFromURL(ctx, source, nil, azblob.ModifiedAccessConditions{IfMatch: match}, azblob.BlobAccessConditions{}, tier, nil)
	if err != nil {
		return "", err
	}
	status, etag := copy.CopyStatus(), copy.ETag()
	for delay := 100 * time.Millisecond; status == azblob.CopyStatusPending; {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(delay):
		}
		props, err := target.GetProperties(ctx, azblob.BlobAccessConditions{}, azblob.ClientProvidedKeyOptions{})
		if err != nil {
			return "", err
		}
		if copy.CopyID() == "" || props.CopyID() != copy.CopyID() {
			return "", fmt.Errorf("Azure copy was superseded")
		}
		status, etag = props.CopyStatus(), props.ETag()
		delay = min(2*delay, 2*time.Second)
	}
	if status != azblob.CopyStatusSuccess {
		return "", fmt.Errorf("Azure copy ended with status %q", status)
	}
	return etag, nil
}

func (s *Storage) commitAppend(ctx context.Context, o *types.Object, opt pairStorageCommitAppend) (err error) {
	return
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

func (s *Storage) createAppend(ctx context.Context, path string, opt pairStorageCreateAppend) (o *types.Object, err error) {
	rp := s.getAbsPath(path)

	headers := azblob.BlobHTTPHeaders{}
	if opt.HasContentType {
		headers.ContentType = opt.ContentType
	}

	var cpk azblob.ClientProvidedKeyOptions
	if opt.HasEncryptionKey {
		cpk, err = calculateEncryptionHeaders(opt.EncryptionKey, opt.EncryptionScope)
		if err != nil {
			return
		}
	}

	_, err = s.bucket.NewAppendBlobURL(rp).Create(ctx, headers, nil,
		azblob.BlobAccessConditions{}, nil, cpk)
	if err != nil {
		return
	}

	o = s.newObject(true)
	o.Mode = types.ModeRead | types.ModeAppend
	o.ID = rp
	o.Path = path
	o.SetAppendOffset(0)
	return o, nil
}

func (s *Storage) createDir(ctx context.Context, path string, opt pairStorageCreateDir) (o *types.Object, err error) {
	if !s.features.VirtualDir {
		err = types.NewOperationNotImplementedError("create_dir")
		return
	}

	rp := s.getAbsPath(path)

	// Specify a character or string delimiter within a blob name to create a virtual hierarchy.
	// ref: https://docs.microsoft.com/en-us/rest/api/storageservices/naming-and-referencing-containers--blobs--and-metadata#resource-names
	rp += "/"

	accessTier := azblob.AccessTierNone
	if opt.HasAccessTier {
		accessTier = azblob.AccessTierType(opt.AccessTier)
	}

	_, err = s.bucket.NewBlockBlobURL(rp).Upload(
		ctx, iowrap.SizedReadSeekCloser(nil, 0), azblob.BlobHTTPHeaders{},
		azblob.Metadata{}, azblob.BlobAccessConditions{},
		accessTier, azblob.BlobTagsMap{}, azblob.ClientProvidedKeyOptions{})
	if err != nil {
		return
	}

	o = s.newObject(true)
	o.ID = rp
	o.Path = path
	o.Mode |= types.ModeDir
	return
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) (err error) {
	rp := s.getAbsPath(path)

	if opt.HasMultipartID {
		stage, err := stagingKey(rp, opt.MultipartID)
		if err != nil {
			return err
		}
		return s.removeStage(ctx, stage, azblob.ETagNone)
	}

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			err = services.PairUnsupportedError{Pair: ps.WithObjectMode(opt.ObjectMode)}
			return
		}

		rp += "/"
	}

	_, err = s.bucket.NewBlockBlobURL(rp).Delete(ctx,
		azblob.DeleteSnapshotsOptionNone, azblob.BlobAccessConditions{})
	if err != nil && checkError(err, azblob.ServiceCodeBlobNotFound) {
		// Omit `BlobNotFound` error here
		// ref: [GSP-46](https://github.com/rgglez/specs/blob/master/rfcs/46-idempotent-delete.md)
		err = nil
	}
	if err != nil {
		return err
	}

	return nil
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	input := &objectPageStatus{
		maxResults: 200,
		prefix:     s.getAbsPath(path),
	}

	if !opt.HasListMode {
		// Support `ListModePrefix` as the default `ListMode`.
		opt.ListMode = types.ListModePrefix
	}

	var nextFn types.NextObjectFunc

	switch {
	case opt.ListMode.IsPart():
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
	meta.Name = s.name
	meta.WorkDir = s.workDir
	meta.SetWriteSizeMaximum(WriteSizeMaximum)
	meta.SetMultipartNumberMaximum(azblob.BlockBlobMaxBlocks)
	meta.SetMultipartSizeMaximum(maxPartSize)
	meta.SetMultipartSizeMinimum(0)
	meta.SetAppendSizeMaximum(AppendSizeMaximum)
	meta.SetAppendNumberMaximum(AppendNumberMaximum)
	meta.SetAppendTotalSizeMaximum(AppendBlobIfMaxSizeLessThanOrEqual)
	return meta
}

func (s *Storage) nextObjectPageByDir(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)

	output, err := s.bucket.ListBlobsHierarchySegment(ctx, input.marker, input.delimiter, azblob.ListBlobsSegmentOptions{
		Prefix:     input.prefix,
		MaxResults: input.maxResults,
	})
	if err != nil {
		return err
	}

	for _, v := range output.Segment.BlobPrefixes {
		if strings.HasPrefix(v.Name, stagingPrefix) {
			continue
		}
		o := s.newObject(true)
		o.ID = v.Name
		o.Path = s.getRelPath(v.Name)
		o.Mode |= types.ModeDir

		page.Data = append(page.Data, o)
	}

	for _, v := range output.Segment.BlobItems {
		if strings.HasPrefix(v.Name, stagingPrefix) {
			continue
		}
		o, err := s.formatFileObject(v)
		if err != nil {
			return err
		}

		page.Data = append(page.Data, o)
	}

	if !output.NextMarker.NotDone() {
		return types.IterateDone
	}

	input.marker = output.NextMarker
	return nil
}

func (s *Storage) nextObjectPageByPrefix(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)

	output, err := s.bucket.ListBlobsFlatSegment(ctx, input.marker, azblob.ListBlobsSegmentOptions{
		Prefix:     input.prefix,
		MaxResults: input.maxResults,
	})
	if err != nil {
		return err
	}

	for _, v := range output.Segment.BlobItems {
		if strings.HasPrefix(v.Name, stagingPrefix) {
			continue
		}
		o, err := s.formatFileObject(v)
		if err != nil {
			return err
		}

		page.Data = append(page.Data, o)
	}

	if !output.NextMarker.NotDone() {
		return types.IterateDone
	}

	input.marker = output.NextMarker
	return nil
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	rp := s.getAbsPath(path)

	offset := int64(0)
	if opt.HasOffset {
		offset = opt.Offset
	}

	count := int64(azblob.CountToEnd)
	if opt.HasSize {
		count = opt.Size
	}

	var cpk azblob.ClientProvidedKeyOptions
	if opt.HasEncryptionKey {
		cpk, err = calculateEncryptionHeaders(opt.EncryptionKey, opt.EncryptionScope)
		if err != nil {
			return 0, err
		}
	}
	output, err := s.bucket.NewBlockBlobURL(rp).Download(
		ctx, offset, count,
		azblob.BlobAccessConditions{}, false, cpk)
	if err != nil {
		return 0, err
	}
	defer func() {
		cerr := output.Response().Body.Close()
		if cerr != nil {
			err = cerr
		}
	}()

	rc := output.Response().Body
	if opt.HasIoCallback {
		rc = iowrap.CallbackReadCloser(rc, opt.IoCallback)
	}

	return io.Copy(w, rc)
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	rp := s.getAbsPath(path)

	if opt.HasMultipartID {
		stage, err := stagingKey(rp, opt.MultipartID)
		if err != nil {
			return nil, err
		}
		_, err = s.bucket.NewBlobURL(stage).GetProperties(ctx, azblob.BlobAccessConditions{}, azblob.ClientProvidedKeyOptions{})
		if err != nil {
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

	var cpk azblob.ClientProvidedKeyOptions
	if opt.HasEncryptionKey {
		cpk, err = calculateEncryptionHeaders(opt.EncryptionKey, opt.EncryptionScope)
		if err != nil {
			return
		}
	}

	output, err := s.bucket.NewBlockBlobURL(rp).GetProperties(ctx, azblob.BlobAccessConditions{}, cpk)
	if err != nil {
		return nil, err
	}

	o = s.newObject(true)
	o.ID = rp
	o.Path = path

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		o.Mode |= types.ModeDir
	} else {
		o.Mode = blobMode(output.BlobType())
		if opt.HasObjectMode && (opt.ObjectMode.IsBlock() || opt.ObjectMode.IsPage()) && o.Mode&opt.ObjectMode != opt.ObjectMode {
			return nil, services.ErrObjectModeInvalid
		}
	}

	o.SetContentLength(output.ContentLength())
	o.SetLastModified(output.LastModified())

	if v := string(output.ETag()); v != "" {
		o.SetEtag(v)
	}
	if v := output.ContentType(); v != "" {
		o.SetContentType(v)
	}
	if v := output.ContentMD5(); len(v) > 0 {
		o.SetContentMd5(base64.StdEncoding.EncodeToString(v))
	}

	var sm ObjectSystemMetadata
	if v := output.AccessTier(); v != "" {
		sm.AccessTier = v
	}
	if v := output.EncryptionKeySha256(); v != "" {
		sm.EncryptionKeySha256 = v
	}
	if v := output.EncryptionScope(); v != "" {
		sm.EncryptionScope = v
	}
	if v, err := strconv.ParseBool(output.IsServerEncrypted()); err == nil {
		sm.ServerEncrypted = v
	}
	o.SetSystemMetadata(sm)

	return o, nil
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	if size > WriteSizeMaximum {
		err = fmt.Errorf("size limit exceeded: %w", services.ErrRestrictionDissatisfied)
		return
	}

	// According to GSP-751, we should allow the user to pass in a nil io.Reader.
	// ref: https://github.com/rgglez/go-storage/blob/master/docs/rfcs/751-write-empty-file-behavior.md
	if r == nil && size != 0 {
		return 0, fmt.Errorf("reader is nil but size is not 0")
	} else {
		r = io.LimitReader(r, size)
	}

	rp := s.getAbsPath(path)

	if opt.HasIoCallback {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}

	accessTier := azblob.AccessTierNone
	if opt.HasAccessTier {
		accessTier = azblob.AccessTierType(opt.AccessTier)
	}

	headers := azblob.BlobHTTPHeaders{}
	if opt.HasContentMd5 {
		headers.ContentMD5, err = base64.StdEncoding.DecodeString(opt.ContentMd5)
		if err != nil {
			return 0, err
		}
	}
	if opt.HasContentType {
		headers.ContentType = opt.ContentType
	}

	var cpk azblob.ClientProvidedKeyOptions
	if opt.HasEncryptionKey {
		cpk, err = calculateEncryptionHeaders(opt.EncryptionKey, opt.EncryptionScope)
		if err != nil {
			return 0, err
		}
	}
	_, err = s.bucket.NewBlockBlobURL(rp).Upload(
		ctx, iowrap.SizedReadSeekCloser(r, size),
		headers, azblob.Metadata{}, azblob.BlobAccessConditions{},
		accessTier, azblob.BlobTagsMap{}, cpk)
	if err != nil {
		return 0, err
	}
	return size, nil
}

func (s *Storage) writeAppend(ctx context.Context, o *types.Object, r io.Reader, size int64, opt pairStorageWriteAppend) (n int64, err error) {
	if size > AppendSizeMaximum {
		err = fmt.Errorf("size limit exceeded: %w", services.ErrRestrictionDissatisfied)
		return
	}
	rp := o.GetID()

	offset, _ := o.GetAppendOffset()

	var cpk azblob.ClientProvidedKeyOptions
	if opt.HasEncryptionKey {
		cpk, err = calculateEncryptionHeaders(opt.EncryptionKey, opt.EncryptionScope)
		if err != nil {
			return
		}
	}

	var ac azblob.AppendBlobAccessConditions
	ac.AppendPositionAccessConditions.IfMaxSizeLessThanOrEqual = AppendBlobIfMaxSizeLessThanOrEqual
	if 0 == offset {
		ac.AppendPositionAccessConditions.IfAppendPositionEqual = -1
	} else {
		ac.AppendPositionAccessConditions.IfAppendPositionEqual = offset
	}

	appendResp, err := s.bucket.NewAppendBlobURL(rp).AppendBlock(
		ctx, iowrap.SizedReadSeekCloser(r, size),
		ac, nil, cpk)
	if err != nil {
		return
	}

	// BlobAppendOffset() returns the offset at which the block was committed, in bytes, but seems not the next append position.
	// ref: https://github.com/Azure/azure-storage-blob-go/blob/master/azblob/zt_url_append_blob_test.go
	offset, err = strconv.ParseInt(appendResp.BlobAppendOffset(), 10, 64)
	if err != nil {
		return
	}
	offset += size
	o.SetAppendOffset(offset)

	return size, nil
}

func (s *Storage) createMultipart(ctx context.Context, path string, opt pairStorageCreateMultipart) (*types.Object, error) {
	id := uuid.NewString()
	key := s.getAbsPath(path)
	stage, err := stagingKey(key, id)
	if err != nil {
		return nil, err
	}
	ac := azblob.BlobAccessConditions{ModifiedAccessConditions: azblob.ModifiedAccessConditions{IfNoneMatch: azblob.ETagAny}}
	_, err = s.bucket.NewBlockBlobURL(stage).Upload(ctx, bytes.NewReader(nil),
		azblob.BlobHTTPHeaders{ContentType: opt.ContentType}, nil, ac, azblob.AccessTierNone, nil, azblob.ClientProvidedKeyOptions{})
	if err != nil {
		return nil, err
	}
	return s.multipartObject(path, key, id), nil
}

func (s *Storage) writeMultipart(ctx context.Context, o *types.Object, r io.Reader, size int64, index int, opt pairStorageWriteMultipart) (int64, *types.Part, error) {
	stage, id, err := s.upload(o)
	if err != nil {
		return 0, nil, err
	}
	if index < 0 || index >= azblob.BlockBlobMaxBlocks || size < 0 || size > maxPartSize || (r == nil && size != 0) {
		return 0, nil, services.ErrRestrictionDissatisfied
	}
	var md5 []byte
	if opt.HasContentMd5 {
		md5, err = base64.StdEncoding.DecodeString(opt.ContentMd5)
		if err != nil || len(md5) != 16 {
			return 0, nil, services.ErrRestrictionDissatisfied
		}
	}
	blob := s.bucket.NewBlockBlobURL(stage)
	// StageBlock alone would also accept a nonexistent or aborted upload.
	if _, err = blob.GetProperties(ctx, azblob.BlobAccessConditions{}, azblob.ClientProvidedKeyOptions{}); err != nil {
		return 0, nil, err
	}
	r = io.LimitReader(r, size)
	if opt.HasIoCallback {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	tag := blockID(id, index)
	_, err = blob.StageBlock(ctx, tag, iowrap.SizedReadSeekCloser(r, size), azblob.LeaseAccessConditions{}, md5, azblob.ClientProvidedKeyOptions{})
	if err != nil {
		return 0, nil, err
	}
	return size, &types.Part{Index: index, Size: size, ETag: tag}, nil
}

func (s *Storage) listMultipart(ctx context.Context, o *types.Object, opt pairStorageListMultipart) (*types.PartIterator, error) {
	stage, id, err := s.upload(o)
	if err != nil {
		return nil, err
	}
	return types.NewPartIterator(ctx, func(ctx context.Context, page *types.PartPage) error {
		result, err := s.bucket.NewBlockBlobURL(stage).GetBlockList(ctx, azblob.BlockListAll, azblob.LeaseAccessConditions{})
		if err != nil {
			return formatError(err)
		}
		// A failed publish may leave committed blocks on the temporary blob.
		// CommitBlockList selects the latest version of each block.
		latest := make(map[int]*types.Part)
		for _, blocks := range [][]azblob.Block{result.CommittedBlocks, result.UncommittedBlocks} {
			for _, b := range blocks {
				i, err := blockIndex(id, b.Name)
				if err != nil {
					return err
				}
				latest[i] = &types.Part{Index: i, Size: int64(b.Size), ETag: b.Name}
			}
		}
		for _, part := range latest {
			page.Data = append(page.Data, part)
		}
		sort.Slice(page.Data, func(i, j int) bool { return page.Data[i].Index < page.Data[j].Index })
		return types.IterateDone
	}, nil), nil
}

func (s *Storage) completeMultipart(ctx context.Context, o *types.Object, parts []*types.Part, opt pairStorageCompleteMultipart) error {
	stage, id, err := s.upload(o)
	if err != nil {
		return err
	}
	if len(parts) == 0 || len(parts) > azblob.BlockBlobMaxBlocks {
		return services.ErrRestrictionDissatisfied
	}
	ordered := append([]*types.Part(nil), parts...)
	for _, p := range ordered {
		if p == nil || p.Index < 0 || p.Index >= azblob.BlockBlobMaxBlocks || p.ETag != blockID(id, p.Index) {
			return services.ErrRestrictionDissatisfied
		}
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Index < ordered[j].Index })
	ids := make([]string, len(parts))
	for i, p := range ordered {
		if i > 0 && p.Index == ordered[i-1].Index {
			return services.ErrRestrictionDissatisfied
		}
		ids[i] = p.ETag
	}
	blob := s.bucket.NewBlockBlobURL(stage)
	props, err := blob.GetProperties(ctx, azblob.BlobAccessConditions{}, azblob.ClientProvidedKeyOptions{})
	if err != nil {
		return err
	}
	ac := azblob.BlobAccessConditions{ModifiedAccessConditions: azblob.ModifiedAccessConditions{IfMatch: props.ETag()}}
	committed, err := blob.CommitBlockList(ctx, ids, azblob.BlobHTTPHeaders{ContentType: props.ContentType()}, nil, ac, azblob.AccessTierNone, nil, azblob.ClientProvidedKeyOptions{})
	if err != nil {
		return err
	}
	etag, err := s.copyBlob(ctx, stage, o.ID, committed.ETag(), azblob.AccessTierType(opt.AccessTier))
	if err != nil {
		return err
	}
	o.Mode.Del(types.ModePart)
	o.Mode.Add(types.ModeRead)
	o.SetEtag(string(etag))
	if err := s.removeStage(ctx, stage, committed.ETag()); err != nil {
		return fmt.Errorf("blob published but temporary upload cleanup failed: %w", err)
	}
	return nil
}
