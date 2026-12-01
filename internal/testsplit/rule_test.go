//go:build test

package testsplit

import (
	"slices"
	"strings"
	"testing"
)

// testPackageDirs returns the synthetic package directories the rule tests
// share. internal/testsplit/ is both a classifier directory and a HEAD
// package directory, extension/gopkg/ is a package under extension/,
// internal/gone/kept/ is a HEAD package inside a deleted one, and
// internal/llm/old/ is a deleted package inside a HEAD one, and
// internal/dual/ is in both lists.
func testPackageDirs(t *testing.T) PackageDirs {
	t.Helper()
	head := "cmd/yt2column-wasm/\nextension/gopkg/\ninternal/chief/\ninternal/gone/kept/\n" +
		"internal/dual/\ninternal/integ/\ninternal/llm/\ninternal/llm/claude/\ninternal/testsplit/\ninternal/writer/\n"
	dirs, err := ParsePackageDirs([]byte(head), []byte("internal/dual/\ninternal/gone/\ninternal/llm/old/\n"))
	if err != nil {
		t.Fatalf("ParsePackageDirs: %v", err)
	}
	return dirs
}

// matchesAlone reports whether path meets rule's own condition, ignoring the
// rules above it. It lets a case show that a lower rule would also match, so
// the case proves the order and not only the rule. It reuses the package's own
// predicates, so it checks only that a row overlaps a lower rule; the
// boundary rows check the predicates themselves.
func matchesAlone(d PackageDirs, rule Rule, path string) bool {
	switch rule {
	case RuleClassifier:
		return isClassifierPath(path)
	case RuleClaude:
		return strings.HasPrefix(path, claudeDir)
	case RuleDeletedPkg:
		_, ok := deepestDir(d.deleted, path)
		return ok
	case RulePackage:
		_, ok := deepestDir(d.head, path)
		return ok
	case RuleExtension:
		return strings.HasPrefix(path, extensionDir)
	case RuleNonCode:
		return isNonCodePath(path)
	default:
		return false
	}
}

func TestPackageDirsRule(t *testing.T) {
	dirs := testPackageDirs(t)
	cases := []struct {
		name    string
		path    string
		want    Rule
		wantDir string
		// lower is a rule from R2 to R6 below want that path also meets;
		// RuleUnset when only the fall-through rule R7 is below.
		lower Rule
	}{
		{name: "classifier_dir_over_package", path: "internal/testsplit/rule.go", want: RuleClassifier, lower: RulePackage},
		{name: "classifier_dependency_over_other", path: "internal/cmdrunner/runner.go", want: RuleClassifier},
		{name: "go_mod", path: "go.mod", want: RuleClassifier},
		{name: "go_sum", path: "go.sum", want: RuleClassifier},
		{name: "makefile", path: "Makefile", want: RuleClassifier},
		{name: "golangci", path: ".golangci.yml", want: RuleClassifier},
		{name: "pre_commit", path: ".pre-commit-config.yaml", want: RuleClassifier},
		{name: "workflow_markdown", path: ".github/workflows/README.md", want: RuleClassifier, lower: RuleNonCode},
		{name: "extension_script_over_extension", path: "extension/scripts/has-extension-changes.sh", want: RuleClassifier, lower: RuleExtension},
		{name: "wasm_dep_dirs_over_extension", path: "extension/scripts/wasm-dep-dirs.sh", want: RuleClassifier, lower: RuleExtension},
		{name: "claude_markdown_over_noncode", path: ".claude/commands/runplan.md", want: RuleClaude, lower: RuleNonCode},
		{name: "claude_json_over_other", path: ".claude/settings.json", want: RuleClaude},
		{name: "deleted_over_package", path: "internal/gone/kept/a.go", want: RuleDeletedPkg, wantDir: "internal/gone/", lower: RulePackage},
		{name: "deleted_subpackage_over_package", path: "internal/llm/old/a.go", want: RuleDeletedPkg, wantDir: "internal/llm/old/", lower: RulePackage},
		{name: "dir_in_both_lists_reads_as_deleted", path: "internal/dual/a.go", want: RuleDeletedPkg, wantDir: "internal/dual/", lower: RulePackage},
		{name: "deleted_markdown_over_noncode", path: "internal/gone/README.md", want: RuleDeletedPkg, wantDir: "internal/gone/", lower: RuleNonCode},
		{name: "package_over_extension", path: "extension/gopkg/a.go", want: RulePackage, wantDir: "extension/gopkg/", lower: RuleExtension},
		{name: "package_testdata_markdown_over_noncode", path: "internal/writer/testdata/golden/a.md", want: RulePackage, wantDir: "internal/writer/", lower: RuleNonCode},
		{name: "deepest_package", path: "internal/llm/claude/client.go", want: RulePackage, wantDir: "internal/llm/claude/"},
		{name: "wasm_only_package_markdown", path: "cmd/yt2column-wasm/notes.md", want: RulePackage, wantDir: "cmd/yt2column-wasm/", lower: RuleNonCode},
		{name: "control_characters_kept", path: "internal/writer/a\tb\nc.go", want: RulePackage, wantDir: "internal/writer/"},
		{name: "extension_markdown_over_noncode", path: "extension/README.md", want: RuleExtension, lower: RuleNonCode},
		{name: "root_markdown", path: "README.md", want: RuleNonCode},
		{name: "docs_go_file", path: "docs/tasks/0140_dev_tool_test_split/_checks/testmap/main.go", want: RuleNonCode},
		{name: "license", path: "LICENSE", want: RuleNonCode},
		{name: "directory_boundary", path: "internal/llmx/a.go", want: RuleOther},
		{name: "dotdot_not_resolved", path: "internal/writer/../chief/a.go", want: RulePackage, wantDir: "internal/writer/"},
		{name: "case_not_folded", path: "Internal/Writer/a.go", want: RuleOther},
		{name: "unlisted_directory_markdown", path: "internal/new/README.md", want: RuleNonCode},
		{name: "nested_go_mod", path: "tools/go.mod", want: RuleOther},
		{name: "makefile_suffix", path: "Makefile.bak", want: RuleOther},
		{name: "workflows_prefix_boundary", path: ".github/workflowsx/a.yml", want: RuleOther},
		{name: "claude_prefix_boundary", path: ".claudex/a", want: RuleOther},
		{name: "docs_prefix_boundary", path: "docsx/a.txt", want: RuleOther},
		{name: "unlisted_go_directory", path: "internal/new/a.go", want: RuleOther},
		{name: "nested_license", path: "tools/LICENSE", want: RuleOther},
		{name: "root_testdata", path: "testdata/sample.json", want: RuleOther},
		{name: "tools_script", path: "tools/run.sh", want: RuleOther},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.lower != RuleUnset && !matchesAlone(dirs, tc.lower, tc.path) {
				t.Fatalf("%q does not meet the lower rule %v, so the case does not test the order", tc.path, tc.lower)
			}
			if got := dirs.Rule(tc.path); got != tc.want {
				t.Errorf("Rule(%q) = %v, want %v", tc.path, got, tc.want)
			}
			if _, gotDir := dirs.classify(tc.path); gotDir != tc.wantDir {
				t.Errorf("classify(%q) dir = %q, want %q", tc.path, gotDir, tc.wantDir)
			}
		})
	}
}

func TestZeroPackageDirsRunsBoth(t *testing.T) {
	var zero PackageDirs
	for _, path := range []string{"internal/writer/README.md", "extension/src/a.ts", "README.md", ".claude/x.md", "go.mod"} {
		if got := zero.Rule(path); got != RuleOther {
			t.Errorf("zero PackageDirs Rule(%q) = %v, want %v", path, got, RuleOther)
		}
	}
}

func TestTriggersJobs(t *testing.T) {
	dirs := testPackageDirs(t)
	triggers := newTriggers(
		[]string{"cmd/yt2column-wasm/", "internal/llm/", "internal/writer/"},
		[]string{"internal/chief/", "internal/llm/"},
	)
	both := Jobs{Product: true, Dev: true}
	cases := []struct {
		name  string
		paths []string
		want  Jobs
	}{
		{name: "no_paths", want: Jobs{}},
		{name: "classifier", paths: []string{"go.mod"}, want: both},
		{name: "claude_only", paths: []string{".claude/commands/runplan.md", ".claude/settings.json"}, want: Jobs{Dev: true}},
		{name: "deleted_package", paths: []string{"internal/gone/README.md"}, want: both},
		{name: "product_package", paths: []string{"internal/writer/prompt.go"}, want: Jobs{Product: true}},
		{name: "product_package_testdata_markdown", paths: []string{"internal/writer/testdata/golden/a.md"}, want: Jobs{Product: true}},
		{name: "dev_package", paths: []string{"internal/chief/table.go"}, want: Jobs{Dev: true}},
		{name: "package_both_jobs_depend_on", paths: []string{"internal/llm/llm.go"}, want: both},
		{name: "package_no_job_depends_on", paths: []string{"internal/integ/a.go"}, want: both},
		{name: "wasm_only_package", paths: []string{"cmd/yt2column-wasm/main.go"}, want: Jobs{Product: true}},
		{name: "extension_only", paths: []string{"extension/src/popup.ts"}, want: Jobs{}},
		{name: "noncode_only", paths: []string{"README.md", "docs/dev/x.md", "LICENSE"}, want: Jobs{}},
		{name: "other", paths: []string{"tools/run.sh"}, want: both},
		{name: "rename_both_names", paths: []string{"internal/chief/a.go", "internal/writer/a.go"}, want: both},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, decisions := triggers.Jobs(dirs, tc.paths)
			if got != tc.want {
				t.Errorf("Jobs(%q) = %+v, want %+v", tc.paths, got, tc.want)
			}
			if got.Lint() != (tc.want.Product || tc.want.Dev) {
				t.Errorf("Lint() = %v for %+v", got.Lint(), got)
			}
			var paths []string
			for _, d := range decisions {
				paths = append(paths, d.Path)
			}
			if !slices.Equal(paths, tc.paths) {
				t.Errorf("decision paths = %q, want %q", paths, tc.paths)
			}
		})
	}

	t.Run("decision_records_rule_dir_and_jobs", func(t *testing.T) {
		_, decisions := triggers.Jobs(dirs, []string{"internal/writer/testdata/a.md", ".claude/x.sh"})
		want := []Decision{
			{Path: "internal/writer/testdata/a.md", Rule: RulePackage, Dir: "internal/writer/", Jobs: Jobs{Product: true}},
			{Path: ".claude/x.sh", Rule: RuleClaude, Jobs: Jobs{Dev: true}},
		}
		if !slices.Equal(decisions, want) {
			t.Errorf("decisions = %+v, want %+v", decisions, want)
		}
	})
}

func TestRuleString(t *testing.T) {
	cases := map[Rule]string{
		RuleUnset: "R?", RuleClassifier: "R1", RuleClaude: "R2", RuleDeletedPkg: "R3",
		RulePackage: "R4", RuleExtension: "R5", RuleNonCode: "R6", RuleOther: "R7", RuleOther + 1: "R?",
	}
	for rule, want := range cases {
		if got := rule.String(); got != want {
			t.Errorf("Rule(%d).String() = %q, want %q", int(rule), got, want)
		}
	}
}
