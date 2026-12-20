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
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/rgglez/go-storage/services/webdav"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

// Reserve a unique collection before using the shared suites. They leave
// empty parent directories behind, so remove only this collection afterwards.
func setup(t *testing.T) types.Storager {
	t.Helper()
	if os.Getenv("STORAGE_WEBDAV_INTEGRATION_TEST") != "on" {
		t.Skip("set STORAGE_WEBDAV_INTEGRATION_TEST=on")
	}
	endpoint := os.Getenv("STORAGE_WEBDAV_ENDPOINT")
	credential := os.Getenv("STORAGE_WEBDAV_CREDENTIAL")
	root := "/go-storage-test-" + uuid.NewString() + "/"
	st, err := webdav.NewStorager(pairs.WithEndpoint(endpoint), pairs.WithCredential(credential), pairs.WithWorkDir(root))
	if err != nil {
		t.Fatal(err)
	}
	user, password, _ := strings.Cut(strings.TrimPrefix(credential, "basic:"), ":")
	collection := strings.TrimRight(endpoint, "/") + root
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(method string) int {
		req, err := http.NewRequest(method, collection, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.SetBasicAuth(user, password)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if code := request("MKCOL"); code != 201 {
		t.Fatalf("MKCOL: %d", code)
	}
	t.Cleanup(func() {
		if code := request("DELETE"); code != 204 && code != 200 {
			t.Errorf("cleanup %s: %d", root, code)
		}
	})
	return st
}

func TestStorager(t *testing.T) { tests.TestStorager(t, setup(t)) }
func TestDirer(t *testing.T)    { tests.TestDirer(t, setup(t)) }
func TestCopier(t *testing.T) {
	st := setup(t)
	tests.TestCopier(t, st)
	tests.TestCopierWithDir(t, st)
}
func TestMover(t *testing.T) {
	st := setup(t)
	tests.TestMover(t, st)
	tests.TestMoverWithDir(t, st)
}

func TestNestedFiles(t *testing.T) {
	st := setup(t)
	dir := pairs.WithObjectMode(types.ModeDir)
	key := "docs/niño #1? %.txt"
	if n, err := st.Write(key, strings.NewReader("0123456789-extra"), 10, pairs.WithContentType("text/plain")); err != nil || n != 10 {
		t.Fatal(n, err)
	}
	if _, err := st.Write(key, strings.NewReader("x"), 3); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if err := st.Delete("docs", dir); err == nil {
		t.Fatal("removed a nonempty directory")
	}
	if err := st.Delete("docs"); !errors.Is(err, services.ErrObjectModeInvalid) {
		t.Fatal(err)
	}
	if _, err := st.CreateDir(key); err == nil {
		t.Fatal("file treated as collection")
	}
	if err := st.Copy(key, "a/b/other"); err != nil {
		t.Fatal(err)
	}
	if err := st.Move("a/b/other", "c/moved"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{key, "c/moved"} {
		var b strings.Builder
		n, err := st.Read(name, &b, pairs.WithOffset(6), pairs.WithSize(9))
		if err != nil || n != 4 || b.String() != "6789" {
			t.Fatal(n, b.String(), err)
		}
		n, err = st.Read(name, io.Discard, pairs.WithOffset(11))
		if err != nil || n != 0 {
			t.Fatal(n, err)
		}
	}
	it, err := st.List("docs")
	if err != nil {
		t.Fatal(err)
	}
	o, err := it.Next()
	if err != nil || o.Path != key || o.MustGetContentLength() != 10 {
		t.Fatal(o, err)
	}
	if _, err = it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal(err)
	}
}
