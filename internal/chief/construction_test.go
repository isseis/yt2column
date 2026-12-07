//go:build test

package chief

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// guardedTypes lists the types whose values only a constructor may make (the
// types that write to Herdr or git, or decide where), each with the functions
// allowed to build one. A type is added in the change that adds it.
var guardedTypes = map[string][]string{
	"TaskSpace":        {"NewTaskSpace"},
	"WorkspaceMaker":   {"NewWorkspaceMaker"},
	"RemovalCandidate": {"newRemovalCandidate"},
	"WorkspaceCloser":  {"newWorkspaceCloser"},
	// The status table chooses behavior by these declared values, so only
	// the reader that declares them may make one.
	"displayUnit": {"sanitizeUnits"},
	"tabLabel":    {"parseTabList"},
	// A main row is classified by the identification's declared kind, so only
	// the identification may make one.
	"mainTaskResult": {"identifyMainTask"},
	// A PR's head decides whether and where /mergemain is sent, so only the
	// parser of a full commit ID may make one.
	"CommitID": {"ParseCommitID"},
	// The staff row carries a validated model ID pattern, so only its
	// constructor may make one.
	"StaffRoute": {"newStaffRoute"},
	// StaffPaneCheck decides whether chief excludes a pane from candidates or
	// blocks sending, so only checkStaffPane may make one.
	"StaffPaneCheck": {"checkStaffPane"},
	// A staff caller is what the ancestry check passed, and staff writes its
	// records and sends only for one, so only the three checks may make one.
	"staffCaller": {"identifyStaffCaller", "checkStaffNextCaller", "checkStaffReleaseCaller"},
	// The workflow is declared in one place, so only that declaration may
	// make its definition, steps, and transitions.
	"StaffWorkflow": {"runprWorkflow"},
	"StepSpec":      {"runprWorkflow"},
	"Transition":    {"runprWorkflow"},
	// staff's writer refuses the staff pane and the other workspaces only as
	// its constructor set it, and staff's recorder writes the assignment it
	// was made for.
	"StaffPaneWriter":   {"NewStaffPaneWriter"},
	"staffSendRecorder": {"newStaffSendRecorder"},
}

// emptyImporter gives every import an empty package, so type checking of
// this package alone goes on past the imports it cannot resolve: the guard
// needs only the types the package declares itself.
type emptyImporter struct{}

func (emptyImporter) Import(path string) (*types.Package, error) {
	name := path[strings.LastIndex(path, "/")+1:]
	pkg := types.NewPackage(path, name)
	pkg.MarkComplete()
	return pkg, nil
}

// constructionViolations returns, for the files of one package, every
// composite literal of a guarded type (the zero literal T{} included) and
// every assignment to a field of one that is outside the functions allowed
// for that type.
func constructionViolations(t *testing.T, fset *token.FileSet, files []*ast.File) []string {
	t.Helper()
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Types: map[ast.Expr]types.TypeAndValue{}}
	conf := types.Config{Importer: emptyImporter{}, Error: func(error) {}}
	_, _ = conf.Check("chief", fset, files, info)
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
		file, err := parser.ParseFile(fset, filepath.Join(".", name), nil, 0)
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

// TestConstructionGuardFindsViolations runs the guard on source that breaks
// it, so the guard cannot pass because it reads nothing.
func TestConstructionGuardFindsViolations(t *testing.T) {
	t.Parallel()
	const src = `package chief

type TaskSpace struct{ path string }

func NewTaskSpace() TaskSpace { return TaskSpace{path: "ok"} }

func viaLiteral() TaskSpace { return TaskSpace{path: "x"} }

func viaZero() TaskSpace { return TaskSpace{} }

func viaField(s TaskSpace) TaskSpace { s.path = "x"; return s }

func viaPointer(s *TaskSpace) { s.path = "x" }

var viaVar = TaskSpace{path: "x"}

var viaElided = []TaskSpace{{path: "x"}}

type other struct{}

func (other) NewTaskSpace() TaskSpace { return TaskSpace{path: "x"} }
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "violations.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := constructionViolations(t, fset, []*ast.File{file})
	for _, fn := range []string{"viaLiteral", "viaZero", "viaField", "viaPointer", "a package-level declaration"} {
		if !slices.ContainsFunc(got, func(v string) bool { return strings.Contains(v, "built in "+fn+" at") }) {
			t.Errorf("no violation found in %s: %v", fn, got)
		}
	}
	// Both package-level declarations (a plain and an elided literal) count.
	if n := strings.Count(strings.Join(got, "\n"), "built in a package-level declaration at"); n != 2 {
		t.Errorf("want 2 package-level violations, got %d: %v", n, got)
	}
	if n := strings.Count(strings.Join(got, "\n"), "built in NewTaskSpace at"); n != 1 {
		t.Errorf("want exactly the method named like the constructor reported, got %d: %v", n, got)
	}
}

// TestConstructionGuardCoversDeclaredValues runs the guard on source that
// makes a type whose declared value the status table chooses behavior by, in
// its maker and outside it: only the one outside is reported.
func TestConstructionGuardCoversDeclaredValues(t *testing.T) {
	t.Parallel()
	const src = `package chief

type unitKind int

type displayUnit struct {
	text string
	kind unitKind
}

func sanitizeUnits() []displayUnit { return []displayUnit{{text: "a", kind: 1}} }

func forged() displayUnit { return displayUnit{text: "a"} }

type tabLabel struct {
	text     string
	hasLabel bool
}

func parseTabList() tabLabel { return tabLabel{text: "a", hasLabel: true} }

func forgedLabel(l tabLabel) tabLabel { l.hasLabel = true; return l }
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "declared.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := constructionViolations(t, fset, []*ast.File{file})
	if len(got) != 2 || !strings.HasPrefix(got[0], "displayUnit built in forged at") || !strings.HasPrefix(got[1], "tabLabel built in forgedLabel at") {
		t.Errorf("want only forged and forgedLabel reported, got %v", got)
	}
}

// TestConstructionGuardCoversCommitID runs the guard on source that makes a
// CommitID by every path but its parser: a literal, an elided element, a
// pointer literal, a field assignment, a method, and a closure in another
// function; only the parser's is not reported.
func TestConstructionGuardCoversCommitID(t *testing.T) {
	t.Parallel()
	const src = `package chief

type CommitID struct{ hex string }

func ParseCommitID(s string) (CommitID, error) { return CommitID{hex: s}, nil }

func viaLiteral() CommitID { return CommitID{hex: "x"} }

func viaElided() []CommitID { return []CommitID{{hex: "x"}} }

func viaPointer() *CommitID { return &CommitID{hex: "x"} }

func viaField(c *CommitID) { c.hex = "x" }

func viaClosure() func() CommitID { return func() CommitID { return CommitID{} } }

type holder struct{}

func (holder) viaMethod() CommitID { return CommitID{hex: "x"} }
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "commit.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := constructionViolations(t, fset, []*ast.File{file})
	for _, fn := range []string{"viaLiteral", "viaElided", "viaPointer", "viaField", "viaClosure", "viaMethod"} {
		if !slices.ContainsFunc(got, func(v string) bool { return strings.HasPrefix(v, "CommitID built in "+fn+" at") }) {
			t.Errorf("no violation found in %s: %v", fn, got)
		}
	}
	if slices.ContainsFunc(got, func(v string) bool { return strings.Contains(v, "built in ParseCommitID at") }) {
		t.Errorf("the parser itself is reported: %v", got)
	}
}
