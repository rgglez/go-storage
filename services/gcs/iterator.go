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
	"context"
	"errors"

	gs "cloud.google.com/go/storage"
	"google.golang.org/api/iterator"

	"github.com/rgglez/go-storage/v5/types"
)

type objectPageStatus struct {
	delimiter string
	prefix    string
	// The SDK iterator fetches further pages itself. It stays bound to the
	// context of the List call.
	it *gs.ObjectIterator
}

func (i *objectPageStatus) ContinuationToken() string {
	return ""
}

// nextPage returns up to 200 entries. The iterator is kept between calls, so
// each call continues after the previous one. done reports the last entry.
func (s *Storage) nextPage(ctx context.Context, q *gs.Query, input *objectPageStatus) (attrs []*gs.ObjectAttrs, done bool, err error) {
	if input.it == nil {
		input.it = s.bucket.Objects(ctx, q)
	}
	for len(attrs) < 200 {
		v, err := input.it.Next()
		if errors.Is(err, iterator.Done) {
			return attrs, true, nil
		}
		if err != nil {
			return nil, false, err
		}
		attrs = append(attrs, v)
	}
	return attrs, false, nil
}

func pageEnd(done bool) error {
	if done {
		return types.IterateDone
	}
	return nil
}
