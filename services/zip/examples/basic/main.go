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
// List the archive or stream one member to standard output.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/rgglez/go-storage/services/zip"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		log.Fatal("usage: go run ./examples/basic archive.zip [member]")
	}
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) (err error) {
	store, err := zip.NewStorager(pairs.WithName(args[0]))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.(*zip.Storage).Close()) }()
	if len(args) == 2 {
		_, err = store.Read(args[1], os.Stdout)
		return err
	}
	it, err := store.List("")
	if err != nil {
		return err
	}
	for {
		o, err := it.Next()
		if errors.Is(err, types.IterateDone) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := fmt.Println(o.Path); err != nil {
			return err
		}
	}
}
