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

import (
	"fmt"
	"slices"
)

// Pair will store option for storage service.
type Pair struct {
	Key   string
	Value interface{}
}

func (p Pair) String() string {
	return fmt.Sprintf("%s: %v", p.Key, p.Value)
}

// Copy the option list and any binary values, including encryption keys.
// Callbacks retain their original identity.
func clonePairs(ps []Pair) []Pair {
	out := slices.Clone(ps)
	for i, p := range out {
		if b, ok := p.Value.([]byte); ok {
			out[i].Value = slices.Clone(b)
		}
	}
	return out
}
