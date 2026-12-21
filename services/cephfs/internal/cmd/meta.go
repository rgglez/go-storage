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
package main

import (
	def "github.com/rgglez/go-storage/v5/definitions"
	"github.com/rgglez/go-storage/v5/types"
)

var Metadata = def.Metadata{
	Name:    "cephfs",
	Service: def.Service{},
	Factory: []def.Pair{
		def.PairWorkDir,
		def.PairCredential,
		def.PairEndpoint,
	},
	Storage: def.Storage{
		Features: types.StorageFeatures{
			CommitAppend:     true,
			Copy:             true,
			Create:           true,
			CreateAppend:     true,
			CreateDir:        true,
			CreateLink:       true,
			Delete:           true,
			WriteEmptyObject: true,
			List:             true,
			Metadata:         true,
			Move:             true,
			Read:             true,
			Stat:             true,
			Write:            true,
			WriteAppend:      true,
		},

		Create: []def.Pair{
			def.PairObjectMode,
		},
		Delete: []def.Pair{
			def.PairObjectMode,
		},
		List: []def.Pair{
			def.PairContinuationToken,
			def.PairListMode,
		},
		Read: []def.Pair{
			def.PairOffset,
			def.PairIoCallback,
			def.PairSize,
		},
		Stat: []def.Pair{
			def.PairObjectMode,
		},
		Write:       []def.Pair{def.PairIoCallback},
		WriteAppend: []def.Pair{def.PairIoCallback},
	},
}
