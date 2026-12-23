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
package gcs

import (
	"errors"
	"io"

	"google.golang.org/api/iterator"

	"github.com/rgglez/go-storage/v5/types"
)

type pageToken string

func (t *pageToken) ContinuationToken() string { return string(*t) }

func (t *pageToken) advance(next string) error {
	if next == "" {
		return types.IterateDone
	}
	if next == string(*t) {
		return io.ErrNoProgress
	}
	*t = pageToken(next)
	return nil
}

type objectPageStatus struct {
	pageToken
	delimiter string
	prefix    string
}

// readPage drains precisely the SDK buffer for one response. PageInfo.Token
// points past every buffered item, including synthetic directory entries.
// Leave MaxSize unset: some emulators truncate without returning a token.
func readPage[T any](it interface {
	iterator.Pageable
	Next() (*T, error)
}, token pageToken) ([]*T, string, error) {
	info := it.PageInfo()
	info.Token = string(token)
	var items []*T
	for {
		v, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return nil, "", nil
		}
		if err != nil {
			return nil, "", err
		}
		items = append(items, v)
		if info.Remaining() == 0 {
			return items, info.Token, nil
		}
	}
}
