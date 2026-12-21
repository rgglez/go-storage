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

// List the keys under a prefix in an existing US3 bucket.
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/rgglez/go-storage/services/us3"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

func main() {
	st, err := us3.NewStorager(
		pairs.WithCredential(os.Getenv("STORAGE_US3_CREDENTIAL")),
		pairs.WithEndpoint(os.Getenv("STORAGE_US3_ENDPOINT")),
		pairs.WithLocation(os.Getenv("STORAGE_US3_LOCATION")),
		pairs.WithName(os.Getenv("STORAGE_US3_NAME")),
		pairs.WithWorkDir(os.Getenv("STORAGE_US3_WORK_DIR")),
	)
	if err != nil {
		log.Fatal(err)
	}
	it, err := st.List("")
	if err != nil {
		log.Fatal(err)
	}
	for {
		o, err := it.Next()
		if err == types.IterateDone {
			return
		}
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(o.Path)
	}
}
