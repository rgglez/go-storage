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

var (
	pairNamespace   = def.Pair{Name: "namespace", Type: def.Type{Name: "string"}}
	pairCompartment = def.Pair{Name: "compartment", Type: def.Type{Name: "string"}}
)

var Metadata = def.Metadata{
	Name:  "ocios",
	Pairs: []def.Pair{pairNamespace, pairCompartment},
	Infos: []def.Info{},
	Factory: []def.Pair{
		def.PairCredential,
		def.PairName,
		def.PairLocation,
		def.PairWorkDir,
		pairNamespace,
		pairCompartment,
	},
	Service: def.Service{
		List:     []def.Pair{def.PairContinuationToken},
		Features: types.ServiceFeatures{Create: true, Delete: true, Get: true, List: true},
	},
	Storage: def.Storage{
		Features: types.StorageFeatures{
			VirtualDir:        true,
			WriteEmptyObject:  true,
			CreateMultipart:   true,
			WriteMultipart:    true,
			ListMultipart:     true,
			CompleteMultipart: true,
			Create:            true,
			Delete:            true,
			List:              true,
			Metadata:          true,
			Read:              true,
			Stat:              true,
			Write:             true,
		},

		CreateMultipart: []def.Pair{def.PairContentType},
		WriteMultipart:  []def.Pair{def.PairContentMD5, def.PairIoCallback},
		Create: []def.Pair{
			def.PairObjectMode, def.PairMultipartID,
		},
		Delete: []def.Pair{
			def.PairObjectMode, def.PairMultipartID,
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
		},
		Stat: []def.Pair{
			def.PairObjectMode, def.PairMultipartID,
		},
	},
}
