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
	Name: "oss",
	Pairs: []def.Pair{
		pairStorageClass,
		pairServerSideEncryption,
		pairServerSideDataEncryption,
		pairServerSideEncryptionKeyId,
	},
	Infos: []def.Info{
		infoObjectMetaStorageClass,
		infoObjectMetaServerSideEncryption,
		infoObjectMetaServerSideEncryptionKeyId,
	},
	Factory: []def.Pair{
		def.PairCredential,
		def.PairEndpoint,
		def.PairLocation,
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

			CompleteMultipart:              true,
			CommitAppend:                   true,
			Create:                         true,
			CreateAppend:                   true,
			CreateDir:                      true,
			CreateLink:                     true,
			CreateMultipart:                true,
			Delete:                         true,
			List:                           true,
			ListMultipart:                  true,
			Metadata:                       true,
			QuerySignHTTPDelete:            true,
			QuerySignHTTPCreateMultipart:   true,
			QuerySignHTTPListMultipart:     true,
			QuerySignHTTPWriteMultipart:    true,
			QuerySignHTTPCompleteMultipart: true,
			QuerySignHTTPRead:              true,
			QuerySignHTTPWrite:             true,
			Read:                           true,
			Stat:                           true,
			Write:                          true,
			WriteAppend:                    true,
			WriteMultipart:                 true,
		},

		Create: []def.Pair{
			def.PairMultipartID,
			def.PairObjectMode,
		},
		CreateDir: []def.Pair{
			pairStorageClass,
		},
		CreateAppend: []def.Pair{
			def.PairContentType,
			pairStorageClass,
			pairServerSideEncryption,
		},
		CreateMultipart: []def.Pair{
			def.PairContentType,
			pairStorageClass,
			pairServerSideEncryption,
			pairServerSideDataEncryption,
			pairServerSideEncryptionKeyId,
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
		},
		Write: []def.Pair{
			def.PairCacheControl,
			def.PairContentDisposition,
			def.PairContentEncoding,
			def.PairContentLanguage,
			def.PairContentMD5,
			def.PairContentType,
			def.PairIoCallback,
			pairStorageClass,
			pairServerSideEncryption,
			pairServerSideDataEncryption,
			pairServerSideEncryptionKeyId,
		},
		WriteAppend: []def.Pair{
			def.PairContentMD5,
			def.PairIoCallback,
		},
		WriteMultipart: []def.Pair{
			def.PairContentMD5,
		},
		Stat: []def.Pair{
			def.PairMultipartID,
			def.PairObjectMode,
		},
		QuerySignHTTPListMultipart:   []def.Pair{def.PairContinuationToken},
		QuerySignHTTPCreateMultipart: []def.Pair{def.PairContentType, pairStorageClass},
		QuerySignHTTPDelete:          []def.Pair{def.PairMultipartID, def.PairObjectMode},
		QuerySignHTTPWriteMultipart:  []def.Pair{def.PairContentMD5},
		QuerySignHTTPWrite: []def.Pair{
			def.PairContentMD5,
			def.PairContentType,
		},
	},
}

var pairStorageClass = def.Pair{
	Name:        "storage_class",
	Type:        def.Type{Name: "string"},
	Defaultable: true,
}
var pairServerSideEncryption = def.Pair{
	Name:        "server_side_encryption",
	Type:        def.Type{Name: "string"},
	Description: "specifies the encryption algorithm. Can be AES256, KMS or SM4.\n\nFor Chinese users, refer to https://help.aliyun.com/document_detail/31871.html for details.\n\nFor global users, refer to https://www.alibabacloud.com/help/doc-detail/31871.htm for details, and double-check whether SM4 can be used.",
}
var pairServerSideDataEncryption = def.Pair{
	Name:        "server_side_data_encryption",
	Type:        def.Type{Name: "string"},
	Description: "specifies the encryption algorithm when server_side_encryption is KMS. Can only be set to SM4. If this is not set, AES256 will be used.\n\nFor Chinese users, refer to https://help.aliyun.com/document_detail/31871.html for details.\n\nFor global users, refer to https://www.alibabacloud.com/help/doc-detail/31871.htm for details, and double-check whether SM4 can be used.",
}
var pairServerSideEncryptionKeyId = def.Pair{
	Name:        "server_side_encryption_key_id",
	Type:        def.Type{Name: "string"},
	Description: "specifies the COS KMS key ID to use for object encryption.",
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
var infoObjectMetaServerSideEncryptionKeyId = def.Info{
	Namespace: def.NamespaceObject,
	Category:  def.CategoryMeta,
	Name:      "server_side_encryption_key_id",
	Type:      def.Type{Name: "string"},
}
