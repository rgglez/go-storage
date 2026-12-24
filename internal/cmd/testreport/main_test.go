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

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReport runs a module with every kind of outcome.
func TestReport(t *testing.T) {
	root := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		name = filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/README/API-MATRIX.csv", "provider,receiver,operation,docs,meta\n"+
		"x,Storage,Read,,true\nx,Storage,Write,,true\nx,Storage,Stat,,true\nx,Storage,Copy,,false\ny,Storage,Move,,true\n")
	write("services/x/go.mod", "module example.com/x\n\ngo 1.21\n")
	write("services/x/generated.go", `package x

import "errors"

type Storage struct{}

func (s *Storage) ReadWithContext() error {
	return s.read()
}

func (s *Storage) WriteWithContext(valid bool) error {
	if !valid {
		return errors.New("invalid option")
	}
	return s.read()
}

func (s *Storage) StatWithContext() error {
	return s.read()
}

func (s *Storage) read() error { return nil }
`)
	write("services/x/x_test.go", `package x

import "testing"

func TestRead(t *testing.T)  { (&Storage{}).ReadWithContext() }
func TestWrite(t *testing.T) { (&Storage{}).WriteWithContext(false) }
func TestSkip(t *testing.T)  { t.Skip("needs a server") }
func TestFail(t *testing.T)  { t.Error("wrong value") }
`)
	write("services/x/broken/broken_test.go", "package broken\n\nvar _ = missing\n")
	write("services/x/panics/panics_test.go", "package panics\n\nimport \"testing\"\n\nfunc init() { panic(\"at start\") }\n\nfunc TestNothing(t *testing.T) {}\n")

	res, err := test(root, "services/x")
	if err != nil {
		t.Fatal(err)
	}
	if res.Passed != 2 || len(res.Failed) != 3 || len(res.Skipped) != 1 {
		t.Fatalf("got %+v", res)
	}
	if res.Skipped[0] != (outcome{"example.com/x TestSkip", "needs a server"}) {
		t.Errorf("skip: %+v", res.Skipped[0])
	}
	// Write only got an invalid option, so its implementation did not run.
	if got := strings.Join(res.Executed, " "); got != "Storage.Read" {
		t.Errorf("executed: %s", got)
	}
	if got := strings.Join(res.NotExecuted, " "); got != "Storage.Write Storage.Stat" {
		t.Errorf("not executed: %s", got)
	}

	var b strings.Builder
	if render(&b, []result{res}, []string{"services/x", "services/y"}) {
		t.Error("a failed module was reported as passed")
	}
	for _, want := range []string{
		"| services/x | **Failed** | 2 | 3 | 1 | 1 of 3 |", "| services/y | **No result** |",
		"wrong value", "undefined: missing", "at start", "needs a server (1): `TestSkip`",
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, b.String())
		}
	}

	good := result{Module: "services/x", Passed: 1}
	if !render(&b, []result{good}, []string{"services/x"}) || render(&b, []result{good}, []string{"services/x", "services/y"}) {
		t.Error("a missing result must fail and a complete one must pass")
	}
}
