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
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/rgglez/go-storage/services/us3"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func options() []types.Pair {
	return []types.Pair{
		pairs.WithCredential(os.Getenv("STORAGE_US3_CREDENTIAL")),
		pairs.WithLocation(os.Getenv("STORAGE_US3_LOCATION")),
		pairs.WithEndpoint(os.Getenv("STORAGE_US3_ENDPOINT")),
	}
}

// US3 may refuse to delete a bucket during its first 20 minutes (15014).
// Exercise the read-only calls here and run the full lifecycle against a fixture.
func TestBucketLookup(t *testing.T) {
	if os.Getenv("STORAGE_US3_SERVICE_TEST") != "on" {
		t.Skip("STORAGE_US3_SERVICE_TEST is not on")
	}
	opts := append(options(), us3.WithProject(os.Getenv("STORAGE_US3_PROJECT")))
	srv, err := us3.NewServicer(opts...)
	if err != nil {
		t.Fatal(err)
	}
	name := os.Getenv("STORAGE_US3_NAME")
	st, err := srv.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	if st.Metadata().Name != name {
		t.Fatal("wrong bucket")
	}
	it, err := srv.List()
	if err != nil {
		t.Fatal(err)
	}
	for {
		st, err := it.Next()
		if err == types.IterateDone {
			t.Fatal("bucket missing from regional listing")
		}
		if err != nil {
			t.Fatal(err)
		}
		if st.Metadata().Name == name {
			return
		}
	}
}

func setup(t *testing.T) types.Storager {
	t.Helper()
	if os.Getenv("STORAGE_US3_INTEGRATION_TEST") != "on" {
		t.Skip("STORAGE_US3_INTEGRATION_TEST is not on")
	}
	opts := append(options(), pairs.WithName(os.Getenv("STORAGE_US3_NAME")), pairs.WithWorkDir("/audit-"+uuid.NewString()+"/"))
	st, err := us3.NewStorager(opts...)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestStorager(t *testing.T)           { tests.TestStorager(t, setup(t)) }
func TestMultiparter(t *testing.T)        { tests.TestMultiparter(t, setup(t)) }
func TestMultipartRoundTrip(t *testing.T) { tests.TestMultipartRoundTrip(t, setup(t)) }

func TestFailedCommit(t *testing.T) {
	st := setup(t)
	const key = "retry"
	o, err := st.CreateMultipart(key, pairs.WithContentType("text/plain"))
	if err != nil {
		t.Fatal(err)
	}
	id := pairs.WithMultipartID(o.MustGetMultipartID())
	t.Cleanup(func() {
		if err := st.Delete(key, id); err != nil {
			t.Error(err)
		}
		if err := st.Delete(key); err != nil {
			t.Error(err)
		}
	})
	_, part, err := st.WriteMultipart(o, strings.NewReader("ok"), 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	wrong := *part
	wrong.ETag = `"00000000000000000000000000000000"`
	if err := st.CompleteMultipart(o, []*types.Part{&wrong}); err == nil || !o.Mode.IsPart() {
		t.Fatalf("wrong ETag: %v", err)
	}
	retry, err := st.Stat(key, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CompleteMultipart(retry, []*types.Part{part}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Write(key, strings.NewReader("a"), 2); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if _, err := st.Read(key, &data); err != nil || data.String() != "ok" {
		t.Fatalf("read after retry: %q %v", data.String(), err)
	}
	info, err := st.Stat(key)
	if err != nil {
		t.Fatal(err)
	}
	if ct, ok := info.GetContentType(); !ok || ct != "text/plain" {
		t.Fatalf("content type: %q", ct)
	}
}

func TestResumeListing(t *testing.T) { tests.TestResumeListing(t, setup(t)) }
