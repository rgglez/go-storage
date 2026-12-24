[![Services Test S3](https://github.com/rgglez/go-storage/actions/workflows/services-test-s3.yml/badge.svg)](https://github.com/rgglez/go-storage/actions/workflows/services-test-s3.yml)

# s3

AWS S3 service support for [go-storage](https://github.com/rgglez/go-storage).

## Install

```bash
go get github.com/rgglez/go-storage/services/s3/v3
```

## Usage

```go
package main

import (
	"log"
	"strings"

	_ "github.com/rgglez/go-storage/services/s3/v3"
	"github.com/rgglez/go-storage/v5/services"
)

func main() {
	store, err := services.NewStoragerFromString("s3://my-bucket/data/?credential=hmac:ACCESS_KEY:SECRET_KEY&location=us-east-1")
	if err != nil {
		log.Fatal(err)
	}

	// Write data from io.Reader into hello.txt
	content := "Hello, world"
	n, err := store.Write("hello.txt", strings.NewReader(content), int64(len(content)))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %d bytes", n)
}
```

- See more examples in [go-storage-example](https://github.com/rgglez/go-storage-example).
- Read [more docs](https://beyondstorage.io/docs/go-storage/services/s3) about go-service-s3. 

## Compatible Services

We can use go-service-s3 for the following services:

- [Aliyun OSS S3 Compatible API](https://help.aliyun.com/apsara/agile-data/v_2_5_0_20200506/oss/insight-developer-guide/s3-api-compatibility-instructions.html) (We also provide native support in [go-service-oss](https://github.com/rgglez/go-service-oss))
- [AWS S3](https://aws.amazon.com/s3/) (The native support service.)
- [DigitalOcean Space](https://www.digitalocean.com/products/spaces/)
- [ECloud (China Mobile Cloud) Object Storage](https://www.ctyun.cn/products/10020000)
- [GCS S3 Compatible API](https://cloud.google.com/storage/docs/interoperability) (We also provide native support in [go-service-gcs](https://github.com/rgglez/go-service-gcs))
- [IBM Cloud Storage Service](https://www.ibm.com/cloud/storage)
- [ksyun KS3](https://www.ksyun.com/nv/product/KS3.html)
- [JCloud Object Storage](https://www.jdcloud.com/cn/products/object-storage-service)
- [Minio](https://min.io/) (We also provide native support in [go-service-minio](https://github.com/rgglez/go-service-minio))
- [QingStor Object Storage S3 Compatible API](https://docs.qingcloud.com/qingstor/s3/) (We also provide native support in [go-service-qingstor](https://github.com/rgglez/go-service-qingstor))
- [Scaleway Object Storage](https://www.scaleway.com/en/object-storage/)


## License

Copyright 2024 go-storage authors

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
