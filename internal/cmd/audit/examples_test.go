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
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const core = "github.com/rgglez/go-storage/v5"

// Packages and variables that a fragment may use without declaring them.
var fragmentImports = map[string]string{
	"errors": "errors", "fmt": "fmt", "http": "net/http", "io": "io", "log": "log",
	"strings": "strings", "time": "time", "atomic": "sync/atomic",
	"def": core + "/definitions", "iowrap": core + "/pkg/iowrap", "pairs": core + "/pairs",
	"ps": core + "/pairs", "services": core + "/services", "types": core + "/types",
}

const fragmentVars = `package doc

import (
	"context"
	"io"

	"github.com/rgglez/go-storage/v5/types"
)

var (
	ctx                 context.Context
	err                 error
	store, sto          types.Storager
	r                   io.ReadCloser
	w                   io.Writer
	size, length        int64
	path, src, dst      string
	credential          string
	key                 []byte
	logging, metrics    types.Interceptor
	bytesRead, maxBytes int64
)
`

var (
	// The language must be exactly "go". Use "go ignore" for excerpts of
	// internal code that cannot compile on their own.
	goFence      = regexp.MustCompile("(?ms)^```go[ \t]*\n(.*?)^```")
	importDecl   = regexp.MustCompile(`(?ms)^import (?:\(\n.*?^\)|[^(\n]+)$`)
	providerPath = regexp.MustCompile(`go-storage/services/(\w+)|"(\w+)://`)
	majorSuffix  = regexp.MustCompile(`^v\d+$`)

	// Documented as an example of a configuration error.
	invalidConnections = map[string]bool{"s3://my-bucket/?force_path_style=invalid": true}
)

type example struct {
	pos      string // file:line of the first line of code
	complete bool   // has a package clause
	fset     *token.FileSet
	file     *ast.File
}

// parseExample turns a fragment into a file. Statements go inside a function
// and well-known packages are imported when the fragment omits them.
func parseExample(name string, line int, code string, providers map[string]string) (*example, error) {
	e := &example{pos: fmt.Sprintf("%s:%d", name, line)}
	parse := func(src string) (*ast.File, error) {
		e.fset = token.NewFileSet()
		return parser.ParseFile(e.fset, "", src, 0)
	}
	mark := fmt.Sprintf("//line %s\n", e.pos)
	file, err := parse(mark + code)
	if err == nil {
		e.file, e.complete = file, true
		return e, nil
	}
	imports := strings.Join(importDecl.FindAllString(code, -1), "\n")
	// Keep the line count so that errors point to the documentation.
	body := importDecl.ReplaceAllStringFunc(code, func(s string) string {
		return strings.Repeat("\n", strings.Count(s, "\n"))
	})
	build := func(extra string) (*ast.File, error) {
		header := "package doc\n" + imports + "\n" + extra
		if file, err := parse(header + mark + body); err == nil {
			return file, nil
		}
		return parse(header + "func _() error {\n" + mark + body + "\nreturn nil\n}\n")
	}
	if file, err = build(""); err != nil {
		return nil, err
	}
	imported := map[string]bool{}
	for _, spec := range file.Imports {
		imported[importName(spec)] = true
	}
	extra := ""
	for _, id := range file.Unresolved {
		target := fragmentImports[id.Name]
		if target == "" {
			target = providers[id.Name]
		}
		if target != "" && !imported[id.Name] {
			imported[id.Name] = true
			extra += fmt.Sprintf("import %s %q\n", id.Name, target)
		}
	}
	e.file, err = build(extra)
	return e, err
}

func importName(spec *ast.ImportSpec) string {
	if spec.Name != nil {
		return spec.Name.Name
	}
	p, _ := strconv.Unquote(spec.Path.Value)
	if majorSuffix.MatchString(path.Base(p)) {
		p = path.Dir(p)
	}
	return path.Base(p)
}

// settings lists the literal connection strings, endpoints and credentials.
func (e *example) settings() (found [][3]string) {
	ast.Inspect(e.file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		fn, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		value, _ := strconv.Unquote(lit.Value)
		pairs := "" // Options passed as arguments cannot be evaluated here.
		if len(call.Args) > 1 {
			pairs = "extra pairs"
		}
		switch fn.Sel.Name {
		case "NewStoragerFromString", "NewServicerFromString", "NewFactoryFromString":
			found = append(found, [3]string{"connection", value, pairs})
		case "WithEndpoint", "WithCredential":
			found = append(found, [3]string{strings.ToLower(fn.Sel.Name[4:]), value, ""})
		}
		return true
	})
	return found
}

// check reports type errors. Fragments may repeat := or leave results unused.
func (e *example) check(t *testing.T, imp types.Importer) {
	files := []*ast.File{e.file}
	if !e.complete {
		vars, err := parser.ParseFile(e.fset, "vars.go", fragmentVars, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, vars)
	}
	conf := types.Config{Importer: imp, Error: func(err error) {
		if e.complete || !err.(types.Error).Soft {
			t.Error(err)
		}
	}}
	_, _ = conf.Check("doc", e.fset, files, nil)
}

// settingsProgram runs in the provider's module, which registers its factory.
// It opens storage only to detect unsupported or missing options. Placeholder
// files and accounts cause other errors, which say nothing about the example.
const settingsProgram = `package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"

	_ %q
	"github.com/rgglez/go-storage/v5/services"
	%s
)

var parsers = map[string]func(string) error{%s}

func open(conn string) error {
	switch ty, _, _ := strings.Cut(conn, ":"); ty {
	case "cephfs", "fs", "ftp", "hdfs", "ipfs":
		// These constructors create directories or need a server.
		return nil
	}
	_, err := services.NewStoragerFromString(conn)
	var unsupported services.PairUnsupportedError
	var required services.PairRequiredError
	if errors.As(err, &unsupported) || errors.As(err, &required) {
		return err
	}
	return nil
}

func main() {
	os.Setenv("HOME", os.DevNull) // Never read the user's profiles.
	var settings [][3]string
	if err := json.NewDecoder(os.Stdin).Decode(&settings); err != nil {
		panic(err)
	}
	check := func(kind, value string) error {
		if parse := parsers[kind]; parse != nil && value != "" {
			return parse(value)
		}
		return nil
	}
	result := make([]string, len(settings))
	for i, s := range settings {
		err := check(s[0], s[1])
		if s[0] == "connection" {
			var f services.Factory
			f, err = services.NewFactoryFromString(s[1])
			for _, field := range [][2]string{{"Endpoint", "endpoint"}, {"Credential", "credential"}} {
				if err != nil {
					break
				}
				if v := reflect.ValueOf(f).Elem().FieldByName(field[0]); v.IsValid() {
					err = check(field[1], v.String())
				}
			}
			if err == nil && s[2] == "" {
				err = open(s[1])
			}
		}
		if err != nil {
			result[i] = fmt.Sprint(err)
		}
	}
	json.NewEncoder(os.Stdout).Encode(result)
}
`

func TestDocumentedExamples(t *testing.T) {
	if os.Getenv("STORAGE_AUDIT_TEST") != "on" {
		t.Skip("set STORAGE_AUDIT_TEST=on to build the provider modules")
	}
	const root = "../../../"
	modules, err := filepath.Glob(root + "services/*/go.mod")
	if err != nil || len(modules) == 0 {
		t.Fatal("provider modules not found", err)
	}
	providers := map[string]string{}
	for _, mod := range modules {
		data, err := os.ReadFile(mod)
		if err != nil {
			t.Fatal(err)
		}
		line, _, _ := strings.Cut(string(data), "\n")
		providers[filepath.Base(filepath.Dir(mod))] = strings.TrimSpace(strings.TrimPrefix(line, "module "))
	}
	examples := map[string][]*example{}
	for _, pattern := range []string{"README.md", "docs/README/*.md", "docs/README/services/*.md", "services/*/README.md"} {
		files, err := filepath.Glob(root + pattern)
		if err != nil || len(files) == 0 {
			t.Fatal("documentation not found", pattern, err)
		}
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
			name := filepath.ToSlash(strings.TrimPrefix(filepath.ToSlash(file), root))
			// Fragments without a provider import belong to the page's provider.
			owner := strings.TrimSuffix(path.Base(name), ".md")
			if owner == "README" {
				owner = path.Base(path.Dir(name))
			}
			if providers[owner] == "" {
				owner = "s3"
			}
			for _, m := range goFence.FindAllSubmatchIndex(data, -1) {
				code := string(data[m[2]:m[3]])
				e, err := parseExample(name, bytes.Count(data[:m[2]], []byte("\n"))+1, code, providers)
				if err != nil {
					t.Error(err)
					continue
				}
				provider := owner
				for _, p := range providerPath.FindAllStringSubmatch(code, -1) {
					if providers[p[1]+p[2]] != "" {
						provider = p[1] + p[2]
						break
					}
				}
				examples[provider] = append(examples[provider], e)
			}
		}
	}
	for provider, list := range examples {
		provider, list := provider, list
		t.Run(provider, func(t *testing.T) {
			t.Parallel()
			checkExamples(t, root+"services/"+provider, providers[provider], list)
		})
	}
	t.Run("programs", func(t *testing.T) {
		t.Parallel()
		goCommand(t, root+"examples", nil, "vet", "-mod=readonly", "./...")
	})
}

func checkExamples(t *testing.T, dir, module string, examples []*example) {
	wanted := map[string]bool{module: true, core + "/types": true, core + "/services": true, "context": true, "io": true}
	for _, e := range examples {
		for _, spec := range e.file.Imports {
			p, _ := strconv.Unquote(spec.Path.Value)
			wanted[p] = true
		}
	}
	args := []string{"list", "-mod=readonly", "-e", "-export", "-deps", "-f", "{{if .Export}}{{.ImportPath}}\t{{.Export}}{{end}}"}
	for p := range wanted {
		args = append(args, p)
	}
	exports := map[string]string{}
	for _, line := range strings.Split(string(goCommand(t, dir, nil, args...)), "\n") {
		if p, file, ok := strings.Cut(line, "\t"); ok {
			exports[p] = file
		}
	}
	var settings [][3]string
	var positions []string
	for _, e := range examples {
		imp := importer.ForCompiler(e.fset, "gc", func(p string) (io.ReadCloser, error) {
			if exports[p] == "" {
				return nil, fmt.Errorf("package %s is not available in %s", p, module)
			}
			return os.Open(exports[p])
		})
		e.check(t, imp)
		for _, s := range e.settings() {
			settings = append(settings, s)
			positions = append(positions, e.pos)
		}
	}
	if len(settings) == 0 {
		return
	}
	// Providers without endpoints or credentials do not depend on the parsers.
	imports, parsers := "", ""
	for _, kind := range []string{"credential", "endpoint"} {
		p := "github.com/rgglez/go-storage/" + kind
		if exports[p] != "" {
			imports += fmt.Sprintf("%q\n", p)
			parsers += fmt.Sprintf("%q: func(s string) error { _, err := %s.Parse(s); return err },\n", kind, kind)
		}
	}
	src := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(src, []byte(fmt.Sprintf(settingsProgram, module, imports, parsers)), 0600); err != nil {
		t.Fatal(err)
	}
	input, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	var failures []string
	if err := json.Unmarshal(goCommand(t, dir, input, "run", "-mod=readonly", "-buildvcs=false", src), &failures); err != nil {
		t.Fatal(err)
	}
	for i, failure := range failures {
		if (failure != "") != invalidConnections[settings[i][1]] {
			t.Errorf("%s: %s %q: error %q", positions[i], settings[i][0], settings[i][1], failure)
		}
	}
}

func goCommand(t *testing.T, dir string, input []byte, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", args[0], err, stderr.Bytes())
	}
	return out
}
