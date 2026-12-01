//go:build test

package devguard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/godepstest"
)

func TestDecideHasNoProtocolOrInstallTarget(t *testing.T) {
	t.Parallel()
	root, err := godepstest.Root()
	if err != nil {
		t.Fatalf("godepstest.Root(): %v", err)
	}

	// Verify no non-test Go file under internal/decide declares Protocol.
	decideDir := filepath.Join(root, "internal", "decide")
	entries, err := os.ReadDir(decideDir)
	if err != nil {
		t.Fatalf("readdir internal/decide: %v", err)
	}
	fset := token.NewFileSet()
	fileCount := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		fileCount++
		f, err := parser.ParseFile(fset, filepath.Join(decideDir, name), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range f.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gd.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, ident := range vs.Names {
					if ident.Name == "Protocol" {
						t.Errorf("internal/decide/%s declares Protocol; decide must have no protocol number", name)
					}
				}
			}
		}
	}
	if fileCount == 0 {
		t.Fatal("found no Go files in internal/decide")
	}

	// Verify Makefile has no install-decide target.
	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	targetRe := regexp.MustCompile(`(?m)^install-decide\s*:`)
	if targetRe.Match(makefile) {
		t.Error("Makefile declares install-decide target; decide is not an installed tool")
	}
}
