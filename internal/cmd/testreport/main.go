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

// Command testreport builds and tests modules and reports what passed, failed
// and was skipped, with the reasons, and which storage operations ran.
//
//	testreport [-out dir] [module directory...]   test modules (default: all)
//	testreport -merge dir                         join results from other runs
//
// Run from the repository root. The exit status is 1 if anything failed or a
// module has no result.
package main

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// result is what one module reports. Detail holds the output of a failure or
// the reason of a skip.
type result struct {
	Module      string
	Passed      int
	Failed      []outcome
	Skipped     []outcome
	Executed    []string // enabled operations whose implementation was called
	NotExecuted []string
}

type outcome struct{ Name, Detail string }

type event struct{ Action, Package, ImportPath, Test, Output string }

var (
	marker     = regexp.MustCompile(`^\s*(=== |--- )`)
	sourceLine = regexp.MustCompile(`^\s*[\w.-]+\.go:\d+: `)
)

// parse reads the output of go test -json.
func parse(r io.Reader, res *result) error {
	type key struct{ pkg, test string }
	output := map[key][]string{}
	failed := map[string]bool{} // packages with a failed test
	dec := json.NewDecoder(r)
	for {
		var e event
		if err := dec.Decode(&e); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		if e.Package == "" { // Build events only have an import path.
			e.Package, _, _ = strings.Cut(e.ImportPath, " ")
		}
		k := key{e.Package, e.Test}
		name := strings.TrimSpace(e.Package + " " + e.Test)
		switch e.Action {
		case "output", "build-output":
			if !marker.MatchString(e.Output) {
				output[k] = append(output[k], e.Output)
			}
		case "pass":
			if e.Test != "" {
				res.Passed++
			}
		case "skip":
			if e.Test != "" {
				reason := "no reason given"
				if out := output[k]; len(out) > 0 {
					reason = strings.TrimSpace(sourceLine.ReplaceAllString(out[len(out)-1], ""))
				}
				res.Skipped = append(res.Skipped, outcome{name, reason})
			}
		case "fail":
			// A package without failed tests did not build, panicked or timed out.
			if e.Test != "" || !failed[e.Package] {
				res.Failed = append(res.Failed, outcome{name, tail(strings.Join(output[k], ""))})
			}
			failed[e.Package] = true
		}
	}
}

// tail keeps the end of a long output.
func tail(s string) string {
	const limit = 4000
	s = strings.TrimSpace(s)
	if len(s) > limit {
		s = "[...]" + strings.ToValidUTF8(s[len(s)-limit:], "")
	}
	return s
}

// enabled lists the operations of a provider according to the API matrix.
func enabled(root, provider string) (ops []string, err error) {
	f, err := os.Open(filepath.Join(root, "docs", "README", "API-MATRIX.csv"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, err
	}
	col := map[string]int{}
	for i, name := range rows[0] {
		col[name] = i
	}
	for _, row := range rows[1:] {
		if row[col["provider"]] == provider && row[col["meta"]] == "true" {
			ops = append(ops, row[col["receiver"]]+"."+row[col["operation"]])
		}
	}
	return ops, nil
}

// executed finds the generated methods that reached their last statement,
// which calls the implementation. Rejected options do not count.
func executed(source string, profile io.Reader) (map[string]bool, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, source, nil, 0)
	if err != nil {
		return nil, err
	}
	type span struct{ startLine, startCol, endLine, endCol int }
	var hits []span
	lines := bufio.NewScanner(profile)
	for lines.Scan() {
		_, block, ok := strings.Cut(lines.Text(), "/"+filepath.Base(source)+":")
		var s span
		var statements, count int
		if !ok {
			continue
		}
		if _, err := fmt.Sscanf(block, "%d.%d,%d.%d %d %d", &s.startLine, &s.startCol, &s.endLine, &s.endCol, &statements, &count); err != nil {
			return nil, fmt.Errorf("coverage block %q: %w", block, err)
		}
		if count > 0 {
			hits = append(hits, s)
		}
	}
	if err := lines.Err(); err != nil {
		return nil, err
	}
	methods := map[string]bool{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || fn.Body == nil || len(fn.Body.List) == 0 {
			continue
		}
		star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		last := fset.Position(fn.Body.List[len(fn.Body.List)-1].Pos())
		for _, s := range hits {
			if (s.startLine < last.Line || s.startLine == last.Line && s.startCol <= last.Column) &&
				(s.endLine > last.Line || s.endLine == last.Line && s.endCol > last.Column) {
				methods[star.X.(*ast.Ident).Name+"."+strings.TrimSuffix(fn.Name.Name, "WithContext")] = true
				break
			}
		}
	}
	return methods, nil
}

func test(root, module string) (res result, err error) {
	res.Module = module
	dir := filepath.Join(root, filepath.FromSlash(module))
	build := exec.Command("go", "build", "-mod=readonly", "./...")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		res.Failed = append(res.Failed, outcome{"go build", tail(string(out) + "\n" + err.Error())})
		return res, nil
	}

	tmp, err := os.MkdirTemp("", "testreport")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(tmp)
	profile := filepath.Join(tmp, "coverage.txt")
	args := []string{"test", "-mod=readonly", "-race", "-count=1", "-timeout=30m", "-json"}
	provider, isService := strings.CutPrefix(module, "services/")
	if isService {
		args = append(args, "-covermode=atomic", "-coverpkg=.", "-coverprofile="+profile)
	}
	cmd := exec.Command("go", append(args, "./...")...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, runErr := cmd.Output()
	if err := parse(bytes.NewReader(out), &res); err != nil {
		return res, fmt.Errorf("%s: %w: %s", module, err, tail(stderr.String()))
	}
	if runErr != nil && len(res.Failed) == 0 {
		res.Failed = append(res.Failed, outcome{"go test", tail(stderr.String() + "\n" + runErr.Error())})
	}
	if !isService {
		return res, nil
	}

	ops, err := enabled(root, provider)
	if err != nil || len(ops) == 0 {
		return res, err
	}
	methods := map[string]bool{}
	if f, err := os.Open(profile); err == nil {
		methods, err = executed(filepath.Join(dir, "generated.go"), f)
		f.Close()
		if err != nil {
			return res, err
		}
	} else if len(res.Failed) == 0 {
		return res, err
	}
	for _, op := range ops {
		if methods[op] {
			res.Executed = append(res.Executed, op)
		} else {
			res.NotExecuted = append(res.NotExecuted, op)
		}
	}
	return res, nil
}

// render writes the report in Markdown and tells whether everything passed.
func render(w io.Writer, results []result, expected []string) bool {
	ok := true
	found := map[string]bool{}
	fmt.Fprint(w, "## Test report\n\n| Module | Result | Passed | Failed | Skipped | Operations executed |\n|---|---|---:|---:|---:|---:|\n")
	for _, r := range results {
		found[r.Module] = true
		state, ops := "Passed", "—"
		if len(r.Failed) > 0 {
			state, ok = "**Failed**", false
		} else if r.Passed == 0 {
			state = "No tests ran"
		}
		if n := len(r.Executed) + len(r.NotExecuted); n > 0 {
			ops = fmt.Sprintf("%d of %d", len(r.Executed), n)
		}
		fmt.Fprintf(w, "| %s | %s | %d | %d | %d | %s |\n", r.Module, state, r.Passed, len(r.Failed), len(r.Skipped), ops)
	}
	for _, module := range expected {
		if !found[module] {
			ok = false
			fmt.Fprintf(w, "| %s | **No result** | — | — | — | — |\n", module)
		}
	}

	section := func(title string, body func(result)) {
		var printed bool
		for _, r := range results {
			if title == "Failures" && len(r.Failed) == 0 || title == "Skipped tests" && len(r.Skipped) == 0 ||
				title == "Enabled operations not executed" && len(r.NotExecuted) == 0 {
				continue
			}
			if !printed {
				fmt.Fprintf(w, "\n### %s\n\n", title)
				printed = true
			}
			body(r)
		}
	}
	section("Failures", func(r result) {
		for _, f := range r.Failed {
			fmt.Fprintf(w, "**%s**: %s\n\n", r.Module, f.Name)
			for _, line := range strings.Split(f.Detail, "\n") {
				fmt.Fprintf(w, "    %s\n", strings.TrimRight(line, "\r"))
			}
			fmt.Fprintln(w)
		}
	})
	section("Skipped tests", func(r result) {
		byReason := map[string][]string{}
		for _, s := range r.Skipped {
			byReason[s.Detail] = append(byReason[s.Detail], "`"+s.Name[strings.LastIndex(s.Name, " ")+1:]+"`")
		}
		reasons := make([]string, 0, len(byReason))
		for reason := range byReason {
			reasons = append(reasons, reason)
		}
		sort.Strings(reasons)
		for _, reason := range reasons {
			fmt.Fprintf(w, "- **%s**: %s (%d): %s\n", r.Module, reason, len(byReason[reason]), strings.Join(byReason[reason], ", "))
		}
	})
	section("Enabled operations not executed", func(r result) {
		fmt.Fprintf(w, "- **%s**: %s\n", r.Module, strings.Join(r.NotExecuted, ", "))
	})
	return ok
}

// modules lists every directory with a go.mod that Git tracks.
func modules(root string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "go.mod", "*/go.mod")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, file := range strings.Fields(string(out)) {
		dirs = append(dirs, strings.TrimSuffix(strings.TrimSuffix(file, "go.mod"), "/"))
	}
	for i := range dirs {
		if dirs[i] == "" {
			dirs[i] = "."
		}
	}
	return dirs, nil
}

func run() (bool, error) {
	out := flag.String("out", "", "also write the results to this directory")
	merge := flag.String("merge", "", "report the results found in this directory")
	list := flag.Bool("list", false, "print the module directories as a JSON array")
	flag.Parse()

	expected, err := modules(".")
	if err != nil {
		return false, err
	}
	if *list {
		return true, json.NewEncoder(os.Stdout).Encode(expected)
	}
	var results []result
	if *merge != "" {
		files, err := filepath.Glob(filepath.Join(*merge, "*.json"))
		if err != nil {
			return false, err
		}
		for _, name := range files {
			data, err := os.ReadFile(name)
			if err != nil {
				return false, err
			}
			var r result
			if err := json.Unmarshal(data, &r); err != nil {
				return false, fmt.Errorf("%s: %w", name, err)
			}
			results = append(results, r)
		}
	} else {
		if flag.NArg() > 0 {
			expected = flag.Args()
		}
		for _, module := range expected {
			fmt.Fprintln(os.Stderr, "testing", module)
			r, err := test(".", module)
			if err != nil {
				return false, err
			}
			results = append(results, r)
			if *out == "" {
				continue
			}
			data, err := json.MarshalIndent(r, "", "  ")
			if err != nil {
				return false, err
			}
			if err := os.MkdirAll(*out, 0o755); err != nil {
				return false, err
			}
			name := strings.ReplaceAll(strings.Replace(module, ".", "root", 1), "/", "-") + ".json"
			if err := os.WriteFile(filepath.Join(*out, name), data, 0o644); err != nil {
				return false, err
			}
		}
	}
	slices.SortFunc(results, func(a, b result) int { return strings.Compare(a.Module, b.Module) })

	var report bytes.Buffer
	ok := render(&report, results, expected)
	if _, err := os.Stdout.Write(report.Bytes()); err != nil {
		return false, err
	}
	if summary := os.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
		f, err := os.OpenFile(summary, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return false, err
		}
		defer f.Close()
		if _, err := f.Write(report.Bytes()); err != nil {
			return false, err
		}
	}
	return ok, nil
}

func main() {
	ok, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "testreport:", err)
	}
	if !ok || err != nil {
		os.Exit(1)
	}
}
