//go:build test

package fixprguard

import (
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
	// A prompt ID is either parsed or drawn from a random source.
	"RelayPromptID": {"ParseRelayPromptID": {}, "newRelayPromptID": {}},
	"RelayToken":    {"newRelayToken": {}},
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
	"Baseline": {}, "RelayToken": {}, "BaseHead": {}, "KnownThreads": {}, "ApprovedURLs": {},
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
	// Worktree.commit (finish's commit) and Worktree.RelayRecord (the relay
	// review's record commit) read it, so no other production code refers to
	// the field. Passing another duration to gitWithin is not detected; the
	// flow test of the git call bounds covers the calls it runs.
	"commitLimit": {
		typeName: "Worktree",
		accessors: map[string]struct{}{
			"NewWorktree":          {},
			"Worktree.commit":      {},
			"Worktree.RelayRecord": {},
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
			"newRelayPromptID":     {},
			"RelayPromptID.String": {},
			"RelayPromptID.usable": {},
		},
	},
	// The fields of a take token: newRelayToken sets them together, so no
	// code can pair a token with a baseline, a prompt, a prompt digest, or
	// a state outside the baseline it was not made with.
	"relayBase": {
		typeName: "RelayToken",
		accessors: map[string]struct{}{
			"newRelayToken":       {},
			"RelayToken.String":   {},
			"RelayToken.usable":   {},
			"RelayToken.Baseline": {},
		},
	},
	"relayPrompt": {
		typeName: "RelayToken",
		accessors: map[string]struct{}{
			"newRelayToken":       {},
			"RelayToken.String":   {},
			"RelayToken.usable":   {},
			"RelayToken.PromptID": {},
		},
	},
	"promptDigest": {
		typeName: "RelayToken",
		accessors: map[string]struct{}{
			"newRelayToken":           {},
			"RelayToken.String":       {},
			"RelayToken.usable":       {},
			"RelayToken.PromptDigest": {},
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
	"extraState": {
		typeName: "RelayToken",
		accessors: map[string]struct{}{
			"newRelayToken":     {},
			"RelayToken.String": {},
			"RelayToken.extra":  {},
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

func TestRestrictedTypesBuiltByConstructors(t *testing.T) {
	t.Parallel()
	t.Run("package", func(t *testing.T) {
		t.Parallel()
		paths, err := filepath.Glob(filepath.Join(isolation.PackageDir, "*.go"))
		if err != nil {
			t.Fatalf("glob: %v", err)
		}
		fset := token.NewFileSet()
		checked := 0
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") || strings.HasPrefix(filepath.Base(path), "test_helpers") {
				continue
			}
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			file, err := parser.ParseFile(fset, path, src, 0)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			checked++
			for _, f := range findRestrictedConstructions(fset, file) {
				t.Errorf("restricted type built outside its constructor at %s", f)
			}
		}
		if checked == 0 {
			t.Fatal("checked no source files")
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
		{"relay_token_constructor", "func newRelayToken(b Baseline) RelayToken { return RelayToken{relayBase: b} }", 0},
		{"relay_token_zero_literal", "func ParseRelayToken() (RelayToken, error) { return RelayToken{}, nil }", 0},
		{"relay_token_literal_elsewhere", "func f(b Baseline) RelayToken { return RelayToken{relayBase: b} }", 2},
		{"relay_token_field_set", "func (t *RelayToken) swap(b Baseline) { t.relayBase = b }", 1},
		{"relay_token_digest_set", "func (t *RelayToken) swap(d string) { t.promptDigest = d }", 1},
		{"relay_token_extra_read", "func f(t RelayToken) relayExtraState { return t.extraState }", 1},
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
