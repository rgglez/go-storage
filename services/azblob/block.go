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
	"context"
	"encoding/base64"
	"io"
	"sort"
	"strings"

	"github.com/Azure/azure-storage-blob-go/azblob"

	"github.com/rgglez/go-storage/v5/pkg/multipart"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// The SDK validates pointer bodies differently from struct values. Keep Close
// with the caller so the prepared file is removed exactly once.
type uploadBody struct{ io.ReadSeeker }

func (s *Storage) blobKey(path string) (string, error) {
	key := s.getAbsPath(path)
	if path == "" || key == "" || strings.HasPrefix(key, stagingPrefix) {
		return "", services.ErrRestrictionDissatisfied
	}
	return key, nil
}

func (s *Storage) checkBlob(o *types.Object, mode types.ObjectMode) error {
	if o == nil || o.Mode&mode == 0 {
		return services.ErrObjectModeInvalid
	}
	key, err := s.blobKey(o.Path)
	if err != nil || key != o.ID {
		return services.ErrRestrictionDissatisfied
	}
	return nil
}

// Block staging is native to the destination key. Opening a handle must not
// truncate a published blob or discard blocks already staged for that key.
func (s *Storage) createBlock(ctx context.Context, path string, _ pairStorageCreateBlock) (*types.Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key, err := s.blobKey(path)
	if err != nil {
		return nil, err
	}
	o := s.newObject(true)
	o.Path, o.ID, o.Mode = path, key, types.ModeBlock
	return o, nil
}

// The public ID is the original byte string. Only the wire format uses Base64.
func encodeBlockID(id string) (string, error) {
	if len(id) == 0 || len(id) > 64 {
		return "", services.ErrRestrictionDissatisfied
	}
	return base64.StdEncoding.EncodeToString([]byte(id)), nil
}

func (s *Storage) writeBlock(ctx context.Context, o *types.Object, r io.Reader, size int64, bid string, opt pairStorageWriteBlock) (int64, error) {
	if err := s.checkBlob(o, types.ModeBlock); err != nil {
		return 0, err
	}
	id, err := encodeBlockID(bid)
	if err != nil {
		return 0, err
	}
	var md5 []byte
	if opt.HasContentMd5 {
		md5, err = multipart.MD5(opt.ContentMd5)
		if err != nil {
			return 0, err
		}
	}
	body, err := multipart.Prepare(ctx, r, size, maxPartSize, opt.IoCallback)
	if err != nil {
		return 0, err
	}
	defer body.Close()
	_, err = s.bucket.NewBlockBlobURL(o.ID).StageBlock(ctx, id, &uploadBody{body}, azblob.LeaseAccessConditions{}, md5, azblob.ClientProvidedKeyOptions{})
	if err != nil {
		return 0, err
	}
	return size, nil
}

func (s *Storage) listBlock(ctx context.Context, o *types.Object, _ pairStorageListBlock) (*types.BlockIterator, error) {
	if err := s.checkBlob(o, types.ModeBlock); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path := o.Path
	blob := s.bucket.NewBlockBlobURL(o.ID)
	return types.NewBlockIterator(ctx, func(ctx context.Context, page *types.BlockPage) error {
		result, err := blob.GetBlockList(ctx, azblob.BlockListAll, azblob.LeaseAccessConditions{})
		if checkError(err, azblob.ServiceCodeBlobNotFound) {
			return types.IterateDone
		}
		if err != nil {
			return s.formatError("list_block", err, path)
		}
		// CommitBlockList selects Latest: an uncommitted block overrides a
		// committed block with the same ID. List each selectable ID once.
		latest := make(map[string]int64)
		for _, blocks := range [][]azblob.Block{result.CommittedBlocks, result.UncommittedBlocks} {
			for _, b := range blocks {
				raw, err := base64.StdEncoding.DecodeString(b.Name)
				if err != nil || len(raw) == 0 || len(raw) > 64 || b.Size < 0 {
					return services.ErrRestrictionDissatisfied
				}
				latest[string(raw)] = int64(b.Size)
			}
		}
		for id, size := range latest {
			page.Data = append(page.Data, &types.Block{ID: id, Size: size})
		}
		sort.Slice(page.Data, func(i, j int) bool { return page.Data[i].ID < page.Data[j].ID })
		return types.IterateDone
	}, nil), nil
}

func (s *Storage) combineBlock(ctx context.Context, o *types.Object, bids []string, opt pairStorageCombineBlock) error {
	if err := s.checkBlob(o, types.ModeBlock); err != nil {
		return err
	}
	if len(bids) == 0 || len(bids) > azblob.BlockBlobMaxBlocks {
		return services.ErrRestrictionDissatisfied
	}
	ids := make([]string, len(bids))
	for i, bid := range bids {
		if len(bid) != len(bids[0]) {
			return services.ErrRestrictionDissatisfied
		}
		id, err := encodeBlockID(bid)
		if err != nil {
			return err
		}
		ids[i] = id
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.bucket.NewBlockBlobURL(o.ID).CommitBlockList(ctx, ids, azblob.BlobHTTPHeaders{ContentType: opt.ContentType}, nil, azblob.BlobAccessConditions{}, azblob.AccessTierType(opt.AccessTier), nil, azblob.ClientProvidedKeyOptions{})
	if err == nil {
		o.Mode |= types.ModeRead
	}
	return err
}
