package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Match the interface groups used in examples and provider tables against
// operations that still exist in the public API.
func TestDocumentedOperationGroups(t *testing.T) {
	known := map[string]bool{"Servicer": true}
	for _, op := range operations() {
		if op.kind == "Storage" && groups[op.name] != "" {
			known[groups[op.name]] = true
		}
	}
	check := func(file string, pattern *regexp.Regexp) {
		t.Helper()
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range pattern.FindAllSubmatch(data, -1) {
			if !known[string(match[1])] {
				t.Errorf("%s: no public operations mapped to %s", file, match[1])
			}
		}
	}
	check("../../../README.md", regexp.MustCompile(`store\.\((\w+)\)`))
	files, err := filepath.Glob("../../../docs/README/services/*.md")
	if err != nil || len(files) == 0 {
		t.Fatal("provider documentation not found", err)
	}
	for _, file := range files {
		check(file, docRow)
	}
}

func TestReadOnlyDocumentation(t *testing.T) {
	for _, tc := range []struct {
		claim    string
		metadata bool
	}{
		{"Yes (read-only)", false},
		{"Yes (read-only, including Metadata)", true},
	} {
		row := []byte("| `Storager` | " + tc.claim + " |")
		for _, op := range operations() {
			if op.kind != "Storage" {
				continue
			}
			want := op.name == "Read" || op.name == "List" || op.name == "Stat" || op.name == "Metadata" && tc.metadata
			if got := documentation(row, op) != ""; got != want {
				t.Errorf("%s: %s documented=%v, want %v", tc.claim, op.name, got, want)
			}
		}
	}
}

func TestConstructors(t *testing.T) {
	if os.Getenv("STORAGE_AUDIT_TEST") != "on" {
		t.Skip("set STORAGE_AUDIT_TEST=on to build the provider modules")
	}
	dirs, err := filepath.Glob("../../../services/*/go.mod")
	if err != nil || len(dirs) == 0 {
		t.Fatal("provider modules not found", err)
	}
	for _, mod := range dirs {
		dir := filepath.Dir(mod)
		name := filepath.Base(dir)
		if name == "example" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			integration := os.Getenv("STORAGE_"+strings.ToUpper(name)+"_INTEGRATION_TEST") == "on"
			got, err := probe(dir, integration)
			if err != nil {
				t.Fatal(err)
			}
			t.Run("FromMap", func(t *testing.T) {
				if status := got["Factory"].status; status != "ok" {
					t.Fatal(status)
				}
			})
			t.Run("FromString", func(t *testing.T) {
				if status := got["FromString"].status; status != "ok" {
					t.Fatal(status)
				}
			})
			t.Run("Defaults", func(t *testing.T) {
				if status := got["Defaults"].status; status != "ok" {
					t.Fatal(status)
				}
			})
			src, err := readSource(dir)
			if err != nil {
				t.Fatal(err)
			}
			hasService := false
			for op, enabled := range src.meta {
				if op.kind == "Service" && enabled {
					hasService = true
				}
			}
			for _, kind := range []string{"Service", "Storage"} {
				o := got[kind]
				if kind == "Service" && !hasService {
					if o.status != "ErrNotImplemented" {
						t.Errorf("service without operations: got %s, want ErrNotImplemented", o.status)
					}
					continue
				}
				switch o.status {
				case "ok":
					for _, op := range operations() {
						if op.kind != kind {
							continue
						}
						if o.features[op.name] != src.meta[op] {
							t.Errorf("%s.%s: feature=%v, meta=%v", kind, op.name, o.features[op.name], src.meta[op])
						}
						if src.dispatch(op) == "delegate" {
							state, _ := src.implementation(op)
							switch state {
							case "panic", "absent", "ErrNotImplemented", "ErrCapabilityInsufficient":
								t.Errorf("%s.%s dispatches to %s", kind, op.name, state)
							}
						}
					}
				case "ErrNotImplemented":
					t.Errorf("unexpected missing %s", kind)
				case "pending":
					if integration {
						t.Fatalf("%s probe skipped with integration enabled", kind)
					}
					t.Run(kind, func(t *testing.T) {
						t.Skipf("set STORAGE_%s_INTEGRATION_TEST=on and configure the server", strings.ToUpper(name))
					})
				default:
					t.Errorf("%s constructor: %s", kind, o.status)
				}
			}
		})
	}
}

// Check the generated surface even when a provider needs an external server.
func TestGeneratedDispatch(t *testing.T) {
	modules, err := filepath.Glob("../../../services/*/go.mod")
	if err != nil || len(modules) == 0 {
		t.Fatal("provider modules not found", err)
	}
	ops := operations()
	for _, file := range modules {
		dir := filepath.Dir(file)
		if filepath.Base(dir) == "example" {
			continue
		}
		src, err := readSource(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, op := range ops {
			want := "ErrNotImplemented"
			if src.meta[op] {
				want = "delegate"
			} else if op.kind == "Storage" && (op.name == "Create" || op.name == "Metadata") {
				want = "zero"
			}
			if got := src.dispatch(op); got != want {
				t.Errorf("%s %s.%s: got %s, want %s", dir, op.kind, op.name, got, want)
			}
		}
	}
}
