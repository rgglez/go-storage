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
	"github.com/Azure/azure-storage-file-go/azfile"

	"github.com/rgglez/go-storage/v5/pkg/continuation"
	"github.com/rgglez/go-storage/v5/types"
)

type pageMarker struct{ token string }

func (m *pageMarker) ContinuationToken() string { return m.token }

func (m *pageMarker) marker() azfile.Marker {
	if m.token == "" {
		return azfile.Marker{}
	}
	return azfile.Marker{Val: &m.token}
}

func (m *pageMarker) advance(next azfile.Marker) error {
	if next.Val == nil || *next.Val == "" {
		return types.IterateDone
	}
	return continuation.Advance(&m.token, *next.Val)
}

type objectPageStatus struct {
	pageMarker
	dir, prefix string
	includeDirs bool
}
