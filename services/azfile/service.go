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
	"context"
	"io"
	"strings"

	"github.com/Azure/azure-storage-file-go/azfile"

	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func checkShare(ctx context.Context, name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\?#%") {
		return services.ErrRestrictionDissatisfied
	}
	return ctx.Err()
}

func (s *Service) create(ctx context.Context, name string, opt pairServiceCreate) (types.Storager, error) {
	if err := checkShare(ctx, name); err != nil {
		return nil, err
	}
	if _, err := s.client.NewShareURL(name).Create(ctx, nil, 0); err != nil {
		return nil, err
	}
	return s.storageFor(name), nil
}

func (s *Service) get(ctx context.Context, name string, opt pairServiceGet) (types.Storager, error) {
	if err := checkShare(ctx, name); err != nil {
		return nil, err
	}
	if _, err := s.client.NewShareURL(name).GetProperties(ctx); err != nil {
		return nil, err
	}
	return s.storageFor(name), nil
}

func (s *Service) delete(ctx context.Context, name string, opt pairServiceDelete) error {
	if err := checkShare(ctx, name); err != nil {
		return err
	}
	_, err := s.client.NewShareURL(name).Delete(ctx, azfile.DeleteSnapshotsOptionNone)
	if checkError(err, fileNotFound) {
		return nil
	}
	return err
}

func (s *Service) list(ctx context.Context, opt pairServiceList) (*types.StoragerIterator, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var marker azfile.Marker
	return types.NewStoragerIterator(ctx, func(ctx context.Context, page *types.StoragerPage) error {
		result, err := s.client.ListSharesSegment(ctx, marker, azfile.ListSharesOptions{MaxResults: 200})
		if err != nil {
			return s.formatError("list", err, "")
		}
		if marker.Val != nil && result.NextMarker.Val != nil && *marker.Val == *result.NextMarker.Val {
			return s.formatError("list", io.ErrNoProgress, "")
		}
		for _, share := range result.ShareItems {
			page.Data = append(page.Data, s.storageFor(share.Name))
		}
		marker = result.NextMarker
		if marker.Val == nil || !marker.NotDone() {
			return types.IterateDone
		}
		return nil
	}, nil), nil
}
