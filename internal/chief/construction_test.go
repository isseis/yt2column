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
	// The text above a question is untrusted and shown only, so only its
	// reader may make one.
	"aboveText": {"readAboveText"},
	"tabLabel":  {"parseTabList"},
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
	// records and sends only for one, so only the checks may make one.
	"staffCaller": {"checkStaffCaller", "identifyStaffCaller", "checkStaffNextCaller", "checkStaffReleaseCaller"},
	// The workflow is declared in one place, so only that declaration may
	// make its definition, steps, and transitions.
	"StaffWorkflow": {"runprWorkflow"},
	"StepSpec":      {"runprWorkflow"},
	"Transition":    {"runprWorkflow"},
	"stepDisplay":   {"runprWorkflow"},
	// staff's writer refuses the staff pane and the other workspaces only as
	// its constructor set it, and staff's recorders keep the assignment or the
	// pane they were made for.
	"StaffPaneWriter":    {"NewStaffPaneWriter"},
	"staffRelayRecorder": {"newStaffRelayRecorder"},
	"staffSendRecorder":  {"newStaffSendRecorder"},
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
	fset, files := parsePackageSources(t)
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

// parsePackageSources parses the files of this package that are not tests.
func parsePackageSources(t *testing.T) (*token.FileSet, []*ast.File) {
	t.Helper()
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
	return fset, files
}

// aboveTextViolations returns every use of aboveText's lines outside
// screen_above.go, and every call of displayRows outside the view's files
// (staff_view*.go).
func aboveTextViolations(fset *token.FileSet, files []*ast.File) []string {
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}}
	conf := types.Config{Importer: emptyImporter{}, Error: func(error) {}}
	pkg, _ := conf.Check("chief", fset, files, info)
	// The members are matched as declared objects, so a use through a type
	// that embeds aboveText is found too.
	var lines, displayRows types.Object
	if obj := pkg.Scope().Lookup("aboveText"); obj != nil {
		lines, _, _ = types.LookupFieldOrMethod(obj.Type(), true, pkg, "lines")
		displayRows, _, _ = types.LookupFieldOrMethod(obj.Type(), true, pkg, "displayRows")
	}
	if lines == nil || displayRows == nil {
		return []string{"aboveText, its lines, or displayRows was not found"}
	}
	var out []string
	for _, file := range files {
		name := filepath.Base(fset.Position(file.Pos()).Filename)
		reader := name == "screen_above.go"
		view := strings.HasPrefix(name, "staff_view")
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || info.Selections[sel] == nil {
				return true
			}
			obj := info.Selections[sel].Obj()
			if obj == lines && !reader {
				out = append(out, "lines used at "+fset.Position(sel.Pos()).String())
			}
			if obj == displayRows && !view {
				out = append(out, "displayRows used at "+fset.Position(sel.Pos()).String())
			}
			return true
		})
	}
	return out
}

// TestAboveTextIsReadOnlyByTheView reads the package's source and finds no
// use of the text above a question's lines outside its reader, and no call of
// displayRows outside the view.
func TestAboveTextIsReadOnlyByTheView(t *testing.T) {
	t.Parallel()
	fset, files := parsePackageSources(t)
	for _, v := range aboveTextViolations(fset, files) {
		t.Errorf("%s", v)
	}

	// The check itself finds each way of breaking it, so it cannot pass
	// because it reads nothing.
	const above = `package chief

type aboveText struct{ lines []string }

func (a aboveText) displayRows() []string { return a.lines }
`
	const other = `package chief

func leak(a aboveText) []string { return a.lines }

func call(a *aboveText) []string { return a.displayRows() }

type row struct{ aboveText }

func embedded(r row) ([]string, []string) { return r.lines, r.displayRows() }
`
	const view = `package chief

func show(a aboveText) []string { return a.displayRows() }
`
	fset = token.NewFileSet()
	var sources []*ast.File
	for name, src := range map[string]string{"screen_above.go": above, "other.go": other, "staff_view.go": view} {
		file, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		sources = append(sources, file)
	}
	got := aboveTextViolations(fset, sources)
	slices.Sort(got)
	kinds := make([]string, len(got))
	for i, v := range got {
		kind, at, _ := strings.Cut(v, " used at ")
		if strings.HasPrefix(at, "other.go") {
			kinds[i] = kind
		}
	}
	if !slices.Equal(kinds, []string{"displayRows", "displayRows", "lines", "lines"}) {
		t.Errorf("violations = %v, want the four of other.go", got)
	}
}
