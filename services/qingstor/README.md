[![Services Test Qingstor](https://github.com/rgglez/go-storage/actions/workflows/services-test-qingstor.yml/badge.svg)](https://github.com/rgglez/go-storage/actions/workflows/services-test-qingstor.yml)

# qingstor

[QingStor Object Storage](https://www.qingcloud.com/products/objectstorage/) service support for [go-storage](https://github.com/rgglez/go-storage).

## Install

```bash
go get github.com/rgglez/go-storage/services/qingstor/v4
```

## Usage

```go
package main

import (
	"log"
	"strings"

	_ "github.com/rgglez/go-storage/services/qingstor/v4"
	"github.com/rgglez/go-storage/v5/services"
)

func main() {
	store, err := services.NewStoragerFromString("qingstor://my-bucket/data/?credential=hmac:ACCESS_KEY_ID:SECRET_ACCESS_KEY&endpoint=https://qingstor.com&location=pek3b")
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
- Read [more docs](https://beyondstorage.io/docs/go-storage/services/qingstor) about go-service-qingstor.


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
