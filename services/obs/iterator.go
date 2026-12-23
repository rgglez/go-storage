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
package obs

import (
	"strconv"

	"github.com/rgglez/go-storage/v5/pkg/continuation"
)

type objectPageStatus struct {
	prefix         string
	maxKeys        int
	delimiter      string
	marker         string
	uploadIDMarker string
	uploads        bool
}

func (i *objectPageStatus) ContinuationToken() string {
	if i.uploads {
		return continuation.UploadToken(i.marker, i.uploadIDMarker)
	}
	return i.marker
}

type storagePageStatus struct{}

func (i *storagePageStatus) ContinuationToken() string {
	return ""
}

type partPageStatus struct {
	key, uploadID string
	marker        int
}

func (i *partPageStatus) ContinuationToken() string {
	if i.marker == 0 {
		return ""
	}
	return strconv.Itoa(i.marker)
}
