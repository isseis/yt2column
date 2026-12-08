// Subcommand adr-candidates lists the ADR files an editorial correction of
// the current fix round may name, and compares the paths /fixpr's fix agent
// returned with that list (.claude/commands/fixpr.md, Phase 3, "Correction
// list").
//
// Usage: decide adr-candidates [<path-file>...]
//
// Each <path-file> holds one path the fix agent returned, as its whole
// content, with no newline added. The path itself never reaches a command
// line: it is only compared, byte for byte, with the list.
//
// Contract:
//   - Inputs: git's output, the work tree's ADR files via git diff, and the
//     bytes of the <path-file>s only. Nothing is read from standard input or
//     os.Environ. Of the caller's environment only PATH, HOME, and TMPDIR are
//     kept; its GIT_ variables and locale change nothing, and neither do the
//     global and system git configuration, the attributes, replace refs,
//     grafts, or the repository settings that adrCandidatesGitOverrides fixes.
//   - Location: the repository is judged from the top of its work tree,
//     whatever directory the tool runs in. Relative <path-file> arguments are
//     resolved against the caller's working directory before entering the top
//     of the work tree.
//   - Reference: Invocation.OriginMain is checked first, whether or not
//     anything changed, and the subcommand fails when it does not name a
//     commit. It never re-reads refs/remotes/origin/main.
//   - The list holds the paths that are, all three:
//       * changed in content between HEAD and the work tree (git's status M:
//         no addition, deletion, type change such as a file replaced by a
//         symbolic link, or rename, and no untracked file);
//       * of the form of docs/dev/conventions/adr.md, "Location and naming":
//         docs/dev/adr/NNNN-<words>.md, matched on the whole path;
//       * in the tree of Invocation.OriginMain.
//   - Comparison: a <path-file> matches when its content equals a listed path
//     byte for byte. An empty file, a file holding a newline or a NUL, and a
//     file that cannot be read or is not a regular file match nothing.
//   - Failure: any failed git step or a non-empty local info/attributes file
//     writes a diagnostic prefixed with "adr-correction-candidates: " to
//     standard error and exits 1 with empty standard output.
//   - It uses no network, writes no file, and needs a git that accepts
//     --attr-source (GIT_ATTR_SOURCE).
//
// Output and exit status:
//   - With no argument: the listed paths, one per line; nothing when none
//     qualifies. Status 0.
//   - With arguments: the first line is "origin-main <commit>", the full ID
//     Invocation.OriginMain named; then one line per argument, in order:
//     "match <listed path>" or "no-match". Status 0.
//   - On a failure: a diagnostic on standard error and status 1.

package decide

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/isseis/yt2column/internal/tasknaming"
)

const (
	adrPathPrefix       = "docs/dev/adr/"
	adrCandidatesStderr = "adr-correction-candidates: "
	adrNoMatch          = "no-match"
)

var adrCandidatesGitOverrides = []string{
	"-c", "core.untrackedCache=false",
	"-c", cfgNoAttributesFile,
	"-c", "core.autocrlf=false",
	"-c", "core.eol=lf",
	"-c", "core.safecrlf=false",
	"-c", "core.bigFileThreshold=512m",
	"-c", "core.sparseCheckout=false",
	"-c", cfgNoRelativeDiff,
	"-c", "diff.ignoreSubmodules=none",
	"-c", "submodule.recurse=false",
	"-c", cfgNoGraftAdvice,
}

func runADRCandidates(ctx context.Context, inv Invocation, args []string) (int, error) {
	out, err := evalADRCandidates(ctx, inv, args)
	if err != nil {
		_, _ = fmt.Fprintf(inv.Stderr, "%s%s\n", adrCandidatesStderr, errMsg(err))
		return exitFail, err
	}
	if _, err := fmt.Fprint(inv.Stdout, out); err != nil {
		return exitFail, err
	}
	return exitOK, nil
}

func evalADRCandidates(ctx context.Context, inv Invocation, args []string) (result string, err error) {
	resolvedArgs := resolveArgFiles(inv.Dir, args)

	env := gitEnv(inv)
	probe := newGitClient(inv.Dir, env, adrCandidatesGitOverrides)
	top, err := probe.topLevel(ctx)
	if err != nil {
		return "", fmt.Errorf("%w: not inside a git work tree", errGit)
	}
	// The client is replaced by one with GIT_ATTR_SOURCE below, so the
	// batch is held apart from it.
	slot := newBatchSlot(ctx, inv)
	defer slot.closeInto(&err)
	g := newBatchedGitClient(slot, top, env, adrCandidatesGitOverrides)

	if !isHex40(inv.OriginMain) {
		return "", fmt.Errorf("%w: refs/remotes/origin/main does not name a commit", errGit)
	}
	originMain, err := g.verifyCommit(ctx, inv.OriginMain)
	if err != nil {
		return "", fmt.Errorf("%w: refs/remotes/origin/main does not name a commit", errGit)
	}

	g, err = guardAttributes(ctx, top, inv, g)
	if err != nil {
		return "", err
	}

	changedOut, err := g.run(ctx, "diff", "--no-ext-diff", "--no-textconv", "--no-renames",
		"--no-relative", "--ignore-submodules=none", "-z", "--name-only", "--diff-filter=M", "HEAD")
	if err != nil {
		return "", fmt.Errorf("%w: git diff against HEAD failed", errGit)
	}
	changed := filterADRPaths(splitNullTerminated(changedOut))

	onMainOut, err := g.run(ctx, "ls-tree", "-z", "--name-only", originMain, "--", adrPathPrefix)
	if err != nil {
		return "", fmt.Errorf("%w: git ls-tree of origin/main failed", errGit)
	}
	onMainSet := map[string]struct{}{}
	for _, p := range filterADRPaths(splitNullTerminated(onMainOut)) {
		onMainSet[p] = struct{}{}
	}

	var listed []string
	for _, p := range changed {
		if _, ok := onMainSet[p]; ok {
			listed = append(listed, p)
		}
	}

	var out strings.Builder
	if len(resolvedArgs) == 0 {
		for _, p := range listed {
			out.WriteString(p)
			out.WriteByte('\n')
		}
		return out.String(), nil
	}

	out.WriteString("origin-main ")
	out.WriteString(originMain)
	out.WriteByte('\n')
	for _, filePath := range resolvedArgs {
		out.WriteString(matchArgFile(filePath, listed))
		out.WriteByte('\n')
	}
	return out.String(), nil
}

// guardAttributes sets GIT_ATTR_SOURCE to the empty tree (verifying that git
// accepts --attr-source) and fails if info/attributes is non-empty, because
// git still reads the repository's local info/attributes with GIT_ATTR_SOURCE.
func guardAttributes(ctx context.Context, top string, inv Invocation, g gitClient) (gitClient, error) {
	emptyTreeOut, err := g.runInput(ctx, []byte{}, "hash-object", "-t", "tree", "--stdin")
	if err != nil {
		return gitClient{}, fmt.Errorf("%w: git hash-object failed", errGit)
	}
	emptyTree := strings.TrimSuffix(string(emptyTreeOut), "\n")
	if !isHex40(emptyTree) {
		return gitClient{}, fmt.Errorf("%w: git hash-object returned %q", errGit, emptyTree)
	}
	if _, err := g.run(ctx, "--attr-source="+emptyTree, "rev-parse", "--git-dir"); err != nil {
		return gitClient{}, fmt.Errorf("%w: this git does not accept --attr-source", errGit)
	}
	gWithAttr := newGitClient(top, gitEnv(inv, "GIT_ATTR_SOURCE="+emptyTree), adrCandidatesGitOverrides)

	attrPathOut, err := gWithAttr.run(ctx, "rev-parse", "--git-path", "info/attributes")
	if err != nil {
		return gitClient{}, fmt.Errorf("%w: git rev-parse --git-path failed", errGit)
	}
	attrPath := strings.TrimSuffix(string(attrPathOut), "\n")
	if !filepath.IsAbs(attrPath) {
		attrPath = filepath.Join(top, attrPath)
	}
	fi, err := os.Stat(attrPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return gitClient{}, fmt.Errorf("%w: cannot inspect local attributes file: %w", errGit, err)
	}
	if err == nil && fi.Size() > 0 {
		return gitClient{}, fmt.Errorf("%w: the repository has a local attributes file (%s)", errGit, attrPath)
	}
	return gWithAttr, nil
}

func resolveArgFiles(dir string, args []string) []string {
	resolved := make([]string, len(args))
	for i, arg := range args {
		switch {
		case arg == "":
			resolved[i] = ""
		case filepath.IsAbs(arg):
			resolved[i] = arg
		default:
			resolved[i] = filepath.Join(dir, arg)
		}
	}
	return resolved
}

func filterADRPaths(paths [][]byte) []string {
	var out []string
	for _, raw := range paths {
		p := string(raw)
		name, ok := strings.CutPrefix(p, adrPathPrefix)
		if !ok || strings.Contains(name, "/") {
			continue
		}
		if _, ok := tasknaming.ParseADRFile(name); ok {
			out = append(out, p)
		}
	}
	return out
}

func matchArgFile(filePath string, listed []string) string {
	if filePath == "" {
		return adrNoMatch
	}
	fi, err := os.Stat(filePath)
	if err != nil || !fi.Mode().IsRegular() {
		return adrNoMatch
	}
	data, err := os.ReadFile(filePath) //nolint:gosec // caller-provided path file read only for exact byte comparison with listed ADR paths
	if err != nil {
		return adrNoMatch
	}
	for _, p := range listed {
		if bytes.Equal(data, []byte(p)) {
			return "match " + p
		}
	}
	return adrNoMatch
}
