// Package gitmerge holds the git merge configuration, merge-driver refusal
// rules, and git merge-tree output parsing shared by internal/mergepr and
// internal/decide.
//
// Callers supply their own GitFunc (with hardening options and isolated
// environment) so each tool controls where git runs and which object database
// it writes to. Refusals are reported as *RefusalError with a typed
// RefusalReason so callers map them to their own stop or error types without
// parsing error strings.
package gitmerge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// RenameLimit is the rename detection limit passed to every controlled merge
// and diff-tree rename scan (git's own default for a merge).
const RenameLimit = "7000"

const (
	// mergeAttribute is the gitattributes attribute that chooses a file's
	// merge driver.
	mergeAttribute = "merge"
	// checkAttrFields is the number of NUL-delimited fields git check-attr -z
	// prints per path: path, attribute name, value.
	checkAttrFields = 3
	// sha1HexLen and sha256HexLen are the lengths of full lowercase object IDs.
	sha1HexLen   = 40
	sha256HexLen = 64
	// gitModeLen is the length of a 6-digit octal git file mode (e.g. 100644).
	gitModeLen = 6
)

// Sentinel errors returned by parsing and argument-validation helpers.
var (
	// ErrUnexpectedGitOutput reports git output whose form does not match the
	// expected NUL-delimited or structured contract.
	ErrUnexpectedGitOutput = errors.New("gitmerge: unexpected git output")
	// ErrInvalidArgument reports a nil GitFunc or an empty or option-like
	// revision argument.
	ErrInvalidArgument = errors.New("gitmerge: invalid argument")
)

// GitFunc runs git with the given arguments and returns its standard output.
// Callers supply their own hardening options (such as cmdrunner.GitHardening)
// and isolated environment (such as cmdrunner.GitEnv), and report a non-zero
// exit status as *cmdrunner.ExitError.
type GitFunc func(ctx context.Context, args ...string) ([]byte, error)

// RefusalReason classifies why CheckDriverConfig or CheckMergeDrivers refused
// a merge. The zero value is RefusalUnknown, which callers treat as a failure
// to verify preconditions.
type RefusalReason int

// Refusal reasons reported by CheckDriverConfig and CheckMergeDrivers.
const (
	RefusalUnknown        RefusalReason = iota // unclassified refusal
	RefusalGitFailed                           // git execution, stat, or output parsing failed
	RefusalInfoAttributes                      // $GIT_DIR/info/attributes is non-empty or not a regular file
	RefusalMergeDefault                        // merge.default or an ambiguous merge.<set|unspecified>.driver is set in git config
	RefusalMergeDriver                         // one or more paths have a merge driver other than default text merge
)

// String returns the stable name of the refusal reason.
func (r RefusalReason) String() string {
	switch r {
	case RefusalGitFailed:
		return "git_failed"
	case RefusalInfoAttributes:
		return "info_attributes"
	case RefusalMergeDefault:
		return "merge_default"
	case RefusalMergeDriver:
		return "merge_driver"
	default:
		return "unknown"
	}
}

// RefusalError is returned by CheckDriverConfig and CheckMergeDrivers when a
// merge cannot be verified as using only git's default text merge. Paths is
// sorted and deduplicated, and is non-empty only when Reason is
// RefusalMergeDriver.
type RefusalError struct {
	Reason RefusalReason
	Detail string
	Paths  []string
	Err    error
}

// Error reports the refusal reason and detail.
func (e *RefusalError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("gitmerge refused (%s): %s", e.Reason, e.Detail)
	}
	return fmt.Sprintf("gitmerge refused (%s)", e.Reason)
}

// Unwrap returns the underlying error, if any.
func (e *RefusalError) Unwrap() error { return e.Err }

// StageEntry is one index or merge-tree stage entry for a path.
type StageEntry struct {
	Mode  string
	OID   string
	Stage int
}

// MergeTreeResult holds the parsed result of git merge-tree --write-tree -z --no-messages.
type MergeTreeResult struct {
	Tree       string
	Conflicted bool
	Conflicts  map[string][]StageEntry
}

// RenameConfig returns a fresh slice of git -c options that align the rename
// detection limits of a merge and of diff-tree rename detection.
func RenameConfig() []string {
	return []string{
		"-c", "merge.renameLimit=" + RenameLimit,
		"-c", "diff.renameLimit=" + RenameLimit,
	}
}

// MergeConfig returns a fresh slice of git -c options that every controlled
// merge, git merge-tree, and attribute check runs with: directory rename
// detection is off, rename detection is on whatever the repository's
// merge.renames or diff.renames says (so a local setting cannot turn a
// rename/delete conflict into a clean merge), renormalize is off so no clean
// filter runs during merge,
// rerere is off, user attributes files are ignored, attributes come strictly
// from attrTree (never the work tree), and rename limits match RenameConfig.
//
// Invariant: attrTree must be a non-empty, non-option tree-ish; empty or
// '-'-prefixed values are rejected with ErrInvalidArgument so callers cannot
// pass "-c attr.tree=" and silently fall back to working-tree .gitattributes.
func MergeConfig(attrTree string) ([]string, error) {
	if err := checkRevArg(attrTree); err != nil {
		return nil, err
	}
	return slices.Concat([]string{
		"-c", "merge.directoryRenames=false",
		"-c", "merge.renames=true",
		"-c", "merge.renormalize=false",
		"-c", "rerere.enabled=false",
		"-c", "core.attributesFile=/dev/null",
		"-c", "attr.tree=" + attrTree,
	}, RenameConfig()), nil
}

// CheckDriverConfig refuses unless $GIT_DIR/info/attributes is absent or an
// empty regular file and merge.default, merge.set.driver, and
// merge.unspecified.driver are unset in git configuration: any of them could
// select an external merge driver (the latter two shadow git check-attr's
// "set" and "unspecified" outputs when .gitattributes sets merge=set or
// merge=unspecified).
func CheckDriverConfig(ctx context.Context, git GitFunc) error {
	if git == nil {
		return &RefusalError{
			Reason: RefusalGitFailed,
			Detail: "git runner is nil",
			Err:    ErrInvalidArgument,
		}
	}
	// Resolve info/attributes as an absolute path so callers in subdirectories
	// or linked worktrees inspect the exact file git reads.
	out, err := git(ctx, "rev-parse", "--path-format=absolute", "--git-path", "info/attributes")
	if err != nil {
		return &RefusalError{
			Reason: RefusalGitFailed,
			Detail: fmt.Sprintf("could not find info/attributes: %v", err),
			Err:    err,
		}
	}
	attrsPath, hasNL := strings.CutSuffix(string(out), "\n")
	if !hasNL || attrsPath == "" || strings.Contains(attrsPath, "\n") || !filepath.IsAbs(attrsPath) {
		return &RefusalError{
			Reason: RefusalGitFailed,
			Detail: fmt.Sprintf("unexpected info/attributes path %q", out),
			Err:    ErrUnexpectedGitOutput,
		}
	}
	if info, err := os.Stat(attrsPath); err == nil {
		if !info.Mode().IsRegular() || info.Size() > 0 {
			return &RefusalError{
				Reason: RefusalInfoAttributes,
				Detail: "$GIT_DIR/info/attributes is set and could choose a merge driver",
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return &RefusalError{
			Reason: RefusalGitFailed,
			Detail: fmt.Sprintf("could not read info/attributes: %v", err),
			Err:    err,
		}
	}
	for _, key := range []string{"merge.default", "merge.set.driver", "merge.unspecified.driver"} {
		if err := checkConfigUnset(ctx, git, key); err != nil {
			return err
		}
	}
	return nil
}

func checkConfigUnset(ctx context.Context, git GitFunc, key string) error {
	if _, err := git(ctx, "config", "--get", key); err == nil {
		return &RefusalError{
			Reason: RefusalMergeDefault,
			Detail: fmt.Sprintf("%s is set and could select a merge driver other than the default text merge", key),
		}
	} else if exitErr, ok := errors.AsType[*cmdrunner.ExitError](err); ctx.Err() != nil || !ok || exitErr.Code != 1 || len(exitErr.Stdout) != 0 || len(exitErr.Stderr) != 0 {
		return &RefusalError{
			Reason: RefusalGitFailed,
			Detail: fmt.Sprintf("could not read %s: %v", key, err),
			Err:    err,
		}
	}
	return nil
}

// CheckMergeDrivers refuses unless CheckDriverConfig passes and every path
// changed on both sides or renamed on either side has merge attribute
// "unspecified" or "set" in both ours (attr.tree) and theirs (--source).
func CheckMergeDrivers(ctx context.Context, git GitFunc, base, ours, theirs string) error {
	if git == nil {
		return &RefusalError{
			Reason: RefusalGitFailed,
			Detail: "git runner is nil",
			Err:    ErrInvalidArgument,
		}
	}
	if err := checkRevArgs(base, ours, theirs); err != nil {
		return &RefusalError{
			Reason: RefusalGitFailed,
			Detail: err.Error(),
			Err:    err,
		}
	}
	if err := CheckDriverConfig(ctx, git); err != nil {
		return err
	}
	both, err := ChangedOnBothSides(ctx, git, base, ours, theirs)
	if err != nil {
		return &RefusalError{
			Reason: RefusalGitFailed,
			Detail: fmt.Sprintf("could not list the paths both sides changed: %v", err),
			Err:    err,
		}
	}
	// A renamed file is merged under its new path, whose attribute chooses
	// the driver, so every rename source and destination is checked too.
	renamed, err := RenamedPaths(ctx, git, base, ours, theirs)
	if err != nil {
		return &RefusalError{
			Reason: RefusalGitFailed,
			Detail: fmt.Sprintf("could not list the renames: %v", err),
			Err:    err,
		}
	}
	for p := range renamed {
		if !slices.Contains(both, p) {
			both = append(both, p)
		}
	}
	slices.Sort(both)
	if len(both) == 0 {
		return nil
	}
	// The merge reads ours' attributes (MergeConfig); theirs' are checked too
	// so a rule added on theirs is refused as well.
	var offending []string
	for _, source := range []string{"", theirs} {
		attrs, err := MergeAttributes(ctx, git, ours, source, both)
		if err != nil {
			return &RefusalError{
				Reason: RefusalGitFailed,
				Detail: fmt.Sprintf("could not read the merge attributes: %v", err),
				Err:    err,
			}
		}
		for _, p := range both {
			if a := attrs[p]; a != "unspecified" && a != "set" && !slices.Contains(offending, p) {
				offending = append(offending, p)
			}
		}
	}
	if len(offending) > 0 {
		slices.Sort(offending)
		return &RefusalError{
			Reason: RefusalMergeDriver,
			Detail: "a path changed on both sides or renamed on either side has a merge driver other than the text merge",
			Paths:  offending,
		}
	}
	return nil
}

// ChangedOnBothSides returns the sorted list of paths changed from base in
// both ours and theirs without rename detection.
func ChangedOnBothSides(ctx context.Context, git GitFunc, base, ours, theirs string) ([]string, error) {
	if git == nil {
		return nil, fmt.Errorf("%w: git runner is nil", ErrInvalidArgument)
	}
	if err := checkRevArgs(base, ours, theirs); err != nil {
		return nil, err
	}
	var sets []map[string]struct{}
	for _, side := range []string{ours, theirs} {
		out, err := git(ctx, "diff-tree", "-r", "-z", "--name-only", "--no-renames", base, side)
		if err != nil {
			return nil, err
		}
		records, err := SplitNUL(out)
		if err != nil {
			return nil, err
		}
		set := make(map[string]struct{}, len(records))
		for _, r := range records {
			set[string(r)] = struct{}{}
		}
		sets = append(sets, set)
	}
	var both []string
	for p := range sets[0] {
		if _, ok := sets[1][p]; ok {
			both = append(both, p)
		}
	}
	slices.Sort(both)
	return both, nil
}

// RenamedPaths returns every path that is a rename or copy source or
// destination between base and any commit in sides, using RenameConfig.
func RenamedPaths(ctx context.Context, git GitFunc, base string, sides ...string) (map[string]struct{}, error) {
	if git == nil {
		return nil, fmt.Errorf("%w: git runner is nil", ErrInvalidArgument)
	}
	if err := checkRevArg(base); err != nil {
		return nil, err
	}
	for _, side := range sides {
		if err := checkRevArg(side); err != nil {
			return nil, err
		}
	}
	renamed := make(map[string]struct{})
	for _, side := range sides {
		args := slices.Concat(RenameConfig(), []string{"diff-tree", "-r", "-z", "-M", "-l" + RenameLimit, "--name-status", "--no-ext-diff", "--no-textconv", base, side})
		out, err := git(ctx, args...)
		if err != nil {
			return nil, err
		}
		records, err := SplitNUL(out)
		if err != nil {
			return nil, err
		}
		for i := 0; i < len(records); {
			status := string(records[i])
			switch {
			case strings.HasPrefix(status, "R") || strings.HasPrefix(status, "C"):
				if i+2 >= len(records) {
					return nil, fmt.Errorf("%w: diff-tree rename record", ErrUnexpectedGitOutput)
				}
				renamed[string(records[i+1])] = struct{}{}
				renamed[string(records[i+2])] = struct{}{}
				i += 3
			case status != "" && i+1 < len(records):
				i += 2
			default:
				return nil, fmt.Errorf("%w: diff-tree record %q", ErrUnexpectedGitOutput, status)
			}
		}
	}
	return renamed, nil
}

// MergeAttributes returns the raw git check-attr value of the merge attribute
// for each repository-root-relative path in paths as read under
// MergeConfig(attrTree), or from source's tree when source is non-empty:
// "unspecified", "set", "unset", or a driver name (note that literal
// merge=set / merge=unspecified values also print "set" / "unspecified", which
// CheckDriverConfig guards against by refusing merge.set.driver and
// merge.unspecified.driver).
// When paths is empty, it returns an empty map without invoking git.
//
// Invariant: paths are always evaluated relative to the repository root, even
// when git runs from a work-tree subdirectory (where git check-attr would
// otherwise prepend the subdirectory prefix before matching .gitattributes).
func MergeAttributes(ctx context.Context, git GitFunc, attrTree, source string, paths []string) (map[string]string, error) {
	if git == nil {
		return nil, fmt.Errorf("%w: git runner is nil", ErrInvalidArgument)
	}
	mergeCfg, err := MergeConfig(attrTree)
	if err != nil {
		return nil, err
	}
	if source != "" {
		if err := checkRevArg(source); err != nil {
			return nil, err
		}
	}
	if len(paths) == 0 {
		return map[string]string{}, nil
	}
	dirPrefix, err := repoRootFlag(ctx, git)
	if err != nil {
		return nil, err
	}
	args := []string{"check-attr", "-z"}
	if source != "" {
		args = append(args, "--source="+source)
	}
	out, err := git(ctx, slices.Concat(dirPrefix, mergeCfg, args, []string{mergeAttribute, "--"}, paths)...)
	if err != nil {
		return nil, err
	}
	records, err := SplitNUL(out)
	if err != nil {
		return nil, err
	}
	if len(records)%checkAttrFields != 0 {
		return nil, fmt.Errorf("%w: check-attr printed %d fields", ErrUnexpectedGitOutput, len(records))
	}
	attrs := make(map[string]string, len(records)/checkAttrFields)
	for i := 0; i < len(records); i += checkAttrFields {
		if string(records[i+1]) != mergeAttribute {
			return nil, fmt.Errorf("%w: check-attr attribute %q", ErrUnexpectedGitOutput, records[i+1])
		}
		attrs[string(records[i])] = string(records[i+2])
	}
	for _, p := range paths {
		if _, ok := attrs[p]; !ok {
			return nil, fmt.Errorf("%w: check-attr did not report %q", ErrUnexpectedGitOutput, p)
		}
	}
	return attrs, nil
}

// MergeTree runs git merge-tree --write-tree -z --no-messages for ours and
// theirs under MergeConfig(attrTree). Exit status 1 is read as a conflicted
// merge only when standard output begins with a NUL-terminated object ID; any
// other exit-1 output is rejected with ErrUnexpectedGitOutput.
func MergeTree(ctx context.Context, git GitFunc, ours, theirs, attrTree string) (MergeTreeResult, error) {
	if git == nil {
		return MergeTreeResult{}, fmt.Errorf("%w: git runner is nil", ErrInvalidArgument)
	}
	if err := checkRevArgs(ours, theirs); err != nil {
		return MergeTreeResult{}, err
	}
	mergeCfg, err := MergeConfig(attrTree)
	if err != nil {
		return MergeTreeResult{}, err
	}
	args := slices.Concat(mergeCfg, []string{"merge-tree", "--write-tree", "-z", "--no-messages", ours, theirs})
	out, err := git(ctx, args...)
	conflicted := false
	if err != nil {
		exitErr, ok := errors.AsType[*cmdrunner.ExitError](err)
		if ctx.Err() != nil || !ok || exitErr.Code != 1 {
			return MergeTreeResult{}, err
		}
		conflicted = true
		out = exitErr.Stdout
	}
	records, err := SplitNUL(out)
	if err != nil {
		return MergeTreeResult{}, err
	}
	if len(records) == 0 || !isObjectID(string(records[0])) {
		return MergeTreeResult{}, fmt.Errorf("%w: merge-tree did not print a tree", ErrUnexpectedGitOutput)
	}
	if !conflicted && len(records) != 1 {
		return MergeTreeResult{}, fmt.Errorf("%w: clean merge-tree printed %d records", ErrUnexpectedGitOutput, len(records))
	}
	conflicts, err := ParseStageEntries(records[1:])
	if err != nil {
		return MergeTreeResult{}, err
	}
	return MergeTreeResult{
		Tree:       string(records[0]),
		Conflicted: conflicted,
		Conflicts:  conflicts,
	}, nil
}

// SplitNUL splits NUL-terminated records; non-empty output that does not end
// with a NUL byte is rejected with ErrUnexpectedGitOutput.
func SplitNUL(out []byte) ([][]byte, error) {
	if len(out) == 0 {
		return nil, nil
	}
	if out[len(out)-1] != 0 {
		return nil, fmt.Errorf("%w: output does not end with a NUL", ErrUnexpectedGitOutput)
	}
	return bytes.Split(out[:len(out)-1], []byte{0}), nil
}

// ParseStageEntries reads NUL-terminated "<mode> <object> <stage>\t<path>"
// records, as printed by git ls-files -s/-u -z and git merge-tree -z, into
// the entries of each path.
func ParseStageEntries(records [][]byte) (map[string][]StageEntry, error) {
	entries := make(map[string][]StageEntry)
	for _, record := range records {
		info, name, ok := bytes.Cut(record, []byte{'\t'})
		fields := strings.Split(string(info), " ")
		if !ok || len(name) == 0 || len(fields) != 3 || !isOctalMode(fields[0]) || !isObjectID(fields[1]) || len(fields[2]) != 1 || fields[2][0] < '0' || fields[2][0] > '3' {
			return nil, fmt.Errorf("%w: stage entry %q", ErrUnexpectedGitOutput, record)
		}
		p := string(name)
		entries[p] = append(entries[p], StageEntry{
			Mode:  fields[0],
			OID:   fields[1],
			Stage: int(fields[2][0] - '0'),
		})
	}
	return entries, nil
}

// repoRootFlag returns ["-C", top] when git runs inside a work-tree
// subdirectory so commands taking root-relative paths (such as check-attr)
// evaluate them from the top of the work tree, and nil at the work-tree top
// or in a bare repository.
func repoRootFlag(ctx context.Context, git GitFunc) ([]string, error) {
	prefixOut, err := git(ctx, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, err
	}
	prefix, hasNL := strings.CutSuffix(string(prefixOut), "\n")
	if !hasNL || strings.Contains(prefix, "\n") {
		return nil, fmt.Errorf("%w: rev-parse --show-prefix printed %q", ErrUnexpectedGitOutput, prefixOut)
	}
	if prefix == "" {
		return nil, nil
	}
	topOut, err := git(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	top, hasNL := strings.CutSuffix(string(topOut), "\n")
	if !hasNL || top == "" || strings.Contains(top, "\n") || !filepath.IsAbs(top) {
		return nil, fmt.Errorf("%w: rev-parse --show-toplevel printed %q", ErrUnexpectedGitOutput, topOut)
	}
	return []string{"-C", top}, nil
}

func checkRevArg(rev string) error {
	if rev == "" || strings.HasPrefix(rev, "-") {
		return fmt.Errorf("%w: revision %q", ErrInvalidArgument, rev)
	}
	return nil
}

func checkRevArgs(revs ...string) error {
	for _, rev := range revs {
		if err := checkRevArg(rev); err != nil {
			return err
		}
	}
	return nil
}

// isOctalMode reports whether s is a 6-digit octal git index/tree mode.
func isOctalMode(s string) bool {
	if len(s) != gitModeLen {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '7' {
			return false
		}
	}
	return true
}

// isObjectID reports whether s is a full SHA-1 or SHA-256 object ID in
// lowercase hexadecimal.
func isObjectID(s string) bool {
	if len(s) != sha1HexLen && len(s) != sha256HexLen {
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
