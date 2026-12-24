[![Services Test Oss](https://github.com/rgglez/go-storage/actions/workflows/services-test-oss.yml/badge.svg)](https://github.com/rgglez/go-storage/actions/workflows/services-test-oss.yml)

# oss

[Aliyun Object Storage](https://cn.aliyun.com/product/oss) service support for [go-storage](https://github.com/rgglez/go-storage).

## Install

```bash
go get github.com/rgglez/go-storage/services/oss/v3
```

## Usage

```go
package main

import (
	"log"
	"strings"

	_ "github.com/rgglez/go-storage/services/oss/v3"
	"github.com/rgglez/go-storage/v5/services"
)

func main() {
	store, err := services.NewStoragerFromString("oss://my-bucket/data/?credential=hmac:ACCESS_KEY_ID:ACCESS_KEY_SECRET&endpoint=https://oss-cn-hangzhou.aliyuncs.com")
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
- Read [more docs](https://beyondstorage.io/docs/go-storage/services/oss) about go-service-oss. 

## Presigned PUT URLs

OSS signs `Content-Type` and `Content-MD5` into the URL itself, so the uploading
client must send back **exactly** the headers that were signed — no more, no less.
Mismatch means `SignatureDoesNotMatch`.

`QuerySignHTTPWrite` returns those headers on the request it hands you, so pass
them along to whoever performs the upload:

```go
req, err := store.QuerySignHTTPWrite("hello.png", size, time.Hour,
	pairs.WithContentType("image/png"))
// req.URL           -> the presigned URL
// req.Header         -> {"Content-Type": "image/png"}, the client must replay it
```

Without `pairs.WithContentType`, the URL is signed with an empty content type and
the client must not send a `Content-Type` header at all. Watch out for clients
that add one on their own: browsers do it for `fetch(url, {method: "PUT", body: blob})`,
and so does axios.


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
