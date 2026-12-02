//go:build test

package fixprroute

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"slices"
	"strings"
	"testing"
)

// guardedTypes lists the types whose values only their constructors may make,
// each with the functions allowed to build one: a decided class must never
// come with an undecided reason, and the commit IDs and PR facts it is decided
// from must have passed their checks.
var guardedTypes = map[string][]string{
	"CommitID":       {"ParseCommitID"},
	"PRFacts":        {"NewPRFacts"},
	"Classification": {"Classify", "Undecided"},
	"verdict":        {"undecided", "decided"},
}

// emptyImporter gives every import an empty package, so type checking of this
// package alone goes on past the imports it cannot resolve: the guard needs
// only the types the package declares itself.
type emptyImporter struct{}

func (emptyImporter) Import(path string) (*types.Package, error) {
	pkg := types.NewPackage(path, path[strings.LastIndex(path, "/")+1:])
	pkg.MarkComplete()
	return pkg, nil
}

// constructionViolations returns, for the files of this package, every
// composite literal of a guarded type (the zero literal T{} included) and
// every assignment to a field of one that is outside the functions allowed
// for that type. It is the guard of internal/chief/construction_test.go,
// applied to this package's types.
func constructionViolations(t *testing.T, fset *token.FileSet, files []*ast.File) []string {
	t.Helper()
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Types: map[ast.Expr]types.TypeAndValue{}}
	conf := types.Config{Importer: emptyImporter{}, Error: func(error) {}}
	_, _ = conf.Check("fixprroute", fset, files, info)
	guarded := func(typ types.Type) (string, bool) {
		if ptr, ok := typ.(*types.Pointer); ok {
			typ = ptr.Elem()
		}
		named, ok := typ.(*types.Named)
		if !ok {
			return "", false
		}
		_, ok = guardedTypes[named.Obj().Name()]
		return named.Obj().Name(), ok
	}
	var out []string
	inspect := func(root ast.Node, owner string, plainFunc bool) {
		ast.Inspect(root, func(n ast.Node) bool {
			var typeName string
			switch n := n.(type) {
			case *ast.CompositeLit:
				// The literal's type, also when the source elides it
				// ([]T{{...}}).
				if tv, ok := info.Types[n]; ok {
					if name, isGuarded := guarded(tv.Type); isGuarded {
						typeName = name
					}
				} else if id, ok := n.Type.(*ast.Ident); ok {
					if _, isGuarded := guardedTypes[id.Name]; isGuarded {
						typeName = id.Name
					}
				}
			case *ast.AssignStmt:
				for _, lhs := range n.Lhs {
					if sel, ok := lhs.(*ast.SelectorExpr); ok {
						if s := info.Selections[sel]; s != nil && s.Kind() == types.FieldVal {
							if name, ok := guarded(s.Recv()); ok {
								typeName = name
							}
						}
					}
				}
			}
			if typeName != "" && (!plainFunc || !slices.Contains(guardedTypes[typeName], owner)) {
				out = append(out, typeName+" built in "+owner+" at "+fset.Position(n.Pos()).String())
			}
			return true
		})
	}
	for _, file := range files {
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Body != nil {
					// Only a plain function may be a constructor: a method of
					// the same name is not.
					inspect(decl.Body, decl.Name.Name, decl.Recv == nil)
				}
			case *ast.GenDecl:
				inspect(decl, "a package-level declaration", false)
			}
		}
	}
	return out
}

// TestGuardedTypesAreBuiltOnlyByTheirConstructors reads the package's source
// that is not a test and finds no literal of, or assignment to a field of, a
// guarded type outside its constructor.
func TestGuardedTypesAreBuiltOnlyByTheirConstructors(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	if len(files) == 0 {
		t.Fatal("no source files read")
	}
	for _, v := range constructionViolations(t, fset, files) {
		t.Errorf("%s", v)
	}
}

// TestConstructionGuardFindsViolations runs the guard on source that makes
// each guarded type by every path but its constructors: a literal, a zero
// literal, an elided element, a pointer literal, a field assignment directly
// and through a pointer, a package-level declaration, a method named like a
// constructor, and a closure in another function. Only the constructors'
// literals are not reported, so the guard cannot pass because it reads
// nothing.
func TestConstructionGuardFindsViolations(t *testing.T) {
	t.Parallel()
	const src = `package fixprroute

type CommitID struct{ hex string }
type PRFacts struct{ number int }
type Classification struct{ undecided int }
type verdict struct{ class int }

func ParseCommitID(s string) (CommitID, error) { return CommitID{hex: s}, nil }
func NewPRFacts(n int) (PRFacts, error)          { return PRFacts{number: n}, nil }
func Classify() Classification                    { return Classification{} }
func Undecided(r int) Classification              { return Classification{undecided: r} }
func decided(c int) verdict                        { return verdict{class: c} }
func viaVerdict() verdict                          { return verdict{} }

func viaLiteral() Classification       { return Classification{undecided: 1} }
func viaZero() PRFacts                 { return PRFacts{} }
func viaElided() []CommitID            { return []CommitID{{hex: "x"}} }
func viaPointer() *PRFacts             { return &PRFacts{number: 1} }
func viaField(c Classification) Classification { c.undecided = 0; return c }
func viaPointerField(c *CommitID)      { c.hex = "x" }
func viaClosure() func() Classification { return func() Classification { return Classification{} } }

var viaVar = CommitID{hex: "x"}

type holder struct{}

func (holder) Classify() Classification { return Classification{undecided: 2} }
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "violations.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := constructionViolations(t, fset, []*ast.File{file})
	for _, want := range []string{
		"Classification built in viaLiteral at",
		"PRFacts built in viaZero at",
		"CommitID built in viaElided at",
		"PRFacts built in viaPointer at",
		"Classification built in viaField at",
		"CommitID built in viaPointerField at",
		"Classification built in viaClosure at",
		"CommitID built in a package-level declaration at",
		"Classification built in Classify at",
		"verdict built in viaVerdict at",
	} {
		if !slices.ContainsFunc(got, func(v string) bool { return strings.HasPrefix(v, want) }) {
			t.Errorf("no violation %q found: %v", want, got)
		}
	}
	if len(got) != 10 {
		t.Errorf("want exactly the 10 violations, the constructors' literals not among them, got %d: %v", len(got), got)
	}
}
