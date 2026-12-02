//go:build test

package decide

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/isseis/yt2column/internal/fixprroute"
)

const (
	fixprRoutePlan   = "docs/tasks/0100_sample/03_implementation_plan.md"
	fixprRouteURL    = "https://github.com/example/repo/pull/41"
	fixprRouteBranch = "octo/0100-sample-02"
)

// fixprRoutePlanText fills the plan template: value is the requirement ("" for
// no requirement line), and the created checkbox is checked with the URL when
// created is true.
func fixprRoutePlanText(t *testing.T, value string, created bool) []byte {
	t.Helper()
	text := string(readTestdata(t, "fixpr_route_plan.md"))
	if value == "" {
		var kept []string
		for line := range strings.SplitSeq(text, "\n") {
			if !strings.Contains(line, "{{VALUE}}") {
				kept = append(kept, line)
			}
		}
		text = strings.Join(kept, "\n")
	}
	mark, url := " ", ""
	if created {
		mark, url = "x", ": "+fixprRouteURL
	}
	return []byte(strings.NewReplacer("{{VALUE}}", value, "{{MARK}}", mark, "{{URL}}", url).Replace(text))
}

// fixprRouteCase builds a repository whose origin/main C has _context.md and,
// when cValue is not "-", the plan with requirement cValue; the PR's branch H
// then runs edit. It returns the fixture, H, and C.
func fixprRouteCase(t *testing.T, cValue string, edit func(f *repoFixture)) (*repoFixture, string, string) {
	t.Helper()
	f := newRepoFixture(t)
	f.write(contextDocRepoPath, []byte(minimalValidContext))
	if cValue != "-" {
		f.write(fixprRoutePlan, fixprRoutePlanText(t, cValue, false))
	}
	c := f.commit("main")
	f.git("switch", "-q", "-c", fixprRouteBranch)
	edit(f)
	return f, f.commit("branch"), c
}

// factsFile writes gh pr view's output for the test PR at head to a file
// outside the repository and returns its path.
func factsFile(t *testing.T, head, base string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pr.json")
	out := `{"number":41,"url":"` + fixprRouteURL + `","headRefOid":"` + head + `","headRefName":"` + fixprRouteBranch + `","baseRefName":"` + base + `"}`
	if err := os.WriteFile(path, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRunFixprRoute runs the subcommand on each kind of result and checks its
// lines and its exit status, and that they name the class, reason, and value
// fixprroute.Classify decides for the same input. The chief tool's side of the
// agreement is checked where chief calls Classify.
func TestRunFixprRoute(t *testing.T) {
	t.Parallel()
	bound := func(value string) func(f *repoFixture) {
		return func(f *repoFixture) { f.write(fixprRoutePlan, fixprRoutePlanText(t, value, true)) }
	}
	tests := []struct {
		name   string
		cValue string
		edit   func(f *repoFixture)
		base   string
		head   func(h, c string) string
		want   string
	}{
		{
			"plan PR", "standard+high-review", bound("low"), "main", nil,
			"CLASS standard+high-review\nROW fixpr-standard+high-review\nVALUE standard+high-review\n",
		},
		{"old value", "opus", bound("opus"), "main", nil, "CLASS high\nROW fixpr-high\nVALUE high (from opus)\n"},
		{
			"unreadable value", "bogus\x01\\x", bound("high"), "main", nil,
			"CLASS other\nROW fixpr-other\nOTHER value_unreadable\nVALUE unreadable bogus\\x01\\\\x\n",
		},
		{"no value", "", bound("high"), "main", nil, "CLASS other\nROW fixpr-other\nOTHER value_absent\nVALUE absent\n"},
		{"documents PR", "-", func(f *repoFixture) {
			f.write("docs/tasks/0100_sample/01_requirements.md", []byte("req\n"))
		}, "main", nil, "CLASS documents\nROW fixpr-documents\n"},
		{
			"other PR", "-", func(f *repoFixture) { f.write("x.go", []byte("package x\n")) }, "main", nil,
			"CLASS other\nROW fixpr-other\nOTHER no_plan_line\n",
		},
		{"plan not on origin/main", "-", bound("high"), "main", nil, "CLASS other\nROW fixpr-other\nOTHER no_plan_on_main\n"},
		{"base not main", "high", bound("high"), "release", nil, "UNDECIDED base_not_main\n"},
		{"head not checked out", "high", bound("high"), "main", func(_, c string) string { return c }, "UNDECIDED head_mismatch\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, h, c := fixprRouteCase(t, tt.cValue, tt.edit)
			prHead := h
			if tt.head != nil {
				prHead = tt.head(h, c)
			}
			facts := factsFile(t, prHead, tt.base)
			inv, stdout, stderr := f.inv(c, "fixpr-route", facts)
			code, err := runWithErr(context.Background(), inv)
			if code != exitOK || err != nil || stderr.Len() != 0 {
				t.Fatalf("code=%d err=%v stderr=%q", code, err, stderr)
			}
			if stdout.String() != tt.want {
				t.Fatalf("stdout = %q, want %q", stdout, tt.want)
			}
			raw, err := os.ReadFile(facts) //nolint:gosec // the test's own file
			if err != nil {
				t.Fatal(err)
			}
			pr, err := fixprroute.ParsePRView(raw)
			if err != nil {
				t.Fatal(err)
			}
			hID, _ := fixprroute.ParseCommitID(h)
			cID, _ := fixprroute.ParseCommitID(c)
			if got := formatFixprRoute(fixprroute.Classify(context.Background(), fixprRouteGit{inv: inv}, pr, hID, cID)); got != tt.want {
				t.Fatalf("Classify gives %q, the subcommand %q", got, tt.want)
			}
		})
	}
}

// TestRunFixprRouteUndecidedAndError fails with exit status 1, nothing on
// standard output, and a prefixed reason for each contract failure, and
// exits 0 with UNDECIDED git_failed when HEAD cannot be resolved.
func TestRunFixprRouteUndecidedAndError(t *testing.T) {
	t.Parallel()
	f, h, c := fixprRouteCase(t, "high", func(f *repoFixture) { f.write("x.go", []byte("package x\n")) })
	good := factsFile(t, h, "main")
	big := filepath.Join(t.TempDir(), "big.json")
	if err := os.WriteFile(big, []byte(strings.Repeat(" ", fixprRouteMaxFacts+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	titled := filepath.Join(t.TempDir(), "titled.json")
	raw, err := os.ReadFile(good) //nolint:gosec // the test's own file
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(titled, []byte(strings.Replace(string(raw), "{", `{"title":"x",`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := []struct {
		name       string
		originMain string
		args       []string
		want       error
	}{
		{"no file", c, nil, errUsage},
		{"two files", c, []string{good, good}, errUsage},
		{"origin/main of another form", c[:12], []string{good}, errUsage},
		{"missing file", c, []string{filepath.Join(t.TempDir(), "none.json")}, errFixprRouteFacts},
		{"a directory", c, []string{t.TempDir()}, errFixprRouteFacts},
		{"over 64 KiB", c, []string{big}, errFixprRouteFacts},
		{"a title member", c, []string{titled}, fixprroute.ErrPRFacts},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			inv, stdout, stderr := f.inv(tt.originMain, append([]string{"fixpr-route"}, tt.args...)...)
			code, err := runWithErr(context.Background(), inv)
			if code != exitFail || !errors.Is(err, tt.want) || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), fixprRouteStderrPrefix) {
				t.Fatalf("code=%d err=%v stdout=%q stderr=%q", code, err, stdout, stderr)
			}
		})
	}
	t.Run("a FIFO", func(t *testing.T) {
		t.Parallel()
		fifo := filepath.Join(t.TempDir(), "pr.json")
		if err := syscall.Mkfifo(fifo, 0o600); err != nil {
			t.Skipf("mkfifo: %v", err)
		}
		inv, stdout, _ := f.inv(c, "fixpr-route", fifo)
		if code, err := runWithErr(context.Background(), inv); code != exitFail || !errors.Is(err, errFixprRouteFacts) || stdout.Len() != 0 {
			t.Fatalf("code=%d err=%v stdout=%q", code, err, stdout)
		}
	})
	t.Run("standard output fails", func(t *testing.T) {
		t.Parallel()
		inv, _, _ := f.inv(c, "fixpr-route", good)
		inv.Stdout = failingWriter{}
		if code, err := runWithErr(context.Background(), inv); code != exitFail || err == nil {
			t.Fatalf("code=%d err=%v, want exit 1", code, err)
		}
	})
	t.Run("a relative facts file", func(t *testing.T) {
		t.Parallel()
		inv, stdout, _ := f.inv(c, "fixpr-route", "pr.json")
		inv.Dir = filepath.Dir(good)
		// The facts directory is not a repository, so HEAD cannot be
		// resolved: the file was read, and the decision gives no class.
		if code, err := runWithErr(context.Background(), inv); code != exitOK || err != nil || stdout.String() != "UNDECIDED git_failed\n" {
			t.Fatalf("code=%d err=%v stdout=%q", code, err, stdout)
		}
	})
}

// failingWriter fails every write.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

// TestFixprRouteGitMapsFailures maps an output past the cap to
// fixprroute.ErrOutputTooLarge, a failing exit to its status with no error,
// and a missing cap to an error.
func TestFixprRouteGitMapsFailures(t *testing.T) {
	t.Parallel()
	f := newRepoFixture(t)
	h := f.commit("one")
	inv, _, _ := f.inv(h)
	git := fixprRouteGit{inv: inv}
	ctx := context.Background()
	if out, exit, err := git.Git(ctx, []string{"rev-parse", "HEAD"}, 64); err != nil || exit != 0 || strings.TrimSpace(string(out)) != h {
		t.Fatalf("rev-parse = (%q, %d, %v)", out, exit, err)
	}
	if _, _, err := git.Git(ctx, []string{"rev-parse", "HEAD"}, 8); !errors.Is(err, fixprroute.ErrOutputTooLarge) {
		t.Fatalf("over the cap: err = %v, want ErrOutputTooLarge", err)
	}
	if _, exit, err := git.Git(ctx, []string{"rev-parse", "--verify", "--quiet", "refs/heads/none"}, 64); err != nil || exit != 1 {
		t.Fatalf("missing ref = (%d, %v), want (1, nil)", exit, err)
	}
	if _, _, err := git.Git(ctx, []string{"rev-parse", "HEAD"}, 0); !errors.Is(err, errGit) {
		t.Fatalf("no cap: err = %v, want errGit", err)
	}
}

// TestEscapeValue keeps a written value on one line and tells each escaped
// form apart from the text it stands for.
func TestEscapeValue(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"high":           "high",
		"a\\b":           `a\\b`,
		"a\tb\x7f":       `a\x09b\x7f`,
		"a\xffb":         `a\xffb`,
		"a\u2028b\u202e": `a\u+2028b\u+202E`,
		"a\u0085b":       `a\u+0085b`,
		"\u9ad8":         "\u9ad8",
	} {
		if got := escapeValue([]byte(in)); got != want {
			t.Errorf("escapeValue(%q) = %q, want %q", in, got, want)
		}
	}
}
