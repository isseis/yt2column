//go:build test

package fixprguard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// restrictedConstructors names, for each type whose zero value must not be
// usable, the only functions allowed to build a value of it.
var restrictedConstructors = map[string]map[string]struct{}{
	"Login":       {"ParseLogin": {}},
	"PRNumber":    {"ParsePRNumber": {}},
	"Baseline":    {"newBaseline": {}},
	"Reviewers":   {"ParseReviewers": {}},
	"WorktreeDir": {"CurrentDir": {}, "NewWorktreeDir": {}},
	// A prompt ID is either parsed or made from its random bytes.
	"RelayPromptID": {"ParseRelayPromptID": {}, "newRelayPromptID": {}, "relayPromptIDOf": {}},
	"RelayToken":    {"newRelayToken": {}},
	// A baseline record is what relay-prompt writes or openRelayBaseline
	// checked.
	"relayBaselineRecord": {"newRelayBaselineRecord": {}},
	// A base head is a validated commit ID or a failure; the two plain
	// functions behind ExpectedBaseHead and GitHub.ReadBaseHead build it.
	"BaseHead": {"newBaseHead": {}, "failedBaseHead": {}},
	// The checked values of wait's flags are built by their parsers only.
	"RequestID":    {"ParseRequestID": {}},
	"KnownThreads": {"ParseKnownThreads": {}},
	"ApprovedURLs": {"ParseApprovedURLs": {}},
	// The values a wait is bound to are built from checked values only.
	"WaitItemValues": {"NewWaitItemValues": {}},
	"WaitBinding":    {"NewWaitBinding": {}},
	// A wait's state is started or decoded from a checked token only.
	"WaitState": {"NewWaitState": {}, "DecodeWaitState": {}},
}

// zeroLiteralAllowed names the restricted types whose empty literal T{} may
// appear anywhere: its zero value fails usable(), which every method checks,
// or, for BaseHead, is the rejected base, the value that assumes least, or,
// for KnownThreads and ApprovedURLs, is the empty list an empty flag value
// means; so only a literal that sets fields could build another value.
var zeroLiteralAllowed = map[string]struct{}{
	"Baseline": {}, "RelayToken": {}, "relayBaselineRecord": {}, "BaseHead": {}, "KnownThreads": {}, "ApprovedURLs": {},
	"WaitItemValues": {}, "WaitBinding": {},
}

// restrictedField describes a struct field whose references are restricted to
// a closed set of functions and methods (constructors and designated methods).
// Code outside those accessors cannot fill, widen, or mutate the field, and no
// other struct may declare a field of the same name (which would convert to
// the restricted type).
type restrictedField struct {
	typeName  string
	accessors map[string]struct{}
}

// restrictedFields maps each restricted field name to its owning type and
// allowed accessors.
var restrictedFields = map[string]restrictedField{
	"logins": {
		typeName: "Reviewers",
		accessors: map[string]struct{}{
			"ParseReviewers":     {},
			"Reviewers.contains": {},
			"Reviewers.usable":   {},
		},
	},
	"rootDir": {
		typeName: "WorktreeDir",
		accessors: map[string]struct{}{
			"CurrentDir":                  {},
			"NewWorktreeDir":              {},
			"WorktreeDir.usable":          {},
			"WorktreeDir.joinName":        {},
			"WorktreeDir.resolveLocation": {},
			"WorktreeDir.relName":         {},
			"WorktreeDir.locate":          {},
		},
	},
	// commitLimit is the bound of git commit: NewWorktree sets it, and
	// Worktree.commit (finish's commit) and Worktree.relayRecordWith (the relay
	// review's record commit) read it, so no other production code refers to
	// the field. Passing another duration to gitWithin is not detected; the
	// flow test of the git call bounds covers the calls it runs.
	"commitLimit": {
		typeName: "Worktree",
		accessors: map[string]struct{}{
			"NewWorktree":              {},
			"Worktree.commit":          {},
			"Worktree.relayRecordWith": {},
		},
	},
	// tokenKind is the kind of a baseline, which decides the subcommands that
	// accept it: newBaseline sets it, and only the methods that print its
	// token, check it, and name its record files read it, so no other path in
	// the package can build a baseline of one kind and pass it as the other.
	"tokenKind": {
		typeName: "Baseline",
		accessors: map[string]struct{}{
			"newBaseline":          {},
			"Baseline.String":      {},
			"Baseline.usable":      {},
			"Baseline.requireKind": {},
			"Baseline.Records":     {},
		},
	},
	// promptIDValue is a prompt ID's text: only the two constructors set
	// it, so no code can name a prompt with an ID of another shape.
	"promptIDValue": {
		typeName: "RelayPromptID",
		accessors: map[string]struct{}{
			"ParseRelayPromptID":   {},
			"relayPromptIDOf":      {},
			"RelayPromptID.String": {},
			"RelayPromptID.usable": {},
		},
	},
	// The fields of a take token: newRelayToken sets them together, so no
	// code can pair a prompt with the digest of a record it does not name.
	// openRelayBaseline alone compares the digest.
	"relayPrompt": {
		typeName: "RelayToken",
		accessors: map[string]struct{}{
			"newRelayToken":       {},
			"RelayToken.String":   {},
			"RelayToken.usable":   {},
			"RelayToken.PromptID": {},
		},
	},
	"recordSum": {
		typeName: "RelayToken",
		accessors: map[string]struct{}{
			"newRelayToken":              {},
			"RelayToken.String":          {},
			"RelayToken.usable":          {},
			"Worktree.openRelayBaseline": {},
		},
	},
	// The fields of a baseline record: newRelayBaselineRecord sets them
	// together, so no code can pair a baseline with a prompt, a prompt
	// digest, or a state outside the baseline it was not recorded with.
	"recordPrompt": {
		typeName: "relayBaselineRecord",
		accessors: map[string]struct{}{
			"newRelayBaselineRecord":     {},
			"relayBaselineRecord.prompt": {},
		},
	},
	"promptDigest": {
		typeName: "relayBaselineRecord",
		accessors: map[string]struct{}{
			"newRelayBaselineRecord":      {},
			"relayBaselineRecord.digest":  {},
			"relayBaselineRecord.content": {},
		},
	},
	"extraState": {
		typeName: "relayBaselineRecord",
		accessors: map[string]struct{}{
			"newRelayBaselineRecord":      {},
			"relayBaselineRecord.extra":   {},
			"relayBaselineRecord.content": {},
		},
	},
	"relayBase": {
		typeName: "relayBaselineRecord",
		accessors: map[string]struct{}{
			"newRelayBaselineRecord":       {},
			"relayBaselineRecord.baseline": {},
			"relayBaselineRecord.content":  {},
		},
	},
	// The fields of a base head: only its two constructors set them and
	// only BaseHead.get reads them, so no code can make a commit ID of
	// another shape a base or read a failure as a commit.
	"baseSHA": {
		typeName: "BaseHead",
		accessors: map[string]struct{}{
			"newBaseHead":    {},
			"failedBaseHead": {},
			"BaseHead.get":   {},
		},
	},
	"baseFailure": {
		typeName: "BaseHead",
		accessors: map[string]struct{}{
			"newBaseHead":    {},
			"failedBaseHead": {},
			"BaseHead.get":   {},
		},
	},
	// The checked values of wait's flags: only their parsers fill them and
	// only their own methods read them, so no code can widen a list or name
	// a request ID of another form.
	"requestN": {
		typeName: "RequestID",
		accessors: map[string]struct{}{
			"ParseRequestID":   {},
			"RequestID.usable": {},
			"RequestID.number": {},
		},
	},
	"knownIDs": {
		typeName:  "KnownThreads",
		accessors: map[string]struct{}{"ParseKnownThreads": {}, "KnownThreads.has": {}},
	},
	"approvedSet": {
		typeName:  "ApprovedURLs",
		accessors: map[string]struct{}{"ParseApprovedURLs": {}, "ApprovedURLs.has": {}},
	},
	// The values a wait is bound to: only their constructors fill them, and
	// only the encoding and the binding's own methods read them, so no code
	// can bind a wait to values it was not given.
	"itemsBuilt": {
		typeName: "WaitItemValues",
		accessors: map[string]struct{}{
			"NewWaitItemValues":             {},
			"WaitItemValues.usable":         {},
			"WaitItemValues.appendEncoding": {},
			"WaitItemValues.reviewProfiles": {},
		},
	},
	"itemHead": {
		typeName: "WaitItemValues",
		accessors: map[string]struct{}{
			"NewWaitItemValues":             {},
			"WaitItemValues.usable":         {},
			"WaitItemValues.appendEncoding": {},
			"WaitItemValues.reviewProfiles": {},
		},
	},
	"itemLists": {
		typeName: "WaitItemValues",
		accessors: map[string]struct{}{
			"NewWaitItemValues":             {},
			"WaitItemValues.usable":         {},
			"WaitItemValues.appendEncoding": {},
			"WaitItemValues.reviewProfiles": {},
		},
	},
	"bindTarget": {
		typeName: "WaitBinding",
		accessors: map[string]struct{}{
			"NewWaitBinding":     {},
			"WaitBinding.usable": {},
			"WaitBinding.Target": {},
		},
	},
	// The fields of a wait's state: only its constructors and its own
	// methods read or write them, so no code can widen a carried limit.
	"stateBinding":   {typeName: "WaitState", accessors: waitStateAccessors},
	"stateStartMs":   {typeName: "WaitState", accessors: waitStateAccessors},
	"stateElapsed":   {typeName: "WaitState", accessors: waitStateAccessors},
	"stateNoSuites":  {typeName: "WaitState", accessors: waitStateAccessors},
	"stateCIChecks":  {typeName: "WaitState", accessors: waitStateAccessors},
	"stateList":      {typeName: "WaitState", accessors: waitStateAccessors},
	"stateMentions":  {typeName: "WaitState", accessors: waitStateAccessors},
	"stateBaseHead":  {typeName: "WaitState", accessors: waitStateAccessors},
	"stateRows":      {typeName: "WaitState", accessors: waitStateAccessors},
	"stateWaiting":   {typeName: "WaitState", accessors: waitStateAccessors},
	"statePosted":    {typeName: "WaitState", accessors: waitStateAccessors},
	"stateListRead":  {typeName: "WaitState", accessors: waitStateAccessors},
	"stateSinceList": {typeName: "WaitState", accessors: waitStateAccessors},
	"stateAtOnce":    {typeName: "WaitState", accessors: waitStateAccessors},
	"bindDigest": {
		typeName: "WaitBinding",
		accessors: map[string]struct{}{
			"NewWaitBinding":     {},
			"WaitBinding.digest": {},
		},
	},
	"bindPosted": {
		typeName:  "WaitBinding",
		accessors: map[string]struct{}{"NewWaitBinding": {}, "WaitBinding.posted": {}},
	},
	"bindReviews": {
		typeName:  "WaitBinding",
		accessors: map[string]struct{}{"NewWaitBinding": {}, "WaitBinding.reviews": {}},
	},
	"bindPostedID": {
		typeName:  "WaitBinding",
		accessors: map[string]struct{}{"NewWaitBinding": {}, "WaitBinding.postedID": {}},
	},
}

// waitStateAccessors are the functions that may read or write a field of
// WaitState: its two constructors, its methods, and JudgeWaitRound.
var waitStateAccessors = map[string]struct{}{
	"NewWaitState":                {},
	"DecodeWaitState":             {},
	"WaitState.usable":            {},
	"WaitState.AddElapsed":        {},
	"WaitState.streaks":           {},
	"WaitState.ListDue":           {},
	"WaitState.Token":             {},
	"WaitState.readPayload":       {},
	"WaitState.readStreaks":       {},
	"WaitState.parseRowStreaks":   {},
	"JudgeWaitRound":              {},
	"WaitState.roundShapeValid":   {},
	"WaitState.rowIndex":          {},
	"WaitState.updateStreaks":     {},
	"WaitState.judgeRules":        {},
	"WaitState.judgeRows":         {},
	"WaitState.updatePosted":      {},
	"WaitState.judgeReviewsDone":  {},
	"WaitState.reachedLimit":      {},
	"WaitState.callFailedStreaks": {},
}

// restrictedFieldOwners names the types whose declarations own a field in
// restrictedFields.
var restrictedFieldOwners = map[string]struct{}{
	"Baseline":       {},
	"Reviewers":      {},
	"WorktreeDir":    {},
	"Worktree":       {},
	"RelayPromptID":  {},
	"RelayToken":     {},
	"BaseHead":       {},
	"RequestID":      {},
	"KnownThreads":   {},
	"ApprovedURLs":   {},
	"WaitItemValues": {},
	"WaitBinding":    {},
	"WaitState":      {},

	"relayBaselineRecord": {},
}

func constructorAllowed(typeName, owner string) bool {
	_, ok := restrictedConstructors[typeName][owner]
	return ok
}

func fieldAllowed(rf restrictedField, accessor string) bool {
	_, ok := rf.accessors[accessor]
	return ok
}

// findRestrictedConstructions reports every composite literal (T{}, &T{}),
// new(T), and var declaration of a restricted type outside its constructors,
// every reference to a restricted field outside its accessors, every alias
// or type defined from a restricted type, and every other field named like
// a restricted field (a same-shape struct converts to the restricted type).
// A struct field, a slice element, or a named result of the type is not
// reported: those zero values are made unusable instead (NewGitHub rejects a
// zero Reviewers, NewWorktree panics on a zero WorktreeDir, and every use
// checks usable()).
func findRestrictedConstructions(fset *token.FileSet, file *ast.File) []string {
	var found []string
	report := func(node ast.Node, typeName string) {
		found = append(found, fset.Position(node.Pos()).String()+": "+typeName)
	}
	// owner is the plain function's name, or "" for a method, so a method
	// never counts as a constructor; accessor is the function's name or
	// "Recv.method" for a method.
	check := func(scope ast.Node, owner, accessor string) {
		ast.Inspect(scope, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.SelectorExpr:
				if rf, ok := restrictedFields[n.Sel.Name]; ok && !fieldAllowed(rf, accessor) {
					report(n, rf.typeName+"."+n.Sel.Name)
				}
			case *ast.KeyValueExpr:
				if key, ok := n.Key.(*ast.Ident); ok {
					if rf, restricted := restrictedFields[key.Name]; restricted && !fieldAllowed(rf, accessor) {
						report(n, rf.typeName+"."+key.Name)
					}
				}
			case *ast.CompositeLit:
				name := restrictedName(n.Type)
				if _, zeroOK := zeroLiteralAllowed[name]; zeroOK && len(n.Elts) == 0 {
					return true
				}
				if name != "" && !constructorAllowed(name, owner) {
					report(n, name)
				}
			case *ast.CallExpr:
				if fn, ok := n.Fun.(*ast.Ident); ok && fn.Name == "new" && len(n.Args) == 1 {
					if name := restrictedName(n.Args[0]); name != "" && !constructorAllowed(name, owner) {
						report(n, name)
					}
				}
			case *ast.ValueSpec:
				if name := restrictedName(n.Type); name != "" && !constructorAllowed(name, owner) {
					report(n, name)
				}
			case *ast.TypeSpec:
				// The declaration of a type owning a restricted field is where
				// its field lives.
				if _, ok := restrictedFieldOwners[n.Name.Name]; ok {
					return false
				}
				// An alias or a type defined from a restricted type would
				// let a literal of the new name slip past restrictedName.
				if name := restrictedName(n.Type); name != "" {
					report(n, name)
				}
			case *ast.Field:
				// A struct of the same shape converts to the restricted type,
				// so no other declaration may have a field of the same name.
				for _, ident := range n.Names {
					if rf, ok := restrictedFields[ident.Name]; ok && !fieldAllowed(rf, accessor) {
						report(n, rf.typeName+"."+ident.Name)
					}
				}
			}
			return true
		})
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		switch {
		case !ok:
			check(decl, "", "")
		case fn.Recv == nil:
			check(fn, fn.Name.Name, fn.Name.Name)
		default:
			check(fn, "", receiverName(fn.Recv)+"."+fn.Name.Name)
		}
	}
	return found
}

// receiverName returns the type name of a method receiver (T or *T).
func receiverName(recv *ast.FieldList) string {
	if len(recv.List) != 1 {
		return ""
	}
	expr := recv.List[0].Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name
	}
	return ""
}

func restrictedName(expr ast.Expr) string {
	ident, ok := expr.(*ast.Ident)
	if !ok {
		return ""
	}
	if _, restricted := restrictedConstructors[ident.Name]; !restricted {
		return ""
	}
	return ident.Name
}

// capFile is one parsed non-test source file of the package, with its bytes
// so a check can read what the parser drops (the build constraint lines).
type capFile struct {
	path string
	src  []byte
	file *ast.File
}

// parseProductionFiles parses the package's production files: every *.go file
// but the _test.go files and the test helper files, which `-tags test` adds.
func parseProductionFiles(t *testing.T, fset *token.FileSet) []capFile {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(isolation.PackageDir, "*.go"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	var files []capFile
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") || strings.HasPrefix(filepath.Base(path), "test_helpers") {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		file, err := parser.ParseFile(fset, path, src, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		files = append(files, capFile{path: path, src: src, file: file})
	}
	if len(files) == 0 {
		t.Fatal("checked no source files")
	}
	return files
}

func TestRestrictedTypesBuiltByConstructors(t *testing.T) {
	t.Parallel()
	t.Run("package", func(t *testing.T) {
		t.Parallel()
		fset := token.NewFileSet()
		for _, f := range parseProductionFiles(t, fset) {
			for _, found := range findRestrictedConstructions(fset, f.file) {
				t.Errorf("restricted type built outside its constructor at %s", found)
			}
		}
	})

	// Each form the check claims to detect is detected when added once, and
	// the same literal inside the constructor is allowed.
	const header = "package fixprguard\n"
	for _, tc := range []struct {
		name string
		src  string
		want int
	}{
		{"constructor", "func ParseLogin(s string) (Login, error) { return Login{name: s}, nil }", 0},
		{"composite_literal", "func f() Login { return Login{} }", 1},
		{"address_of_literal", "func f() *PRNumber { return &PRNumber{n: 1} }", 1},
		{"new", "func f() *Login { return new(Login) }", 1},
		{"local_var", "func f() { var l Login; _ = l }", 1},
		{"package_var", "var zero PRNumber", 1},
		{"package_literal", "var zero = Login{name: \"x\"}", 1},
		{"other_constructor", "func ParsePRNumber(s string) (Login, error) { return Login{}, nil }", 1},
		{"method_named_like_constructor", "func (x T) ParseLogin() Login { return Login{} }", 1},
		{"field_not_reported", "type T struct{ l Login }", 0},
		{"baseline_constructor", "func newBaseline(h string) Baseline { return Baseline{head: h} }", 0},
		{"baseline_with_fields", "func ParseBaseline(h string) Baseline { return Baseline{head: h} }", 1},
		{"baseline_zero_literal", "func (w *W) Baseline() (Baseline, error) { return Baseline{}, nil }", 0},
		{"login_zero_literal_still_reported", "func (w *W) f() Login { return Login{} }", 1},
		{"reviewers_constructor", "func ParseReviewers(n []string) (Reviewers, error) { return Reviewers{logins: nil}, nil }", 0},
		{"reviewers_zero_literal", "func f() Reviewers { return Reviewers{} }", 1},
		{"reviewers_literal_with_field", "func f(m map[Login]struct{}) Reviewers { return Reviewers{logins: m} }", 2},
		{"reviewers_address_of_literal", "func f() *Reviewers { return &Reviewers{} }", 1},
		{"reviewers_new", "func f() *Reviewers { return new(Reviewers) }", 1},
		{"reviewers_var", "func f() { var r Reviewers; _ = r }", 1},
		{"reviewers_in_other_constructor", "func ParseLogin(s string) (Login, error) { _ = Reviewers{}; return Login{name: s}, nil }", 1},
		{"reviewers_field_contains", "func (r Reviewers) contains(l Login) bool { _, ok := r.logins[l]; return ok }", 0},
		{"reviewers_field_usable", "func (r *Reviewers) usable() bool { return len(r.logins) > 0 }", 0},
		// The field rows below share one check; they list the ways of
		// filling or widening the set that it must keep closed.
		{"reviewers_field_named_result", "func f() (r Reviewers) { r.logins = map[Login]struct{}{}; return }", 1},
		{"reviewers_field_element", "func f(r Reviewers, l Login) { r.logins[l] = struct{}{} }", 1},
		{"reviewers_field_delete", "func f(r Reviewers, l Login) { delete(r.logins, l) }", 1},
		{"reviewers_field_alias", "func f(r Reviewers) { m := r.logins; _ = m }", 1},
		{"reviewers_field_read", "func f(r Reviewers) int { return len(r.logins) }", 1},
		{"reviewers_field_other_method", "func (r Reviewers) add(l Login) { r.logins[l] = struct{}{} }", 1},
		{"reviewers_field_method_of_other_type", "func (w W) contains(r Reviewers) int { return len(r.logins) }", 1},
		{"reviewers_declaration", "type Reviewers struct{ logins map[Login]struct{} }", 0},
		{"reviewers_alias", "type rv = Reviewers", 1},
		{"reviewers_defined_type", "type rv Reviewers", 1},
		{"login_alias", "type name = Login", 1},
		{"same_shape_struct", "type shape struct{ logins map[Login]struct{} }", 1},
		{"worktree_dir_current_dir", "func CurrentDir() WorktreeDir { return WorktreeDir{rootDir: \".\"} }", 0},
		{"worktree_dir_new_constructor", "func NewWorktreeDir(p string) (WorktreeDir, error) { return WorktreeDir{rootDir: p}, nil }", 0},
		{"worktree_dir_zero_literal", "func f() WorktreeDir { return WorktreeDir{} }", 1},
		{"worktree_dir_literal_with_field", "func f() WorktreeDir { return WorktreeDir{rootDir: \"/tmp\"} }", 2},
		{"worktree_dir_field_read", "func f(d WorktreeDir) string { return d.rootDir }", 1},
		{"worktree_dir_same_shape_struct", "type shape struct{ rootDir string }", 1},
		// Cross-field accessor isolation: a Reviewers accessor cannot reach
		// WorktreeDir.rootDir and a WorktreeDir accessor cannot reach
		// Reviewers.logins.
		{"worktree_dir_field_in_reviewers_accessor", "func ParseReviewers(d WorktreeDir) string { return d.rootDir }", 1},
		{"reviewers_field_in_worktree_dir_accessor", "func CurrentDir(r Reviewers) int { return len(r.logins) }", 1},
		// commitLimit may be set by NewWorktree and read by Worktree.commit
		// only.
		{"commit_limit_declaration", "type Worktree struct{ commitLimit time.Duration }", 0},
		{"commit_limit_set_in_constructor", "func NewWorktree() *Worktree { return &Worktree{commitLimit: commitTimeout} }", 0},
		{"commit_limit_read_in_commit", "func (w *Worktree) commit() time.Duration { return w.commitLimit }", 0},
		{"commit_limit_read_in_other_method", "func (w *Worktree) gitRaw() time.Duration { return w.commitLimit }", 1},
		{"commit_limit_literal_in_other_function", "func f() *Worktree { return &Worktree{commitLimit: time.Hour} }", 1},
		{"commit_limit_same_name_other_struct", "type other struct{ commitLimit time.Duration }", 1},
		// tokenKind may be set by newBaseline and read by the methods that
		// print, check, and name the records of a baseline only.
		{"token_kind_declaration", "type Baseline struct{ tokenKind baselineKind }", 0},
		{"token_kind_set_in_constructor", "func newBaseline(k baselineKind) Baseline { return Baseline{tokenKind: k} }", 0},
		{"token_kind_read_in_require_kind", "func (b Baseline) requireKind(k baselineKind) bool { return b.tokenKind == k }", 0},
		{"token_kind_set_in_other_method", "func (b *Baseline) widen() { b.tokenKind = baselineMergeGate }", 1},
		{"token_kind_read_in_other_function", "func f(b Baseline) bool { return b.tokenKind == baselineRound }", 1},
		{"token_kind_same_name_other_struct", "type other struct{ tokenKind baselineKind }", 1},
		// A prompt ID and a take token are built by their constructors only.
		{"prompt_id_parse", "func ParseRelayPromptID(s string) (RelayPromptID, error) { return RelayPromptID{promptIDValue: s}, nil }", 0},
		{"prompt_id_literal_elsewhere", "func f(s string) RelayPromptID { return RelayPromptID{promptIDValue: s} }", 2},
		{"prompt_id_zero_literal", "func f() RelayPromptID { return RelayPromptID{} }", 1},
		{"prompt_id_field_read", "func f(p RelayPromptID) string { return p.promptIDValue }", 1},
		{"relay_token_constructor", "func newRelayToken(s string) RelayToken { return RelayToken{recordSum: s} }", 0},
		{"relay_token_zero_literal", "func ParseRelayToken() (RelayToken, error) { return RelayToken{}, nil }", 0},
		{"relay_token_literal_elsewhere", "func f(s string) RelayToken { return RelayToken{recordSum: s} }", 2},
		{"relay_token_field_set", "func (t *RelayToken) swap(s string) { t.recordSum = s }", 1},
		{"relay_token_field_read", "func f(t RelayToken) string { return t.recordSum }", 1},
		// A baseline record is built by its constructor only, and its values
		// are read through its methods only.
		{"relay_record_constructor", "func newRelayBaselineRecord(b Baseline) relayBaselineRecord { return relayBaselineRecord{relayBase: b} }", 0},
		{"relay_record_zero_literal", "func (w *W) openRelayBaseline() (relayBaselineRecord, error) { return relayBaselineRecord{}, nil }", 0},
		{"relay_record_literal_elsewhere", "func f(b Baseline) relayBaselineRecord { return relayBaselineRecord{relayBase: b} }", 2},
		{"relay_record_field_set", "func (r *relayBaselineRecord) swap(d string) { r.promptDigest = d }", 1},
		{"relay_record_field_read", "func f(r relayBaselineRecord) relayExtraState { return r.extraState }", 1},
		// A base head is built by its two constructors only, and its fields
		// are read by BaseHead.get only.
		{"base_head_constructor", "func newBaseHead(s string) BaseHead { return BaseHead{baseSHA: s} }", 0},
		{"base_head_failure_constructor", "func failedBaseHead(f BaseHeadFailure) BaseHead { return BaseHead{baseFailure: f} }", 0},
		{"base_head_zero_literal", "func f() BaseHead { return BaseHead{} }", 0},
		{"base_head_get", "func (b BaseHead) get() (string, BaseHeadFailure) { return b.baseSHA, b.baseFailure }", 0},
		{"base_head_literal_in_method", "func (g *GitHub) ReadBaseHead() BaseHead { return BaseHead{baseSHA: \"x\"} }", 2},
		{"base_head_literal_elsewhere", "func ExpectedBaseHead(s string) BaseHead { return BaseHead{baseSHA: s} }", 2},
		{"base_head_new", "func f() *BaseHead { return new(BaseHead) }", 1},
		{"base_head_var", "func f() { var b BaseHead; _ = b }", 1},
		{"base_head_field_set", "func f(b *BaseHead) { b.baseSHA = \"x\" }", 1},
		{"base_head_field_read", "func f(b BaseHead) BaseHeadFailure { return b.baseFailure }", 1},
		{"base_head_same_name_other_struct", "type other struct{ baseSHA string }", 1},
		// wait's checked flag values are built by their parsers only, and
		// their fields are reached by their own methods only.
		{"request_id_parse", "func ParseRequestID(s string) (RequestID, error) { return RequestID{requestN: 1}, nil }", 0},
		{"request_id_number", "func (r RequestID) number() int64 { return r.requestN }", 0},
		{"request_id_zero_literal", "func f() RequestID { return RequestID{} }", 1},
		{"request_id_literal_elsewhere", "func f() RequestID { return RequestID{requestN: 1} }", 2},
		{"request_id_field_read", "func f(r RequestID) int64 { return r.requestN }", 1},
		{"known_threads_parse", "func ParseKnownThreads(v string) (KnownThreads, error) { return KnownThreads{knownIDs: nil}, nil }", 0},
		{"known_threads_zero_literal", "func f() KnownThreads { return KnownThreads{} }", 0},
		{"known_threads_has", "func (k KnownThreads) has(id string) bool { _, ok := k.knownIDs[id]; return ok }", 0},
		{"known_threads_literal_elsewhere", "func f(m map[string]struct{}) KnownThreads { return KnownThreads{knownIDs: m} }", 2},
		{"known_threads_field_write", "func f(k KnownThreads) { k.knownIDs[\"x\"] = struct{}{} }", 1},
		{"known_threads_var", "func f() { var k KnownThreads; _ = k }", 1},
		{"approved_urls_zero_literal", "func f() ApprovedURLs { return ApprovedURLs{} }", 0},
		{"approved_urls_literal_elsewhere", "func f(m map[string]struct{}) ApprovedURLs { return ApprovedURLs{approvedSet: m} }", 2},
		{"approved_urls_field_in_other_method", "func (a ApprovedURLs) add(u string) { a.approvedSet[u] = struct{}{} }", 1},
		{"approved_urls_same_name_other_struct", "type other struct{ approvedSet map[string]struct{} }", 1},
		// The values a wait is bound to are built by their constructors only.
		{"wait_item_values_new", "func NewWaitItemValues(h string) WaitItemValues { return WaitItemValues{itemsBuilt: true, itemHead: h} }", 0},
		{"wait_item_values_zero_literal", "func f() WaitItemValues { return WaitItemValues{} }", 0},
		{"wait_item_values_literal_elsewhere", "func f() WaitItemValues { return WaitItemValues{itemsBuilt: true} }", 2},
		{"wait_item_values_field_write", "func f(v *WaitItemValues) { v.itemHead = \"x\" }", 1},
		{"wait_item_values_encoding", "func (v WaitItemValues) appendEncoding(b []byte) []byte { return append(b, v.itemHead...) }", 0},
		{"wait_binding_new", "func NewWaitBinding() WaitBinding { return WaitBinding{bindTarget: 1} }", 0},
		{"wait_binding_target", "func (b WaitBinding) Target() WaitTarget { return b.bindTarget }", 0},
		{"wait_binding_literal_elsewhere", "func f() WaitBinding { return WaitBinding{bindTarget: 1} }", 2},
		{"wait_binding_field_in_other_method", "func (b *WaitBinding) set() { b.bindTarget = 1 }", 1},
		{"wait_binding_digest_read", "func f(b WaitBinding) [32]byte { return b.bindDigest }", 1},
		// A wait's state is built by its two constructors only, and its
		// fields are reached by those and its methods only.
		{"wait_state_new", "func NewWaitState() WaitState { return WaitState{stateStartMs: 1} }", 0},
		{"wait_state_decode", "func DecodeWaitState() WaitState { var s WaitState; return s }", 0},
		{"wait_state_method", "func (s *WaitState) AddElapsed(d int) { s.stateElapsed += d }", 0},
		{"wait_state_zero_literal", "func f() WaitState { return WaitState{} }", 1},
		{"wait_state_literal_elsewhere", "func f() WaitState { return WaitState{stateElapsed: 1} }", 2},
		{"wait_state_field_write", "func f(s *WaitState) { s.stateElapsed = 0 }", 1},
		{"wait_state_streak_write", "func f(s *WaitState) { s.stateList.streakOn = false }", 1},
		{"wait_state_field_in_other_method", "func (s *WaitState) reset() { s.statePosted = 0 }", 1},
		{"wait_state_same_name_other_struct", "type other struct{ stateRows []int }", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "x.go", header+tc.src, 0)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if got := findRestrictedConstructions(fset, file); len(got) != tc.want {
				t.Errorf("found %v, want %d", got, tc.want)
			}
		})
	}
}

// capConstructors are the only functions allowed to set a GitHub's response
// cap, and then only to maxResponseBytes.
var capConstructors = map[string]struct{}{"NewGitHub": {}, "NewGitHubWithoutReviewer": {}}

// capReceiverless are the functions that judge a response without a GitHub
// receiver; each takes the cap as its second argument, named responseCap.
var capReceiverless = map[string]struct{}{
	"graphqlData": {}, "parseThreadPage": {}, "parseCommitsPage": {},
	"parseLimitsResponse": {}, "postedCommentID": {},
}

const (
	capConstName = "maxResponseBytes"
	capFieldName = "responseCap"
)

// findResponseCapViolations checks the response cap's contract over the
// production files. The check reads syntax only (it does not resolve types),
// so it cannot see a cap that reaches a call through another function.
//
//  1. maxResponseBytes is bound exactly once, by a package-level const in a
//     file with no build constraint, and is named nowhere else except as the
//     value the two constructors give responseCap.
//  2. responseCap is written (assigned, incremented, addressed, keyed, or set
//     by an unkeyed GitHub literal) only inside the two constructors.
//  3. Every call of a receiver-less function passes `<x>.responseCap` or the
//     caller's own, unshadowed, unassigned responseCap argument.
func findResponseCapViolations(fset *token.FileSet, files []capFile) []string {
	var found []string
	report := func(node ast.Node, msg string) {
		found = append(found, fset.Position(node.Pos()).String()+": "+msg)
	}
	constBindings := 0
	constructorsSeen := map[string]bool{}
	receiverlessSeen := map[string]bool{}
	for _, cf := range files {
		topConst := map[*ast.Ident]bool{}
		for _, decl := range cf.file.Decls {
			if gd, ok := decl.(*ast.GenDecl); ok && gd.Tok == token.CONST {
				for _, spec := range gd.Specs {
					for _, name := range spec.(*ast.ValueSpec).Names {
						topConst[name] = true
					}
				}
			}
		}
		// bind reports a binding of the constant's name that is not the
		// package-level const.
		bind := func(id *ast.Ident, topLevelOK bool) {
			if id == nil || id.Name != capConstName {
				return
			}
			if topLevelOK && topConst[id] {
				constBindings++
				if hasBuildConstraint(cf) {
					report(id, capConstName+" is declared in a file with a build constraint")
				}
				return
			}
			report(id, capConstName+" is bound outside the package-level const")
		}
		allowedUse := map[*ast.Ident]bool{}
		for _, decl := range cf.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				// A package-level var or const can hold a function literal.
				collectCapUses(decl, false, allowedUse, report)
				checkReceiverlessCalls(decl, report)
				continue
			}
			_, isConstructor := capConstructors[fn.Name.Name]
			isConstructor = isConstructor && fn.Recv == nil
			if isConstructor {
				constructorsSeen[fn.Name.Name] = true
			}
			collectCapUses(fn, isConstructor, allowedUse, report)
			if isConstructor && !setsCapWithin(fn, allowedUse) {
				report(fn.Name, "constructor "+fn.Name.Name+" does not set "+capFieldName+" to "+capConstName)
			}
			checkReceiverlessCalls(fn, report)
		}
		// callees are the function names of calls; declNames those of the
		// receiver-less functions' own declarations.
		callees, declNames := map[*ast.Ident]bool{}, map[*ast.Ident]bool{}
		ast.Inspect(cf.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if id, ok := n.Fun.(*ast.Ident); ok {
					callees[id] = true
				}
			case *ast.FuncDecl:
				declNames[n.Name] = true
				if _, ok := capReceiverless[n.Name.Name]; ok && n.Recv == nil {
					receiverlessSeen[n.Name.Name] = true
				}
			}
			return true
		})
		ast.Inspect(cf.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ValueSpec:
				for _, id := range n.Names {
					bind(id, true)
					if id.Name != capConstName {
						continue
					}
					// The value must be written out: a name here could be
					// declared again, with another value, in a file the
					// test build selects. A spec with no value of its own
					// repeats the expression of the one before it in a group.
					if len(n.Values) == 0 {
						report(id, capConstName+" is defined without a value of its own")
					}
					for _, v := range n.Values {
						ast.Inspect(v, func(m ast.Node) bool {
							if ident, ok := m.(*ast.Ident); ok {
								report(ident, capConstName+" is defined by a value that names an identifier")
							}
							return true
						})
					}
				}
			case *ast.AssignStmt:
				if n.Tok == token.DEFINE {
					for _, lhs := range n.Lhs {
						id, _ := lhs.(*ast.Ident)
						bind(id, false)
					}
				}
			case *ast.RangeStmt:
				if n.Tok == token.DEFINE {
					id, _ := n.Key.(*ast.Ident)
					bind(id, false)
					id, _ = n.Value.(*ast.Ident)
					bind(id, false)
				}
			case *ast.Field:
				for _, id := range n.Names {
					bind(id, false)
				}
			case *ast.FuncDecl:
				bind(n.Name, false)
			case *ast.TypeSpec:
				bind(n.Name, false)
			case *ast.LabeledStmt:
				bind(n.Label, false)
			case *ast.ImportSpec:
				bind(n.Name, false)
			case *ast.Ident:
				if _, receiverless := capReceiverless[n.Name]; receiverless && !callees[n] && !declNames[n] {
					report(n, n.Name+" is used other than as a called function")
				}
				if n.Name == capConstName && !topConst[n] && !allowedUse[n] && !isBindingIdent(cf.file, n) {
					report(n, capConstName+" is named outside a constructor's responseCap value")
				}
			}
			return true
		})
	}
	if constBindings != 1 {
		found = append(found, fmt.Sprintf("%s has %d package-level const bindings, want 1", capConstName, constBindings))
	}
	for name := range capReceiverless {
		if !receiverlessSeen[name] {
			found = append(found, "function "+name+" not found")
		}
	}
	for name := range capConstructors {
		if !constructorsSeen[name] {
			found = append(found, "constructor "+name+" not found")
		}
	}
	return found
}

// isBindingIdent reports whether id is a name the surrounding declaration
// binds (already reported by bind), as opposed to a use of the constant.
func isBindingIdent(file *ast.File, id *ast.Ident) bool {
	binding := false
	ast.Inspect(file, func(n ast.Node) bool {
		if binding {
			return false
		}
		var names []ast.Expr
		switch n := n.(type) {
		case *ast.ValueSpec:
			for _, name := range n.Names {
				names = append(names, name)
			}
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE {
				names = n.Lhs
			}
		case *ast.RangeStmt:
			if n.Tok == token.DEFINE {
				names = []ast.Expr{n.Key, n.Value}
			}
		case *ast.Field:
			for _, name := range n.Names {
				names = append(names, name)
			}
		case *ast.FuncDecl:
			names = []ast.Expr{n.Name}
		case *ast.TypeSpec:
			names = []ast.Expr{n.Name}
		case *ast.LabeledStmt:
			names = []ast.Expr{n.Label}
		case *ast.ImportSpec:
			if n.Name != nil {
				names = []ast.Expr{n.Name}
			}
		}
		for _, name := range names {
			if name == ast.Expr(id) {
				binding = true
			}
		}
		return true
	})
	return binding
}

// hasBuildConstraint reports whether the file has a //go:build or // +build
// line before its package clause.
func hasBuildConstraint(cf capFile) bool {
	head := cf.src
	if off := int(cf.file.Package) - int(cf.file.FileStart); off >= 0 && off <= len(head) {
		head = head[:off]
	}
	for line := range strings.SplitSeq(string(head), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "//go:build") || strings.HasPrefix(line, "// +build") {
			return true
		}
	}
	return false
}

// setsCapWithin reports whether fn holds a write of responseCap that
// collectCapUses accepted (a keyed element or an assignment of the constant).
func setsCapWithin(fn *ast.FuncDecl, allowedUse map[*ast.Ident]bool) bool {
	for id := range allowedUse {
		if id.Pos() >= fn.Pos() && id.End() <= fn.End() {
			return true
		}
	}
	return false
}

// isCapSelector reports whether e is `<x>.responseCap`.
func isCapSelector(e ast.Expr) bool {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	return ok && sel.Sel.Name == capFieldName
}

// collectCapUses finds every write to responseCap in fn, and records the
// maxResponseBytes identifiers that a constructor legitimately assigns.
func collectCapUses(fn ast.Node, isConstructor bool, allowedUse map[*ast.Ident]bool, report func(ast.Node, string)) {
	write := func(node ast.Node, value ast.Expr) {
		if !isConstructor {
			report(node, "responseCap is set outside a constructor")
			return
		}
		id, ok := value.(*ast.Ident)
		if !ok || id.Name != capConstName {
			report(node, "a constructor sets responseCap to something other than "+capConstName)
			return
		}
		allowedUse[id] = true
	}
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i, lhs := range n.Lhs {
				if !isCapSelector(lhs) {
					continue
				}
				if n.Tok == token.ASSIGN && len(n.Lhs) == len(n.Rhs) {
					write(n, n.Rhs[i])
				} else {
					report(n, "responseCap is set by a form the check cannot read")
				}
			}
		case *ast.IncDecStmt:
			if isCapSelector(n.X) {
				report(n, "responseCap is incremented or decremented")
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND && isCapSelector(n.X) {
				report(n, "the address of responseCap is taken")
			}
		case *ast.CompositeLit:
			for _, elt := range n.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					if key, ok := kv.Key.(*ast.Ident); ok && key.Name == capFieldName {
						write(kv, kv.Value)
					}
				}
			}
			if id, ok := n.Type.(*ast.Ident); ok && id.Name == "GitHub" && len(n.Elts) > 0 {
				if _, keyed := n.Elts[0].(*ast.KeyValueExpr); !keyed {
					report(n, "an unkeyed GitHub literal sets responseCap")
				}
			}
		}
		return true
	})
}

// checkReceiverlessCalls checks each call in fn of a receiver-less function.
func checkReceiverlessCalls(fn ast.Node, report func(ast.Node, string)) {
	own := false // fn declares a parameter named responseCap
	if decl, ok := fn.(*ast.FuncDecl); ok && decl.Type.Params != nil {
		for _, field := range decl.Type.Params.List {
			for _, name := range field.Names {
				own = own || name.Name == capFieldName
			}
		}
	}
	// declared counts bindings of responseCap in fn other than fn's own
	// parameter; assigned records whether the argument is ever written.
	declared, assigned := 0, false
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Field:
			for _, name := range n.Names {
				if name.Name == capFieldName {
					declared++
				}
			}
		case *ast.ValueSpec:
			for _, name := range n.Names {
				if name.Name == capFieldName {
					declared++
				}
			}
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && id.Name == capFieldName {
					if n.Tok == token.DEFINE {
						declared++
					} else {
						assigned = true
					}
				}
			}
		case *ast.RangeStmt:
			for _, e := range []ast.Expr{n.Key, n.Value} {
				if id, ok := e.(*ast.Ident); ok && id.Name == capFieldName {
					declared++
				}
			}
		case *ast.IncDecStmt:
			if id, ok := n.X.(*ast.Ident); ok && id.Name == capFieldName {
				assigned = true
			}
		case *ast.UnaryExpr:
			if id, ok := n.X.(*ast.Ident); ok && n.Op == token.AND && id.Name == capFieldName {
				assigned = true
			}
		}
		return true
	})
	// The parameter itself is one Field named responseCap.
	if own {
		declared--
	}
	ast.Inspect(fn, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee, ok := call.Fun.(*ast.Ident)
		if !ok {
			return true
		}
		if _, receiverless := capReceiverless[callee.Name]; !receiverless {
			return true
		}
		if len(call.Args) < 2 {
			report(call, callee.Name+" is called without a cap argument")
			return true
		}
		arg := ast.Unparen(call.Args[1])
		if isCapSelector(arg) {
			return true
		}
		if id, ok := arg.(*ast.Ident); ok && id.Name == capFieldName && own && declared == 0 && !assigned {
			return true
		}
		report(call, callee.Name+" is not passed a GitHub's responseCap")
		return true
	})
}

func TestResponseCapSources(t *testing.T) {
	t.Parallel()
	t.Run("package", func(t *testing.T) {
		t.Parallel()
		fset := token.NewFileSet()
		for _, found := range findResponseCapViolations(fset, parseProductionFiles(t, fset)) {
			t.Errorf("response cap contract broken at %s", found)
		}
	})

	const base = `package fixprguard
const maxResponseBytes = 16 << 20
func NewGitHub() *GitHub { return &GitHub{responseCap: maxResponseBytes} }
func NewGitHubWithoutReviewer() *GitHub { g := &GitHub{}; g.responseCap = maxResponseBytes; return g }
func graphqlData(out []byte, responseCap int) {}
func parseThreadPage(out []byte, responseCap int) {}
func parseCommitsPage(out []byte, responseCap int) {}
func parseLimitsResponse(out []byte, responseCap int) {}
func postedCommentID(out []byte, responseCap int) {}
`
	for _, tc := range []struct {
		name string
		src  string
		bad  bool // a violation is expected
	}{
		{"base", "", false},
		{"selector_argument", "func (g *GitHub) f(out []byte) { graphqlData(out, g.responseCap) }", false},
		{"own_argument", "func f(out []byte, responseCap int) { graphqlData(out, responseCap) }", false},
		{"reference_in_method", "func (g *GitHub) f(out []byte) bool { return len(out) > maxResponseBytes }", true},
		{"set_outside_constructor", "func (g *GitHub) f() { g.responseCap = 1 }", true},
		{"set_by_literal_key", "func f() *GitHub { return &GitHub{responseCap: 1} }", true},
		{"unkeyed_literal", "func f() *GitHub { return &GitHub{nil, Reviewers{}, 1} }", true},
		{"increment", "func (g *GitHub) f() { g.responseCap++ }", true},
		{"address_taken", "func (g *GitHub) f() *int { return &g.responseCap }", true},
		{"compound_assign", "func (g *GitHub) f() { g.responseCap += 1 }", true},
		{"set_through_function_literal", "var hook = func(g *GitHub) { g.responseCap = 1 << 30 }", true},
		{"call_in_package_var", "var parse = func(out []byte) { graphqlData(out, 1<<40) }", true},
		{"function_used_as_value", "var p = graphqlData", true},
		{"missing_argument", "func f(out []byte) { graphqlData(out) }", true},
		{"other_identifier_argument", "func f(out []byte, n int) { parseThreadPage(out, n) }", true},
		{"shadowed_argument", "func f(out []byte, responseCap int) { { responseCap := 5; graphqlData(out, responseCap) } }", true},
		{"reassigned_argument", "func f(out []byte, responseCap int) { responseCap = 5; graphqlData(out, responseCap) }", true},
		{"constant_shadowed_by_define", "func NewGitHub() *GitHub { maxResponseBytes := 1 << 30; return &GitHub{responseCap: maxResponseBytes} }", true},
		{"constant_shadowed_in_constructor_range", "func NewGitHub() *GitHub { for _, maxResponseBytes := range []int{1} { return &GitHub{responseCap: maxResponseBytes} }; return nil }", true},
		{"constant_shadowed_by_param", "func NewGitHubWithoutReviewer(maxResponseBytes int) *GitHub { return &GitHub{responseCap: maxResponseBytes} }", true},
		{"constant_second_declaration", "const maxResponseBytes = 1", true},
		{"constant_as_var_in_func", "func NewGitHub() *GitHub { var maxResponseBytes = 1 << 30; return &GitHub{responseCap: maxResponseBytes} }", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fset := token.NewFileSet()
			src := base + tc.src
			file, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			got := findResponseCapViolations(fset, []capFile{{path: "x.go", src: []byte(src), file: file}})
			if (len(got) != 0) != tc.bad {
				t.Errorf("violations %v, want a violation: %v", got, tc.bad)
			}
		})
	}

	// A constructor must set responseCap to the constant, by a keyed element
	// (NewGitHub in base) or by an assignment (NewGitHubWithoutReviewer in
	// base); base alone passes, so each form is accepted.
	for _, tc := range []struct{ name, from, to string }{
		{"constructor_keyed_initialization_removed", "return &GitHub{responseCap: maxResponseBytes} }", "return &GitHub{} }"},
		{"constructor_assignment_removed", "g.responseCap = maxResponseBytes; return g", "return g"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fset := token.NewFileSet()
			src := strings.Replace(base, tc.from, tc.to, 1)
			if src == base {
				t.Fatal("base does not hold the initialization")
			}
			file, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if got := findResponseCapViolations(fset, []capFile{{path: "x.go", src: []byte(src), file: file}}); len(got) == 0 {
				t.Error("a constructor without the cap initialization was accepted")
			}
		})
	}

	t.Run("constant_defined_by_name", func(t *testing.T) {
		t.Parallel()
		fset := token.NewFileSet()
		src := strings.Replace(base, "16 << 20", "buildCap", 1)
		file, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if got := findResponseCapViolations(fset, []capFile{{path: "x.go", src: []byte(src), file: file}}); len(got) == 0 {
			t.Error("a constant defined by a name was accepted")
		}
	})

	t.Run("constant_defined_by_repetition", func(t *testing.T) {
		t.Parallel()
		fset := token.NewFileSet()
		src := strings.Replace(base, "const maxResponseBytes = 16 << 20", "const (\n\tcapProbe = 16 << capShift\n\tmaxResponseBytes\n)", 1)
		if src == base {
			t.Fatal("base does not declare the constant on one line")
		}
		file, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if got := findResponseCapViolations(fset, []capFile{{path: "x.go", src: []byte(src), file: file}}); len(got) == 0 {
			t.Error("a constant defined by repetition was accepted")
		}
	})

	// Each declaration the guard looks up by name, dropped alone from an
	// otherwise valid source, must be reported on its own: the constant is
	// still defined once, so only the seen-check can fail.
	t.Run("declaration_missing", func(t *testing.T) {
		t.Parallel()
		for _, name := range []string{
			"NewGitHub", "NewGitHubWithoutReviewer",
			"graphqlData", "parseThreadPage", "parseCommitsPage", "parseLimitsResponse", "postedCommentID",
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				var kept []string
				dropped := 0
				for line := range strings.SplitSeq(base, "\n") {
					if strings.HasPrefix(line, "func "+name+"(") {
						dropped++
						continue
					}
					kept = append(kept, line)
				}
				if dropped != 1 {
					t.Fatalf("base declares %s %d times, want 1", name, dropped)
				}
				src := strings.Join(kept, "\n")
				fset := token.NewFileSet()
				file, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments)
				if err != nil {
					t.Fatalf("parse: %v", err)
				}
				if got := findResponseCapViolations(fset, []capFile{{path: "x.go", src: []byte(src), file: file}}); len(got) == 0 {
					t.Errorf("a source without %s was accepted", name)
				}
			})
		}
	})

	t.Run("build_constraint", func(t *testing.T) {
		t.Parallel()
		for _, header := range []string{"//go:build test\n\n", "// +build test\n\n"} {
			fset := token.NewFileSet()
			src := header + base
			file, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if got := findResponseCapViolations(fset, []capFile{{path: "x.go", src: []byte(src), file: file}}); len(got) == 0 {
				t.Errorf("a constraint line %q was accepted", strings.TrimSpace(header))
			}
		}
	})

	t.Run("nothing_found_fails", func(t *testing.T) {
		t.Parallel()
		fset := token.NewFileSet()
		if got := findResponseCapViolations(fset, nil); len(got) == 0 {
			t.Error("no files and no constructors passed")
		}
	})
}
