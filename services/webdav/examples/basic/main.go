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
// List the configured WebDAV directory or stream one file to standard output.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/rgglez/go-storage/services/webdav"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

func main() {
	if len(os.Args) > 2 {
		log.Fatal("usage: go run ./examples/basic [file]")
	}
	store, err := webdav.NewStorager(
		pairs.WithEndpoint(os.Getenv("STORAGE_WEBDAV_ENDPOINT")),
		pairs.WithCredential(os.Getenv("STORAGE_WEBDAV_CREDENTIAL")),
		pairs.WithWorkDir(os.Getenv("STORAGE_WEBDAV_WORK_DIR")),
	)
	if err != nil {
		log.Fatal(err)
	}
	if len(os.Args) == 2 {
		if _, err := store.Read(os.Args[1], os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	it, err := store.List("")
	if err != nil {
		log.Fatal(err)
	}
	for {
		o, err := it.Next()
		if errors.Is(err, types.IterateDone) {
			return
		}
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(o.Path)
	}
}
