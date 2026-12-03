package ciskip

import (
	"bytes"
	"context"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/testsplit"
)

const (
	originMainCommitRef       = "refs/remotes/origin/main^{commit}"
	hasExtensionChangesScript = "extension/scripts/has-extension-changes.sh"
	syntheticMergeTokens      = 3 // commit SHA + HEAD^1 + HEAD^2
	singleParentTokens        = 2 // commit SHA + single parent SHA
)

// runGit invokes git with cmdrunner.GitHardening prepended under timeout.
func runGit(ctx context.Context, runner cmdrunner.Runner, timeout time.Duration, args ...string) ([]byte, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	full := append(cmdrunner.GitHardening(), args...)
	return runner.Run(cmdCtx, "git", full...)
}

// resolveSyntheticMergeBase verifies that HEAD is a two-parent synthetic merge commit
// whose second parent equals headSHA, and returns its first parent (HEAD^1).
// Invariant: NoticeBaseSHA is returned only after HEAD^2 == headSHA is proven.
func resolveSyntheticMergeBase(ctx context.Context, runner cmdrunner.Runner, timeout time.Duration, headSHA string) (string, Reason, bool) {
	out, err := runGit(ctx, runner, timeout, "rev-list", "--parents", "-n", "1", "HEAD")
	if err != nil {
		return "", ReasonGitFailed, false
	}
	tokens, ok := parseParentLine(out)
	if !ok {
		return "", ReasonGitFailed, false
	}
	if len(tokens) != syntheticMergeTokens {
		return "", ReasonMergeCommitMismatch, false
	}
	mergeBaseSHA, mergeHeadSHA := tokens[1], tokens[2]
	if mergeHeadSHA != headSHA {
		return "", ReasonMergeCommitMismatch, false
	}
	return mergeBaseSHA, ReasonUnspecified, true
}

// verifyOriginMain confirms that refs/remotes/origin/main^{commit} equals mergeBaseSHA.
// Invariant: rejects a checkout where main advanced after the synthetic merge commit was built.
func verifyOriginMain(ctx context.Context, runner cmdrunner.Runner, timeout time.Duration, mergeBaseSHA string) (Reason, bool) {
	out, err := runGit(ctx, runner, timeout, "rev-parse", "--verify", originMainCommitRef)
	if err != nil {
		return ReasonGitFailed, false
	}
	originMainSHA, hasNL := strings.CutSuffix(string(out), "\n")
	if !hasNL || !isHexSHA40(originMainSHA) {
		return ReasonGitFailed, false
	}
	if originMainSHA != mergeBaseSHA {
		return ReasonMainMovedAtCheckout, false
	}
	return ReasonUnspecified, true
}

// resolveSingleParent verifies that headSHA has exactly one parent and returns it.
// Invariant: root commits (0 parents) and merge commits (2+ parents) are rejected.
func resolveSingleParent(ctx context.Context, runner cmdrunner.Runner, timeout time.Duration, headSHA string) (string, Reason, bool) {
	out, err := runGit(ctx, runner, timeout, "rev-list", "--parents", "-n", "1", headSHA)
	if err != nil {
		return "", ReasonGitFailed, false
	}
	tokens, ok := parseParentLine(out)
	if !ok || tokens[0] != headSHA {
		return "", ReasonGitFailed, false
	}
	if len(tokens) != singleParentTokens {
		return "", ReasonNotSingleParent, false
	}
	return tokens[1], ReasonUnspecified, true
}

// parseParentLine parses a single line of space-separated 40-char lowercase hex SHAs
// produced by `git rev-list --parents -n 1`.
func parseParentLine(out []byte) ([]string, bool) {
	line, hasNL := strings.CutSuffix(string(out), "\n")
	if !hasNL || line == "" || strings.ContainsAny(line, "\r\n") {
		return nil, false
	}
	tokens := strings.Split(line, " ")
	for _, tok := range tokens {
		if !isHexSHA40(tok) {
			return nil, false
		}
	}
	return tokens, true
}

// validateDepDirsFile reads a directory list file up to maxBytes, returns its
// content, and checks that it contains no NUL bytes and that every non-empty
// line ends in "/". Unless allowEmpty is set, the file must also be non-empty
// and hold at least one directory line.
// Invariant: only an opened regular file is read, and opening it never blocks, so a
// named pipe or other special file placed at the path is refused instead of waiting
// past Evaluate's overall timeout. Refuses empty or truncated dependency lists before
// calling has-extension-changes.sh, which itself returns false on an empty file.
// The same reader serves the package directory lists, whose deleted list may be
// empty (allowEmpty).
func validateDepDirsFile(path string, maxBytes int, allowEmpty bool) ([]byte, Reason, bool) {
	if path == "" || maxBytes <= 0 {
		return nil, ReasonWasmDepDirsFailed, false
	}
	// O_NONBLOCK keeps the open of a FIFO from waiting for a writer; the type check
	// on the opened descriptor then refuses anything that is not a regular file.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0) //nolint:gosec // the path is supplied by the CI workflow's runner temp directory
	if err != nil {
		return nil, ReasonWasmDepDirsFailed, false
	}
	defer func() { _ = f.Close() }()

	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, ReasonWasmDepDirsFailed, false
	}

	data, err := io.ReadAll(io.LimitReader(f, int64(maxBytes)+1))
	if err != nil || len(data) > maxBytes || (len(data) == 0 && !allowEmpty) {
		return nil, ReasonWasmDepDirsFailed, false
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return nil, ReasonWasmDepDirsFailed, false
	}
	dirCount := 0
	for line := range strings.SplitSeq(string(data), "\n") {
		if line == "" {
			continue
		}
		if !strings.HasSuffix(line, "/") {
			return nil, ReasonWasmDepDirsFailed, false
		}
		dirCount++
	}
	if dirCount == 0 && !allowEmpty {
		return nil, ReasonWasmDepDirsFailed, false
	}
	return data, ReasonUnspecified, true
}

// loadPackageDirs reads the two package directory lists testsplit classify
// wrote and validates them with testsplit.ParsePackageDirs.
// Invariant: pkgDirsOK must be exactly "true" (testsplit finished its
// classification; a shape check alone cannot tell a list cut at a line
// boundary from a complete one). Anything else, an unreadable file, or a list
// the parser rejects returns ReasonPkgDirsFailed, so the commit is never
// skipped on a list that was not read in full.
func loadPackageDirs(pkgDirsOK, headPath, deletedPath string, maxBytes int) (testsplit.PackageDirs, Reason, bool) {
	if pkgDirsOK != strconv.FormatBool(true) {
		return testsplit.PackageDirs{}, ReasonPkgDirsFailed, false
	}
	head, _, ok := validateDepDirsFile(headPath, maxBytes, false)
	if !ok {
		return testsplit.PackageDirs{}, ReasonPkgDirsFailed, false
	}
	deleted, _, ok := validateDepDirsFile(deletedPath, maxBytes, true)
	if !ok {
		return testsplit.PackageDirs{}, ReasonPkgDirsFailed, false
	}
	dirs, err := testsplit.ParsePackageDirs(head, deleted)
	if err != nil {
		return testsplit.PackageDirs{}, ReasonPkgDirsFailed, false
	}
	return dirs, ReasonUnspecified, true
}

// parentDiff retrieves the NUL-delimited changed file list between parentSHA and headSHA
// with rename detection disabled and path quoting turned off.
// Invariant: empty output (0 bytes) is accepted as an empty commit; any non-empty output
// must terminate with NUL and contain no empty path entries.
func parentDiff(ctx context.Context, runner cmdrunner.Runner, timeout time.Duration, parentSHA, headSHA string) ([]byte, []string, Reason, bool) {
	raw, err := runGit(
		ctx, runner, timeout,
		"-c", "core.quotePath=false",
		"diff", "-z", "--no-renames", "--name-only",
		parentSHA, headSHA, "--",
	)
	if err != nil {
		return nil, nil, ReasonGitFailed, false
	}
	paths, ok := parseDiffZ(raw)
	if !ok {
		return nil, nil, ReasonGitFailed, false
	}
	return raw, paths, ReasonUnspecified, true
}

// parseDiffZ parses NUL-delimited paths from `git diff -z --name-only`.
func parseDiffZ(raw []byte) ([]string, bool) {
	if len(raw) == 0 {
		return nil, true
	}
	if raw[len(raw)-1] != 0 {
		return nil, false
	}
	parts := bytes.Split(raw[:len(raw)-1], []byte{0})
	paths := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) == 0 {
			return nil, false
		}
		paths = append(paths, string(p))
	}
	return paths, true
}

// checkExtensionChanges runs extension/scripts/has-extension-changes.sh with rawDiffZ
// on stdin and requires exact stdout "false\n" to pass.
// Invariant: any non-zero exit, unexpected stderr, timeout, or stdout other than "false\n"
// fails safe.
func checkExtensionChanges(ctx context.Context, runner cmdrunner.InputRunner, timeout time.Duration, depDirsFile string, rawDiffZ []byte) (Reason, bool) {
	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := runner.RunInput(cmdCtx, rawDiffZ, "bash", hasExtensionChangesScript, depDirsFile)
	if err != nil {
		return ReasonExtensionCheckFailed, false
	}
	switch string(out) {
	case "false\n":
		return ReasonUnspecified, true
	case "true\n":
		return ReasonExtensionChanged, false
	default:
		return ReasonExtensionCheckFailed, false
	}
}

// classifyParentDiff validates depDirsFile and the package directory lists,
// inspects the parent-to-head diff, rejects any path that is not rule R6
// (non-code) of the package directory lists, and delegates extension
// classification for non-empty diffs.
// Invariant: both list validations always run even for empty commits; empty commits
// skip invoking has-extension-changes.sh; any path outside R6 rejects before invoking it.
func classifyParentDiff(
	ctx context.Context,
	gitRunner cmdrunner.Runner,
	scriptRunner cmdrunner.InputRunner,
	timeout time.Duration,
	parentSHA, headSHA, depDirsFile string,
	pkgDirsOK, pkgDirsFile, deletedPkgDirsFile string,
	maxDepDirsBytes int,
) (Reason, bool) {
	if _, reason, ok := validateDepDirsFile(depDirsFile, maxDepDirsBytes, false); !ok {
		return reason, false
	}
	dirs, reason, ok := loadPackageDirs(pkgDirsOK, pkgDirsFile, deletedPkgDirsFile, maxDepDirsBytes)
	if !ok {
		return reason, false
	}
	raw, paths, reason, ok := parentDiff(ctx, gitRunner, timeout, parentSHA, headSHA)
	if !ok {
		return reason, false
	}
	if len(paths) == 0 {
		return ReasonUnspecified, true
	}
	for _, p := range paths {
		if dirs.Rule(p) != testsplit.RuleNonCode {
			return ReasonCodeChanged, false
		}
	}
	return checkExtensionChanges(ctx, scriptRunner, timeout, depDirsFile, raw)
}
