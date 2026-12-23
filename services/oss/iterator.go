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
package oss

import (
	"strconv"

	"github.com/rgglez/go-storage/v5/pkg/continuation"
)

type objectPageStatus struct {
	delimiter    string
	maxKeys      int
	prefix       string
	marker       string
	partIdMarker string
	uploads      bool
}

func (i *objectPageStatus) ContinuationToken() string {
	if i.uploads {
		return continuation.UploadToken(i.marker, i.partIdMarker)
	}
	return i.marker
}

type storagePageStatus struct {
	marker  string
	maxKeys int
}

func (i *storagePageStatus) ContinuationToken() string {
	return i.marker
}

type partPageStatus struct {
	key              string
	maxParts         int
	partNumberMarker int
	uploadId         string
}

func (i *partPageStatus) ContinuationToken() string {
	if i.partNumberMarker == 0 {
		return ""
	}
	return strconv.Itoa(i.partNumberMarker)
}
