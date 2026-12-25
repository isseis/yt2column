//go:build test

package fixprguard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cmdrunnertestutil "github.com/isseis/yt2column/internal/cmdrunner/testutil"
)

// relayRecorded is a relay fix with its record commit made, not pushed.
type relayRecorded struct {
	relayFixed
	record string
}

func newRelayRecorded(t *testing.T) relayRecorded {
	t.Helper()
	f := newRelayFixed(t)
	result, err := f.record(t, oneNecessary, 1)
	if err != nil {
		t.Fatalf("RelayRecord: %v", err)
	}
	return relayRecorded{relayFixed: f, record: result.Commit}
}

// forgeRecord replaces the record commit with one of the same tree and
// parent whose message is edit of the record's, checked out.
func (f *relayRecorded) forgeRecord(t *testing.T, edit func(string) string) {
	t.Helper()
	_, message, _ := strings.Cut(f.r.Git("cat-file", "commit", f.record), "\n\n")
	edited := edit(message)
	if edited == message {
		t.Fatal("forgeRecord: the edit changed nothing")
	}
	tree := strings.TrimSpace(f.r.Git("rev-parse", f.fix+"^{tree}"))
	f.record = strings.TrimSpace(f.r.Git("commit-tree", tree, "-p", f.fix, "-m", strings.TrimSuffix(edited, "\n")))
	f.r.Git("reset", "-q", "--hard", f.record)
}

// relayGH is a fake gh answering steps, and the fake to read its calls from.
func relayGH(t *testing.T, steps ...cmdrunnertestutil.Step) (*GitHub, *cmdrunnertestutil.Fake) {
	t.Helper()
	fake := cmdrunnertestutil.New(t, steps...)
	g, err := NewGitHubWithoutReviewer(fake)
	if err != nil {
		t.Fatal(err)
	}
	return g, fake
}

func relayArg(t *testing.T) RelayPRArg {
	t.Helper()
	arg, err := ParseRelayPRArg(testPR)
	if err != nil {
		t.Fatal(err)
	}
	return arg
}

// prAt is gh pr view's open PR with its head at head.
func prAt(head string) string { return relayPRJSON("OPEN", "main", testBranch, head, false) }

func (f relayFix) push(t *testing.T, commit string, steps ...cmdrunnertestutil.Step) (PushResult, error) {
	t.Helper()
	g, _ := relayGH(t, steps...)
	w, _ := newTestWorktree(t, f.r.Dir, f.r.Home)
	return w.RelayPush(t.Context(), g, RelayPushRequest{PR: relayArg(t), Token: f.prompt.Token, ResultDigest: f.digest, Commit: commit})
}

// sectionRequest is relay-section's request with the section text text, no
// correction, expecting expect.
func (f relayFix) sectionRequest(t *testing.T, text, expect string, check bool) RelaySectionRequest {
	t.Helper()
	return RelaySectionRequest{
		PR: relayArg(t), Token: f.prompt.Token, ResultDigest: f.digest,
		SectionFile: writeTextFile(t, text), ExpectHead: expect, Check: check,
	}
}

func (f relayFix) section(t *testing.T, req RelaySectionRequest, steps ...cmdrunnertestutil.Step) (RelaySectionResult, *cmdrunnertestutil.Fake, error) {
	t.Helper()
	g, fake := relayGH(t, steps...)
	w, _ := newTestWorktree(t, f.r.Dir, f.r.Home)
	res, err := w.RelaySection(t.Context(), g, req)
	return res, fake, err
}

// sectionSteps are the gh calls of a section write: the PR, the body, and,
// when write, the edit.
func sectionSteps(t *testing.T, head, body string, write bool) []cmdrunnertestutil.Step {
	t.Helper()
	steps := append(ghSteps(prAt(head)), viewBodyStep(bodyResponse(t, body)))
	if write {
		steps = append(steps, appendStep())
	}
	return steps
}

// recordsLeft reports whether the prompt's begin record is in the git
// directory.
func (f relayFix) recordsLeft(t *testing.T) bool {
	t.Helper()
	return f.recordLeft(t, relayRecords(f.prompt.PromptID).begin)
}

// recordLeft reports whether the record file name is in the git directory.
func (f relayFix) recordLeft(t *testing.T, name string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(f.r.Dir, ".git", name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

// promptRecords names the prompt's three record files: begin, stop, and take.
func (f relayFix) promptRecords() []string {
	records := relayRecords(f.prompt.PromptID)
	return []string{records.begin, records.stop, relayTakeRecord(f.prompt.PromptID)}
}

// wantRecords checks that each of the prompt's record files is left when
// left is true and gone otherwise.
func (f relayFix) wantRecords(t *testing.T, when string, left bool) {
	t.Helper()
	for _, name := range f.promptRecords() {
		if f.recordLeft(t, name) != left {
			t.Errorf("%s: record %s left %t, want %t", when, name, !left, left)
		}
	}
}

const sectionText = "- reviewer: `gemini-3-pro`\n"

func TestRelayPushThenSection(t *testing.T) {
	t.Parallel()
	f := newRelayRecorded(t)
	// A record of another prompt, which the write must leave.
	other := filepath.Join(f.r.Dir, ".git", relayRecordPrefix+"relay-0123456789abcdef"+relayBeginSuffix)
	writeFile(t, other, "x")
	// A stop record of this prompt, as an earlier stop leaves one.
	writeFile(t, filepath.Join(f.r.Dir, ".git", relayRecords(f.prompt.PromptID).stop), "x")
	f.wantRecords(t, "before", true)
	if _, _, err := f.section(t, f.sectionRequest(t, sectionText, f.r.head, true), sectionSteps(t, f.r.head, "intro\n", false)...); err != nil {
		t.Fatalf("RelaySection --check before the push: %v", err)
	}
	f.wantRecords(t, "after --check", true)
	result, err := f.push(t, f.record, ghSteps(prAt(f.r.head))...)
	if err != nil || !result.Pushed || f.r.RemoteHead() != f.record {
		t.Fatalf("RelayPush = %+v, %v; remote at %s", result, err, f.r.RemoteHead())
	}
	f.wantRecords(t, "after the push", true)
	res, fake, err := f.section(t, f.sectionRequest(t, sectionText, f.record, false), sectionSteps(t, f.record, "intro\n", true)...)
	if err != nil || !res.Written {
		t.Fatalf("RelaySection = %+v, %v", res, err)
	}
	want := "intro\n\n" + RelaySectionHeading + "\n\n### " + f.prompt.PromptID.String() + "\n\n" + sectionText
	if got := string(fake.Stdin[len(fake.Stdin)-1]); got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	f.wantRecords(t, "after the write", false)
	if !f.recordLeft(t, relayBaselineName(f.prompt.PromptID)) {
		t.Error("the baseline record was removed")
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("another prompt's record: %v", err)
	}
}

// TestRelaySectionWithoutFix: a run that fixed nothing writes with HEAD and
// the expected head at the prompt's head, after which the same token takes the
// result again.
func TestRelaySectionWithoutFix(t *testing.T) {
	t.Parallel()
	f := newRelayFix(t)
	res, _, err := f.section(t, f.sectionRequest(t, sectionText, f.r.head, false), sectionSteps(t, f.r.head, "", true)...)
	if err != nil || !res.Written || f.recordsLeft(t) {
		t.Errorf("RelaySection = %+v, %v; records left %t", res, err, f.recordsLeft(t))
	}
	if _, _, err := f.run(t, ghSteps(openPRJSON(f.r))...); err != nil {
		t.Errorf("RelayTake after the section: %v", err)
	}
}

// TestRelaySectionRecordsUnreachable: when the git directory cannot be found
// after the description is written, the records' removal fails as git's
// failure (exit 1, git-failed), not as the caller's input (exit 2).
func TestRelaySectionRecordsUnreachable(t *testing.T) {
	t.Parallel()
	f := newRelayFix(t)
	steps := sectionSteps(t, f.r.head, "", true)
	steps[len(steps)-1].Effect = func() error {
		return os.Rename(filepath.Join(f.r.Dir, ".git"), filepath.Join(f.r.Dir, "moved-git"))
	}
	_, _, err := f.section(t, f.sectionRequest(t, sectionText, f.r.head, false), steps...)
	if !errors.Is(err, ErrGitFailed) || errors.Is(err, ErrInvalidInput) {
		t.Errorf("RelaySection = %v, want ErrGitFailed alone", err)
	}
}

// TestRelaySectionExpectHead: the expected head is the prompt's head or
// HEAD's record commit, a write with HEAD a record commit expects it, and the
// push target must be at it; a wrong one stops before gh runs, so the
// description is never written before the push.
func TestRelaySectionExpectHead(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		expect func(f relayRecorded) string
		check  bool
	}{
		{"write_before_push", func(f relayRecorded) string { return f.r.head }, false},
		{"record_not_pushed", func(f relayRecorded) string { return f.record }, true},
		{"fix_commit", func(f relayRecorded) string { return f.fix }, true},
		{"other_commit", func(f relayRecorded) string { return f.r.base }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newRelayRecorded(t)
			_, _, err := f.section(t, f.sectionRequest(t, sectionText, tc.expect(f), tc.check))
			if !errors.Is(err, ErrHeadDrift) {
				t.Errorf("RelaySection = %v, want ErrHeadDrift", err)
			}
			if !f.recordsLeft(t) {
				t.Error("the prompt's records were removed")
			}
		})
	}
}

// TestRelaySectionOtherPromptRecord: with HEAD at a record commit that is
// not this prompt's (another prompt's on the same head), relay-section --check stops
// before gh, and the prompt's records stay.
func TestRelaySectionOtherPromptRecord(t *testing.T) {
	t.Parallel()
	f := newRelayRecorded(t)
	other, err := ParseRelayPromptID("relay-0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	f.forgeRecord(t, func(m string) string {
		return strings.ReplaceAll(m, f.prompt.PromptID.String(), other.String())
	})
	_, _, err = f.section(t, f.sectionRequest(t, sectionText, f.r.head, true))
	if !errors.Is(err, ErrGitStateChanged) {
		t.Errorf("RelaySection = %v, want ErrGitStateChanged", err)
	}
	if !f.recordsLeft(t) {
		t.Error("the prompt's records were removed")
	}
}

// TestRelaySectionCheckHeadMoved: with --check expecting the prompt's head,
// a HEAD that moves to a record commit while gh runs (here one of another
// prompt, whose messages were never checked) stops the check with head-drift
// instead of passing it.
func TestRelaySectionCheckHeadMoved(t *testing.T) {
	t.Parallel()
	f := newRelayRecorded(t)
	other, err := ParseRelayPromptID("relay-0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	f.forgeRecord(t, func(m string) string {
		return strings.ReplaceAll(m, f.prompt.PromptID.String(), other.String())
	})
	forged := f.record
	f.r.Git("reset", "-q", "--hard", f.r.head)
	steps := sectionSteps(t, f.r.head, "intro\n", false)
	steps[len(steps)-1].Effect = func() error {
		f.r.Git("reset", "-q", "--hard", forged)
		return nil
	}
	if _, _, err := f.section(t, f.sectionRequest(t, sectionText, f.r.head, true), steps...); !errors.Is(err, ErrHeadDrift) {
		t.Errorf("RelaySection --check = %v, want ErrHeadDrift", err)
	}
}

// TestRelayPushChecks: a commit that is not the record commit, a record
// commit whose tree differs, a push target or a GitHub head that moved, and a
// result file that changed stop the push; the remote stays.
func TestRelayPushChecks(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		setup  func(t *testing.T, f *relayRecorded) []cmdrunnertestutil.Step
		commit func(f relayRecorded) string
		want   error
	}{
		{"fix_commit", func(_ *testing.T, f *relayRecorded) []cmdrunnertestutil.Step {
			f.r.Git("reset", "-q", "--hard", f.fix)
			return nil
		}, func(f relayRecorded) string { return f.fix }, ErrHeadDrift},
		{"other_commit_named", nil, func(f relayRecorded) string { return f.fix }, ErrHeadDrift},
		{"tree_differs", func(_ *testing.T, f *relayRecorded) []cmdrunnertestutil.Step {
			tree := strings.TrimSpace(f.r.Git("rev-parse", f.r.head+"^{tree}"))
			f.record = strings.TrimSpace(f.r.Git("commit-tree", tree, "-p", f.fix, "-m", "record"))
			f.r.Git("reset", "-q", "--soft", f.record)
			f.r.Git("reset", "-q", "--hard")
			return nil
		}, func(f relayRecorded) string { return f.record }, ErrHeadDrift},
		{"remote_moved", func(_ *testing.T, f *relayRecorded) []cmdrunnertestutil.Step {
			f.r.gitIn(f.r.Remote, "update-ref", headsPrefix+testBranch, f.r.base)
			return nil
		}, func(f relayRecorded) string { return f.record }, ErrHeadDrift},
		{"github_head_moved", func(_ *testing.T, f *relayRecorded) []cmdrunnertestutil.Step {
			return ghSteps(prAt(f.r.base))
		}, func(f relayRecorded) string { return f.record }, ErrHeadDrift},
		// Commits of the right shape whose messages relay-finish and
		// relay-record did not write.
		{"record_message_forged", func(_ *testing.T, f *relayRecorded) []cmdrunnertestutil.Step {
			tree := strings.TrimSpace(f.r.Git("rev-parse", f.fix+"^{tree}"))
			f.record = strings.TrimSpace(f.r.Git("commit-tree", tree, "-p", f.fix, "-m", RelayRecordSubject(f.prompt.PromptID)))
			f.r.Git("reset", "-q", "--hard", f.record)
			return nil
		}, func(f relayRecorded) string { return f.record }, ErrGitStateChanged},
		{"record_fixed_differs", func(t *testing.T, f *relayRecorded) []cmdrunnertestutil.Step {
			f.forgeRecord(t, func(m string) string { return strings.Replace(m, "fixed F1)", "fixed F2)", 1) })
			return nil
		}, func(f relayRecorded) string { return f.record }, ErrGitStateChanged},
		{"record_line_altered", func(t *testing.T, f *relayRecorded) []cmdrunnertestutil.Step {
			f.forgeRecord(t, func(m string) string { return strings.Replace(m, "; fixed", "; Closes #12; fixed", 1) })
			return nil
		}, func(f relayRecorded) string { return f.record }, ErrGitStateChanged},
		// Values of the line the tool rebuilds, and declared counts that no
		// longer fit the findings.
		{"record_malformed_altered", func(t *testing.T, f *relayRecorded) []cmdrunnertestutil.Step {
			f.forgeRecord(t, func(m string) string { return strings.Replace(m, ", malformed 0;", ", malformed 1;", 1) })
			return nil
		}, func(f relayRecorded) string { return f.record }, ErrGitStateChanged},
		{"record_counts_altered", func(t *testing.T, f *relayRecorded) []cmdrunnertestutil.Step {
			f.forgeRecord(t, func(m string) string {
				return strings.Replace(m, "necessary 1, optional 0", "necessary 1, optional 1", 1)
			})
			return nil
		}, func(f relayRecorded) string { return f.record }, ErrGitStateChanged},
		{"fix_message_forged", func(t *testing.T, f *relayRecorded) []cmdrunnertestutil.Step {
			tree := strings.TrimSpace(f.r.Git("rev-parse", f.fix+"^{tree}"))
			subject := RelayCommitSubject(mustPR(t), f.prompt.PromptID)
			fix := strings.TrimSpace(f.r.Git("commit-tree", tree, "-p", f.r.head, "-m", subject+"\n\nF1: x\nCloses #12"))
			_, message, _ := strings.Cut(f.r.Git("cat-file", "commit", f.record), "\n\n")
			f.record = strings.TrimSpace(f.r.Git("commit-tree", tree, "-p", fix, "-m", strings.TrimSuffix(message, "\n")))
			f.r.Git("reset", "-q", "--hard", f.record)
			return nil
		}, func(f relayRecorded) string { return f.record }, ErrGitStateChanged},
		// A pair in the tools' forms whose fixed finding is not a finding of
		// the result file, which relay-record refuses.
		{"fix_not_a_finding", func(t *testing.T, f *relayRecorded) []cmdrunnertestutil.Step {
			tree := strings.TrimSpace(f.r.Git("rev-parse", f.fix+"^{tree}"))
			subject := RelayCommitSubject(mustPR(t), f.prompt.PromptID)
			f.fix = strings.TrimSpace(f.r.Git("commit-tree", tree, "-p", f.r.head, "-m", subject+"\n\nF2: x"))
			f.forgeRecord(t, func(m string) string { return strings.Replace(m, "fixed F1)", "fixed F2)", 1) })
			return nil
		}, func(f relayRecorded) string { return f.record }, ErrGitStateChanged},
		{"result_changed", func(t *testing.T, f *relayRecorded) []cmdrunnertestutil.Step {
			f.writeResult(t, f.validResult()+"\n")
			return nil
		}, func(f relayRecorded) string { return f.record }, ErrResultChanged},
		// A change while gh answers: only the comparison after gh sees it.
		{"config_changed_while_gh", func(_ *testing.T, f *relayRecorded) []cmdrunnertestutil.Step {
			steps := ghSteps(prAt(f.r.head))
			steps[len(steps)-1].Effect = func() error { f.r.Git("config", "core.pager", "cat"); return nil }
			return steps
		}, func(f relayRecorded) string { return f.record }, ErrGitStateChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newRelayRecorded(t)
			var steps []cmdrunnertestutil.Step
			if tc.setup != nil {
				steps = tc.setup(t, &f)
			}
			remote := f.r.RemoteHead()
			_, err := f.push(t, tc.commit(f), steps...)
			if !errors.Is(err, tc.want) {
				t.Errorf("RelayPush = %v, want %v", err, tc.want)
			}
			if f.r.RemoteHead() != remote {
				t.Error("the remote moved")
			}
		})
	}
}

// TestRelayPRConditionsStop: a closed PR, one on another base, and one from
// another repository stop relay-push, relay-section, and relay-section
// --check; the fake has no push target change and no pr edit step, so either
// would fail the test.
func TestRelayPRConditionsStop(t *testing.T) {
	t.Parallel()
	for _, pr := range []struct {
		name string
		json func(head string) string
		want error
	}{
		{"closed", func(h string) string { return relayPRJSON("CLOSED", "main", testBranch, h, false) }, ErrPRClosed},
		{"base_not_main", func(h string) string { return relayPRJSON("OPEN", "dev", testBranch, h, false) }, ErrBaseNotMain},
		{"cross_repository", func(h string) string { return relayPRJSON("OPEN", "main", testBranch, h, true) }, ErrCrossRepository},
	} {
		for _, call := range []string{"push", "section", "check"} {
			t.Run(pr.name+"/"+call, func(t *testing.T) {
				t.Parallel()
				f := newRelayRecorded(t)
				var err error
				switch call {
				case "push":
					_, err = f.push(t, f.record, ghSteps(pr.json(f.r.head))...)
				case "section":
					f.r.Git("reset", "-q", "--hard", f.r.head)
					_, _, err = f.section(t, f.sectionRequest(t, sectionText, f.r.head, false), ghSteps(pr.json(f.r.head))...)
				default:
					_, _, err = f.section(t, f.sectionRequest(t, sectionText, f.r.head, true), ghSteps(pr.json(f.r.head))...)
				}
				if !errors.Is(err, pr.want) {
					t.Errorf("%s = %v, want %v", call, err, pr.want)
				}
				if f.r.RemoteHead() != f.r.head || !f.recordsLeft(t) {
					t.Error("pushed or removed the records")
				}
			})
		}
	}
}

// TestRelaySectionStops: the result file changed (for a write and a check),
// a mention in the current description, a result over the size, a section
// text that opens a code block (refused before the write), a description the
// section's rules read as ambiguous, and a failed write stop with the
// prompt's records kept.
func TestRelaySectionStops(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		text  string
		check bool
		steps func(t *testing.T, f relayFix) []cmdrunnertestutil.Step
		edit  func(t *testing.T, f relayFix)
		want  error
	}{
		{
			"result_changed", sectionText, false, func(*testing.T, relayFix) []cmdrunnertestutil.Step { return nil },
			func(t *testing.T, f relayFix) { f.writeResult(t, f.validResult()+"\n") }, ErrResultChanged,
		},
		{
			"result_changed_check", sectionText, true, func(*testing.T, relayFix) []cmdrunnertestutil.Step { return nil },
			func(t *testing.T, f relayFix) { f.writeResult(t, f.validResult()+"\n") }, ErrResultChanged,
		},
		{
			"result_missing", sectionText, false, func(*testing.T, relayFix) []cmdrunnertestutil.Step { return nil },
			func(t *testing.T, f relayFix) {
				if err := os.Remove(filepath.Join(f.r.Dir, f.prompt.ResultFile)); err != nil {
					t.Fatal(err)
				}
			}, ErrMissingFile,
		},
		{"current_body_mention", sectionText, true, func(t *testing.T, f relayFix) []cmdrunnertestutil.Step {
			return sectionSteps(t, f.r.head, "ping @CodeRabbitAI\n", false)
		}, nil, ErrCurrentBodyMention},
		// The mention is in the subsection the edit replaces, so the body to
		// write no longer holds it: only the check of the current body stops.
		{"current_body_mention_replaced", sectionText, true, func(t *testing.T, f relayFix) []cmdrunnertestutil.Step {
			body := RelaySectionHeading + "\n\n" + relaySubheadingPrefix + f.prompt.PromptID.String() + "\n\nping @CodeRabbitAI\n"
			return sectionSteps(t, f.r.head, body, false)
		}, nil, ErrCurrentBodyMention},
		{"body_too_large", sectionText, true, func(t *testing.T, f relayFix) []cmdrunnertestutil.Step {
			return sectionSteps(t, f.r.head, strings.Repeat("x", maxTextFileBytes-10), false)
		}, nil, ErrBodyTooLarge},
		{"text_opens_code_block", "```\nunclosed\n", true, func(*testing.T, relayFix) []cmdrunnertestutil.Step { return nil }, nil, ErrInvalidInput},
		{"body_ambiguous", sectionText, true, func(t *testing.T, f relayFix) []cmdrunnertestutil.Step {
			return sectionSteps(t, f.r.head, "intro\n<!--\n```\n-->\n", false)
		}, nil, ErrSectionAmbiguous},
		// A change while gh reads the body: only the comparison after gh sees
		// it, and the fake has no pr edit step.
		{"config_changed_while_gh", sectionText, false, func(t *testing.T, f relayFix) []cmdrunnertestutil.Step {
			steps := sectionSteps(t, f.r.head, "intro\n", false)
			steps[len(steps)-1].Effect = func() error { f.r.Git("config", "core.pager", "cat"); return nil }
			return steps
		}, nil, ErrGitStateChanged},
		{"write_fails", sectionText, false, func(t *testing.T, f relayFix) []cmdrunnertestutil.Step {
			steps := sectionSteps(t, f.r.head, "intro\n", true)
			steps[len(steps)-1].Err = errors.New("network")
			return steps
		}, nil, ErrResponseRejected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newRelayFix(t)
			if tc.edit != nil {
				tc.edit(t, f)
			}
			// A text other than sectionText that is to reach the write must
			// pass the checks before it, so only the check after the edit can
			// stop it.
			if tc.text != sectionText && !errors.Is(tc.want, ErrInvalidInput) {
				if _, err := readSectionFile(writeTextFile(t, tc.text)); err != nil {
					t.Fatalf("the text fails the checks before the write: %v", err)
				}
			}
			_, _, err := f.section(t, f.sectionRequest(t, tc.text, f.r.head, tc.check), tc.steps(t, f)...)
			if !errors.Is(err, tc.want) {
				t.Errorf("RelaySection = %v, want %v", err, tc.want)
			}
			if !f.recordsLeft(t) {
				t.Error("the prompt's records were removed")
			}
		})
	}
}

// TestRelaySectionCheckWritesNothing: --check runs every check, gh pr edit
// included in none, and keeps the records.
func TestRelaySectionCheckWritesNothing(t *testing.T) {
	t.Parallel()
	f := newRelayFix(t)
	res, _, err := f.section(t, f.sectionRequest(t, sectionText, f.r.head, true), sectionSteps(t, f.r.head, "intro\n", false)...)
	if err != nil || res.Written || !f.recordsLeft(t) {
		t.Errorf("RelaySection --check = %+v, %v", res, err)
	}
}

func TestReadSectionFile(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		text string
		ok   bool
	}{
		{"plain", "- a\n- b `code`\n\ntext\n", true},
		{"at_sign", "a@b\n", false},
		{"less_than", "a <!-- b -->\n", false},
		// Every rejected mention starts with '@', so the '@' rule refuses it
		// before the mention check; this row pins that the text is refused.
		{"mention", "ping CODEX\n@codex\n", false},
		{"closing_keyword", "Closes #3\n", false},
		{"heading_first", "# Title\n", false},
		{"heading_later", "a\n### F1\n", false},
		{"heading_no_space", "a\n#tag\n", false},
		{"heading_indented", "a\n ## x\n", false},
		{"hash_indented", "a\n   #tag\n", false},
		{"setext_equals", "a\n===\n", false},
		{"setext_dashes", "a\n--- \n", false},
		{"list_item", "- a\n-- b\n", true},
		{"tab", "a\tb\n", false},
		{"cr", "a\r\n", false},
		{"closed_fence", "```\nx\n```\n", true},
		// A fence left open would pair with one after the section.
		{"open_fence", "a\n```\nx\n", false},
		{"indented_fence", "- a\n   ```\n   x\n   ```\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := readSectionFile(writeTextFile(t, tc.text))
			if (err == nil) != tc.ok || (err != nil && !errors.Is(err, ErrInvalidInput)) {
				t.Errorf("readSectionFile = %v, want ok %t", err, tc.ok)
			}
		})
	}
}

// TestRelaySectionFilesRejected: a section file or a correction file that
// fails the rules stops before git and gh run.
func TestRelaySectionFilesRejected(t *testing.T) {
	t.Parallel()
	f := newRelayFix(t)
	// run calls RelaySection with no gh step scripted, so a gh call fails
	// the test, and checks that no git ran.
	run := func(name string, req RelaySectionRequest) {
		g, _ := relayGH(t)
		w, router := newTestWorktree(t, f.r.Dir, f.r.Home)
		if _, err := w.RelaySection(t.Context(), g, req); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: %v", name, err)
		}
		if len(router.Calls) != 0 {
			t.Errorf("%s: git ran: %v", name, router.Calls)
		}
	}
	for _, bad := range []string{"a@b\n", "## x\n"} {
		run("section file "+bad, f.sectionRequest(t, bad, f.r.head, true))
		req := f.sectionRequest(t, sectionText, f.r.head, true)
		req.CorrectionFile = writeTextFile(t, bad)
		run("correction file "+bad, req)
	}
}

func TestRelaySectionEdit(t *testing.T) {
	t.Parallel()
	id, err := ParseRelayPromptID("relay-0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	const (
		h     = RelaySectionHeading
		sub   = "### relay-0123456789abcdef\n\nnew\n"
		other = "### relay-fedcba9876543210\n\nother\n"
		corr  = "Correction: a.\n"
	)
	for _, tc := range []struct {
		name, body, correction, want string
	}{
		{"empty_body", "", "", h + "\n\n" + sub},
		{"no_section", "intro", "", "intro\n\n" + h + "\n\n" + sub},
		{"no_section_correction", "intro\n", corr, "intro\n\n" + corr + "\n" + h + "\n\n" + sub},
		{"section_other_sub", "intro\n\n" + h + "\n\n" + other, "", "intro\n\n" + h + "\n\n" + other + "\n" + sub},
		{"section_then_heading", h + "\n\n" + other + "## Next\nkeep\n", "", h + "\n\n" + other + "\n" + sub + "\n## Next\nkeep\n"},
		{"section_ends_at_level_one", h + "\n" + other + "# Top\n", "", h + "\n" + other + "\n" + sub + "\n# Top\n"},
		{
			"replace", "a\n\n" + h + "\n\n### relay-0123456789abcdef\n\nold\nold2\n\n" + other + "tail", "",
			"a\n\n" + h + "\n\n" + sub + "\n" + other + "tail",
		},
		{"replace_last", h + "\n\n" + other + "\n### relay-0123456789abcdef\nold", "", h + "\n\n" + other + "\n" + sub},
		{
			"crlf", "a\r\n\r\n" + h + "\r\n\r\n### relay-0123456789abcdef\r\n\r\nold\r\n\r\n## Next\r\n", "",
			"a\r\n\r\n" + h + "\r\n\r\n" + sub + "\n## Next\r\n",
		},
		// A thematic break after an empty line, and "#tag", are no heading.
		{"thematic_break", h + "\n\n" + other + "\n---\n#tag\n", "", h + "\n\n" + other + "\n---\n#tag\n\n" + sub},
		{"heading_in_code_block", "```\n" + h + "\n```\n", "", "```\n" + h + "\n```\n\n" + h + "\n\n" + sub},
		{"sub_in_code_block", h + "\n\n```\n### relay-0123456789abcdef\n```\n", "", h + "\n\n```\n### relay-0123456789abcdef\n```\n\n" + sub},
		{"correction_before_section", "intro\n\n" + h + "\n\n" + other, corr, "intro\n\n" + corr + "\n" + h + "\n\n" + other + "\n" + sub},
		{"correction_present", "intro\n\n" + corr + "\n" + h + "\n\n" + sub, corr, "intro\n\n" + corr + "\n" + h + "\n\n" + sub},
		{"correction_present_crlf", "Correction: a.\r\n\r\n" + h + "\r\n\r\n" + other, corr, "Correction: a.\r\n\r\n" + h + "\r\n\r\n" + other + "\n" + sub},
		// endLine writes the paragraph without its trailing empty lines, so
		// the paragraph is found again on a retry.
		{"correction_trailing_blank", "intro\n\n" + corr + "\n" + h + "\n\n" + sub, corr + "\n\n", "intro\n\n" + corr + "\n" + h + "\n\n" + sub},
		// Lines CommonMark reads as no closing fence and no heading of
		// levels 1 to 3.
		{"tilde_in_backtick_block", h + "\n\n```\n~~~\n```\n", "", h + "\n\n```\n~~~\n```\n\n" + sub},
		{"longer_close", h + "\n\n```\nx\n`````\n", "", h + "\n\n```\nx\n`````\n\n" + sub},
		{"level_four", h + "\n\n" + other + "#### note\n", "", h + "\n\n" + other + "#### note\n\n" + sub},
		// HTML blocks that end before a line the rules read.
		{"html_comment_one_line", "<!-- note -->\n```\nx\n```\n", "", "<!-- note -->\n```\nx\n```\n\n" + h + "\n\n" + sub},
		{"html_comment_lines", "<!--\nnote\n-->\n```\nx\n```\n", "", "<!--\nnote\n-->\n```\nx\n```\n\n" + h + "\n\n" + sub},
		{"html_block_then_empty", "<details>\nx\n</details>\n\n```\ny\n```\n", "", "<details>\nx\n</details>\n\n```\ny\n```\n\n" + h + "\n\n" + sub},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := relaySectionEdit(tc.body, id, "new\n", tc.correction)
			if err != nil || got != tc.want {
				t.Errorf("relaySectionEdit = %q, %v\nwant %q", got, err, tc.want)
			}
		})
	}
	for _, tc := range []struct{ name, body, text string }{
		{"two_sections", h + "\n" + h + "\n", "new\n"},
		{"two_sections_apart", h + "\n## B\n" + h + "\n", "new\n"},
		{"two_subs", h + "\n### relay-0123456789abcdef\n### relay-0123456789abcdef\n", "new\n"},
		{"open_code_block", "```\nopen\n", "new\n"},
		{"open_tilde_block", h + "\n~~~~\n", "new\n"},
		{"text_opens_block", "intro\n", "```\n"},
		// Forms CommonMark reads as a heading that ends the section or as a
		// fence, which the strict rules would not.
		{"heading_tab", h + "\n" + other + "##\tOther\nuser\n", "new\n"},
		{"heading_indented", h + "\n" + other + " ## Other\nuser\n", "new\n"},
		{"heading_empty", h + "\n" + other + "##\nuser\n", "new\n"},
		{"setext", h + "\n" + other + "User\n====\n", "new\n"},
		{"indented_fence", " ```\n" + h + "\n ```\n", "new\n"},
		// A closing fence CommonMark reads and the strict rule does not, in
		// the subsection and before the section.
		{"close_trailing_space", h + "\n### relay-0123456789abcdef\n```go\nx\n``` \n## User\nkeep\n```sh\n```\n", "new\n"},
		{"close_indented", h + "\n### relay-0123456789abcdef\n```go\nx\n ```\n## User\nkeep\n```sh\n```\n", "new\n"},
		{"close_before_section", "```go\nx\n```\t\n\n" + h + "\n### relay-0123456789abcdef\n## Notes\n```sh\n```\n", "new\n"},
		// A backtick fence whose info string holds a backtick is inline code.
		{"inline_triple", h + "\n### relay-0123456789abcdef\n```a``` b\n## User\nkeep\n```sh\n```\n", "new\n"},
		{"h3_indented", h + "\n### relay-0123456789abcdef\nold\n ### Note\nkeep\n", "new\n"},
		{"h3_tab", h + "\n### relay-0123456789abcdef\nold\n###\tNote\nkeep\n", "new\n"},
		{"h3_empty", h + "\n### relay-0123456789abcdef\nold\n###\nkeep\n", "new\n"},
		{"sub_other_form", h + "\n### relay-0123456789abcdef ###\nold\n", "new\n"},
		{"section_trailing_space", h + " \nx\n", "new\n"},
		{"section_closing_hashes", h + " ##\nx\n", "new\n"},
		{"section_setext", "x\n\n" + strings.TrimPrefix(h, "## ") + "\n---\n", "new\n"},
		// A fence or a heading inside what CommonMark may read as an HTML
		// block, where it reads neither.
		{"html_comment_fence", h + "\n### relay-0123456789abcdef\nold\n<!--\n```\n-->\n## User\nkeep\n```go\nx\n```\n", "new\n"},
		{"html_block_fence", h + "\n### relay-0123456789abcdef\nold\n<details>\n```\n\n## User\n```\n", "new\n"},
		{"html_pre_across_empty", h + "\n### relay-0123456789abcdef\n<pre>\n\n```\n</pre>\n## User\n```\n", "new\n"},
		{"html_before_section", "<!--\n" + h + "\n### relay-0123456789abcdef\n-->\n", "new\n"},
		// A line that may be a paragraph's text (an autolink) is followed by
		// a line that starts a pre block CommonMark reads across the empty
		// line, up to its end; and a "<!" line that may be text, met by the
		// line that starts a block ending before an empty line.
		{"html_pre_after_guess", "<https://example.com>\n<pre>\n\n" + h + "\n### relay-0123456789abcdef\nold\n</pre>\n", "new\n"},
		{"html_block_after_guess", "<!- x\n<div\nx>\n" + h + "\n### relay-0123456789abcdef\nold\n", "new\n"},
		// Every line inside a block is read for a start, since the tool's
		// end may come after CommonMark's: CommonMark ends a pre block at a
		// closing script tag and "<?>" on its own line, and a comment
		// started after that hides the heading up to "-->".
		{"html_pre_other_close", "intro\n\n<pre>\n</script>\n<!--\nx</pre>\n" + h + "\n\n### relay-aaaaaaaaaaaaaaaa\n## Other\n-->\nvisible\n", "new\n"},
		{"html_pi_one_line", "intro\n\n<?>\n<!--\nx ?>\n" + h + "\n\n### relay-aaaaaaaaaaaaaaaa\n## Other\n-->\nvisible\n", "new\n"},
		// The same holds inside a comment: a tag there is read for a start,
		// so the section appended after the pre block it may start, which
		// never ends, would be inside it.
		{"html_comment_with_tag", "<!--\n<pre>\n-->\n", "new\n"},
		// A CR alone ends a line in CommonMark.
		{"bare_cr", h + "\n### relay-0123456789abcdef\nnote\r## Other\rkeep\n", "new\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := relaySectionEdit(tc.body, id, tc.text, ""); !errors.Is(err, ErrSectionAmbiguous) {
				t.Errorf("relaySectionEdit = %v, want ErrSectionAmbiguous", err)
			}
		})
	}
}

func TestCheckExpectHead(t *testing.T) {
	t.Parallel()
	const prompt, record, other = "p", "r", "o"
	for _, tc := range []struct {
		head, expect string
		check, ok    bool
	}{
		{prompt, prompt, false, true},
		{prompt, prompt, true, true},
		{prompt, record, true, false},
		{record, record, false, true},
		{record, record, true, true},
		{record, prompt, true, true},
		{record, prompt, false, false},
		{record, other, true, false},
	} {
		t.Run(fmt.Sprintf("head_%s_expect_%s_check_%t", tc.head, tc.expect, tc.check), func(t *testing.T) {
			t.Parallel()
			err := checkExpectHead(prompt, tc.head, tc.expect, tc.check)
			if tc.ok && err != nil || !tc.ok && !errors.Is(err, ErrHeadDrift) {
				t.Errorf("checkExpectHead = %v, want ok %t (else head-drift)", err, tc.ok)
			}
		})
	}
}
