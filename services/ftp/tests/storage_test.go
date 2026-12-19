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
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func TestStorger(t *testing.T) {
	if os.Getenv("STORAGE_FTP_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_FTP_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestStorager(t, initTest(t))
}

func TestDirer(t *testing.T) {
	if os.Getenv("STORAGE_FTP_INTEGRATION_TEST") != "on" {
		t.Skip("set STORAGE_FTP_INTEGRATION_TEST=on to run FTP integration tests")
	}
	tests.TestDirer(t, initTest(t))
}

func TestNestedDirectory(t *testing.T) {
	if os.Getenv("STORAGE_FTP_INTEGRATION_TEST") != "on" {
		t.Skip("set STORAGE_FTP_INTEGRATION_TEST=on to run FTP integration tests")
	}
	s := initTest(t)
	parent := uuid.NewString()
	dir := parent + "/dir"
	mode := pairs.WithObjectMode(types.ModeDir)
	t.Cleanup(func() { s.Delete(parent, mode) })
	t.Cleanup(func() { s.Delete(dir, mode) })
	for _, name := range []string{"a", "b"} {
		path := dir + "/" + name
		n, err := s.Write(path, strings.NewReader("data"), 3)
		if err != nil || n != 3 {
			t.Fatalf("write: %d, %v", n, err)
		}
		t.Cleanup(func() { s.Delete(path) })
		if _, err := s.CreateDir(path); err == nil {
			t.Fatal("accepted a file as a directory")
		}
	}
	if err := s.Delete(dir, mode); err == nil {
		t.Fatal("reported a nonempty directory as deleted")
	}
	it, err := s.List(dir)
	if err != nil {
		t.Fatal(err)
	}
	first, err := it.Next()
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := s.List(dir, pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	second, err := resumed.Next()
	if err != nil || first.Path == second.Path || !strings.HasPrefix(second.Path, dir+"/") {
		t.Fatalf("resume: %v, %v", second, err)
	}
}
