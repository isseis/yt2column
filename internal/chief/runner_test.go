//go:build test

package chief

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// TestCommandsEnvironment checks the environment, directory, and time limit
// each kind of command runs with: gh without GH_REPO and GH_HOST, git and gh
// without inherited GIT_* variables, herdr with the environment unchanged.
func TestCommandsEnvironment(t *testing.T) {
	t.Parallel()
	environ := []string{"GH_REPO=other/repo", "GH_HOST=example.com", "GIT_DIR=/elsewhere", "HERDR_PANE_ID=w1:p1", "KEEP=1"}
	rec := newRecorder(t)
	rec.reply("gh pr list", []byte("gh out"))
	rec.reply("git rev-parse HEAD", []byte("git out"))
	rec.reply("herdr agent list", []byte("herdr out"))
	cmds := rec.commands(environ)
	ctx := context.Background()
	for _, step := range []struct {
		want string
		run  func() ([]byte, error)
	}{
		{"gh out", func() ([]byte, error) { return cmds.gh(ctx, "/work/tree", "pr", "list") }},
		{"git out", func() ([]byte, error) { return cmds.git(ctx, "/work/tree", "rev-parse", "HEAD") }},
		{"herdr out", func() ([]byte, error) { return cmds.herdr(ctx, "agent", "list") }},
	} {
		if out, err := step.run(); err != nil || string(out) != step.want {
			t.Fatalf("output = %q, %v; want %q", out, err, step.want)
		}
	}
	calls := rec.recorded()
	if len(calls) != 3 {
		t.Fatalf("ran %d commands, want 3", len(calls))
	}
	cases := []struct {
		call    recordedCall
		dir     string
		limit   time.Duration
		has     []string
		hasNone []string
	}{
		{calls[0], "/work/tree", ghTimeout, []string{"KEEP=1", "HERDR_PANE_ID=w1:p1", "GIT_OPTIONAL_LOCKS=0"}, []string{"GH_REPO=other/repo", "GH_HOST=example.com", "GIT_DIR=/elsewhere"}},
		{calls[1], "/work/tree", gitTimeout, []string{"KEEP=1", "GH_REPO=other/repo", "GIT_OPTIONAL_LOCKS=0"}, []string{"GIT_DIR=/elsewhere"}},
		{calls[2], "", herdrTimeout, environ, nil},
	}
	if !slices.Equal(calls[2].env, environ) {
		t.Errorf("herdr env = %v, want exactly %v", calls[2].env, environ)
	}
	for _, c := range cases {
		t.Run(c.call.name, func(t *testing.T) {
			if c.call.dir != c.dir {
				t.Errorf("dir = %q, want %q", c.call.dir, c.dir)
			}
			for _, entry := range c.has {
				if !slices.Contains(c.call.env, entry) {
					t.Errorf("env lacks %s: %v", entry, c.call.env)
				}
			}
			for _, entry := range c.hasNone {
				if slices.Contains(c.call.env, entry) {
					t.Errorf("env has %s: %v", entry, c.call.env)
				}
			}
			if c.call.limit <= 0 || c.call.limit > c.limit || c.call.limit < c.limit-time.Second {
				t.Errorf("time left = %v, want just under %v", c.call.limit, c.limit)
			}
		})
	}
}

// TestHerdrEnvironmentNeverInherited checks that herdr gets the environment
// passed in even when it is empty: a nil one would inherit the process's.
func TestHerdrEnvironmentNeverInherited(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	rec.reply("herdr agent list", nil)
	if _, err := rec.commands(nil).herdr(context.Background(), "agent", "list"); err != nil {
		t.Fatal(err)
	}
	if env := rec.recorded()[0].env; env == nil || len(env) != 0 {
		t.Errorf("env = %#v, want an empty non-nil environment", env)
	}
}

// TestCommandsRejectRelativeDir checks that git and gh never run in a
// directory given relative to chief's own.
func TestCommandsRejectRelativeDir(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	cmds := rec.commands(nil)
	if _, err := cmds.git(context.Background(), "work/tree", "rev-parse", "HEAD"); !errors.Is(err, errRelativeDir) {
		t.Errorf("git error = %v, want errRelativeDir", err)
	}
	if _, err := cmds.gh(context.Background(), "", "pr", "list"); !errors.Is(err, errRelativeDir) {
		t.Errorf("gh error = %v, want errRelativeDir", err)
	}
	if calls := rec.recorded(); len(calls) != 0 {
		t.Errorf("ran %v", calls)
	}
}

// TestPSRunsTheFixedProgram checks the ps call the ancestry check makes: the
// absolute /bin/ps whatever PATH says, with the C locale and none of the
// process environment, with its own time limit and output cap.
func TestPSRunsTheFixedProgram(t *testing.T) {
	t.Parallel()
	environ := []string{"PATH=/tmp/fake-bin:/usr/bin", "LC_ALL=fr_FR.UTF-8", "KEEP=1"}
	rec := newRecorder(t)
	rec.reply("/bin/ps -A -o pid=,ppid=", []byte("    1     0\n"))
	if out, err := rec.commands(environ).ps(context.Background()); err != nil || string(out) != "    1     0\n" {
		t.Fatalf("ps = %q, %v", out, err)
	}
	calls := rec.recorded()
	if len(calls) != 1 {
		t.Fatalf("ran %d commands, want 1", len(calls))
	}
	c := calls[0]
	if c.name != "/bin/ps" || !slices.Equal(c.args, []string{"-A", "-o", "pid=,ppid="}) || c.dir != "" {
		t.Errorf("ran %q %v in %q; want /bin/ps -A -o pid=,ppid= with no directory", c.name, c.args, c.dir)
	}
	if !slices.Equal(c.env, []string{"LC_ALL=C"}) {
		t.Errorf("env = %v, want only LC_ALL=C", c.env)
	}
	if c.maxOutput != psMaxOutput {
		t.Errorf("output cap = %d, want psMaxOutput %d", c.maxOutput, psMaxOutput)
	}
	if c.limit <= 0 || c.limit > psTimeout {
		t.Errorf("time left = %v, want at most %v", c.limit, psTimeout)
	}
}

// TestGHRunnerRunsOnlyGH: the runner a package takes runs gh in the
// directory, without the variables that point gh elsewhere, and no other
// program.
func TestGHRunnerRunsOnlyGH(t *testing.T) {
	t.Parallel()
	r := newRecorder(t)
	r.reply("gh pr view 41", nil)
	run := r.commands([]string{"GH_REPO=o/r", "HOME=/h"}).ghRunner("/repo")
	if _, err := run.Run(context.Background(), ghProgram, "pr", "view", "41"); err != nil {
		t.Fatal(err)
	}
	if _, err := run.Run(context.Background(), gitProgram, "status"); !errors.Is(err, errNotGH) {
		t.Errorf("git: %v, want errNotGH", err)
	}
	calls := r.recorded()
	if len(calls) != 1 {
		t.Fatalf("%d calls, want one", len(calls))
	}
	if calls[0].dir != "/repo" || calls[0].limit <= 0 || calls[0].limit > ghTimeout || slices.Contains(calls[0].env, "GH_REPO=o/r") || !slices.Contains(calls[0].env, "HOME=/h") {
		t.Errorf("call %+v", calls[0])
	}
}

// TestCommandsProcessGroup: only the runner made for staff starts its commands
// in their own process group, with time to end; every kind of command,
// including the gh a package runs through ghRunner, gets the same options.
func TestCommandsProcessGroup(t *testing.T) {
	t.Parallel()
	var opts []cmdrunner.Options
	rec := newRecorder(t)
	rec.reply("herdr agent list", nil)
	rec.reply("git rev-parse HEAD", nil)
	rec.reply("gh pr list", nil)
	rec.reply("gh pr view 41", nil)
	rec.reply("/bin/ps -A -o pid=,ppid=", nil)
	plain := NewCommands(func(o cmdrunner.Options) cmdrunner.Runner {
		opts = append(opts, o)
		return recordingRunner{r: rec, opts: o}
	}, nil)
	for _, tc := range []struct {
		name  string
		cmds  Commands
		group bool
		grace time.Duration
	}{
		{"staff", plain.inOwnGroups(), true, staffGroupStopGrace},
		{"others", plain, false, 0},
	} {
		opts = nil
		ctx := context.Background()
		_, herdrErr := tc.cmds.herdr(ctx, "agent", "list")
		_, gitErr := tc.cmds.git(ctx, "/work/tree", "rev-parse", "HEAD")
		_, ghErr := tc.cmds.gh(ctx, "/work/tree", "pr", "list")
		_, runnerErr := tc.cmds.ghRunner("/work/tree").Run(ctx, ghProgram, "pr", "view", "41")
		_, psErr := tc.cmds.ps(ctx)
		if err := errors.Join(herdrErr, gitErr, ghErr, runnerErr, psErr); err != nil {
			t.Fatal(err)
		}
		if len(opts) != 5 {
			t.Fatalf("%s: ran %d commands, want 5", tc.name, len(opts))
		}
		for i, o := range opts {
			if o.ProcessGroup != tc.group || o.GroupStopGrace != tc.grace {
				t.Errorf("%s: command %d: group %v with grace %v, want %v with %v", tc.name, i, o.ProcessGroup, o.GroupStopGrace, tc.group, tc.grace)
			}
		}
	}
}
