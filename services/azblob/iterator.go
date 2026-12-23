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
	"io"

	"github.com/Azure/azure-storage-blob-go/azblob"
	"github.com/rgglez/go-storage/v5/types"
)

// pageMarker holds the opaque marker for both blob and container listings.
type pageMarker struct {
	marker azblob.Marker
}

func (p *pageMarker) ContinuationToken() string {
	if p.marker.Val == nil {
		return ""
	}
	return *p.marker.Val
}

func (p *pageMarker) advance(next azblob.Marker) error {
	if next.Val == nil || *next.Val == "" {
		return types.IterateDone
	}
	if *next.Val == p.ContinuationToken() {
		return io.ErrNoProgress
	}
	p.marker = next
	return nil
}

func resumeMarker(token string) pageMarker {
	if token == "" {
		return pageMarker{}
	}
	return pageMarker{marker: azblob.Marker{Val: &token}}
}

type objectPageStatus struct {
	delimiter  string
	maxResults int32
	prefix     string
	pageMarker
}

type storagePageStatus struct {
	pageMarker
	maxResults int32
}
