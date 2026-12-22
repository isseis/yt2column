package decide

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/isseis/yt2column/internal/gitmerge"
)

// scratchPrefix names the temporary object directory the merge computation
// makes under the caller's TMPDIR.
const scratchPrefix = "decide-merge-"

// scratchObjects is the temporary object directory of one run and the git
// client that writes its objects there.
type scratchObjects struct {
	dir string
	g   gitClient
}

// mergeGit returns the client git merge-tree runs with. Contract: every
// object it writes goes to a temporary object directory made under the
// caller's TMPDIR, with the repository's own object directory as an
// alternate, so the repository's object directory gains no object and no
// object's content changes (git may still refresh the modification time of
// an object or pack it already holds, which no setting turns off); the
// directory is made at the first call of a run and removed by close. A TMPDIR
// that is empty or relative is an error, not a fallback to the environment's
// default: the tool's working directory is the caller's, which may be inside
// the work tree. So is a common git directory that git cannot name as one
// absolute path, or whose object directory holds ':', which
// GIT_ALTERNATE_OBJECT_DIRECTORIES cannot carry. What the error fails is the
// caller's to say (recomputedSame).
func (s *rrState) mergeGit(ctx context.Context) (gitClient, error) {
	if s.scratch != nil {
		return s.scratch.g, nil
	}
	if s.tmpDir == "" || !filepath.IsAbs(s.tmpDir) {
		return gitClient{}, fmt.Errorf("%w: TMPDIR is not an absolute path", errTmpDir)
	}
	out, err := s.g.run(ctx, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return gitClient{}, fmt.Errorf("%w: rev-parse --git-common-dir: %w", errGit, err)
	}
	common, ok := strings.CutSuffix(string(out), "\n")
	if !ok || common == "" || strings.Contains(common, "\n") || !filepath.IsAbs(common) {
		return gitClient{}, fmt.Errorf("%w: rev-parse --git-common-dir printed %q", errGit, out)
	}
	objects := filepath.Join(common, "objects")
	// GIT_ALTERNATE_OBJECT_DIRECTORIES is a ':'-separated list, so a path
	// with ':' is refused, not quoted. git unquotes only an entry that
	// starts with '"', which an absolute path never does.
	if strings.Contains(objects, ":") {
		return gitClient{}, fmt.Errorf("%w: the object directory %q cannot be an alternate", errGit, objects)
	}
	dir, err := os.MkdirTemp(s.tmpDir, scratchPrefix)
	if err != nil {
		return gitClient{}, fmt.Errorf("%w: %w", errTmpDir, err)
	}
	env := append(slices.Clone(s.env), "GIT_OBJECT_DIRECTORY="+dir, "GIT_ALTERNATE_OBJECT_DIRECTORIES="+objects)
	s.scratch = &scratchObjects{dir: dir, g: newGitClient(s.top, env, reviewRecordsGitOverrides)}
	return s.scratch.g, nil
}

// close removes the temporary object directory of the run, if one was made.
func (s *rrState) close() error {
	if s.scratch == nil {
		return nil
	}
	dir := s.scratch.dir
	s.scratch = nil
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("%w: cannot remove %s: %w", errTmpDir, dir, err)
	}
	return nil
}

// soleMergeBase returns the merge-base of a and b when there is exactly one;
// ok is false when there is none, more than one, or git fails, as the
// take-in of mergepr refuses a merge without one merge-base.
func (s *rrState) soleMergeBase(ctx context.Context, a, b string) (string, bool) {
	out, err := s.g.run(ctx, "merge-base", "--all", a, b)
	if err != nil {
		return "", false
	}
	base, ok := strings.CutSuffix(string(out), "\n")
	if !ok || !isHex40(base) {
		return "", false
	}
	return base, true
}

// recomputedSame reports whether git merges the parents p1 and p2 of the
// merge commit m into m's own tree. The merge runs as the take-in of mergepr
// runs it: under gitmerge.MergeConfig with p1's attributes (attr.tree), and
// only after gitmerge.CheckMergeDrivers passes for the sole merge-base, so no
// configured merge driver or filter command runs; its objects go to the
// temporary object directory (mergeGit). ok is false when the merge cannot
// be confirmed: p1 and p2 have other than one merge-base, a refusal rule
// applies, git merge-tree fails or prints another form, or m's tree cannot
// be read. A conflicted merge is not the same. err reports only that
// mergeGit fails (the temporary object directory cannot be made, or the
// object directory cannot be an alternate), which fails the mode, or in
// request-decision the count of the seen commits.
func (s *rrState) recomputedSame(ctx context.Context, m, p1, p2 string) (same, ok bool, err error) {
	base, ok := s.soleMergeBase(ctx, p1, p2)
	if !ok {
		return false, false, nil
	}
	if gitmerge.CheckMergeDrivers(ctx, s.g.run, base, p1, p2) != nil {
		return false, false, nil
	}
	mg, err := s.mergeGit(ctx)
	if err != nil {
		return false, false, err
	}
	res, err := gitmerge.MergeTree(ctx, mg.run, p1, p2, p1)
	if err != nil {
		return false, false, nil
	}
	tree, err := s.g.run(ctx, "rev-parse", "--verify", "--quiet", m+"^{tree}")
	if err != nil {
		return false, false, nil
	}
	id, nl := strings.CutSuffix(string(tree), "\n")
	if !nl || !isHex40(id) {
		return false, false, nil
	}
	return !res.Conflicted && res.Tree == id, true, nil
}

// mergeKind is how coverage and merge-gate treat a merge commit they judge.
// The zero value is unconfirmable, the kind that assumes least.
type mergeKind int

const (
	// mergeUnconfirmable: not a confirmable merge commit, or its merge
	// computation or merge-reference cannot be had.
	mergeUnconfirmable mergeKind = iota
	// mergeAsked: confirmable, and git's merge of its parents differs from
	// its tree or merge-reference finds a place.
	mergeAsked
	// mergeNotAsked: confirmable, git's merge of its parents is its tree, and
	// merge-reference finds no place.
	mergeNotAsked
)

// mergeVerdict is a merge commit's kind and why: resolution when git's
// merge differs from its tree (for an asked one, or an unconfirmable one
// whose merge-reference failed after the merge computation), places the
// count of merge-reference places (an asked one only).
type mergeVerdict struct {
	kind       mergeKind
	resolution bool
	places     int
}

// classifyMerge returns (once per run) the verdict of the merge commit id.
// err reports only that mergeGit fails (recomputedSame); every other failure
// makes the merge unconfirmable.
func (s *rrState) classifyMerge(ctx context.Context, id string) (mergeVerdict, error) {
	if v, ok := s.verdicts[id]; ok {
		return v, nil
	}
	v, err := s.classifyMergeOnce(ctx, id)
	if err != nil {
		return mergeVerdict{}, err
	}
	if s.verdicts == nil {
		s.verdicts = map[string]mergeVerdict{}
	}
	s.verdicts[id] = v
	return v, nil
}

func (s *rrState) classifyMergeOnce(ctx context.Context, id string) (mergeVerdict, error) {
	unconfirmable := mergeVerdict{kind: mergeUnconfirmable}
	ok, err := s.confirmable(ctx, id)
	if err != nil || !ok {
		return unconfirmable, nil
	}
	c, err := s.commit(ctx, id)
	if err != nil {
		return unconfirmable, nil
	}
	p1, p2 := c.parents[0], c.parents[1]
	same, ok, err := s.recomputedSame(ctx, id, p1, p2)
	if err != nil {
		return mergeVerdict{}, err
	}
	if !ok {
		return unconfirmable, nil
	}
	base, ok := s.soleMergeBase(ctx, p1, p2)
	if !ok {
		return unconfirmable, nil
	}
	ref, err := s.mergeReference(ctx, base, p2)
	if err != nil {
		// The merge computation's difference is still known: keep it, so a
		// WHOLE names the resolution.
		return mergeVerdict{kind: mergeUnconfirmable, resolution: !same}, nil
	}
	v := mergeVerdict{kind: mergeAsked, resolution: !same, places: len(ref.places)}
	if same && v.places == 0 {
		v.kind = mergeNotAsked
	}
	return v, nil
}

// closeInto removes the temporary object directory and, when that fails and
// *errp holds no error yet, reports the failure through *errp, so no run
// leaves the directory behind silently. A mode that may compute a merge
// defers it, and fails on the error, except request-decision after a failed
// count, which only writes it to standard error.
func (s *rrState) closeInto(errp *error) {
	if err := s.close(); err != nil && *errp == nil {
		*errp = err
	}
}
