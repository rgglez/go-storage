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
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

var (
	moduleLine  = regexp.MustCompile(`(?m)^module (\S+)$`)
	pathMajor   = regexp.MustCompile(`^(/v([2-9]|[1-9]\d+))?$`)
	coreRequire = regexp.MustCompile(`(?m)^(?:require |\t)github\.com/rgglez/go-storage/(v5|credential|endpoint) (v\S+)`)
)

// TestReleaseModules checks what the local replace directives hide: consumers
// resolve each module by its directory and use the versions it requires.
func TestReleaseModules(t *testing.T) {
	const base = "github.com/rgglez/go-storage/"
	root := filepath.Join("..", "..", "..")
	services, err := filepath.Glob(filepath.Join(root, "services", "*", "go.mod"))
	if err != nil || len(services) == 0 {
		t.Fatalf("no service modules found: %v", err)
	}
	files := append(services, filepath.Join(root, "credential", "go.mod"), filepath.Join(root, "endpoint", "go.mod"))

	versions := map[string]string{} // required module to version, shared by all
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		dir, err := filepath.Rel(root, filepath.Dir(file))
		if err != nil {
			t.Fatal(err)
		}
		dir = filepath.ToSlash(dir)

		m := moduleLine.FindSubmatch(data)
		if m == nil {
			t.Errorf("%s: no module line", dir)
			continue
		}
		path, want := string(m[1]), base+dir
		if len(path) < len(want) || path[:len(want)] != want || !pathMajor.MatchString(path[len(want):]) {
			t.Errorf("%s: module path %s cannot be resolved from tag prefix %s/", dir, path, dir)
		}

		for _, r := range coreRequire.FindAllSubmatch(data, -1) {
			name, version := string(r[1]), string(r[2])
			if versions[name] == "" {
				versions[name] = version
			}
			if versions[name] != version {
				t.Errorf("%s: requires %s %s, other modules require %s", dir, name, version, versions[name])
			}
		}
	}
	if versions["v5"] == "" {
		t.Error("no service requires the core module")
	}
}
