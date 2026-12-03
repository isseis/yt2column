//go:build test

package chief

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/fixprroute"
)

// stubRunner is a runner that returns a fixed result and keeps the options
// and arguments it was made and run with.
type stubRunner struct {
	out  []byte
	err  error
	seen *stubSeen
}

type stubSeen struct {
	opts  cmdrunner.Options
	args  []string
	limit time.Duration
}

func (s stubRunner) Run(ctx context.Context, _ string, args ...string) ([]byte, error) {
	s.seen.args = slices.Clone(args)
	if deadline, ok := ctx.Deadline(); ok {
		s.seen.limit = time.Until(deadline)
	}
	return s.out, s.err
}

// stubFixprGit returns a fixprGit in dir whose git returns out and err.
func stubFixprGit(out []byte, err error) (fixprGit, *stubSeen) {
	seen := &stubSeen{}
	cmds := NewCommands(func(o cmdrunner.Options) cmdrunner.Runner {
		seen.opts = o
		return stubRunner{out: out, err: err, seen: seen}
	}, []string{"PATH=/x"})
	return NewGitReader(cmds).fixprGit("/task/tree"), seen
}

// TestFixprGitPassesTheCallAsGiven checks what reaches git: the cap of the
// call, the worktree, git's time limit, and the arguments after the
// hardening options with the option fixprroute puts first given once.
func TestFixprGitPassesTheCallAsGiven(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"with the leading option":    {noReplaceObjects, "merge-base", "--all", "a", "b"},
		"without the leading option": {"merge-base", "--all", "a", "b"},
	} {
		t.Run(name, func(t *testing.T) {
			g, seen := stubFixprGit([]byte("out"), nil)
			out, exit, err := g.Git(t.Context(), args, 1234)
			if err != nil || exit != 0 || string(out) != "out" {
				t.Fatalf("Git = %q, %d, %v", out, exit, err)
			}
			if seen.opts.MaxOutput != 1234 || seen.opts.Dir != "/task/tree" {
				t.Errorf("options = %+v, want the cap 1234 in /task/tree", seen.opts)
			}
			if seen.limit <= 0 || seen.limit > gitTimeout {
				t.Errorf("time limit = %v, want at most %v", seen.limit, gitTimeout)
			}
			hardening := cmdrunner.GitHardening()
			if !slices.Equal(seen.args[:len(hardening)], hardening) {
				t.Fatalf("git ran without the hardening options first: %v", seen.args)
			}
			if got := seen.args[len(hardening):]; !slices.Equal(got, []string{"merge-base", "--all", "a", "b"}) {
				t.Errorf("arguments after the hardening options = %v", got)
			}
		})
	}
}

// TestFixprGitResults checks how each outcome of git reaches fixprroute: an
// exit status with its output and no error, the cap as
// fixprroute.ErrOutputTooLarge, and a git with no exit status as an error.
func TestFixprGitResults(t *testing.T) {
	t.Parallel()
	exit := func(code int) *cmdrunner.ExitError {
		return &cmdrunner.ExitError{Code: code, Stdout: []byte("partial")}
	}
	plain := errors.New("git is not installed")
	// A git killed by a signal returns this error itself.
	signal := exit(-1)
	for name, tc := range map[string]struct {
		err      error
		wantOut  string
		wantExit int
		wantErr  error
	}{
		"exit 1":                   {err: exit(1), wantOut: "partial", wantExit: 1},
		"exit 128":                 {err: exit(128), wantOut: "partial", wantExit: 128},
		"killed by a signal":       {err: signal, wantErr: signal},
		"the time limit":           {err: errors.Join(context.DeadlineExceeded, exit(0)), wantErr: context.DeadlineExceeded},
		"cancelled":                {err: errors.Join(context.Canceled, exit(1)), wantErr: context.Canceled},
		"past the cap":             {err: cmdrunner.ErrOutputTooLarge, wantErr: fixprroute.ErrOutputTooLarge},
		"a git that did not start": {err: plain, wantErr: plain},
	} {
		t.Run(name, func(t *testing.T) {
			g, _ := stubFixprGit([]byte("ignored"), tc.err)
			out, code, err := g.Git(t.Context(), []string{"rev-parse", "HEAD"}, 64)
			if tc.wantErr == nil {
				if err != nil || code != tc.wantExit || string(out) != tc.wantOut {
					t.Errorf("Git = %q, %d, %v, want %q, %d", out, code, err, tc.wantOut, tc.wantExit)
				}
				return
			}
			if err == nil || out != nil || code != 0 {
				t.Fatalf("Git = %q, %d, %v, want an error", out, code, err)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

// TestFixprGitRefusesNoCap checks that a call without a positive cap runs no
// git: a zero or negative cap would mean no cap at all.
func TestFixprGitRefusesNoCap(t *testing.T) {
	t.Parallel()
	for _, maxOutput := range []int{0, -1} {
		g, seen := stubFixprGit(nil, nil)
		if _, _, err := g.Git(t.Context(), []string{"rev-parse", "HEAD"}, maxOutput); !errors.Is(err, errNoOutputCap) {
			t.Errorf("Git with the cap %d = %v, want errNoOutputCap", maxOutput, err)
		}
		if seen.args != nil {
			t.Errorf("git ran with the cap %d: %v", maxOutput, seen.args)
		}
	}
}

// TestFixprGitWithRealGit checks the cap on a real git: a read of exactly the
// cap is returned, and one byte more is fixprroute.ErrOutputTooLarge, not a
// cut output.
func TestFixprGitWithRealGit(t *testing.T) {
	repo := newTestRepo(t)
	repo.Write("big.txt", strings.Repeat("x", 100))
	head := repo.CommitAll("big")
	g := NewGitReader(repo.RealCommands()).fixprGit(repo.Dir)
	read := []string{noReplaceObjects, "cat-file", "blob", head + ":big.txt"}
	if out, exit, err := g.Git(t.Context(), read, 100); err != nil || exit != 0 || len(out) != 100 {
		t.Errorf("a read at the cap: %d bytes, %d, %v", len(out), exit, err)
	}
	if _, _, err := g.Git(t.Context(), read, 99); !errors.Is(err, fixprroute.ErrOutputTooLarge) {
		t.Errorf("a read over the cap: %v, want fixprroute.ErrOutputTooLarge", err)
	}
}

// TestRecorderPassesOnlyFixprrouteReads pins the recorder's rule for the
// reads fixprroute makes through chief: only their exact forms pass, since
// diff and grep can start another program and merge-base without --all
// and cat-file with a conversion are other operations.
func TestRecorderPassesOnlyFixprrouteReads(t *testing.T) {
	t.Parallel()
	const c1, c2 = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	// The edits start from the forms the recorder passes.
	diff := append(slices.Clone(fixprrouteDiff), c1, c2, "--")
	grep := append(slices.Clone(fixprrouteGrep), "https://github.com/o/r/pull/41", c2, "--", fixprroutePlanPathspec)
	// TestRecorderPassesFixprrouteClassify passes fixprroute's own calls; the
	// index-flag read has no caller yet (the worktree check of chief detail
	// and chief send will make it), so it is passed here.
	if args := []string{"ls-files", "-v", "-z"}; !isReadOnly(recordedCall{name: gitProgram, args: args}) {
		t.Errorf("the recorder fails %v", args)
	}
	edit := func(args []string, f func([]string) []string) []string { return f(slices.Clone(args)) }
	fails := map[string][]string{
		"cat-file with a conversion":    {"cat-file", "--textconv", c1 + ":x"},
		"cat-file of a ref":             {"cat-file", "blob", "HEAD:x"},
		"merge-base without --all":      {"merge-base", c1, c2},
		"merge-base of a ref":           {"merge-base", "--all", "HEAD", c2},
		"diff with an external diff":    append(slices.Clone(diff), "--ext-diff"),
		"diff of refs":                  edit(diff, func(a []string) []string { a[len(a)-3] = "HEAD"; return a }),
		"diff without --no-ext-diff":    edit(diff, func(a []string) []string { a[4] = "--ext-diff"; return a }),
		"grep with a pager":             append(slices.Clone(grep), "-O", "cmd"),
		"grep as a regular expression":  edit(grep, func(a []string) []string { a[1] = "-G"; return a }),
		"grep of another pathspec":      edit(grep, func(a []string) []string { a[len(a)-1] = ":(glob)**"; return a }),
		"grep with an option for a URL": edit(grep, func(a []string) []string { a[len(fixprrouteGrep)] = "-O"; return a }),
		"grep of a URL of another form": edit(grep, func(a []string) []string { a[len(fixprrouteGrep)] = "http://github.com/o/r/pull/41"; return a }),
		"ls-files with another flag":    {"ls-files", "-v", "-z", "--others"},
	}
	for name, args := range fails {
		t.Run(name, func(t *testing.T) {
			if isReadOnly(recordedCall{name: gitProgram, args: args}) {
				t.Errorf("the recorder passes %v", args)
			}
		})
	}
}

// checkingRunner runs the real command after it checks, as the recorder
// does, that a git call is one the recorder passes as read-only, and keeps
// the subcommand of each.
type checkingRunner struct {
	t     *testing.T
	inner cmdrunner.Runner
	seen  *[]string
}

func (c checkingRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	hardening := cmdrunner.GitHardening()
	if name != gitProgram || !slices.Equal(args[:min(len(args), len(hardening))], hardening) {
		c.t.Errorf("not a hardened git call: %s %v", name, args)
		return nil, errNoReply
	}
	rest := args[len(hardening):]
	if !isReadOnly(recordedCall{name: name, args: rest}) {
		c.t.Errorf("the recorder would fail fixprroute's call: %v", rest)
	}
	*c.seen = append(*c.seen, rest[0])
	return c.inner.Run(ctx, name, args...)
}

// TestRecorderPassesFixprrouteClassify ties the recorder's forms of
// fixprroute's reads to the calls fixprroute really makes: a classification
// of a plan PR and of a documents PR on a real repository runs every one of
// them through fixprGit,
// and each must be one the recorder passes.
func TestRecorderPassesFixprrouteClassify(t *testing.T) {
	repo := newTestRepo(t)
	const plan = "docs/tasks/0001_x/03_implementation_plan.md"
	repo.Write(".claude/commands/_context.md", testContext)
	repo.Write(plan, string(docBeforeTheFirstPR(t)))
	main := repo.CommitAll("main")
	repo.Git("update-ref", "refs/remotes/origin/main", main)
	repo.Write(plan, string(planSample(t, "marker-opus.md")))
	repo.CommitAll("record the PR")
	// RealCommands points PATH at the test tools; its Commands are not used,
	// since this test wraps the runner itself.
	repo.RealCommands()
	var seen []string
	cmds := NewCommands(func(o cmdrunner.Options) cmdrunner.Runner {
		return checkingRunner{t: t, inner: cmdrunner.NewOS(o), seen: &seen}
	}, repo.Env())
	g := NewGitReader(cmds).fixprGit(repo.Dir)
	head, err := fixprroute.ResolveHead(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	originMain, err := fixprroute.ResolveOriginMain(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	// PR 1 is the plan's PR (the URL line path); PR 2 names no line, so the
	// branch's changed task document decides it (the diff path).
	for _, tc := range []struct {
		number int
		want   fixprroute.Class
	}{{1, fixprroute.ClassHigh}, {2, fixprroute.ClassDocuments}} {
		url := fmt.Sprintf("https://github.com/owner/repo/pull/%d", tc.number)
		pr, err := fixprroute.NewPRFacts(tc.number, url, head, "isseis/0001-x-01", "main")
		if err != nil {
			t.Fatal(err)
		}
		got := fixprroute.Classify(t.Context(), g, pr, head, originMain)
		if got.Undecided() != fixprroute.UndecidedNone || got.Class() != tc.want {
			t.Errorf("Classify PR %d = %v %v, want %v", tc.number, got.Class(), got.Undecided(), tc.want)
		}
	}
	for _, want := range []string{"rev-parse", "merge-base", "diff", "grep", "cat-file"} {
		if !slices.Contains(seen, want) {
			t.Errorf("fixprroute ran no %s, so its form is not checked: %v", want, seen)
		}
	}
}
