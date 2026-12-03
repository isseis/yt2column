//go:build test

// Package sentineltestutil counts the exported sentinel errors a package
// declares in its Go source, so the guard tests of several packages share one
// definition of what they count.
package sentineltestutil

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// ExportedErrNames returns the names of the package-level var and const
// declarations in the Go files of dir that are exported and start with "Err",
// sorted. A file whose name ends in _test.go, a subdirectory, an unexported
// name, and an exported name that does not start with "Err" are not counted; a
// file that carries a build constraint is counted when its name does not end in
// _test.go. It fails the test and stops when it cannot read dir, cannot read a
// file, or cannot parse one as Go source, so a guard never passes on a package
// it could not read.
func ExportedErrNames(t testing.TB, dir string) []string {
	t.Helper()
	names, err := exportedErrNames(dir)
	if err != nil {
		t.Fatalf("count exported sentinel errors in %s: %v", dir, err)
	}
	return names
}

// exportedErrNames returns the sorted exported sentinel names declared in the
// Go files of dir, or the first read or parse error. It is separate from
// ExportedErrNames so its error path can be tested without failing the test
// that tests it.
func exportedErrNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read package directory: %w", err)
	}
	var names []string
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		names = append(names, exportedErrNamesInFile(file)...)
	}
	slices.Sort(names)
	return names, nil
}

// exportedErrNamesInFile returns the package-level var and const identifiers of
// file that are exported and start with "Err".
func exportedErrNamesInFile(file *ast.File) []string {
	var names []string
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || (gen.Tok != token.VAR && gen.Tok != token.CONST) {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, name := range value.Names {
				if ast.IsExported(name.Name) && strings.HasPrefix(name.Name, "Err") {
					names = append(names, name.Name)
				}
			}
		}
	}
	return names
}
