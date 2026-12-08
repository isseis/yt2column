//go:build test

package fixprguard

import (
	"errors"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/relayinputs"
)

// relayFixed is a relay fix whose F1 is committed by relay-finish.
type relayFixed struct {
	relayFix
	fix string
}

func newRelayFixed(t *testing.T) relayFixed {
	t.Helper()
	return newRelayFixedIn(t, newRelayRepo(t))
}

func newRelayFixedIn(t *testing.T, r relayRepo) relayFixed {
	t.Helper()
	f := newRelayFixIn(t, r)
	fixTestFile(f.r.testRepo)
	changes := f.mustChanges(t)
	result, _, err := f.finish(t, f.request(t, changes.JudgedSet, "", relayFixBody), buildCheckSteps()...)
	if err != nil || !result.Committed {
		t.Fatalf("RelayFinish = %+v, %v", result, err)
	}
	return relayFixed{relayFix: f, fix: result.Commit}
}

// replaceFix replaces the fix commit with one of the same tree and parent and
// message, checked out.
func (f relayFixed) replaceFix(message string) {
	tree := strings.TrimSpace(f.r.Git("rev-parse", f.fix+"^{tree}"))
	commit := strings.TrimSpace(f.r.Git("commit-tree", tree, "-p", f.r.head, "-m", strings.TrimSuffix(message, "\n")))
	f.r.Git("reset", "-q", "--hard", commit)
}

func (f relayFixed) record(t *testing.T, counts RelayCounts, fixed ...int) (RelayRecordResult, error) {
	t.Helper()
	w, _ := newTestWorktree(t, f.r.Dir, f.r.Home)
	return w.RelayRecord(t.Context(), RelayRecordRequest{PR: mustPR(t), Token: f.prompt.Token, ResultDigest: f.digest, Counts: counts, Fixed: fixed})
}

// TestCheckFixMessageSize: a body file of maxTextFileBytes, which relay-finish
// accepts and stores with an LF added, is accepted; one byte more is not.
func TestCheckFixMessageSize(t *testing.T) {
	t.Parallel()
	prompt, err := ParseRelayPromptID("relay-0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	findings := []FindingIndex{{Number: 1}}
	for _, tc := range []struct {
		name string
		size int
		ok   bool
	}{{"at_limit", maxTextFileBytes, true}, {"over_limit", maxTextFileBytes + 1, false}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := "F1: " + strings.Repeat("x", tc.size-len("F1: "))
			message := pinnedMessage(RelayCommitSubject(mustPR(t), prompt), body).text
			if _, err := checkFixMessage(message, mustPR(t), prompt, findings); (err == nil) != tc.ok {
				t.Errorf("checkFixMessage = %v, want ok %t", err, tc.ok)
			}
		})
	}
}

// TestCheckFixMessageOverLimitNotScanned: a stored body over the limit made
// of many distinct F<n> lines is refused before its lines are read, so the
// refusal does not grow with the square of the lines (fixCommitNumbers
// compares each number with the ones before it).
func TestCheckFixMessageOverLimitNotScanned(t *testing.T) {
	t.Parallel()
	prompt, err := ParseRelayPromptID("relay-0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	var body strings.Builder
	for n := 1; body.Len() <= 48*maxTextFileBytes; n++ {
		body.WriteString("F" + strconv.Itoa(n) + ": x\n")
	}
	message := RelayCommitSubject(mustPR(t), prompt) + "\n\n" + body.String()
	done := make(chan error, 1)
	go func() {
		_, err := checkFixMessage(message, mustPR(t), prompt, nil)
		done <- err
	}()
	select {
	case err := <-done:
		if _, ok := errors.AsType[*GitStateError](err); !ok {
			t.Errorf("checkFixMessage = %v, want a GitStateError", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("checkFixMessage read the lines of a body over the limit")
	}
}

// noFix moves HEAD back to the prompt's head, as in a run that fixed nothing.
func noFix(_ *testing.T, f relayFixed) { f.r.Git("reset", "-q", "--hard", f.r.head) }

// oneNecessary counts the one finding of the accepted result.
var oneNecessary = RelayCounts{Necessary: 1}

func TestRelayRecordCommits(t *testing.T) {
	t.Parallel()
	f := newRelayFixed(t)
	result, err := f.record(t, oneNecessary, 1)
	if err != nil || !result.Committed {
		t.Fatalf("RelayRecord = %+v, %v", result, err)
	}
	_, message, _ := strings.Cut(f.r.Git("cat-file", "commit", result.Commit), "\n\n")
	want := RelayRecordSubject(f.prompt.PromptID) + "\n\n" + RelayRecordPrefix + "run " + f.r.base[:12] + ".." + f.r.head[:12] +
		" (prompt " + f.prompt.PromptID.String() + "; kind code; reviewer Gemini; author different; cross-check different;" +
		" necessary 1, optional 0, rejected 0, unverified 0, malformed 0; fixed F1)\n"
	if message != want {
		t.Errorf("message = %q, want %q", message, want)
	}
	if parent := strings.TrimSpace(f.r.Git("rev-parse", result.Commit+"^")); parent != f.fix {
		t.Errorf("parent = %s, want the fix commit", parent)
	}
	if f.r.Git("rev-parse", result.Commit+"^{tree}") != f.r.Git("rev-parse", f.fix+"^{tree}") {
		t.Error("the record commit changed the tree")
	}
}

// TestRelayRecordLine: the comparisons take the strongest of several models
// in the order same, incomparable, different, and none without one; the
// kinds join with '+' and the fixed findings sort.
func TestRelayRecordLine(t *testing.T) {
	t.Parallel()
	id, err := ParseRelayPromptID("relay-0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	model := func(f relayinputs.Family) relayModel { return relayModel{family: f} }
	a, o, g := model(relayinputs.FamilyAnthropic), model(relayinputs.FamilyOther), model(relayinputs.FamilyGemini)
	base, head := strings.Repeat("a", 40), strings.Repeat("b", 40)
	for _, tc := range []struct {
		name          string
		authors       []relayModel
		crossChecks   []relayModel
		author, cross string
	}{
		{"none", nil, nil, "none", "none"},
		{"different", []relayModel{a}, []relayModel{a, a}, "different", "different"},
		{"incomparable_over_different", []relayModel{a, o}, []relayModel{o}, "incomparable", "incomparable"},
		{"same_over_incomparable", []relayModel{o, g}, []relayModel{a, g}, "same", "same"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := relayChecked{
				values: relayValues{
					prompt: id, rng: relayinputs.CommitRange{Base: base, Head: head},
					kinds:   []relayinputs.PRKind{relayinputs.PRKindCode, relayinputs.PRKindInstructions},
					authors: tc.authors, crossChecks: tc.crossChecks,
				},
				result: relayResult{family: relayinputs.FamilyGemini, malformed: []int{4}},
			}
			got := relayRecordLine(c, RelayCounts{Necessary: 1, Optional: 2, Rejected: 3, Unverified: 4}, []int{3, 1})
			want := RelayRecordPrefix + "run aaaaaaaaaaaa..bbbbbbbbbbbb (prompt relay-0123456789abcdef; kind code+instructions; reviewer Gemini; author " +
				tc.author + "; cross-check " + tc.cross + "; necessary 1, optional 2, rejected 3, unverified 4, malformed 1; fixed F1,F3)"
			if got != want {
				t.Errorf("line = %q, want %q", got, want)
			}
		})
	}
}

// TestRelayRecordMessageRefusesMention calls the message check directly: every
// value of a line RelayRecord builds has a fixed form, so no end-to-end call
// can carry a mention.
func TestRelayRecordMessageRefusesMention(t *testing.T) {
	t.Parallel()
	id, err := ParseRelayPromptID("relay-0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := relayRecordMessage(id, RelayRecordPrefix+"run x"); err != nil {
		t.Errorf("relayRecordMessage = %v", err)
	}
	for _, mention := range RejectedMentions() {
		if _, err := relayRecordMessage(id, RelayRecordPrefix+"run "+strings.ToUpper(mention)); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("relayRecordMessage(%s) = %v, want ErrInvalidInput", mention, err)
		}
	}
}

// TestRelayRecordRefuses: counts that do not sum to the findings, fixed
// findings that are not the fix commit's, a change in the work tree or the
// index, and a handoff file that changed stop before the commit.
func TestRelayRecordRefuses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, f relayFixed)
		counts RelayCounts
		fixed  []int
		want   error
	}{
		{"counts_short", nil, RelayCounts{}, []int{1}, ErrInvalidInput},
		{"counts_over", nil, RelayCounts{Necessary: 1, Rejected: 1}, []int{1}, ErrInvalidInput},
		// Refused before git: HEAD at the prompt's head would stop them as
		// head-drift otherwise.
		{"counts_negative", noFix, RelayCounts{Necessary: 2, Optional: -1}, []int{1}, ErrInvalidInput},
		{"fixed_other", nil, oneNecessary, []int{2}, ErrInvalidInput},
		{"fixed_more", nil, oneNecessary, []int{1, 2}, ErrInvalidInput},
		{"fixed_none", noFix, oneNecessary, nil, ErrInvalidInput},
		{"work_tree", func(_ *testing.T, f relayFixed) { f.r.Write(testFile, "dirty\n") }, oneNecessary, []int{1}, ErrDirtyWorkTree},
		{"index", func(_ *testing.T, f relayFixed) {
			f.r.Write(testFile, "staged\n")
			f.r.Git("add", testFile)
		}, oneNecessary, []int{1}, ErrDirtyWorkTree},
		{"prompt_changed", func(t *testing.T, f relayFixed) {
			name := filepath.Join(f.r.Dir, f.prompt.PromptFile)
			writeFile(t, name, readTestFile(t, name)+"\n")
		}, oneNecessary, []int{1}, ErrPromptChanged},
		{"result_changed", func(t *testing.T, f relayFixed) { f.writeResult(t, f.validResult()+"\n") }, oneNecessary, []int{1}, ErrResultChanged},
		{"no_fix_commit", noFix, oneNecessary, []int{1}, ErrHeadDrift},
		// A fix commit relay-finish did not make: its body breaks the body
		// rules, or its subject names another prompt.
		{"fix_by_hand", func(t *testing.T, f relayFixed) {
			f.replaceFix(RelayCommitSubject(mustPR(t), f.prompt.PromptID) + "\n\nF1: x\nCloses #12\n")
		}, oneNecessary, []int{1}, ErrGitStateChanged},
		{"other_prompt_fix", func(t *testing.T, f relayFixed) {
			other, err := ParseRelayPromptID("relay-0123456789abcdef")
			if err != nil {
				t.Fatal(err)
			}
			f.replaceFix(RelayCommitSubject(mustPR(t), other) + "\n\n" + relayFixBody)
		}, oneNecessary, []int{1}, ErrGitStateChanged},
		// An F<n> line for a number the result file has no finding of.
		{"fix_not_a_finding", func(t *testing.T, f relayFixed) {
			f.replaceFix(RelayCommitSubject(mustPR(t), f.prompt.PromptID) + "\n\nF2: x\n")
		}, oneNecessary, []int{2}, ErrGitStateChanged},
		// Bodies relay-finish's file rules refuse: not UTF-8, and over the
		// size limit.
		// git rewrites a message that is not UTF-8 as Latin-1, unless the
		// commit declares another encoding.
		{"fix_not_utf8", func(t *testing.T, f relayFixed) {
			tree := strings.TrimSpace(f.r.Git("rev-parse", f.fix+"^{tree}"))
			message := RelayCommitSubject(mustPR(t), f.prompt.PromptID) + "\n\nF1: x\xff"
			commit := strings.TrimSpace(f.r.Git("-c", "i18n.commitEncoding=latin1", "commit-tree", tree, "-p", f.r.head, "-m", message))
			f.r.Git("reset", "-q", "--hard", commit)
		}, oneNecessary, []int{1}, ErrGitStateChanged},
		{"fix_too_large", func(t *testing.T, f relayFixed) {
			f.replaceFix(RelayCommitSubject(mustPR(t), f.prompt.PromptID) + "\n\nF1: " + strings.Repeat("x", maxTextFileBytes) + "\n")
		}, oneNecessary, []int{1}, ErrGitStateChanged},
		// No F<n> line: relay-finish never makes a fix commit without a fix.
		{"fix_without_fix_line", func(t *testing.T, f relayFixed) {
			f.replaceFix(RelayCommitSubject(mustPR(t), f.prompt.PromptID) + "\n\nEditorial correction: x\n")
		}, oneNecessary, []int{1}, ErrGitStateChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newRelayFixed(t)
			if tc.change != nil {
				tc.change(t, f)
			}
			head := f.r.Head()
			_, err := f.record(t, tc.counts, tc.fixed...)
			if !errors.Is(err, tc.want) {
				t.Errorf("RelayRecord = %v, want %v", err, tc.want)
			}
			if f.r.Head() != head {
				t.Error("HEAD moved")
			}
		})
	}
}

// TestRelayRecordAfterCommitIsStateChanged: hooks in place before the prompt
// that act on the record commit only (rewrite its message, amend its tree,
// switch the branch) stop relay-record with git-state-changed, never with
// head-drift or wrong-branch.
func TestRelayRecordAfterCommitIsStateChanged(t *testing.T) {
	t.Parallel()
	const onRecord = "git log -1 --format=%s | grep -q '^chore: record' || exit 0\n"
	for _, tc := range []struct {
		name, hook, script string
	}{
		{"message_rewritten", "commit-msg", "grep -q '^chore: record' \"$1\" || exit 0\nprintf 'Signed-off-by: hook\\n' >> \"$1\"\n"},
		{"tree_amended", "post-commit", "[ -n \"$AMENDED\" ] && exit 0\n" + onRecord + "printf 'x\\n' > " + testFile + "\nAMENDED=1 git commit -q -a --amend --no-edit\n"},
		{"branch_switched", "post-commit", onRecord + "git switch -q -c moved\n"},
		// The same tree and message on another parent (the prompt's head).
		{"parent_changed", "post-commit", "[ -n \"$MOVED\" ] && exit 0\n" + onRecord +
			"git cat-file commit HEAD | sed '1,/^$/d' > .git/record-message\n" +
			"c=$(git commit-tree HEAD^{tree} -p HEAD~2 -F .git/record-message)\nMOVED=1 git reset -q --soft \"$c\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRelayRepo(t)
			r.WriteHook(tc.hook, tc.script)
			f := newRelayFixedIn(t, r)
			_, err := f.record(t, oneNecessary, 1)
			if !errors.Is(err, ErrGitStateChanged) || errors.Is(err, ErrHeadDrift) || errors.Is(err, ErrWrongBranch) {
				t.Errorf("RelayRecord = %v, want git-state-changed only", err)
			}
		})
	}
}

// TestCountsFit: the counts must sum to the number of findings, each taken
// from what is left, so counts whose int sum overflows to it do not fit.
func TestCountsFit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		c    RelayCounts
		n    int
		want bool
	}{
		{"fits", RelayCounts{Necessary: 1, Optional: 2, Rejected: 3, Unverified: 4}, 10, true},
		{"none", RelayCounts{}, 0, true},
		{"short", RelayCounts{Necessary: 1}, 2, false},
		{"over", RelayCounts{Necessary: 3}, 2, false},
		{"negative", RelayCounts{Necessary: 2, Optional: -1}, 1, false},
		{"overflow", RelayCounts{Necessary: math.MaxInt, Optional: math.MaxInt, Rejected: 3}, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := countsFit(tc.c, tc.n); got != tc.want {
				t.Errorf("countsFit = %t, want %t", got, tc.want)
			}
		})
	}
}
