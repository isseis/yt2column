//go:build test

package main

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cmdrunnertestutil "github.com/isseis/yt2column/internal/cmdrunner/testutil"
	"github.com/isseis/yt2column/internal/fixprguard"
	"github.com/isseis/yt2column/internal/relayinputs"
)

const (
	// relayMarker is placed in the result file and the PR body where no
	// output may carry it.
	relayMarker = "MARKER-7f3a"
	relayFields = "state,baseRefName,headRefName,headRefOid,isCrossRepository,headRepository"
	relayFix    = "F1: reworded the note\n"
	relayText   = "- reviewer: `gemini-3-pro`\n"
)

// relayRun is a repository whose branch is one commit (ignoring build/)
// ahead of origin/main, pushed, with a prompt made through relay-prompt.
type relayRun struct {
	repo   *testRepo
	base   string
	head   string
	prompt relayPromptOutput
}

func (r relayRun) git(args ...string) string { return strings.TrimSpace(r.repo.Git(args...)) }

// newRelayRepo is the repository of a relay run before its prompt.
func newRelayRepo(t *testing.T) relayRun {
	t.Helper()
	repo := newTestRepo(t)
	r := relayRun{repo: repo}
	r.base = r.git("rev-parse", "HEAD")
	repo.Git("update-ref", "refs/remotes/origin/main", r.base)
	repo.Ignore("build/")
	repo.Git("push", "-q")
	r.head = r.git("rev-parse", "HEAD")
	return r
}

// prJSON is gh pr view's answer for the relay fields.
func prJSON(state, base, branch, head string) string {
	return fmt.Sprintf(`{"state":%q,"baseRefName":%q,"headRefName":%q,"headRefOid":%q,"isCrossRepository":false,"headRepository":{"id":"R"}}`,
		state, base, branch, head)
}

// prSteps are the gh calls of the PR conditions, the PR's head at head.
func prSteps(head string) []cmdrunnertestutil.Step {
	return []cmdrunnertestutil.Step{repoStep(), ghStep(prJSON("OPEN", "main", testBranch, head), nil, "pr", "view", testPR, "--json", relayFields)}
}

// promptArgs writes the inputs, answers, and material files of r, the
// inputs passed through edit, and returns relay-prompt's command line.
func (r relayRun) promptArgs(t *testing.T, edit func([]byte) []byte, extra ...string) []string {
	t.Helper()
	series, err := relayinputs.ParseSeries("opus")
	if err != nil {
		t.Fatal(err)
	}
	inputs, err := relayinputs.FormatInputs(relayinputs.Inputs{
		Range: relayinputs.CommitRange{Base: r.base, Head: r.head},
		Kinds: []relayinputs.PRKind{relayinputs.PRKindCode},
		Authors: []relayinputs.ModelRecord{{
			Model: "claude-opus-5-5", Known: true, Family: relayinputs.FamilyAnthropic, Series: series,
			Range: relayinputs.ShortRange{Start: r.base[:12], End: r.head[:12]},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	answers, err := relayinputs.FormatAnswers(relayinputs.Answers{ReviewerFamily: relayinputs.FamilyGemini})
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		inputs = edit(inputs)
	}
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	rest := append([]string{
		"--inputs", write("inputs", inputs), "--answers", write("answers", answers),
		"--material", write("material", []byte("Review the code.\n")),
	}, extra...)
	return args(cmdRelayPrompt, append(rest, testPR)...)
}

// newRelayRun makes the prompt of a new relay repository.
func newRelayRun(t *testing.T) relayRun {
	t.Helper()
	r := newRelayRepo(t)
	run := newTestRun(t, r.repo.Dir, r.repo.Home, prSteps(r.head))
	if code := run.Run(t, r.promptArgs(t, nil)...); code != exitContinue {
		t.Fatalf("relay-prompt: exit %d (%s)", code, run.Stderr)
	}
	run.Decode(t, &r.prompt)
	return r
}

// result is an accepted result file with one finding on testFile, the
// marker only in its problem text.
func (r relayRun) result() string {
	return fmt.Sprintf("Relay-Review-Model: gemini-3-pro\nRelay-Review-Family: Gemini\nRelay-Review-Range: %s..%s\nRelay-Review-Prompt: %s\nRelay-Review-End\n",
		r.base, r.head, r.prompt.PromptID) +
		"\n### F1\nLocation: " + testFile + ":1\nProblem: " + relayMarker + "\nIntroduced: this-pr\nHarm: h\nVerification: v\nSeverity: medium\n"
}

func (r relayRun) writeResult(t *testing.T, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.repo.Dir, r.prompt.ResultFile), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (r relayRun) run(t *testing.T, gh []cmdrunnertestutil.Step, makeSteps ...cmdrunnertestutil.Step) *testRun {
	t.Helper()
	return newTestRun(t, r.repo.Dir, r.repo.Home, gh, makeSteps...)
}

// takeArgs is relay-take's command line with a new findings file.
func (r relayRun) takeArgs(t *testing.T) []string {
	t.Helper()
	return args(cmdRelayTake, "--findings-out", filepath.Join(t.TempDir(), "findings.md"), testPR, r.prompt.Token)
}

// takeJSON is relay-take's output as the procedure reads it.
type takeJSON struct {
	PR           int    `json:"pr"`
	PromptHead   string `json:"promptHead"`
	ResultDigest string `json:"resultDigest"`
	Findings     []struct {
		Kind string `json:"kind"`
	} `json:"findings"`
}

// take writes the accepted result and takes it, returning its output.
func (r relayRun) take(t *testing.T) takeJSON {
	t.Helper()
	r.writeResult(t, r.result())
	run := r.run(t, prSteps(r.head))
	if code := run.Run(t, r.takeArgs(t)...); code != exitContinue {
		t.Fatalf("relay-take: exit %d (%s)", code, run.Stderr)
	}
	var out takeJSON
	run.Decode(t, &out)
	return out
}

// resultFlags are the flags every subcommand after relay-take passes.
func (r relayRun) resultFlags(digest string) []string {
	return []string{"--token", r.prompt.Token, "--result-digest", digest}
}

func (r relayRun) withFlags(name, digest string, rest ...string) []string {
	return args(name, append(r.resultFlags(digest), rest...)...)
}

// changes runs relay-changes fixing F1 and returns its judged set.
func (r relayRun) changes(t *testing.T, digest string) string {
	t.Helper()
	run := r.run(t, nil)
	if code := run.Run(t, r.withFlags(cmdRelayChanges, digest, "--fix", "F1", testPR)...); code != exitContinue {
		t.Fatalf("relay-changes: exit %d (%s)", code, run.Stderr)
	}
	var out struct {
		JudgedSet string `json:"judgedSet"`
	}
	run.Decode(t, &out)
	return out.JudgedSet
}

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "text")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// noMarker fails when run's output carries the marker.
func noMarker(t *testing.T, name string, run *testRun) {
	t.Helper()
	if strings.Contains(run.Stdout.String(), relayMarker) || strings.Contains(run.Stderr.String(), relayMarker) {
		t.Errorf("%s: the output carries the marker: %s %s", name, run.Stdout, run.Stderr)
	}
}

// decodeMap decodes run's output as a JSON object.
func decodeMap(t *testing.T, run *testRun) map[string]any {
	t.Helper()
	var out map[string]any
	run.Decode(t, &out)
	return out
}

// TestRelayRunThrough runs every relay subcommand in order through the
// command line, fixing F1, and checks each output and that relay-section's
// outputs do not carry the marker of the PR body (relay-take's output and the
// result file's marker are TestRelayTakeOutputOmitsMarker's).
func TestRelayRunThrough(t *testing.T) {
	t.Parallel()
	r := newRelayRepo(t)
	run := r.run(t, prSteps(r.head))
	if code := run.Run(t, args(cmdRelayCheck, "https://github.com/isseis/yt2column/pull/42")...); code != exitContinue {
		t.Fatalf("relay-check: exit %d (%s)", code, run.Stderr)
	}
	if out := decodeMap(t, run); out["pr"] != float64(42) || out["head"] != r.head || out["protocol"] != float64(fixprguard.Protocol) {
		t.Errorf("relay-check = %v", out)
	}
	run = r.run(t, prSteps(r.head))
	if code := run.Run(t, r.promptArgs(t, nil)...); code != exitContinue {
		t.Fatalf("relay-prompt: exit %d (%s)", code, run.Stderr)
	}
	run.Decode(t, &r.prompt)
	if r.prompt.PR != 42 || r.prompt.Head != r.head || r.prompt.Token == "" || !strings.HasPrefix(r.prompt.PromptFile, "build/") ||
		r.prompt.PerspectiveChanged {
		t.Errorf("relay-prompt = %+v", r.prompt)
	}
	taken := r.take(t)
	if taken.PR != 42 || taken.PromptHead != r.head || len(taken.Findings) != 1 || taken.Findings[0].Kind != "file-lines" {
		t.Errorf("relay-take = %+v", taken)
	}
	r.repo.Write(testFile, "fixed\n")
	judged := r.changes(t, taken.ResultDigest)
	run = r.run(t, nil, buildCheckSteps()...)
	if code := run.Run(t, r.withFlags(cmdRelayFinish, taken.ResultDigest, "--fix", "F1", "--judged-set", judged,
		"--message-file", writeTemp(t, relayFix), testPR)...); code != exitContinue {
		t.Fatalf("relay-finish: exit %d (%s)", code, run.Stderr)
	}
	var fixed fixprguard.FinishResult
	run.Decode(t, &fixed)
	if !fixed.Committed || r.git("rev-parse", "HEAD") != fixed.Commit {
		t.Errorf("relay-finish = %+v", fixed)
	}
	run = r.run(t, nil)
	if code := run.Run(t, r.withFlags(cmdRelayRecord, taken.ResultDigest, "--necessary", "1", "--optional", "0", "--rejected", "0",
		"--unverified", "0", "--fixed", "F1", testPR)...); code != exitContinue {
		t.Fatalf("relay-record: exit %d (%s)", code, run.Stderr)
	}
	var recorded fixprguard.RelayRecordResult
	run.Decode(t, &recorded)
	if !recorded.Committed || r.git("rev-parse", "HEAD^") != fixed.Commit {
		t.Errorf("relay-record = %+v", recorded)
	}
	section := writeTemp(t, relayText)
	body := ghStep(mustJSON(t, map[string]any{"body": "intro " + relayMarker + "\n"}), nil, "pr", "view", testPR, "--json", "body")
	run = r.run(t, append(prSteps(r.head), body))
	if code := run.Run(t, r.withFlags(cmdRelaySection, taken.ResultDigest, "--section-file", section, "--expect-head", r.head, "--check", testPR)...); code != exitContinue {
		t.Fatalf("relay-section --check: exit %d (%s)", code, run.Stderr)
	}
	if out := decodeMap(t, run); out["written"] != false {
		t.Errorf("relay-section --check = %v", out)
	}
	noMarker(t, cmdRelaySection, run)
	run = r.run(t, prSteps(r.head))
	if code := run.Run(t, r.withFlags(cmdRelayPush, taken.ResultDigest, "--commit", recorded.Commit, testPR)...); code != exitContinue {
		t.Fatalf("relay-push: exit %d (%s)", code, run.Stderr)
	}
	if out := decodeMap(t, run); out["pushed"] != true || out["commit"] != recorded.Commit {
		t.Errorf("relay-push = %v", out)
	}
	run = r.run(t, append(prSteps(recorded.Commit), body, ghStep("", nil, "pr", "edit", testPR, "--body-file", "-")))
	if code := run.Run(t, r.withFlags(cmdRelaySection, taken.ResultDigest, "--section-file", section, "--expect-head", recorded.Commit, testPR)...); code != exitContinue {
		t.Fatalf("relay-section: exit %d (%s)", code, run.Stderr)
	}
	if out := decodeMap(t, run); out["written"] != true {
		t.Errorf("relay-section = %v", out)
	}
	noMarker(t, cmdRelaySection, run)
}

// TestRelayTakeOutputOmitsMarker: relay-take prints the accepted values and
// the locations, never the finding text the findings file gets.
func TestRelayTakeOutputOmitsMarker(t *testing.T) {
	t.Parallel()
	r := newRelayRun(t)
	r.writeResult(t, r.result())
	run := r.run(t, prSteps(r.head))
	if code := run.Run(t, r.takeArgs(t)...); code != exitContinue {
		t.Fatalf("relay-take: exit %d (%s)", code, run.Stderr)
	}
	noMarker(t, cmdRelayTake, run)
}

// TestRelayRejectedRuleOutput: a rejected result file stops with the rule's
// name in rule, and neither output carries the marker placed in the part
// the rule names.
func TestRelayRejectedRuleOutput(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		edit func(r relayRun) string
		rule fixprguard.RelayRejection
	}{
		{"encoding", func(r relayRun) string { return r.result() + relayMarker + "\x01\n" }, fixprguard.RejectEncoding},
		{"too-large", func(r relayRun) string { return r.result() + relayMarker + strings.Repeat("x", 1<<20) + "\n" }, fixprguard.RejectTooLarge},
		{"header", func(r relayRun) string { return strings.Replace(r.result(), "gemini-3-pro", relayMarker+"@x", 1) }, fixprguard.RejectHeader},
		{"prompt-id", func(r relayRun) string {
			return strings.Replace(r.result(), r.prompt.PromptID, "relay-7f3a7f3a7f3a7f3a", 1)
		}, fixprguard.RejectPromptID},
		{"range", func(r relayRun) string {
			return strings.Replace(r.result(), r.base+"..", strings.Repeat("7", 40)+"..", 1)
		}, fixprguard.RejectRange},
		{"findings", func(r relayRun) string {
			head, _, _ := strings.Cut(r.result(), "\n### F1")
			return head + relayMarker + "\n"
		}, fixprguard.RejectFindings},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRelayRun(t)
			r.writeResult(t, tc.edit(r))
			run := r.run(t, prSteps(r.head))
			if code := run.Run(t, r.takeArgs(t)...); code != exitStop {
				t.Fatalf("relay-take: exit %d, want %d (%s)", code, exitStop, run.Stderr)
			}
			if out := decodeMap(t, run); out["stop"] != fixprguard.StopResultRejected || out["rule"] != string(tc.rule) {
				t.Errorf("stop = %v, want result-rejected with rule %s", out, tc.rule)
			}
			noMarker(t, cmdRelayTake, run)
		})
	}
}

// baselineFile is the path of the prompt's baseline record.
func (r relayRun) baselineFile() string {
	return filepath.Join(r.repo.Dir, ".git", "fixprguard-relay-"+r.prompt.PromptID+"-baseline")
}

func (r relayRun) readBaseline(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(r.baselineFile())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// tokenFor is a token of r's prompt that names record, its digest computed
// here.
func (r relayRun) tokenFor(record string) string {
	sum := sha256.Sum256([]byte(record))
	return r.prompt.Token[:strings.LastIndex(r.prompt.Token, ".")+1] + base64.RawURLEncoding.EncodeToString(sum[:16])
}

// tokenLines are the command lines of the six subcommands that take a token,
// each passing every check before the baseline record.
func (r relayRun) tokenLines(t *testing.T) map[string][]string {
	t.Helper()
	digest, commit := strings.Repeat("a", 64), strings.Repeat("1", 40)
	return map[string][]string{
		cmdRelayTake:    r.takeArgs(t),
		cmdRelayChanges: r.withFlags(cmdRelayChanges, digest, "--fix", "F1", testPR),
		cmdRelayFinish:  r.withFlags(cmdRelayFinish, digest, "--fix", "F1", "--judged-set", digest, "--message-file", writeTemp(t, relayFix), testPR),
		cmdRelayRecord: r.withFlags(cmdRelayRecord, digest, "--necessary", "1", "--optional", "0", "--rejected", "0",
			"--unverified", "0", "--fixed", "F1", testPR),
		cmdRelayPush:    r.withFlags(cmdRelayPush, digest, "--commit", commit, testPR),
		cmdRelaySection: r.withFlags(cmdRelaySection, digest, "--section-file", writeTemp(t, relayText), "--expect-head", commit, testPR),
	}
}

// TestRelayStateChangedBaseline: every subcommand's git-state-changed prints
// the baseline of the checked baseline record, an rb4 baseline whose tenth
// field the per-prompt begin record matches; another stop prints none, and
// neither does a git-state-changed before the record is found.
func TestRelayStateChangedBaseline(t *testing.T) {
	t.Parallel()
	r := newRelayRun(t)
	r.writeResult(t, r.result())
	r.repo.Git("config", "core.pager", "cat")
	want := strings.TrimSuffix(strings.SplitN(r.readBaseline(t), ".", 4)[3], "\n")
	if !strings.HasPrefix(want, "rb4.") {
		t.Fatalf("the record's baseline = %q", want)
	}
	for name, line := range r.tokenLines(t) {
		run := r.run(t, nil)
		if code := run.Run(t, line...); code != exitStop {
			t.Fatalf("%s: exit %d, want %d (%s)", name, code, exitStop, run.Stderr)
		}
		if out := decodeMap(t, run); out["stop"] != fixprguard.StopGitStateChanged || out["baseline"] != want {
			t.Errorf("%s: stop = %v, want git-state-changed with the record's baseline", name, out)
		}
	}
	r.repo.Git("config", "--unset", "core.pager")
	if err := os.Remove(filepath.Join(r.repo.Dir, r.prompt.ResultFile)); err != nil {
		t.Fatal(err)
	}
	run := r.run(t, nil)
	run.Run(t, r.takeArgs(t)...)
	if out := decodeMap(t, run); out["stop"] != fixprguard.StopMissingFile || out["baseline"] != nil {
		t.Errorf("stop = %v, want missing-file without a baseline", out)
	}
	gitDir := filepath.Join(r.repo.Dir, ".git")
	if err := os.Rename(gitDir, filepath.Join(t.TempDir(), "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gitDir, []byte("not a git file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, line := range r.tokenLines(t) {
		run := r.run(t, nil)
		if code := run.Run(t, line...); code != exitStop {
			t.Fatalf("%s: exit %d, want %d (%s)", name, code, exitStop, run.Stderr)
		}
		if out := decodeMap(t, run); out["stop"] != fixprguard.StopGitStateChanged || out["baseline"] != nil {
			t.Errorf("%s: stop = %v, want git-state-changed without a baseline", name, out)
		}
	}
}

// TestRelayStaleToken: a token of the earlier form is token-stale for every
// subcommand, in a repository without a baseline record, so the version is
// read before the record.
func TestRelayStaleToken(t *testing.T) {
	t.Parallel()
	r := newRelayRun(t)
	if err := os.Remove(r.baselineFile()); err != nil {
		t.Fatal(err)
	}
	digest, oid := strings.Repeat("a", 64), strings.Repeat("1", 40)
	r.prompt.Token = strings.Join([]string{
		"rt1", r.prompt.PromptID, digest, digest, digest,
		"rb4", oid, digest, oid, digest, digest, digest, digest, digest, digest,
	}, ".")
	for name, line := range r.tokenLines(t) {
		run := r.run(t, nil)
		if code := run.Run(t, line...); code != exitStop {
			t.Fatalf("%s: exit %d, want %d (%s)", name, code, exitStop, run.Stderr)
		}
		if got := run.StopKind(t); got != fixprguard.StopTokenStale {
			t.Errorf("%s: stop = %q, want token-stale", name, got)
		}
	}
}

// TestRelayRecordChangedOutput: record-changed exits 1 with the protocol and
// the stop kind alone, and its diagnostic holds the condition's word, not the
// record's content or a path. The words are the contract here.
func TestRelayRecordChangedOutput(t *testing.T) {
	t.Parallel()
	r := newRelayRun(t)
	good := r.readBaseline(t)
	noLineEnd := strings.TrimSuffix(good, "\n")
	flipped := "0"
	if good[0] == '0' {
		flipped = "1"
	}
	for _, tc := range []struct {
		name string
		// content is the record's; the record is removed when it is empty.
		content string
		token   string
		word    string
	}{
		{"missing", "", r.prompt.Token, "missing"},
		// Without the cap the digest would refuse it with another word.
		{"over_the_cap", good + strings.Repeat("x", 1024), r.prompt.Token, "unreadable"},
		{"altered", flipped + good[1:], r.prompt.Token, "mismatch"},
		// The digest matches, and the form's own error is an invalid input,
		// which would exit 2.
		{"other_form", noLineEnd + ".x\n", r.tokenFor(noLineEnd + ".x\n"), "mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.Remove(r.baselineFile()); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.WriteFile(r.baselineFile(), []byte(good), 0o600); err != nil {
					t.Error(err)
				}
			})
			if tc.content != "" {
				if err := os.WriteFile(r.baselineFile(), []byte(tc.content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			k := r
			k.prompt.Token = tc.token
			run := k.run(t, nil)
			if code := run.Run(t, k.takeArgs(t)...); code != exitStop {
				t.Fatalf("exit %d, want %d (%s)", code, exitStop, run.Stderr)
			}
			out := decodeMap(t, run)
			if len(out) != 2 || out["stop"] != fixprguard.StopRecordChanged || out["protocol"] != float64(fixprguard.Protocol) {
				t.Errorf("output = %v, want the protocol and record-changed alone", out)
			}
			diagnostic := run.Stderr.String()
			if !strings.HasSuffix(diagnostic, ": "+tc.word+"\n") {
				t.Errorf("diagnostic = %q, want the word %q", diagnostic, tc.word)
			}
			for _, secret := range []string{r.repo.Dir, "-baseline", good[1:20], r.head} {
				if strings.Contains(diagnostic, secret) {
					t.Errorf("diagnostic = %q, holds %q", diagnostic, secret)
				}
			}
		})
	}
}

// TestRelayOpenPromptsAsk: a second prompt while the first's record is left
// exits 3 with the open prompt, and passes with it accepted.
func TestRelayOpenPromptsAsk(t *testing.T) {
	t.Parallel()
	r := newRelayRun(t)
	run := r.run(t, prSteps(r.head))
	if code := run.Run(t, r.promptArgs(t, nil)...); code != exitAsk {
		t.Fatalf("relay-prompt: exit %d, want %d (%s)", code, exitAsk, run.Stderr)
	}
	var out openPromptsOutput
	run.Decode(t, &out)
	if len(out.OpenPrompts) != 1 || out.OpenPrompts[0] != r.prompt.PromptID {
		t.Errorf("open prompts = %v, want %s", out.OpenPrompts, r.prompt.PromptID)
	}
	run = r.run(t, prSteps(r.head))
	if code := run.Run(t, r.promptArgs(t, nil, "--accept-open", r.prompt.PromptID)...); code != exitContinue {
		t.Errorf("relay-prompt --accept-open: exit %d (%s)", code, run.Stderr)
	}
}

// TestRelayChangesAsk: a change outside the fixed findings' locations exits 3
// with the change listed.
func TestRelayChangesAsk(t *testing.T) {
	t.Parallel()
	r := newRelayRun(t)
	taken := r.take(t)
	r.repo.Write("docs/notes/other.md", "x\n")
	run := r.run(t, nil)
	if code := run.Run(t, r.withFlags(cmdRelayChanges, taken.ResultDigest, "--fix", "F1", testPR)...); code != exitAsk {
		t.Fatalf("relay-changes: exit %d, want %d (%s)", code, exitAsk, run.Stderr)
	}
	var out struct {
		Confirm []struct {
			Path string `json:"path"`
		} `json:"confirm"`
	}
	run.Decode(t, &out)
	if len(out.Confirm) != 1 || out.Confirm[0].Path != "docs/notes/other.md" {
		t.Errorf("confirm = %+v", out.Confirm)
	}
}

// TestRelayUsageErrors: malformed arguments exit 2. Every other value of a
// line is valid (a take token ParseRelayToken accepts, files that exist,
// relay-prompt's files in the form it reads). A row pins the exit code of its
// line, not one layer: some lines are refused by the parse and again by the
// value checks or the library before git (an omitted required flag leaves an
// empty value they refuse too), and TestRelayRequiredFlags pins the required
// flags in the parse alone.
func TestRelayUsageErrors(t *testing.T) {
	t.Parallel()
	token := validRelayToken(t)
	file := writeTemp(t, "text\n")
	oid := strings.Repeat("1", 40)
	prompt := relayRun{base: oid, head: strings.Repeat("2", 40)}.promptArgs(t, nil)
	// promptWith is prompt's command line with the PR replaced by pr and
	// extra flags before it.
	promptWith := func(pr string, extra ...string) []string {
		line := slices.Clone(prompt[:len(prompt)-1])
		return append(append(line, extra...), pr)
	}
	flags := []string{"--token", token, "--result-digest", strings.Repeat("a", 64)}
	with := func(name string, rest ...string) []string { return args(name, append(slices.Clone(flags), rest...)...) }
	section := func(rest ...string) []string {
		return with(cmdRelaySection, append([]string{"--section-file", file, "--expect-head", oid}, rest...)...)
	}
	counts := []string{"--necessary", "1", "--optional", "0", "--rejected", "0", "--unverified", "0"}
	record := func(rest ...string) []string { return with(cmdRelayRecord, append(slices.Clone(counts), rest...)...) }
	for name, line := range map[string][]string{
		"check_branch_name":   args(cmdRelayCheck, "feature"),
		"check_no_pr":         args(cmdRelayCheck),
		"prompt_url":          promptWith("https://github.com/isseis/yt2column/pull/42"),
		"prompt_bad_accept":   promptWith(testPR, "--accept-open", "x"),
		"take_one_positional": args(cmdRelayTake, "--findings-out", file, testPR),
		"take_three":          args(cmdRelayTake, "--findings-out", file, testPR, token, "x"),
		"take_bad_token":      args(cmdRelayTake, "--findings-out", file, testPR, "x"),
		"take_empty_token":    args(cmdRelayTake, "--findings-out", file, testPR, ""),
		"changes_url":         with(cmdRelayChanges, "--fix", "F1", "https://github.com/isseis/yt2column/pull/42"),
		"changes_bad_fix":     with(cmdRelayChanges, "--fix", "F01", testPR),
		"changes_fix_zero":    with(cmdRelayChanges, "--fix", "F0", testPR),
		"changes_no_fix":      with(cmdRelayChanges, testPR),
		"changes_token_bad":   args(cmdRelayChanges, "--token", "x", "--result-digest", strings.Repeat("a", 64), "--fix", "F1", testPR),
		"finish_no_message":   with(cmdRelayFinish, "--fix", "F1", "--judged-set", strings.Repeat("a", 64), testPR),
		"record_leading_zero": with(cmdRelayRecord, "--necessary", "01", "--optional", "0", "--rejected", "0", "--unverified", "0", "--fixed", "F1", testPR),
		"record_negative":     with(cmdRelayRecord, "--necessary", "-1", "--optional", "0", "--rejected", "0", "--unverified", "0", "--fixed", "F1", testPR),
		"record_plus":         with(cmdRelayRecord, "--necessary", "+1", "--optional", "0", "--rejected", "0", "--unverified", "0", "--fixed", "F1", testPR),
		"record_no_count":     with(cmdRelayRecord, "--necessary", "1", "--optional", "0", "--rejected", "0", "--fixed", "F1", testPR),
		"record_fixed_bad":    record("--fixed", "1", testPR),
		"push_no_commit":      with(cmdRelayPush, testPR),
		"section_check_value": section("--check=false", testPR),
		"section_check_twice": section("--check", "--check", testPR),
		"section_empty_corr":  section("--correction-file", "", testPR),
		"section_no_expect":   with(cmdRelaySection, "--section-file", file, testPR),
		"section_omitted_pr":  section(),
		"section_body_flag":   section("--body-file", file, testPR),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run := newTestRun(t, t.TempDir(), t.TempDir(), nil)
			if code := run.Run(t, line...); code != exitUsage {
				t.Errorf("exit %d, want %d (%s)", code, exitUsage, run.Stderr)
			}
		})
	}
}

// TestRelayRequiredFlags: each relay subcommand's full command line parses,
// and without any one of its required flags the parse refuses it, before a
// value check or the library could.
func TestRelayRequiredFlags(t *testing.T) {
	t.Parallel()
	file := writeTemp(t, "text\n")
	oid := strings.Repeat("1", 40)
	result := []string{"--token", "t", "--result-digest", "d"}
	lines := map[string][]string{
		cmdRelayTake:    {"--findings-out", file, testPR, "t"},
		cmdRelayChanges: append(slices.Clone(result), "--fix", "F1", testPR),
		cmdRelayFinish:  append(slices.Clone(result), "--fix", "F1", "--judged-set", "j", "--message-file", file, testPR),
		cmdRelayRecord: append(slices.Clone(result), "--necessary", "1", "--optional", "0", "--rejected", "0",
			"--unverified", "0", "--fixed", "F1", testPR),
		cmdRelayPush:    append(slices.Clone(result), "--commit", oid, testPR),
		cmdRelaySection: append(slices.Clone(result), "--section-file", file, "--expect-head", oid, testPR),
	}
	for name, line := range lines {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := parse(args(name, line...)); err != nil {
				t.Fatalf("parse(full line) = %v", err)
			}
			// The full lines hold only required flags, each once, so every
			// flag of the line is tried, whatever the spec lists.
			for i, arg := range line {
				if !strings.HasPrefix(arg, "--") {
					continue
				}
				without := slices.Delete(slices.Clone(line), i, i+2)
				if _, err := parse(args(name, without...)); !errors.Is(err, errUsage) {
					t.Errorf("without %s: parse = %v, want errUsage", arg, err)
				}
			}
		})
	}
}

// relayStopSituations are TestStopKinds' situations for the relay review's
// stop kinds.
func relayStopSituations() map[string]func(t *testing.T) *testRun {
	stopWith := func(t *testing.T, r relayRun, gh []cmdrunnertestutil.Step, line []string) *testRun {
		t.Helper()
		run := r.run(t, gh)
		if code := run.Run(t, line...); code != exitStop {
			t.Fatalf("exit %d, want %d (%s)", code, exitStop, run.Stderr)
		}
		return run
	}
	checkWith := func(t *testing.T, pr string) *testRun {
		t.Helper()
		r := newRelayRepo(t)
		return stopWith(t, r, []cmdrunnertestutil.Step{repoStep(), ghStep(pr, nil, "pr", "view", testPR, "--json", relayFields)}, args(cmdRelayCheck, testPR))
	}
	// sectionWith runs relay-section in a run that fixed nothing, on body.
	sectionWith := func(t *testing.T, body string) *testRun {
		t.Helper()
		r := newRelayRun(t)
		taken := r.take(t)
		view := ghStep(mustJSON(t, map[string]any{"body": body}), nil, "pr", "view", testPR, "--json", "body")
		return stopWith(t, r, append(prSteps(r.head), view),
			r.withFlags(cmdRelaySection, taken.ResultDigest, "--section-file", writeTemp(t, relayText), "--expect-head", r.head, testPR))
	}
	return map[string]func(t *testing.T) *testRun{
		fixprguard.StopTokenStale: func(t *testing.T) *testRun {
			r := newRelayRepo(t)
			_, rest, _ := strings.Cut(validRelayToken(t), ".")
			r.prompt.Token = "rt0." + rest
			return stopWith(t, r, nil, r.withFlags(cmdRelayChanges, "d", "--fix", "F1", testPR))
		},
		fixprguard.StopRecordChanged: func(t *testing.T) *testRun {
			r := newRelayRepo(t)
			r.prompt.Token = validRelayToken(t)
			return stopWith(t, r, nil, r.withFlags(cmdRelayChanges, strings.Repeat("a", 64), "--fix", "F1", testPR))
		},
		fixprguard.StopInputsVersion: func(t *testing.T) *testRun {
			r := newRelayRepo(t)
			line := r.promptArgs(t, func(b []byte) []byte {
				return []byte(strings.Replace(string(b), relayinputs.OutputHeader, "OK v9", 1))
			})
			return stopWith(t, r, nil, line)
		},
		fixprguard.StopPRClosed: func(t *testing.T) *testRun {
			return checkWith(t, prJSON("CLOSED", "main", testBranch, strings.Repeat("7", 40)))
		},
		fixprguard.StopBaseNotMain: func(t *testing.T) *testRun {
			return checkWith(t, prJSON("OPEN", "dev", testBranch, strings.Repeat("7", 40)))
		},
		fixprguard.StopWrongBranch: func(t *testing.T) *testRun {
			return checkWith(t, prJSON("OPEN", "main", "other", strings.Repeat("7", 40)))
		},
		fixprguard.StopHeadDrift: func(t *testing.T) *testRun {
			return checkWith(t, prJSON("OPEN", "main", testBranch, strings.Repeat("7", 40)))
		},
		fixprguard.StopMissingFile: func(t *testing.T) *testRun {
			r := newRelayRun(t)
			return stopWith(t, r, nil, r.takeArgs(t))
		},
		fixprguard.StopNotRegular: func(t *testing.T) *testRun {
			r := newRelayRun(t)
			r.writeResult(t, r.result())
			out := writeTemp(t, "already here\n")
			return stopWith(t, r, prSteps(r.head), args(cmdRelayTake, "--findings-out", out, testPR, r.prompt.Token))
		},
		fixprguard.StopPromptChanged: func(t *testing.T) *testRun {
			r := newRelayRun(t)
			r.writeResult(t, r.result())
			prompt := filepath.Join(r.repo.Dir, r.prompt.PromptFile)
			data, err := os.ReadFile(prompt)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(prompt, append(data, '\n'), 0o600); err != nil {
				t.Fatal(err)
			}
			return stopWith(t, r, nil, r.takeArgs(t))
		},
		fixprguard.StopResultChanged: func(t *testing.T) *testRun {
			r := newRelayRun(t)
			taken := r.take(t)
			r.writeResult(t, r.result()+"\n")
			return stopWith(t, r, nil, r.withFlags(cmdRelayChanges, taken.ResultDigest, "--fix", "F1", testPR))
		},
		fixprguard.StopResultRejected: func(t *testing.T) *testRun {
			r := newRelayRun(t)
			r.writeResult(t, r.result()+"\x01")
			return stopWith(t, r, prSteps(r.head), r.takeArgs(t))
		},
		fixprguard.StopSectionAmbiguous: func(t *testing.T) *testRun {
			return sectionWith(t, fixprguard.RelaySectionHeading+"\n\n"+fixprguard.RelaySectionHeading+"\n")
		},
		fixprguard.StopBodyTooLarge: func(t *testing.T) *testRun {
			return sectionWith(t, strings.Repeat("a\n", 32760))
		},
	}
}
