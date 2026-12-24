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
package uss

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/upyun/go-sdk/v3/upyun"

	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/pkg/headers"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/pkg/multipart"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) create(path string, opt pairStorageCreate) (o *types.Object) {
	if opt.HasMultipartID {
		return multipart.Object(s, path, s.getAbsPath(path), opt.MultipartID)
	}

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		o = s.newObject(true)
		o.Mode = types.ModeDir
	} else {
		o = s.newObject(false)
		o.Mode = types.ModeRead
	}

	o.ID = s.getAbsPath(path)
	o.Path = path
	return o
}

func (s *Storage) createDir(ctx context.Context, path string, opt pairStorageCreateDir) (o *types.Object, err error) {
	rp := s.getAbsPath(path)

	err = s.withContext(ctx).Mkdir(rp)
	if err != nil && checkErrorCode(err, responseCodeFolderAlreadyExist) {
		// Omit `folder already exists` error here.
		err = nil
	}
	if err != nil {
		return
	}

	o = s.newObject(false)
	o.Mode = types.ModeDir
	o.ID = rp
	o.Path = path
	return o, nil
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) (err error) {
	if opt.HasMultipartID {
		return s.abort(ctx, s.getAbsPath(path), opt.MultipartID)
	}

	rp := s.getAbsPath(path)

	config := &upyun.DeleteObjectConfig{
		Path: rp,
	}

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		config.Folder = true
	}

	return s.deleteObject(ctx, config)
}

// UPYUN may temporarily reject DELETE immediately after PUT.
func (s *Storage) deleteObject(ctx context.Context, cfg *upyun.DeleteObjectConfig) error {
	for attempt := 0; ; attempt++ {
		err := s.withContext(ctx).Delete(cfg)
		if err == nil || upyun.IsNotExist(err) {
			return nil
		}
		if !checkErrorCode(err, 42900007) || attempt >= 4 {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After((100 * time.Millisecond) << attempt):
		}
	}
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	if opt.ListMode.IsPart() {
		return s.uploads(ctx, s.getAbsPath(path), opt.ContinuationToken)
	}

	dir := s.getAbsPath(path)
	if !opt.HasListMode {
		// Support `ListModePrefix` as the default `ListMode`.
		// ref: [GSP-654](https://github.com/rgglez/go-storage/blob/master/docs/rfcs/654-unify-list-behavior.md)
		opt.ListMode = types.ListModePrefix
	}

	switch {
	case opt.ListMode.IsDir():
		input := &directoryPage{dir: dir, iter: opt.ContinuationToken}
		return types.NewObjectIterator(ctx, s.nextObjectPageByDir, input), nil
	case opt.ListMode.IsPrefix():
		input := &prefixStatus{
			ObjectPathCursor: types.ObjectPathCursor{After: opt.ContinuationToken},
			stack:            []walkFrame{{directoryPage: directoryPage{dir: dir}}},
		}
		return types.NewObjectIterator(ctx, s.nextObjectPageByPrefix, input), nil
	default:
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}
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

// ListObjects fetches exactly one page. The SDK translates its end marker
// into an empty string, even when the last page still contains entries.
func (s *Storage) fetchDirectory(ctx context.Context, d *directoryPage) ([]*upyun.FileInfo, error) {
	files, next, err := s.withContext(ctx).ListObjects(&upyun.ListObjectsConfig{Path: d.dir, Iter: d.iter, Limit: 50})
	if err != nil {
		return nil, err
	}
	if next != "" && next == d.iter {
		return nil, io.ErrNoProgress
	}
	visible := files[:0]
	for _, file := range files {
		file.Name = path.Join(d.dir, file.Name)
		if file.Name != s.uploadRoot() {
			visible = append(visible, file)
		}
	}
	d.iter = next
	return visible, nil
}

func (s *Storage) nextObjectPageByDir(ctx context.Context, page *types.ObjectPage) error {
	d := page.Status.(*directoryPage)
	entries, err := s.fetchDirectory(ctx, d)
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
	if d.iter == "" {
		return types.IterateDone
	}
	return nil
}

func (s *Storage) nextObjectPageByPrefix(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*prefixStatus)
	for len(input.stack) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		last := len(input.stack) - 1
		d := &input.stack[last]
		if len(d.entries) == 0 {
			if d.done {
				input.stack = input.stack[:last]
				continue
			}
			if len(page.Data) > 0 {
				return nil
			}
			files, err := s.fetchDirectory(ctx, &d.directoryPage)
			if err != nil {
				return err
			}
			d.entries = files
			d.done = d.iter == ""
			if len(files) == 0 && !d.done {
				return nil
			}
			continue
		}
		v := d.entries[0]
		d.entries = d.entries[1:]
		if v.IsDir {
			input.stack = append(input.stack, walkFrame{directoryPage: directoryPage{dir: v.Name}})
			continue
		}
		o, err := s.formatFileObject(v)
		if err != nil {
			return err
		}
		page.Data = append(page.Data, o)
	}
	return types.IterateDone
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
	cfg := &upyun.GetRequestConfig{Path: s.getAbsPath(path)}
	if opt.Offset > 0 || opt.HasSize {
		cfg.Headers = map[string]string{"Range": headers.FormatRange(opt.Offset, opt.Size)}
	}
	resp, err := s.withContext(ctx).GetRequest(cfg)
	var apiErr *upyun.Error
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if opt.HasIoCallback {
		w = iowrap.CallbackWriter(w, opt.IoCallback)
	}
	return iowrap.CopyHTTPRange(w, resp, opt.Offset, opt.Size)
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	if opt.HasMultipartID {
		return s.statUpload(ctx, path, opt.MultipartID)
	}

	rp := s.getAbsPath(path)

	output, err := s.withContext(ctx).GetInfo(rp)
	if err != nil {
		return nil, err
	}

	if opt.HasObjectMode && opt.ObjectMode.IsDir() != output.IsDir {
		return nil, services.ErrObjectModeInvalid
	}
	return s.formatFileObject(output)
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	if size < 0 || (size > 0 && r == nil) {
		return 0, services.ErrRestrictionDissatisfied
	}
	if opt.HasIoCallback && r != nil {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	reader := &io.LimitedReader{R: r, N: size}
	cfg := &upyun.PutObjectConfig{
		Path:    s.getAbsPath(path),
		Reader:  reader,
		Headers: map[string]string{headers.ContentLength: strconv.FormatInt(size, 10)},
	}
	if opt.HasContentType {
		cfg.Headers[headers.ContentType] = opt.ContentType
	}
	if opt.HasContentMd5 {
		cfg.Headers["Content-MD5"] = opt.ContentMd5
	}
	err = s.withContext(ctx).Put(cfg)
	if err == nil && reader.N != 0 {
		err = io.ErrUnexpectedEOF
	}
	return size - reader.N, err
}

// UPYUN requires the final length at initiation and has no REST operation
// to abort by ID. Stage parts separately until the caller selects the parts.
const (
	maxParts    = upyun.MaxPartNum
	minPartSize = 8 << 20
	maxPartSize = minPartSize
	uploadDir   = ".go-storage-multipart-v1"
	tagHeader   = "x-upyun-meta-part"
)

type uploadManifest struct {
	Key         string `json:"key"`
	ContentType string `json:"contentType,omitempty"`
}

func (s *Storage) uploadRoot() string { return s.prefix() + uploadDir }

func (s *Storage) uploadPath(id string) string { return s.uploadRoot() + "/" + id }

func validID(id string) bool {
	value, err := uuid.Parse(id)
	return err == nil && id == value.String()
}

func (s *Storage) validKey(key string) bool {
	return key != "" && !path.IsAbs(key) && key != "." && key != ".." && !strings.HasPrefix(key, "../") && path.Clean(key) == key &&
		key != s.uploadRoot() && !strings.HasPrefix(key, s.uploadRoot()+"/")
}

func (s *Storage) createMultipart(ctx context.Context, name string, opt pairStorageCreateMultipart) (*types.Object, error) {
	key := s.getAbsPath(name)
	if !s.validKey(key) {
		return nil, services.ErrRestrictionDissatisfied
	}
	id := uuid.NewString()
	data, err := json.Marshal(uploadManifest{key, opt.ContentType})
	if err != nil {
		return nil, err
	}
	if len(data) > 64<<10 {
		return nil, services.ErrRestrictionDissatisfied
	}
	err = s.withContext(ctx).Put(&upyun.PutObjectConfig{
		Path: s.uploadPath(id) + "/session", Reader: bytes.NewReader(data),
		Headers: map[string]string{"Content-Type": "application/json"},
	})
	if err != nil {
		return nil, err
	}
	return multipart.Object(s, name, key, id), nil
}

func (s *Storage) manifest(ctx context.Context, key, id string) (uploadManifest, error) {
	var m uploadManifest
	if !validID(id) {
		return m, services.ErrRestrictionDissatisfied
	}
	resp, err := s.withContext(ctx).GetRequest(&upyun.GetRequestConfig{Path: s.uploadPath(id) + "/session"})
	if upyun.IsNotExist(err) {
		return m, services.ErrObjectNotExist
	}
	if err != nil {
		return m, err
	}
	defer resp.Body.Close()
	if err = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&m); err != nil {
		return m, err
	}
	if !s.validKey(m.Key) || (key != "" && m.Key != key) {
		return m, services.ErrObjectNotExist
	}
	return m, nil
}

func (s *Storage) statUpload(ctx context.Context, name, id string) (*types.Object, error) {
	key := s.getAbsPath(name)
	if !s.validKey(key) {
		return nil, services.ErrRestrictionDissatisfied
	}
	if _, err := s.manifest(ctx, key, id); err != nil {
		return nil, err
	}
	return multipart.Object(s, name, key, id), nil
}

func (s *Storage) uploadPage(ctx context.Context, dir string, marker *string) ([]*upyun.FileInfo, error) {
	files, next, err := s.withContext(ctx).ListObjects(&upyun.ListObjectsConfig{Path: dir, Iter: *marker, Limit: 100})
	if err != nil {
		return nil, err
	}
	if next != "" && next == *marker {
		return nil, io.ErrNoProgress
	}
	*marker = next
	return files, nil
}

func (s *Storage) uploads(ctx context.Context, prefix, marker string) (*types.ObjectIterator, error) {
	return types.NewObjectIterator(ctx, func(ctx context.Context, page *types.ObjectPage) error {
		files, err := s.uploadPage(ctx, s.uploadRoot(), &marker)
		if upyun.IsNotExist(err) {
			return types.IterateDone
		}
		if err != nil {
			return formatError(err)
		}
		for _, entry := range files {
			if !entry.IsDir || !validID(entry.Name) {
				continue
			}
			m, err := s.manifest(ctx, "", entry.Name)
			if errors.Is(err, services.ErrObjectNotExist) {
				continue
			}
			if err != nil {
				return formatError(err)
			}
			if strings.HasPrefix(m.Key, prefix) {
				page.Data = append(page.Data, multipart.Object(s, s.getRelPath(m.Key), m.Key, entry.Name))
			}
		}
		if marker == "" {
			return types.IterateDone
		}
		return nil
	}, continuation.TokenFunc(func() string { return marker })), nil
}

func partName(index int) string { return fmt.Sprintf("part-%05d", index) }
func partIndex(name string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimPrefix(name, "part-"))
	return n, err == nil && n >= 0 && n < maxParts && name == partName(n)
}

func (s *Storage) writeMultipart(ctx context.Context, o *types.Object, r io.Reader, size int64, index int, opt pairStorageWriteMultipart) (int64, *types.Part, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return 0, nil, err
	}
	if index < 0 || index >= maxParts || size < 0 || size > maxPartSize || (size > 0 && r == nil) {
		return 0, nil, services.ErrRestrictionDissatisfied
	}
	if _, err = s.manifest(ctx, o.ID, id); err != nil {
		return 0, nil, err
	}
	if opt.HasIoCallback && r != nil {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	data := make([]byte, size)
	if _, err = io.ReadFull(r, data); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return 0, nil, err
	}
	digest := md5.Sum(data)
	if opt.HasContentMd5 && opt.ContentMd5 != base64.StdEncoding.EncodeToString(digest[:]) {
		return 0, nil, services.ErrRestrictionDissatisfied
	}
	tag := hex.EncodeToString(digest[:])
	err = s.withContext(ctx).Put(&upyun.PutObjectConfig{
		Path: s.uploadPath(id) + "/" + partName(index), Reader: bytes.NewReader(data),
		Headers: map[string]string{tagHeader: tag, "Content-MD5": tag, "Content-Type": "application/octet-stream"},
	})
	if err != nil {
		return 0, nil, err
	}
	return size, &types.Part{Index: index, Size: size, ETag: tag}, nil
}

func (s *Storage) listMultipart(ctx context.Context, o *types.Object, opt pairStorageListMultipart) (*types.PartIterator, error) {
	id, err := multipart.ID(o)
	if err != nil {
		return nil, err
	}
	if _, err = s.manifest(ctx, o.ID, id); err != nil {
		return nil, err
	}
	marker := opt.ContinuationToken
	return types.NewPartIterator(ctx, func(ctx context.Context, page *types.PartPage) error {
		files, err := s.uploadPage(ctx, s.uploadPath(id), &marker)
		if err != nil {
			return formatError(err)
		}
		for _, entry := range files {
			index, ok := partIndex(entry.Name)
			if !ok || entry.IsDir {
				continue
			}
			info, err := s.withContext(ctx).GetInfo(s.uploadPath(id) + "/" + entry.Name)
			if err != nil {
				return formatError(err)
			}
			tag := info.Meta[tagHeader]
			if tag == "" {
				return fmt.Errorf("missing UPYUN part tag for index %d", index)
			}
			page.Data = append(page.Data, &types.Part{Index: index, Size: info.Size, ETag: tag})
		}
		if marker == "" {
			return types.IterateDone
		}
		return nil
	}, continuation.TokenFunc(func() string { return marker })), nil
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
	var total int64
	for _, p := range ordered {
		if p.Size == 0 && len(ordered) > 1 {
			return services.ErrRestrictionDissatisfied
		}
		total += p.Size
	}
	m, err := s.manifest(ctx, o.ID, id)
	if err != nil {
		return err
	}
	client := s.withContext(ctx)
	mime := m.ContentType
	if mime == "" {
		mime = "application/octet-stream"
	}
	var upload *upyun.InitMultipartUploadResult
	for i, p := range ordered {
		resp, err := client.GetRequest(&upyun.GetRequestConfig{Path: s.uploadPath(id) + "/" + partName(p.Index)})
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, p.Size+1))
		resp.Body.Close()
		if err != nil {
			return err
		}
		digest := md5.Sum(data)
		if int64(len(data)) != p.Size || hex.EncodeToString(digest[:]) != p.ETag {
			return services.ErrRestrictionDissatisfied
		}
		if len(ordered) == 1 {
			err = client.Put(&upyun.PutObjectConfig{Path: o.ID, Reader: bytes.NewReader(data), Headers: map[string]string{"Content-Type": mime, "Content-MD5": p.ETag}})
			if err != nil {
				return err
			}
			break
		}
		if upload == nil {
			upload, err = client.InitMultipartUpload(&upyun.InitMultipartUploadConfig{Path: o.ID, ContentType: mime, ContentLength: total, PartSize: minPartSize})
			if err != nil {
				return err
			}
			if upload.UploadID == "" {
				return fmt.Errorf("UPYUN returned an empty upload ID")
			}
		}
		if err = client.UploadPart(upload, &upyun.UploadPartConfig{PartID: i, PartSize: p.Size, Reader: bytes.NewReader(data)}); err != nil {
			return err
		}
	}
	if upload != nil {
		// The SDK's CompleteMultipartUpload leaves the response body open.
		// Put sends the same signed completion request and closes the body.
		err = client.Put(&upyun.PutObjectConfig{Path: o.ID, Reader: bytes.NewReader(nil), Headers: map[string]string{
			"X-Upyun-Multi-Stage": "complete", "X-Upyun-Multi-Uuid": upload.UploadID,
		}})
		if err != nil {
			return err
		}
	}
	o.Mode = types.ModeRead
	o.SetContentLength(total)
	if err = s.cleanup(ctx, id); err != nil {
		return fmt.Errorf("published object, cleanup of upload %q failed: %w", id, err)
	}
	return nil
}

func (s *Storage) abort(ctx context.Context, key, id string) error {
	if !s.validKey(key) {
		return services.ErrRestrictionDissatisfied
	}
	if _, err := s.manifest(ctx, key, id); err != nil {
		if errors.Is(err, services.ErrObjectNotExist) {
			return nil
		}
		return err
	}
	return s.cleanup(ctx, id)
}

func (s *Storage) cleanup(ctx context.Context, id string) error {
	dir := s.uploadPath(id)
	var marker string
	var names []string
	for {
		entries, err := s.uploadPage(ctx, dir, &marker)
		if upyun.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if _, ok := partIndex(entry.Name); ok && !entry.IsDir {
				names = append(names, entry.Name)
			}
		}
		if marker == "" {
			break
		}
	}
	// Keep the manifest until all staged data has been removed, so cleanup
	// can be retried by ID. UPYUN may reject DELETE shortly after PUT.
	for _, name := range append(names, "session", "") {
		cfg := &upyun.DeleteObjectConfig{Path: path.Join(dir, name), Folder: name == ""}
		if err := s.deleteObject(ctx, cfg); err != nil {
			return err
		}
	}
	return nil
}
