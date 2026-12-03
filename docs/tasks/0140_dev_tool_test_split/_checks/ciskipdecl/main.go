// Command ciskipdecl checks, between two commits, that the change to
// internal/ciskip touches only the declarations the plan allows:
//
//	go run ./docs/tasks/0140_dev_tool_test_split/_checks/ciskipdecl <merge-base> <head>
//
// It parses every non-test Go file of internal/ciskip at both commits, pairs
// the top-level declarations by key, and lists the declarations that were
// changed, removed, or added. Check scope: every changed or removed
// declaration is in the allowed list, and exactly one declaration was added,
// a function named loadPackageDirs.
//
// A declaration's key is "func Name" (with the receiver type for a method),
// "type Name" (every type of a type block on its own), or "const|var FirstName"
// for the first name of a block. Test
// files (_test.go and test_helpers*.go) are out of scope. Exit status: 0
// pass, 1 fail, 2 an input cannot be read.
package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"os/exec"
	"sort"
	"strings"
)

const dir = "internal/ciskip"

// allowedChanged lists the declarations the three changes of design 3.6 touch.
// A const block is keyed by its first name: ReasonUnspecified is the Reason
// block, ghHostname the block that holds the test job names, and
// defaultGitMaxOutput the block of the default limits.
var allowedChanged = map[string]bool{
	"func isNonCodePath":        true,
	"func classifyParentDiff":   true,
	"func validateDepDirsFile":  true,
	"type Input":                true,
	"func Evaluator.Evaluate":   true,
	"const ReasonUnspecified":   true,
	"const ghHostname":          true,
	"var requiredJobNames":      true,
	"type evalLimits":           true,
	"func defaultLimits":        true,
	"const defaultGitMaxOutput": true,
}

const allowedAdded = "func loadPackageDirs"

func main() {
	if len(os.Args) != 3 {
		fail(2, "usage: ciskipdecl <merge-base> <head>")
	}
	before, err := decls(os.Args[1])
	if err != nil {
		fail(2, "%v", err)
	}
	after, err := decls(os.Args[2])
	if err != nil {
		fail(2, "%v", err)
	}
	if len(before) == 0 || len(after) == 0 {
		fail(2, "no declarations found")
	}

	var touched, added []string
	for k, src := range before {
		if got, ok := after[k]; !ok || got != src {
			touched = append(touched, k)
		}
	}
	for k := range after {
		if _, ok := before[k]; !ok {
			added = append(added, k)
		}
	}
	sort.Strings(touched)
	sort.Strings(added)

	failed := false
	for _, k := range touched {
		status := "ok"
		if !allowedChanged[k] {
			status, failed = "NOT ALLOWED", true
		}
		fmt.Printf("touched: %s (%s)\n", k, status)
	}
	for _, k := range added {
		status := "ok"
		if k != allowedAdded {
			status, failed = "NOT ALLOWED", true
		}
		fmt.Printf("added: %s (%s)\n", k, status)
	}
	if len(added) != 1 {
		fmt.Printf("added: %d declarations, want exactly 1\n", len(added))
		failed = true
	}
	if failed {
		fmt.Println("FAIL scope")
		os.Exit(1)
	}
	fmt.Println("PASS scope")
}

func decls(commit string) (map[string]string, error) {
	out, err := exec.Command("git", "ls-tree", "-r", "--name-only", commit, dir+"/").Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-tree %s: %w", commit, err)
	}
	result := map[string]string{}
	for _, name := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		base := name[strings.LastIndex(name, "/")+1:]
		if !strings.HasSuffix(base, ".go") || strings.HasSuffix(base, "_test.go") || strings.HasPrefix(base, "test_helpers") {
			continue
		}
		src, err := exec.Command("git", "show", commit+":"+name).Output()
		if err != nil {
			return nil, fmt.Errorf("git show %s:%s: %w", commit, name, err)
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, src, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		for _, d := range file.Decls {
			// Each type of a type block is its own declaration, so a type
			// added to an allowed block is still an added declaration.
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.TYPE {
				for _, spec := range g.Specs {
					if err := add(result, fset, name, "type "+spec.(*ast.TypeSpec).Name.Name, spec); err != nil {
						return nil, err
					}
				}
				continue
			}
			key, ok := keyOf(d)
			if !ok {
				continue
			}
			if err := add(result, fset, name, key, d); err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}

func add(result map[string]string, fset *token.FileSet, name, key string, node ast.Node) error {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, node); err != nil {
		return err
	}
	if _, dup := result[key]; dup {
		return fmt.Errorf("%s: duplicate declaration key %q", name, key)
	}
	result[key] = buf.String()
	return nil
}

func keyOf(d ast.Decl) (string, bool) {
	switch d := d.(type) {
	case *ast.FuncDecl:
		if d.Recv != nil && len(d.Recv.List) == 1 {
			t := d.Recv.List[0].Type
			if s, ok := t.(*ast.StarExpr); ok {
				t = s.X
			}
			if id, ok := t.(*ast.Ident); ok {
				return "func " + id.Name + "." + d.Name.Name, true
			}
		}
		return "func " + d.Name.Name, true
	case *ast.GenDecl:
		if d.Tok == token.IMPORT || len(d.Specs) == 0 {
			return "", false
		}
		switch s := d.Specs[0].(type) {
		case *ast.TypeSpec:
			return "type " + s.Name.Name, true
		case *ast.ValueSpec:
			return d.Tok.String() + " " + s.Names[0].Name, true
		}
	}
	return "", false
}

func fail(code int, format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(code)
}
