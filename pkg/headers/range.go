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
package headers

import (
	"math"
	"strconv"
)

// FormatRange returns an HTTP byte range. Size zero and bounds beyond
// the largest representable byte position use an open-ended range.
func FormatRange(offset, size int64) string {
	offs := strconv.FormatInt(offset, 10)
	if size == 0 || (size > 0 && offset > math.MaxInt64-(size-1)) {
		return "bytes=" + offs + "-"
	}
	end := offset + size - 1
	return "bytes=" + offs + "-" + strconv.FormatInt(end, 10)
}
