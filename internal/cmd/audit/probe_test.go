package main

import (
	"bytes"
	"encoding/csv"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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

func TestCapabilityTable(t *testing.T) {
	src := source{meta: map[operation]bool{
		{"Storage", "Read"}:      true,
		{"Storage", "List"}:      true,
		{"Storage", "Copy"}:      true,
		{"Storage", "CreateDir"}: false,
	}}
	table := src.table()
	want := tableHeader +
		"| `Storager` | Partial | `List`, `Read` |\n" +
		"| `Copier` | Yes | `Copy` |\n"
	if table != want {
		t.Fatalf("got:\n%s\nwant:\n%s", table, want)
	}
	for _, op := range operations() {
		if got := documentation([]byte(table), op) != ""; got != src.meta[op] {
			t.Errorf("%s.%s: documented=%v, meta=%v", op.kind, op.name, got, src.meta[op])
		}
	}
}

// Every public operation must appear in some row, or the tables would hide it.
func TestOperationGroups(t *testing.T) {
	for _, op := range operations() {
		if !slices.Contains(groupOrder, op.group()) {
			t.Errorf("%s.%s has no documented group", op.kind, op.name)
		}
	}
}

// The provider tables and the source columns of the matrix must match the
// metadata. The constructor column needs the probes run by the audit command.
func TestPublishedCapabilities(t *testing.T) {
	const root = "../../../"
	file, err := os.Open(root + "docs/README/API-MATRIX.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	records, err := csv.NewReader(file).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	matrix := map[string][]string{}
	for _, r := range records[1:] {
		matrix[strings.Join(r[:3], " ")] = r
	}
	if len(matrix) != len(records)-1 {
		t.Error("API-MATRIX.csv has duplicate rows")
	}
	modules, err := filepath.Glob(root + "services/*/go.mod")
	if err != nil || len(modules) == 0 {
		t.Fatal("provider modules not found", err)
	}
	rows := 0
	for _, mod := range modules {
		dir := filepath.Dir(mod)
		name := filepath.Base(dir)
		if name == "example" {
			continue
		}
		src, err := readSource(dir)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := os.ReadFile(root + "docs/README/services/" + name + ".md")
		if err != nil {
			t.Fatal(err)
		}
		// Git may check out CRLF line endings on Windows.
		doc = bytes.ReplaceAll(doc, []byte("\r\n"), []byte("\n"))
		updated, err := src.updateTable(doc)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if !bytes.Equal(doc, updated) {
			t.Errorf("%s.md is out of date, run go run ./internal/cmd/audit -docs", name)
		}
		for _, op := range operations() {
			rows++
			want := src.row(name, doc, op)
			got := matrix[strings.Join(want[:3], " ")]
			if got == nil {
				t.Errorf("API-MATRIX.csv is missing %v", want[:3])
				continue
			}
			if !slices.Equal(got[:len(want)], want) {
				t.Errorf("API-MATRIX.csv is out of date: got %q, want %q", got[:len(want)], want)
			}
			if feature := got[len(got)-1]; feature != "" && feature != strconv.FormatBool(src.meta[op]) {
				t.Errorf("API-MATRIX.csv: %v feature=%s, meta=%v", want[:3], feature, src.meta[op])
			}
		}
	}
	if len(matrix) != rows {
		t.Errorf("API-MATRIX.csv has %d rows, want %d", len(matrix), rows)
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
