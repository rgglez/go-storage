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
	"io"

	"github.com/Azure/azure-storage-blob-go/azblob"

	"github.com/rgglez/go-storage/v5/pkg/multipart"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

const maxPageBlobSize = 8 << 40 // 8 TiB

func (s *Storage) createPage(ctx context.Context, path string, opt pairStorageCreatePage) (*types.Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key, err := s.blobKey(path)
	if err != nil {
		return nil, err
	}
	if !opt.HasSize || opt.Size <= 0 || opt.Size > maxPageBlobSize || opt.Size%azblob.PageBlobPageBytes != 0 {
		return nil, services.ErrRestrictionDissatisfied
	}
	_, err = s.bucket.NewPageBlobURL(key).Create(ctx, opt.Size, 0, azblob.BlobHTTPHeaders{ContentType: opt.ContentType}, nil, azblob.BlobAccessConditions{}, azblob.PremiumPageBlobAccessTierNone, nil, azblob.ClientProvidedKeyOptions{})
	if err != nil {
		return nil, err
	}
	o := s.newObject(true)
	o.ID, o.Path, o.Mode = key, path, types.ModeRead|types.ModePage
	o.SetContentLength(opt.Size)
	if opt.HasContentType {
		o.SetContentType(opt.ContentType)
	}
	return o, nil
}

func (s *Storage) writePage(ctx context.Context, o *types.Object, r io.Reader, size, offset int64, opt pairStorageWritePage) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if err := s.checkBlob(o, types.ModePage); err != nil {
		return 0, err
	}
	if size <= 0 || size > azblob.PageBlobMaxUploadPagesBytes || size%azblob.PageBlobPageBytes != 0 || offset < 0 || offset%azblob.PageBlobPageBytes != 0 || offset > maxPageBlobSize-size {
		return 0, services.ErrRestrictionDissatisfied
	}
	if capacity, ok := o.GetContentLength(); !ok || size > capacity || offset > capacity-size {
		return 0, services.ErrRestrictionDissatisfied
	}
	var md5 []byte
	var err error
	if opt.HasContentMd5 {
		md5, err = multipart.MD5(opt.ContentMd5)
		if err != nil {
			return 0, err
		}
	}
	body, err := multipart.Prepare(ctx, r, size, azblob.PageBlobMaxUploadPagesBytes, opt.IoCallback)
	if err != nil {
		return 0, err
	}
	defer body.Close()
	_, err = s.bucket.NewPageBlobURL(o.ID).UploadPages(ctx, offset, &uploadBody{body}, azblob.PageBlobAccessConditions{}, md5, azblob.ClientProvidedKeyOptions{})
	if err != nil {
		return 0, err
	}
	return size, nil
}
