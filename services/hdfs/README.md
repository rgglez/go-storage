[![Services Test Hdfs](https://github.com/rgglez/go-storage/actions/workflows/services-test-hdfs.yml/badge.svg)](https://github.com/rgglez/go-storage/actions/workflows/services-test-hdfs.yml)

# hdfs 

Hadoop Distributed File System (HDFS) support for [go-storage](https://github.com/rgglez/go-storage).

## Install

```bash
go get github.com/rgglez/go-storage/services/hdfs
```

## Usage

```go
package main

import (
	"log"
	"strings"

	_ "github.com/rgglez/go-storage/services/hdfs"
	"github.com/rgglez/go-storage/v5/services"
)

func main() {
	store, err := services.NewStoragerFromString("hdfs:///user/myuser/?endpoint=tcp:namenode.example.com:9000")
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
- Read [more docs](https://beyondstorage.io/docs/go-storage/services/hdfs) about go-service-hdfs.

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
