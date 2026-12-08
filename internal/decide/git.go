package decide

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// Git configuration overrides several subcommands pass with -c.
const (
	cfgNoAttributesFile = "core.attributesFile=/dev/null"
	cfgNoRelativeDiff   = "diff.relative=false"
	cfgNoGraftAdvice    = "advice.graftFileDeprecated=false"
)

// The types git cat-file names a commit and a blob object by.
const (
	objectCommit = "commit"
	objectBlob   = "blob"
)

const (
	hex40Len          = 40
	lsTreeHeaderParts = 3 // "<mode> <type> <oid>\t<path>"
)

// isHex40 reports whether s is exactly 40 lowercase ASCII hex digits.
func isHex40(s string) bool {
	if len(s) != hex40Len {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

const (
	// envNoTerminalPrompt keeps git from asking for credentials.
	envNoTerminalPrompt = "GIT_TERMINAL_PROMPT=0"
	// envLocaleC fixes the locale of git's messages.
	envLocaleC = "LC_ALL=C"
)

// gitEnv builds the child git process environment solely from Invocation's
// Path, Home, and TmpDir plus fixed isolation variables. It never reads
// os.Environ so caller GIT_* variables cannot reach git.
func gitEnv(inv Invocation, extra ...string) []string {
	env := []string{
		"PATH=" + inv.Path,
		"HOME=" + inv.Home,
		"TMPDIR=" + inv.TmpDir,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_ATTR_NOSYSTEM=1",
		envNoTerminalPrompt,
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_NO_REPLACE_OBJECTS=1",
		"GIT_GRAFT_FILE=/dev/null",
		"GIT_NO_LAZY_FETCH=1",
		"GIT_ALLOW_PROTOCOL=",
		envLocaleC,
	}
	return append(env, extra...)
}

type gitClient struct {
	runner    cmdrunner.InputRunner
	overrides []string
	// batch reads objects through one git cat-file --batch process; nil
	// for a client that reads none (newGitClient), whose object reads fail.
	batch *batchSlot
}

func newGitClient(dir string, env, overrides []string) gitClient {
	return gitClient{
		runner: cmdrunner.NewOS(cmdrunner.Options{
			Dir:       dir,
			Env:       env,
			MaxOutput: 0, // no cap: decision output must not be truncated
		}),
		overrides: overrides,
	}
}

func (g gitClient) buildArgs(args ...string) []string {
	hardening := cmdrunner.GitHardening()
	full := make([]string, 0, len(hardening)+len(g.overrides)+len(args))
	full = append(full, hardening...)
	full = append(full, g.overrides...)
	full = append(full, args...)
	return full
}

func (g gitClient) run(ctx context.Context, args ...string) ([]byte, error) {
	return g.runner.Run(ctx, "git", g.buildArgs(args...)...)
}

func (g gitClient) runInput(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	return g.runner.RunInput(ctx, stdin, "git", g.buildArgs(args...)...)
}

// isAncestor runs git merge-base --is-ancestor and distinguishes exit 0
// (ancestor), exit 1 (not ancestor), and any other exit status or error
// (returned as errGit so failures are never mistaken for "not ancestor").
func (g gitClient) isAncestor(ctx context.Context, ancestor, descendant string) (bool, error) {
	_, err := g.run(ctx, "merge-base", "--is-ancestor", ancestor, descendant)
	if err == nil {
		return true, nil
	}
	if ctx.Err() == nil {
		if exitErr, ok := errors.AsType[*cmdrunner.ExitError](err); ok && exitErr.Code == 1 {
			return false, nil
		}
	}
	return false, fmt.Errorf("%w: merge-base --is-ancestor: %w", errGit, err)
}

func (g gitClient) topLevel(ctx context.Context) (string, error) {
	out, err := g.run(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("%w: rev-parse --show-toplevel: %w", errGit, err)
	}
	top := strings.TrimSuffix(string(out), "\n")
	if top == "" {
		return "", fmt.Errorf("%w: empty work tree top level", errGit)
	}
	return top, nil
}

// verifyCommit returns the commit spec names, peeling a tag; a spec that
// names no commit, or more than one object, fails.
func (g gitClient) verifyCommitBatched(ctx context.Context, spec string) (string, error) {
	query := spec + "^{commit}"
	if !batchQuery(query) {
		out, err := g.run(ctx, "rev-parse", "--verify", "--quiet", query)
		if err != nil {
			return "", fmt.Errorf("%w: rev-parse %s: %w", errGit, spec, err)
		}
		id := strings.TrimSuffix(string(out), "\n")
		if !isHex40(id) {
			return "", fmt.Errorf("%w: rev-parse %s returned %q", errGit, spec, id)
		}
		return id, nil
	}
	r, err := g.batchRead(query)
	if err != nil {
		return "", fmt.Errorf("%w: %s: %w", errGit, spec, err)
	}
	if r.kind != batchFound || r.objType != objectCommit {
		return "", fmt.Errorf("%w: %s names no commit", errGit, spec)
	}
	return r.id, nil
}

func (g gitClient) mergeBase(ctx context.Context, a, b string) (string, error) {
	out, err := g.run(ctx, "merge-base", a, b)
	if err != nil {
		return "", fmt.Errorf("%w: merge-base: %w", errGit, err)
	}
	id := strings.TrimSuffix(string(out), "\n")
	if !isHex40(id) {
		return "", fmt.Errorf("%w: merge-base returned %q", errGit, id)
	}
	return id, nil
}

// checkRegularFile inspects rev for path using git ls-tree --full-tree. It
// returns (false, nil) when path is absent, (true, nil) when it is a single
// regular blob (mode 100644 or 100755), and an error on any other mode,
// multiple entries, or git failure.
func (g gitClient) checkRegularFile(ctx context.Context, rev, path string) (exists bool, mode string, err error) {
	out, err := g.run(ctx, "ls-tree", "--full-tree", rev, "--", path)
	if err != nil {
		return false, "", fmt.Errorf("%w: ls-tree: %w", errGit, err)
	}
	if len(out) == 0 {
		return false, "", nil
	}
	trimmed := bytes.TrimSuffix(out, []byte("\n"))
	if bytes.ContainsRune(trimmed, '\n') {
		return false, "", fmt.Errorf("%w: multiple tree entries for %s", errGit, path)
	}
	fields := bytes.SplitN(trimmed, []byte(" "), lsTreeHeaderParts)
	if len(fields) < lsTreeHeaderParts {
		return false, "", fmt.Errorf("%w: malformed ls-tree output", errGit)
	}
	modeStr := string(fields[0])
	typeStr := string(fields[1])
	if (modeStr == "100644" || modeStr == "100755") && typeStr == objectBlob {
		return true, modeStr, nil
	}
	return true, modeStr, fmt.Errorf("%w: not a regular file (mode %s)", errPlan, modeStr)
}

// catFileBlob returns the content of the blob at path in rev; a path that
// names no blob fails.
func (g gitClient) catFileBlobBatched(ctx context.Context, rev, path string) ([]byte, error) {
	query := rev + ":" + path
	if !batchQuery(query) {
		out, err := g.run(ctx, "cat-file", objectBlob, query)
		if err != nil {
			return nil, fmt.Errorf("%w: cat-file blob %s:%s: %w", errGit, rev, path, err)
		}
		return out, nil
	}
	r, err := g.batchRead(query)
	if err != nil {
		return nil, fmt.Errorf("%w: %s:%s: %w", errGit, rev, path, err)
	}
	if r.kind != batchFound || r.objType != objectBlob {
		return nil, fmt.Errorf("%w: %s:%s names no blob", errGit, rev, path)
	}
	return r.content, nil
}

// readCommit reads the raw commit object directly via cat-file so no log
// formatting or signature configuration alters it, returning its parent count
// and raw body lines (preserving CR bytes and invalid UTF-8 verbatim).
func (g gitClient) readCommit(ctx context.Context, id string) (parents int, bodyLines [][]byte, err error) {
	_, parents, bodyLines, err = g.readCommitObject(ctx, id)
	return parents, bodyLines, err
}

// readCommitObject reads the raw commit object via cat-file, as readCommit
// does, and returns two readings of its parents with the raw body lines:
//   - parents: the parents git itself reads (<id>^1, <id>^2, ...), the text
//     after "parent " of each header line in the block right after the
//     "tree" line, first parent first;
//   - parentLines: the count of every header line starting "parent ",
//     wherever it stands.
//
// The two differ only for a crafted object holding a "parent" line after
// another header line; git sees fewer parents than parentLines then.
func (g gitClient) readCommitObject(_ context.Context, id string) (parents []string, parentLines int, bodyLines [][]byte, err error) {
	raw, err := g.commitObject(id)
	if err != nil {
		return nil, 0, nil, err
	}
	header, body, hasBody := splitCommitHeaderBody(raw)
	if len(header) > 0 {
		leading := false
		for i, line := range slices.Collect(bytes.SplitSeq(header, []byte("\n"))) {
			p, isParent := bytes.CutPrefix(line, []byte("parent "))
			if isParent {
				parentLines++
			}
			switch {
			case i == 0:
				leading = bytes.HasPrefix(line, []byte("tree "))
			case leading && isParent:
				parents = append(parents, string(p))
			default:
				leading = false
			}
		}
	}
	if !hasBody || len(body) == 0 {
		return parents, parentLines, nil, nil
	}
	body = bytes.TrimSuffix(body, []byte("\n"))
	lines := slices.Collect(bytes.SplitSeq(body, []byte("\n")))
	return parents, parentLines, lines, nil
}

// commitObject returns the raw commit object id names; an object of
// another type fails. Every caller passes a commit ID, a query the batch
// always takes.
func (g gitClient) commitObjectBatched(id string) ([]byte, error) {
	r, err := g.batchRead(id)
	if err != nil {
		return nil, fmt.Errorf("%w: commit %s: %w", errGit, id, err)
	}
	if r.kind != batchFound || r.objType != objectCommit {
		return nil, fmt.Errorf("%w: %s names no commit", errGit, id)
	}
	return r.content, nil
}

func splitCommitHeaderBody(raw []byte) (header, body []byte, hasBody bool) {
	if bytes.HasPrefix(raw, []byte("\n")) {
		return nil, raw[1:], true
	}
	header, body, hasBody = bytes.Cut(raw, []byte("\n\n"))
	return header, body, hasBody
}

func (g gitClient) revList(ctx context.Context, args ...string) ([]string, error) {
	full := append([]string{"rev-list"}, args...)
	out, err := g.run(ctx, full...)
	if err != nil {
		return nil, fmt.Errorf("%w: git rev-list: %w", errGit, err)
	}
	if len(out) == 0 {
		return nil, nil
	}
	trimmed := bytes.TrimSuffix(out, []byte("\n"))
	if len(trimmed) == 0 {
		return nil, nil
	}
	parts := bytes.Split(trimmed, []byte("\n"))
	ids := make([]string, 0, len(parts))
	for _, p := range parts {
		id := string(p)
		if !isHex40(id) {
			return nil, fmt.Errorf("%w: git rev-list returned %q", errGit, id)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// splitNullTerminated splits git -z output into raw path byte slices. Every
// record in git -z output is terminated by a NUL byte; empty output yields nil.
func splitNullTerminated(out []byte) [][]byte {
	if len(out) == 0 {
		return nil
	}
	out = bytes.TrimSuffix(out, []byte{0})
	return bytes.Split(out, []byte{0})
}
