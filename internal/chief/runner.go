package chief

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// RunnerFactory makes the runner for one external command from its options.
// The entry point passes one that returns cmdrunner.NewOS; tests pass a
// recorder that never starts a process.
type RunnerFactory func(cmdrunner.Options) cmdrunner.Runner

// Commands runs herdr, git, gh, and ps. It is the only path by which this package
// starts an external command, so every command gets a time limit, an output
// cap, and the environment chosen here.
type Commands struct {
	newRunner RunnerFactory
	environ   []string
	// ownGroup runs each command as the leader of its own process group.
	ownGroup bool
}

// NewCommands returns the command runner. environ is the environment the
// process was given; the entry point reads it, and each command receives a
// copy filtered for it.
func NewCommands(newRunner RunnerFactory, environ []string) Commands {
	return Commands{newRunner: newRunner, environ: slices.Clone(environ)}
}

// inOwnGroups returns the runner chief staff uses: the same commands, each as
// the leader of its own process group, so the terminal's Ctrl-C and Ctrl-Z
// reach staff alone and staff decides what happens to the command. A command
// stopped early gets staffGroupStopGrace to end by itself.
func (c Commands) inOwnGroups() Commands {
	c.ownGroup = true
	return c
}

// The time limits of the external commands. Each leaves room over the delays
// observed while sampling; a change edits one constant.
const (
	herdrTimeout = 10 * time.Second
	gitTimeout   = 30 * time.Second
	// gitFetchTimeout is longer: a fetch crosses the network.
	gitFetchTimeout = 120 * time.Second
	ghTimeout       = 30 * time.Second
	// agentStartTimeout bounds `herdr agent start`, which waits up to its
	// own --timeout (agentStartWait) for the agent to take input; the margin
	// lets Herdr answer before the tool stops it.
	agentStartTimeout = 75 * time.Second
	// psTimeout bounds the one process list the ancestry check reads.
	psTimeout = 10 * time.Second
)

// commandMaxOutput caps each of a command's standard output and standard
// error. The largest output read is a pane screen (tens of KiB) or a PR's
// JSON; anything near the cap is not one of them.
const commandMaxOutput = 4 << 20

// psMaxOutput caps the process list: a line is two numbers of at most a few
// digits each, so the cap holds tens of thousands of processes.
const psMaxOutput = 1 << 20

// commandWaitDelay bounds the wait for a command's output after its time
// limit stops it.
const commandWaitDelay = 2 * time.Second

// staffGroupStopGrace is how long a command staff stops may take to end
// before it is killed, so a git fetch removes the locks the worktrees share.
const staffGroupStopGrace = 2 * time.Second

// The programs chief runs, by the names it finds them on PATH.
const (
	herdrProgram = "herdr"
	gitProgram   = "git"
	ghProgram    = "gh"
)

// psProgram is the process lister the ancestry check runs on macOS. It is the
// system's fixed absolute path, never one looked up on PATH, so a ps the
// caller put on PATH is not run.
const psProgram = "/bin/ps"

// psArgs list every process as its ID and its parent's ID, without a header.
var psArgs = []string{"-A", "-o", "pid=,ppid="}

// psEnv is the whole environment ps runs with: none of the caller's
// variables, and the C locale, so the columns do not depend on the user's.
var psEnv = []string{"LC_ALL=C"}

// ghTargetVariables point gh at another repository or host than the work
// tree's remote; chief removes them so a PR is always the task worktree's own.
var ghTargetVariables = []string{"GH_REPO", "GH_HOST"}

// errRelativeDir reports a git or gh call without an absolute working
// directory: both read the repository of their directory, so a relative one
// would depend on chief's own working directory.
var errRelativeDir = errors.New("command directory is not absolute")

// errNoOutputCap reports a capped git call without a positive cap.
var errNoOutputCap = errors.New("no output cap")

// herdr runs herdr with args and returns its standard output.
func (c Commands) herdr(ctx context.Context, args ...string) ([]byte, error) {
	return c.herdrLimit(ctx, herdrTimeout, args...)
}

// herdrLimit is herdr with a time limit of its own, for a call that waits
// longer than a read (an agent's start).
func (c Commands) herdrLimit(ctx context.Context, limit time.Duration, args ...string) ([]byte, error) {
	// A nil Env would let herdr inherit the process environment; the
	// environment passed in is the whole of it, even when empty.
	return c.run(ctx, limit, "", append([]string{}, c.environ...), herdrProgram, args)
}

// git runs git in dir with the hardening options before args and with the git
// environment, and returns its standard output. Contract: git never runs
// without an absolute dir, never with an inherited GIT_* variable, and never
// without cmdrunner.GitHardening's options before the subcommand.
func (c Commands) git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return c.gitLimit(ctx, gitTimeout, dir, args...)
}

// gitLimit is git with a time limit of its own.
func (c Commands) gitLimit(ctx context.Context, limit time.Duration, dir string, args ...string) ([]byte, error) {
	return c.gitCapped(ctx, limit, commandMaxOutput, dir, args...)
}

// gitCapped is git with a time limit and an output cap of its own, for a
// caller that sets the cap of each read (fixprGit). Contract: the same as
// git's, and each of standard output and standard error is capped at
// maxOutput, which must be positive (a zero cap would mean no cap).
func (c Commands) gitCapped(ctx context.Context, limit time.Duration, maxOutput int, dir string, args ...string) ([]byte, error) {
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("git in %q: %w", dir, errRelativeDir)
	}
	if maxOutput <= 0 {
		return nil, fmt.Errorf("git in %q: %w", dir, errNoOutputCap)
	}
	full := append(cmdrunner.GitHardening(), args...)
	return c.runCapped(ctx, limit, maxOutput, dir, cmdrunner.GitEnv(c.environ), gitProgram, full)
}

// gh runs gh in dir and returns its standard output. Contract: gh never runs
// with GH_REPO or GH_HOST, so it reads the repository of dir's remote, and
// never with an inherited GIT_* variable, since gh starts git itself.
func (c Commands) gh(ctx context.Context, dir string, args ...string) ([]byte, error) {
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("gh in %q: %w", dir, errRelativeDir)
	}
	env := slices.DeleteFunc(cmdrunner.GitEnv(c.environ), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(ghTargetVariables, name)
	})
	return c.run(ctx, ghTimeout, dir, env, ghProgram, args)
}

// errNotGH reports a program other than gh asked of ghRunner's Runner.
var errNotGH = errors.New("not the gh program")

// ghRunner returns a cmdrunner.Runner, for a package that takes one, that
// runs gh in dir with the rules of gh: the environment, the time limit, and
// the output cap. Contract: a name other than gh runs nothing.
func (c Commands) ghRunner(dir string) cmdrunner.Runner { return ghOnlyRunner{cmds: c, dir: dir} }

type ghOnlyRunner struct {
	cmds Commands
	dir  string
}

func (r ghOnlyRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name != ghProgram {
		return nil, fmt.Errorf("run %q: %w", name, errNotGH)
	}
	return r.cmds.gh(ctx, r.dir, args...)
}

// ps runs psProgram with psArgs and returns its standard output. Contract: it
// runs the absolute psProgram, never a ps found on PATH, with psEnv and none
// of the process environment, within psTimeout and psMaxOutput.
func (c Commands) ps(ctx context.Context) ([]byte, error) {
	return c.runCapped(ctx, psTimeout, psMaxOutput, "", slices.Clone(psEnv), psProgram, slices.Clone(psArgs))
}

func (c Commands) run(ctx context.Context, limit time.Duration, dir string, env []string, name string, args []string) ([]byte, error) {
	return c.runCapped(ctx, limit, commandMaxOutput, dir, env, name, args)
}

func (c Commands) runCapped(ctx context.Context, limit time.Duration, maxOutput int, dir string, env []string, name string, args []string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	opts := cmdrunner.Options{
		MaxOutput: maxOutput,
		WaitDelay: commandWaitDelay,
		Dir:       dir,
		Env:       env,
	}
	if c.ownGroup {
		opts.ProcessGroup = true
		opts.GroupStopGrace = staffGroupStopGrace
	}
	return c.newRunner(opts).Run(ctx, name, args...)
}
