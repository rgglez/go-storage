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
	"io"
	"os"
	"path"
	"path/filepath"

	typ "github.com/rgglez/go-storage/v5/types"
)

func (s *Storage) listDirNext(ctx context.Context, page *typ.ObjectPage) (err error) {
	input := page.Status.(*listDirInput)

	defer func() {
		// Make sure file has been close every time we return an error
		if err != nil && input.f != nil {
			_ = input.f.Close()
			input.f = nil
		}
	}()

	// Open dir before we read it.
	if input.f == nil {
		input.f, err = os.Open(input.rp)
		if err != nil {
			return
		}
	}

	// File.ReadDir maintains the Windows directory enumeration handle.
	entries, err := input.f.ReadDir(128)
	if err != nil && err != io.EOF {
		return err
	}
	for _, entry := range entries {
		info, statErr := entry.Info()
		if statErr != nil {
			return statErr
		}
		o := s.newObject(true)
		o.ID = filepath.Join(input.rp, entry.Name())
		o.Path = path.Join(input.dir, entry.Name())
		o.SetContentLength(info.Size())
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			o.Mode = typ.ModeLink
		case info.IsDir():
			o.Mode = typ.ModeDir
		case info.Mode().IsRegular():
			o.Mode = typ.ModeRead | typ.ModePage | typ.ModeAppend
		}
		page.Data = append(page.Data, o)
	}
	if err == io.EOF {
		return typ.IterateDone
	}
	return nil
}
