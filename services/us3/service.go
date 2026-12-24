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
package us3

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// US3's S3 compatibility layer does not provide CreateBucket or DeleteBucket.
// The UCloud management API signs sorted, unescaped parameters before encoding.
func signature(params url.Values, private string) string {
	h := sha1.New()
	for _, key := range slices.Sorted(maps.Keys(params)) {
		io.WriteString(h, key)
		io.WriteString(h, params.Get(key))
	}
	io.WriteString(h, private)
	return hex.EncodeToString(h.Sum(nil))
}

type bucket struct{ BucketName string }

func (s *Service) buckets(ctx context.Context, action, name string, offset int) ([]bucket, error) {
	if name != "" && !bucketName.MatchString(name) {
		return nil, services.ErrRestrictionDissatisfied
	}
	c := s.client
	q := url.Values{"Action": {action}, "PublicKey": {c.public}, "Region": {c.region}}
	if s.f.Project != "" {
		q.Set("ProjectId", s.f.Project)
	}
	if name != "" {
		q.Set("BucketName", name)
	} else {
		q.Set("Limit", strconv.Itoa(bucketPageSize))
		q.Set("Offset", strconv.Itoa(offset))
	}
	if action == "CreateBucket" {
		q.Set("Type", "private")
	}
	q.Set("Signature", signature(q, c.private))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.api, strings.NewReader(q.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, services.ErrPermissionDenied
	case http.StatusTooManyRequests:
		return nil, services.ErrRequestThrottled
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("UCloud HTTP %d: %w", resp.StatusCode, services.ErrServiceInternal)
	}
	var result struct {
		RetCode *int
		DataSet []bucket
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if result.RetCode == nil {
		return nil, services.ErrUnexpected
	}
	var code error
	switch *result.RetCode {
	case 0:
		return result.DataSet, nil
	case 15010, 15039:
		code = services.ErrObjectNotExist
	case 15037:
		code = services.ErrPermissionDenied
	case 15000, 15001, 15014, 15023:
		code = services.ErrRestrictionDissatisfied
	default:
		code = services.ErrServiceInternal
	}
	return nil, fmt.Errorf("UCloud RetCode %d: %w", *result.RetCode, code)
}

func (s *Service) create(ctx context.Context, name string, opt pairServiceCreate) (types.Storager, error) {
	if name == "" {
		return nil, services.ErrRestrictionDissatisfied
	}
	if _, err := s.buckets(ctx, "CreateBucket", name, 0); err != nil {
		return nil, err
	}
	return s.f.storageFor(s.client, name), nil
}

func (s *Service) delete(ctx context.Context, name string, opt pairServiceDelete) error {
	if name == "" {
		return services.ErrRestrictionDissatisfied
	}
	_, err := s.buckets(ctx, "DeleteBucket", name, 0)
	return ignoreMissing(err)
}

func (s *Service) get(ctx context.Context, name string, opt pairServiceGet) (types.Storager, error) {
	if name == "" {
		return nil, services.ErrRestrictionDissatisfied
	}
	items, err := s.buckets(ctx, "DescribeBucket", name, 0)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, services.ErrObjectNotExist
	}
	if len(items) != 1 || items[0].BucketName != name {
		return nil, services.ErrUnexpected
	}
	return s.f.storageFor(s.client, name), nil
}

const bucketPageSize = 20

func (s *Service) list(ctx context.Context, opt pairServiceList) (*types.StoragerIterator, error) {
	offset, err := continuation.Offset(opt.ContinuationToken, bucketPageSize)
	if err != nil {
		return nil, err
	}
	previous := ""
	return types.NewStoragerIterator(ctx, func(ctx context.Context, page *types.StoragerPage) error {
		items, err := s.buckets(ctx, "DescribeBucket", "", offset)
		if err != nil {
			return s.formatError("list", err, "")
		}
		if len(items) > 0 && items[0].BucketName == previous {
			return io.ErrNoProgress
		}
		for _, item := range items {
			if !bucketName.MatchString(item.BucketName) {
				return services.ErrUnexpected
			}
			page.Data = append(page.Data, s.f.storageFor(s.client, item.BucketName))
		}
		if len(items) < bucketPageSize {
			return types.IterateDone
		}
		previous = items[0].BucketName
		offset += len(items)
		return nil
	}, continuation.TokenFunc(func() string { return strconv.Itoa(offset) })), nil
}
