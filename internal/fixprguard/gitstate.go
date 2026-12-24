package fixprguard

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/gitstate"
)

const (
	gitCommand = "git"
	// gitTimeout bounds every git call, including ls-remote and push, except
	// finish's git commit, which runs the pre-commit hooks and is bounded by
	// Worktree.commitLimit instead.
	gitTimeout = 2 * time.Minute

	// baselineVersion prefixes the token of begin's baseline, so a token of
	// another shape is rejected rather than misread.
	baselineVersion = "v4"
	// mergeGateBaselineVersion prefixes the token of review-begin's
	// baseline. It differs from baselineVersion, so neither subcommand family
	// accepts the other's token; when the fields change, both change.
	mergeGateBaselineVersion = "mg4"
	// relayBaselineVersion prefixes the baseline a relay review's baseline
	// record holds. It differs from the other two, so no subcommand family
	// accepts another's baseline; when the fields change, all three change,
	// and relayTokenVersion with them, as its comment says.
	relayBaselineVersion = "rb4"
	// baselineFields is the number of "."-separated fields after the version.
	baselineFields = 9
	// noRemoteBranch stands for a push target branch that does not exist yet.
	noRemoteBranch = "none"
	// digestLength is the length of a hex-encoded SHA-256.
	digestLength = 64
	// sha1OIDLength and sha256OIDLength are the hex lengths of a git object ID.
	sha1OIDLength   = 40
	sha256OIDLength = 64
	// defaultRemote is the push remote when no configuration names one.
	defaultRemote = "origin"
	// headsPrefix is the namespace of branch refs.
	headsPrefix = "refs/heads/"
)

// The parts of the git state a baseline holds, as the stop output names them.
const (
	// PartHead names HEAD: it is not what the check expects (the commit, its
	// parents, or the line from the baseline's commit), on the baseline's branch.
	PartHead = "head"
	// PartBranch names the branch HEAD is on: it differs from the baseline's
	// branch, or HEAD is detached. HEAD itself is not compared then.
	PartBranch = "branch"
	PartRemote = "remote"
	PartHooks  = "hooks"
	PartConfig = "config"
	PartInfo   = "info"
	// PartIgnored names the target files: the files git ignores that are on
	// the watch list.
	PartIgnored = "ignored"
)

// GitStateParts lists every value GitStateError.Parts can hold.
func GitStateParts() []string {
	return []string{PartHead, PartBranch, PartRemote, PartHooks, PartConfig, PartInfo, PartIgnored, PartReplace, PartOps}
}

// Baseline holds the git state taken at begin: the HEAD commit, a digest of
// the branch HEAD is on, the push target's branch OID ("none" when the branch
// does not exist there), and digests of the hooks, of where the git
// directories are and the type (never the content) of the repository and
// worktree configuration files, of every configuration value git reads (from
// any file, so the push target is covered too) except other branches' branch
// settings, and of the info files. Last come two digests of the target
// files: one over the state of every target file, and one of the begin
// record file, which lists each target file's path and entry digest; neither
// names a file. The session keeps begin's and review-begin's as a token and
// passes it back; a relay review's stays in the prompt's baseline record,
// checked against the take token (openRelayBaseline). It is parsed strictly,
// never repaired. The zero value is not usable.
//
// A baseline is of one kind (baselineKind), which its token's version prefix
// carries: begin's, for a /fixpr round, review-begin's, for /runpr's merge
// gate, or a relay review's. Each subcommand that takes a baseline accepts one
// kind only and refuses the others as invalid input.
type Baseline struct {
	tokenKind     baselineKind
	head          string
	branch        string
	remoteOID     string
	hooks         string
	config        string
	configList    string
	info          string
	ignored       string
	ignoredRecord string
}

// baselineKind says which subcommands a baseline is for. The zero value is
// no kind: no subcommand accepts it.
type baselineKind int

const (
	// The zero value is no kind.
	_ baselineKind = iota
	// baselineRound is begin's: inspect, finish and push take it.
	baselineRound
	// baselineMergeGate is review-begin's: review-check and review-push take
	// it.
	baselineMergeGate
	// baselineRelay is the one a relay review's baseline record holds: only
	// the relay subcommands take it, through relayBaselineRecord.
	baselineRelay
)

// version is the token prefix of the kind; it is empty for no kind.
func (k baselineKind) version() string {
	switch k {
	case baselineRound:
		return baselineVersion
	case baselineMergeGate:
		return mergeGateBaselineVersion
	case baselineRelay:
		return relayBaselineVersion
	default:
		return ""
	}
}

// records names the kind's begin and stop record files, so a merge gate run
// never replaces the records of a /fixpr round, nor the other way round. It
// returns empty names for no kind and for the relay kind, whose records are
// named per prompt.
func (k baselineKind) records() (begin, stop string) {
	switch k {
	case baselineRound:
		return ignoredBeginRecord, ignoredStopRecord
	case baselineMergeGate:
		return ignoredReviewBeginRecord, ignoredReviewStopRecord
	default:
		return "", ""
	}
}

// newBaseline is the only constructor; ParseBaseline, ParseMergeGateBaseline
// and Worktree.baselineOf use it.
func newBaseline(kind baselineKind, head, branch, remoteOID, hooks, config, configList, info, ignored, ignoredRecord string) Baseline {
	return Baseline{
		tokenKind: kind,
		head:      head, branch: branch, remoteOID: remoteOID, hooks: hooks, config: config, configList: configList, info: info,
		ignored: ignored, ignoredRecord: ignoredRecord,
	}
}

// ParseBaseline parses the token of begin's baseline, rejecting any other
// shape, review-begin's token included, with ErrInvalidInput.
func ParseBaseline(s string) (Baseline, error) { return parseBaseline(s, baselineRound) }

// ParseMergeGateBaseline parses the token of review-begin's baseline,
// rejecting any other shape, begin's token included, with ErrInvalidInput.
func ParseMergeGateBaseline(s string) (Baseline, error) { return parseBaseline(s, baselineMergeGate) }

// parseBaseline parses a token String produced for a baseline of kind.
func parseBaseline(s string, kind baselineKind) (Baseline, error) {
	parts := strings.Split(s, ".")
	if len(parts) != baselineFields+1 || parts[0] != kind.version() {
		return Baseline{}, fmt.Errorf("%w: baseline shape", ErrInvalidInput)
	}
	b := newBaseline(kind, parts[1], parts[2], parts[3], parts[4], parts[5], parts[6], parts[7], parts[8], parts[9])
	if !gitstate.ValidObjectID(b.head) || (b.remoteOID != noRemoteBranch && !gitstate.ValidObjectID(b.remoteOID)) {
		return Baseline{}, fmt.Errorf("%w: baseline object ID", ErrInvalidInput)
	}
	for _, d := range []string{b.branch, b.hooks, b.config, b.configList, b.info, b.ignored, b.ignoredRecord} {
		if !validHex(d, digestLength) {
			return Baseline{}, fmt.Errorf("%w: baseline digest", ErrInvalidInput)
		}
	}
	return b, nil
}

// String returns the token form; it is empty for the zero Baseline.
func (b Baseline) String() string {
	if !b.usable() {
		return ""
	}
	return strings.Join([]string{
		b.tokenKind.version(), b.head, b.branch, b.remoteOID, b.hooks, b.config, b.configList, b.info, b.ignored, b.ignoredRecord,
	}, ".")
}

// Commit returns the baseline's HEAD commit; it is empty for the zero
// Baseline.
func (b Baseline) Commit() string { return b.head }

// MarshalText writes the token form.
func (b Baseline) MarshalText() ([]byte, error) { return []byte(b.String()), nil }

func (b Baseline) usable() bool { return b.head != "" && b.tokenKind.version() != "" }

// requireKind refuses, as invalid input, a baseline that is not usable or not
// of kind, before the caller runs any git.
func (b Baseline) requireKind(kind baselineKind) error {
	if !b.usable() || b.tokenKind != kind {
		return fmt.Errorf("%w: baseline kind", ErrInvalidInput)
	}
	return nil
}

// Records names the begin and stop record files of the baseline's kind.
func (b Baseline) Records() RecordNames {
	begin, stop := b.tokenKind.records()
	return RecordNames{begin: begin, stop: stop}
}

// RecordNames names a begin record file and its stop record file in the
// per-worktree git directory. The caller chooses them: a /fixpr round and a
// merge gate run use their kind's fixed names (Baseline.Records), and a relay
// review uses the names of its prompt (relayRecords), so one prompt's records
// never replace another's. The zero value is not usable.
type RecordNames struct {
	begin string
	stop  string
}

func (n RecordNames) usable() bool { return n.begin != "" && n.stop != "" }

func validHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// GitStateError reports which parts of the git state differ from the
// baseline. It matches ErrGitStateChanged. Rule, set only under PartHead, is
// the name of the rule HEAD failed: a fixed word, never a SHA.
type GitStateError struct {
	Parts []string
	Rule  string
}

// Error names the differing parts and the rule, when there is one; both are
// fixed words.
func (e *GitStateError) Error() string {
	msg := ErrGitStateChanged.Error() + ": " + strings.Join(e.Parts, ",")
	if e.Rule != "" {
		msg += " (rule " + e.Rule + ")"
	}
	return msg
}

// Unwrap returns ErrGitStateChanged.
func (e *GitStateError) Unwrap() error { return ErrGitStateChanged }

// locateGitDirs finds the git directories from the files alone, without
// running git (gitstate.Locate). dir must be the top of the work tree. A
// failure names the rule only, in the words fixprguard has always printed.
func locateGitDirs(dir WorktreeDir) (gitstate.Dirs, error) {
	dirs, err := dir.locate()
	if err == nil {
		return dirs, nil
	}
	rule := "locate the git directories"
	if le, ok := errors.AsType[*gitstate.LocateError](err); ok {
		rule = locateRule(le.Reason)
	}
	return gitstate.Dirs{}, fmt.Errorf("%w: %s", ErrInvalidInput, rule)
}

// locateRule names a failed rule of gitstate.Locate. A reason it does not
// know still fails, with the general rule name.
func locateRule(r gitstate.LocateReason) string {
	switch r {
	case gitstate.LocateNotTop:
		return "not at the top of a work tree"
	case gitstate.LocateReadGitFile:
		return "read .git file"
	case gitstate.LocateGitFileShape:
		return ".git file shape"
	case gitstate.LocateGitNotDirOrFile:
		return ".git is not a directory or a file"
	case gitstate.LocateReadCommondir:
		return "read commondir file"
	case gitstate.LocateCommondirShape:
		return "commondir file shape"
	default:
		return "locate the git directories"
	}
}

// openRegular opens name for reading without blocking and fails unless the
// opened file is a regular file, so a FIFO swapped in after an lstat cannot
// hang the tool (gitstate.OpenRegular). follow false refuses a symbolic link.
// A failure to open is the OS's error; a file that is not a regular file is
// ErrGitFailed, as fixprguard has always reported it.
func openRegular(name string, follow bool) (*os.File, error) {
	f, err := gitstate.OpenRegular(name, follow)
	if errors.Is(err, gitstate.ErrNotRegular) || errors.Is(err, gitstate.ErrRead) {
		return nil, fmt.Errorf("%w: not a regular file", ErrGitFailed)
	}
	return f, err
}

// OpenRegularFile opens name for reading only if it is a regular file and its
// last element is not a symbolic link. The type is checked on the opened
// file, and the open does not block, so a FIFO is refused instead of waited
// on.
func OpenRegularFile(name string) (*os.File, error) { return openRegular(name, false) }

func digestString(fields ...string) string {
	h := sha256.New()
	for _, f := range fields {
		gitstate.WriteField(h, f)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// git runs a git subcommand behind cmdrunner.GitHardening under gitTimeout. A
// failure becomes ErrGitFailed naming the rule only; the command's arguments
// and standard error are dropped.
func (w *Worktree) git(ctx context.Context, rule string, args ...string) ([]byte, error) {
	return w.gitWithin(ctx, gitTimeout, rule, args...)
}

// gitWithin is git under timeout. Only Worktree.commit passes a bound other
// than gitTimeout, so every other call keeps the short bound by default.
func (w *Worktree) gitWithin(ctx context.Context, timeout time.Duration, rule string, args ...string) ([]byte, error) {
	out, err := w.gitRawWithin(ctx, timeout, args...)
	if err != nil {
		return nil, gitFailure(rule, err)
	}
	return out, nil
}

// gitRaw runs git behind cmdrunner.GitHardening, which turns off only the
// settings that would launch a command. Every other setting, from any file
// git reads, is held to the baseline by CheckState before any git but git
// config --list runs, except the branch settings of branches other than main
// and the baseline branch, which no git the tool runs uses to pick a
// destination or a command. Diff commands also pass --no-ext-diff and
// --no-textconv. The other options and subcommands used here
// (--literal-pathspecs, config --show-origin -z, status --porcelain=v1,
// rev-parse --git-path, ls-files -v, cat-file, diff-tree, push
// --no-follow-tags) exist by git 2.12, the version GitHardening requires.
func (w *Worktree) gitRaw(ctx context.Context, args ...string) ([]byte, error) {
	return w.gitRawWithin(ctx, gitTimeout, args...)
}

// gitRawWithin is gitRaw under timeout. The bounded context is made here and
// cancelled before returning, so a caller's ctx never carries it.
func (w *Worktree) gitRawWithin(ctx context.Context, timeout time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return w.gitRun.Run(ctx, gitCommand, append(cmdrunner.GitHardening(), args...)...)
}

func gitFailure(rule string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: %s timed out", ErrGitFailed, rule)
	}
	if errors.Is(err, cmdrunner.ErrOutputTooLarge) {
		return fmt.Errorf("%w: %s output over the cap", ErrGitFailed, rule)
	}
	return fmt.Errorf("%w: %s failed", ErrGitFailed, rule)
}

// fileDigests computes the git directories and info digests from the files
// alone. A failure names the rule only, never a path.
func fileDigests(dirs gitstate.Dirs) (config, info string, err error) {
	if config, err = gitstate.LocationsDigest(dirs); err != nil {
		return "", "", fmt.Errorf("%w: read config", ErrGitFailed)
	}
	if info, _, err = gitstate.InfoDigest(dirs); err != nil {
		return "", "", fmt.Errorf("%w: read info", ErrGitFailed)
	}
	return config, info, nil
}

// configListRule names git config --list in a failure.
const configListRule = "config --list"

// configListArgs lists the configuration with each value's origin, NUL
// separated.
var configListArgs = []string{"config", "--list", "--show-origin", "-z"}

// configList runs git config --list --show-origin -z and returns its output,
// or the runner's error unchanged so the caller can classify it. The output
// lists every configuration value git reads, with the file it came from: the
// global and system files, included files, and the repository's own. git
// config launches no command.
func (w *Worktree) configList(ctx context.Context) ([]byte, error) {
	return w.gitRaw(ctx, configListArgs...)
}

// configListFailure classifies a failure to list the configuration in
// CheckState, after begin listed it. A timeout or a nonzero exit means the
// configuration became unreadable (a syntax error, an include of a FIFO), a
// config change; an output over the cap, a cancellation, or git not starting
// is a git failure. The context error is checked before the exit error,
// since a cancelled or timed-out command reports both. A deadline is read as
// gitTimeout's: a caller that sets its own would see its expiry here as a
// config change.
func configListFailure(err error) error {
	switch {
	case errors.Is(err, cmdrunner.ErrOutputTooLarge), errors.Is(err, context.Canceled):
		return gitFailure(configListRule, err)
	case errors.Is(err, context.DeadlineExceeded):
		return &GitStateError{Parts: []string{PartConfig}}
	}
	if _, ok := errors.AsType[*cmdrunner.ExitError](err); ok {
		return &GitStateError{Parts: []string{PartConfig}}
	}
	return gitFailure(configListRule, err)
}

// hooksState asks git where the hooks are (core.hooksPath or the common git
// directory's hooks) and digests them. rev-parse runs no hook.
func (w *Worktree) hooksState(ctx context.Context) (string, error) {
	out, err := w.git(ctx, "rev-parse", "rev-parse", "--git-path", "hooks")
	if err != nil {
		return "", err
	}
	dir := strings.TrimSuffix(string(out), "\n")
	if dir == "" || strings.ContainsAny(dir, "\n\x00") {
		return "", fmt.Errorf("%w: rev-parse output", ErrGitFailed)
	}
	sum, err := gitstate.HooksDigest(w.dir.resolveLocation(dir))
	if err != nil {
		return "", fmt.Errorf("%w: read hooks", ErrGitFailed)
	}
	return sum, nil
}

// CheckState compares the configuration, info and hooks with the baseline
// before git or gh is launched for anything else. Where the git directories
// are, the type of the repository and worktree configuration files, and the
// info files are read from the files alone, never by git. Then git config
// lists every value git reads, which launches nothing even with a rewritten
// configuration; the values except other branches' branch settings are
// compared, and a listing git fails to produce (a nonzero exit, a timeout) or
// that is not in the accepted shape is a config change.
// Only after those match does git rev-parse locate the hooks to compare,
// before any command that could run one. The target files come last: the
// git that lists them reads the configuration (core.excludesFile among it),
// so it runs only once the configuration matches, and though it runs no
// hook it keeps the order of comparing before launching. So parts names
// ignored only when the configuration, info and hooks match; compareState
// compares HEAD and the push target only after CheckState. A target file differing writes
// the stop record file for the user to compare with the begin record. Every
// subcommand that launches git or gh after begin calls it first.
func (w *Worktree) CheckState(ctx context.Context, base Baseline, records RecordNames) error {
	_, err := w.checkState(ctx, base, records)
	return err
}

// checkState is CheckState, returning on success the items of the
// configuration listing it compared, from which compareState reads the push
// target.
func (w *Worktree) checkState(ctx context.Context, base Baseline, records RecordNames) ([]gitstate.ConfigItem, error) {
	if !base.usable() {
		return nil, fmt.Errorf("%w: baseline", ErrInvalidInput)
	}
	if !records.usable() {
		return nil, fmt.Errorf("%w: record names", ErrInvalidInput)
	}
	dirs, err := locateGitDirs(w.dir)
	if err != nil {
		// The work tree was located at begin; losing it now is a change.
		return nil, &GitStateError{Parts: []string{PartConfig}}
	}
	config, info, err := fileDigests(dirs)
	if err != nil {
		return nil, err
	}
	var parts []string
	if config != base.config {
		parts = append(parts, PartConfig)
	}
	if info != base.info {
		parts = append(parts, PartInfo)
	}
	if parts != nil {
		return nil, &GitStateError{Parts: parts}
	}
	out, err := w.configList(ctx)
	if err != nil {
		return nil, configListFailure(err)
	}
	// A listing that is not in the accepted shape is a config change too.
	list, items, err := configListDigest(out, base.branch)
	if err != nil || list != base.configList {
		return nil, &GitStateError{Parts: []string{PartConfig}}
	}
	hooks, err := w.hooksState(ctx)
	if err != nil {
		return nil, err
	}
	if hooks != base.hooks {
		return nil, &GitStateError{Parts: []string{PartHooks}}
	}
	state, err := w.collectTargets(ctx, defaultTargetLimits)
	if err != nil {
		return nil, err
	}
	if state.digest != base.ignored {
		// The stop is the same whether or not the record is written: it only
		// helps the user find what changed, and the next inspect writes it
		// again.
		_ = writeRecordFile(dirs.GitDir(), records.stop, state.record)
		return nil, &GitStateError{Parts: []string{PartIgnored}}
	}
	return items, nil
}

// headState reads the HEAD commit and the branch HEAD is on; branch is empty
// for a detached HEAD.
func (w *Worktree) headState(ctx context.Context) (oid, branch string, err error) {
	out, err := w.git(ctx, "rev-parse HEAD", "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", "", err
	}
	oid = strings.TrimSuffix(string(out), "\n")
	if !gitstate.ValidObjectID(oid) {
		return "", "", fmt.Errorf("%w: rev-parse output", ErrGitFailed)
	}
	out, err = w.gitRaw(ctx, "symbolic-ref", "-q", "HEAD")
	if err != nil {
		if exitErr, ok := errors.AsType[*cmdrunner.ExitError](err); ok && exitErr.Code == 1 {
			return oid, "", nil
		}
		return "", "", gitFailure("symbolic-ref", err)
	}
	ref := strings.TrimSuffix(string(out), "\n")
	branch, ok := strings.CutPrefix(ref, headsPrefix)
	if !ok || branch == "" || strings.ContainsAny(branch, "\n\x00") {
		return oid, "", nil
	}
	return oid, branch, nil
}

// commitObject reads a commit object as stored (cmdrunner.GitHardening turns
// replace refs off, and cat-file does not consult the commit-graph) and
// returns its tree, its parents, and its message: every byte after the first
// empty line, which ends the header. A multi-line header such as gpgsig
// starts each continuation line with a space, so it holds no empty line.
func (w *Worktree) commitObject(ctx context.Context, oid string) (tree string, parents []string, message string, err error) {
	out, err := w.git(ctx, "cat-file", "cat-file", "commit", oid)
	if err != nil {
		return "", nil, "", err
	}
	header, body, _ := bytes.Cut(out, []byte("\n\n"))
	for line := range strings.Lines(string(header)) {
		key, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		switch key {
		case "tree":
			if tree != "" || !gitstate.ValidObjectID(value) {
				return "", nil, "", fmt.Errorf("%w: commit object", ErrGitFailed)
			}
			tree = value
		case "parent":
			if !gitstate.ValidObjectID(value) {
				return "", nil, "", fmt.Errorf("%w: commit object", ErrGitFailed)
			}
			parents = append(parents, value)
		}
	}
	if tree == "" {
		return "", nil, "", fmt.Errorf("%w: commit object", ErrGitFailed)
	}
	return tree, parents, string(body), nil
}

// pushTarget is where push sends the branch: the remote git resolves for the
// branch (branch.<b>.pushRemote, remote.pushDefault, branch.<b>.remote, then
// origin) and the branch of the same name there. The upstream branch
// (branch.<b>.merge) is not read: a branch made from origin/main tracks main
// until it is first pushed.
type pushTarget struct {
	remote string
	branch string
}

// resolvePushTarget reads the push target of branch from items, the
// configuration listing the same run has just compared with the baseline,
// so no git runs. Each setting is read as git config --get reads it
// (gitstate.LastValue: the last item of the name, the subsection compared as
// bytes); one with no item, an empty last value, or a last item without a
// value passes to the next, as an empty answer of git config --get did.
func resolvePushTarget(items []gitstate.ConfigItem, branch string) (pushTarget, error) {
	remote := ""
	for _, key := range []gitstate.ConfigKey{
		{Section: "branch", Subsection: branch, HasSubsection: true, Variable: "pushremote"},
		{Section: "remote", Variable: "pushdefault"},
		{Section: "branch", Subsection: branch, HasSubsection: true, Variable: "remote"},
	} {
		// A setting with no item or without a value gives no bytes either.
		if value, _, _ := gitstate.LastValue(items, key); len(value) > 0 {
			remote = string(value)
			break
		}
	}
	if remote == "" {
		remote = defaultRemote
	}
	// A remote named "." or like an option would not be a remote.
	if remote == "." || strings.HasPrefix(remote, "-") || strings.ContainsAny(remote, "\n\x00") {
		return pushTarget{}, fmt.Errorf("%w: push remote", ErrGitFailed)
	}
	return pushTarget{remote: remote, branch: branch}, nil
}

// remoteOID reads the push target branch's OID with ls-remote, or
// noRemoteBranch when it does not exist. ls-remote matches patterns by
// suffix, so only the exact ref name is read.
func (w *Worktree) remoteOID(ctx context.Context, target pushTarget) (string, error) {
	ref := headsPrefix + target.branch
	out, err := w.git(ctx, "ls-remote", "ls-remote", "--", target.remote, ref)
	if err != nil {
		return "", err
	}
	oid := noRemoteBranch
	for line := range strings.Lines(string(out)) {
		got, name, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		if !ok || name != ref {
			continue
		}
		if oid != noRemoteBranch || !gitstate.ValidObjectID(got) {
			return "", fmt.Errorf("%w: ls-remote output", ErrGitFailed)
		}
		oid = got
	}
	return oid, nil
}

// checkIndexFlags refuses an index entry with skip-worktree or
// assume-unchanged set: either hides a changed file from git status.
// ls-files -v tags such entries with S or a lowercase letter.
func (w *Worktree) checkIndexFlags(ctx context.Context) error {
	out, err := w.git(ctx, "ls-files", "ls-files", "-v", "-z")
	if err != nil {
		return err
	}
	for entry := range bytes.SplitSeq(out, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		if tag := entry[0]; tag == 'S' || ('a' <= tag && tag <= 'z') {
			return &GitStateError{Parts: []string{PartInfo}}
		}
	}
	return nil
}

// Baseline takes begin's baseline: the git state the later subcommands of a
// /fixpr round compare with. It stops when HEAD is not on a branch or an
// index entry hides changes, because the later checks could not see past
// either. The target files come last, as in CheckState. It only reads: a
// caller that prints the token calls WriteBeginRecord first, as begin and
// Begin do, so no token names a record that was never written.
func (w *Worktree) Baseline(ctx context.Context) (Baseline, error) {
	return w.baselineOf(ctx, baselineRound)
}

// MergeGateBaseline takes review-begin's baseline as Baseline takes begin's,
// but stops with a GitStateError naming remote, before the target files are
// read, when the push target branch is not at HEAD: a commit not pushed yet would be pushed by
// review-push without the merge gate having seen it. Like Baseline it only
// reads; the caller writes the record with WriteBeginRecord before printing
// the token.
func (w *Worktree) MergeGateBaseline(ctx context.Context) (Baseline, error) {
	return w.baselineOf(ctx, baselineMergeGate)
}

// baselineOf takes a baseline of kind, as Baseline describes.
func (w *Worktree) baselineOf(ctx context.Context, kind baselineKind) (Baseline, error) {
	dirs, err := locateGitDirs(w.dir)
	if err != nil {
		return Baseline{}, err
	}
	config, info, err := fileDigests(dirs)
	if err != nil {
		return Baseline{}, err
	}
	listOut, err := w.configList(ctx)
	if err != nil {
		return Baseline{}, gitFailure(configListRule, err)
	}
	hooks, err := w.hooksState(ctx)
	if err != nil {
		return Baseline{}, err
	}
	if err := w.checkIndexFlags(ctx); err != nil {
		return Baseline{}, err
	}
	head, branch, err := w.headState(ctx)
	if err != nil {
		return Baseline{}, err
	}
	if branch == "" {
		return Baseline{}, fmt.Errorf("%w: HEAD is not on a branch", ErrInvalidInput)
	}
	// The listing is digested once the branch is known, since its digest
	// leaves out the branch settings of other branches. A listing that is not
	// in the accepted shape is a git failure here: errConfigList wraps
	// ErrGitFailed.
	branchDigest := digestString(branch)
	list, items, err := configListDigest(listOut, branchDigest)
	if err != nil {
		return Baseline{}, err
	}
	target, err := resolvePushTarget(items, branch)
	if err != nil {
		return Baseline{}, err
	}
	remote, err := w.remoteOID(ctx, target)
	if err != nil {
		return Baseline{}, err
	}
	// A merge gate baseline is only ever HEAD as pushed: a commit not pushed
	// stops the run before the target files are read.
	if kind == baselineMergeGate && remote != head {
		return Baseline{}, &GitStateError{Parts: []string{PartRemote}}
	}
	state, err := w.collectTargets(ctx, defaultTargetLimits)
	if err != nil {
		return Baseline{}, err
	}
	return newBaseline(kind, head, branchDigest, remote, hooks, config, list, info, state.digest, recordDigest(state.record)), nil
}

// stateCheck selects the parts compareState reads besides the files. The zero
// value is the stricter one.
type stateCheck int

const (
	// checkWithRemote also compares the push target branch's OID.
	checkWithRemote stateCheck = iota
	// checkLocal compares HEAD, the branch and the index flags only.
	checkLocal
)

// headRuleKind says what HEAD must be. The zero value is the stricter one.
type headRuleKind int

const (
	// headIsCommit: HEAD is commit, and the push target is at the rule's
	// remote when set (relay-changes), else at the baseline's OID (inspect,
	// finish, push).
	headIsCommit headRuleKind = iota
	// headFollowsBaseline: HEAD is the baseline's commit or continues in one
	// line from it; the push target is at the baseline's commit (review-check,
	// review-push).
	headFollowsBaseline
	// headRelayFixed: HEAD is a relay review's fix commit, a commit whose
	// only parent is the baseline's commit (the prompt's head); the push
	// target is at the rule's remote (relay-record).
	headRelayFixed
	// headRelayRecorded: HEAD is a relay review's record commit, a commit
	// whose only parent is a fix commit and whose tree is the fix commit's;
	// when the rule names a commit, HEAD is it, and when the rule allows the
	// anchor, HEAD may also be the baseline's commit (a run that fixed
	// nothing). The push target is at the rule's remote (relay-push,
	// relay-section).
	headRelayRecorded
)

// headRule pairs the kind with the commit it is anchored at. remote and
// orAnchor are read by the relay kinds only: remote is the OID the push
// target must be at (no default, so a relay rule without one is refused),
// and orAnchor lets headRelayRecorded accept the baseline's commit.
type headRule struct {
	kind     headRuleKind
	commit   string
	remote   string
	orAnchor bool
}

// stateResult is what compareState checked: the push target, the HEAD OID it
// read, and, under headFollowsBaseline, the number of commits after the
// baseline's commit.
type stateResult struct {
	target  pushTarget
	head    string
	commits int
}

// maxReviewCommits bounds the commits after the baseline's commit that the
// line check walks, so a long line that never reaches the baseline's commit
// does not run git without end.
const maxReviewCommits = 32

// lineRule names the rule a line from the baseline's commit failed. Its values
// are fixed words, never a SHA; GitStateError.Rule holds only these.
type lineRule string

const (
	// lineMergeCommit: a commit on the line has two or more parents.
	lineMergeCommit lineRule = "merge-commit"
	// lineRootCommit: a commit on the line has no parent.
	lineRootCommit lineRule = "root-commit"
	// lineTooLong: more than maxReviewCommits commits follow the baseline's
	// commit, or the line does not reach the baseline's commit within them.
	lineTooLong lineRule = "line-too-long"
)

// HeadLineRules lists the rule names a head stop of review-check and
// review-push prints, in the order the guide's table lists them, so the guide can be
// checked against them.
func HeadLineRules() []string {
	names := make([]string, 0, len(headLineRules))
	for _, rule := range headLineRules {
		names = append(names, string(rule))
	}
	return names
}

// headLineRules is the order HeadLineRules gives.
var headLineRules = []lineRule{
	lineMergeCommit,
	lineRootCommit,
	lineTooLong,
}

// lineError builds every head stop that carries a Rule; by convention no
// other code in the package sets Rule.
func lineError(rule lineRule) *GitStateError {
	return &GitStateError{Parts: []string{PartHead}, Rule: string(rule)}
}

// followsBaseline walks the parents from head, the OID headState read (the
// symbolic HEAD is never resolved again), until it reaches the baseline's
// commit. Every commit walked has exactly one parent; commits are read with
// commitObject, so neither replace refs nor the commit-graph can fake a
// parent. It returns the number of commits after the
// baseline's commit: 0 when head is that commit.
func (w *Worktree) followsBaseline(ctx context.Context, base Baseline, head string) (int, error) {
	oid := head
	for n := 0; ; n++ {
		if oid == base.head {
			return n, nil
		}
		if n == maxReviewCommits {
			return 0, lineError(lineTooLong)
		}
		_, parents, _, err := w.commitObject(ctx, oid)
		if err != nil {
			return 0, err
		}
		switch len(parents) {
		case 0:
			return 0, lineError(lineRootCommit)
		case 1:
		default:
			return 0, lineError(lineMergeCommit)
		}
		oid = parents[0]
	}
}

// headCheck compares HEAD, the OID headState read, with one kind of head
// rule. It returns the number of commits after the rule's anchor and the OID
// the push target must be at.
type headCheck func(w *Worktree, ctx context.Context, base Baseline, head string, rule headRule) (commits int, wantRemote string, err error)

// headChecks maps each head rule kind to its check; a kind with no entry is
// refused.
var headChecks = map[headRuleKind]headCheck{
	headIsCommit:        (*Worktree).headIsCommitCheck,
	headFollowsBaseline: (*Worktree).headFollowsBaselineCheck,
	headRelayFixed:      (*Worktree).headRelayFixedCheck,
	headRelayRecorded:   (*Worktree).headRelayRecordedCheck,
}

// headIsCommitCheck: HEAD is the rule's commit; the push target must be at
// the rule's remote when set, else at the baseline's OID.
func (w *Worktree) headIsCommitCheck(_ context.Context, base Baseline, head string, rule headRule) (int, string, error) {
	if head != rule.commit {
		return 0, "", &GitStateError{Parts: []string{PartHead}}
	}
	if rule.remote != "" {
		return 0, rule.remote, nil
	}
	return 0, base.remoteOID, nil
}

// headFollowsBaselineCheck: HEAD is the baseline's commit or follows it; the
// push target must be at it.
func (w *Worktree) headFollowsBaselineCheck(ctx context.Context, base Baseline, head string, _ headRule) (int, string, error) {
	commits, err := w.followsBaseline(ctx, base, head)
	if err != nil {
		return 0, "", err
	}
	return commits, base.head, nil
}

// relayRecordedCommits is the number of commits a relay review's record
// commit is above the prompt's head: the fix commit and itself.
const relayRecordedCommits = 2

// headRelayFixedCheck: HEAD's only parent is the baseline's commit, read
// from the commit object as stored; the push target must be at the rule's
// remote.
func (w *Worktree) headRelayFixedCheck(ctx context.Context, base Baseline, head string, rule headRule) (int, string, error) {
	if !gitstate.ValidObjectID(rule.remote) {
		return 0, "", fmt.Errorf("%w: relay head rule remote", ErrInvalidInput)
	}
	_, parents, _, err := w.commitObject(ctx, head)
	if err != nil {
		return 0, "", err
	}
	if !slices.Equal(parents, []string{base.head}) {
		return 0, "", &GitStateError{Parts: []string{PartHead}}
	}
	return 1, rule.remote, nil
}

// headRelayRecordedCheck: HEAD is the baseline's commit when the rule allows
// the anchor; otherwise HEAD is the rule's commit when it names one, its only
// parent is a commit whose only parent is the baseline's commit, and its tree
// is that commit's (the record commit is empty). The push target must be at
// the rule's remote.
func (w *Worktree) headRelayRecordedCheck(ctx context.Context, base Baseline, head string, rule headRule) (int, string, error) {
	if !gitstate.ValidObjectID(rule.remote) {
		return 0, "", fmt.Errorf("%w: relay head rule remote", ErrInvalidInput)
	}
	if rule.orAnchor && head == base.head {
		return 0, rule.remote, nil
	}
	if rule.commit != "" && head != rule.commit {
		return 0, "", &GitStateError{Parts: []string{PartHead}}
	}
	tree, parents, _, err := w.commitObject(ctx, head)
	if err != nil {
		return 0, "", err
	}
	if len(parents) != 1 {
		return 0, "", &GitStateError{Parts: []string{PartHead}}
	}
	fixTree, fixParents, _, err := w.commitObject(ctx, parents[0])
	if err != nil {
		return 0, "", err
	}
	if !slices.Equal(fixParents, []string{base.head}) || tree != fixTree {
		return 0, "", &GitStateError{Parts: []string{PartHead}}
	}
	return relayRecordedCommits, rule.remote, nil
}

// checkBranch is the one place a branch difference is classified: HEAD off
// the baseline's branch (another branch, or detached) is PartBranch, never
// PartHead, and a caller compares HEAD only after it passes.
func checkBranch(base Baseline, branch string) error {
	if branch == "" || digestString(branch) != base.branch {
		return &GitStateError{Parts: []string{PartBranch}}
	}
	return nil
}

// compareState runs CheckState and then compares the index flags, the
// branch, and HEAD by rule; unless check is checkLocal it also compares the
// push target branch's OID with the OID rule names. Each step runs only when
// the steps before it pass, so a rewritten configuration runs no git but
// git config --list.
func (w *Worktree) compareState(ctx context.Context, base Baseline, records RecordNames, rule headRule, check stateCheck) (stateResult, error) {
	return w.compareStateWith(ctx, base, records, nil, rule, check)
}

// compareStateWith is compareState with extra, when not nil, run right after
// CheckState and before the index flags, the branch, HEAD, and the push
// target: a relay review compares the git state outside the baseline there,
// so a difference in it is reported before a branch or HEAD difference.
func (w *Worktree) compareStateWith(ctx context.Context, base Baseline, records RecordNames, extra func(context.Context) error, rule headRule, check stateCheck) (stateResult, error) {
	items, err := w.checkState(ctx, base, records)
	if err != nil {
		return stateResult{}, err
	}
	if extra != nil {
		if err := extra(ctx); err != nil {
			return stateResult{}, err
		}
	}
	if err := w.checkIndexFlags(ctx); err != nil {
		return stateResult{}, err
	}
	head, branch, err := w.headState(ctx)
	if err != nil {
		return stateResult{}, err
	}
	if err := checkBranch(base, branch); err != nil {
		return stateResult{}, err
	}
	headCheckFn, ok := headChecks[rule.kind]
	if !ok {
		return stateResult{}, fmt.Errorf("%w: unknown head rule", ErrInvalidInput)
	}
	commits, wantRemote, err := headCheckFn(w, ctx, base, head, rule)
	if err != nil {
		return stateResult{}, err
	}
	target, err := resolvePushTarget(items, branch)
	if err != nil {
		return stateResult{}, err
	}
	result := stateResult{target: target, head: head, commits: commits}
	if check == checkLocal {
		return result, nil
	}
	oid, err := w.remoteOID(ctx, target)
	if err != nil {
		return stateResult{}, err
	}
	if oid != wantRemote {
		return stateResult{}, &GitStateError{Parts: []string{PartRemote}}
	}
	return result, nil
}
