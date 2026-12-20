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
package tests

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

// TestMultipartRoundTrip exercises a full non-final part, resumption, and
// aborting a second session for the same key without losing published data.
func TestMultipartRoundTrip(t *testing.T, store types.Storager) {
	t.Helper()
	name := uuid.NewString()
	t.Cleanup(func() {
		if err := store.Delete(name); err != nil {
			t.Error(err)
		}
	})
	start := func() (*types.Object, func()) {
		o, err := store.CreateMultipart(name)
		if err != nil {
			t.Fatal(err)
		}
		id := pairs.WithMultipartID(o.MustGetMultipartID())
		pending := true
		t.Cleanup(func() {
			if pending {
				if err := store.Delete(name, id); err != nil {
					t.Error(err)
				}
			}
		})
		return o, func() { pending = false }
	}
	o, completed := start()
	data := bytes.Repeat([]byte("a"), 8<<20)
	tail := []byte("end")
	for i, b := range [][]byte{data, tail} {
		n, _, err := store.WriteMultipart(o, bytes.NewReader(b), int64(len(b)), i)
		if err != nil || n != int64(len(b)) {
			t.Fatalf("write part %d: %d, %v", i, n, err)
		}
	}
	resumed, err := store.Stat(name, pairs.WithMultipartID(o.MustGetMultipartID()))
	if err != nil {
		t.Fatal(err)
	}
	it, err := store.ListMultipart(resumed)
	if err != nil {
		t.Fatal(err)
	}
	var parts []*types.Part
	for i, size := range []int{len(data), len(tail)} {
		p, err := it.Next()
		if err != nil || p == nil || p.Index != i || p.Size != int64(size) || p.ETag == "" {
			t.Fatalf("part %d: %v, %v", i, p, err)
		}
		parts = append(parts, p)
	}
	if _, err := it.Next(); err != types.IterateDone {
		t.Fatalf("end of parts: %v", err)
	}
	if err := store.CompleteMultipart(resumed, []*types.Part{parts[1], parts[0]}); err != nil {
		t.Fatal(err)
	}
	completed()
	if !resumed.Mode.IsRead() {
		t.Fatal("completed object is not readable")
	}
	other, aborted := start()
	if err := store.Delete(name, pairs.WithMultipartID(other.MustGetMultipartID())); err != nil {
		t.Fatal(err)
	}
	aborted()
	var got bytes.Buffer
	if _, err := store.Read(name, &got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), append(data, tail...)) {
		t.Fatal("published bytes changed")
	}
}
