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
package fs

import (
	"context"
	"os"
	"path"
	"path/filepath"

	typ "github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) listDirNext(ctx context.Context, page *typ.ObjectPage) (err error) {
	input := page.Status.(*listDirInput)
	entries, err := os.ReadDir(input.rp)
	if err != nil {
		return s.formatError("list_dir_next", err, input.rp)
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := path.Join(input.dir, entry.Name())
		if !input.started {
			if name != input.continuationToken {
				continue
			}
			input.started = true
		}
		o := s.newObject(false)
		o.ID = filepath.Join(input.rp, entry.Name())
		o.Path = name
		switch {
		case entry.IsDir():
			o.Mode = typ.ModeDir
		case entry.Type()&os.ModeSymlink != 0:
			o.Mode = typ.ModeLink
		case entry.Type().IsRegular():
			o.Mode = typ.ModeRead | typ.ModeAppend | typ.ModePage
		}
		page.Data = append(page.Data, o)
	}
	input.continuationToken = ""
	return typ.IterateDone
}
