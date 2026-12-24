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
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"storj.io/uplink"

	"github.com/rgglez/go-storage/services/storj"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func TestStorager(t *testing.T) {
	if os.Getenv("STORAGE_STORJ_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_STORJ_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestStorager(t, setupTest(t))
}

// Share and bucket administration requires separate opt-in from object tests.
func testService(t *testing.T) types.Servicer {
	t.Helper()
	if os.Getenv("STORAGE_STORJ_SERVICE_TEST") != "on" {
		t.Skip("STORAGE_STORJ_SERVICE_TEST is not on")
	}
	srv, err := storj.NewServicer(pairs.WithCredential(os.Getenv("STORAGE_STORJ_CREDENTIAL")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := srv.(*storj.Service).Close(); err != nil {
			t.Error(err)
		}
	})
	return srv
}

func TestServicer(t *testing.T) {
	tests.TestServicer(t, testService(t))
}

func TestNonEmptyBucket(t *testing.T) {
	srv := testService(t)
	name := "audit-" + uuid.NewString()
	st, err := srv.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := st.Delete("sample"); err != nil {
			t.Error(err)
		}
		if err := srv.Delete(name); err != nil {
			t.Error(err)
		}
	})
	if _, err := st.Write("sample", strings.NewReader("data"), 4); err != nil {
		t.Fatal(err)
	}
	if err := srv.Delete(name); !errors.Is(err, uplink.ErrBucketNotEmpty) {
		t.Fatalf("expected non-empty bucket error, got %v", err)
	}
	reopened, err := srv.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	if _, err := reopened.Read("sample", &got); err != nil || got.String() != "data" {
		t.Fatalf("object after failed deletion: %q, %v", got.String(), err)
	}
}

// A failed replacement must abort the upload and preserve the published object.
// setupTest also checks for leaked uploads when the project closes under -race.
func TestInterruptedWrite(t *testing.T) {
	if os.Getenv("STORAGE_STORJ_INTEGRATION_TEST") != "on" {
		t.Skip("STORAGE_STORJ_INTEGRATION_TEST is not on")
	}
	st := setupTest(t)
	const key = "interrupted"
	if _, err := st.Write(key, strings.NewReader("old"), 3); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := st.Delete(key); err != nil {
			t.Error(err)
		}
	})
	data := strings.Repeat("a", 64<<10)
	if _, err := st.Write(key, strings.NewReader(data), int64(len(data)+1)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("short source: %v", err)
	}
	var got strings.Builder
	if _, err := st.Read(key, &got); err != nil || got.String() != "old" {
		t.Fatalf("object after failed write: %d bytes, %v", got.Len(), err)
	}
}

func TestResumeDirectory(t *testing.T) {
	if os.Getenv("STORAGE_STORJ_INTEGRATION_TEST") != "on" {
		t.Skip("STORAGE_STORJ_INTEGRATION_TEST is not on")
	}
	st := setupTest(t)
	for _, key := range []string{"sub/file", "sub/nested/child", "sub/other"} {
		if _, err := st.Write(key, strings.NewReader("abc"), 3); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := st.Delete(key); err != nil {
				t.Error(err)
			}
		})
	}
	it, err := st.List("sub")
	if err != nil {
		t.Fatal(err)
	}
	// Uplink sorts by encrypted name. Compare with uninterrupted iteration.
	var paths []string
	for {
		o, err := it.Next()
		if errors.Is(err, types.IterateDone) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, o.Path)
	}
	if len(paths) != 3 || !slices.Contains(paths, "sub/nested/") || !slices.Contains(paths, "sub/file") || !slices.Contains(paths, "sub/other") {
		t.Fatal(paths)
	}
	it, err = st.List("sub")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		o, err := it.Next()
		if err != nil || o.Path != path || it.ContinuationToken() == "" {
			t.Fatalf("expected %s with cursor, got %v, %v", path, o, err)
		}
		it, err = st.List("sub", pairs.WithContinuationToken(it.ContinuationToken()))
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err = it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal(err)
	}
}

func TestResumeBuckets(t *testing.T) {
	srv := testService(t)
	it, err := srv.List()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = it.Next(); errors.Is(err, types.IterateDone) {
		t.Skip("requires at least one visible bucket")
	} else if err != nil {
		t.Fatal(err)
	}
	if it.ContinuationToken() == "" {
		t.Fatal("missing bucket cursor")
	}
	resumed, err := srv.List(pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	want, err := it.Next()
	got, resumeErr := resumed.Next()
	if errors.Is(err, types.IterateDone) && errors.Is(resumeErr, types.IterateDone) {
		return
	}
	if err != nil || resumeErr != nil || got.Metadata().Name != want.Metadata().Name {
		t.Fatalf("resumed bucket differs: %v, %v", err, resumeErr)
	}
}
