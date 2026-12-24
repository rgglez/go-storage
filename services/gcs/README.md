[![Services Test Gcs](https://github.com/rgglez/go-storage/actions/workflows/services-test-gcs.yml/badge.svg)](https://github.com/rgglez/go-storage/actions/workflows/services-test-gcs.yml)

# gcs

[Google Cloud Storage](https://cloud.google.com/storage/) service support for [go-storage](https://github.com/rgglez/go-storage).

## Install

```bash
go get github.com/rgglez/go-storage/services/gcs/v3
```

## Usage

```go
package main

import (
	"log"
	"strings"

	_ "github.com/rgglez/go-storage/services/gcs/v3"
	"github.com/rgglez/go-storage/v5/services"
)

func main() {
	store, err := services.NewStoragerFromString("gcs://my-bucket/data/?credential=file:/path/to/service-account.json")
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
- Read [more docs](https://beyondstorage.io/docs/go-storage/services/gcs) about go-service-gcs.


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
