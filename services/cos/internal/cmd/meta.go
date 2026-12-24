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
	Name: "cos",
	Pairs: []def.Pair{
		pairStorageClass,
		pairServerSideEncryption,
		pairServerSideEncryptionCustomerAlgorithm,
		pairServerSideEncryptionCustomerKey,
		pairServerSideEncryptionContext,
	},
	Infos: []def.Info{
		infoObjectMetaStorageClass,
		infoObjectMetaServerSideEncryption,
		infoObjectMetaServerSideEncryptionCosKmsKeyId,
		infoObjectMetaServerSideEncryptionCustomerAlgorithm,
		infoObjectMetaServerSideEncryptionCustomerKeyMd5,
	},
	Factory: []def.Pair{
		def.PairCredential,
		def.PairEndpoint,
		def.PairName,
		def.PairLocation,
		def.PairWorkDir,
	},
	Service: def.Service{
		Features: types.ServiceFeatures{
			Create: true,
			Delete: true,
			Get:    true,
			List:   true,
		},

		Create: []def.Pair{
			def.PairLocation,
		},
		Delete: []def.Pair{
			def.PairLocation,
		},
		Get: []def.Pair{
			def.PairLocation,
		},
	},
	Storage: def.Storage{
		Features: types.StorageFeatures{
			VirtualDir:       true,
			WriteEmptyObject: true,

			CommitAppend:      true,
			CompleteMultipart: true,
			Copy:              true,
			Create:            true,
			CreateAppend:      true,
			CreateDir:         true,
			CreateMultipart:   true,
			Delete:            true,
			List:              true,
			ListMultipart:     true,
			Metadata:          true,
			Read:              true,
			Stat:              true,
			Write:             true,
			WriteAppend:       true,
			WriteMultipart:    true,
		},

		Create: []def.Pair{
			def.PairMultipartID,
			def.PairObjectMode,
		},
		Delete: []def.Pair{
			def.PairMultipartID,
			def.PairObjectMode,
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
			pairServerSideEncryptionCustomerAlgorithm,
			pairServerSideEncryptionCustomerKey,
		},
		Write: []def.Pair{
			def.PairContentMD5,
			def.PairContentType,
			def.PairIoCallback,
			pairStorageClass,
			pairServerSideEncryption,
			pairServerSideEncryptionCustomerAlgorithm,
			pairServerSideEncryptionCustomerKey,
			pairServerSideEncryptionCosKmsKeyId,
			pairServerSideEncryptionContext,
		},
		Stat: []def.Pair{
			def.PairMultipartID,
			def.PairObjectMode,
			pairServerSideEncryptionCustomerAlgorithm,
			pairServerSideEncryptionCosKmsKeyId,
			pairServerSideEncryptionCustomerKey,
		},
		CreateAppend: []def.Pair{
			def.PairContentType,
		},
		WriteAppend: []def.Pair{
			def.PairContentMD5,
			def.PairIoCallback,
		},
		CreateMultipart: []def.Pair{
			def.PairContentType,
			pairStorageClass,
			pairServerSideEncryption,
			pairServerSideEncryptionCustomerKey,
			pairServerSideEncryptionCustomerAlgorithm,
			pairServerSideEncryptionCosKmsKeyId,
			pairServerSideEncryptionContext,
		},
		WriteMultipart: []def.Pair{
			def.PairContentMD5,
		},
		CreateDir: []def.Pair{
			pairStorageClass,
		},
	},
}

var pairStorageClass = def.Pair{
	Name:        "storage_class",
	Type:        def.Type{Name: "string"},
	Defaultable: true,
}
var pairServerSideEncryptionCustomerAlgorithm = def.Pair{
	Name:        "server_side_encryption_customer_algorithm",
	Type:        def.Type{Name: "string"},
	Description: "specifies the algorithm to use to when encrypting the object. Now only `AES256` is supported.",
}
var pairServerSideEncryptionCustomerKey = def.Pair{
	Name:        "server_side_encryption_customer_key",
	Type:        def.Type{Name: "[]byte"},
	Description: "specifies the customer-provided encryption key to encrypt/decrypt the source object. It must be a 32-byte AES-256 key.",
}
var pairServerSideEncryptionCosKmsKeyId = def.Pair{
	Name:        "server_side_encryption_cos_kms_key_id",
	Type:        def.Type{Name: "string"},
	Description: "specifies the COS KMS key ID to use for object encryption.",
}
var pairServerSideEncryptionContext = def.Pair{
	Name:        "server_side_encryption_context",
	Type:        def.Type{Name: "string"},
	Description: "specifies the COS KMS Encryption Context to use for object encryption. The value of this header is a base64-encoded UTF-8 string holding JSON with the encryption context key-value pairs.",
}
var pairServerSideEncryption = def.Pair{
	Name:        "server_side_encryption",
	Type:        def.Type{Name: "string"},
	Description: "the server-side encryption algorithm used when storing this object. It can be `AES-256` for SSE-COS, and `cos/kms` for SSE-KMS.",
}

var infoObjectMetaStorageClass = def.Info{
	Namespace: def.NamespaceObject,
	Category:  def.CategoryMeta,
	Name:      "storage_class",
	Type:      def.Type{Name: "string"},
}
var infoObjectMetaServerSideEncryption = def.Info{
	Namespace: def.NamespaceObject,
	Category:  def.CategoryMeta,
	Name:      "server_side_encryption",
	Type:      def.Type{Name: "string"},
}
var infoObjectMetaServerSideEncryptionCustomerAlgorithm = def.Info{
	Namespace: def.NamespaceObject,
	Category:  def.CategoryMeta,
	Name:      "server_side_encryption_customer_algorithm",
	Type:      def.Type{Name: "string"},
}
var infoObjectMetaServerSideEncryptionCosKmsKeyId = def.Info{
	Namespace: def.NamespaceObject,
	Category:  def.CategoryMeta,
	Name:      "server_side_encryption_cos_kms_key_id",
	Type:      def.Type{Name: "string"},
}
var infoObjectMetaServerSideEncryptionCustomerKeyMd5 = def.Info{
	Namespace: def.NamespaceObject,
	Category:  def.CategoryMeta,
	Name:      "server_side_encryption_customer_key_md5",
	Type:      def.Type{Name: "string"},
}
