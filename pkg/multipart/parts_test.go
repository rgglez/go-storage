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
package multipart

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func TestPrepare(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	const large = (8 << 20) + 1
	for _, size := range []int64{0, 3, large} {
		var r io.Reader
		if size != 0 {
			r = bytes.NewReader(bytes.Repeat([]byte("a"), int(size)+1))
		}
		var observed int
		part, err := Prepare(ctx, r, size, large, func(p []byte) { observed += len(p) })
		if err != nil {
			t.Fatal(err)
		}
		_, disk := part.(FilePart)
		if disk != (size == large) || int64(observed) != size {
			t.Fatalf("size %d: disk %t, observed %d", size, disk, observed)
		}
		for i := 0; i < 2; i++ {
			if n, err := io.Copy(io.Discard, part); err != nil || n != size {
				t.Fatal(n, err)
			}
			if _, err := part.Seek(0, io.SeekStart); err != nil {
				t.Fatal(err)
			}
		}
		if err := part.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Prepare(ctx, strings.NewReader("a"), large, large, nil); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if _, err := Prepare(ctx, nil, 1, large, nil); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	if _, err := Prepare(ctx, strings.NewReader("ab"), 2, 1, nil); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	if _, err := Prepare(ctx, strings.NewReader("a"), 1, 1, func([]byte) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(tmp); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}

func TestSorted(t *testing.T) {
	a := &types.Part{Index: 0, Size: 4, ETag: "a"}
	b := &types.Part{Index: 1, ETag: "b"}
	input := []*types.Part{b, a}
	result, err := Sorted(input, 2, 4, 8)
	if err != nil || input[0] != b || result[0] != a || result[1] != b {
		t.Fatal(result, err)
	}
	for _, parts := range [][]*types.Part{nil, {nil}, {a, a}, {{Size: 3, ETag: "c"}, b}, {{Size: 9, ETag: "c"}}, {{Index: 2, ETag: "c"}}, {{Index: -1, ETag: "c"}}, {{Index: 0}}, {{Size: -1, ETag: "a"}}} {
		if _, err := Sorted(parts, 2, 4, 8); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Fatal(parts, err)
		}
	}
}
