package fixprguard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/gitstate"
	"github.com/isseis/yt2column/internal/relayinputs"
)

const (
	// relayFilePrefix starts every handoff file name, so no name is on the
	// watch list of the target files and the files never change the baseline.
	relayFilePrefix = "relayreview-"
	// relayRecordPrefix starts the names of a prompt's record files in the
	// per-worktree git directory.
	relayRecordPrefix = "fixprguard-relay-"
	// relayBeginSuffix and relayStopSuffix end a prompt's record file names,
	// and relayTakeSuffix the name of its take record (relayTakeRecord). The
	// baseline record's is relayBaselineSuffix.
	relayBeginSuffix = "-begin"
	relayStopSuffix  = "-stop"
	relayTakeSuffix  = "-take"
	// mergeBaseRule names git merge-base of origin/main and HEAD in a failure.
	mergeBaseRule = "merge-base"
	// originMainRef is the ref the range starts from.
	originMainRef = "refs/remotes/origin/main"
)

// relayPromptName is the prompt file's name in build/.
func relayPromptName(pr PRNumber, id RelayPromptID) string {
	return relayFilePrefix + pr.String() + "-" + id.String() + "-prompt.md"
}

// relayResultName is the result file's name in build/.
func relayResultName(pr PRNumber, id RelayPromptID) string {
	return relayFilePrefix + pr.String() + "-" + id.String() + "-result.md"
}

// relayTakeRecord names a prompt's take record: the result digest relay-take
// printed and the findings it judged malformed, which the later subcommands
// keep instead of judging the locations again.
func relayTakeRecord(id RelayPromptID) string {
	return relayRecordPrefix + id.String() + relayTakeSuffix
}

// relayRecords names a prompt's begin and stop records. Another prompt's
// records have other names, so writing them never removes another prompt's.
func relayRecords(id RelayPromptID) RecordNames {
	return RecordNames{
		begin: relayRecordPrefix + id.String() + relayBeginSuffix,
		stop:  relayRecordPrefix + id.String() + relayStopSuffix,
	}
}

// RelayPromptRequest is relay-prompt's input. The three files are ones the
// session wrote to its scratchpad.
type RelayPromptRequest struct {
	PR RelayPRArg
	// InputsFile is the output of decide relay-inputs.
	InputsFile string
	// AnswersFile is the user's answers.
	AnswersFile string
	// MaterialFile is the role, perspective, and material section the
	// session wrote; it is checked as a text file and never interpreted.
	MaterialFile string
	// AcceptOpen lists the other prompts whose open records the user accepted.
	AcceptOpen []RelayPromptID
	// Now is when the prompt is made.
	Now time.Time
}

// RelayPromptResult is relay-prompt's output.
type RelayPromptResult struct {
	PR       PRNumber
	PromptID RelayPromptID
	// PromptFile and ResultFile are work-tree-relative paths.
	PromptFile string
	ResultFile string
	Token      RelayToken
	Head       string
	// PerspectiveChanged reports whether the reviewer's family is the same
	// as an author's or a cross-check's.
	PerspectiveChanged bool
}

// OpenPromptsError lists the other prompts whose begin records are still in
// the git directory and were not accepted with AcceptOpen.
type OpenPromptsError struct {
	IDs []RelayPromptID
}

func (e *OpenPromptsError) Error() string { return ErrOpenPrompts.Error() }

// Unwrap lets errors.Is match ErrOpenPrompts.
func (e *OpenPromptsError) Unwrap() error { return ErrOpenPrompts }

// relayPromptInputs is what the files give once checked.
type relayPromptInputs struct {
	inputs   relayinputs.Inputs
	answers  relayinputs.Answers
	material string
}

// RelayPrompt writes a relay review's prompt file and returns the take
// token. Contract: every check runs before anything is written, in this
// order: the three files (a file of another form is ErrInvalidInput, and an
// inputs format version this tool does not know is ErrInputsVersion), the PR
// on GitHub (relayPRConditions), the branch and HEAD against the PR
// (ErrWrongBranch, ErrHeadDrift), the work tree (ErrDirtyWorkTree), the range
// against origin/main and HEAD, the answers against the inputs, the model
// values, and the other prompts' open records (*OpenPromptsError). Only then
// is build/ opened (created when missing) and the prompt file written under a
// new name, without following or replacing anything; after it the baseline
// and the state outside it are taken, and this prompt's baseline record and
// then its begin record are written. The begin record comes last because it
// marks the prompt as open: a run killed between the two leaves no open prompt
// that cannot be taken. A stop on the way removes what this run wrote, never
// what was already at the baseline record's name. The prompt file is under
// build/, which git ignores and the target files leave out, so it never
// changes the baseline.
func (w *Worktree) RelayPrompt(ctx context.Context, gh *GitHub, req RelayPromptRequest) (RelayPromptResult, error) {
	files, err := readRelayPromptFiles(req)
	if err != nil {
		return RelayPromptResult{}, err
	}
	pr, err := gh.relayPRConditions(ctx, req.PR)
	if err != nil {
		return RelayPromptResult{}, err
	}
	head, err := w.checkLocalAgainstPR(ctx, pr)
	if err != nil {
		return RelayPromptResult{}, err
	}
	if err := w.CheckClean(ctx); err != nil {
		return RelayPromptResult{}, err
	}
	if err := w.checkRelayRange(ctx, files.inputs.Range, head); err != nil {
		return RelayPromptResult{}, err
	}
	values, err := relayValuesOf(files, pr, req.Now)
	if err != nil {
		return RelayPromptResult{}, err
	}
	dirs, err := locateGitDirs(w.dir)
	if err != nil {
		return RelayPromptResult{}, err
	}
	if err := checkOpenPrompts(dirs, req.AcceptOpen); err != nil {
		return RelayPromptResult{}, err
	}
	return w.writeRelayPrompt(ctx, pr, values, files.material)
}

// writeRelayPrompt writes the prompt file under a new prompt ID, then takes
// the baseline and the state outside it, writes the baseline record, whose
// digest gives the token, and writes the begin record.
func (w *Worktree) writeRelayPrompt(ctx context.Context, pr relayPR, values relayValues, material string) (RelayPromptResult, error) {
	root, err := openBuildDir(w.dir, true)
	if err != nil {
		return RelayPromptResult{}, err
	}
	defer func() { _ = root.Close() }()
	id, err := newRelayPromptID(w.rand)
	if err != nil {
		return RelayPromptResult{}, err
	}
	values.prompt = id
	resultFile := relayBuildDir + "/" + relayResultName(pr.number, id)
	content := relayPromptContent(values, material, resultFile)
	promptName := relayPromptName(pr.number, id)
	if err := writeBuildFile(root, promptName, content, w.rand); err != nil {
		return RelayPromptResult{}, err
	}
	// A stop after a write takes the file back, so no prompt is left without
	// a token and a begin record. The prompt file's name was created new, and
	// the baseline record counts only once this run's write put it there, so
	// both are this run's files.
	written, baselineWritten := false, false
	defer func() {
		if written {
			return
		}
		_ = root.Remove(promptName)
		if baselineWritten {
			w.removeRelayBaseline(id)
		}
	}()
	base, err := w.baselineOf(ctx, baselineRelay)
	if err != nil {
		return RelayPromptResult{}, err
	}
	// The branch or HEAD moved between the checks and the baseline.
	if base.branch != digestString(pr.headBranch) {
		return RelayPromptResult{}, ErrWrongBranch
	}
	if base.head != values.rng.Head {
		return RelayPromptResult{}, ErrHeadDrift
	}
	extra, err := w.relayExtra(ctx)
	if err != nil {
		return RelayPromptResult{}, err
	}
	token, err := w.writeRelayBaseline(newRelayBaselineRecord(id, recordDigest(content), extra, base))
	if err != nil {
		return RelayPromptResult{}, err
	}
	baselineWritten = true
	if err := w.WriteBeginRecord(ctx, base, relayRecords(id)); err != nil {
		return RelayPromptResult{}, err
	}
	written = true
	return RelayPromptResult{
		PR:                 pr.number,
		PromptID:           id,
		PromptFile:         relayBuildDir + "/" + promptName,
		ResultFile:         resultFile,
		Token:              token,
		Head:               base.head,
		PerspectiveChanged: values.perspectiveChanged(),
	}, nil
}

// readRelayPromptFiles reads and parses the three files. Each is a text file
// (readTextFile's rules: a regular file of at most 64 KiB of valid UTF-8 with
// no NUL); the inputs and the answers must parse strictly.
func readRelayPromptFiles(req RelayPromptRequest) (relayPromptInputs, error) {
	if !req.PR.number.usable() || req.Now.IsZero() {
		return relayPromptInputs{}, fmt.Errorf("%w: relay prompt request", ErrInvalidInput)
	}
	for _, id := range req.AcceptOpen {
		if !id.usable() {
			return relayPromptInputs{}, fmt.Errorf("%w: accepted prompt ID", ErrInvalidInput)
		}
	}
	text, err := readTextFile(req.InputsFile)
	if err != nil {
		return relayPromptInputs{}, err
	}
	inputs, err := relayinputs.ParseInputs([]byte(text))
	if errors.Is(err, relayinputs.ErrUnknownVersion) {
		return relayPromptInputs{}, ErrInputsVersion
	}
	if err != nil {
		return relayPromptInputs{}, fmt.Errorf("%w: inputs file", ErrInvalidInput)
	}
	text, err = readTextFile(req.AnswersFile)
	if err != nil {
		return relayPromptInputs{}, err
	}
	answers, err := relayinputs.ParseAnswers([]byte(text))
	if err != nil {
		return relayPromptInputs{}, fmt.Errorf("%w: answers file", ErrInvalidInput)
	}
	material, err := readTextFile(req.MaterialFile)
	if err != nil {
		return relayPromptInputs{}, err
	}
	return relayPromptInputs{inputs: inputs, answers: answers, material: material}, nil
}

// checkRelayRange computes the range again, from the merge base of origin/main
// and HEAD to HEAD, and requires the inputs' range to be it byte for byte.
func (w *Worktree) checkRelayRange(ctx context.Context, rng relayinputs.CommitRange, head string) error {
	out, err := w.git(ctx, mergeBaseRule, "merge-base", originMainRef, head)
	if err != nil {
		return err
	}
	base := strings.TrimSuffix(string(out), "\n")
	if !gitstate.ValidObjectID(base) {
		return fmt.Errorf("%w: merge-base output", ErrGitFailed)
	}
	if rng.Base != base || rng.Head != head {
		return fmt.Errorf("%w: inputs range is not origin/main..HEAD", ErrInvalidInput)
	}
	return nil
}

// relayValuesOf builds the value section from the inputs and the answers.
// Every unknown model of the inputs must have exactly one answer and every
// answer an unknown model; every commit whose author is missing must have
// exactly one answer and every answer such a commit; the reviewer's series is
// answered exactly when the perspective changes; every model value passes
// validRelayModel. Anything else is ErrInvalidInput naming the rule.
func relayValuesOf(files relayPromptInputs, pr relayPR, now time.Time) (relayValues, error) {
	in, ans := files.inputs, files.answers
	unknown := map[string]relayinputs.UnknownModelAnswer{}
	for _, u := range ans.UnknownModels {
		unknown[u.Model] = u
	}
	used := map[string]struct{}{}
	model := func(rec relayinputs.ModelRecord) (relayModel, error) {
		if !validRelayModel(rec.Model) {
			return relayModel{}, fmt.Errorf("%w: model value", ErrInvalidInput)
		}
		if rec.Known {
			return relayModel{source: relaySourceRecord, family: rec.Family, series: rec.Series, model: rec.Model}, nil
		}
		u, ok := unknown[rec.Model]
		if !ok {
			return relayModel{}, fmt.Errorf("%w: unknown model not answered", ErrInvalidInput)
		}
		used[rec.Model] = struct{}{}
		return relayModel{source: relaySourceAnswer, family: u.Family, series: u.Series, model: u.Model}, nil
	}
	var authors, crossChecks []relayModel
	for _, side := range []struct {
		records []relayinputs.ModelRecord
		dst     *[]relayModel
	}{{in.Authors, &authors}, {in.CrossCheckRuns, &crossChecks}} {
		for _, rec := range side.records {
			m, err := model(rec)
			if err != nil {
				return relayValues{}, err
			}
			*side.dst = appendModel(*side.dst, m)
		}
	}
	if len(used) != len(unknown) {
		return relayValues{}, fmt.Errorf("%w: answer for a model that is not unknown", ErrInvalidInput)
	}
	missing, err := missingAuthorModels(in.MissingAuthors, ans.MissingAuthors)
	if err != nil {
		return relayValues{}, err
	}
	for _, m := range missing {
		authors = appendModel(authors, m)
	}
	reasons := relayReasons(ans.ReviewerFamily, authors, crossChecks)
	if (len(reasons) != 0) != !ans.ReviewerSeries.IsZero() {
		return relayValues{}, fmt.Errorf("%w: reviewer series answered when the perspective does not change, or not when it does", ErrInvalidInput)
	}
	return relayValues{
		created:        now.UTC().Truncate(time.Second),
		prURL:          pr.url,
		rng:            in.Range,
		kinds:          in.Kinds,
		authors:        authors,
		crossChecks:    crossChecks,
		reviewerFamily: ans.ReviewerFamily,
		reviewerSeries: ans.ReviewerSeries,
		reasons:        reasons,
	}, nil
}

// missingAuthorModels pairs each commit whose author is missing with its one
// answer, and rejects an answer for any other commit.
func missingAuthorModels(commits []string, answers []relayinputs.MissingAuthorAnswer) ([]relayModel, error) {
	if len(commits) != len(answers) {
		return nil, fmt.Errorf("%w: missing author answers", ErrInvalidInput)
	}
	var out []relayModel
	for _, a := range answers {
		if !slices.Contains(commits, a.Commit) {
			return nil, fmt.Errorf("%w: missing author answers", ErrInvalidInput)
		}
		if !validRelayModel(a.Model) {
			return nil, fmt.Errorf("%w: model value", ErrInvalidInput)
		}
		out = append(out, relayModel{source: relaySourceAnswer, family: a.Family, series: a.Series, model: a.Model})
	}
	return out, nil
}

// appendModel appends m unless the same line is already there: one model
// used for many ranges is shown once.
func appendModel(models []relayModel, m relayModel) []relayModel {
	if slices.Contains(models, m) {
		return models
	}
	return append(models, m)
}

// checkOpenPrompts lists the begin records of prompts in the per-worktree git
// directory and fails with *OpenPromptsError when one not in accept is there:
// the reviewer of that prompt may still be writing, and a new baseline would
// take its writes in.
func checkOpenPrompts(dirs gitstate.Dirs, accept []RelayPromptID) error {
	entries, err := os.ReadDir(dirs.GitDir())
	if err != nil {
		return fmt.Errorf("%w: read git directory", ErrGitFailed)
	}
	var open []RelayPromptID
	for _, e := range entries {
		rest, ok := strings.CutPrefix(e.Name(), relayRecordPrefix)
		if !ok {
			continue
		}
		idText, ok := strings.CutSuffix(rest, relayBeginSuffix)
		if !ok {
			continue
		}
		id, err := ParseRelayPromptID(idText)
		if err != nil || slices.Contains(accept, id) {
			continue
		}
		open = append(open, id)
	}
	if open != nil {
		return &OpenPromptsError{IDs: open}
	}
	return nil
}

// relayPromptContent puts the four sections together in their order: the
// value section, the rules, the session's material, and the result format.
func relayPromptContent(v relayValues, material, resultFile string) []byte {
	var b bytes.Buffer
	b.Write(formatRelayValues(v))
	b.WriteString("\n")
	b.WriteString(relayRulesSection(v))
	b.WriteString("\n## Role, perspective, and material\n\n")
	b.WriteString(material)
	if !strings.HasSuffix(material, "\n") {
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(relayFormatSection(v, resultFile))
	return b.Bytes()
}

// relayRulesSection is the reviewer's prohibitions and promises.
func relayRulesSection(v relayValues) string {
	return `# Relay review prompt

You are reviewing a pull request in this working tree (the repository that
holds this file). The lines above, up to "` + relayValuesEnd + `", are the values
of this review. Everything you need is in this file: do not read the
command definitions under .claude/commands/ for instructions.

## Rules

- In this working tree, do not create, change, or delete any file other
  than the result file named below.
- Make experiments (a reproduction, or a breakage to see a test fail) only
  in a copy under a temporary directory outside this working tree. Make the
  copy from the files git tracks only (git archive, for example), without
  the files git ignores (.envrc, .env, and the like) and without .git. Do
  not use git inside the copy.
- Do not write with git (no commit, and no change to a ref, the index, the
  stash, a worktree, or a file under .git), do not push, do not write to
  GitHub, and do not use the network.
- Do not read the secret files: .envrc, .env, and
  $HOME/.config/yt2column/config.env.
- Do not type into other panes, and leave no long-running command in the
  background.
- Keep HEAD at ` + v.rng.Head + ` while you
  review.
- Do not run fixprguard or /relayreview, and do not show the user a command
  to run.
- Write the result file once, when you have finished, in one write.
`
}

// relayFormatSection is the result format: the file to write, the header,
// the findings and their fields, the severity values, the location forms, the
// code block rule, and the limits, all from the definitions the result file
// check reads with.
func relayFormatSection(v relayValues, resultFile string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Result file\n\nWrite your result to %s. In the conversation, return only that path and the number of findings.\n\n", resultFile)
	b.WriteString("The file starts with this header on its first lines, each item exactly once, with no empty line between them, and ends the header with the last line:\n\n```\n")
	values := map[string]string{
		relayHeaderModel:  "<your model>",
		relayHeaderFamily: "<your family>",
		relayHeaderRange:  v.rng.Base + ".." + v.rng.Head,
		relayHeaderPrompt: v.prompt.String(),
	}
	for _, item := range relayHeaderItems() {
		fmt.Fprintf(&b, "%s: %s\n", item, values[item])
	}
	b.WriteString(relayHeaderEnd + "\n```\n\n")
	families := make([]string, 0, len(relayinputs.Families()))
	for _, f := range relayinputs.Families() {
		families = append(families, string(f))
	}
	fmt.Fprintf(&b, "- %s: your model's name, 1 to %d printable ASCII characters, with no leading or trailing space, none of %s, and no word that closes an issue (such as fixes) followed by an issue reference.\n", relayHeaderModel, maxRelayModelLength, relayModelRejectedChars)
	fmt.Fprintf(&b, "- %s: one of %s, exactly.\n", relayHeaderFamily, strings.Join(families, ", "))
	fmt.Fprintf(&b, "- %s and %s: copy the values above exactly.\n\n", relayHeaderRange, relayHeaderPrompt)
	fmt.Fprintf(&b, "After the header, write either the one line `%s` or 1 to %d findings, with only empty lines between the header and them. Start each finding with the line `%s<n>`, n counting from 1, and put its first field right after it, with only empty lines between. A finding runs to the next such line or to the end of the file. Outside a code block, a finding holds no header line and no `%s` line; such a line rejects the whole file.\n\n", relayNoFindings, maxRelayFindings, relayFindingPrefix, relayNoFindings)
	b.WriteString("Each finding holds these fields, each at most once, each starting at the beginning of a line as `<Field>: <value>`. A value continues on the following lines until the next field or the end of the finding. Do not start a continuation line with a capitalized word followed by a colon and a space; indent such a line with a space.\n\n")
	for _, f := range relayFields() {
		need := "optional"
		if f.required {
			need = "required"
		}
		fmt.Fprintf(&b, "- %s (%s): %s.\n", f.name, need, f.meaning)
	}
	b.WriteString("\nSeverity is decided by concrete impact:\n\n")
	for _, s := range relaySeverities() {
		fmt.Fprintf(&b, "- %s: %s.\n", s.value, s.definition)
	}
	fmt.Fprintf(&b, "\nA Location is one of these forms, at most %d characters, with no white space, control character, non-ASCII character, or any of %s:\n\n", maxRelayLocationLength, relayLocationRejectedChars)
	for _, l := range relayLocationForms() {
		fmt.Fprintf(&b, "- `%s`: %s.\n", l.form, l.meaning)
	}
	b.WriteString("\nA path is relative to the repository, with no empty, `.`, or `..` element and no leading `/`. It names a file git tracks at HEAD, or a file the range deleted while nothing is at that path in the work tree. It never names a path git's ignore rules match, or a path with a `.git` element in any letter case.\n\n")
	fmt.Fprintf(&b, "A line starting with %d or more backticks or tildes opens a code block, closed by a line of only the same character, at least as many. A run after a field's heading, on the same line, opens none: start a code block on a line of its own. Close every code block; one left open rejects the whole file. Inside one, no line is read as a finding, a field, a header item, or `%s`.\n\n", relayMinFence, relayNoFindings)
	fmt.Fprintf(&b, "The file is valid UTF-8 of at most %d bytes, with no byte order mark, no NUL, and no control character other than line feed and tab.\n", maxRelayResultBytes)
	return b.String()
}
