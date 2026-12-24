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
	Name: "bos",
	Pairs: []def.Pair{
		pairStorageClass,
	},
	Infos: []def.Info{
		infoObjectMetaStorageClass,
	},
	Factory: []def.Pair{
		def.PairCredential,
		def.PairEndpoint,
		def.PairName,
		def.PairWorkDir,
	},
	Service: def.Service{
		Features: types.ServiceFeatures{
			Create: true,
			Delete: true,
			Get:    true,
			List:   true,
		},
	},
	Storage: def.Storage{
		Features: types.StorageFeatures{
			VirtualDir:        true,
			WriteEmptyObject:  true,
			CreateMultipart:   true,
			WriteMultipart:    true,
			ListMultipart:     true,
			CompleteMultipart: true,
			CreateAppend:      true,
			WriteAppend:       true,
			CommitAppend:      true,

			Create:   true,
			Delete:   true,
			List:     true,
			Metadata: true,
			Read:     true,
			Stat:     true,
			Write:    true,
		},

		Create: []def.Pair{
			def.PairObjectMode,
			def.PairMultipartID,
		},
		CreateMultipart: []def.Pair{def.PairContentType, pairStorageClass},
		CreateAppend:    []def.Pair{def.PairContentType},
		WriteAppend:     []def.Pair{def.PairIoCallback, def.PairContentMD5},
		WriteMultipart:  []def.Pair{def.PairIoCallback, def.PairContentMD5},
		Delete: []def.Pair{
			def.PairObjectMode,
			def.PairMultipartID,
		},
		ListMultipart: []def.Pair{def.PairContinuationToken},
		List: []def.Pair{
			def.PairListMode,
			def.PairContinuationToken,
		},
		Read: []def.Pair{
			def.PairOffset,
			def.PairIoCallback,
			def.PairSize,
		},
		Write: []def.Pair{
			def.PairContentMD5,
			def.PairContentType,
			def.PairIoCallback,
			pairStorageClass,
		},
		Stat: []def.Pair{
			def.PairObjectMode,
			def.PairMultipartID,
		},
	},
}

var pairStorageClass = def.Pair{
	Name:        "storage_class",
	Type:        def.Type{Name: "string"},
	Defaultable: true,
}
var infoObjectMetaStorageClass = def.Info{
	Namespace: def.NamespaceObject,
	Category:  def.CategoryMeta,
	Name:      "storage_class",
	Type:      def.Type{Name: "string"},
}
