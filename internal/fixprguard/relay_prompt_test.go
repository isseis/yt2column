//go:build test

package fixprguard

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	cmdrunnertestutil "github.com/isseis/yt2column/internal/cmdrunner/testutil"
	"github.com/isseis/yt2column/internal/relayinputs"
)

// relayTestNow is the time the tests make their prompts at.
var relayTestNow = time.Date(2026, 12, 7, 8, 9, 10, 0, time.UTC)

// relayRepo is a test repository set up for a relay review: build/ is
// ignored, origin/main is the first commit, and the branch has one more
// commit, pushed.
type relayRepo struct {
	*testRepo
	base string
	head string
}

func newRelayRepo(t *testing.T) relayRepo {
	t.Helper()
	r := newTestRepo(t)
	base := r.Head()
	r.Git("update-ref", originMainRef, base)
	r.Write(".gitignore", "build/\n")
	r.CommitAll("ignore build")
	r.Git("push", "-q", testRemote, testBranch)
	return relayRepo{testRepo: r, base: base, head: r.Head()}
}

func mustSeries(t *testing.T, s string) relayinputs.Series {
	t.Helper()
	series, err := relayinputs.ParseSeries(s)
	if err != nil {
		t.Fatal(err)
	}
	return series
}

// relayTestInputs is the inputs of r with one known author and one known
// cross-check, both Anthropic.
func relayTestInputs(t *testing.T, r relayRepo) relayinputs.Inputs {
	t.Helper()
	short := relayinputs.ShortRange{Start: r.base[:12], End: r.head[:12]}
	return relayinputs.Inputs{
		Range: relayinputs.CommitRange{Base: r.base, Head: r.head},
		Kinds: []relayinputs.PRKind{relayinputs.PRKindCode},
		Authors: []relayinputs.ModelRecord{
			{Model: "claude-opus-5-5", Known: true, Family: relayinputs.FamilyAnthropic, Series: mustSeries(t, "opus"), Range: short},
		},
		CrossCheckRuns: []relayinputs.ModelRecord{
			{Model: "claude-fable-5-2", Known: true, Family: relayinputs.FamilyAnthropic, Series: mustSeries(t, "fable"), Range: short},
		},
	}
}

// relayFiles writes the three files of a request to a scratch directory.
type relayFiles struct {
	inputs   []byte
	answers  []byte
	material []byte
}

func formatRelayFiles(t *testing.T, in relayinputs.Inputs, ans relayinputs.Answers) relayFiles {
	t.Helper()
	inputs, err := relayinputs.FormatInputs(in)
	if err != nil {
		t.Fatalf("FormatInputs: %v", err)
	}
	answers, err := relayinputs.FormatAnswers(ans)
	if err != nil {
		t.Fatalf("FormatAnswers: %v", err)
	}
	return relayFiles{inputs: inputs, answers: answers, material: []byte("Review the code for trust boundaries.\n")}
}

func (f relayFiles) request(t *testing.T) RelayPromptRequest {
	t.Helper()
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	arg, err := ParseRelayPRArg(testPR)
	if err != nil {
		t.Fatal(err)
	}
	return RelayPromptRequest{
		PR:           arg,
		InputsFile:   write("inputs", f.inputs),
		AnswersFile:  write("answers", f.answers),
		MaterialFile: write("material", f.material),
		Now:          relayTestNow,
	}
}

// relayPRJSON is gh pr view's answer for the relay fields.
func relayPRJSON(state, base, branch, head string, cross bool) string {
	return fmt.Sprintf(`{"state":%q,"baseRefName":%q,"headRefName":%q,"headRefOid":%q,"isCrossRepository":%t,"headRepository":{"id":"R"}}`,
		state, base, branch, head, cross)
}

// relayGitHub fakes gh for the PR conditions: the repository, then the PR.
func relayGitHub(t *testing.T, prJSON string) *GitHub {
	t.Helper()
	fake := cmdrunnertestutil.New(t, repoStep(), prViewStep(relayPRFields, prJSON, nil))
	g, err := NewGitHubWithoutReviewer(fake)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func openPRJSON(r relayRepo) string { return relayPRJSON("OPEN", "main", testBranch, r.head, false) }

// relayWritten lists what a relay prompt left: build/'s entries and the
// relay records in the git directory.
func relayWritten(t *testing.T, r relayRepo) (build, records []string) {
	t.Helper()
	// Only a missing build/ means nothing was written; any other read
	// failure (such as build being a file) must not pass as an empty list.
	entries, err := os.ReadDir(filepath.Join(r.Dir, relayBuildDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("read %s: %v", relayBuildDir, err)
	}
	for _, e := range entries {
		build = append(build, e.Name())
	}
	entries, err = os.ReadDir(filepath.Join(r.Dir, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), relayRecordPrefix) {
			records = append(records, e.Name())
		}
	}
	return build, records
}

func TestRelayPromptWrites(t *testing.T) {
	t.Parallel()
	r := newRelayRepo(t)
	files := formatRelayFiles(t, relayTestInputs(t, r), relayinputs.Answers{ReviewerFamily: relayinputs.FamilyGemini})
	w, _ := newTestWorktree(t, r.Dir, r.Home)
	res, err := w.RelayPrompt(t.Context(), relayGitHub(t, openPRJSON(r)), files.request(t))
	if err != nil {
		t.Fatalf("RelayPrompt: %v", err)
	}
	if res.PerspectiveChanged || res.Head != r.head {
		t.Errorf("result = %+v", res)
	}
	wantPrompt := "build/relayreview-42-" + res.PromptID.String() + "-prompt.md"
	if res.PromptFile != wantPrompt || res.ResultFile != strings.TrimSuffix(wantPrompt, "prompt.md")+"result.md" {
		t.Errorf("files = %q, %q", res.PromptFile, res.ResultFile)
	}
	content := readTestFile(t, filepath.Join(r.Dir, res.PromptFile))
	values, err := parseRelayValues([]byte(content))
	if err != nil {
		t.Fatalf("parseRelayValues: %v", err)
	}
	if values.prompt != res.PromptID || values.rng.Head != r.head || values.prURL != "https://github.com/isseis/yt2column/pull/42" ||
		!values.created.Equal(relayTestNow) || len(values.authors) != 1 || len(values.crossChecks) != 1 {
		t.Errorf("values = %+v", values)
	}
	// The token names the prompt and the baseline record that was written.
	baseline := checkBaselineRecord(t, w, filepath.Join(r.Dir, ".git"), res, content)
	// The sections come in their order after the value section.
	order := []string{relayValuesEnd + "\n", "## Rules", "## Role, perspective, and material", "Review the code for trust boundaries.", "## Result file"}
	last := -1
	for _, s := range order {
		i := strings.Index(content, s)
		if i <= last {
			t.Errorf("%q is at %d, not after %d", s, i, last)
		}
		last = i
	}
	build, records := relayWritten(t, r)
	if want := []string{relayBaselineName(res.PromptID), relayRecords(res.PromptID).begin}; !slices.Equal(records, want) {
		t.Errorf("records = %v, want %v", records, want)
	}
	if want := []string{filepath.Base(res.PromptFile)}; !slices.Equal(build, want) {
		t.Errorf("build/ = %v, want only the prompt file %v", build, want)
	}
	// The prompt file and the records did not change the git state recorded.
	if err := w.CheckState(t.Context(), baseline, relayRecords(res.PromptID)); err != nil {
		t.Errorf("CheckState after the prompt = %v", err)
	}
}

// checkBaselineRecord checks the baseline record of res in gitDir against the
// prompt file's content, the git state w reads now, and res's token, whose
// digest it computes here from the file: the product's own digest function
// serves the writer and the reader alike, so reading back with it would not
// show a wrong digest. It returns the record's baseline.
func checkBaselineRecord(t *testing.T, w *Worktree, gitDir string, res RelayPromptResult, promptContent string) Baseline {
	t.Helper()
	name := filepath.Join(gitDir, "fixprguard-relay-"+res.PromptID.String()+"-baseline")
	info, err := os.Lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != 0o600 {
		t.Errorf("the baseline record's mode = %v, want a regular file of 0600", info.Mode())
	}
	base, err := w.baselineOf(t.Context(), baselineRelay)
	if err != nil {
		t.Fatal(err)
	}
	extra, err := w.relayExtra(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	record := readTestFile(t, name)
	promptSum := sha256.Sum256([]byte(promptContent))
	if want := strings.Join([]string{hex.EncodeToString(promptSum[:]), extra.replace, extra.ops, base.String()}, ".") + "\n"; record != want {
		t.Errorf("the baseline record = %q, want %q", record, want)
	}
	recordSum := sha256.Sum256([]byte(record))
	token, err := ParseRelayToken(res.Token.String())
	if err != nil || token != res.Token || token.PromptID() != res.PromptID ||
		!strings.HasSuffix(token.String(), "."+base64.RawURLEncoding.EncodeToString(recordSum[:16])) {
		t.Errorf("token = %q, %v", res.Token.String(), err)
	}
	return base
}

// TestRelayPromptWritesInLinkedWorktree: a linked worktree's baseline record
// is in its own git directory, not in the shared one.
func TestRelayPromptWritesInLinkedWorktree(t *testing.T) {
	t.Parallel()
	r := newRelayRepo(t)
	dir := filepath.Join(t.TempDir(), "linked")
	r.AddWorktree(dir, "linked-branch")
	files := formatRelayFiles(t, relayTestInputs(t, r), relayinputs.Answers{ReviewerFamily: relayinputs.FamilyGemini})
	w, _ := newTestWorktree(t, dir, r.Home)
	res, err := w.RelayPrompt(t.Context(), relayGitHub(t, relayPRJSON("OPEN", "main", "linked-branch", r.head, false)), files.request(t))
	if err != nil {
		t.Fatalf("RelayPrompt: %v", err)
	}
	checkBaselineRecord(t, w, filepath.Join(r.Dir, ".git", "worktrees", "linked"), res, readTestFile(t, filepath.Join(dir, res.PromptFile)))
	if _, records := relayWritten(t, r); records != nil {
		t.Errorf("records in the shared git directory: %v", records)
	}
}

// TestRelayPromptConditions: each condition stops the prompt before anything
// is written.
func TestRelayPromptConditions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		pr    func(r relayRepo) string
		setup func(t *testing.T, r relayRepo)
		want  error
	}{
		{"pr_closed", func(r relayRepo) string { return relayPRJSON("CLOSED", "main", testBranch, r.head, false) }, nil, ErrPRClosed},
		{"pr_merged", func(r relayRepo) string { return relayPRJSON("MERGED", "main", testBranch, r.head, false) }, nil, ErrPRClosed},
		{"base_not_main", func(r relayRepo) string { return relayPRJSON("OPEN", "develop", testBranch, r.head, false) }, nil, ErrBaseNotMain},
		{"cross_repository", func(r relayRepo) string { return relayPRJSON("OPEN", "main", testBranch, r.head, true) }, nil, ErrCrossRepository},
		{"wrong_branch", func(r relayRepo) string { return relayPRJSON("OPEN", "main", "other", r.head, false) }, nil, ErrWrongBranch},
		{"head_drift", func(r relayRepo) string { return relayPRJSON("OPEN", "main", testBranch, r.base, false) }, nil, ErrHeadDrift},
		{"dirty_work_tree", openPRJSON, func(t *testing.T, r relayRepo) {
			writeFile(t, filepath.Join(r.Dir, "untracked.txt"), "x\n")
		}, ErrDirtyWorkTree},
		{"range_not_origin_main", openPRJSON, func(_ *testing.T, r relayRepo) {
			r.Git("update-ref", originMainRef, r.head)
		}, ErrInvalidInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRelayRepo(t)
			files := formatRelayFiles(t, relayTestInputs(t, r), relayinputs.Answers{ReviewerFamily: relayinputs.FamilyGemini})
			req := files.request(t)
			if tc.setup != nil {
				tc.setup(t, r)
			}
			w, _ := newTestWorktree(t, r.Dir, r.Home)
			_, err := w.RelayPrompt(t.Context(), relayGitHub(t, tc.pr(r)), req)
			if !errors.Is(err, tc.want) {
				t.Fatalf("RelayPrompt = %v, want %v", err, tc.want)
			}
			if build, records := relayWritten(t, r); build != nil || records != nil {
				t.Errorf("wrote %v and %v before stopping", build, records)
			}
		})
	}
}

// TestRelayPromptInputs: the files are read before GitHub, the answers and
// model values are checked before anything is written, and a failure writes
// nothing.
func TestRelayPromptInputs(t *testing.T) {
	t.Parallel()
	gemini := relayinputs.Answers{ReviewerFamily: relayinputs.FamilyGemini}
	unknownModel := func(t *testing.T, r relayRepo) relayinputs.Inputs {
		in := relayTestInputs(t, r)
		in.Authors[0] = relayinputs.ModelRecord{Model: "mystery-1", Range: in.Authors[0].Range}
		return in
	}
	for _, tc := range []struct {
		name  string
		files func(t *testing.T, r relayRepo) relayFiles
		want  error
		// gh is false when the run stops before gh is called.
		gh bool
	}{
		{"inputs_version", func(t *testing.T, r relayRepo) relayFiles {
			f := formatRelayFiles(t, relayTestInputs(t, r), gemini)
			f.inputs = bytes.Replace(f.inputs, []byte(relayinputs.OutputHeader), []byte("OK v9"), 1)
			return f
		}, ErrInputsVersion, false},
		{"inputs_malformed", func(t *testing.T, r relayRepo) relayFiles {
			f := formatRelayFiles(t, relayTestInputs(t, r), gemini)
			f.inputs = append(f.inputs, "surprise line\n"...)
			return f
		}, ErrInvalidInput, false},
		{"material_too_large", func(t *testing.T, r relayRepo) relayFiles {
			f := formatRelayFiles(t, relayTestInputs(t, r), gemini)
			f.material = bytes.Repeat([]byte("a"), maxTextFileBytes+1)
			return f
		}, ErrInvalidInput, false},
		{"material_nul", func(t *testing.T, r relayRepo) relayFiles {
			f := formatRelayFiles(t, relayTestInputs(t, r), gemini)
			f.material = []byte("a\x00b\n")
			return f
		}, ErrInvalidInput, false},
		{"material_not_utf8", func(t *testing.T, r relayRepo) relayFiles {
			f := formatRelayFiles(t, relayTestInputs(t, r), gemini)
			f.material = []byte("a\xffb\n")
			return f
		}, ErrInvalidInput, false},
		{"unknown_model_not_answered", func(t *testing.T, r relayRepo) relayFiles {
			return formatRelayFiles(t, unknownModel(t, r), gemini)
		}, ErrInvalidInput, true},
		{"answer_for_a_known_model", func(t *testing.T, r relayRepo) relayFiles {
			ans := gemini
			ans.UnknownModels = []relayinputs.UnknownModelAnswer{{Model: "claude-opus-5-5", Family: relayinputs.FamilyAnthropic, Series: mustSeries(t, "opus")}}
			return formatRelayFiles(t, relayTestInputs(t, r), ans)
		}, ErrInvalidInput, true},
		{"missing_author_not_answered", func(t *testing.T, r relayRepo) relayFiles {
			in := relayTestInputs(t, r)
			in.MissingAuthors = []string{r.head}
			return formatRelayFiles(t, in, gemini)
		}, ErrInvalidInput, true},
		{"answer_for_another_commit", func(t *testing.T, r relayRepo) relayFiles {
			in := relayTestInputs(t, r)
			in.MissingAuthors = []string{r.head}
			ans := gemini
			ans.MissingAuthors = []relayinputs.MissingAuthorAnswer{{Commit: r.base, Model: "m", Family: relayinputs.FamilyOpenAI, Series: mustSeries(t, "gpt")}}
			return formatRelayFiles(t, in, ans)
		}, ErrInvalidInput, true},
		{"series_without_change", func(t *testing.T, r relayRepo) relayFiles {
			ans := gemini
			ans.ReviewerSeries = mustSeries(t, "pro")
			return formatRelayFiles(t, relayTestInputs(t, r), ans)
		}, ErrInvalidInput, true},
		{"no_series_with_change", func(t *testing.T, r relayRepo) relayFiles {
			return formatRelayFiles(t, relayTestInputs(t, r), relayinputs.Answers{ReviewerFamily: relayinputs.FamilyAnthropic})
		}, ErrInvalidInput, true},
		{"answered_model_value", func(t *testing.T, r relayRepo) relayFiles {
			ans := gemini
			ans.UnknownModels = []relayinputs.UnknownModelAnswer{{Model: "mystery-1", Family: relayinputs.FamilyOther, Series: mustSeries(t, "x")}}
			ans.MissingAuthors = []relayinputs.MissingAuthorAnswer{{Commit: r.head, Model: "fixes https://github.com/o/r/issues/1", Family: relayinputs.FamilyOther, Series: mustSeries(t, "x")}}
			in := unknownModel(t, r)
			in.MissingAuthors = []string{r.head}
			return formatRelayFiles(t, in, ans)
		}, ErrInvalidInput, true},
		{"recorded_model_value", func(t *testing.T, r relayRepo) relayFiles {
			in := relayTestInputs(t, r)
			in.Authors[0].Model = "model#1"
			return formatRelayFiles(t, in, gemini)
		}, ErrInvalidInput, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRelayRepo(t)
			req := tc.files(t, r).request(t)
			var steps []cmdrunnertestutil.Step
			if tc.gh {
				steps = []cmdrunnertestutil.Step{repoStep(), prViewStep(relayPRFields, openPRJSON(r), nil)}
			}
			fake := cmdrunnertestutil.New(t, steps...)
			g, err := NewGitHubWithoutReviewer(fake)
			if err != nil {
				t.Fatal(err)
			}
			w, _ := newTestWorktree(t, r.Dir, r.Home)
			if _, err := w.RelayPrompt(t.Context(), g, req); !errors.Is(err, tc.want) {
				t.Fatalf("RelayPrompt = %v, want %v", err, tc.want)
			}
			if build, records := relayWritten(t, r); build != nil || records != nil {
				t.Errorf("wrote %v and %v before stopping", build, records)
			}
		})
	}
}

// TestRelayPromptAnswered: the answers fill the unknown model and the missing
// author, marked as answers, and a reviewer family the same as the author's
// changes the perspective.
func TestRelayPromptAnswered(t *testing.T) {
	t.Parallel()
	r := newRelayRepo(t)
	in := relayTestInputs(t, r)
	in.Authors = append(in.Authors, relayinputs.ModelRecord{Model: "mystery-1", Range: in.Authors[0].Range})
	in.MissingAuthors = []string{r.head}
	ans := relayinputs.Answers{
		UnknownModels:  []relayinputs.UnknownModelAnswer{{Model: "mystery-1", Family: relayinputs.FamilyOpenAI, Series: mustSeries(t, "gpt")}},
		MissingAuthors: []relayinputs.MissingAuthorAnswer{{Commit: r.head, Model: "Big Pickle", Family: relayinputs.FamilyOther, Series: mustSeries(t, "pickle")}},
		ReviewerFamily: relayinputs.FamilyOpenAI,
		ReviewerSeries: mustSeries(t, "gpt"),
	}
	w, _ := newTestWorktree(t, r.Dir, r.Home)
	res, err := w.RelayPrompt(t.Context(), relayGitHub(t, openPRJSON(r)), formatRelayFiles(t, in, ans).request(t))
	if err != nil {
		t.Fatalf("RelayPrompt: %v", err)
	}
	values, err := parseRelayValues([]byte(readTestFile(t, filepath.Join(r.Dir, res.PromptFile))))
	if err != nil {
		t.Fatal(err)
	}
	want := []relayModel{
		{relaySourceRecord, relayinputs.FamilyAnthropic, mustSeries(t, "opus"), "claude-opus-5-5"},
		{relaySourceAnswer, relayinputs.FamilyOpenAI, mustSeries(t, "gpt"), "mystery-1"},
		{relaySourceAnswer, relayinputs.FamilyOther, mustSeries(t, "pickle"), "Big Pickle"},
	}
	if !slices.Equal(values.authors, want) {
		t.Errorf("authors = %+v", values.authors)
	}
	if !res.PerspectiveChanged || !slices.Equal(values.reasons, []relayReason{relayReasonAuthor}) || values.reviewerSeries.String() != "gpt" {
		t.Errorf("perspective = %v, %v, %q", res.PerspectiveChanged, values.reasons, values.reviewerSeries)
	}
}

// TestRelayPromptOpenWindow: another prompt's open record stops a new prompt
// until it is accepted, and a new prompt's records leave the other's alone.
func TestRelayPromptOpenWindow(t *testing.T) {
	t.Parallel()
	r := newRelayRepo(t)
	files := formatRelayFiles(t, relayTestInputs(t, r), relayinputs.Answers{ReviewerFamily: relayinputs.FamilyGemini})
	w, _ := newTestWorktree(t, r.Dir, r.Home)
	first, err := w.RelayPrompt(t.Context(), relayGitHub(t, openPRJSON(r)), files.request(t))
	if err != nil {
		t.Fatalf("first RelayPrompt: %v", err)
	}
	firstRecords := []string{relayBaselineName(first.PromptID), relayRecords(first.PromptID).begin}
	readFirst := func() (contents []string) {
		for _, name := range firstRecords {
			contents = append(contents, readTestFile(t, filepath.Join(r.Dir, ".git", name)))
		}
		return contents
	}
	before := readFirst()

	_, err = w.RelayPrompt(t.Context(), relayGitHub(t, openPRJSON(r)), files.request(t))
	open, ok := errors.AsType[*OpenPromptsError](err)
	if !ok || !slices.Equal(open.IDs, []RelayPromptID{first.PromptID}) {
		t.Fatalf("second RelayPrompt = %v, want the first prompt listed", err)
	}
	req := files.request(t)
	req.AcceptOpen = []RelayPromptID{first.PromptID}
	second, err := w.RelayPrompt(t.Context(), relayGitHub(t, openPRJSON(r)), req)
	if err != nil {
		t.Fatalf("accepted RelayPrompt: %v", err)
	}
	if second.PromptID == first.PromptID {
		t.Fatal("the two prompts share an ID")
	}
	if !slices.Equal(readFirst(), before) {
		t.Error("the second prompt changed the first prompt's records")
	}
	_, records := relayWritten(t, r)
	if len(records) != 4 {
		t.Errorf("records = %v, want both prompts' baseline and begin records", records)
	}
	for _, res := range []RelayPromptResult{first, second} {
		k := relayTake{r: r, w: w, prompt: res}
		k.writeResult(t, k.validResult())
		if _, _, err := k.run(t, ghSteps(openPRJSON(r))...); err != nil {
			t.Errorf("RelayTake of %s: %v", res.PromptID, err)
		}
	}
	// A baseline record left without its begin record is no open prompt.
	for _, res := range []RelayPromptResult{first, second} {
		if err := os.Remove(filepath.Join(r.Dir, ".git", relayRecords(res.PromptID).begin)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.RelayPrompt(t.Context(), relayGitHub(t, openPRJSON(r)), files.request(t)); err != nil {
		t.Errorf("RelayPrompt with only baseline records left = %v", err)
	}
}

// TestRelayValuesRoundTrip: the value section reads back what was written,
// and a section of any other shape does not read back.
func TestRelayValuesRoundTrip(t *testing.T) {
	t.Parallel()
	id, err := ParseRelayPromptID("relay-0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	base, head := strings.Repeat("a", 40), strings.Repeat("b", 40)
	v := relayValues{
		prompt:  id,
		created: relayTestNow,
		prURL:   "https://github.com/isseis/yt2column/pull/42",
		rng:     relayinputs.CommitRange{Base: base, Head: head},
		kinds:   []relayinputs.PRKind{relayinputs.PRKindCode, relayinputs.PRKindDocs},
		authors: []relayModel{
			{relaySourceRecord, relayinputs.FamilyAnthropic, mustSeries(t, "opus"), "claude-opus-5-5"},
			{relaySourceAnswer, relayinputs.FamilyOther, mustSeries(t, "pickle"), "Big Pickle"},
		},
		crossChecks:    []relayModel{{relaySourceRecord, relayinputs.FamilyGemini, mustSeries(t, "pro"), "gemini-3-pro"}},
		reviewerFamily: relayinputs.FamilyGemini,
		reviewerSeries: mustSeries(t, "flash"),
		reasons:        []relayReason{relayReasonCrossCheck},
	}
	data := formatRelayValues(v)
	got, err := parseRelayValues(append(slices.Clone(data), "## anything after the section\n"...))
	if err != nil {
		t.Fatalf("parseRelayValues: %v\n%s", err, data)
	}
	if !relayValuesEqual(got, v) {
		t.Errorf("round trip = %+v, want %+v", got, v)
	}
	lines := strings.SplitAfter(string(data), "\n")
	edit := func(f func(l []string) []string) string { return strings.Join(f(slices.Clone(lines)), "") }
	lineOf := func(key string) int {
		return slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, key+": ") })
	}
	replace := func(key, value string) string {
		return edit(func(l []string) []string { l[lineOf(key)] = key + ": " + value + "\n"; return l })
	}
	for _, tc := range []struct{ name, data string }{
		{"unknown_key", edit(func(l []string) []string { return slices.Insert(l, 1, "extra: x\n") })},
		{"missing_key", edit(func(l []string) []string { return slices.Delete(l, lineOf(relayKeyCreated), lineOf(relayKeyCreated)+1) })},
		{"repeated_key", edit(func(l []string) []string { return slices.Insert(l, 1, l[0]) })},
		{"out_of_order", edit(func(l []string) []string { l[0], l[1] = l[1], l[0]; return l })},
		{"no_end_line", strings.TrimSuffix(string(data), relayValuesEnd+"\n")},
		{"no_line_end", strings.TrimSuffix(string(data), "\n")},
		{"no_separator", strings.Replace(string(data), relayKeyPromptID+": ", relayKeyPromptID+":", 1)},
		{"prompt_id", replace(relayKeyPromptID, "relay-0123")},
		{"created_not_utc", replace(relayKeyCreated, "2026-12-07T08:09:10+09:00")},
		{"created_fraction", replace(relayKeyCreated, "2026-12-07T08:09:10.5Z")},
		{"pr_number", replace(relayKeyPR, "42")},
		{"range_short", replace(relayKeyRange, base[:12]+".."+head)},
		{"kinds_unknown", replace(relayKeyKinds, "code tests")},
		{"kinds_repeated", replace(relayKeyKinds, "code code")},
		{"author_source", replace(relayKeyAuthor, "told Anthropic opus claude-opus-5-5")},
		{"author_family", replace(relayKeyAuthor, "record anthropic opus claude-opus-5-5")},
		{"author_series", replace(relayKeyAuthor, "record Anthropic unknown claude-opus-5-5")},
		{"author_model", replace(relayKeyAuthor, "record Anthropic opus claude@opus")},
		{"author_no_model", replace(relayKeyAuthor, "record Anthropic opus")},
		{"reviewer_family", replace(relayKeyReviewerFamily, "gemini")},
		{"perspective_word", replace(relayKeyPerspective, "yes")},
		{"perspective_disagrees", replace(relayKeyPerspective, "unchanged")},
		{"reason_disagrees", replace(relayKeyPerspectiveReason, "author")},
		{"series_missing", edit(func(l []string) []string {
			return slices.Delete(l, lineOf(relayKeyReviewerSeries), lineOf(relayKeyReviewerSeries)+1)
		})},
		{"series_bad", replace(relayKeyReviewerSeries, "flash lite")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.data == string(data) {
				t.Fatal("the edit changed nothing")
			}
			if _, err := parseRelayValues([]byte(tc.data)); !errors.Is(err, ErrPromptChanged) {
				t.Errorf("parseRelayValues = %v, want ErrPromptChanged", err)
			}
		})
	}
	t.Run("unchanged_with_series", func(t *testing.T) {
		t.Parallel()
		u := v
		u.reviewerFamily = relayinputs.FamilyOpenAI
		u.reasons = nil
		u.reviewerSeries = relayinputs.Series{}
		data := formatRelayValues(u)
		if _, err := parseRelayValues(data); err != nil {
			t.Fatalf("unchanged section: %v", err)
		}
		withSeries := strings.Replace(string(data), relayKeyPerspective+": ", relayKeyReviewerSeries+": x\n"+relayKeyPerspective+": ", 1)
		if _, err := parseRelayValues([]byte(withSeries)); !errors.Is(err, ErrPromptChanged) {
			t.Errorf("series without a change = %v, want ErrPromptChanged", err)
		}
	})
}

func relayValuesEqual(a, b relayValues) bool {
	return a.prompt == b.prompt && a.created.Equal(b.created) && a.prURL == b.prURL && a.rng == b.rng &&
		slices.Equal(a.kinds, b.kinds) && slices.Equal(a.authors, b.authors) && slices.Equal(a.crossChecks, b.crossChecks) &&
		a.reviewerFamily == b.reviewerFamily && a.reviewerSeries == b.reviewerSeries && slices.Equal(a.reasons, b.reasons)
}

// TestRelayReasons: the reviewer's family changes the perspective only when
// it is the same as a side's, and Other is the same as nothing.
func TestRelayReasons(t *testing.T) {
	t.Parallel()
	m := func(f relayinputs.Family) relayModel { return relayModel{family: f} }
	a, g, o := relayinputs.FamilyAnthropic, relayinputs.FamilyGemini, relayinputs.FamilyOther
	for _, tc := range []struct {
		name     string
		reviewer relayinputs.Family
		authors  []relayModel
		cross    []relayModel
		want     []relayReason
	}{
		{"different", g, []relayModel{m(a)}, []relayModel{m(a)}, nil},
		{"author", a, []relayModel{m(a)}, []relayModel{m(g)}, []relayReason{relayReasonAuthor}},
		{"cross_check", g, []relayModel{m(a)}, []relayModel{m(g)}, []relayReason{relayReasonCrossCheck}},
		{"both", a, []relayModel{m(g), m(a)}, []relayModel{m(a)}, []relayReason{relayReasonAuthor, relayReasonCrossCheck}},
		{"other_reviewer", o, []relayModel{m(o)}, []relayModel{m(o)}, nil},
		{"no_cross_check", a, []relayModel{m(a)}, nil, []relayReason{relayReasonAuthor}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := relayReasons(tc.reviewer, tc.authors, tc.cross); !slices.Equal(got, tc.want) {
				t.Errorf("relayReasons = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestRelayFormatSectionHoldsDefinitions: the result format section the
// prompt writes holds every value of the definitions the result file check
// reads with.
func TestRelayFormatSectionHoldsDefinitions(t *testing.T) {
	t.Parallel()
	id, err := ParseRelayPromptID("relay-0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	v := relayValues{prompt: id, rng: relayinputs.CommitRange{Base: strings.Repeat("a", 40), Head: strings.Repeat("b", 40)}}
	section := relayFormatSection(v, "build/relayreview-42-relay-0123456789abcdef-result.md")
	want := []string{
		"build/relayreview-42-relay-0123456789abcdef-result.md",
		"only that path and the number of findings",
		relayHeaderEnd, relayNoFindings, relayFindingPrefix + "<n>",
		relayHeaderRange + ": " + v.rng.Base + ".." + v.rng.Head,
		relayHeaderPrompt + ": " + id.String(),
		fmt.Sprint(maxRelayFindings), fmt.Sprint(maxRelayResultBytes), fmt.Sprint(maxRelayLocationLength), fmt.Sprint(maxRelayModelLength),
	}
	for _, item := range relayHeaderItems() {
		want = append(want, item+": ")
	}
	for _, f := range relayFields() {
		need := "(optional)"
		if f.required {
			need = "(required)"
		}
		want = append(want, f.name+" "+need)
	}
	for _, s := range relaySeverities() {
		want = append(want, s.value+": "+s.definition)
	}
	for _, l := range relayLocationForms() {
		want = append(want, "`"+l.form+"`")
	}
	for _, f := range relayinputs.Families() {
		want = append(want, string(f))
	}
	for _, s := range want {
		if !strings.Contains(section, s) {
			t.Errorf("the format section lacks %q", s)
		}
	}
}

func TestValidRelayModel(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		model string
		want  bool
	}{
		{"claude-opus-5-5", true},
		{"Big Pickle", true},
		{strings.Repeat("m", maxRelayModelLength), true},
		{"fix the model", true},
		{"prefix-1", true},
		{"", false},
		{" ", false},
		{" lead", false},
		{"trail ", false},
		{strings.Repeat("m", maxRelayModelLength+1), false},
		{"tab\tin", false},
		{"café", false},
		{"a@b", false},
		{"a`b", false},
		{"a<b", false},
		{"a>b", false},
		{"a[b", false},
		{"a]b", false},
		{"a|b", false},
		{"a#b", false},
		{"Fixes https://github.com/o/r/issues/12", false},
		{"closed: https://github.com/o/r/pull/3", false},
		{"resolve http://example.com/x/issues/9", false},
	} {
		if got := validRelayModel(tc.model); got != tc.want {
			t.Errorf("validRelayModel(%q) = %v, want %v", tc.model, got, tc.want)
		}
	}
}

func TestParseRelayPRArg(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"42", "https://github.com/isseis/yt2column/pull/42", "https://github.com/a-b/c.d_e/pull/1"} {
		if _, err := ParseRelayPRArg(s); err != nil {
			t.Errorf("ParseRelayPRArg(%q) = %v", s, err)
		}
	}
	// A repository named "pull" is the repository, not the separator.
	if arg, err := ParseRelayPRArg("https://github.com/acme/pull/pull/42"); err != nil || arg.owner != "acme" || arg.repo != "pull" || arg.number.String() != "42" {
		t.Errorf("ParseRelayPRArg(repository pull) = %+v, %v", arg, err)
	}
	for _, s := range []string{
		"", "-1", "0", "42a", "#42",
		"https://github.com/isseis/yt2column/issues/42",
		"https://github.com/isseis/yt2column/pull/42/",
		"https://github.com/isseis/yt2column/pull/42?x=1",
		"https://github.com/isseis/pull/42",
		"https://github.com/isseis/yt2column/extra/pull/42",
		"https://github.com/i_s/yt2column/pull/42",
		"https://github.com/isseis/../pull/42",
		"http://github.com/isseis/yt2column/pull/42",
		"https://gitlab.com/isseis/yt2column/pull/42",
	} {
		if _, err := ParseRelayPRArg(s); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("ParseRelayPRArg(%q) = %v, want ErrInvalidInput", s, err)
		}
	}
	t.Run("other_repository", func(t *testing.T) {
		t.Parallel()
		arg, err := ParseRelayPRArg("https://github.com/someone/else/pull/42")
		if err != nil {
			t.Fatal(err)
		}
		fake := cmdrunnertestutil.New(t, repoStep())
		g, err := NewGitHubWithoutReviewer(fake)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := g.relayPRConditions(t.Context(), arg); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("relayPRConditions = %v, want ErrInvalidInput", err)
		}
	})
}

// TestRecordNamesRequired: the record names are the caller's, and the zero
// value is refused before anything is read.
func TestRecordNamesRequired(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	base := mustBaseline(t, r.Dir, r.Home)
	w, router := newTestWorktree(t, r.Dir, r.Home)
	if err := w.CheckState(t.Context(), base, RecordNames{}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("CheckState = %v, want ErrInvalidInput", err)
	}
	if err := w.WriteBeginRecord(t.Context(), base, RecordNames{}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("WriteBeginRecord = %v, want ErrInvalidInput", err)
	}
	if n := gitCalls(router.Calls); n != 0 {
		t.Errorf("ran git %d times", n)
	}
}

// TestRelayPromptRemovesPromptOnStop: a stop at either record takes back what
// the run wrote, so build/ holds no prompt without a token and a begin record,
// and leaves what was already at the records' names. A directory at a name
// keeps one record alone from being written: an empty one is removed by the
// begin record's cleanup but not replaced by a rename.
func TestRelayPromptRemovesPromptOnStop(t *testing.T) {
	t.Parallel()
	random := []byte("\x01\x23\x45\x67\x89\xab\xcd\xef" + "temporary")
	id, err := ParseRelayPromptID("relay-0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		// taken is the record name a directory is at, with a file in it when
		// filled is true.
		taken  string
		filled bool
		// begin reports whether the stop is the begin record's.
		begin bool
	}{
		{"baseline_record", relayBaselineName(id), false, false},
		{"begin_record", relayRecords(id).stop, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRelayRepo(t)
			files := formatRelayFiles(t, relayTestInputs(t, r), relayinputs.Answers{ReviewerFamily: relayinputs.FamilyGemini})
			taken := filepath.Join(r.Dir, ".git", tc.taken)
			mkdir(t, taken)
			if tc.filled {
				writeFile(t, filepath.Join(taken, "file"), "x")
			}
			w, _ := newTestWorktree(t, r.Dir, r.Home)
			w.rand = bytes.NewReader(random)
			_, err := w.RelayPrompt(t.Context(), relayGitHub(t, openPRJSON(r)), files.request(t))
			if StopKind(err) != StopGitFailed || errors.Is(err, errWriteBeginRecord) != tc.begin {
				t.Fatalf("RelayPrompt = %v, want git-failed, of the begin record %t", err, tc.begin)
			}
			// The path is what must not reach the diagnostic.
			if strings.Contains(err.Error(), r.Dir) || strings.Contains(err.Error(), tc.taken) {
				t.Errorf("the error names a path: %v", err)
			}
			if build, records := relayWritten(t, r); len(build) != 0 || !slices.Equal(records, []string{tc.taken}) {
				t.Errorf("left: build/ %v, records %v; want only %s", build, records, tc.taken)
			}
		})
	}
}
