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
package azfile

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"path"
	stdpath "path"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azure-storage-file-go/azfile"

	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) create(path string, opt pairStorageCreate) (o *types.Object) {
	rp := s.getAbsPath(path)

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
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

func (s *Storage) createDir(ctx context.Context, path string, opt pairStorageCreateDir) (o *types.Object, err error) {
	rp := s.getAbsPath(path)

	attribute := azfile.FileAttributeNone

	properties := azfile.SMBProperties{
		FileAttributes: &attribute,
	}

	if err := s.mkDirs(ctx, "."); err != nil {
		return nil, err
	}
	fi, err := s.client.NewDirectoryURL(s.getRelativePath(path)).GetProperties(ctx)
	if err == nil {
		// The directory exist, we should set the metadata.
		o = s.newObject(true)
		o.SetLastModified(fi.LastModified())
	} else if !checkError(err, fileNotFound) {
		// Something error other then file not found happened, return directly.
		return nil, err
	} else {
		// The directory not exists, we should create the directory.
		_, err = s.client.NewDirectoryURL(s.getRelativePath(path)).Create(ctx, azfile.Metadata{}, properties)
		if err != nil {
			return nil, err
		}

		o = s.newObject(false)
	}

	o.ID = rp
	o.Path = path
	o.Mode |= types.ModeDir

	return
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) (err error) {
	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		_, err = s.client.NewDirectoryURL(s.getRelativePath(path)).Delete(ctx)
	} else {
		_, err = s.client.NewFileURL(s.getRelativePath(path)).Delete(ctx)
	}

	if err != nil {
		// azfile Delete is not idempotent, so we need to check file not found error.
		//
		// References
		// - [GSP-46](https://github.com/rgglez/specs/blob/master/rfcs/46-idempotent-delete.md)
		// - https://docs.microsoft.com/en-us/rest/api/storageservices/delete-file2#remarks
		if checkError(err, fileNotFound) {
			err = nil
		} else {
			return err
		}
	}

	return nil
}

func (s *Storage) list(ctx context.Context, name string, opt pairStorageList) (*types.ObjectIterator, error) {
	input := &objectPageStatus{pageMarker: pageMarker{token: opt.ContinuationToken}}
	relative := strings.TrimLeft(s.getRelativePath(name), "/")
	switch {
	case !opt.HasListMode || opt.ListMode.IsDir():
		input.includeDirs = true
		if relative != "" {
			input.dir = strings.TrimRight(relative, "/") + "/"
		}
	case opt.ListMode.IsPrefix():
		// FileREST applies a name prefix to one directory at a time.
		input.dir, input.prefix = path.Split(relative)
	default:
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}
	return types.NewObjectIterator(ctx, s.nextObjectPage, input), nil
}

func (s *Storage) metadata(opt pairStorageMetadata) (meta *types.StorageMeta) {
	meta = types.NewStorageMeta()
	meta.WorkDir = s.workDir
	meta.Name = s.f.Name
	meta.SetAppendSizeMaximum(azfile.FileMaxUploadRangeBytes)
	return meta
}

func (s *Storage) nextObjectPage(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)
	dir := s.client
	if input.dir != "" {
		dir = dir.NewDirectoryURL(strings.TrimSuffix(input.dir, "/"))
	}
	options := azfile.ListFilesAndDirectoriesOptions{MaxResults: 200, Prefix: input.prefix}
	output, err := dir.ListFilesAndDirectoriesSegment(ctx, input.marker(), options)
	if err != nil {
		return err
	}
	if input.includeDirs {
		for _, v := range output.DirectoryItems {
			o, err := s.formatDirObject(v)
			if err != nil {
				return err
			}
			o.Path = input.dir + v.Name + "/"
			o.ID = s.getAbsPath(o.Path)
			page.Data = append(page.Data, o)
		}
	}
	for _, v := range output.FileItems {
		o, err := s.formatFileObject(v)
		if err != nil {
			return err
		}
		o.Path = input.dir + v.Name
		o.ID = s.getAbsPath(o.Path)
		page.Data = append(page.Data, o)
	}
	return input.advance(output.NextMarker)
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	offset := int64(0)
	if opt.HasOffset {
		offset = opt.Offset
	}

	count := int64(azfile.CountToEnd)
	if opt.HasSize {
		count = opt.Size
	}

	output, err := s.client.NewFileURL(s.getRelativePath(path)).Download(ctx, offset, count, false)
	if err != nil {
		return 0, err
	}
	defer func() {
		cErr := output.Response().Body.Close()
		if cErr != nil && err == nil {
			err = cErr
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

	var dirOutput *azfile.DirectoryGetPropertiesResponse
	var fileOutput *azfile.FileGetPropertiesResponse

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		dirOutput, err = s.client.NewDirectoryURL(s.getRelativePath(path)).GetProperties(ctx)
	} else {
		fileOutput, err = s.client.NewFileURL(s.getRelativePath(path)).GetProperties(ctx)
	}

	if err != nil {
		return nil, err
	}

	o = s.newObject(true)
	o.ID = rp
	o.Path = path

	if opt.HasObjectMode && opt.ObjectMode.IsDir() {
		o.Mode |= types.ModeDir

		o.SetLastModified(dirOutput.LastModified())

		if v := string(dirOutput.ETag()); v != "" {
			o.SetEtag(v)
		}

		var sm ObjectSystemMetadata
		if v, err := strconv.ParseBool(dirOutput.IsServerEncrypted()); err == nil {
			sm.ServerEncrypted = v
		}
		o.SetSystemMetadata(sm)
	} else {
		o.Mode |= types.ModeRead

		o.SetContentLength(fileOutput.ContentLength())
		o.SetLastModified(fileOutput.LastModified())

		if v := string(fileOutput.ETag()); v != "" {
			o.SetEtag(v)
		}
		if v := fileOutput.ContentType(); v != "" {
			o.SetContentType(v)
		}
		if v := fileOutput.ContentMD5(); len(v) > 0 {
			o.SetContentMd5(base64.StdEncoding.EncodeToString(v))
		}

		var sm ObjectSystemMetadata
		if v, err := strconv.ParseBool(fileOutput.IsServerEncrypted()); err == nil {
			sm.ServerEncrypted = v
		}
		o.SetSystemMetadata(sm)
	}

	return o, nil
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	relativePath := s.getRelativePath(path)
	err = s.mkDirs(ctx, stdpath.Dir(relativePath))
	if err != nil {
		return
	}

	if opt.HasIoCallback {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}

	// According to GSP-751, we should allow the user to pass in a nil io.Reader.
	// ref: https://github.com/rgglez/go-storage/blob/master/docs/rfcs/751-write-empty-file-behavior.md
	if r == nil && size == 0 {
		r = strings.NewReader("")
	} else if r == nil && size != 0 {
		return 0, fmt.Errorf("reader is nil but size is not 0")
	} else {
		r = io.LimitReader(r, size)
	}

	headers := azfile.FileHTTPHeaders{}

	if opt.HasContentType {
		headers.ContentType = opt.ContentType
	}

	// `Create` only initializes the file.
	// ref: https://docs.microsoft.com/en-us/rest/api/storageservices/create-file
	_, err = s.client.NewFileURL(relativePath).Create(ctx, size, headers, azfile.Metadata{})
	if err != nil {
		return 0, err
	}

	if size > 0 {
		var digest []byte
		if opt.HasContentMd5 {
			digest, err = base64.StdEncoding.DecodeString(opt.ContentMd5)
			if err != nil {
				return 0, err
			}
		}

		// Since `Create' only initializes the file, we need to call `UploadRange' to write the contents to the file.
		// Buffer each range so that the SDK can rewind it when it retries a request.
		file := s.client.NewFileURL(relativePath)
		buf := make([]byte, min(size, azfile.FileMaxUploadRangeBytes))
		sum := md5.New()
		for offset := int64(0); offset < size; offset += int64(len(buf)) {
			buf = buf[:min(size-offset, int64(len(buf)))]
			if _, err = io.ReadFull(r, buf); err != nil {
				if err == io.EOF {
					err = io.ErrUnexpectedEOF
				}
				return 0, err
			}
			// Azure checks the MD5 of one range. Check the whole content here when it needs several.
			rangeMD5 := digest
			if opt.HasContentMd5 && size > azfile.FileMaxUploadRangeBytes {
				rangeMD5 = nil
				sum.Write(buf)
				if offset+int64(len(buf)) == size && !bytes.Equal(sum.Sum(nil), digest) {
					return 0, errors.New("content does not match content_md5")
				}
			}
			if _, err = file.UploadRange(ctx, offset, bytes.NewReader(buf), rangeMD5); err != nil {
				return 0, err
			}
		}
	}

	return size, nil
}

// Azure Files has no atomic append. A handle requires a single writer.
func (s *Storage) createAppend(ctx context.Context, name string, opt pairStorageCreateAppend) (*types.Object, error) {
	relative := s.getRelativePath(name)
	if relative == "" || relative == "." || relative == ".." || strings.HasPrefix(relative, "../") || path.IsAbs(relative) || path.Clean(relative) != relative {
		return nil, services.ErrRestrictionDissatisfied
	}
	if err := s.mkDirs(ctx, path.Dir(relative)); err != nil {
		return nil, err
	}
	result, err := s.client.NewFileURL(relative).Create(ctx, 0, azfile.FileHTTPHeaders{ContentType: opt.ContentType}, nil)
	if err != nil {
		return nil, err
	}
	o := s.newObject(true)
	o.Mode, o.Path, o.ID = types.ModeAppend, name, s.getAbsPath(name)
	o.SetAppendOffset(0).SetContentLength(0).SetEtag(string(result.ETag()))
	return o, nil
}

// Check both the length and version to detect replacement at the same offset.
func (s *Storage) appendFile(ctx context.Context, o *types.Object) (azfile.FileURL, int64, error) {
	if o == nil || !o.Mode.IsAppend() {
		return azfile.FileURL{}, 0, services.ErrObjectModeInvalid
	}
	offset, ok := o.GetAppendOffset()
	tag, hasTag := o.GetEtag()
	if !ok || offset < 0 || !hasTag || tag == "" || o.ID == "" || o.ID != s.getAbsPath(o.Path) {
		return azfile.FileURL{}, 0, services.ErrRestrictionDissatisfied
	}
	file := s.client.NewFileURL(s.getRelativePath(o.Path))
	current, err := file.GetProperties(ctx)
	if err != nil {
		return file, 0, err
	}
	if current.ContentLength() != offset || string(current.ETag()) != tag {
		return file, 0, fmt.Errorf("stale append handle: %w", services.ErrRestrictionDissatisfied)
	}
	return file, offset, nil
}

func (s *Storage) writeAppend(ctx context.Context, o *types.Object, r io.Reader, size int64, opt pairStorageWriteAppend) (int64, error) {
	if o == nil || !o.Mode.IsAppend() {
		return 0, services.ErrObjectModeInvalid
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if size < 0 || size > azfile.FileMaxUploadRangeBytes || size > 0 && r == nil {
		return 0, services.ErrRestrictionDissatisfied
	}
	var digest []byte
	if opt.HasContentMd5 {
		var err error
		digest, err = base64.StdEncoding.DecodeString(opt.ContentMd5)
		if err != nil || len(digest) != 16 {
			return 0, services.ErrRestrictionDissatisfied
		}
	}
	// Read before extending the file so short input cannot leave a zero-filled tail.
	data := make([]byte, size)
	if opt.HasIoCallback && r != nil {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}
	if _, err := io.ReadFull(r, data); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return 0, err
	}
	file, offset, err := s.appendFile(ctx, o)
	if err != nil || size == 0 {
		return 0, err
	}
	if offset > azfile.FileMaxSizeInBytes-size {
		return 0, services.ErrRestrictionDissatisfied
	}
	resized, err := file.Resize(ctx, offset+size)
	if err != nil {
		return 0, err
	}
	result, err := file.UploadRange(ctx, offset, bytes.NewReader(data), digest)
	if err != nil {
		recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		// A lost response may mean the write succeeded. Never shrink another version.
		check, checkErr := file.GetProperties(recovery)
		if checkErr != nil || resized.ETag() == "" || check.ETag() != resized.ETag() || check.ContentLength() != offset+size {
			return 0, fmt.Errorf("append outcome uncertain, inspect file: %w", errors.Join(err, checkErr))
		}
		restored, restoreErr := file.Resize(recovery, offset)
		if restoreErr != nil {
			return 0, fmt.Errorf("append rollback failed: %w", errors.Join(err, restoreErr))
		}
		o.SetEtag(string(restored.ETag()))
		return 0, err
	}
	o.SetAppendOffset(offset + size).SetContentLength(offset + size).SetEtag(string(result.ETag()))
	return size, nil
}

func (s *Storage) commitAppend(ctx context.Context, o *types.Object, opt pairStorageCommitAppend) error {
	if _, _, err := s.appendFile(ctx, o); err != nil {
		return err
	}
	o.Mode = types.ModeRead
	return nil
}
