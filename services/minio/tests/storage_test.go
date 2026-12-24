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
	"os"
	"testing"

	"github.com/google/uuid"

	minio "github.com/rgglez/go-storage/services/minio"
	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func TestStorage(t *testing.T) {
	if os.Getenv("STORAGE_MINIO_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_MINIO_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestStorager(t, setupTest(t))
}

func TestCopier(t *testing.T) {
	if os.Getenv("STORAGE_MINIO_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_MINIO_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestCopier(t, setupTest(t))
}

func TestResumeListing(t *testing.T) {
	if os.Getenv("STORAGE_MINIO_INTEGRATION_TEST") != "on" {
		t.Skip("STORAGE_MINIO_INTEGRATION_TEST is not on")
	}
	tests.TestResumeListing(t, setupTest(t))
}

// Get returns a handle without checking that the bucket exists, so the shared
// TestServicer does not apply.
func TestServicer(t *testing.T) {
	if os.Getenv("STORAGE_MINIO_INTEGRATION_TEST") != "on" {
		t.Skip("STORAGE_MINIO_INTEGRATION_TEST is not on")
	}
	srv, err := minio.NewServicer(
		ps.WithCredential(os.Getenv("STORAGE_MINIO_CREDENTIAL")),
		ps.WithEndpoint(os.Getenv("STORAGE_MINIO_ENDPOINT")),
	)
	if err != nil {
		t.Fatal(err)
	}
	name := "audit-" + uuid.NewString()
	listed := func() bool {
		t.Helper()
		it, err := srv.List()
		if err != nil {
			t.Fatal(err)
		}
		for {
			st, err := it.Next()
			if errors.Is(err, types.IterateDone) {
				return false
			}
			if err != nil {
				t.Fatal(err)
			}
			if st.Metadata().Name == name {
				return true
			}
		}
	}
	if _, err := srv.Create(name); err != nil {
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
	if !listed() {
		t.Error("the new bucket is not listed")
	}
	st, err := srv.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Write("empty", nil, 0); err != nil {
		t.Error(err)
	}
	if err := srv.Delete(name); err == nil {
		deleted = true
		t.Fatal("deleted a bucket that contains an object")
	}
	if err := st.Delete("empty"); err != nil {
		t.Error(err)
	}
	if err := srv.Delete(name); err != nil {
		t.Fatal(err)
	}
	deleted = true
	if listed() {
		t.Error("the deleted bucket is still listed")
	}
}
