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
	Name: "azblob",
	Pairs: []def.Pair{
		pairAccessTier,
		pairEncryptionKey,
		pairEncryptionScope,
	},
	Infos: []def.Info{
		infoObjectMetaAccessTier,
		infoObjectMetaEncryptionKeySha256,
		infoObjectMetaEncryptionScope,
		infoObjectMetaServerEncrypted,
	},
	Factory: []def.Pair{
		def.PairCredential,
		def.PairEndpoint,
		def.PairName,
		def.PairWorkDir,
	},
	Service: def.Service{
		List: []def.Pair{def.PairContinuationToken},
		Features: types.ServiceFeatures{
			Create: true,
			Delete: true,
			Get:    true,
			List:   true,
		},
	},
	Storage: def.Storage{
		Features: types.StorageFeatures{
			VirtualDir:       true,
			WriteEmptyObject: true,

			Copy:              true,
			CreateBlock:       true,
			WriteBlock:        true,
			ListBlock:         true,
			CombineBlock:      true,
			CreatePage:        true,
			WritePage:         true,
			CreateMultipart:   true,
			WriteMultipart:    true,
			ListMultipart:     true,
			CompleteMultipart: true,
			Create:            true,
			CreateDir:         true,
			CreateAppend:      true,
			Delete:            true,
			List:              true,
			Metadata:          true,
			Read:              true,
			Stat:              true,
			Write:             true,
			WriteAppend:       true,
			CommitAppend:      true,
		},

		Copy:         []def.Pair{pairAccessTier},
		WriteBlock:   []def.Pair{def.PairIoCallback, def.PairContentMD5},
		CombineBlock: []def.Pair{def.PairContentType, pairAccessTier},
		CreatePage:   []def.Pair{def.PairSize, def.PairContentType},
		WritePage:    []def.Pair{def.PairIoCallback, def.PairContentMD5},
		Create: []def.Pair{
			def.PairObjectMode,
			def.PairMultipartID,
		},
		CreateMultipart:   []def.Pair{def.PairContentType},
		WriteMultipart:    []def.Pair{def.PairIoCallback, def.PairContentMD5},
		CompleteMultipart: []def.Pair{pairAccessTier},
		Delete: []def.Pair{
			def.PairObjectMode,
			def.PairMultipartID,
		},
		List: []def.Pair{
			def.PairListMode,
			def.PairContinuationToken,
		},
		Read: []def.Pair{
			def.PairOffset,
			def.PairIoCallback,
			def.PairSize,
			pairEncryptionKey,
			pairEncryptionScope,
		},
		Write: []def.Pair{
			def.PairContentMD5,
			def.PairContentType,
			def.PairIoCallback,
			pairAccessTier,
			pairEncryptionKey,
			pairEncryptionScope,
		},
		Stat: []def.Pair{
			def.PairObjectMode,
			def.PairMultipartID,
			pairEncryptionKey,
			pairEncryptionScope,
		},
		CreateAppend: []def.Pair{
			def.PairContentType,
			pairEncryptionKey,
			pairEncryptionScope,
		},
		WriteAppend: []def.Pair{
			def.PairContentMD5,
			pairEncryptionKey,
			pairEncryptionScope,
		},
		CreateDir: []def.Pair{
			pairAccessTier,
		},
	},
}

var pairAccessTier = def.Pair{
	Name:        "access_tier",
	Type:        def.Type{Name: "string"},
	Description: "See https://docs.microsoft.com/en-us/azure/storage/blobs/access-tiers-overview for details. Specifies the access tier.",
}
var pairEncryptionKey = def.Pair{
	Name:        "encryption_key",
	Type:        def.Type{Name: "[]byte"},
	Description: "is the customer's 32-byte AES-256 key",
}
var pairEncryptionScope = def.Pair{
	Name:        "encryption_scope",
	Type:        def.Type{Name: "string"},
	Description: "See https://docs.microsoft.com/en-us/azure/storage/blobs/encryption-scope-overview for details. Specifies the name of the encryption scope.",
}
var infoObjectMetaAccessTier = def.Info{
	Namespace: def.NamespaceObject,
	Category:  def.CategoryMeta,
	Name:      "Access_tier",
	Type:      def.Type{Name: "string"},
}
var infoObjectMetaEncryptionKeySha256 = def.Info{
	Namespace: def.NamespaceObject,
	Category:  def.CategoryMeta,
	Name:      "encryption_key_sha256",
	Type:      def.Type{Name: "string"},
}
var infoObjectMetaEncryptionScope = def.Info{
	Namespace: def.NamespaceObject,
	Category:  def.CategoryMeta,
	Name:      "encryption_scope",
	Type:      def.Type{Name: "string"},
}
var infoObjectMetaServerEncrypted = def.Info{
	Namespace: def.NamespaceObject,
	Category:  def.CategoryMeta,
	Name:      "server_encrypted",
	Type:      def.Type{Name: "bool"},
}
