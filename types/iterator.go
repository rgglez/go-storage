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
package types

import "reflect"

// IterateDone means this iterator has returned all data.
var IterateDone error = errorCode{"iterate is done"}

// ErrInvalidContinuationToken indicates that a listing could not resume at
// the supplied position. Restart the listing to get a new position.
var ErrInvalidContinuationToken error = errorCode{"invalid continuation token"}

// ObjectPathCursor can be embedded in the page status of providers that
// resume by scanning a stable listing past the last path delivered to the caller.
type ObjectPathCursor struct {
	After string
	last  string
}

func (c *ObjectPathCursor) ContinuationToken() string { return c.last }

func (c *ObjectPathCursor) pathCursor() *ObjectPathCursor { return c }

// Only object listings that opt in to path-based resumption use this cursor.
func (it *ObjectIterator) pathCursor() *ObjectPathCursor {
	if s, ok := it.o.Status.(interface{ pathCursor() *ObjectPathCursor }); ok {
		return s.pathCursor()
	}
	return nil
}

// Skip up to and including the saved object. Pages containing earlier
// entries count as progress even when none of them are returned.
func (it *ObjectIterator) resumePage() error {
	c := it.pathCursor()
	if c == nil || c.After == "" {
		return nil
	}
	for it.index < len(it.o.Data) {
		o := it.o.Data[it.index]
		it.index++
		if o.Path == c.After {
			c.After = ""
			return nil
		}
	}
	if it.done {
		return ErrInvalidContinuationToken
	}
	return nil
}

// A typed nil pointer stored in a Continuable is not a nil interface.
func nonNilStatus(status Continuable) Continuable {
	v := reflect.ValueOf(status)
	if v.Kind() == reflect.Pointer && v.IsNil() {
		return nil
	}
	return status
}
