package chief

import (
	"context"
	"errors"
	"fmt"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/fixprroute"
)

// noReplaceObjects is the global option fixprroute starts each of its git
// calls with; cmdrunner.GitHardening, which Commands puts before every git
// call, holds it too.
const noReplaceObjects = "--no-replace-objects"

// fixprGit is chief's fixprroute.GitRunner: git in one worktree through
// Commands, so each call gets the git environment, the hardening options, and
// gitTimeout, with the output cap fixprroute gives for that read. Contract: it
// never reads git's output; every argument and every reading of the output
// is fixprroute's.
type fixprGit struct {
	cmds Commands
	dir  string
}

// fixprGit returns the fixprroute.GitRunner for the worktree dir.
func (g GitReader) fixprGit(dir string) fixprGit {
	return fixprGit{cmds: g.cmds, dir: dir}
}

// Git implements fixprroute.GitRunner. A run past the cap is
// fixprroute.ErrOutputTooLarge; a git that exited with a status returns its
// standard output and that status with no error; a git that did not run to a
// status (not started, a signal, the time limit) is an error.
func (g fixprGit) Git(ctx context.Context, args []string, maxOutput int) ([]byte, int, error) {
	// The hardening options already hold the option, so the copy fixprroute
	// puts first is dropped rather than passed twice.
	if len(args) > 0 && args[0] == noReplaceObjects {
		args = args[1:]
	}
	out, err := g.cmds.gitCapped(ctx, gitTimeout, maxOutput, g.dir, args...)
	switch {
	case err == nil:
		return out, 0, nil
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return nil, 0, err
	case errors.Is(err, cmdrunner.ErrOutputTooLarge):
		return nil, 0, fmt.Errorf("%w: %w", fixprroute.ErrOutputTooLarge, err)
	}
	// A git killed by a signal has no exit status (code -1): a failure.
	if exitErr, ok := errors.AsType[*cmdrunner.ExitError](err); ok && exitErr.Code >= 0 {
		return exitErr.Stdout, exitErr.Code, nil
	}
	return nil, 0, err
}
