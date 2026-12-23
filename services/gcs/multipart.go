package gcs

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	gs "cloud.google.com/go/storage"
	"github.com/google/uuid"
	"google.golang.org/api/iterator"

	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// The pinned SDK has no multipart upload sessions. Each upload is a marker
// object, each part a temporary object below it, and CompleteMultipart
// composes the parts into the destination.
const stagingPrefix = ".go-storage-multipart-v1/"

const (
	maxParts = 10000
	// GCS accepts at most 32 sources in one compose request.
	composeLimit = 32
	// GCS objects are limited to 5 TiB.
	maxPartSize = 5 << 40
	// Without an explicit type the SDK would sniff the empty marker.
	defaultContentType = "application/octet-stream"
)

func stagingKey(key, id string) (string, error) {
	u, err := uuid.Parse(id)
	if err != nil || u.String() != id || key == "" || strings.HasPrefix(key, stagingPrefix) {
		return "", services.ErrRestrictionDissatisfied
	}
	return stagingPrefix + base64.RawURLEncoding.EncodeToString([]byte(key)) + "." + id, nil
}

func parseStage(name string) (key, id string, ok bool) {
	encoded, id, ok := strings.Cut(strings.TrimPrefix(name, stagingPrefix), ".")
	if !ok {
		return "", "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", "", false
	}
	expected, err := stagingKey(string(raw), id)
	return string(raw), id, err == nil && expected == name
}

func partKey(stage string, index int) string {
	return fmt.Sprintf("%s/%05d", stage, index)
}

// partIndex returns false for the intermediate objects of a compose tree.
func partIndex(stage, name string) (int, bool) {
	digits, ok := strings.CutPrefix(name, stage+"/")
	if !ok || len(digits) != 5 {
		return 0, false
	}
	i, err := strconv.Atoi(digits)
	return i, err == nil && i >= 0 && i < maxParts && partKey(stage, i) == name
}

func (s *Storage) multipartObject(path, key, id string) *types.Object {
	o := s.newObject(true)
	o.ID, o.Path, o.Mode = key, path, types.ModePart
	return o.SetMultipartID(id)
}

func (s *Storage) upload(o *types.Object) (string, error) {
	if o == nil || !o.Mode.IsPart() {
		return "", services.ErrObjectModeInvalid
	}
	id, _ := o.GetMultipartID()
	return stagingKey(o.ID, id)
}

// writeObject uploads exactly size bytes through w, created with a context
// that cancel ends. Cancelling before Close aborts the upload, so a short
// source never publishes data.
func writeObject(w *gs.Writer, cancel context.CancelFunc, r io.Reader, size int64) (*gs.ObjectAttrs, error) {
	if size < 0 || (r == nil && size != 0) {
		cancel()
		return nil, services.ErrRestrictionDissatisfied
	}
	if r == nil {
		r = bytes.NewReader(nil)
	}
	n, err := io.Copy(w, io.LimitReader(r, size))
	if err == nil && n != size {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		cancel()
		_ = w.Close()
		return nil, err
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	return w.Attrs(), nil
}

func decodeMD5(v string) ([]byte, error) {
	md5, err := base64.StdEncoding.DecodeString(v)
	if err != nil || len(md5) != 16 {
		return nil, services.ErrRestrictionDissatisfied
	}
	return md5, nil
}

// parts lists the uploaded parts in index order, as zero-padded names sort.
func (s *Storage) parts(ctx context.Context, stage string, token pageToken) *types.PartIterator {
	return types.NewPartIterator(ctx, func(ctx context.Context, page *types.PartPage) error {
		q := &gs.Query{Prefix: stage + "/"}
		objects, next, err := readPage(s.bucket.Objects(ctx, q), token)
		if err != nil {
			return formatError(err)
		}
		for _, attrs := range objects {
			if i, ok := partIndex(stage, attrs.Name); ok {
				page.Data = append(page.Data, &types.Part{Index: i, Size: attrs.Size, ETag: strconv.FormatInt(attrs.Generation, 10)})
			}
		}
		return token.advance(next)
	}, &token)
}

// removeStage deletes the parts before the marker, so an interrupted abort
// stays visible and can be repeated.
func (s *Storage) removeStage(ctx context.Context, stage string) error {
	it := s.bucket.Objects(ctx, &gs.Query{Prefix: stage + "/"})
	for {
		attrs, err := it.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return err
		}
		if err = s.bucket.Object(attrs.Name).Delete(ctx); err != nil && !errors.Is(err, gs.ErrObjectNotExist) {
			return err
		}
	}
	if err := s.bucket.Object(stage).Delete(ctx); err != nil && !errors.Is(err, gs.ErrObjectNotExist) {
		return err
	}
	return nil
}

func (s *Storage) nextUploadPage(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)
	// Only the complete six-bit groups are common to every matching key.
	prefix := base64.RawURLEncoding.EncodeToString([]byte(input.prefix))
	query := &gs.Query{Prefix: stagingPrefix + prefix[:len(input.prefix)*8/6], Delimiter: "/"}
	objects, next, err := readPage(s.bucket.Objects(ctx, query), input.pageToken)
	if err != nil {
		return formatError(err)
	}
	for _, v := range objects {
		key, id, ok := parseStage(v.Name)
		if v.Prefix == "" && ok && strings.HasPrefix(key, input.prefix) {
			page.Data = append(page.Data, s.multipartObject(s.getRelPath(key), key, id))
		}
	}
	return input.advance(next)
}
