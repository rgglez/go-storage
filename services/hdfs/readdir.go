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
package hdfs

import (
	"context"
	"errors"
	"io"
	"os"
	"path"

	"github.com/rgglez/go-storage/v5/types"
)

const defaultListObjectLimit = 100

type listDirInput struct {
	rp, prefix string
	dir        interface {
		Readdir(int) ([]os.FileInfo, error)
		Close() error
	}

	types.ObjectPathCursor
}

func (s *Storage) listDirNext(ctx context.Context, page *types.ObjectPage) (err error) {
	input := page.Status.(*listDirInput)

	if input.dir == nil {
		dir, err := s.hdfs.Open(input.rp)
		if err != nil {
			return err
		}
		input.dir = dir
	}

	fileList, err := input.dir.Readdir(defaultListObjectLimit)

	if err != nil {
		_ = input.dir.Close()
		input.dir = nil
		if !errors.Is(err, io.EOF) {
			return err
		}
	}

	for _, f := range fileList {
		o := s.newObject(true)
		o.ID = path.Join(input.rp, f.Name())
		o.Path = path.Join(input.prefix, f.Name())

		if f.Mode().IsDir() {
			o.Mode |= types.ModeDir
		}

		if f.Mode().IsRegular() {
			o.Mode |= types.ModeRead
		}

		o.SetContentLength(f.Size())

		page.Data = append(page.Data, o)
	}

	if errors.Is(err, io.EOF) {
		return types.IterateDone
	}
	return nil
}
