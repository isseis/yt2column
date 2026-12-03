//go:build test

package decide

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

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
// fixprroute.Classify decides for the same input through a plain git runner,
// not the subcommand's adapter: a caller with another GitRunner, as the chief
// tool has, gets the same class.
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
			if got := formatFixprRoute(fixprroute.Classify(context.Background(), plainGit{dir: inv.Dir, env: gitEnv(inv)}, pr, hID, cID)); got != tt.want {
				t.Fatalf("Classify through a plain runner gives %q, the subcommand %q", got, tt.want)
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
		inv, _, stderr := f.inv(c, "fixpr-route", good)
		inv.Stdout = failingWriter{}
		if code, err := runWithErr(context.Background(), inv); code != exitFail || !errors.Is(err, errClosed) || !strings.HasPrefix(stderr.String(), fixprRouteStderrPrefix) {
			t.Fatalf("code=%d err=%v stderr=%q, want exit 1 with a prefixed reason", code, err, stderr)
		}
	})
	t.Run("a relative facts file", func(t *testing.T) {
		t.Parallel()
		// The same file named by an absolute path and by a path relative
		// to the repository gives the same decided class.
		abs, absOut, _ := f.inv(c, "fixpr-route", good)
		if code, err := runWithErr(context.Background(), abs); code != exitOK || err != nil || !strings.HasPrefix(absOut.String(), "CLASS ") {
			t.Fatalf("absolute: code=%d err=%v stdout=%q", code, err, absOut)
		}
		rel, err := filepath.Rel(f.dir, good)
		if err != nil || filepath.IsAbs(rel) {
			t.Fatalf("relative path of %s: %q, %v", good, rel, err)
		}
		inv, stdout, _ := f.inv(c, "fixpr-route", rel)
		if code, err := runWithErr(context.Background(), inv); code != exitOK || err != nil || stdout.String() != absOut.String() {
			t.Fatalf("relative: code=%d err=%v stdout=%q, want %q", code, err, stdout, absOut)
		}
	})
}

// errClosed is the error of failingWriter.
var errClosed = errors.New("closed")

// failingWriter fails every write.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errClosed }

// plainGit runs git with os/exec, reading its whole standard output, and
// reports an output past maxOutput as fixprroute.ErrOutputTooLarge.
type plainGit struct {
	dir string
	env []string
}

func (g plainGit) Git(ctx context.Context, args []string, maxOutput int) ([]byte, int, error) {
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // fixprroute's fixed arguments
	cmd.Dir, cmd.Env = g.dir, g.env
	out, err := cmd.Output()
	if len(out) > maxOutput {
		return nil, 0, fixprroute.ErrOutputTooLarge
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return out, exitErr.ExitCode(), nil
	}
	return out, 0, err
}

// overCapRevParse makes every rev-parse go past its cap.
type overCapRevParse struct{ inner fixprroute.GitRunner }

func (g overCapRevParse) Git(ctx context.Context, args []string, maxOutput int) ([]byte, int, error) {
	if slices.Contains(args, "rev-parse") {
		return nil, 0, fmt.Errorf("rev-parse: %w", fixprroute.ErrOutputTooLarge)
	}
	return g.inner.Git(ctx, args, maxOutput)
}

// failingRevParse makes every rev-parse exit 128.
type failingRevParse struct{ inner fixprroute.GitRunner }

func (g failingRevParse) Git(ctx context.Context, args []string, maxOutput int) ([]byte, int, error) {
	if slices.Contains(args, "rev-parse") {
		return nil, 128, nil
	}
	return g.inner.Git(ctx, args, maxOutput)
}

// TestClassifyHeadTooLarge decides too_large when the rev-parse of HEAD goes
// past its cap, and git_failed when it fails otherwise.
func TestClassifyHeadTooLarge(t *testing.T) {
	t.Parallel()
	f, h, c := fixprRouteCase(t, "high", func(f *repoFixture) { f.write("x.go", []byte("package x\n")) })
	inv, _, _ := f.inv(c)
	hID, _ := fixprroute.ParseCommitID(h)
	cID, _ := fixprroute.ParseCommitID(c)
	pr, err := fixprroute.NewPRFacts(41, fixprRouteURL, hID, fixprRouteBranch, "main")
	if err != nil {
		t.Fatal(err)
	}
	if got := formatFixprRoute(classifyHead(context.Background(), overCapRevParse{inner: fixprRouteGit{inv: inv}}, pr, cID)); got != "UNDECIDED too_large\n" {
		t.Errorf("over-cap rev-parse = %q, want UNDECIDED too_large", got)
	}
	if got := formatFixprRoute(classifyHead(context.Background(), failingRevParse{inner: fixprRouteGit{inv: inv}}, pr, cID)); got != "UNDECIDED git_failed\n" {
		t.Errorf("failing rev-parse = %q, want UNDECIDED git_failed", got)
	}
}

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
	// git's graft-file notice does not take up the cap of a commit read.
	if out, _, err := git.Git(ctx, []string{"rev-parse", "--verify", "--quiet", "HEAD^{commit}"}, 64); err != nil || strings.TrimSpace(string(out)) != h {
		t.Fatalf("rev-parse HEAD^{commit} under a 64-byte cap = (%q, %v)", out, err)
	}
}

// TestFixprRouteGitStoppedGit fails a git that the time limit, its caller,
// or a signal stopped, and never reads one stopped after it went past the cap
// as an over-cap output.
// It puts a fake git first on PATH, which exec looks the command up in, so it
// does not run in parallel.
func TestFixprRouteGitStoppedGit(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	fake := func(t *testing.T, script string, timeout time.Duration) fixprRouteGit {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil { //nolint:gosec // an executable test script
			t.Fatal(err)
		}
		dir := t.TempDir()
		return fixprRouteGit{inv: Invocation{Dir: dir, Path: os.Getenv("PATH"), Home: dir, TmpDir: dir}, timeout: timeout}
	}
	ctx := context.Background()
	t.Run("past the time limit", func(t *testing.T) {
		if _, _, err := fake(t, "exec /bin/sleep 10", 300*time.Millisecond).Git(ctx, []string{"rev-parse", "HEAD"}, 64); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want context.DeadlineExceeded", err)
		}
	})
	t.Run("past the cap and then stopped", func(t *testing.T) {
		// The fake writes past the cap and then marks itself ready; only
		// then is its run stopped, so the output is past the cap first.
		git := fake(t, "/usr/bin/head -c 100 /dev/zero; : > ready; exec /bin/sleep 30", time.Minute)
		ready := filepath.Join(git.inv.Dir, "ready")
		stopped, stop := context.WithCancel(ctx)
		defer stop()
		go func() {
			for {
				if _, err := os.Stat(ready); err == nil {
					time.Sleep(200 * time.Millisecond)
					stop()
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		}()
		if _, _, err := git.Git(stopped, []string{"rev-parse", "HEAD"}, 8); err == nil || errors.Is(err, fixprroute.ErrOutputTooLarge) {
			t.Fatalf("err = %v, want a failure that is not fixprroute.ErrOutputTooLarge", err)
		}
	})
	t.Run("killed by a signal", func(t *testing.T) {
		if _, exit, err := fake(t, "kill -9 $$", time.Minute).Git(ctx, []string{"rev-parse", "HEAD"}, 64); err == nil {
			t.Fatalf("exit = %d with no error, want a failure", exit)
		}
	})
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
