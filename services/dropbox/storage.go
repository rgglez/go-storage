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
package dropbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox"
	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox/files"
	"github.com/google/uuid"

	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/pkg/iowrap"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) commitAppend(ctx context.Context, o *types.Object, opt pairStorageCommitAppend) (err error) {
	rp := o.GetID()

	offset, _ := o.GetAppendOffset()

	sessionId := GetObjectSystemMetadata(o).UploadSessionID

	cursor := &files.UploadSessionCursor{
		SessionId: sessionId,
		Offset:    uint64(offset),
	}

	input := &files.CommitInfo{
		Path: rp,
		Mode: &files.WriteMode{
			Tagged: dropbox.Tagged{
				Tag: files.WriteModeOverwrite,
			},
		},
	}

	finishArg := &files.UploadSessionFinishArg{
		Cursor: cursor,
		Commit: input,
	}

	fileMetadata, err := s.client(ctx).UploadSessionFinish(finishArg, nil)
	if err != nil {
		return
	}

	o.Mode &= ^types.ModeAppend
	if fileMetadata != nil && fileMetadata.IsDownloadable {
		o.Mode |= types.ModeRead
	}

	return nil
}

func (s *Storage) copy(ctx context.Context, src, dst string, opt pairStorageCopy) error {
	return s.relocate(ctx, src, dst, false)
}

func (s *Storage) move(ctx context.Context, src, dst string, opt pairStorageMove) error {
	return s.relocate(ctx, src, dst, true)
}

func (s *Storage) relocate(ctx context.Context, src, dst string, move bool) error {
	if src == "" || dst == "" || strings.HasSuffix(src, "/") || strings.HasSuffix(dst, "/") {
		return services.ErrObjectModeInvalid
	}
	client := s.client(ctx)
	src, dst = s.getAbsPath(src), s.getAbsPath(dst)
	metadata, err := client.GetMetadata(files.NewGetMetadataArg(src))
	if err != nil {
		return err
	}
	source, ok := metadata.(*files.FileMetadata)
	if !ok {
		return services.ErrObjectModeInvalid
	}

	transfer := client.CopyV2
	if move {
		transfer = client.MoveV2
	}
	arg := files.NewRelocationArg(source.Id, dst)
	metadata, err = client.GetMetadata(files.NewGetMetadataArg(dst))
	if err != nil {
		if !errors.Is(formatError(err), services.ErrObjectNotExist) {
			return err
		}
		_, err = transfer(arg)
		return err
	}
	target, ok := metadata.(*files.FileMetadata)
	if !ok {
		return services.ErrObjectModeInvalid
	}
	if source.Id == target.Id {
		return nil
	}

	// Dropbox has no overwrite flag. Keep the previous file in the same
	// folder until publication succeeds. Never auto-rename on a conflict.
	dir, _ := path.Split(dst)
	backup := dir + ".go-storage-" + uuid.NewString()
	saved, err := client.MoveV2(files.NewRelocationArg(target.Id, backup))
	if err != nil {
		return fmt.Errorf("stage destination at %q: %w", backup, err)
	}
	var previous *files.FileMetadata
	if saved != nil {
		previous, _ = saved.Metadata.(*files.FileMetadata)
	}
	if previous == nil || previous.Id != target.Id || previous.Rev == "" {
		err = fmt.Errorf("cannot verify backup at %q", backup)
	} else {
		_, err = transfer(arg)
	}

	// A canceled caller must not prevent recovery of the previous file.
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	cleanup := s.client(cleanupCtx)
	if err != nil {
		if _, restoreErr := cleanup.MoveV2(files.NewRelocationArg(target.Id, dst)); restoreErr != nil {
			return fmt.Errorf("%w (restore %q: %w)", err, backup, restoreErr)
		}
		return err
	}
	if _, err = cleanup.DeleteV2(&files.DeleteArg{Path: backup, ParentRev: previous.Rev}); err != nil {
		return fmt.Errorf("remove backup %q: %w", backup, err)
	}
	return nil
}

func (s *Storage) create(path string, opt pairStorageCreate) (o *types.Object) {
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

func (s *Storage) createAppend(ctx context.Context, path string, opt pairStorageCreateAppend) (o *types.Object, err error) {
	startArg := &files.UploadSessionStartArg{
		Close: false,
		SessionType: &files.UploadSessionType{
			Tagged: dropbox.Tagged{
				Tag: files.UploadSessionTypeSequential,
			},
		},
	}

	res, err := s.client(ctx).UploadSessionStart(startArg, nil)
	if err != nil {
		return
	}

	sm := ObjectSystemMetadata{
		UploadSessionID: res.SessionId,
	}

	o = s.newObject(true)
	o.Mode = types.ModeAppend
	o.ID = s.getAbsPath(path)
	o.Path = path
	o.SetAppendOffset(0)
	o.SetSystemMetadata(sm)
	return o, nil
}

func (s *Storage) createDir(ctx context.Context, path string, opt pairStorageCreateDir) (o *types.Object, err error) {
	rp := s.getAbsPath(path)

	res, err := s.client(ctx).CreateFolderV2(&files.CreateFolderArg{
		Path: rp,
	})
	if err != nil && checkError(err, files.CreateFolderErrorPath, files.WriteErrorConflict, files.WriteConflictErrorFolder) {
		// Omit `path/conflict/folder` (`dir exists` related) error here.
		err = nil
	}
	if err != nil {
		return
	}

	if res != nil {
		// A successful response indicates that the folder is created and the returned `res` is the corresponding `FolderMetadata`.
		o = s.newObject(true)
		o.Mode = types.ModeDir
		o.ID = res.Metadata.Id
		o.Path = path
	} else {
		// `res` is nil when the given path is an existing folder.
		o = s.newObject(false)
		o.Mode = types.ModeDir
		o.ID = rp
		o.Path = path
	}

	return o, nil
}

func (s *Storage) delete(ctx context.Context, path string, opt pairStorageDelete) (err error) {
	rp := s.getAbsPath(path)

	input := &files.DeleteArg{
		Path: rp,
	}

	// If the path is a folder, all its contents will be deleted too.
	// ref: https://www.dropbox.com/developers/documentation/http/documentation#files-delete
	_, err = s.client(ctx).DeleteV2(input)
	if err != nil && checkError(err, files.DeleteErrorPathLookup, files.LookupErrorNotFound) {
		// Omit `path_lookup/not_found` error here.
		// ref: [GSP-46](https://github.com/rgglez/specs/blob/master/rfcs/46-idempotent-delete.md)
		err = nil
	}
	if err != nil {
		return err
	}

	return nil
}

func (s *Storage) list(ctx context.Context, path string, opt pairStorageList) (oi *types.ObjectIterator, err error) {
	if opt.HasListMode && !opt.ListMode.IsDir() && !opt.ListMode.IsPrefix() {
		return nil, services.ListModeInvalidError{Actual: opt.ListMode}
	}
	input := &objectPageStatus{
		limit:     200,
		path:      strings.TrimRight(s.getAbsPath(path), "/"),
		recursive: opt.ListMode.IsPrefix(),
		cursor:    opt.ContinuationToken,
	}
	return types.NewObjectIterator(ctx, s.nextObjectPage, input), nil
}

func (s *Storage) metadata(opt pairStorageMetadata) (meta *types.StorageMeta) {
	meta = types.NewStorageMeta()
	meta.WorkDir = s.workDir
	meta.Name = ""
	// set write restriction
	meta.SetWriteSizeMaximum(writeSizeMaximum)
	// set append restrictions
	meta.SetAppendTotalSizeMaximum(appendTotalSizeMaximum)
	return
}

func (s *Storage) nextObjectPage(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)

	var err error
	var output *files.ListFolderResult

	if input.cursor == "" {
		output, err = s.client(ctx).ListFolder(&files.ListFolderArg{
			Path:      input.path,
			Recursive: input.recursive,
			Limit:     input.limit,
		})
	} else {
		output, err = s.client(ctx).ListFolderContinue(&files.ListFolderContinueArg{
			Cursor: input.cursor,
		})
	}
	if err != nil {
		return err
	}

	for _, v := range output.Entries {
		var o *types.Object
		var entry files.Metadata
		switch meta := v.(type) {
		case *files.FolderMetadata:
			entry = meta.Metadata
			o = s.formatFolderObject(input.path, meta)
		case *files.FileMetadata:
			entry = meta.Metadata
			o = s.formatFileObject(input.path, meta)
		default:
			continue
		}
		// Recursive pages may contain files from several subdirectories.
		name := entry.PathDisplay
		if name == "" {
			name = entry.PathLower
		}
		if name == "" {
			name = input.path + "/" + entry.Name
		}
		o.Path = s.getRelPath(name)
		if o.Mode.IsDir() {
			o.Path += "/"
		}
		page.Data = append(page.Data, o)
	}

	if !output.HasMore {
		return types.IterateDone
	}

	return continuation.Advance(&input.cursor, output.Cursor)
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	rp := s.getAbsPath(path)

	input := &files.DownloadArg{
		Path: rp,
	}

	input.ExtraHeaders = make(map[string]string)
	if opt.HasOffset && !opt.HasSize {
		input.ExtraHeaders["Range"] = fmt.Sprintf("bytes=%d-", opt.Offset)
	} else if !opt.HasOffset && opt.HasSize {
		input.ExtraHeaders["Range"] = fmt.Sprintf("bytes=0-%d", opt.Size-1)
	} else if opt.HasOffset && opt.HasSize {
		input.ExtraHeaders["Range"] = fmt.Sprintf("bytes=%d-%d", opt.Offset, opt.Offset+opt.Size-1)
	}

	_, rc, err := s.client(ctx).Download(input)
	if err != nil {
		return 0, err
	}

	defer rc.Close()
	if opt.HasIoCallback {
		rc = iowrap.CallbackReadCloser(rc, opt.IoCallback)
	}

	return io.Copy(w, rc)
}

func (s *Storage) stat(ctx context.Context, path string, opt pairStorageStat) (o *types.Object, err error) {
	rp := s.getAbsPath(path)

	input := &files.GetMetadataArg{
		Path: rp,
	}

	output, err := s.client(ctx).GetMetadata(input)
	if err != nil {
		return nil, err
	}

	switch meta := output.(type) {
	case *files.FolderMetadata:
		o = s.formatFolderObject(path, meta)
	case *files.FileMetadata:
		o = s.formatFileObject(path, meta)
	default:
		return nil, services.ErrObjectModeInvalid
	}
	o.Path = path
	return o, nil
}

func (s *Storage) write(ctx context.Context, path string, r io.Reader, size int64, opt pairStorageWrite) (n int64, err error) {
	if size > writeSizeMaximum {
		err = fmt.Errorf("size limit exceeded: %w", services.ErrRestrictionDissatisfied)
		return
	}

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

	input := &files.UploadArg{
		CommitInfo: files.CommitInfo{
			Path: rp,
			Mode: &files.WriteMode{
				Tagged: dropbox.Tagged{
					Tag: files.WriteModeOverwrite,
				},
			},
		},
	}

	_, err = s.client(ctx).Upload(input, r)
	if err != nil {
		return 0, err
	}

	return size, nil
}

func (s *Storage) writeAppend(ctx context.Context, o *types.Object, r io.Reader, size int64, opt pairStorageWriteAppend) (n int64, err error) {
	sessionId := GetObjectSystemMetadata(o).UploadSessionID

	offset := o.MustGetAppendOffset()

	cursor := &files.UploadSessionCursor{
		SessionId: sessionId,
		Offset:    uint64(offset),
	}

	appendArg := &files.UploadSessionAppendArg{
		Cursor: cursor,
		Close:  false,
	}

	err = s.client(ctx).UploadSessionAppendV2(appendArg, r)
	if err != nil {
		return
	}

	offset += size
	o.SetAppendOffset(offset)

	return size, nil
}
