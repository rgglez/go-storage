package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// calls maps each function to the operations and functions that it uses.
type calls map[string]map[string]bool

// serviceGate marks tests that need the provider's administration API. They
// stay disabled on a substitute server.
const serviceGate = "service gate"

// add type-checks a package and records the storage operations that it calls.
func (c calls) add(t *testing.T, pkgPath, dir string, names []string, exports, importMap map[string]string) {
	t.Helper()
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range names {
		file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	conf := types.Config{Importer: importer.ForCompiler(fset, "gc", func(p string) (io.ReadCloser, error) {
		if mapped := importMap[p]; mapped != "" {
			p = mapped
		}
		if exports[p] == "" {
			return nil, fmt.Errorf("package %s is not available", p)
		}
		return os.Open(exports[p])
	})}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
	if _, err := conf.Check(pkgPath, fset, files, info); err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			used := map[string]bool{}
			c[info.Defs[fn.Name].(*types.Func).FullName()] = used
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.SelectorExpr:
					if sel := info.Selections[n]; sel != nil && sel.Kind() == types.MethodVal {
						if kind := apiKind(sel.Recv()); kind != "" {
							// Local tests may call the implementation, such as s.write.
							name := strings.TrimSuffix(n.Sel.Name, "WithContext")
							used[kind+" "+strings.ToUpper(name[:1])+name[1:]] = true
						}
					}
				case *ast.BasicLit:
					if strings.Contains(n.Value, "_SERVICE_TEST") {
						used[serviceGate] = true
					}
				case *ast.Ident:
					switch obj := info.Uses[n].(type) {
					case *types.Func:
						used[obj.FullName()] = true
					case *types.TypeName:
						// testify suites call their methods by reflection.
						methods := types.NewMethodSet(types.NewPointer(obj.Type()))
						for i := 0; i < methods.Len(); i++ {
							if f := methods.At(i).Obj().(*types.Func); f.Pkg() != nil && f.Pkg().Name() == "tests" && ast.IsExported(f.Name()) {
								used[f.FullName()] = true
							}
						}
					}
				}
				return true
			})
		}
	}
}

// apiKind identifies types.Servicer and types.Storager implementations by
// the result of Features.
func apiKind(recv types.Type) string {
	obj, _, _ := types.LookupFieldOrMethod(recv, true, nil, "Features")
	if fn, ok := obj.(*types.Func); ok {
		switch types.TypeString(fn.Type().(*types.Signature).Results().At(0).Type(), nil) {
		case core + "/types.StorageFeatures":
			return "Storage"
		case core + "/types.ServiceFeatures":
			return "Service"
		}
	}
	return ""
}

// reach collects everything used by the tests of a package.
func (c calls) reach(pkgPath string, substitute bool) map[string]bool {
	all := map[string]bool{}
	for name := range c {
		if !strings.HasPrefix(name, pkgPath+".Test") {
			continue
		}
		seen := map[string]bool{}
		var visit func(string)
		visit = func(name string) {
			if !seen[name] {
				seen[name] = true
				for used := range c[name] {
					visit(used)
				}
			}
		}
		visit(name)
		if substitute && seen[serviceGate] {
			continue
		}
		for used := range seen {
			all[used] = true
		}
	}
	return all
}

// uncovered lists the enabled operations that no test calls. The evidence
// level selects the tests: the module's own tests need no server, and those
// under tests/ run against one.
func uncovered(t *testing.T, dir, evidence string) (missing []string) {
	src, err := readSource(dir)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(goCommand(t, dir, nil, "list", "-mod=readonly", "-test", "-export", "-deps",
		"-json=ImportPath,Dir,Export,ForTest,GoFiles,ImportMap", "./...")))
	type listed struct {
		ImportPath, Dir, Export, ForTest string
		GoFiles                          []string
		ImportMap                        map[string]string
	}
	exports := map[string]string{}
	var packages []listed
	for {
		var p listed
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		exports[p.ImportPath] = p.Export
		if p.ForTest != "" || p.ImportPath == core+"/tests" {
			packages = append(packages, p)
		}
	}
	c := calls{}
	covered := map[string]bool{}
	for _, p := range packages {
		p.ImportPath, _, _ = strings.Cut(p.ImportPath, " ")
		c.add(t, p.ImportPath, p.Dir, p.GoFiles, exports, p.ImportMap)
	}
	for _, p := range packages {
		p.ImportPath, _, _ = strings.Cut(p.ImportPath, " ")
		integration := filepath.Base(p.Dir) == "tests"
		if p.ForTest == "" || evidence == "Simulated" && integration || (evidence == "Real" || evidence == "Substitute") && !integration {
			continue
		}
		for used := range c.reach(p.ImportPath, evidence == "Substitute") {
			covered[used] = true
		}
	}
	for _, op := range operations() {
		// Create and Metadata only build local values.
		if op.kind == "Storage" && (op.name == "Create" || op.name == "Metadata") {
			continue
		}
		if src.meta[op] && !covered[op.kind+" "+op.name] {
			name := op.name
			if op.kind == "Service" {
				name = "Servicer." + name
			}
			missing = append(missing, "`"+name+"`")
		}
	}
	return missing
}

var statusRow = regexp.MustCompile(`(?m)^\| \[(\w+)\]\(services/\w+\.md\) \| (Stable|Beta|Alpha) \| (Local|Real|Substitute|Simulated) \| ([^|]+) \| ([^|]+) \| ([^|]+) \|$`)

// TestServiceStatus applies the rules of docs/README/SERVICE-STATUS.md and
// compares the result with every page that shows a status.
func TestServiceStatus(t *testing.T) {
	const root = "../../../"
	read := func(name string) string {
		data, err := os.ReadFile(root + name)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(data), "\r\n", "\n")
	}
	rows := map[string][]string{}
	for _, row := range statusRow.FindAllStringSubmatch(read("docs/README/SERVICE-STATUS.md"), -1) {
		if rows[row[1]] != nil {
			t.Errorf("%s has two rows", row[1])
		}
		rows[row[1]] = row
	}
	readme, architecture := read("README.md"), read("docs/README/ARCHITECTURE.md")
	badges := map[string]string{"Stable": "stable-brightgreen", "Beta": "beta-yellow", "Alpha": "alpha-red"}
	tiers := map[string][]string{}
	modules, err := filepath.Glob(root + "services/*/go.mod")
	if err != nil || len(modules) == 0 {
		t.Fatal("provider modules not found", err)
	}
	for _, mod := range modules {
		dir := filepath.Dir(mod)
		name := filepath.Base(dir)
		if name == "example" {
			continue
		}
		row := rows[name]
		if row == nil {
			t.Errorf("SERVICE-STATUS.md has no valid row for %s", name)
			continue
		}
		delete(rows, name)
		status, evidence, gaps, pending := row[2], row[3], row[5], row[6]
		tiers[status] = append(tiers[status], name)
		if !regexp.MustCompile(`(?m)^\| \[` + name + `\]\(services/.*\| ` + status + ` \|$`).MatchString(readme) {
			t.Errorf("README.md does not list %s as %s", name, status)
		}
		badge := "[![Status](https://img.shields.io/badge/status-" + badges[status] + ")](../SERVICE-STATUS.md)"
		if !strings.Contains(read("docs/README/services/"+name+".md"), badge) {
			t.Errorf("%s.md needs the badge %s", name, badge)
		}
		t.Run(name, func(t *testing.T) {
			if os.Getenv("STORAGE_AUDIT_TEST") != "on" {
				t.Skip("set STORAGE_AUDIT_TEST=on to analyze the provider tests")
			}
			t.Parallel()
			missing := uncovered(t, dir, evidence)
			want := "Beta"
			if len(missing) == 0 && pending == "None" && (evidence == "Local" || evidence == "Real") {
				want = "Stable"
			}
			for _, op := range missing {
				if groups[strings.Trim(op, "`")] == "Storager" {
					want = "Alpha"
				}
			}
			if status != want {
				t.Errorf("status %s, want %s", status, want)
			}
			if want != "Stable" && pending == "None" {
				t.Error("the row does not say what is needed for Stable")
			}
			list := strings.Join(missing, ", ")
			if list == "" {
				list = "None"
			}
			if gaps != list {
				t.Errorf("operations not covered: got %s, want %s", gaps, list)
			}
		})
	}
	for name := range rows {
		t.Errorf("SERVICE-STATUS.md lists %s, which has no module", name)
	}
	for _, status := range []string{"Stable", "Beta", "Alpha"} {
		names := strings.Join(tiers[status], ", ")
		if names == "" {
			names = "None"
		}
		if line := fmt.Sprintf("| %s (%d) | %s |\n", status, len(tiers[status]), names); !strings.Contains(architecture, line) {
			t.Errorf("ARCHITECTURE.md needs the row %s", line)
		}
	}
}
