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
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// TestServicer creates and deletes one uniquely named share or bucket.
// It must only run against a disposable test account or a local fixture.
func TestServicer(t *testing.T, srv types.Servicer) {
	t.Helper()
	features := srv.Features()
	if !features.Create || !features.Get || !features.List || !features.Delete {
		t.Fatal("incomplete service features")
	}
	name := "audit-" + uuid.NewString()
	check := func(st types.Storager, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if st == nil || st.Metadata().Name != name || !st.Features().Read {
			t.Fatalf("unexpected storage %v", st)
		}
	}
	st, err := srv.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	deleted := false
	t.Cleanup(func() {
		if !deleted {
			if err := srv.Delete(name); err != nil {
				t.Error(err)
			}
		}
	})
	check(st, nil)
	check(srv.Get(name))
	it, err := srv.List()
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for {
		item, err := it.Next()
		if errors.Is(err, types.IterateDone) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if item.Metadata().Name == name {
			check(item, nil)
			found++
		}
	}
	if found != 1 {
		t.Fatalf("found test storage %d times", found)
	}
	if err = srv.Delete(name); err != nil {
		t.Fatal(err)
	}
	deleted = true
	if _, err = srv.Get(name); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatalf("get after delete: %v", err)
	}
}
