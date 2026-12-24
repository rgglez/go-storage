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
package storj

import (
	"context"
	"errors"

	"storj.io/uplink"

	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

type bucketIterator interface {
	Next() bool
	Item() *uplink.Bucket
	Err() error
}

type bucketClient interface {
	CreateBucket(context.Context, string) (*uplink.Bucket, error)
	StatBucket(context.Context, string) (*uplink.Bucket, error)
	DeleteBucket(context.Context, string) (*uplink.Bucket, error)
	listBuckets(context.Context, string) bucketIterator
}

type projectBuckets struct{ *uplink.Project }

func (p projectBuckets) listBuckets(ctx context.Context, cursor string) bucketIterator {
	return p.ListBuckets(ctx, &uplink.ListBucketsOptions{Cursor: cursor})
}

func checkBucket(ctx context.Context, name string) error {
	if name == "" {
		return services.ErrRestrictionDissatisfied
	}
	return ctx.Err()
}

func (s *Service) create(ctx context.Context, name string, opt pairServiceCreate) (types.Storager, error) {
	if err := checkBucket(ctx, name); err != nil {
		return nil, err
	}
	if _, err := s.buckets.CreateBucket(ctx, name); err != nil {
		return nil, err
	}
	return s.f.storageFor(s.project, name), nil
}

func (s *Service) get(ctx context.Context, name string, opt pairServiceGet) (types.Storager, error) {
	if err := checkBucket(ctx, name); err != nil {
		return nil, err
	}
	if _, err := s.buckets.StatBucket(ctx, name); err != nil {
		return nil, err
	}
	return s.f.storageFor(s.project, name), nil
}

func (s *Service) delete(ctx context.Context, name string, opt pairServiceDelete) error {
	if err := checkBucket(ctx, name); err != nil {
		return err
	}
	_, err := s.buckets.DeleteBucket(ctx, name)
	if errors.Is(err, uplink.ErrBucketNotFound) {
		return nil
	}
	return err
}

func (s *Service) list(ctx context.Context, opt pairServiceList) (*types.StoragerIterator, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cursor := opt.ContinuationToken
	it := s.buckets.listBuckets(ctx, cursor)
	return types.NewStoragerIterator(ctx, func(ctx context.Context, page *types.StoragerPage) error {
		if err := ctx.Err(); err != nil {
			return s.formatError("list", err, "")
		}
		if !it.Next() {
			if err := it.Err(); err != nil {
				return s.formatError("list", err, "")
			}
			return types.IterateDone
		}
		if err := continuation.Advance(&cursor, it.Item().Name); err != nil {
			return err
		}
		page.Data = append(page.Data, s.f.storageFor(s.project, cursor))
		return nil
	}, continuation.TokenFunc(func() string { return cursor })), nil
}
