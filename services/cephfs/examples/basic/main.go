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

// Run with STORAGE_CEPHFS_WORK_DIR set to a directory on a kernel CephFS mount.
package main

import (
	"fmt"
	"io"
	"log"
	"os"

	"github.com/rgglez/go-storage/services/cephfs"
	"github.com/rgglez/go-storage/v5/pairs"
)

func main() {
	store, err := cephfs.NewStorager(pairs.WithWorkDir(os.Getenv("STORAGE_CEPHFS_WORK_DIR")))
	if err != nil {
		log.Fatal(err)
	}
	defer store.(io.Closer).Close()
	fmt.Println(store.Metadata().WorkDir)
}
