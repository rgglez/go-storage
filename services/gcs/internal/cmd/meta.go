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
	Name: "gcs",
	Pairs: []def.Pair{
		pairEncryptionKey,
		pairKmsKeyName,
		pairProjectId,
		pairStorageClass,
	},
	Infos: []def.Info{
		infoObjectMetaStorageClass,
		infoObjectMetaEncryptionKeySha256,
	},
	Factory: []def.Pair{
		def.PairCredential,
		def.PairName,
		def.PairWorkDir,
		pairProjectId,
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
			CreateMultipart:   true,
			WriteMultipart:    true,
			ListMultipart:     true,
			CompleteMultipart: true,
			Create:            true,
			CreateDir:         true,
			Delete:            true,
			List:              true,
			Metadata:          true,
			Read:              true,
			Stat:              true,
			Write:             true,
		},

		Create: []def.Pair{
			def.PairObjectMode,
			def.PairMultipartID,
		},
		CreateDir: []def.Pair{
			pairStorageClass,
		},
		CreateMultipart: []def.Pair{def.PairContentType},
		ListMultipart:   []def.Pair{def.PairContinuationToken},
		WriteMultipart:  []def.Pair{def.PairIoCallback, def.PairContentMD5},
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
		},
		Write: []def.Pair{
			def.PairContentMD5,
			def.PairContentType,
			def.PairIoCallback,
			pairStorageClass,
			pairEncryptionKey,
			pairKmsKeyName,
		},
		Stat: []def.Pair{
			def.PairObjectMode,
			def.PairMultipartID,
		},
	},
}

var pairEncryptionKey = def.Pair{
	Name:        "encryption_key",
	Type:        def.Type{Name: "[]byte"},
	Description: "is the customer's 32-byte AES-256 key",
}
var pairKmsKeyName = def.Pair{
	Name:        "kms_key_name",
	Type:        def.Type{Name: "string"},
	Description: "is the Cloud KMS key resource. For example, `projects/my-pet-project/locations/us-east1/keyRings/my-key-ring/cryptoKeys/my-key`.\n\nRefer to https://cloud.google.com/storage/docs/encryption/using-customer-managed-keys#add-object-key for more details.",
}
var pairProjectId = def.Pair{
	Name: "project_id",
	Type: def.Type{Name: "string"},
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
var infoObjectMetaEncryptionKeySha256 = def.Info{
	Namespace: def.NamespaceObject,
	Category:  def.CategoryMeta,
	Name:      "encryption_key_sha256",
	Type:      def.Type{Name: "string"},
}
