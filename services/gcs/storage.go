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
package gcs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	gs "cloud.google.com/go/storage"
	"github.com/google/uuid"

	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) copy(ctx context.Context, src, dst string, opt pairStorageCopy) error {
	// Run repeats the rewrite call until the service reports completion.
	_, err := s.bucket.Object(s.getAbsPath(dst)).CopierFrom(s.bucket.Object(s.getAbsPath(src))).Run(ctx)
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
		// Add `/` at the end of path to simulate a directory.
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
	// ref: https://cloud.google.com/storage/docs/naming-objects
	rp += "/"
	object := s.bucket.Object(rp)
	w := object.NewWriter(ctx)
	w.Size = 0
	if opt.HasStorageClass {
		w.StorageClass = opt.StorageClass
	}
	cerr := w.Close()
	if cerr != nil {
		err = cerr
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
		return s.removeStage(ctx, stage)
	}
	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		if !s.features.VirtualDir {
			err = services.PairUnsupportedError{Pair: ps.WithObjectMode(opt.ObjectMode)}
			return
		}
		rp += "/"
	}
	err = s.bucket.Object(rp).Delete(ctx)
	if err != nil && errors.Is(err, gs.ErrObjectNotExist) {
		// Omit `ErrObjectNotExist` error here.
		// ref: [GSP-46](https://github.com/rgglez/specs/blob/master/rfcs/46-idempotent-delete.md)
		err = nil
	}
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

	input := &objectPageStatus{
		prefix: s.getAbsPath(path),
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
	meta.SetMultipartNumberMaximum(maxParts)
	meta.SetMultipartSizeMaximum(maxPartSize)
	meta.SetMultipartSizeMinimum(0)
	return
}

func (s *Storage) nextObjectPageByDir(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)
	objects, done, err := s.nextPage(ctx, &gs.Query{Prefix: input.prefix, Delimiter: input.delimiter}, input)
	if err != nil {
		return err
	}
	for _, object := range objects {
		// Prefix is set only for ObjectAttrs which represent synthetic "directory
		// entries" when iterating over buckets using Query.Delimiter. See
		// ObjectIterator.Next. When set, no other fields in ObjectAttrs will be
		// populated.
		if strings.HasPrefix(object.Prefix+object.Name, stagingPrefix) {
			continue
		}
		if object.Prefix != "" {
			o := s.newObject(true)
			o.ID = object.Prefix
			o.Path = s.getRelPath(object.Prefix)
			o.Mode |= types.ModeDir
			page.Data = append(page.Data, o)
			continue
		}
		o, err := s.formatFileObject(object)
		if err != nil {
			return err
		}
		page.Data = append(page.Data, o)
	}
	return pageEnd(done)
}

func (s *Storage) nextObjectPageByPrefix(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)
	objects, done, err := s.nextPage(ctx, &gs.Query{Prefix: input.prefix}, input)
	if err != nil {
		return err
	}
	for _, object := range objects {
		if strings.HasPrefix(object.Name, stagingPrefix) {
			continue
		}
		o, err := s.formatFileObject(object)
		if err != nil {
			return err
		}
		page.Data = append(page.Data, o)
	}
	return pageEnd(done)
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	rp := s.getAbsPath(path)
	var rc io.ReadCloser
	object := s.bucket.Object(rp)
	if opt.HasEncryptionKey {
		object = object.Key(opt.EncryptionKey)
	}
	if opt.HasOffset && !opt.HasSize {
		rc, err = object.NewRangeReader(ctx, opt.Offset, -1)
	} else if !opt.HasOffset && opt.HasSize {
		rc, err = object.NewRangeReader(ctx, 0, opt.Size)
	} else if opt.HasOffset && opt.HasSize {
		rc, err = object.NewRangeReader(ctx, opt.Offset, opt.Size)
	} else {
		rc, err = object.NewReader(ctx)
	}
	if err != nil {
		return 0, err
	}
	defer func() {
		cerr := rc.Close()
		if cerr != nil {
			err = cerr
		}
	}()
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
		if _, err = s.bucket.Object(stage).Attrs(ctx); err != nil {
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
	attr, err := s.bucket.Object(rp).Attrs(ctx)
	if err != nil {
		return nil, err
	}
	o, err = s.formatFileObject(attr)
	if err != nil {
		return nil, err
	}
	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		o.Path = path
		o.Mode.Add(types.ModeDir)
	}
	return o, nil
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	// According to GSP-751, we should allow the user to pass in a nil io.Reader.
	// ref: https://github.com/rgglez/go-storage/blob/master/docs/rfcs/751-write-empty-file-behavior.md
	var md5 []byte
	if opt.HasContentMd5 {
		if md5, err = decodeMD5(opt.ContentMd5); err != nil {
			return 0, err
		}
	}
	object := s.bucket.Object(s.getAbsPath(path))
	if opt.HasEncryptionKey {
		object = object.Key(opt.EncryptionKey)
	}
	if opt.HasIoCallback && r != nil {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	w := object.NewWriter(ctx)
	w.MD5 = md5
	if opt.HasContentType {
		w.ContentType = opt.ContentType
	}
	if opt.HasStorageClass {
		w.StorageClass = opt.StorageClass
	}
	if opt.HasKmsKeyName {
		w.KMSKeyName = opt.KmsKeyName
	}
	if _, err = writeObject(w, cancel, r, size); err != nil {
		return 0, err
	}
	return size, nil
}

func (s *Storage) createMultipart(ctx context.Context, path string, opt pairStorageCreateMultipart) (*types.Object, error) {
	id := uuid.NewString()
	key := s.getAbsPath(path)
	stage, err := stagingKey(key, id)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	w := s.bucket.Object(stage).If(gs.Conditions{DoesNotExist: true}).NewWriter(ctx)
	w.ContentType = defaultContentType
	if opt.HasContentType {
		w.ContentType = opt.ContentType
	}
	if _, err = writeObject(w, cancel, nil, 0); err != nil {
		return nil, err
	}
	return s.multipartObject(path, key, id), nil
}

func (s *Storage) writeMultipart(ctx context.Context, o *types.Object, r io.Reader, size int64, index int, opt pairStorageWriteMultipart) (int64, *types.Part, error) {
	stage, err := s.upload(o)
	if err != nil {
		return 0, nil, err
	}
	if index < 0 || index >= maxParts || size < 0 || size > maxPartSize || (r == nil && size != 0) {
		return 0, nil, services.ErrRestrictionDissatisfied
	}
	var md5 []byte
	if opt.HasContentMd5 {
		if md5, err = decodeMD5(opt.ContentMd5); err != nil {
			return 0, nil, err
		}
	}
	// ponytail: an abort racing this check can leave an orphan part without a
	// marker. Delete with the upload ID removes it; nothing lists it.
	if _, err = s.bucket.Object(stage).Attrs(ctx); err != nil {
		return 0, nil, err
	}
	if opt.HasIoCallback && r != nil {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	w := s.bucket.Object(partKey(stage, index)).NewWriter(ctx)
	w.ContentType = defaultContentType
	w.MD5 = md5
	attrs, err := writeObject(w, cancel, r, size)
	if err != nil {
		return 0, nil, err
	}
	// The generation pins the exact upload of this index for CompleteMultipart.
	return size, &types.Part{Index: index, Size: size, ETag: strconv.FormatInt(attrs.Generation, 10)}, nil
}

func (s *Storage) listMultipart(ctx context.Context, o *types.Object, opt pairStorageListMultipart) (*types.PartIterator, error) {
	stage, err := s.upload(o)
	if err != nil {
		return nil, err
	}
	return types.NewPartIterator(ctx, func(ctx context.Context, page *types.PartPage) error {
		parts, err := s.parts(ctx, stage)
		if err != nil {
			return formatError(err)
		}
		page.Data = parts
		return types.IterateDone
	}, nil), nil
}

func (s *Storage) completeMultipart(ctx context.Context, o *types.Object, parts []*types.Part, opt pairStorageCompleteMultipart) error {
	stage, err := s.upload(o)
	if err != nil {
		return err
	}
	if len(parts) == 0 || len(parts) > maxParts {
		return services.ErrRestrictionDissatisfied
	}
	ordered := append([]*types.Part(nil), parts...)
	gens := make(map[*types.Part]int64, len(parts))
	for _, p := range ordered {
		if p == nil || p.Index < 0 || p.Index >= maxParts {
			return services.ErrRestrictionDissatisfied
		}
		gen, err := strconv.ParseInt(p.ETag, 10, 64)
		if err != nil || gen <= 0 {
			return services.ErrRestrictionDissatisfied
		}
		gens[p] = gen
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Index < ordered[j].Index })
	srcs := make([]*gs.ObjectHandle, len(ordered))
	for i, p := range ordered {
		if i > 0 && p.Index == ordered[i-1].Index {
			return services.ErrRestrictionDissatisfied
		}
		srcs[i] = s.bucket.Object(partKey(stage, p.Index)).Generation(gens[p])
	}
	marker, err := s.bucket.Object(stage).Attrs(ctx)
	if err != nil {
		return err
	}
	// Reject parts from another upload or replaced since they were written.
	// The generation on each source also makes GCS refuse later replacements.
	current, err := s.parts(ctx, stage)
	if err != nil {
		return err
	}
	etags := make(map[int]string, len(current))
	for _, p := range current {
		etags[p.Index] = p.ETag
	}
	for _, p := range ordered {
		if etags[p.Index] != p.ETag {
			return services.ErrRestrictionDissatisfied
		}
	}
	// Compose a tree of intermediate objects until one request suffices.
	for round := 0; len(srcs) > composeLimit; round++ {
		var next []*gs.ObjectHandle
		for i := 0; i < len(srcs); i += composeLimit {
			dst := s.bucket.Object(fmt.Sprintf("%s/c%d-%05d", stage, round, i/composeLimit))
			attrs, err := dst.ComposerFrom(srcs[i:min(i+composeLimit, len(srcs))]...).Run(ctx)
			if err != nil {
				return err
			}
			next = append(next, dst.Generation(attrs.Generation))
		}
		srcs = next
	}
	c := s.bucket.Object(o.ID).ComposerFrom(srcs...)
	c.ContentType = marker.ContentType
	attrs, err := c.Run(ctx)
	if err != nil {
		return err
	}
	o.Mode.Del(types.ModePart)
	o.Mode.Add(types.ModeRead)
	o.SetEtag(attrs.Etag)
	if err := s.removeStage(ctx, stage); err != nil {
		return fmt.Errorf("object published but temporary upload cleanup failed: %w", err)
	}
	return nil
}
