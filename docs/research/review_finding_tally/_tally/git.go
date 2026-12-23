package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// gitCommands lists the git subcommands tally calls, each with the leading
// arguments that keep it read-only. Nothing else runs.
var gitCommands = [][]string{
	{"worktree", "list"},
	{"config", "--get-all"},
	{"rev-parse", "--show-toplevel"},
	{"rev-parse", "--verify"},
	{"cat-file", "blob"},
	{"cat-file", "--batch-check"},
	{"ls-tree", "--name-only"},
	{"rev-list", "--max-count=1"},
	{"rev-list", "--objects", "--quiet"},
	{"log", "--first-parent"},
	{"diff", "--name-only"},
	{"grep", "-F", "-l"},
	{"merge-base", "--is-ancestor"},
}

// gitClient runs git in one directory, with an environment and options that
// keep the user's settings from changing what it prints.
type gitClient struct {
	path   string // the git found on PATH
	runner cmdrunner.InputRunner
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
	return g.runInput(ctx, nil, args...)
}

// runInput is run with a standard input.
func (g gitClient) runInput(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	out, _, err := g.runExit(ctx, stdin, args...)
	return out, err
}

// runExit is runInput that also returns git's exit code, for a subcommand that
// answers with it. The error of a code other than 0 is still set. The code is
// -1 when git did not run to its end.
func (g gitClient) runExit(ctx context.Context, stdin []byte, args ...string) ([]byte, int, error) {
	allowed := slices.ContainsFunc(gitCommands, func(command []string) bool {
		return len(args) >= len(command) && slices.Equal(args[:len(command)], command)
	})
	if !allowed {
		return nil, -1, &StopError{Rule: ErrGit, Cause: "subcommand not allowed"}
	}
	out, err := g.runner.RunInput(ctx, stdin, g.path, append(gitOptions(), args...)...)
	if err != nil {
		code, cause := -1, args[0]+" did not run"
		if exit, ok := errors.AsType[*cmdrunner.ExitError](err); ok {
			code, cause = exit.Code, args[0]+" exit "+strconv.Itoa(exit.Code)
		}
		return nil, code, &StopError{Rule: ErrGit, Cause: cause}
	}
	return out, 0, nil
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

// withTopLevel calls f with a git client for the top level of the work tree dir
// is in, and that top level. The caller's directory then changes no output.
func withTopLevel(ctx context.Context, dir string, f func(git gitClient, top string) error) error {
	var top string
	err := withGit(dir, func(git gitClient) error {
		out, err := git.run(ctx, "rev-parse", "--show-toplevel")
		top = strings.TrimSuffix(string(out), "\n")
		return err
	})
	if err != nil {
		return err
	}
	return withGit(top, func(git gitClient) error { return f(git, top) })
}

// resolveCommit returns the full ID of the commit rev names.
func (g gitClient) resolveCommit(ctx context.Context, rev string) (string, error) {
	out, err := g.run(ctx, "rev-parse", "--verify", "--end-of-options", rev+"^{commit}")
	return strings.TrimSuffix(string(out), "\n"), err
}

// readFile returns the content of the file at path, from the top level, in
// commit.
func (g gitClient) readFile(ctx context.Context, commit, path string) ([]byte, error) {
	return g.run(ctx, "cat-file", "blob", commit+":"+path)
}

// missingCommits returns those of ids that name no commit of the repository.
func (g gitClient) missingCommits(ctx context.Context, ids []string) (map[string]struct{}, error) {
	missing := map[string]struct{}{}
	if len(ids) == 0 {
		return missing, nil
	}
	out, err := g.runInput(ctx, []byte(strings.Join(ids, "\n")+"\n"), "cat-file", "--batch-check")
	if err != nil {
		return nil, err
	}
	// Each line is the ID, the type, and the size, or the ID and "missing".
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(ids) {
		return nil, &StopError{Rule: ErrGit, Cause: "cat-file output"}
	}
	for i, id := range ids {
		if !strings.HasPrefix(lines[i], id+" commit ") {
			missing[id] = struct{}{}
		}
	}
	return missing, nil
}

// mainCommit is a commit of the first-parent history of origin/main.
type mainCommit struct {
	committedAt time.Time
	subject     string
}

// mainHistory returns the first-parent history of origin/main, newest first.
func (g gitClient) mainHistory(ctx context.Context) ([]mainCommit, error) {
	out, err := g.run(ctx, "log", "--first-parent", "-z", "--encoding=UTF-8", "--format=%ct %s", "refs/remotes/origin/main", "--")
	if err != nil {
		return nil, err
	}
	var commits []mainCommit
	for item := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		text, subject, _ := strings.Cut(item, " ")
		seconds, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, &StopError{Rule: ErrGit, Cause: "log output"}
		}
		commits = append(commits, mainCommit{committedAt: time.Unix(seconds, 0), subject: subject})
	}
	return commits, nil
}

// diffOptions fix the output of diff, whatever the repository's settings are.
// The four that shape hunks change nothing in a list of paths.
var diffOptions = []string{
	"--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--no-relative", "-O/dev/null",
	"--inter-hunk-context=0", "--default-prefix", "--diff-algorithm=myers",
}

// changedPaths returns the paths, from the top level, that differ between
// commit and its first parent. A renamed file gives both of its paths.
func (g gitClient) changedPaths(ctx context.Context, commit string) ([]string, error) {
	args := append([]string{"diff", "--name-only", "-z"}, diffOptions...)
	out, err := g.run(ctx, append(args, commit+"^1", commit, "--")...)
	if err != nil {
		return nil, err
	}
	return splitNUL(out), nil
}

// filesHolding returns the paths, from the top level, of the files of commit
// under dir that match pathspec and hold text.
//
// Contract: it fails when an object under dir is missing, as in a partial
// clone. git grep only skips such a file, with the exit code of its result.
func (g gitClient) filesHolding(ctx context.Context, commit, text, dir, pathspec string) ([]string, error) {
	if _, err := g.run(ctx, "rev-list", "--objects", "--quiet", commit+"^{tree}", "--", dir); err != nil {
		return nil, err
	}
	out, code, err := g.runExit(ctx, nil, "grep", "-F", "-l", "-z", "--full-name", "--no-color", "--no-textconv",
		"--no-recurse-submodules", "-e", text, commit, "--", pathspec)
	if code == 1 { // no file holds it
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	paths := splitNUL(out)
	for i, item := range paths {
		path, ok := strings.CutPrefix(item, commit+":")
		if !ok {
			return nil, &StopError{Rule: ErrGit, Cause: "grep output"}
		}
		paths[i] = path
	}
	return paths, nil
}

// isAncestor reports whether the commit a is b or an ancestor of it.
func (g gitClient) isAncestor(ctx context.Context, a, b string) (bool, error) {
	_, code, err := g.runExit(ctx, nil, "merge-base", "--is-ancestor", a, b)
	if code == 1 {
		return false, nil
	}
	return err == nil, err
}

// splitNUL splits NUL-terminated items.
func splitNUL(out []byte) []string {
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
}

// codeState identifies the code that ran.
type codeState struct {
	Commit string // the last commit that changed the code's directory; "" when none did
	Digest string // of the files, when they differ from Commit; "" when they do not
}

// codeState reads the state of the Go files directly in dir, a slash-separated
// path from the top level top, that are not tests. The files are read from the
// directory, so git's ignore rules hide none.
//
// Contract: Digest is set exactly when a file's name or content differs from
// Commit's, and depends only on the files' paths and contents.
func (g gitClient) codeState(ctx context.Context, top, dir string) (codeState, error) {
	entries, err := os.ReadDir(filepath.Join(top, filepath.FromSlash(dir)))
	if err != nil {
		return codeState{}, &StopError{Rule: ErrInputRead, File: dir}
	}
	var names []string // sorted, as os.ReadDir returns them
	for _, e := range entries {
		if isCodeFile(e.Name()) {
			names = append(names, e.Name())
		}
	}
	out, err := g.run(ctx, "rev-list", "--max-count=1", "HEAD", "--", dir)
	if err != nil {
		return codeState{}, err
	}
	state := codeState{Commit: strings.TrimSuffix(string(out), "\n")}
	var committed []string
	if state.Commit != "" {
		if out, err = g.run(ctx, "ls-tree", "--name-only", "-z", state.Commit+":"+dir); err != nil {
			return codeState{}, err
		}
		committed = slices.DeleteFunc(splitNUL(out), func(name string) bool { return !isCodeFile(name) })
		slices.Sort(committed)
	}
	changed := !slices.Equal(names, committed)
	digest := sha256.New()
	for _, name := range names {
		file := dir + "/" + name
		data, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(file)))
		if err != nil {
			return codeState{}, &StopError{Rule: ErrInputRead, File: file}
		}
		_, _ = fmt.Fprintf(digest, "%d:%s%d:", len(file), file, len(data))
		_, _ = digest.Write(data)
		if !changed {
			old, err := g.readFile(ctx, state.Commit, file)
			if err != nil {
				return codeState{}, err
			}
			changed = !bytes.Equal(old, data)
		}
	}
	if changed {
		state.Digest = hex.EncodeToString(digest.Sum(nil))
	}
	return state, nil
}

func isCodeFile(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
}
