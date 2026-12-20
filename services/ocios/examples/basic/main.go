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
	"fmt"
	"log"
	"os"

	"github.com/rgglez/go-storage/services/ocios"
	"github.com/rgglez/go-storage/v5/pairs"
)

// Inspect an existing object without creating or deleting anything.
func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: go run ./examples/basic <object-key>")
	}
	st, err := ocios.NewStorager(
		pairs.WithCredential(os.Getenv("STORAGE_OCIOS_CREDENTIAL")),
		pairs.WithLocation(os.Getenv("STORAGE_OCIOS_LOCATION")),
		pairs.WithName(os.Getenv("STORAGE_OCIOS_NAME")),
		ocios.WithNamespace(os.Getenv("STORAGE_OCIOS_NAMESPACE")),
	)
	if err != nil {
		log.Fatal(err)
	}
	obj, err := st.Stat(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	size, ok := obj.GetContentLength()
	if !ok {
		log.Fatal("missing Content-Length")
	}
	fmt.Println(obj.Path, size)
}
