// Temporary script of task 0141: list, for every test file of the module that
// builds on this platform with the test tag, the top-level test functions it
// declares (Test and Fuzz functions, the ones a test binary runs).
//
// Usage (from the repository root): go run <this file>
//
// Output, one line per function, tab-separated and sorted:
//
//	<import path> <package directory> <file path from the root> <function>
//
// It reads the file lists from `go list -tags test -json ./...`, so a file
// excluded by a build constraint is not listed. measure.sh compares the result
// with each test binary's -test.list and stops when they differ. Any failure
// exits non-zero with nothing on standard output.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type pkg struct {
	ImportPath   string
	Dir          string
	TestGoFiles  []string
	XTestGoFiles []string
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "listtests: FAIL:", err)
		os.Exit(1)
	}
}

func run() error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	out, err := exec.Command("go", "list", "-tags", "test", "-json", "./...").Output()
	if err != nil {
		return fmt.Errorf("go list: %w", err)
	}
	var lines []string
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p pkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return fmt.Errorf("go list output: %w", err)
		}
		rel, err := filepath.Rel(root, p.Dir)
		if err != nil || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("package %s is outside the root", p.ImportPath)
		}
		for _, f := range append(append([]string{}, p.TestGoFiles...), p.XTestGoFiles...) {
			names, err := topLevelTests(filepath.Join(p.Dir, f))
			if err != nil {
				return err
			}
			for _, n := range names {
				lines = append(lines, strings.Join([]string{p.ImportPath, rel, filepath.Join(rel, f), n}, "\t"))
			}
		}
	}
	if len(lines) == 0 {
		return errors.New("no test function found")
	}
	sort.Strings(lines)
	fmt.Println(strings.Join(lines, "\n"))
	return nil
}

// topLevelTests returns the Test and Fuzz functions of one file, by the
// naming rule of the testing package: the prefix followed by the end of the
// name or a character that is not a lower-case letter, with one parameter
// and no receiver or result.
func topLevelTests(path string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv != nil || fd.Type.Params.NumFields() != 1 || fd.Type.Results.NumFields() != 0 {
			continue
		}
		for _, prefix := range []string{"Test", "Fuzz"} {
			if isTestName(fd.Name.Name, prefix) && fd.Name.Name != "TestMain" {
				names = append(names, fd.Name.Name)
			}
		}
	}
	return names, nil
}

func isTestName(name, prefix string) bool {
	rest, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return false
	}
	if rest == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return !unicode.IsLower(r)
}
