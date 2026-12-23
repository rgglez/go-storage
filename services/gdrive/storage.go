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
package gdrive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"

	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

const directoryMimeType = "application/vnd.google-apps.folder"

func (s *Storage) copy(ctx context.Context, src, dst string, opt pairStorageCopy) error {
	return s.transfer(ctx, src, dst, false)
}

func (s *Storage) move(ctx context.Context, src, dst string, opt pairStorageMove) error {
	return s.transfer(ctx, src, dst, true)
}

func (s *Storage) transfer(ctx context.Context, src, dst string, move bool) error {
	if src == "" || dst == "" || strings.HasSuffix(src, "/") || strings.HasSuffix(dst, "/") {
		return services.ErrObjectModeInvalid
	}
	src, dst = s.getAbsPath(src), s.getAbsPath(dst)
	// Resolve both names afresh. A stale ID could refer to a different path.
	source, err := s.lookup(ctx, src)
	if err != nil {
		return err
	}
	if source == nil {
		return services.ErrObjectNotExist
	}
	if source.MimeType == directoryMimeType {
		return services.ErrObjectModeInvalid
	}
	dir, name := path.Split(dst)
	parent, err := s.createDirs(ctx, dir)
	if err != nil {
		return err
	}
	target, err := s.searchContentInDir(ctx, parent, name)
	if err != nil {
		return err
	}
	if target != nil {
		if target.MimeType == directoryMimeType {
			return services.ErrObjectModeInvalid
		}
		if target.Id == source.Id {
			return nil
		}
	}

	defer s.cache.Del(dst)
	if move {
		defer s.cache.Del(src)
		update := s.service.Files.Update(source.Id, &drive.File{Name: name})
		if srcDir, _ := path.Split(src); srcDir != dir {
			if len(source.Parents) != 1 {
				return fmt.Errorf("move requires a single source parent: %w", services.ErrCapabilityInsufficient)
			}
			update.AddParents(parent).RemoveParents(source.Parents[0])
		}
		_, err = update.Context(ctx).Do()
	} else {
		file := &drive.File{Name: name, Parents: []string{parent}}
		_, err = s.service.Files.Copy(source.Id, file).Context(ctx).Do()
	}
	if err != nil || target == nil {
		return err
	}

	// Drive allows duplicate names. Only retire the old ID after the new
	// file is in place. Never delete the old file on a failed transfer.
	_, err = s.service.Files.Update(target.Id, &drive.File{Trashed: true}).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("transfer succeeded but could not trash previous file %q: %w", target.Id, err)
	}
	return nil
}

func (s *Storage) create(path string, opt pairStorageCreate) (o *types.Object) {
	o = s.newObject(false)
	o.ID = s.getAbsPath(path)
	o.Path = path
	return o
}

func (s *Storage) createDir(ctx context.Context, path string, opt pairStorageCreateDir) (o *types.Object, err error) {

	_, err = s.createDirs(ctx, s.getAbsPath(path))

	if err != nil {
		return nil, err
	}

	o = s.newObject(true)
	o.ID = s.getAbsPath(path)
	o.Path = path
	o.Mode = types.ModeDir

	return o, nil

}

// This function is very similar to `createDir` but has different uses. Unlike `creatDir`, it
// is mainly responsible for communicating with gdrive API
func (s *Storage) createDirs(ctx context.Context, path string) (parentsId string, err error) {
	pathUnits := strings.Split(path, "/")
	parentsId = "root"

	for _, v := range pathUnits {
		// TODO: use `strings.Split` to split path is not perfect, maybe
		// we should add a helper function to do this.
		if v != "" {
			parentsId, err = s.mkDir(ctx, parentsId, v)
			if err != nil {
				return "", err
			}
		}
	}

	return parentsId, nil
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) error {
	fileID, err := s.pathToId(ctx, path)
	if err != nil || fileID == "" {
		return err
	}
	if fileID == "root" {
		return services.ErrObjectModeInvalid
	}
	defer s.cache.Del(s.getAbsPath(path))
	err = s.service.Files.Delete(fileID).Context(ctx).Do()
	var apiErr *googleapi.Error
	if errors.As(err, &apiErr) && apiErr.Code == 404 {
		return nil
	}
	return err
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	input := &objectPageStatus{
		limit:     200,
		pageToken: opt.ContinuationToken,
		path:      path,
	}

	if !opt.HasListMode || opt.ListMode.IsDir() {
		return types.NewObjectIterator(ctx, s.nextObjectPage, input), nil
	} else {
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}
}

func (s *Storage) metadata(opt pairStorageMetadata) (meta *types.StorageMeta) {
	meta = types.NewStorageMeta()
	meta.Name = s.name
	meta.WorkDir = s.workDir
	return meta
}

// Create a directory by passing it's name and the parents' fileId.
// It will return the fileId of the directory whether it exist or not.
// If error occurs, it will return an empty string and error.
func (s *Storage) mkDir(ctx context.Context, parents string, dirName string) (string, error) {
	existing, err := s.searchContentInDir(ctx, parents, dirName)
	if err != nil {
		return "", err
	}
	// Simply return the fileId if the directory already exist
	if existing != nil {
		if existing.MimeType != directoryMimeType {
			return "", services.ErrObjectModeInvalid
		}
		return existing.Id, nil
	}

	// create a directory if not exist
	dir := &drive.File{
		Name:     dirName,
		Parents:  []string{parents},
		MimeType: directoryMimeType,
	}
	f, err := s.service.Files.Create(dir).Context(ctx).Do()
	if err != nil {
		return "", err
	}
	return f.Id, nil
}

func (s *Storage) nextObjectPage(ctx context.Context, page *types.ObjectPage) (err error) {
	input := page.Status.(*objectPageStatus)

	var dirId string
	dirId, err = s.pathToId(ctx, input.path)
	if err != nil {
		return err
	}

	// When dirId is empty, the path is an empty dir. We should directly return IterateDone
	if dirId == "" {
		return types.IterateDone
	}

	q := s.service.Files.List().PageSize(int64(input.limit)).
		Q(fmt.Sprintf("'%s' in parents and trashed = false", dirId)).
		Context(ctx).Fields("*")

	if input.pageToken != "" {
		q = q.PageToken(input.pageToken)
	}
	r, err := q.Do()

	if err != nil {
		return err
	}

	for _, f := range r.Files {
		o := s.newObject(true)
		o.SetContentLength(f.Size)
		o.Path = path.Join(input.path, f.Name)
		switch f.MimeType {
		case directoryMimeType:
			o.Mode = types.ModeDir
		default:
			o.Mode = types.ModeRead
		}
		page.Data = append(page.Data, o)
	}

	if r.NextPageToken == "" {
		return types.IterateDone
	}

	return continuation.Advance(&input.pageToken, r.NextPageToken)
}

func (s *Storage) pathToId(ctx context.Context, path string) (string, error) {
	key := s.getAbsPath(path)
	if id, found := s.getCache(key); found {
		return id, nil
	}
	file, err := s.lookup(ctx, key)
	if err != nil || file == nil {
		return "", err
	}
	s.setCache(key, file.Id)
	return file.Id, nil
}

func (s *Storage) lookup(ctx context.Context, key string) (*drive.File, error) {
	file := &drive.File{Id: "root", MimeType: directoryMimeType}
	for _, name := range strings.Split(key, "/") {
		if name == "" {
			continue
		}
		if file.MimeType != directoryMimeType {
			return nil, services.ErrObjectModeInvalid
		}
		var err error
		file, err = s.searchContentInDir(ctx, file.Id, name)
		if err != nil || file == nil {
			return nil, err
		}
	}
	return file, nil
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	fileId, err := s.pathToId(ctx, path)
	if err != nil {
		return 0, err
	}
	if fileId == "" {
		return 0, services.ErrObjectNotExist
	}
	fileGetCall := s.service.Files.Get(fileId)
	if opt.HasOffset && !opt.HasSize {
		rangeBytes := fmt.Sprintf("bytes=%d-", opt.Offset)
		fileGetCall.Header().Add("Range", rangeBytes)
	} else if !opt.HasOffset && opt.HasSize {
		rangeBytes := fmt.Sprintf("bytes=0-%d", opt.Size-1)
		fileGetCall.Header().Add("Range", rangeBytes)
	} else if opt.HasOffset && opt.HasSize {
		rangeBytes := fmt.Sprintf("bytes=%d-%d", opt.Offset, opt.Offset+opt.Size-1)
		fileGetCall.Header().Add("Range", rangeBytes)
	}
	f, err := fileGetCall.Context(ctx).Download()
	if err != nil {
		return 0, err
	}

	defer f.Body.Close()
	rc := f.Body
	if opt.HasIoCallback {
		rc = iowrap.CallbackReadCloser(rc, opt.IoCallback)
	}

	return io.Copy(w, rc)
}

// Drive permits duplicate names. Refuse ambiguous paths, including
// duplicates split across pages, instead of modifying an arbitrary file.
func (s *Storage) searchContentInDir(ctx context.Context, parent, name string) (*drive.File, error) {
	escaped := strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(name)
	q := fmt.Sprintf("name = '%s' and '%s' in parents and trashed = false", escaped, parent)
	call := s.service.Files.List().Context(ctx).Q(q).PageSize(2).
		Fields("nextPageToken,incompleteSearch,files(id,mimeType,parents)")
	var match *drive.File
	for {
		page, err := call.Do()
		if err != nil {
			return nil, err
		}
		if page.IncompleteSearch {
			return nil, fmt.Errorf("incomplete search for %q", name)
		}
		for _, file := range page.Files {
			if match != nil {
				return nil, fmt.Errorf("ambiguous name %q: %w", name, services.ErrCapabilityInsufficient)
			}
			match = file
		}
		if page.NextPageToken == "" {
			return match, nil
		}
		call.PageToken(page.NextPageToken)
	}
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	content, err := s.pathToId(ctx, path)
	if err != nil {
		return nil, err
	}
	if content == "" {
		return nil, services.ErrObjectNotExist
	}

	rp := s.getAbsPath(path)
	o = s.newObject(true)
	o.ID = rp
	o.Path = path

	file, err := s.service.Files.Get(content).Context(ctx).Fields("mimeType,size").Do()
	if err != nil {
		return nil, err
	}

	if file.MimeType == directoryMimeType {
		o.Mode |= types.ModeDir
	} else {
		o.Mode = types.ModeRead
	}

	o.SetContentLength(file.Size)

	return o, nil
}

// First we need make sure this file is not exist.
// If it is, then we upload it, or we will overwrite it.
func (s *Storage) write(ctx context.Context, key string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	// According to GSP-751, we should allow the user to pass in a nil io.Reader.
	// ref: https://github.com/rgglez/go-storage/blob/master/docs/rfcs/751-write-empty-file-behavior.md
	if r == nil && size != 0 {
		return 0, fmt.Errorf("reader is nil but size is not nil")
	}

	// Parent directory of the file
	parentsId := "root"

	r = io.LimitReader(r, size)

	if opt.HasIoCallback {
		r = iowrap.CallbackReader(r, opt.IoCallback)
	}

	var media []googleapi.MediaOption
	if opt.HasContentType {
		media = append(media, googleapi.ContentType(opt.ContentType))
	}

	fileId, err := s.pathToId(ctx, key)

	if err != nil {
		return 0, err
	}

	// fileId can be empty when err is nil
	if fileId == "" {
		// upload
		dirs, fileName := path.Split(s.getAbsPath(key))

		if dirs != "" {
			parentsId, err = s.createDirs(ctx, dirs)
			if err != nil {
				return 0, err
			}

		}

		file := &drive.File{
			Name:    fileName,
			Parents: []string{parentsId},
		}
		_, err = s.service.Files.Create(file).Context(ctx).Media(r, media...).Do()

		if err != nil {
			return 0, err
		}

	} else {
		// update
		newFile := &drive.File{Name: path.Base(key)}
		_, err = s.service.Files.Update(fileId, newFile).Context(ctx).Media(r, media...).Do()

		if err != nil {
			return 0, err
		}
	}

	return size, nil
}
