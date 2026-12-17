// Package mergepr implements the mechanics behind the /mergepr command: it
// prepares a PR for message drafting, then squash-merges it and cleans up.
//
// It is an internal developer tool that trusts the local checkout and its
// configuration. Its only safety obligations are to merge exactly the head that
// was prepared (--match-head-commit), into the prepared base, after CI passed,
// only when the protocol-number check passes against a freshly fetched
// origin/main both before CI is awaited and right before the merge, only when,
// for a PR into main, the number check finds nothing wrong with the task and
// ADR numbers the PR adds both after CI passed and right before the merge,
// only when the subject and body carry the editorial correction lines of the
// PR's commits exactly as the correction check reads them from the commit
// objects both before the approval (check-body) and right before the merge,
// and never to delete a local branch that holds commits outside the PR. After
// the merge it compares the merge commit's correction lines with the body it
// checked and sent, and reports a difference; it cannot undo the merge.
package mergepr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/ghci"
	"github.com/isseis/yt2column/internal/numreserve"
)

const (
	gitCommand = "git"
	ghCommand  = "gh"

	openState   = "OPEN"
	mergedState = "MERGED"

	stateFileName  = "state.json"
	logFileName    = "log.txt"
	statFileName   = "stat.txt"
	bodyFileName   = "body.txt"
	markerFileName = "marker"

	correctionsFileName = "corrections.txt"
	paragraphFileName   = "paragraph.txt"

	// The body files build-body writes. The names differ from bodyFileName,
	// which holds the PR's description.
	messageBodyFileName    = "message-body.txt"
	messageAltBodyFileName = "message-body-alt.txt"

	// markerContent is written to markerFileName so removal can tell a directory
	// Prepare created from one that merely shares its name prefix.
	markerContent = "mergepr work directory\n"

	workDirPrefix = "mergepr-"

	fileMode = 0o600

	prViewFields = "number,title,state,headRefName,headRefOid,baseRefName,url,body"
)

// Protocol is the version of the tool's command-line contract. The command
// documents pass it back with --protocol, so an installed binary that predates
// the documents stops instead of merging without the checks they expect.
const Protocol = 4

// mainRefspec fetches main into its remote-tracking ref whatever the
// repository's remote.origin.fetch says, so the protocol-number check always
// compares with the main origin has now.
const mainRefspec = "+refs/heads/" + mainBranch + ":" + mainRef

// Runner runs an external command without a shell and returns its standard
// output. Tests substitute a scripted fake; production uses NewOSRunner.
type Runner = cmdrunner.Runner

// Tool implements the /mergepr mechanics against the repository in the current
// working directory.
type Tool struct {
	run Runner
	// mainFetch runs the fetch of main before each protocol check, with the
	// same environment as the check's own git (no GIT_* variable), so the
	// fetch updates the repository the check reads.
	mainFetch Runner
	// ci runs the gh calls that read the GitHub Actions checks, with an output
	// cap; ciWait bounds how long Prepare waits for them.
	ci       Runner
	ciWait   ghci.WaitOptions
	protocol protocolChecker
	numbers  NumberChecker
	// corrections reads the correction lines of the PR's commits and of the
	// merge commit, and the trailers git reads from a message.
	corrections correctionSource
}

// NumberChecker checks the task and ADR numbers a PR head adds before it is
// merged into main. The production checker is numreserve's Tool, which reads
// origin with its own bounds; tests substitute a fake. It returns the
// findings, none to let the merge go on, or an error to stop it.
type NumberChecker interface {
	CheckAdded(ctx context.Context, head, headBranch string) ([]numreserve.AddedNumberIssue, error)
}

// protocolChecker checks the protocol numbers of the PR head against
// origin/main. It returns the summary and nil to pass, and an error wrapping
// errProtocolMismatch or errProtocolUnreadable to stop.
type protocolChecker interface {
	check(ctx context.Context, headOID, baseRefName string) (protocolSummary, error)
}

// New returns a Tool that runs external commands through runner and checks
// the numbers a PR adds with numbers. The protocol-number check runs git
// through its own Runner in the current directory, with the GIT_* variables
// removed from the environment.
func New(runner Runner, numbers NumberChecker) *Tool {
	git := newGitRunner("")
	return &Tool{run: runner, mainFetch: git, ci: newCIRunner(), ciWait: defaultCIWait(), protocol: newProtocolCheck(git), numbers: numbers, corrections: newGitCorrectionSource("")}
}

// checkNumbers runs the number check on the prepared head.
//
// Contract: a PR whose base is not main is not checked, because only main's
// numbers must stay unique; for a PR into main, a finding stops with a
// *NumberIssuesError and a check that could not read its inputs stops with
// errNumberUnreadable, so neither lets the merge go on.
func (t *Tool) checkNumbers(ctx context.Context, state State) error {
	if state.BaseRefName != mainBranch {
		return nil
	}
	issues, err := t.numbers.CheckAdded(ctx, state.HeadRefOID, state.HeadRefName)
	if err != nil {
		return fmt.Errorf("%w: %w", errNumberUnreadable, err)
	}
	if len(issues) > 0 {
		return &NumberIssuesError{Issues: issues}
	}
	return nil
}

// command returns the mergepr command line an error message shows, with this
// binary's --protocol before the other arguments, so running it as shown
// passes the protocol comparison.
func command(subcommand string, args ...string) string {
	return strings.Join(append([]string{"mergepr", subcommand, "--protocol", strconv.Itoa(Protocol)}, args...), " ")
}

func prepareCommand(number int) string { return command("prepare", strconv.Itoa(number)) }

// cleanupCommand is the cleanup an error message shows. With the body file
// the merge was given, the cleanup also runs the post-merge comparison.
func cleanupCommand(statePath, bodyPath string) string {
	if bodyPath == "" {
		return command("cleanup", "--state", statePath)
	}
	return command("cleanup", "--state", statePath, "--body-file", bodyPath)
}

func discardCommand(statePath string) string { return command("discard", "--state", statePath) }

// ShownCommands returns every mergepr command an error message of this
// package can show for the PR number, the state file, and the body file a
// merge was given, built the same way the messages build them.
func ShownCommands(number int, statePath, bodyPath string) []string {
	return []string{prepareCommand(number), cleanupCommand(statePath, bodyPath), discardCommand(statePath)}
}

// checkProtocol fetches main into origin/main, then runs the protocol-number
// check on head and base. Contract: the check never runs on an origin/main
// that this call could not fetch; a failed fetch stops as unreadable.
func (t *Tool) checkProtocol(ctx context.Context, headOID, baseRefName string) (protocolSummary, error) {
	if _, err := t.mainFetch.Run(ctx, gitCommand, "fetch", "origin", mainRefspec); err != nil {
		return protocolSummary{}, &protocolUnreadableError{Kind: unreadableFetch, Rev: mainRef, Detail: err.Error()}
	}
	return t.protocol.check(ctx, headOID, baseRefName)
}

func (t *Tool) git(ctx context.Context, args ...string) ([]byte, error) {
	return t.run.Run(ctx, gitCommand, args...)
}

func (t *Tool) gh(ctx context.Context, args ...string) ([]byte, error) {
	return t.run.Run(ctx, ghCommand, args...)
}

// State pins the values Prepare saw, so Merge and Cleanup act on the same PR,
// head, and base. WorkDir is the absolute path of the directory Prepare
// created; Merge and Cleanup use it to confirm that the directory holding the
// state file is the one Prepare made before removing it.
type State struct {
	Number      int    `json:"number"`
	HeadRefName string `json:"headRefName"`
	HeadRefOID  string `json:"headRefOid"`
	BaseRefName string `json:"baseRefName"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	WorkDir     string `json:"workDir"`
}

func (s State) number() string { return strconv.Itoa(s.Number) }

// Prepared is the result of Prepare: the pinned state and the directory holding
// state.json and the drafting material.
type Prepared struct {
	State State
	Dir   string
	// ProtocolCheck is the one-line summary of the protocol-number check that
	// passed.
	ProtocolCheck string
	// Accepted is the number of accepted correction lines, the lines of
	// corrections.txt.
	Accepted int
	// Rejected are the correction lines that hold a rejected character, in
	// range order. Prepare does not stop on them: the caller asks whether to
	// drop them or fix the branch.
	Rejected []RejectedLine
}

// Report describes what Merge or Cleanup did.
type Report struct {
	// ProtocolCheck is the one-line summary of the protocol-number check that
	// passed right before the merge; empty when Merge stopped before it.
	ProtocolCheck  string
	MergeCommitOID string
	BaseUpdated    bool
	LocalDeleted   bool
	// Note tells the operator what was left for them to do, if anything.
	Note string
	// Merged is true once this run knows the PR is merged: gh pr merge
	// succeeded, or the cleanup read the merge commit. The report then says
	// whether the correction lines were verified.
	Merged bool
	// CorrectionsChecked is true only when the post-merge comparison ran and
	// found the lines equal, so the zero value means "not verified".
	CorrectionsChecked bool
	// CorrectionsVerified is the number of reserved-prefix lines found equal;
	// meaningful only when CorrectionsChecked is true.
	CorrectionsVerified int
}

// writeFile is a variable only so a test can force a write failure after the
// work directory exists; production always uses os.WriteFile.
var writeFile = os.WriteFile

// removeAllDir is a variable only so a test can force a removal failure after
// the work directory exists; production always uses os.RemoveAll.
var removeAllDir = os.RemoveAll

// Prepare resolves the PR (the current branch's when prArg is empty), waits for
// CI, and writes the state and drafting material into a fresh directory inside
// the active worktree, so the material stays within the checkout rather than in
// a shared temporary directory.
func (t *Tool) Prepare(ctx context.Context, prArg string) (Prepared, error) {
	prepared, _, err := t.prepare(ctx, prArg)
	return prepared, err
}

// Reprepare removes the preparation previousStatePath names, with the checks
// Discard applies, before it reads the PR, then prepares as Prepare does.
// Contract: a previous preparation that cannot be removed stops it before
// gh is called and before a new work directory exists, with an error that
// wraps errPreviousNotDiscarded; once the previous one is removed, a stop of
// the preparation is returned as a *PreviousDiscardedError that names the
// removed directory and, when the new directory could not be removed, that
// one too.
func (t *Tool) Reprepare(ctx context.Context, prArg, previousStatePath string) (Prepared, error) {
	state, err := loadState(previousStatePath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			err = fmt.Errorf("previous state file not found: %w", err)
		}
		return Prepared{}, fmt.Errorf("%w: %w", errPreviousNotDiscarded, err)
	}
	removed, err := discardWorkDir(state, previousStatePath)
	if err != nil {
		return Prepared{}, fmt.Errorf("%w: %w", errPreviousNotDiscarded, err)
	}
	prepared, left, err := t.prepare(ctx, prArg)
	if err != nil {
		return Prepared{}, &PreviousDiscardedError{Dir: removed, LeftDir: left, Err: err}
	}
	return prepared, nil
}

// prepare is Prepare's work. When it stops after creating the work directory
// and cannot remove it, it also returns that directory as leftDir.
func (t *Tool) prepare(ctx context.Context, prArg string) (prepared Prepared, leftDir string, err error) {
	args := []string{"pr", "view"}
	if prArg != "" {
		args = append(args, prArg)
	}
	out, err := t.gh(ctx, append(args, "--json", prViewFields)...)
	if err != nil {
		return Prepared{}, "", fmt.Errorf("read PR: %w", err)
	}
	var pr struct {
		State
		PRState string `json:"state"`
		Body    string `json:"body"`
	}
	if err := json.Unmarshal(out, &pr); err != nil {
		return Prepared{}, "", fmt.Errorf("parse PR: %w", err)
	}
	if pr.PRState != openState {
		return Prepared{}, "", fmt.Errorf("%w: state is %s", errPRNotOpen, pr.PRState)
	}
	state := pr.State
	if _, err := t.git(ctx, "fetch", "origin"); err != nil {
		return Prepared{}, "", fmt.Errorf("fetch origin: %w", err)
	}
	// The protocol check runs before CI is awaited, so a number conflict shows
	// at once, and before the work directory exists, so a stop leaves nothing.
	summary, err := t.checkProtocol(ctx, state.HeadRefOID, state.BaseRefName)
	if err != nil {
		return Prepared{}, "", err
	}
	if err := t.waitChecks(ctx, state); err != nil {
		return Prepared{}, "", err
	}
	// The number check runs after CI, which can take minutes, so it sees the
	// newest origin it can before the merge question, and before the work
	// directory exists, so a stop leaves nothing.
	if err := t.checkNumbers(ctx, state); err != nil {
		return Prepared{}, "", err
	}
	material, err := t.readMaterial(ctx, state)
	if err != nil {
		return Prepared{}, "", err
	}
	gitDir, err := t.git(ctx, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return Prepared{}, "", fmt.Errorf("find the git directory: %w", err)
	}
	workRoot, err := t.git(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return Prepared{}, "", fmt.Errorf("find the worktree root: %w", err)
	}
	base := workDirBase(outputLine(workRoot), outputLine(gitDir))
	// The dir: and state: output records are line-oriented, so a path holding a line break cannot be reported unambiguously.
	if strings.ContainsAny(base, "\r\n") {
		return Prepared{}, "", fmt.Errorf("%w: %q", errUnprintablePath, base)
	}
	dir, err := os.MkdirTemp(base, workDirPrefix)
	if err != nil {
		return Prepared{}, "", fmt.Errorf("create work directory: %w", err)
	}
	// A failed write must not leave a persistent directory inside the checkout,
	// and without a complete state.json the operator could not run discard on it.
	defer func() {
		if err != nil {
			if rmErr := removeAllDir(dir); rmErr != nil {
				// Name the directory Prepare is returning an error with, so the
				// operator can find and discard the partial preparation.
				err = fmt.Errorf("%w; remove work directory %s: %w", err, dir, rmErr)
				leftDir = dir
			}
		}
	}()
	state.WorkDir = dir
	stateOut, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return Prepared{}, "", fmt.Errorf("encode state: %w", err)
	}
	files := map[string][]byte{
		stateFileName:  append(stateOut, '\n'),
		logFileName:    material.log,
		statFileName:   material.stat,
		bodyFileName:   []byte(pr.Body),
		markerFileName: []byte(markerContent),
		// Line n of corrections.txt is accepted line n, the number --drop
		// names.
		correctionsFileName: linesBytes(material.corrections.Accepted),
	}
	for name, data := range files {
		if err := writeFile(filepath.Join(dir, name), data, fileMode); err != nil {
			return Prepared{}, "", fmt.Errorf("write %s: %w", name, err)
		}
	}
	return Prepared{State: state, Dir: dir, ProtocolCheck: summary.String(), Accepted: len(material.corrections.Accepted), Rejected: material.corrections.Rejected}, "", nil
}

// material is what Prepare reads for drafting: the commit log, the diff
// stat, and the range's correction lines.
type material struct {
	log, stat   []byte
	corrections correctionSet
}

// readMaterial reads the drafting material of the prepared range. It runs
// before the work directory exists, so a range whose correction lines cannot
// be read leaves nothing behind. Rejected lines are returned, not an error:
// the preparation must hold while the operator chooses to drop them.
func (t *Tool) readMaterial(ctx context.Context, state State) (material, error) {
	baseRef := "origin/" + state.BaseRefName
	logOut, err := t.git(ctx, "log", "--format=%h %s%n%n%b", baseRef+".."+state.HeadRefOID)
	if err != nil {
		return material{}, fmt.Errorf("read commit log: %w", err)
	}
	statOut, err := t.git(ctx, "diff", "--stat", baseRef+"..."+state.HeadRefOID)
	if err != nil {
		return material{}, fmt.Errorf("read diff stat: %w", err)
	}
	lines, err := t.corrections.rangeLines(ctx, state.BaseRefName, state.HeadRefOID)
	if err != nil {
		return material{}, err
	}
	return material{log: logOut, stat: statOut, corrections: classifyCorrectionLines(lines)}, nil
}

// linesBytes returns lines each ended by an LF, or no byte for no line.
func linesBytes(lines [][]byte) []byte {
	var b []byte
	for _, l := range lines {
		b = append(append(b, l...), '\n')
	}
	return b
}

// Paragraph writes paragraph.txt, the correction block with drops applied,
// into the prepared work directory, and returns its path and the number of
// lines of the block. Contract: it touches no network and reads the range
// again from git, never from corrections.txt; it writes only into the
// directory Prepare recorded and marked (the check Discard applies before a
// removal), and a drop or a rejected line that does not match the range
// stops it before it writes.
func (t *Tool) Paragraph(ctx context.Context, statePath string, drops Drops) (string, int, error) {
	state, err := loadState(statePath)
	if err != nil {
		return "", 0, err
	}
	dir, err := checkWorkDir(state, statePath)
	if err != nil {
		return "", 0, err
	}
	block, err := expectedBlock(ctx, t.corrections, state.BaseRefName, state.HeadRefOID, drops)
	if err != nil {
		return "", 0, err
	}
	path := filepath.Join(dir, paragraphFileName)
	if err := writeFile(path, paragraphBytes(block), fileMode); err != nil {
		return "", 0, fmt.Errorf("write %s: %w", paragraphFileName, err)
	}
	return path, len(block), nil
}

// CheckBody runs the correction check on a subject and body before the
// approval question and returns the number of lines of the block. Contract:
// it touches no network, reads the range again from git, and writes
// nothing.
func (t *Tool) CheckBody(ctx context.Context, statePath, subjectPath, bodyPath string, drops Drops) (int, error) {
	state, err := loadState(statePath)
	if err != nil {
		return 0, err
	}
	subject, err := readSubject(subjectPath)
	if err != nil {
		return 0, err
	}
	body, err := os.ReadFile(bodyPath) //nolint:gosec // an operator-supplied path
	if err != nil {
		return 0, fmt.Errorf("read body file: %w", err)
	}
	block, err := checkCorrections(ctx, t.corrections, state.BaseRefName, state.HeadRefOID, drops, []byte(subject), body)
	if err != nil {
		return 0, err
	}
	return len(block), nil
}

// removeFile and createBodyFile are variables only so a test can force a
// failure of the removal of a body file, or place a link before the exclusive
// creation; production always uses os.Remove and an exclusive create with
// fileMode. Contract of createBodyFile: it creates path only when nothing
// (a symbolic link included) is there, and never follows a link.
var (
	removeFile     = os.Remove
	createBodyFile = func(path string) (*os.File, error) {
		return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode) //nolint:gosec // path is a fixed name inside the checked work directory
	}
)

// BuildInputs names the files build-body reads. AltSummaryPath is empty when
// only one version of the body is built.
type BuildInputs struct {
	SubjectPath    string
	SummaryPath    string
	AltSummaryPath string
	TailPath       string
}

// BuiltBody is what BuildBody wrote: the absolute path of each version's body
// file (AltPath empty when no alternative summary was given) and the number
// of lines of the correction block.
type BuiltBody struct {
	Path    string
	AltPath string
	Lines   int
}

// bodyVersionInput is one version of the body: its summary and the file it
// is written to.
type bodyVersionInput struct {
	version BodyVersion
	summary []byte
	path    string
}

// BuildBody builds each version of the squash body from its parts and the
// correction block, checks each against the subject, and writes the body
// files into the prepared work directory only when every version passes.
// Contract, in this order: it reads the state file and checks the work
// directory (a stop here reads only the state file and writes and removes
// nothing); it then
// removes both body files, so no stop after this point leaves the previous
// call's body to be used; it reads the subject and the parts and judges
// their form and paths; it reads the range's correction lines from git once;
// it checks every version; and it creates the body files exclusively,
// removing the ones it created if a later one fails. It runs no command but
// git through the correction reading and touches no network.
func (t *Tool) BuildBody(ctx context.Context, statePath string, in BuildInputs, drops Drops) (BuiltBody, error) {
	state, err := loadState(statePath)
	if err != nil {
		return BuiltBody{}, err
	}
	dir, err := checkWorkDir(state, statePath)
	if err != nil {
		return BuiltBody{}, err
	}
	bodyPath := filepath.Join(dir, messageBodyFileName)
	altBodyPath := filepath.Join(dir, messageAltBodyFileName)
	// The links are found before the body files are removed: a part that is
	// a hard link to one would otherwise still hold the previous call's body.
	pathErr := outputPathProblems(in, bodyPath, altBodyPath)
	if err := removeBodyFiles(bodyPath, altBodyPath); err != nil {
		return BuiltBody{}, err
	}
	if pathErr != nil {
		return BuiltBody{}, pathErr
	}
	subject, err := readSubject(in.SubjectPath)
	if err != nil {
		return BuiltBody{}, err
	}
	summary, err := readPart("summary", in.SummaryPath)
	if err != nil {
		return BuiltBody{}, err
	}
	var alt []byte
	hasAlt := in.AltSummaryPath != ""
	if hasAlt {
		if alt, err = readPart("alt-summary", in.AltSummaryPath); err != nil {
			return BuiltBody{}, err
		}
	}
	tail, err := readPart("tail", in.TailPath)
	if err != nil {
		return BuiltBody{}, err
	}
	if err := checkBodyPartForms(summary, alt, hasAlt, tail); err != nil {
		return BuiltBody{}, err
	}
	block, err := expectedBlock(ctx, t.corrections, state.BaseRefName, state.HeadRefOID, drops)
	if err != nil {
		return BuiltBody{}, err
	}
	versions := []bodyVersionInput{{VersionBody, summary, bodyPath}}
	if hasAlt {
		versions = append(versions, bodyVersionInput{VersionAltBody, alt, altBodyPath})
	}
	bodies := make([][]byte, len(versions))
	var mismatched BodyMismatchError
	for i, v := range versions {
		bodies[i] = assembleBody(v.summary, block, tail)
		err := checkAgainstBlock(ctx, t.corrections, block, []byte(subject), bodies[i])
		if mismatch, ok := errors.AsType[*CorrectionMismatchError](err); ok {
			mismatched.Versions = append(mismatched.Versions, VersionMismatch{Version: v.version, Mismatch: mismatch})
			continue
		}
		if err != nil {
			// git could not be read: the other versions are not checked.
			return BuiltBody{}, err
		}
	}
	if len(mismatched.Versions) > 0 {
		return BuiltBody{}, &mismatched
	}
	if err := writeBodyFiles(versions, bodies); err != nil {
		return BuiltBody{}, err
	}
	built := BuiltBody{Path: bodyPath, Lines: len(block)}
	if hasAlt {
		built.AltPath = altBodyPath
	}
	return built, nil
}

// readPart reads a part file; name says which part in the error.
func readPart(name, path string) ([]byte, error) {
	data, err := os.ReadFile(path) //nolint:gosec // an operator-supplied path
	if err != nil {
		return nil, fmt.Errorf("read %s file: %w", name, err)
	}
	return data, nil
}

// removeBodyFiles removes the two body files, skipping one that is not
// there, and tries both even when the first fails. A failure names each file
// it could not remove.
func removeBodyFiles(paths ...string) error {
	var errs []error
	for _, path := range paths {
		if err := removeFile(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("remove previous body file %s: %w", path, err))
		}
	}
	return errors.Join(errs...)
}

// writeBodyFiles creates each version's file exclusively and writes its body.
// Contract: when a create or a write fails, it removes the files this call
// created (by what it created, never by a name that failed to be created
// because something was already there) and reports each file it could not
// remove.
func writeBodyFiles(versions []bodyVersionInput, bodies [][]byte) error {
	var created []string
	fail := func(err error) error {
		errs := []error{err}
		for _, path := range created {
			if rmErr := removeFile(path); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
				errs = append(errs, fmt.Errorf("remove body file %s: %w", path, rmErr))
			}
		}
		return errors.Join(errs...)
	}
	for i, v := range versions {
		f, err := createBodyFile(v.path)
		if err != nil {
			return fail(fmt.Errorf("create %s: %w", v.path, err))
		}
		created = append(created, v.path)
		_, werr := f.Write(bodies[i])
		cerr := f.Close()
		if err := errors.Join(werr, cerr); err != nil {
			return fail(fmt.Errorf("write %s: %w", v.path, err))
		}
	}
	return nil
}

// outputPathProblems returns a *BodyPartError for each of the subject and the
// parts whose path is one of the two body files, and for an alternative
// summary whose path is the summary's, or nil. A path is the same by its
// absolute, cleaned spelling or when os.SameFile says both name one file (a
// symbolic or hard link, or another spelling on a case-insensitive file
// system). A path that cannot be statted is not the same here: reading it
// fails later with the OS's error.
func outputPathProblems(in BuildInputs, bodyPath, altBodyPath string) error {
	var problems bodyPartProblems
	for _, part := range []struct {
		part BodyPart
		path string
	}{{PartSubject, in.SubjectPath}, {PartSummary, in.SummaryPath}, {PartAltSummary, in.AltSummaryPath}, {PartTail, in.TailPath}} {
		if part.path == "" {
			continue
		}
		if samePath(part.path, bodyPath) || samePath(part.path, altBodyPath) {
			problems.add(part.part, ReasonOutputPath)
		}
	}
	if in.AltSummaryPath != "" && samePath(in.AltSummaryPath, in.SummaryPath) {
		problems.add(PartAltSummary, ReasonSameAsSummary)
	}
	return problems.err()
}

// samePath reports whether a and b are the same path by spelling or name the
// same existing file.
func samePath(a, b string) bool {
	if absClean(a) == absClean(b) {
		return true
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// absClean returns the absolute, cleaned form of path, or the cleaned path
// when the working directory cannot be read.
func absClean(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

// workDirBase returns a directory inside the active worktree in which to create
// the drafting directory. In the primary checkout the git directory is itself
// inside the worktree, so use it and keep the material out of git's view. A
// linked worktree's git directory lives in the primary checkout, so fall back
// to the worktree root to stay inside the active checkout.
func workDirBase(workRoot, gitDir string) string {
	rel, err := filepath.Rel(workRoot, gitDir)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return gitDir
	}
	return workRoot
}

// outputLine returns a command's output with exactly one trailing newline
// removed. Git terminates each record with a single LF, so any carriage return
// before that LF is part of the value: a worktree path whose final byte is a
// carriage return is emitted as "<path>\r\n", and stripping the carriage return
// too would name a different, usually nonexistent root. Unlike strings.TrimSpace
// it keeps leading and trailing spaces, tabs, and any newline that is part of
// the value, so a worktree path that legitimately ends in whitespace is
// preserved.
func outputLine(out []byte) string {
	s := string(out)
	if trimmed, ok := strings.CutSuffix(s, "\n"); ok {
		return trimmed
	}
	return s
}

// Merge squash-merges the prepared head into the prepared base with the
// approved message, then cleans up and compares the merge commit's
// correction lines with the body. Contract: the body file is read once, and
// the bytes the correction check passed are the bytes GitHub receives and
// the post-merge comparison uses, whatever happens to the file afterwards.
func (t *Tool) Merge(ctx context.Context, statePath, subjectPath, bodyPath string, drops Drops) (Report, error) {
	state, err := loadState(statePath)
	if err != nil {
		return Report{}, err
	}
	subject, err := readSubject(subjectPath)
	if err != nil {
		return Report{}, err
	}
	body, err := os.ReadFile(bodyPath) //nolint:gosec // an operator-supplied path
	if err != nil {
		return Report{}, fmt.Errorf("read body file: %w", err)
	}
	live, err := t.viewPR(ctx, state)
	if err != nil {
		return Report{}, err
	}
	if live.State != openState {
		return Report{}, fmt.Errorf("%w: state is %s; if it is already merged, run `%s`", errPRNotOpen, live.State, cleanupCommand(statePath, bodyPath))
	}
	if live.BaseRefName != state.BaseRefName {
		return Report{}, fmt.Errorf("%w: base is %s, prepared for %s; re-run `%s`", errBaseChanged, live.BaseRefName, state.BaseRefName, prepareCommand(state.Number))
	}
	// origin/main may have moved since prepare, so the protocol check runs
	// again on a fresh fetch, on the head the merge is pinned to, from the
	// state file, never from a result recorded there.
	summary, err := t.checkProtocol(ctx, state.HeadRefOID, state.BaseRefName)
	if err != nil {
		if unreadable, ok := errors.AsType[*protocolUnreadableError](err); ok && unreadable.Kind == unreadableFetch {
			return Report{}, fmt.Errorf("%w\nnothing was merged; the preparation still holds, so run the same merge command again once origin can be fetched", err)
		}
		return Report{}, fmt.Errorf("%w\nnothing was merged; discard the preparation with `%s`, then fix the PR", err, discardCommand(statePath))
	}
	checked := Report{ProtocolCheck: summary.String()}
	// The correction check runs on the bytes read above, after the protocol
	// check and before the number check, which stays the last step before gh
	// pr merge.
	if _, err := checkCorrections(ctx, t.corrections, state.BaseRefName, state.HeadRefOID, drops, []byte(subject), body); err != nil {
		if errors.Is(err, errCorrectionUnreadable) {
			return checked, fmt.Errorf("%w\nnothing was merged; the preparation still holds, so run the same merge command again", err)
		}
		return checked, fmt.Errorf("%w\nnothing was merged; discard the preparation with `%s`, then fix the body or the drops and ask for approval again", err, discardCommand(statePath))
	}
	// A number another PR merged since prepare must stop this merge, so the
	// number check runs again as the last step before gh pr merge.
	if err := t.checkNumbers(ctx, state); err != nil {
		if stopErr, ok := errors.AsType[*numreserve.StopError](err); ok && stopErr.Kind == numreserve.StopNetworkOrGitHub {
			return checked, fmt.Errorf("%w\nnothing was merged; the preparation still holds, so run the same merge command again once origin can be read", err)
		}
		return checked, fmt.Errorf("%w\nnothing was merged; discard the preparation with `%s`, then fix the PR", err, discardCommand(statePath))
	}
	bodyFile, err := writeBodyFile(body)
	if err != nil {
		return checked, fmt.Errorf("%w\nnothing was merged; the preparation still holds, so run the same merge command again", err)
	}
	// --match-head-commit makes GitHub refuse the merge if the head moved after
	// prepare, so the merged content is exactly what CI passed and the message
	// describes.
	_, mergeErr := t.gh(ctx, "pr", "merge", state.number(), "--squash", "--subject", subject, "--body-file", bodyFile, "--match-head-commit", state.HeadRefOID)
	// A body file left behind is not a failure of the merge, so it is
	// reported as a note, never as an error that would read as one.
	var leftover string
	if rmErr := os.Remove(bodyFile); rmErr != nil {
		leftover = fmt.Sprintf("could not remove the body file %s (%v); remove it yourself", bodyFile, rmErr)
	}
	if mergeErr != nil {
		checked.Note = leftover
		return checked, fmt.Errorf("merge PR: %w\ncheck the PR; if it was merged anyway, run `%s`", mergeErr, cleanupCommand(statePath, bodyPath))
	}
	report, err := t.cleanup(ctx, state)
	report.ProtocolCheck = checked.ProtocolCheck
	report.Merged = true
	if leftover != "" {
		report.Note = strings.TrimPrefix(report.Note+"; "+leftover, "; ")
	}
	if err == nil {
		_ = removeWorkDir(state, statePath)
	}
	return t.compareAfterMerge(ctx, state, report, err, []byte(subject), body)
}

// writeBodyFile writes body to a new file for gh pr merge --body-file and
// returns its path. Contract: the file is created outside the work directory
// (in the system's temporary directory), readable and writable by its owner
// only, and holds exactly body; on a failure no file is left. The body never
// goes on the command line, whose length is bounded, and the caller removes
// the file right after gh returns.
func writeBodyFile(body []byte) (string, error) {
	f, err := os.CreateTemp("", "mergepr-body-")
	if err != nil {
		return "", fmt.Errorf("create the body file: %w", err)
	}
	_, err = f.Write(body)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", fmt.Errorf("write the body file: %w", err)
	}
	return f.Name(), nil
}

// compareAfterMerge runs the post-merge comparison when the cleanup learned
// the merge commit, and returns the report with the cleanup's error first
// and the comparison's second. Contract: the comparison is with subject and
// body as the caller read them, never with a file read again; a merge
// commit it could not learn leaves the report "not verified".
func (t *Tool) compareAfterMerge(ctx context.Context, state State, report Report, cleanupErr error, subject, body []byte) (Report, error) {
	if report.MergeCommitOID == "" {
		return report, cleanupErr
	}
	n, cmpErr := compareMergedLines(ctx, t.corrections, state.BaseRefName, report.MergeCommitOID, subject, body)
	if cmpErr != nil {
		return report, errors.Join(cleanupErr, cmpErr)
	}
	report.CorrectionsChecked, report.CorrectionsVerified = true, n
	return report, cleanupErr
}

// Cleanup updates the local base branch and deletes the local head branch after
// the PR is merged. The remote head branch is deleted by GitHub's "Automatically
// delete head branches" setting. With a body file (bodyPath not empty), it
// reads the body before the cleanup and runs the post-merge comparison after
// it, as Merge does; without one the comparison does not run and the report
// stays "not verified".
func (t *Tool) Cleanup(ctx context.Context, statePath, bodyPath string) (Report, error) {
	state, err := loadState(statePath)
	if err != nil {
		return Report{}, err
	}
	var body []byte
	if bodyPath != "" {
		if body, err = os.ReadFile(bodyPath); err != nil { //nolint:gosec // an operator-supplied path
			return Report{}, fmt.Errorf("read body file: %w", err)
		}
	}
	report, err := t.cleanup(ctx, state)
	if err == nil {
		_ = removeWorkDir(state, statePath)
	}
	if bodyPath == "" {
		return report, err
	}
	// The subject has no reserved-prefix line (the correction check stops
	// one), so the body alone holds the lines the merge sent.
	return t.compareAfterMerge(ctx, state, report, err, nil, body)
}

// removeWorkDir deletes the prepared work directory. The directory is the unit
// the workflow owns: Prepare creates it, writes the material and a marker file
// into it, and the operator drafts the subject and body files there, so it is
// removed whole rather than file by file. To keep an operator-supplied --state
// path from deleting an unrelated directory, it removes only the directory
// Prepare recorded in the state file, which is also the directory that still
// holds the state file and the marker file Prepare wrote; a state file that was
// moved or copied elsewhere therefore removes nothing. It returns
// errWorkDirMismatch in that case, so an explicit Discard can report it while
// Merge and Cleanup ignore a leftover directory after a cleanup that already
// succeeded.
func removeWorkDir(state State, statePath string) error {
	_, err := discardWorkDir(state, statePath)
	return err
}

// discardWorkDir is removeWorkDir that also returns the directory it
// removed (empty when it removed nothing), for the callers that report it.
// Contract: the directory is removed only after checkWorkDir accepted it, and
// the removal goes through removeAllDir.
func discardWorkDir(state State, statePath string) (string, error) {
	dir, err := checkWorkDir(state, statePath)
	if err != nil {
		return "", err
	}
	if err := removeAllDir(dir); err != nil {
		return "", err
	}
	return dir, nil
}

// checkWorkDir returns the prepared work directory when the state file lives
// in the directory it records, that directory has the shape Prepare
// generates, and it holds the marker file Prepare wrote; otherwise it returns
// errWorkDirMismatch. Removal and Paragraph's write both go through it, so a
// forged state file can neither remove nor write into another directory.
func checkWorkDir(state State, statePath string) (string, error) {
	if state.WorkDir == "" {
		return "", errWorkDirMismatch
	}
	dir, err := filepath.Abs(filepath.Dir(statePath))
	if err != nil || dir != state.WorkDir {
		return "", errWorkDirMismatch
	}
	// A forged state file can name any directory it lives in, so only a directory of the shape Prepare generates is accepted.
	if !strings.HasPrefix(filepath.Base(dir), workDirPrefix) {
		return "", errWorkDirMismatch
	}
	// A forged state file can also live in a directory that merely shares the
	// prefix, so require the marker file Prepare writes and nothing else does.
	marker, err := os.ReadFile(filepath.Join(dir, markerFileName)) //nolint:gosec // dir is the work directory this state file records
	if err != nil || string(marker) != markerContent {
		return "", errWorkDirMismatch
	}
	return dir, nil
}

// Discard removes the prepared work directory without requiring the PR to be
// merged and without touching the PR or the local branches. Use it when a
// preparation can no longer be used, for example when the head moved before the
// merge, so its material does not linger inside the checkout. It applies the
// same provenance check as Merge and Cleanup: a state file that was moved or
// copied elsewhere names a different directory and removes nothing.
func Discard(statePath string) error {
	state, err := loadState(statePath)
	if err != nil {
		return err
	}
	return removeWorkDir(state, statePath)
}

func (t *Tool) cleanup(ctx context.Context, state State) (Report, error) {
	live, err := t.viewPR(ctx, state)
	if err != nil {
		return Report{}, err
	}
	if live.State != mergedState {
		return Report{}, fmt.Errorf("%w: state is %s; run cleanup again once it is merged", errPRNotMerged, live.State)
	}
	report := Report{MergeCommitOID: live.MergeCommit.OID, Merged: true}
	// A head force-pushed and merged after prepare means the local branch at
	// the prepared OID may hold commits the merge dropped, so touch nothing.
	if live.HeadRefOID != state.HeadRefOID {
		return report, fmt.Errorf("%w: merged %s, prepared %s; check the local branches yourself", errMergedHeadMoved, live.HeadRefOID, state.HeadRefOID)
	}
	if _, err := t.git(ctx, "fetch", "--prune", "origin"); err != nil {
		return report, fmt.Errorf("fetch origin: %w", err)
	}
	current, err := t.git(ctx, "branch", "--show-current")
	if err != nil {
		return report, fmt.Errorf("read current branch: %w", err)
	}
	if outputLine(current) != state.BaseRefName {
		elsewhere, err := t.checkedOutElsewhere(ctx, state.BaseRefName)
		if err != nil {
			return report, err
		}
		if elsewhere {
			report.Note = fmt.Sprintf("%s is checked out in another worktree; update it there and remove this worktree (or delete %s) yourself", state.BaseRefName, state.HeadRefName)
			return report, nil
		}
		if _, err := t.git(ctx, "switch", state.BaseRefName); err != nil {
			return report, fmt.Errorf("switch to %s: %w", state.BaseRefName, err)
		}
	}
	if _, err := t.git(ctx, "merge", "--ff-only", "origin/"+state.BaseRefName); err != nil {
		return report, fmt.Errorf("fast-forward %s: %w", state.BaseRefName, err)
	}
	report.BaseUpdated = true
	report.LocalDeleted, err = t.deleteLocalBranch(ctx, state)
	return report, err
}

// deleteLocalBranch deletes the local head branch only while it still points at
// the merged head, so commits made after prepare are never lost.
func (t *Tool) deleteLocalBranch(ctx context.Context, state State) (bool, error) {
	out, err := t.git(ctx, "for-each-ref", "--format=%(objectname)", "refs/heads/"+state.HeadRefName)
	if err != nil {
		return false, fmt.Errorf("read local branch %s: %w", state.HeadRefName, err)
	}
	local := outputLine(out)
	if local == "" {
		return false, nil
	}
	if local != state.HeadRefOID {
		return false, fmt.Errorf("%w: %s is at %s, merged %s; delete it yourself if that is intended", errLocalBranchMoved, state.HeadRefName, local, state.HeadRefOID)
	}
	if _, err := t.git(ctx, "branch", "-D", state.HeadRefName); err != nil {
		return false, fmt.Errorf("delete local branch %s: %w", state.HeadRefName, err)
	}
	return true, nil
}

// checkedOutElsewhere reports whether a worktree has branch checked out. The
// caller asks only when this worktree is on another branch.
func (t *Tool) checkedOutElsewhere(ctx context.Context, branch string) (bool, error) {
	out, err := t.git(ctx, "worktree", "list", "--porcelain")
	if err != nil {
		return false, fmt.Errorf("list worktrees: %w", err)
	}
	want := "branch refs/heads/" + branch
	for line := range strings.Lines(string(out)) {
		if strings.TrimSpace(line) == want {
			return true, nil
		}
	}
	return false, nil
}

type prView struct {
	State       string `json:"state"`
	BaseRefName string `json:"baseRefName"`
	HeadRefOID  string `json:"headRefOid"`
	MergeCommit struct {
		OID string `json:"oid"`
	} `json:"mergeCommit"`
}

func (t *Tool) viewPR(ctx context.Context, state State) (prView, error) {
	out, err := t.gh(ctx, "pr", "view", state.number(), "--json", "state,baseRefName,headRefOid,mergeCommit")
	if err != nil {
		return prView{}, fmt.Errorf("read PR: %w", err)
	}
	var view prView
	if err := json.Unmarshal(out, &view); err != nil {
		return prView{}, fmt.Errorf("parse PR: %w", err)
	}
	return view, nil
}

func loadState(path string) (State, error) {
	data, err := os.ReadFile(path) //nolint:gosec // an operator-supplied path
	if err != nil {
		return State{}, fmt.Errorf("read state: %w", err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, fmt.Errorf("%w: %w", errInvalidState, err)
	}
	if state.Number <= 0 || state.HeadRefName == "" || state.HeadRefOID == "" || state.BaseRefName == "" {
		return State{}, fmt.Errorf("%w: %s is not a state file written by prepare", errInvalidState, path)
	}
	return state, nil
}

func readSubject(path string) (string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // an operator-supplied path
	if err != nil {
		return "", fmt.Errorf("read subject file: %w", err)
	}
	subject := strings.TrimRight(string(data), "\n")
	if subject == "" || strings.ContainsAny(subject, "\r\n") {
		return "", errInvalidSubject
	}
	return subject, nil
}
