package azblob

import (
	"context"
	"encoding/base64"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Azure/azure-storage-blob-go/azblob"
	"github.com/google/uuid"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// Azure associates staged blocks with a blob, not an upload ID. A separate
// block blob per session keeps commits and aborts isolated for the same key.
const stagingPrefix = ".go-storage-multipart-v1/"

// The pinned SDK decodes GetBlockList sizes into signed int32 fields.
const maxPartSize = min(azblob.BlockBlobMaxStageBlockBytes, math.MaxInt32)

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

func (s *Storage) multipartObject(path, key, id string) *types.Object {
	o := s.newObject(true)
	o.ID, o.Path, o.Mode = key, path, types.ModePart
	return o.SetMultipartID(id)
}

func (s *Storage) upload(o *types.Object) (key, id string, err error) {
	if o == nil || !o.Mode.IsPart() {
		return "", "", services.ErrObjectModeInvalid
	}
	id, _ = o.GetMultipartID()
	key, err = stagingKey(o.ID, id)
	return key, id, err
}

// All block IDs on a blob must have equal length. Restaging an index replaces
// its previous content. The returned Part.ETag identifies that session slot.
func blockID(id string, index int) string {
	return base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%05d", id, index)))
}

func blockIndex(id, name string) (int, error) {
	raw, err := base64.StdEncoding.DecodeString(name)
	if err != nil || len(raw) != len(id)+6 {
		return 0, services.ErrRestrictionDissatisfied
	}
	i, err := strconv.Atoi(string(raw[len(id)+1:]))
	if err != nil || i < 0 || i >= azblob.BlockBlobMaxBlocks || blockID(id, i) != name {
		return 0, services.ErrRestrictionDissatisfied
	}
	return i, nil
}

func (s *Storage) removeStage(ctx context.Context, key string, match azblob.ETag) error {
	ac := azblob.BlobAccessConditions{ModifiedAccessConditions: azblob.ModifiedAccessConditions{IfMatch: match}}
	_, err := s.bucket.NewBlobURL(key).Delete(ctx, azblob.DeleteSnapshotsOptionNone, ac)
	if checkError(err, azblob.ServiceCodeBlobNotFound) {
		return nil
	}
	return err
}

func (s *Storage) nextUploadPage(ctx context.Context, page *types.ObjectPage) error {
	input := page.Status.(*objectPageStatus)
	// Only the complete six-bit groups are common to every matching key.
	prefix := base64.RawURLEncoding.EncodeToString([]byte(input.prefix))
	result, err := s.bucket.ListBlobsFlatSegment(ctx, input.marker, azblob.ListBlobsSegmentOptions{
		Prefix: stagingPrefix + prefix[:len(input.prefix)*8/6], MaxResults: input.maxResults,
	})
	if err != nil {
		return formatError(err)
	}
	for _, item := range result.Segment.BlobItems {
		key, id, ok := parseStage(item.Name)
		if ok && strings.HasPrefix(key, input.prefix) {
			page.Data = append(page.Data, s.multipartObject(s.getRelPath(key), key, id))
		}
	}
	if !result.NextMarker.NotDone() {
		return types.IterateDone
	}
	input.marker = result.NextMarker
	return nil
}
