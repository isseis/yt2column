// Command testmap checks task 0140's test moves between two commits, the PR's
// merge-base and its head:
//
//	go run ./docs/tasks/0140_dev_tool_test_split/_checks/testmap <pr> <merge-base> <head>
//
// <pr> is the PR number of the plan (3, 4, or 6), which selects the PR's part
// of the destination table (table.go). It lists the top-level test functions
// (the functions whose names start with Test, TestMain included) of every
// _test.go file of the module at both commits, under the build tags test,
// race, !race, and integration, as directory and name pairs.
//
// Checks:
//
//	names   each pair of the merge-base matches exactly one pair of the head:
//	        a function the table moves, the same name in its new directory;
//	        any other, the same pair. The paired functions also have the same
//	        build constraint (their files' //go:build expressions) and the
//	        same signature, so the head runs them as the merge-base did.
//	        Pairs the head adds are listed, not failed.
//	bodies  the body of each moved function at the head equals its body at
//	        the merge-base after the allowed changes are applied to the latter:
//	        the helper renames, the field renames, and the relative path
//	        literals of table.go. Any difference
//	        left is printed and fails.
//
// Exit status: 0 when both checks pass, 1 when one fails, 2 when an input
// cannot be read (never a pass). It reads the commits only through git and
// writes nothing.
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/printer"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path"
	"sort"
	"strconv"
	"strings"
)

type fn struct {
	dir, name string
	build     string // the file's //go:build expression, "" when it has none
	signature string // the printed function type
	body      string // the printed body, comments left out
	decl      *ast.FuncDecl
	fset      *token.FileSet
}

func main() {
	if len(os.Args) != 4 {
		fail("usage: testmap <pr> <merge-base> <head>")
	}
	table, ok := moves[os.Args[1]]
	if !ok {
		fail("unknown PR %q", os.Args[1])
	}
	before, err := listFuncs(os.Args[2])
	if err != nil {
		fail("%v", err)
	}
	after, err := listFuncs(os.Args[3])
	if err != nil {
		fail("%v", err)
	}
	if len(before) == 0 || len(after) == 0 {
		fail("no test functions found")
	}

	inBefore := map[string]bool{}
	for _, f := range before {
		inBefore[f.dir+" "+f.name] = true
	}
	for key := range table {
		if !inBefore[key] {
			fail("the table moves %q, which the merge-base does not have", key)
		}
	}

	byKey := map[string][]*fn{}
	for _, f := range after {
		byKey[f.dir+" "+f.name] = append(byKey[f.dir+" "+f.name], f)
	}
	namesOK, bodiesOK := true, true
	moved := 0
	for _, b := range before {
		dir := b.dir
		if to, ok := table[b.dir+" "+b.name]; ok {
			dir = to
		}
		key := dir + " " + b.name
		if len(byKey[key]) == 0 {
			fmt.Printf("names: %s %s has no counterpart %s\n", b.dir, b.name, key)
			namesOK = false
			continue
		}
		a := byKey[key][0]
		byKey[key] = byKey[key][1:]
		if a.build != b.build || a.signature != b.signature {
			fmt.Printf("names: %s %s -> %s runs differently: build %q -> %q, signature %q -> %q\n", b.dir, b.name, dir, b.build, a.build, b.signature, a.signature)
			namesOK = false
		}
		if dir == b.dir {
			continue
		}
		moved++
		want := normalize(b)
		if want != a.body {
			fmt.Printf("bodies: %s %s -> %s differs after the allowed changes:\n%s", b.dir, b.name, dir, lineDiff(want, a.body))
			bodiesOK = false
		}
	}
	var added []string
	for key, rest := range byKey {
		for range rest {
			added = append(added, key)
		}
	}
	sort.Strings(added)
	for _, key := range added {
		fmt.Printf("added: %s\n", key)
	}
	fmt.Printf("functions: %d at the merge-base, %d at the head, %d moved\n", len(before), len(after), moved)
	status := 0
	for _, c := range []struct {
		name string
		ok   bool
	}{{"names", namesOK}, {"bodies", bodiesOK}} {
		if c.ok {
			fmt.Println("PASS " + c.name)
		} else {
			fmt.Println("FAIL " + c.name)
			status = 1
		}
	}
	os.Exit(status)
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "ERROR: "+format+"\n", args...)
	os.Exit(2)
}

// listFuncs returns the top-level test functions of the _test.go files of rev
// that some combination of the build tags includes.
func listFuncs(rev string) ([]*fn, error) {
	out, err := exec.Command("git", "ls-tree", "-r", "-z", "--full-tree", rev+"^{commit}").Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-tree %s: %w", rev, err)
	}
	type entry struct{ oid, path string }
	var files []entry
	for _, rec := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		meta, p, ok := strings.Cut(rec, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 {
			return nil, fmt.Errorf("unreadable ls-tree record %q", rec)
		}
		if fields[1] != "blob" || !strings.HasSuffix(p, "_test.go") || ignored(p) {
			continue
		}
		files = append(files, entry{fields[2], p})
	}
	cmd := exec.Command("git", "cat-file", "--batch")
	var in bytes.Buffer
	for _, f := range files {
		in.WriteString(f.oid + "\n")
	}
	cmd.Stdin = &in
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git cat-file: %w", err)
	}
	r := bufio.NewReader(bytes.NewReader(raw))
	var funcs []*fn
	for _, f := range files {
		header, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		fields := strings.Fields(header)
		if len(fields) != 3 || fields[0] != f.oid || fields[1] != "blob" {
			return nil, fmt.Errorf("unexpected cat-file header %q for %s", header, f.path)
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, err
		}
		data := make([]byte, size+1)
		if _, err := io.ReadFull(r, data); err != nil {
			return nil, err
		}
		fset := token.NewFileSet()
		af, err := parser.ParseFile(fset, f.path, data[:size], parser.ParseComments)
		if err != nil {
			return nil, err
		}
		expr, err := buildExpr(af)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.path, err)
		}
		if !included(expr) {
			continue
		}
		build := ""
		if expr != nil {
			build = expr.String()
		}
		for _, d := range af.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || !strings.HasPrefix(fd.Name.Name, "Test") {
				continue
			}
			funcs = append(funcs, &fn{
				dir: path.Dir(f.path), name: fd.Name.Name, build: build,
				signature: strings.TrimSuffix(print(fset, fd.Type), "\n"), body: print(fset, fd.Body), decl: fd, fset: fset,
			})
		}
	}
	return funcs, nil
}

// ignored reports whether go ignores the path: an element that starts with
// "." or "_", or a testdata directory.
func ignored(p string) bool {
	for _, el := range strings.Split(path.Dir(p), "/") {
		if strings.HasPrefix(el, ".") || strings.HasPrefix(el, "_") || el == "testdata" {
			return true
		}
	}
	return false
}

// buildExpr returns the file's //go:build expression, or nil when it has none.
func buildExpr(f *ast.File) (constraint.Expr, error) {
	var expr constraint.Expr
	for _, cg := range f.Comments {
		if cg.Pos() > f.Package {
			break
		}
		for _, c := range cg.List {
			if constraint.IsGoBuild(c.Text) {
				e, err := constraint.Parse(c.Text)
				if err != nil {
					return nil, err
				}
				expr = e
			}
		}
	}
	return expr, nil
}

// included reports whether the build expression (nil for none) is satisfied
// by some combination of the tags test, race, and integration on darwin,
// linux, or js/wasm.
func included(expr constraint.Expr) bool {
	if expr == nil {
		return true
	}
	for _, goos := range []string{"darwin", "linux", "js"} {
		for mask := 0; mask < 8; mask++ {
			tags := map[string]bool{goos: true, "gc": true}
			if goos != "js" {
				tags["unix"] = true
			} else {
				tags["wasm"] = true
			}
			for i, t := range []string{"test", "race", "integration"} {
				if mask&(1<<i) != 0 {
					tags[t] = true
				}
			}
			if expr.Eval(func(tag string) bool { return tags[tag] }) {
				return true
			}
		}
	}
	return false
}

func print(fset *token.FileSet, n ast.Node) string {
	var b bytes.Buffer
	if err := printer.Fprint(&b, fset, n); err != nil {
		fail("print: %v", err)
	}
	return b.String() + "\n"
}

// normalize returns the merge-base body of f with the allowed changes applied.
// One visitor handles every depth: a plain identifier is renamed by renames, a
// selector's name and a composite literal's identifier key by the function's
// fieldRenames (never a plain identifier), and a string literal by
// relativePaths.
func normalize(f *fn) string {
	fields := fieldRenames[f.name]
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			if to, ok := fields[n.Sel.Name]; ok {
				n.Sel.Name = to
			}
			ast.Inspect(n.X, visit)
			return false
		case *ast.KeyValueExpr:
			if id, ok := n.Key.(*ast.Ident); ok {
				if to, ok := fields[id.Name]; ok {
					id.Name = to
				}
			} else {
				ast.Inspect(n.Key, visit)
			}
			ast.Inspect(n.Value, visit)
			return false
		case *ast.BasicLit:
			if n.Kind == token.STRING {
				if to, ok := relativePaths[n.Value]; ok {
					n.Value = to
				}
			}
		case *ast.Ident:
			if to, ok := renames[n.Name]; ok {
				n.Name = to
			}
		}
		return true
	}
	ast.Inspect(f.decl.Body, visit)
	return print(f.fset, f.decl.Body)
}

// lineDiff prints the lines of want and got that are not in the other, in a
// form a human reads.
func lineDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	count := func(lines []string) map[string]int {
		m := map[string]int{}
		for _, l := range lines {
			m[l]++
		}
		return m
	}
	cw, cg := count(w), count(g)
	var b strings.Builder
	for _, l := range w {
		if cg[l] > 0 {
			cg[l]--
			continue
		}
		b.WriteString("  - " + strconv.Quote(l) + "\n")
	}
	for _, l := range g {
		if cw[l] > 0 {
			cw[l]--
			continue
		}
		b.WriteString("  + " + strconv.Quote(l) + "\n")
	}
	return b.String()
}
