//go:build test

package fixprguard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cmdrunnertestutil "github.com/isseis/yt2column/internal/cmdrunner/testutil"
)

// relayFix is a relay take whose result file holds the accepted result (one
// finding, F1, on testFile), with its digest.
type relayFix struct {
	relayTake
	digest string
}

func newRelayFix(t *testing.T) relayFix {
	t.Helper()
	return newRelayFixIn(t, newRelayRepo(t))
}

func newRelayFixIn(t *testing.T, r relayRepo) relayFix {
	t.Helper()
	return newRelayFixWith(t, r, relayTake.validResult)
}

// newRelayFixWith makes the prompt in r and takes the result content gives
// with relay-take, so the take record is the take's.
func newRelayFixWith(t *testing.T, r relayRepo, content func(relayTake) string) relayFix {
	t.Helper()
	k := newRelayTakeIn(t, r)
	k.writeResult(t, content(k))
	res, _, err := k.run(t, ghSteps(openPRJSON(k.r))...)
	if err != nil {
		t.Fatalf("RelayTake: %v", err)
	}
	return relayFix{relayTake: k, digest: res.ResultDigest}
}

func (f relayFix) changes(t *testing.T, fixes ...int) (RelayChanges, error) {
	t.Helper()
	w, _ := newTestWorktree(t, f.r.Dir, f.r.Home)
	return w.RelayChanges(t.Context(), RelayChangesRequest{PR: mustPR(t), Token: f.prompt.Token, ResultDigest: f.digest, Fix: fixes})
}

// mustChanges runs relay-changes for F1 and fails on an error.
func (f relayFix) mustChanges(t *testing.T) RelayChanges {
	t.Helper()
	changes, err := f.changes(t, 1)
	if err != nil {
		t.Fatalf("RelayChanges: %v", err)
	}
	return changes
}

// request is relay-finish's request for F1 with judged, accept, and body.
func (f relayFix) request(t *testing.T, judged, accept JudgedSetID, body string) RelayFinishRequest {
	t.Helper()
	return RelayFinishRequest{
		PR: mustPR(t), Token: f.prompt.Token, ResultDigest: f.digest, Fix: []int{1},
		JudgedSet: judged, AcceptExecution: accept, MessageFile: writeTextFile(t, body),
	}
}

func (f relayFix) finish(t *testing.T, req RelayFinishRequest, steps ...cmdrunnertestutil.Step) (FinishResult, *gitRouter, error) {
	t.Helper()
	w, router := newTestWorktree(t, f.r.Dir, f.r.Home, steps...)
	result, err := w.RelayFinish(t.Context(), req)
	return result, router, err
}

const relayFixBody = "F1: reworded the note\n"

// ranMake reports whether any make target ran.
func ranMake(calls []string) bool {
	return slices.ContainsFunc(calls, func(c string) bool { return strings.HasPrefix(c, makeCommand+" ") })
}

func TestRelayFinishCommits(t *testing.T) {
	t.Parallel()
	f := newRelayFix(t)
	fixTestFile(f.r.testRepo)
	changes := f.mustChanges(t)
	if changes.Changes != 1 || len(changes.Confirm) != 0 {
		t.Fatalf("RelayChanges = %+v", changes)
	}
	body := relayFixBody + correction + "\n"
	result, _, err := f.finish(t, f.request(t, changes.JudgedSet, "", body), buildCheckSteps()...)
	if err != nil || !result.Committed {
		t.Fatalf("RelayFinish = %+v, %v", result, err)
	}
	_, message, _ := strings.Cut(f.r.Git("cat-file", "commit", result.Commit), "\n\n")
	if want := RelayCommitSubject(mustPR(t), f.prompt.PromptID) + "\n\n" + body; message != want {
		t.Errorf("message = %q, want %q", message, want)
	}
	if parent := strings.TrimSpace(f.r.Git("rev-parse", result.Commit+"^")); parent != f.r.head {
		t.Errorf("parent = %s, want the prompt head", parent)
	}
}

// TestRelayConfirmChanges: a change outside the fixed findings' paths, to an
// execution-related file, or of another kind is to be confirmed; README.en.md
// is not when a fixed finding names README.md.
func TestRelayConfirmChanges(t *testing.T) {
	t.Parallel()
	at := func(path string) FindingIndex { return FindingIndex{Number: 1, Kind: LocationFile, Path: path} }
	for _, tc := range []struct {
		name    string
		change  change
		fixed   []FindingIndex
		confirm bool
	}{
		{"in_path", change{path: testFile, kind: ChangeModify}, []FindingIndex{at(testFile)}, false},
		{"in_path_lines", change{path: testFile, kind: ChangeDelete}, []FindingIndex{{Number: 1, Kind: LocationFileLines, Path: testFile, Start: 1, End: 2}}, false},
		{"outside_path", change{path: "docs/other.md", kind: ChangeModify}, []FindingIndex{at(testFile)}, true},
		{"pr_body_finding", change{path: testFile, kind: ChangeModify}, []FindingIndex{{Number: 1, Kind: LocationPRBody}}, true},
		{"readme_translation", change{path: readmeTranslationPath, kind: ChangeModify}, []FindingIndex{at(readmePath)}, false},
		{"translation_without_readme", change{path: readmeTranslationPath, kind: ChangeModify}, []FindingIndex{at(testFile)}, true},
		{"execution_related", change{path: "Makefile", kind: ChangeModify}, []FindingIndex{at("Makefile")}, true},
		{"other_kind", change{path: testFile, kind: ChangeOther}, []FindingIndex{at(testFile)}, true},
		{"add_in_path", change{path: "docs/new.md", kind: ChangeAdd}, []FindingIndex{at("docs/new.md")}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := relayConfirmChanges([]change{tc.change}, tc.fixed)
			if (len(got) == 1) != tc.confirm {
				t.Errorf("confirm = %+v, want %t", got, tc.confirm)
			}
		})
	}
}

func TestCheckRelayCommitBody(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		body  string
		fixes []int
		ok    bool
	}{
		{"one_fix", "F1: fixed\n", []int{1}, true},
		{"two_fixes_and_correction", "F1: a\nF3: b\nF1: c\n" + correction + "\n", []int{1, 3}, true},
		{"no_trailing_lf", "F1: fixed", []int{1}, true},
		{"missing_fix", "F1: a\n", []int{1, 2}, false},
		{"fix_not_listed", "F1: a\nF2: b\n", []int{1}, false},
		{"empty_description", "F1:  \n", []int{1}, false},
		{"empty_correction", "Editorial correction:  \n", []int{1}, false},
		{"empty_line", "F1: a\n\nF1: b\n", []int{1}, false},
		{"record_line", "F1: a\n" + RelayRecordPrefix + "run 0123456789ab..0123456789ab (prompt x)\n", []int{1}, false},
		{"trailer", "F1: a\nSigned-off-by: someone\n", []int{1}, false},
		{"leading_zero", "F01: a\n", []int{1}, false},
		{"tab", "F1: a\tb\n", []int{1}, false},
		{"cr", "F1: a\r\n", []int{1}, false},
		{"format_character", "F1: a\u200bb\n", []int{1}, false},
		{"at_sign", "F1: thanks someone@example\n", []int{1}, false},
		{"less_than", "F1: a <b>\n", []int{1}, false},
		{"closes_issue", "F1: closes #12\n", []int{1}, false},
		{"fixes_issue_repo", "F1: Fixed owner/repo#12\n", []int{1}, false},
		{"resolves_issue", "F1: resolves #3\n", []int{1}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := checkRelayCommitBody(tc.body, tc.fixes)
			if (err == nil) != tc.ok || (err != nil && !errors.Is(err, ErrInvalidInput)) {
				t.Errorf("checkRelayCommitBody = %v, want ok %t", err, tc.ok)
			}
		})
	}
}

// TestRelayFinishRefusesBeforeMake: a rejected message, an accept-execution
// that does not match, and a fix number that is no finding's stop before any
// make target, and nothing is committed.
// TestRelayJudgedSetIDBindsFixes: the judged set's identifier changes with
// the fixed findings and with the result file's digest, so a confirmation of
// the changes judged for one set of them, or for the same numbers of another
// result file, is not one for another; the order of the numbers does not
// matter.
func TestRelayJudgedSetIDBindsFixes(t *testing.T) {
	t.Parallel()
	changes := []change{{path: "a.md", kind: ChangeModify, mode: "100644", digest: "d"}}
	digest, other := strings.Repeat("a", 64), strings.Repeat("b", 64)
	if relayJudgedSetID(changes, []int{1, 2}, digest) == relayJudgedSetID(changes, []int{1}, digest) {
		t.Error("the identifier does not change with the fixed findings")
	}
	if relayJudgedSetID(changes, []int{1}, digest) == relayJudgedSetID(changes, []int{1}, other) {
		t.Error("the identifier does not change with the result digest")
	}
	if relayJudgedSetID(changes, []int{2, 1}, digest) != relayJudgedSetID(changes, []int{1, 2}, digest) {
		t.Error("the identifier depends on the order of the fixed findings")
	}
}

func TestRelayFinishRefusesBeforeMake(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		edit func(r *testRepo)
		req  func(t *testing.T, f relayFix, c RelayChanges) RelayFinishRequest
	}{
		{"rejected_message", fixTestFile, func(t *testing.T, f relayFix, c RelayChanges) RelayFinishRequest {
			return f.request(t, c.JudgedSet, "", "F1: closes #1\n")
		}},
		{"accept_when_nothing_to_confirm", fixTestFile, func(t *testing.T, f relayFix, c RelayChanges) RelayFinishRequest {
			return f.request(t, c.JudgedSet, c.JudgedSet, relayFixBody)
		}},
		{"no_accept_when_to_confirm", outsideAndFix, func(t *testing.T, f relayFix, c RelayChanges) RelayFinishRequest {
			return f.request(t, c.JudgedSet, "", relayFixBody)
		}},
		{"accept_of_another_set", outsideAndFix, func(t *testing.T, f relayFix, c RelayChanges) RelayFinishRequest {
			return f.request(t, c.JudgedSet, JudgedSetID(strings.Repeat("0", 64)), relayFixBody)
		}},
		{"fix_not_a_finding", fixTestFile, func(t *testing.T, f relayFix, c RelayChanges) RelayFinishRequest {
			req := f.request(t, c.JudgedSet, "", "F2: x\n")
			req.Fix = []int{2}
			return req
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newRelayFix(t)
			tc.edit(f.r.testRepo)
			changes := f.mustChanges(t)
			_, router, err := f.finish(t, tc.req(t, f, changes))
			if !errors.Is(err, ErrInvalidInput) {
				t.Errorf("RelayFinish = %v, want ErrInvalidInput", err)
			}
			if ranMake(router.Calls) {
				t.Errorf("ran a build check: %v", router.Calls)
			}
			if f.r.Head() != f.r.head {
				t.Errorf("HEAD moved")
			}
		})
	}
}

// outsideAndFix fixes testFile and changes a file no finding names.
func outsideAndFix(r *testRepo) {
	fixTestFile(r)
	r.Write("docs/other.md", "other\n")
}

func TestRelayFinishAcceptsConfirmed(t *testing.T) {
	t.Parallel()
	f := newRelayFix(t)
	outsideAndFix(f.r.testRepo)
	changes := f.mustChanges(t)
	if changes.Changes != 2 || len(changes.Confirm) != 1 || changes.Confirm[0].Path != "docs/other.md" {
		t.Fatalf("RelayChanges = %+v", changes)
	}
	result, _, err := f.finish(t, f.request(t, changes.JudgedSet, changes.JudgedSet, relayFixBody), buildCheckSteps()...)
	if err != nil || !result.Committed {
		t.Fatalf("RelayFinish = %+v, %v", result, err)
	}
}

// twoFindings is a result file with F1 on .gitignore and F2 on path.
func twoFindings(path string) func(relayTake) string {
	return func(k relayTake) string {
		finding := func(n int, location string) string {
			return fmt.Sprintf("\n### F%d\nLocation: %s\nProblem: p\nIntroduced: this-pr\nHarm: h\nVerification: v\nSeverity: medium\n", n, location)
		}
		return k.header("gemini-3-pro") + finding(1, ".gitignore") + finding(2, path)
	}
}

// TestRelayChangesKeepsTakeFindings: the findings relay-take judged stay as
// it judged them when the fix changes the ignore rules: a finding on a path
// the fix makes ignored can still be fixed, and one on a tracked path that
// was ignored at the take stays malformed after the fix stops ignoring it.
// Without the take record, relay-changes stops on a finding that is no
// longer well-formed.
func TestRelayChangesKeepsTakeFindings(t *testing.T) {
	t.Parallel()
	t.Run("fix_ignores_a_finding", func(t *testing.T) {
		t.Parallel()
		f := newRelayFixWith(t, newRelayRepo(t), twoFindings(testFile))
		f.r.Write(".gitignore", "build/\n/"+testFile+"\n")
		fixTestFile(f.r.testRepo)
		changes, err := f.changes(t, 1, 2)
		if err != nil || changes.Changes != 2 {
			t.Fatalf("RelayChanges = %+v, %v", changes, err)
		}
		take := relayTakeRecord(f.prompt.PromptID)
		if err := os.Remove(filepath.Join(f.r.Dir, ".git", take)); err != nil {
			t.Fatal(err)
		}
		if _, err := f.changes(t, 1, 2); !errors.Is(err, ErrResultChanged) {
			t.Errorf("RelayChanges without the take record = %v, want ErrResultChanged", err)
		}
	})
	t.Run("fix_stops_ignoring_a_finding", func(t *testing.T) {
		t.Parallel()
		r := newRelayRepo(t)
		const ignored = "docs/example.txt"
		r.Write(".gitignore", "build/\n*.txt\n")
		r.Write(ignored, "x\n")
		r.Git("add", "-f", ignored)
		r.CommitAll("track an ignored file")
		r.Git("push", "-q", testRemote, testBranch)
		r.head = r.Head()
		f := newRelayFixWith(t, r, twoFindings(ignored))
		f.r.Write(".gitignore", "build/\n")
		f.r.Write(ignored, "fixed\n")
		if _, err := f.changes(t, 2); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("RelayChanges for the finding malformed at the take = %v, want ErrInvalidInput", err)
		}
		if _, err := f.changes(t, 1); err != nil {
			t.Errorf("RelayChanges for the well-formed finding = %v", err)
		}
	})
}

// TestReadRelayTakeRecord: the take record is read only in the form
// relay-take writes, for the digest the caller passes.
func TestReadRelayTakeRecord(t *testing.T) {
	t.Parallel()
	f := newRelayFix(t)
	name := filepath.Join(f.r.Dir, ".git", relayTakeRecord(f.prompt.PromptID))
	other := strings.Repeat("0", 64)
	for _, tc := range []struct {
		name    string
		content string
		want    []int
		ok      bool
	}{
		{"none", f.digest + "\n\n", nil, true},
		{"two", f.digest + "\n2,5\n", []int{2, 5}, true},
		{"other_digest", other + "\n\n", nil, false},
		{"unsorted", f.digest + "\n5,2\n", nil, false},
		{"repeated", f.digest + "\n2,2\n", nil, false},
		{"leading_zero", f.digest + "\n02\n", nil, false},
		{"zero", f.digest + "\n0\n", nil, false},
		{"over_max", f.digest + "\n31\n", nil, false},
		{"no_final_lf", f.digest + "\n2", nil, false},
		{"extra_line", f.digest + "\n2\n\n", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeFile(t, name, tc.content)
			w, _ := newTestWorktree(t, f.r.Dir, f.r.Home)
			got, err := w.readRelayTakeRecord(f.prompt.PromptID, f.digest)
			if tc.ok != (err == nil) || (err != nil && !errors.Is(err, ErrResultChanged)) || !slices.Equal(got, tc.want) {
				t.Errorf("readRelayTakeRecord = %v, %v; want %v, ok %t", got, err, tc.want, tc.ok)
			}
		})
	}
}

func TestRelayChangesRefusesFix(t *testing.T) {
	t.Parallel()
	f := newRelayFix(t)
	fixTestFile(f.r.testRepo)
	for _, fixes := range [][]int{nil, {2}, {1, 1}, {0}} {
		if _, err := f.changes(t, fixes...); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("RelayChanges(%v) = %v, want ErrInvalidInput", fixes, err)
		}
	}
}

// TestRelayChangesRemoteBehindPrompt: a push target that was behind the
// prompt's head already at the prompt stops relay-changes, before a fix
// commit is made that relay-record would refuse.
func TestRelayChangesRemoteBehindPrompt(t *testing.T) {
	t.Parallel()
	r := newRelayRepo(t)
	r.gitIn(r.Remote, "update-ref", headsPrefix+testBranch, r.base)
	f := newRelayFixIn(t, r)
	fixTestFile(f.r.testRepo)
	if _, err := f.changes(t, 1); !errors.Is(err, ErrHeadDrift) {
		t.Errorf("RelayChanges = %v, want ErrHeadDrift", err)
	}
}

func TestRelayFinishBuildChecksFail(t *testing.T) {
	t.Parallel()
	f := newRelayFix(t)
	fixTestFile(f.r.testRepo)
	changes := f.mustChanges(t)
	_, _, err := f.finish(t, f.request(t, changes.JudgedSet, "", relayFixBody),
		makeStep(StageFmt, nil), makeStep(StageTest, func() error { return errors.New("tests failed") }))
	if !errors.Is(err, ErrBuildChecksFailed) {
		t.Errorf("RelayFinish = %v, want ErrBuildChecksFailed", err)
	}
	if f.r.Head() != f.r.head {
		t.Errorf("HEAD moved")
	}
}

// TestRelayFinishEmptyChanges: with nothing changed, relay-finish stops
// instead of succeeding without a commit, and runs no make target.
func TestRelayFinishEmptyChanges(t *testing.T) {
	t.Parallel()
	f := newRelayFix(t)
	changes := f.mustChanges(t)
	if changes.Changes != 0 {
		t.Fatalf("RelayChanges = %+v", changes)
	}
	result, router, err := f.finish(t, f.request(t, changes.JudgedSet, "", relayFixBody))
	if !errors.Is(err, ErrInvalidInput) || result.Committed {
		t.Errorf("RelayFinish = %+v, %v; want ErrInvalidInput", result, err)
	}
	if ranMake(router.Calls) {
		t.Errorf("ran a build check: %v", router.Calls)
	}
}

func TestRelayFinishResultChanged(t *testing.T) {
	t.Parallel()
	f := newRelayFix(t)
	fixTestFile(f.r.testRepo)
	changes := f.mustChanges(t)
	f.writeResult(t, f.validResult()+"\n")
	if _, err := f.changes(t, 1); !errors.Is(err, ErrResultChanged) {
		t.Errorf("RelayChanges = %v, want ErrResultChanged", err)
	}
	_, router, err := f.finish(t, f.request(t, changes.JudgedSet, "", relayFixBody))
	if !errors.Is(err, ErrResultChanged) || ranMake(router.Calls) {
		t.Errorf("RelayFinish = %v (calls %v), want ErrResultChanged before make", err, router.Calls)
	}
}

func TestRelayFinishJudgedSetChanged(t *testing.T) {
	t.Parallel()
	f := newRelayFix(t)
	fixTestFile(f.r.testRepo)
	changes := f.mustChanges(t)
	f.r.Write(testFile, "fixed again\n")
	_, router, err := f.finish(t, f.request(t, changes.JudgedSet, "", relayFixBody))
	wantJudgedSetChanged(t, err)
	if ranMake(router.Calls) {
		t.Errorf("ran a build check: %v", router.Calls)
	}
}

// TestFinishRefusesRelayKind: Finish takes a round's request only.
func TestFinishRefusesRelayKind(t *testing.T) {
	t.Parallel()
	p := prepareRound(t, fixTestFile)
	id, err := ParseRelayPromptID("relay-0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	// A request RelayFinish would make, which commitMessage accepts: only
	// Finish's own refusal stops it.
	req := FinishRequest{PR: mustPR(t), BodyFile: writeTextFile(t, relayFixBody), Message: CommitMessageRelay, relay: relayCommit{prompt: id, fixes: []int{1}}}
	if _, err := commitMessage(req); err != nil {
		t.Fatalf("commitMessage = %v", err)
	}
	w, router := newTestWorktree(t, p.r.Dir, p.r.Home)
	_, err = w.Finish(t.Context(), p.base, p.judged, req)
	if !errors.Is(err, ErrInvalidInput) || ranMake(router.Calls) {
		t.Errorf("Finish = %v, want ErrInvalidInput before make", err)
	}
	p.wantNoCommit(t, p.base.head)
}

// TestRelayFinishAfterCommitIsStateChanged: a commit-msg hook that rewrites
// the message and a post-commit hook that switches the branch, both in place
// before the prompt, stop relay-finish with git-state-changed, never with
// head-drift or wrong-branch.
func TestRelayFinishAfterCommitIsStateChanged(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, hook, script string
	}{
		{"message_rewritten", "commit-msg", "printf 'Signed-off-by: hook\\n' >> \"$1\"\n"},
		{"branch_switched", "post-commit", "git switch -q -c moved\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRelayRepo(t)
			r.WriteHook(tc.hook, tc.script)
			f := newRelayFixIn(t, r)
			fixTestFile(f.r.testRepo)
			changes := f.mustChanges(t)
			_, _, err := f.finish(t, f.request(t, changes.JudgedSet, "", relayFixBody), buildCheckSteps()...)
			if !errors.Is(err, ErrGitStateChanged) || errors.Is(err, ErrHeadDrift) || errors.Is(err, ErrWrongBranch) {
				t.Errorf("RelayFinish = %v, want git-state-changed only", err)
			}
		})
	}
}

// TestRelayFinishStateChangedDuringMake: an ignored target file, an
// in-progress operation, or a replace ref made during make test stops
// relay-finish with git-state-changed before make lint, writes the prompt's
// stop record, and leaves /fixpr's stop record alone.
func TestRelayFinishStateChangedDuringMake(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, f relayFix)
		part   string
	}{
		{"ignored", func(_ *testing.T, f relayFix) { f.r.Write("build/x_test.go", "package x\n") }, PartIgnored},
		{"ops", func(t *testing.T, f relayFix) {
			writeFile(t, filepath.Join(f.r.Dir, ".git", "MERGE_HEAD"), f.r.head+"\n")
		}, PartOps},
		{"replace", func(_ *testing.T, f relayFix) { f.r.Git("update-ref", "refs/replace/"+f.r.base, f.r.head) }, PartReplace},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newRelayFix(t)
			fixTestFile(f.r.testRepo)
			changes := f.mustChanges(t)
			change := func() error {
				tc.change(t, f)
				return nil
			}
			_, _, err := f.finish(t, f.request(t, changes.JudgedSet, "", relayFixBody), makeStep(StageFmt, nil), makeStep(StageTest, change))
			wantStateParts(t, err, tc.part)
			if f.r.Head() != f.r.head {
				t.Errorf("HEAD moved")
			}
			gitDir := filepath.Join(f.r.Dir, ".git")
			if tc.part == PartIgnored {
				if _, err := os.Stat(filepath.Join(gitDir, relayRecords(f.prompt.PromptID).stop)); err != nil {
					t.Errorf("the prompt's stop record: %v", err)
				}
			}
			if _, err := os.Stat(filepath.Join(gitDir, ignoredStopRecord)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("wrote /fixpr's stop record: %v", err)
			}
		})
	}
}

// TestRelayHeadRules: relay-fixed takes a commit whose only parent is the
// baseline's commit; relay-recorded takes an empty commit on such a commit,
// the rule's commit when it names one, and the baseline's commit only when
// the rule allows it. Both return the rule's remote and refuse a rule
// without one.
func TestRelayHeadRules(t *testing.T) {
	t.Parallel()
	r := newRelayRepo(t)
	base := mustBaseline(t, r.Dir, r.Home)
	fixTestFile(r.testRepo)
	r.CommitAll("fix")
	fix := r.Head()
	r.Git("commit", "-q", "--allow-empty", "-m", "record")
	record := r.Head()
	r.Write(testFile, "more\n")
	r.CommitAll("second fix")
	second := r.Head()
	tree := func(c string) string { return strings.TrimSpace(r.Git("rev-parse", c+"^{tree}")) }
	commitTree := func(tree string, parents ...string) string {
		args := []string{"commit-tree", tree, "-m", "x"}
		for _, p := range parents {
			args = append(args, "-p", p)
		}
		return strings.TrimSpace(r.Git(args...))
	}
	merge := commitTree(tree(fix), r.head, fix)
	treeChanged := commitTree(tree(r.head), fix)
	remote := r.head
	for _, tc := range []struct {
		name    string
		head    string
		rule    headRule
		commits int
		// want is nil for a head the rule accepts.
		want error
	}{
		{"fixed", fix, headRule{kind: headRelayFixed, remote: remote}, 1, nil},
		{"fixed_is_anchor", r.head, headRule{kind: headRelayFixed, remote: remote}, 0, ErrGitStateChanged},
		{"fixed_two_commits", record, headRule{kind: headRelayFixed, remote: remote}, 0, ErrGitStateChanged},
		{"fixed_merge", merge, headRule{kind: headRelayFixed, remote: remote}, 0, ErrGitStateChanged},
		{"fixed_no_remote", fix, headRule{kind: headRelayFixed}, 0, ErrInvalidInput},
		{"recorded", record, headRule{kind: headRelayRecorded, remote: remote}, 2, nil},
		{"recorded_named", record, headRule{kind: headRelayRecorded, commit: record, remote: remote}, 2, nil},
		{"recorded_other_named", record, headRule{kind: headRelayRecorded, commit: fix, remote: remote}, 0, ErrGitStateChanged},
		{"recorded_tree_changed", treeChanged, headRule{kind: headRelayRecorded, remote: remote}, 0, ErrGitStateChanged},
		{"recorded_on_record", second, headRule{kind: headRelayRecorded, remote: remote}, 0, ErrGitStateChanged},
		{"recorded_is_fix", fix, headRule{kind: headRelayRecorded, remote: remote}, 0, ErrGitStateChanged},
		{"recorded_anchor_allowed", r.head, headRule{kind: headRelayRecorded, remote: remote, orAnchor: true}, 0, nil},
		{"recorded_anchor_refused", r.head, headRule{kind: headRelayRecorded, remote: remote}, 0, ErrGitStateChanged},
		{"recorded_no_remote", record, headRule{kind: headRelayRecorded}, 0, ErrInvalidInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w, _ := newTestWorktree(t, r.Dir, r.Home)
			commits, wantRemote, err := headChecks[tc.rule.kind](w, t.Context(), base, tc.head, tc.rule)
			if !errors.Is(err, tc.want) {
				t.Fatalf("check = %v, want %v", err, tc.want)
			}
			if tc.want == nil && (commits != tc.commits || wantRemote != remote) {
				t.Errorf("check = %d, %s; want %d, %s", commits, wantRemote, tc.commits, remote)
			}
		})
	}
}
