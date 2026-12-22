package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// gitCommands lists the git subcommands tally calls, each with the leading
// arguments that keep it read-only. Nothing else runs.
var gitCommands = [][]string{
	{"worktree", "list"},
	{"config", "--get-all"},
}

// gitClient runs git in one directory, with an environment and options that
// keep the user's settings from changing what it prints.
type gitClient struct {
	path   string // the git found on PATH
	runner cmdrunner.Runner
}

// withGit calls f with a git client for the repository dir is in ("" is the
// current directory).
//
// Contract: the empty private directory git gets as HOME is removed before
// withGit returns, whatever f returns.
func withGit(dir string, f func(gitClient) error) error {
	path, err := exec.LookPath("git")
	if err != nil {
		return &StopError{Rule: ErrGit, Cause: "not on PATH"}
	}
	if path, err = filepath.Abs(path); err != nil {
		return &StopError{Rule: ErrGit, Cause: "not on PATH"}
	}
	home, err := os.MkdirTemp("", "tally-home-")
	if err != nil {
		return &StopError{Rule: ErrGit, Cause: "no temporary directory"}
	}
	defer func() { _ = os.RemoveAll(home) }()
	return f(gitClient{
		path:   path,
		runner: cmdrunner.NewOS(cmdrunner.Options{Dir: dir, Env: gitEnv(filepath.Dir(path), home, os.TempDir())}),
	})
}

// gitEnv builds git's whole environment. Nothing is inherited, so no GIT_*
// variable, system or user configuration, replace ref, graft, or locale of the
// caller reaches git, and git fetches no missing object.
func gitEnv(path, home, tmpDir string) []string {
	return []string{
		"PATH=" + path,
		"HOME=" + home,
		"TMPDIR=" + tmpDir,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_ATTR_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_NO_REPLACE_OBJECTS=1",
		"GIT_GRAFT_FILE=/dev/null",
		"GIT_NO_LAZY_FETCH=1",
		"GIT_ALLOW_PROTOCOL=",
		"LC_ALL=C",
	}
}

// gitOptions returns the options before every subcommand. They override the
// repository settings that would change the output of any subcommand; an option
// that only one subcommand has belongs in that subcommand's arguments.
func gitOptions() []string {
	return append(cmdrunner.GitHardening(),
		"-c", "core.attributesFile=/dev/null",
		"-c", "advice.graftFileDeprecated=false",
		"-c", "core.quotePath=false",
		"-c", "log.showSignature=false",
	)
}

// run runs a git subcommand of gitCommands and returns its standard output.
// Its error names the subcommand and the exit code only.
func (g gitClient) run(ctx context.Context, args ...string) ([]byte, error) {
	allowed := slices.ContainsFunc(gitCommands, func(command []string) bool {
		return len(args) >= len(command) && slices.Equal(args[:len(command)], command)
	})
	if !allowed {
		return nil, &StopError{Rule: ErrGit, Cause: "subcommand not allowed"}
	}
	out, err := g.runner.Run(ctx, g.path, append(gitOptions(), args...)...)
	if err != nil {
		cause := args[0] + " did not run"
		if exit, ok := errors.AsType[*cmdrunner.ExitError](err); ok {
			cause = args[0] + " exit " + strconv.Itoa(exit.Code)
		}
		return nil, &StopError{Rule: ErrGit, Cause: cause}
	}
	return out, nil
}

// worktrees returns the top level of every work tree of the repository.
func (g gitClient) worktrees(ctx context.Context) ([]string, error) {
	out, err := g.run(ctx, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var paths []string
	for item := range strings.SplitSeq(string(out), "\x00") {
		if path, ok := strings.CutPrefix(item, "worktree "); ok {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return nil, &StopError{Rule: ErrGit, Cause: "worktree list is empty"}
	}
	return paths, nil
}

// originPrefixes are the accepted forms of the origin URL before owner/name.
var originPrefixes = []string{
	"https://github.com/",
	"git@github.com:",
	"ssh://git@github.com/",
}

// checkOrigin stops unless origin's URL, as written in the configuration, names
// repo (owner/name) on github.com in an accepted form. More than one URL stops
// it, because which of them git fetches from depends on the command.
func (g gitClient) checkOrigin(ctx context.Context, repo string) error {
	out, err := g.run(ctx, "config", "--get-all", "remote.origin.url")
	if err != nil {
		return err
	}
	url := strings.TrimSuffix(string(out), "\n")
	for _, prefix := range originPrefixes {
		if url == prefix+repo || url == prefix+repo+".git" {
			return nil
		}
	}
	return &StopError{Rule: ErrOrigin}
}
