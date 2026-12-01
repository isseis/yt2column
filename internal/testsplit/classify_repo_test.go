//go:build test

package testsplit

import (
	"bytes"
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// tempRepo is a small module in a git repository. Its working tree never
// changes, so its lists are computed once; each scenario commits a base and a
// head tree built from the working tree's commit and points HEAD at the head.
type tempRepo struct {
	t    *testing.T
	dir  string
	env  []string
	tree string // the tree of the working tree's commit
	root string // the working tree's commit
}

// tempRepoFiles is the working tree. cmd/p is the product root and cmd/w the
// js/wasm product root; cmd/d is the development root. internal/s is shared,
// internal/po and internal/do belong to one side, internal/wo is built only
// for js/wasm, and internal/th is a test helper only internal/po's test
// imports.
func tempRepoFiles(goLine string) map[string]string {
	return map[string]string{
		"go.mod":                    "module example.com/m\n\n" + goLine + "\n",
		"cmd/p/main.go":             "package main\n\nimport (\n\t\"example.com/m/internal/po\"\n\t\"example.com/m/internal/s\"\n)\n\nfunc main() { po.P(); s.S() }\n",
		"cmd/w/main.go":             "//go:build js && wasm\n\npackage main\n\nimport \"example.com/m/internal/wo\"\n\nfunc main() { wo.W() }\n",
		"cmd/d/main.go":             "package main\n\nimport (\n\t\"example.com/m/internal/do\"\n\t\"example.com/m/internal/s\"\n)\n\nfunc main() { do.D(); s.S() }\n",
		"internal/s/s.go":           "package s\n\nfunc S() {}\n",
		"internal/po/po.go":         "package po\n\nfunc P() {}\n",
		"internal/po/po_test.go":    "//go:build test\n\npackage po\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/internal/th\"\n)\n\nfunc TestP(t *testing.T) { th.H() }\n",
		"internal/th/th.go":         "package th\n\nfunc H() {}\n",
		"internal/do/do.go":         "package do\n\nfunc D() {}\n",
		"internal/wo/wo.go":         "//go:build js && wasm\n\npackage wo\n\nfunc W() {}\n",
		"extension/src/a.ts":        "export {};\n",
		"docs/guide.md":             "guide\n",
		"internal/po/testdata/x.md": "x\n",
	}
}

// ignoredSubmodule declares the submodule lib with ignore = all.
const ignoredSubmodule = "[submodule \"lib\"]\n\tpath = lib\n\turl = ./lib\n\tignore = all\n"

var tempRepoRoots = Roots{
	Product:     []string{"./cmd/p"},
	ProductWasm: []string{"./cmd/w"},
	DevCommands: []string{"./cmd/d"},
}

// repoGoLine returns the go line of this repository's go.mod, so the
// temporary module builds with the local toolchain (GOTOOLCHAIN=local).
func repoGoLine(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.HasPrefix(line, "go ") {
			return line
		}
	}
	t.Fatal("go.mod has no go line")
	return ""
}

func newTempRepo(t *testing.T) *tempRepo {
	t.Helper()
	dir := t.TempDir()
	env := append(cmdrunner.GitEnv(os.Environ()),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	r := &tempRepo{t: t, dir: dir, env: env}
	for path, content := range tempRepoFiles(repoGoLine(t)) {
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r.git(nil, "init", "-q", "-b", "main")
	r.git(nil, "add", "-A")
	r.git(nil, "commit", "-q", "-m", "working tree")
	r.root = r.git(nil, "rev-parse", "HEAD")
	r.tree = r.git(nil, "rev-parse", "HEAD^{tree}")
	return r
}

// git runs git in the repository and returns its trimmed output.
func (r *tempRepo) git(extraEnv []string, args ...string) string {
	return r.gitInput(extraEnv, nil, args...)
}

func (r *tempRepo) gitInput(extraEnv []string, stdin []byte, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = append(slices.Clone(r.env), extraEnv...)
	cmd.Stdin = bytes.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		r.t.Fatalf("git %q: %v: %s", args, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// gitlinkPrefix marks a change's content as a submodule commit: the rest is
// the commit ID the gitlink records.
const gitlinkPrefix = "gitlink:"

// commit commits the working tree's tree with changes applied (a nil content
// removes the path, and a content starting with gitlinkPrefix makes a gitlink) on top of parent, and returns the commit. Paths are given
// to git NUL-terminated, so any byte but NUL may be in a name.
func (r *tempRepo) commit(parent string, changes map[string]*string) string {
	r.t.Helper()
	index := []string{"GIT_INDEX_FILE=" + filepath.Join(r.t.TempDir(), "index")}
	r.git(index, "read-tree", r.tree)
	var info bytes.Buffer
	for path, content := range changes {
		if content == nil {
			info.WriteString("0 0000000000000000000000000000000000000000\t" + path + "\x00")
			continue
		}
		if id, ok := strings.CutPrefix(*content, gitlinkPrefix); ok {
			info.WriteString("160000 " + id + "\t" + path + "\x00")
			continue
		}
		blob := r.gitInput(nil, []byte(*content), "hash-object", "-w", "--stdin")
		info.WriteString("100644 " + blob + "\t" + path + "\x00")
	}
	r.gitInput(index, info.Bytes(), "update-index", "-z", "--index-info")
	tree := r.git(index, "write-tree")
	return r.git(nil, "commit-tree", tree, "-p", parent, "-m", "scenario")
}

func TestClassifyTempRepo(t *testing.T) {
	r := newTempRepo(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(r.dir, link); err != nil {
		t.Fatal(err)
	}
	// The repository is reached through a symbolic link, so go list prints
	// directories under another path than the one given.
	repo, err := NewRepo(link, r.env, tempRepoRoots)
	if err != nil {
		t.Fatalf("NewRepo: %v", err)
	}
	// The working tree is the same in every scenario, so its lists are
	// computed once, which keeps the number of go list runs down.
	lists, err := repo.lists(t.Context())
	if err != nil {
		t.Fatalf("lists: %v", err)
	}
	repo.lists = func(context.Context) (Lists, error) { return lists, nil }

	none := Jobs{}
	both := Jobs{Product: true, Dev: true}
	product := Jobs{Product: true}
	dev := Jobs{Dev: true}
	cases := []struct {
		name       string
		base, head map[string]*string
		want       Jobs
		// rules are the expected rule of each changed path.
		rules map[string]Rule
	}{
		{
			name: "claude_only", head: map[string]*string{".claude/commands/x.md": new("x")}, want: dev,
			rules: map[string]Rule{".claude/commands/x.md": RuleClaude},
		},
		{
			name: "markdown_in_package_testdata", head: map[string]*string{"internal/po/testdata/x.md": new("changed")}, want: product,
			rules: map[string]Rule{"internal/po/testdata/x.md": RulePackage},
		},
		{
			name: "noncode_only", head: map[string]*string{"docs/guide.md": new("changed"), "README.md": new("r"), "LICENSE": new("l")}, want: none,
			rules: map[string]Rule{"docs/guide.md": RuleNonCode, "README.md": RuleNonCode, "LICENSE": RuleNonCode},
		},
		{name: "no_change", want: none, rules: map[string]Rule{}},
		{
			name: "build_config", head: map[string]*string{"go.mod": new("module example.com/m\n")}, want: both,
			rules: map[string]Rule{"go.mod": RuleClassifier},
		},
		{
			name: "deleted_package", base: map[string]*string{"internal/gone/a.go": new("package gone\n"), "internal/gone/README.md": new("r")}, want: both,
			rules: map[string]Rule{"internal/gone/a.go": RuleDeletedPkg, "internal/gone/README.md": RuleDeletedPkg},
		},
		{
			name: "other", head: map[string]*string{"tools/x.sh": new("x")}, want: both,
			rules: map[string]Rule{"tools/x.sh": RuleOther},
		},
		{
			name: "extension_source_only", head: map[string]*string{"extension/src/a.ts": new("export const a = 1;\n")}, want: none,
			rules: map[string]Rule{"extension/src/a.ts": RuleExtension},
		},
		{
			name: "extension_classifier_script", head: map[string]*string{"extension/scripts/wasm-dep-dirs.sh": new("x"), "extension/scripts/has-extension-changes.sh": new("x")}, want: both,
			rules: map[string]Rule{"extension/scripts/wasm-dep-dirs.sh": RuleClassifier, "extension/scripts/has-extension-changes.sh": RuleClassifier},
		},
		{
			name: "shared_package", head: map[string]*string{"internal/s/notes.txt": new("n")}, want: both,
			rules: map[string]Rule{"internal/s/notes.txt": RulePackage},
		},
		{
			name: "product_only_and_test_helper", head: map[string]*string{"internal/po/po.go": new("package po\n\nfunc P() { _ = 1 }\n"), "internal/th/notes.txt": new("n")}, want: product,
			rules: map[string]Rule{"internal/po/po.go": RulePackage, "internal/th/notes.txt": RulePackage},
		},
		{
			name: "dev_only", head: map[string]*string{"internal/do/notes.md": new("n"), "cmd/d/notes.md": new("n")}, want: dev,
			rules: map[string]Rule{"internal/do/notes.md": RulePackage, "cmd/d/notes.md": RulePackage},
		},
		{
			name: "wasm_only_package", head: map[string]*string{"internal/wo/README.md": new("r"), "cmd/w/README.md": new("r")}, want: product,
			rules: map[string]Rule{"internal/wo/README.md": RulePackage, "cmd/w/README.md": RulePackage},
		},
		{
			name: "control_characters", head: map[string]*string{"docs/a\tb\nc.md": new("x"), "internal/do/x\ny.txt": new("y")}, want: dev,
			rules: map[string]Rule{"docs/a\tb\nc.md": RuleNonCode, "internal/do/x\ny.txt": RulePackage},
		},
		{
			name: "rename_counts_both_names", base: map[string]*string{"docs/notes.md": new("same\n")}, head: map[string]*string{"internal/po/notes.md": new("same\n")}, want: product,
			rules: map[string]Rule{"docs/notes.md": RuleNonCode, "internal/po/notes.md": RulePackage},
		},
		// A .gitmodules that tells git to ignore the submodule must not hide
		// its bump, which runs both jobs.
		{
			name:  "ignored_submodule_bump",
			base:  map[string]*string{".gitmodules": new(ignoredSubmodule), "lib": new(gitlinkPrefix + strings.Repeat("1", 40))},
			head:  map[string]*string{".gitmodules": new(ignoredSubmodule), "lib": new(gitlinkPrefix + strings.Repeat("2", 40)), "README.md": new("r")},
			want:  both,
			rules: map[string]Rule{"lib": RuleOther, "README.md": RuleNonCode},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := r.commit(r.root, tc.base)
			head := r.commit(base, tc.head)
			r.git(nil, "update-ref", "--no-deref", "HEAD", head)

			res := repo.Classify(t.Context(), base)
			if res.Reason != ReasonNone {
				t.Fatalf("Reason = %q (detail %s), want none", res.Reason, res.detail)
			}
			if res.Jobs != tc.want {
				t.Errorf("Jobs = %+v, want %+v", res.Jobs, tc.want)
			}
			got := map[string]Rule{}
			for _, d := range res.Decisions {
				got[d.Path] = d.Rule
			}
			if !maps.Equal(got, tc.rules) {
				t.Errorf("rules = %q, want %q", got, tc.rules)
			}
		})
	}

	// The plan asks for the log line of a path git really wrote with a
	// control character, end to end; TestClassifyLog pins the form.
	t.Run("log_quotes_control_characters", func(t *testing.T) {
		base := r.commit(r.root, nil)
		head := r.commit(base, map[string]*string{"internal/do/x\ny.txt": new("y")})
		r.git(nil, "update-ref", "--no-deref", "HEAD", head)
		var log bytes.Buffer
		if err := WriteLog(&log, repo.Classify(t.Context(), base)); err != nil {
			t.Fatal(err)
		}
		if want := `testsplit: path "internal/do/x\ny.txt" rule=R4 dir="internal/do/" product=false dev=true`; !strings.Contains(log.String(), want+"\n") {
			t.Errorf("log =\n%s\nwant a line %s", log.String(), want)
		}
	})
}
