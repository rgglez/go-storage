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
package webdav_test

import (
	"fmt"
	"os"

	"github.com/rgglez/go-storage/services/webdav"
	"github.com/rgglez/go-storage/v5/pairs"
)

func ExampleNewStorager() {
	store, err := webdav.NewStorager(
		pairs.WithEndpoint("https://dav.example.org/files/"),
		pairs.WithCredential(os.Getenv("STORAGE_WEBDAV_CREDENTIAL")),
		pairs.WithWorkDir("/docs/"),
	)
	if err != nil {
		fmt.Println(err)
		return
	}
	if _, err := store.Read("hello.txt", os.Stdout, pairs.WithSize(80)); err != nil {
		fmt.Println(err)
	}
}
