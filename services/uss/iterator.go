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
package uss

import (
	"github.com/rgglez/go-storage/v5/types"
	"github.com/upyun/go-sdk/v3/upyun"
)

type directoryPage struct {
	dir  string
	iter string
}

func (d *directoryPage) ContinuationToken() string { return d.iter }

// A single service marker cannot describe a recursive walk. Keep one
// page per active directory and resume by the last delivered file path.
type walkFrame struct {
	directoryPage
	entries []*upyun.FileInfo
	done    bool
}

type prefixStatus struct {
	types.ObjectPathCursor
	stack []walkFrame
}
