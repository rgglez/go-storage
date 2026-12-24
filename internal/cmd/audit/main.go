// Command audit compares provider documentation, source and offline feature probes.
// Run from the repository root. The CSV is written to stdout.
// With -docs it rewrites the provider capability tables from the metadata instead.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/rgglez/go-storage/v5/types"
)

type operation struct{ kind, name string }

func operations() []operation {
	var ops []operation
	for _, api := range []struct {
		kind string
		typ  reflect.Type
	}{
		{"Service", reflect.TypeOf((*types.Servicer)(nil)).Elem()},
		{"Storage", reflect.TypeOf((*types.Storager)(nil)).Elem()},
	} {
		for i := 0; i < api.typ.NumMethod(); i++ {
			name := api.typ.Method(i).Name
			if ast.IsExported(name) && name != "Features" && name != "String" && !strings.HasSuffix(name, "WithContext") {
				ops = append(ops, operation{api.kind, name})
			}
		}
	}
	return ops
}

var groups = map[string]string{
	"Create": "Storager", "Delete": "Storager", "List": "Storager", "Metadata": "Storager", "Read": "Storager", "Stat": "Storager", "Write": "Storager",
	"CreateBlock": "Blocker", "WriteBlock": "Blocker", "ListBlock": "Blocker", "CombineBlock": "Blocker",
	"CreatePage": "Pager", "WritePage": "Pager",
	"CreateAppend": "Appender", "WriteAppend": "Appender", "CommitAppend": "Appender",
	"CreateMultipart": "Multiparter", "WriteMultipart": "Multiparter", "CompleteMultipart": "Multiparter", "ListMultipart": "Multiparter",
	"QuerySignHTTPRead": "StorageHTTPSigner", "QuerySignHTTPWrite": "StorageHTTPSigner", "QuerySignHTTPDelete": "StorageHTTPSigner",
	"QuerySignHTTPCreateMultipart": "MultipartHTTPSigner", "QuerySignHTTPWriteMultipart": "MultipartHTTPSigner",
	"QuerySignHTTPListMultipart": "MultipartHTTPSigner", "QuerySignHTTPCompleteMultipart": "MultipartHTTPSigner",
	"Copy": "Copier", "Move": "Mover", "CreateDir": "Direr", "CreateLink": "Linker", "Fetch": "Fetcher",
}

// groupOrder is the row order of the capability tables.
var groupOrder = []string{
	"Storager", "Servicer", "Multiparter", "Appender", "Blocker", "Pager", "Copier", "Mover",
	"Direr", "Linker", "Fetcher", "StorageHTTPSigner", "MultipartHTTPSigner",
}

func (op operation) group() string {
	if op.kind == "Service" {
		return "Servicer"
	}
	return groups[op.name]
}

const tableHeader = "| Interface | Supported | Operations |\n|-----------|-----------|------------|\n"

var (
	docTable = regexp.MustCompile(`(?m)^\| Interface \| Supported \|.*\n(?:\|.*\n)+`)
	docRow   = regexp.MustCompile("(?m)^\\| `(\\w+er)` \\| ([^|]+) \\| ([^|]+) \\|")
)

// documentation returns the claim of the table row that lists op.
func documentation(data []byte, op operation) string {
	for _, row := range docRow.FindAllSubmatch(data, -1) {
		if string(row[1]) == op.group() && strings.Contains(string(row[3]), "`"+op.name+"`") {
			return op.group() + " " + string(row[2])
		}
	}
	return ""
}

// table lists the operations that the metadata enables.
func (s source) table() string {
	var b strings.Builder
	b.WriteString(tableHeader)
	for _, group := range groupOrder {
		var enabled []string
		claim := "Yes"
		for _, op := range operations() {
			if op.group() != group {
				continue
			}
			if !s.meta[op] {
				claim = "Partial"
				continue
			}
			enabled = append(enabled, "`"+op.name+"`")
			// Directories and links are emulated only when the option is set.
			if op.name == "CreateDir" || op.name == "CreateLink" {
				if _, virtual := s.implementation(op); virtual != "" {
					claim = "With `pairs.WithEnable" + virtual + "()`"
				}
			}
		}
		if len(enabled) > 0 {
			fmt.Fprintf(&b, "| `%s` | %s | %s |\n", group, claim, strings.Join(enabled, ", "))
		}
	}
	return b.String()
}

func (s source) updateTable(doc []byte) ([]byte, error) {
	if n := len(docTable.FindAll(doc, -1)); n != 1 {
		return nil, fmt.Errorf("found %d capability tables, want 1", n)
	}
	return docTable.ReplaceAllLiteral(doc, []byte(s.table())), nil
}

type source struct {
	meta             map[operation]bool
	public, internal map[operation]*ast.BlockStmt
}

func readSource(dir string) (source, error) {
	s := source{map[operation]bool{}, map[operation]*ast.BlockStmt{}, map[operation]*ast.BlockStmt{}}
	for _, name := range []string{"internal/cmd/meta.go", "generated.go", "service.go", "storage.go", "multipart.go", "block.go", "page.go", "sign.go"} {
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if os.IsNotExist(err) && name != "internal/cmd/meta.go" && name != "generated.go" && name != "storage.go" {
			continue
		}
		if err != nil {
			return s, err
		}
		if name == "internal/cmd/meta.go" {
			ast.Inspect(file, func(n ast.Node) bool {
				lit, ok := n.(*ast.CompositeLit)
				if !ok {
					return true
				}
				typ, ok := lit.Type.(*ast.SelectorExpr)
				if !ok || (typ.Sel.Name != "ServiceFeatures" && typ.Sel.Name != "StorageFeatures") {
					return true
				}
				for _, e := range lit.Elts {
					kv, ok := e.(*ast.KeyValueExpr)
					if !ok {
						err = fmt.Errorf("%s: expected keyed feature", name)
						return false
					}
					key, keyOK := kv.Key.(*ast.Ident)
					value, valueOK := kv.Value.(*ast.Ident)
					if !keyOK || !valueOK || (value.Name != "true" && value.Name != "false") {
						err = fmt.Errorf("%s: expected a boolean feature literal", name)
						return false
					}
					s.meta[operation{strings.TrimSuffix(typ.Sel.Name, "Features"), key.Name}] = value.Name == "true"
				}
				return false
			})
			if err != nil {
				return s, err
			}
			continue
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil {
				continue
			}
			ptr, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			recv, ok := ptr.X.(*ast.Ident)
			if !ok {
				continue
			}
			kind := recv.Name
			if kind != "Service" && kind != "Storage" {
				continue
			}
			op := operation{kind, fn.Name.Name}
			if name == "generated.go" {
				s.public[op] = fn.Body
			} else {
				s.internal[op] = fn.Body
			}
		}
	}
	return s, nil
}

func hasName(body ast.Node, name string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == name {
			found = true
		}
		return !found
	})
	return found
}

func (op operation) method() operation {
	return operation{op.kind, strings.ToLower(op.name[:1]) + op.name[1:]}
}

func (s source) dispatch(op operation) string {
	b := s.public[op]
	if b == nil {
		return "absent"
	}
	if hasName(b, op.name+"WithContext") {
		b = s.public[operation{op.kind, op.name + "WithContext"}]
		if b == nil {
			return "missing context method"
		}
	}
	switch {
	case hasName(b, "NewOperationNotImplementedError"):
		return "ErrNotImplemented"
	case hasName(b, op.method().name):
		return "delegate"
	case len(b.List) == 1:
		if ret, ok := b.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 0 {
			return "zero"
		}
	}
	return "review"
}

func (s source) implementation(op operation) (string, string) {
	b := s.internal[op.method()]
	if b == nil {
		return "absent", ""
	}
	var flags []string
	for _, name := range []string{"VirtualDir", "VirtualLink", "VirtualObjectMetadata"} {
		if hasName(b, name) {
			flags = append(flags, name)
		}
	}
	state := "body"
	if len(b.List) == 0 {
		state = "empty"
	} else if len(b.List) == 1 {
		switch {
		case hasName(b, "panic"):
			state = "panic"
		case hasName(b, "ErrCapabilityInsufficient"):
			state = "ErrCapabilityInsufficient"
		case hasName(b, "ErrNotImplemented") || hasName(b, "NewOperationNotImplementedError"):
			state = "ErrNotImplemented"
		default:
			if ret, ok := b.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 0 {
				state = "empty"
			}
		}
	} else if hasName(b, "panic") {
		state = "contains panic"
	}
	return state, strings.Join(flags, "+")
}

// row returns the matrix columns that come from the documentation and source.
func (s source) row(name string, doc []byte, op operation) []string {
	impl, flags := s.implementation(op)
	return []string{name, op.kind, op.name, documentation(doc, op), strconv.FormatBool(s.meta[op]), s.dispatch(op), impl, flags}
}

func report(w *csv.Writer, dir string, docs bool) error {
	name := filepath.Base(dir)
	docName := filepath.Join("docs/README/services", name+".md")
	doc, err := os.ReadFile(docName)
	if err != nil {
		return err
	}
	s, err := readSource(dir)
	if err != nil {
		return err
	}
	if docs {
		doc, err = s.updateTable(doc)
		if err != nil {
			return err
		}
		return os.WriteFile(docName, doc, 0644)
	}
	obs, err := probe(dir, false)
	if err != nil {
		return err
	}
	for _, op := range operations() {
		o := obs[op.kind]
		feature := ""
		if v, ok := o.features[op.name]; ok {
			feature = strconv.FormatBool(v)
		}
		if err := w.Write(append(s.row(name, doc, op), o.status, feature)); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	docs := flag.Bool("docs", false, "rewrite the capability tables in docs/README/services")
	flag.Parse()
	files, err := filepath.Glob("services/*/go.mod")
	if err != nil || len(files) == 0 {
		log.Fatal("run from the repository root")
	}
	out := io.Writer(os.Stdout)
	if *docs {
		out = io.Discard
	}
	w := csv.NewWriter(out)
	if err := w.Write([]string{"provider", "receiver", "operation", "docs", "meta", "public", "internal", "virtual", "constructor", "feature"}); err != nil {
		log.Fatal(err)
	}
	for _, file := range files {
		dir := filepath.Dir(file)
		if filepath.Base(dir) == "example" {
			continue
		}
		if err := report(w, dir, *docs); err != nil {
			log.Fatalf("%s: %v", dir, err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		log.Fatal(err)
	}
}
