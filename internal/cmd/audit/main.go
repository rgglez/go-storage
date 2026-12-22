// Command audit compares provider documentation, source and offline feature probes.
// Run from the repository root. The CSV is written to stdout.
package main

import (
	"encoding/csv"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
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
	"Copy": "Copier", "Move": "Mover", "CreateDir": "Direr", "CreateLink": "Linker", "Fetch": "Fetcher", "Reach": "Reacher",
}

var docRow = regexp.MustCompile("(?m)^\\| `(\\w+er)` \\| ([^|]+)\\|")

func documentation(data []byte, op operation) string {
	group := groups[op.name]
	if op.kind == "Service" {
		group = "Servicer"
	}
	for _, row := range docRow.FindAllSubmatch(data, -1) {
		if string(row[1]) != group {
			continue
		}
		claim := strings.TrimSpace(string(row[2]))
		if strings.Contains(claim, "read-only") {
			switch op.name {
			case "List", "Read", "Stat":
			case "Metadata":
				if !strings.Contains(claim, "Metadata") {
					return ""
				}
			default:
				return ""
			}
		}
		return group + " " + claim
	}
	return ""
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

func report(w *csv.Writer, dir string) error {
	name := filepath.Base(dir)
	doc, err := os.ReadFile(filepath.Join("docs/README/services", name+".md"))
	if err != nil {
		return err
	}
	s, err := readSource(dir)
	if err != nil {
		return err
	}
	obs, err := probe(dir, false)
	if err != nil {
		return err
	}
	ops := operations()
	reach := operation{"Storage", "Reach"}
	if documentation(doc, reach) != "" {
		ops = append(ops, reach)
	}
	for _, op := range ops {
		o := obs[op.kind]
		impl, flags := s.implementation(op)
		feature := ""
		if v, ok := o.features[op.name]; ok {
			feature = strconv.FormatBool(v)
		}
		if err := w.Write([]string{name, op.kind, op.name, documentation(doc, op), strconv.FormatBool(s.meta[op]), s.dispatch(op), impl, flags, o.status, feature}); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	files, err := filepath.Glob("services/*/go.mod")
	if err != nil || len(files) == 0 {
		log.Fatal("run from the repository root")
	}
	w := csv.NewWriter(os.Stdout)
	if err := w.Write([]string{"provider", "receiver", "operation", "docs", "meta", "public", "internal", "virtual", "constructor", "feature"}); err != nil {
		log.Fatal(err)
	}
	for _, file := range files {
		dir := filepath.Dir(file)
		if filepath.Base(dir) == "example" {
			continue
		}
		if err := report(w, dir); err != nil {
			log.Fatalf("%s: %v", dir, err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		log.Fatal(err)
	}
}
