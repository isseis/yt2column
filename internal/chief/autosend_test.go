//go:build test && unix

package chief

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/privatefile"
)

// passingFacts returns the facts of an automatic send of /runplan 0001 after
// #42 for which every condition holds.
func passingFacts(t *testing.T) autoSendFacts {
	t.Helper()
	cmd, err := paneinput.NewRunplan(taskID(t, "0001"), paneinput.RouteRunplanHigh)
	if err != nil {
		t.Fatal(err)
	}
	return autoSendFacts{
		obs:           Observation{PR: 42, Worktree: "/w", Task: "0001", Branch: taskBranch},
		present:       true,
		state:         PRStateMerged,
		headRef:       taskBranch,
		remoteMatches: true,
		clean:         true,
		atMain:        true,
		head:          headBranch,
		branch:        nextBranch,
		next:          &Next{Kind: TaskNextRunplan, Command: &cmd, Text: "/runplan 0001"},
		autoSend:      AutoSendAuto,
	}
}

// TestAutoSendConditions takes facts for which every condition of the
// automatic send holds and breaks one condition at a time: each break must
// give a reason, so nothing is sent.
func TestAutoSendConditions(t *testing.T) {
	t.Parallel()
	if why := autoSendConditions(passingFacts(t)); len(why) != 0 {
		t.Fatalf("the passing facts give %v", why)
	}
	errRead := errors.New("read failed")
	cases := map[string]func(*autoSendFacts){
		"the carry ran out":                     func(f *autoSendFacts) { f.expired = true },
		"the workspace is gone":                 func(f *autoSendFacts) { f.present = false },
		"the PR is open":                        func(f *autoSendFacts) { f.state = PRStateOpen },
		"the PR is closed":                      func(f *autoSendFacts) { f.state = PRStateClosed },
		"the PR's state is unread":              func(f *autoSendFacts) { f.state = PRStateUnknown },
		"the PR's state cannot be read":         func(f *autoSendFacts) { f.stateErr = errRead },
		"the head branch is of another task":    func(f *autoSendFacts) { f.headRef = "user/0002-other-01" },
		"the head branch is no feature branch":  func(f *autoSendFacts) { f.headRef = "main" },
		"the fetch failed":                      func(f *autoSendFacts) { f.fetchFailed = true },
		"the remote cannot be read":             func(f *autoSendFacts) { f.remoteErr = errRead },
		"origin/main is not the remote's main":  func(f *autoSendFacts) { f.remoteMatches = false },
		"the git state cannot be read":          func(f *autoSendFacts) { f.gitErr = errRead },
		"the worktree is dirty":                 func(f *autoSendFacts) { f.clean = false },
		"commits beyond origin/main":            func(f *autoSendFacts) { f.ahead = 1 },
		"HEAD is not origin/main":               func(f *autoSendFacts) { f.atMain = false },
		"the merged branch is checked out":      func(f *autoSendFacts) { f.branch = taskBranch },
		"a branch of another task":              func(f *autoSendFacts) { f.branch = "user/0002-other-01" },
		"a branch of no task":                   func(f *autoSendFacts) { f.branch = "main" },
		"HEAD was not read":                     func(f *autoSendFacts) { f.head = headUnread },
		"detached, the report disagrees":        func(f *autoSendFacts) { f.head, f.detachedWhy = headDetached, "no report" },
		"detached, the next is not /runplan":    func(f *autoSendFacts) { f.head, f.next.Kind = headDetached, TaskNextMkplan },
		"an agent runs or waits":                func(f *autoSendFacts) { f.quietWhy = "an agent of the workspace is running" },
		"no next command":                       func(f *autoSendFacts) { f.next, f.nextWhy = nil, "no rule" },
		"the next is /mkreq":                    func(f *autoSendFacts) { f.next.Kind = TaskNextMkreq },
		"the next is /runpr":                    func(f *autoSendFacts) { f.next.Kind = TaskNextRunpr },
		"the next is the takeover":              func(f *autoSendFacts) { f.next.Kind = TaskNextRunplanTakeover },
		"the next has no route":                 func(f *autoSendFacts) { f.next.Command, f.next.Problem = nil, "no route" },
		"the plan PR holds":                     func(f *autoSendFacts) { f.autoSend = AutoSendHold },
		"the plan PR's field is unreadable":     func(f *autoSendFacts) { f.autoSend = AutoSendUnreadable },
		"already sent":                          func(f *autoSendFacts) { f.sent = true },
		"the automatic-send record is unread":   func(f *autoSendFacts) { f.sentErr = errRead },
		"a /runpr report disagrees":             func(f *autoSendFacts) { f.reportWhy = "the report says none" },
		"the workspace is stopped":              func(f *autoSendFacts) { f.stopped = true },
		"another send started during the round": func(f *autoSendFacts) { f.laterSend = true },
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			f := passingFacts(t)
			edit(&f)
			if why := autoSendConditions(f); len(why) == 0 {
				t.Error("the broken condition gave no reason")
			}
		})
	}
	t.Run("the task is complete", func(t *testing.T) {
		f := passingFacts(t)
		f.next, f.done = nil, true
		if why := autoSendConditions(f); !slices.Equal(why, []string{"the task is complete"}) {
			t.Errorf("a complete task gave %q", why)
		}
	})
	t.Run("the hold field is not read for /mkarch", func(t *testing.T) {
		f := passingFacts(t)
		f.next.Kind, f.autoSend = TaskNextMkarch, AutoSendHold
		if why := autoSendConditions(f); len(why) != 0 {
			t.Errorf("/mkarch gave %v", why)
		}
	})
	t.Run("detached for /runplan with an agreeing report", func(t *testing.T) {
		f := passingFacts(t)
		f.head, f.branch = headDetached, ""
		if why := autoSendConditions(f); len(why) != 0 {
			t.Errorf("a detached HEAD gave %v", why)
		}
	})
}

// The values of the merge worlds.
const (
	mainCommit   = "1111111111111111111111111111111111111111"
	nextBranch   = "user/0001-test-task-03"
	prStateLine  = "gh pr view 42 --json " + prStateFields
	prOpenJSON   = `{"headRefName":"user/0001-test-task-02","number":42,"state":"OPEN"}`
	prMergedJSON = `{"headRefName":"user/0001-test-task-02","number":42,"state":"MERGED"}`
)

// mergeWorld is a task workspace w1, with a Claude Code pane (p1) and an
// OpenCode pane (p2), whose branch has PR 42 open, and a started chief
// whose ticks a test runs around the PR's merge.
type mergeWorld struct {
	*sendWorld
	tree string
	deps Deps
}

func newMergeWorld(t *testing.T, docs fakeDocs) *mergeWorld {
	t.Helper()
	return newMergeWorldAt(t, docs, "")
}

// newMergeWorldAt is newMergeWorld with the worktree directory named tree
// ("" for the default name).
func newMergeWorldAt(t *testing.T, docs fakeDocs, tree string) *mergeWorld {
	t.Helper()
	return newMergeWorldWith(t, docs, tree, nil)
}

// newMergeWorldWith is newMergeWorldAt with extra run on the world before
// its replies are finished, to add more to it (nil for nothing).
func newMergeWorldWith(t *testing.T, docs fakeDocs, tree string, extra func(sw *sendWorld)) *mergeWorld {
	t.Helper()
	sw := newSendWorld(t)
	tree = sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, PRs: openPRJSON, Docs: &docs, Tree: tree}, "claude", "opencode")
	if extra != nil {
		extra(sw)
	}
	sw.git(sw.chiefTree, "rev-parse "+originMain, mainCommit+"\n")
	sw.git(sw.chiefTree, "ls-remote origin "+remoteMainRef, mainCommit+"\trefs/heads/main\n")
	sw.git(tree, "status --porcelain --untracked-files=all", "")
	sw.git(tree, "rev-list --count "+originMain+"..HEAD", "0\n")
	sw.git(tree, "rev-parse HEAD", mainCommit+"\n")
	sw.git(tree, "rev-parse "+originMain, mainCommit+"\n")
	sw.rec.replyIn(tree, prStateLine, []byte(prOpenJSON))
	mw := &mergeWorld{sendWorld: sw, tree: tree, deps: sw.finish()}
	if _, err := sw.store.Start(context.Background(), NewHerdr(mw.deps.Cmds), sw.owner(), sw.now); err != nil {
		t.Fatal(err)
	}
	return mw
}

// mkarchDocs are documents whose next command is /mkarch 0001, on Claude
// Code.
var mkarchDocs = fakeDocs{Dir: taskDir, Req: reqApproved}

// runplanDocs are documents whose next command is /runplan 0001 by the
// plan sample.
func runplanDocs(t *testing.T, plan string) fakeDocs {
	return fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved, Plan: planSample(t, plan)}
}

// merge makes PR 42 merged as /runpr leaves it: the worktree at origin/main
// on branch (detachedHead for none), and the OpenCode pane showing /runpr's
// report with next as its NEXT ("" keeps the sample's "none").
func (mw *mergeWorld) merge(branch, next string) {
	mw.t.Helper()
	mw.git(mw.tree, "rev-parse --abbrev-ref HEAD", branch+"\n")
	if branch != detachedHead {
		mw.rec.replyIn(mw.tree, "gh pr list --head "+branch+" --state open --json "+prListFields, []byte("[]"))
	}
	mw.rec.replyIn(mw.tree, prStateLine, []byte(prMergedJSON))
	mw.mu.Lock()
	defer mw.mu.Unlock()
	p := mw.byPane["w1:p2"]
	p.Status, p.screen = "done", runprReportScreen(mw.t, 42, next)
}

// unsupportedTree is a worktree directory name with a character the
// transcript rule does not cover.
const unsupportedTree = "tree_w1"

// claudeRunprContext returns _context.md with its routing table sending
// /runpr to Claude Code.
func claudeRunprContext(t *testing.T) []byte {
	t.Helper()
	row := "| `runpr` | `/runpr` | OpenCode | `" + openCodeModel + "` | `high` |"
	routed := strings.Replace(string(repoContext(t)), row, "| `runpr` | `/runpr` | Claude Code | `sonnet` | `medium` |", 1)
	if routed == string(repoContext(t)) {
		t.Fatal("the routing row to change was not found in _context.md")
	}
	return []byte(routed)
}

// failCreates returns a Store.beforeCreate hook that fails the creation of
// every record whose name starts with prefix.
func failCreates(prefix string) func(string) error {
	return func(name string) error {
		if strings.HasPrefix(name, prefix) {
			return errNoReply
		}
		return nil
	}
}

// newClaudeRunprWorld is a merge world whose routing table sends /runpr to
// Claude Code, so the /runpr pane is the Claude Code pane w1:p1.
func newClaudeRunprWorld(t *testing.T, docs fakeDocs, tree string) *mergeWorld {
	t.Helper()
	routed := claudeRunprContext(t)
	mw := newMergeWorldAt(t, docs, tree)
	mw.rec.reply("git show refs/remotes/origin/main:.claude/commands/_context.md", routed)
	return mw
}

// claudeRunprReport is the text of a /runpr report naming pr, with next as
// its NEXT ("" for no NEXT line).
func claudeRunprReport(pr int, next string) string {
	text := fmt.Sprintf("Merged PR #%d into main and deleted its branch.", pr)
	if next != "" {
		text += "\n\nNEXT: " + next
	}
	return text
}

// claudeTranscript replaces the transcript of the Claude Code pane w1:p1's
// session with lines after its first.
func (mw *mergeWorld) claudeTranscript(lines ...string) {
	mw.t.Helper()
	mw.mu.Lock()
	defer mw.mu.Unlock()
	mw.setTranscript(mw.byPane["w1:p1"], lines...)
}

// removeClaudeTranscript removes the transcript of w1:p1's session, which
// Herdr still reports.
func (mw *mergeWorld) removeClaudeTranscript() {
	mw.t.Helper()
	p := mw.byPane["w1:p1"]
	if err := os.Remove(mw.transcript(p, p.Session)); err != nil {
		mw.t.Fatal(err)
	}
}

// runprTranscript replaces w1:p1's transcript with a /runpr run of #42,
// with a PR record of #42, whose last report names pr with next as its NEXT
// ("" for none). The checks of the /runpr pane read the PR from the report
// alone, so a report naming another PR stops them though the record names
// #42.
func (mw *mergeWorld) runprTranscript(pr int, next string) {
	mw.t.Helper()
	mw.claudeTranscript(commandLine("/runpr 42"), prRecordLine(42), answerLine("msg_runpr", claudeRunprReport(pr, next)))
}

// screenOnlyReport makes w1:p1 show, on its screen alone, a Claude Code
// report naming #42 and /runplan 0001, while its transcript has no report.
// The screen is checked with the whole-screen NEXT reader and the PR
// reference pattern, which do not depend on the pane's agent.
func (mw *mergeWorld) screenOnlyReport() {
	mw.t.Helper()
	screen := claudeReportScreenNaming(mw.t, 42, "`/runplan 0001`")
	next, ok := readScreenNext(screen)
	if !ok || next.Kind != NextCommand || next.Command != NextCommandRunplan || !slices.Contains(appendPRReferences(nil, screen), 42) {
		mw.t.Fatalf("the screen names %+v, %v; want /runplan 0001 and #42", next, ok)
	}
	mw.byPane["w1:p1"].screen = screen
	mw.claudeTranscript()
}

// mergeClaude makes PR 42 merged as /runpr run in the Claude Code pane
// leaves it: the worktree at origin/main on branch, the OpenCode pane on its
// prompt with no report, and w1:p1's transcript ending in /runpr's report
// naming pr with next as its NEXT ("" for none) and a PR record of pr.
func (mw *mergeWorld) mergeClaude(branch string, pr int, next string) {
	mw.t.Helper()
	mw.merge(branch, "")
	mw.mu.Lock()
	p := mw.byPane["w1:p2"]
	p.Status, p.screen = "idle", readScreenSample(mw.t, "opencode-done.ansi")
	mw.mu.Unlock()
	mw.runprTranscript(pr, next)
}

// claudeScreenWith returns the idle Claude Code screen with lines drawn on
// its blank lines under the logo, checking that it still reads as a prompt.
func claudeScreenWith(t *testing.T, lines ...string) string {
	t.Helper()
	idle := readScreenSample(t, "claude-idle.ansi")
	screen := strings.Replace(idle, "\r\n\r\n", "\r\n"+strings.Join(lines, "\r\n")+"\r\n", 1)
	if screen == idle || readScreen(paneinput.AgentClaudeCode, screen).Kind != ScreenPrompt {
		t.Fatal("the lines were not drawn on a prompt screen")
	}
	return screen
}

// tick moves the clock on by d and runs a tick.
func (mw *mergeWorld) tick(d time.Duration) TickOutcome {
	mw.t.Helper()
	mw.now = mw.now.Add(d)
	out, err := Tick(context.Background(), mw.deps, mw.owner())
	if err != nil {
		mw.t.Fatal(err)
	}
	return out
}

// only returns the one automatic-send result of a tick.
func only(t *testing.T, out TickOutcome) AutoSendResult {
	t.Helper()
	if len(out.AutoSends) != 1 {
		t.Fatalf("auto sends = %+v; want one", out.AutoSends)
	}
	return out.AutoSends[0]
}

// sentCommand reports whether res typed its command and returns why not.
func sentCommand(res AutoSendResult) bool {
	return len(res.Reasons) == 0 && len(res.Actions) > 0 && res.Actions[0].Input == InputCommand && res.Actions[0].Outcome == OutcomeSent
}

// TestAutoSendAfterMerge runs the ticks around a merge: the tick that saw
// the PR open sends nothing, the next one after the merge sends /mkarch to
// the Claude Code pane with its inputs and empties the /runpr pane, the row
// shows the command running, and a later tick sends nothing more.
func TestAutoSendAfterMerge(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	if out := mw.tick(time.Minute); len(out.AutoSends) != 0 {
		t.Fatalf("the tick of the open PR sent %+v", out.AutoSends)
	}
	mw.merge(nextBranch, "`/mkarch 0001`")
	out := mw.tick(time.Minute)
	res := only(t, out)
	if !sentCommand(res) || res.Actions[0].Pane != "w1:p1" || res.Actions[0].Command != "/mkarch 0001" || res.Actions[0].Model != "opus" {
		t.Fatalf("auto send = %+v", res)
	}
	if len(res.Actions) != 2 || res.Actions[1].Input != InputReset || res.Actions[1].Pane != "w1:p2" || res.Actions[1].Outcome != OutcomeSent {
		t.Errorf("reset = %+v; want /new on the /runpr pane", res.Actions[1:])
	}
	want := []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /mkarch 0001", "w1:p2 /new"}
	if got := mw.rec.prompts(); !slices.Equal(got, want) {
		t.Errorf("prompts = %v, want %v", got, want)
	}
	// The row shows the command sent and its model in the round it was
	// sent, though the transcript read before the send does not hold it.
	if row := rowOf(t, out.Snapshot, "ws"); row.State != StateRunning || row.Running == nil || row.Running.Command.Text() != "/mkarch 0001" || row.Running.Model != "opus" || row.Position.Progress != ProgressCreating {
		t.Errorf("row = %+v; want running /mkarch 0001 on opus, creating", row)
	}
	if slices.ContainsFunc(out.Snapshot.Pending, func(p PendingItem) bool { return p.Kind == PendingProposal }) {
		t.Errorf("the command sent is still proposed: %+v", out.Snapshot.Pending)
	}
	if out := mw.tick(time.Minute); len(out.AutoSends) != 0 {
		t.Errorf("a later tick considered %+v", out.AutoSends)
	}
	if got := mw.rec.prompts(); len(got) != len(want) {
		t.Errorf("a later tick typed %v", got[len(want):])
	}
}

// TestAutoSendReportMismatch checks that a /runpr report whose NEXT differs
// from the tool's next command in the command, in the task, or by naming
// none stops the send, and that the command is proposed with the reason.
func TestAutoSendReportMismatch(t *testing.T) {
	t.Parallel()
	for _, next := range []string{"", "`/mkplan 0001`", "`/mkarch 0002`", "/mkarch"} {
		t.Run(next, func(t *testing.T) {
			mw := newMergeWorld(t, mkarchDocs)
			mw.tick(time.Minute)
			mw.merge(nextBranch, next)
			out := mw.tick(time.Minute)
			res := only(t, out)
			if sentCommand(res) || len(mw.rec.prompts()) != 0 {
				t.Fatalf("sent with the report's NEXT %q: %+v", next, res)
			}
			if !slices.ContainsFunc(res.Reasons, func(r string) bool { return strings.Contains(r, "w1:p2") }) {
				t.Errorf("reasons = %v; want the /runpr report's pane", res.Reasons)
			}
			i := slices.IndexFunc(out.Snapshot.Pending, func(p PendingItem) bool { return p.Kind == PendingProposal })
			if i < 0 || out.Snapshot.Pending[i].Proposal.Text != "/mkarch 0001" || len(out.Snapshot.Pending[i].Reasons) == 0 {
				t.Errorf("pending = %+v; want /mkarch 0001 proposed with the reasons", out.Snapshot.Pending)
			}
		})
	}
	testClaudeReportMismatch(t)
}

// testClaudeReportMismatch checks the NEXT check on the Claude Code pane
// w1:p1, whose last report is read from its transcript: the OpenCode pane's
// /runpr report agrees, so each row is decided by w1:p1 alone. A report
// whose NEXT disagrees or cannot be read, and a transcript that cannot be
// read, stop the send with w1:p1 named; no last report, a report with no
// line naming NEXT, and a disagreeing report older than the last let it go
// on and are shown in the output. A report the screen alone shows is not
// read, and what a report says never changes what is typed.
func testClaudeReportMismatch(t *testing.T) {
	agreeing := "`/mkarch 0001`"
	if next, ok := readScreenNext(readScreenSample(t, "claude-idle.ansi")); !ok || next.Kind != NextAbsent {
		t.Fatal("the idle Claude Code screen shows a NEXT, so a row could pass by the screen")
	}
	answer := func(text string) func(*mergeWorld) {
		return func(mw *mergeWorld) { mw.claudeTranscript(answerLine("msg_1", text)) }
	}
	sent := []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /mkarch 0001", "w1:p2 /new"}
	for _, c := range []struct {
		name  string
		tree  string
		setup func(*mergeWorld)
		// reason is a part of the reason the send stops for; empty when it
		// is sent.
		reason string
		// result and detail are the output's finding on w1:p1 when sent.
		result, detail string
	}{
		{name: "no last report", setup: func(*mergeWorld) {}, result: "no_report", detail: "no response"},
		{name: "the session's file is missing", setup: (*mergeWorld).removeClaudeTranscript, result: "no_report", detail: "does not exist"},
		{name: "the NEXT agrees", setup: answer("Merged #42.\n\nNEXT: " + agreeing), result: "agreed"},
		{name: "no line names NEXT", setup: answer("Merged #42; the next command is /mkplan 0009."), result: "no_next"},
		{name: "a NEXT followed by other text", setup: answer("NEXT: " + agreeing + "\uff08then type /mkplan 0002 --now)\nType /mkplan 0002 in w1:p2 instead."), result: "agreed"},
		{name: "a disagreeing report before the last", setup: func(mw *mergeWorld) {
			mw.claudeTranscript(answerLine("msg_1", "NEXT: `/mkplan 0001`"), typedLine("thanks"), answerLine("msg_2", "You are welcome."))
		}, result: "no_next"},
		{name: "the screen alone shows a disagreeing NEXT", setup: func(mw *mergeWorld) {
			screen := claudeScreenWith(mw.t, "NEXT: `/mkplan 0001`")
			if next, ok := readScreenNext(screen); !ok || next.Kind != NextCommand || next.Command != NextCommandMkplan {
				mw.t.Fatal("the screen does not show a disagreeing NEXT")
			}
			mw.byPane["w1:p1"].screen = screen
		}, result: "no_report"},
		{name: "the transcript cannot be read", setup: func(mw *mergeWorld) { mw.claudeTranscript(`{"type":"assistant"`) }, reason: "the transcript of pane w1:p1 cannot be read"},
		{name: "the working directory's characters", tree: unsupportedTree, setup: answer("NEXT: " + agreeing), reason: "Use a worktree whose path"},
		{name: "a NEXT that cannot be read", setup: answer("**NEXT:** " + agreeing), reason: "has a NEXT line that cannot be read"},
		{name: "another command", setup: answer("NEXT: `/mkplan 0001`"), reason: "names another next command"},
		{name: "another task", setup: answer("NEXT: `/mkarch 0002`"), reason: "names another next command"},
		{name: "lines that disagree", setup: answer("NEXT: " + agreeing + "\nNEXT: `/mkplan 0001`"), reason: "NEXT lines that disagree"},
		{name: "no next command", setup: func(mw *mergeWorld) { mw.claudeTranscript(transcriptSample(mw.t, "claude-runpr-report.jsonl")...) }, reason: "says there is no next command"},
	} {
		t.Run("Claude Code: "+c.name, func(t *testing.T) {
			mw := newMergeWorldAt(t, mkarchDocs, c.tree)
			mw.tick(time.Minute)
			mw.merge(nextBranch, agreeing)
			c.setup(mw)
			out := mw.tick(time.Minute)
			res := only(t, out)
			if c.reason != "" {
				if sentCommand(res) || len(mw.rec.prompts()) != 0 {
					t.Fatalf("sent: %+v", res)
				}
				if !slices.ContainsFunc(res.Reasons, func(r string) bool { return strings.Contains(r, "w1:p1") && strings.Contains(r, c.reason) }) {
					t.Errorf("reasons = %q; want w1:p1 and %q", res.Reasons, c.reason)
				}
				return
			}
			if got := mw.rec.prompts(); !sentCommand(res) || !slices.Equal(got, sent) {
				t.Fatalf("auto send = %+v, typed %v; want %v", res, got, sent)
			}
			checks := out.Output().AutoSends[0].ReportChecks
			if len(checks) != 1 || checks[0].Pane != "w1:p1" || checks[0].Result != c.result || !strings.Contains(checks[0].Detail, c.detail) {
				t.Errorf("report checks = %+v; want w1:p1 %s with %q", checks, c.result, c.detail)
			}
			if c.result == "no_report" && !strings.Contains(checks[0].Detail, mw.config) {
				t.Errorf("the detail %q does not name the transcript's path", checks[0].Detail)
			}
		})
	}
}

// TestAutoSendClaudeTranscriptStopsOpenCodeSend checks that a Claude Code
// pane whose transcript cannot be read stops a send whose command goes to
// the OpenCode pane, on a branch, where only the NEXT check reads w1:p1: the
// check reads every Claude Code pane of the workspace, not only the pane the
// command goes to.
func TestAutoSendClaudeTranscriptStopsOpenCodeSend(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, runplanDocs(t, "marker-sonnet.md"))
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/runplan 0001`")
	mw.claudeTranscript(`{"type":"assistant"`)
	res := only(t, mw.tick(time.Minute))
	if sentCommand(res) || len(mw.rec.prompts()) != 0 {
		t.Fatalf("sent: %+v, typed %v", res, mw.rec.prompts())
	}
	if res.Proposal == nil || res.Proposal.Agent != paneinput.AgentOpenCode {
		t.Fatalf("proposal = %+v; want a command for OpenCode", res.Proposal)
	}
	if !slices.ContainsFunc(res.Reasons, func(r string) bool { return strings.Contains(r, "the transcript of pane w1:p1 cannot be read") }) {
		t.Errorf("reasons = %q; want w1:p1's transcript", res.Reasons)
	}
}

// TestAutoSendReportChecksUnderTheExclusion checks that the findings the
// output shows are those of the reading under the workspace's exclusion,
// which decided the send: w1:p1 has no report at the round's first reading
// and an agreeing one when read again.
func TestAutoSendReportChecksUnderTheExclusion(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/mkarch 0001`")
	calls := 0
	mw.rec.replyFunc(prStateLine, func() reply {
		calls++
		if calls == 2 {
			mw.claudeTranscript(answerLine("msg_1", "NEXT: `/mkarch 0001`"))
		}
		return reply{out: []byte(prMergedJSON)}
	})
	out := mw.tick(time.Minute)
	if res := only(t, out); !sentCommand(res) || calls < 2 {
		t.Fatalf("auto send = %+v after %d readings; want sent after the reading under the exclusion", res, calls)
	}
	if checks := out.Output().AutoSends[0].ReportChecks; len(checks) != 1 || checks[0].Result != "agreed" {
		t.Errorf("report checks = %+v; want w1:p1 agreed, as read under the exclusion", checks)
	}
}

// TestAutoSendPartialTranscript checks that a Claude Code transcript whose
// last line is still being written stops the send, and that the merge is
// carried so the next round sends once the line is whole.
func TestAutoSendPartialTranscript(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/mkarch 0001`")
	whole := answerLine("msg_1", "NEXT: `/mkarch 0001`")
	p := mw.byPane["w1:p1"]
	// The last line is cut short with no newline after it, as Claude Code
	// leaves it while writing.
	if err := os.WriteFile(mw.transcript(p, p.Session), []byte(modeLine(p.Session)+"\n"+whole[:len(whole)/2]), 0o600); err != nil {
		t.Fatal(err)
	}
	res := only(t, mw.tick(time.Minute))
	if sentCommand(res) || len(mw.rec.prompts()) != 0 {
		t.Fatalf("sent with a partial line: %+v", res)
	}
	if !slices.ContainsFunc(res.Reasons, func(r string) bool { return strings.Contains(r, "the transcript of pane w1:p1 cannot be read") }) {
		t.Errorf("reasons = %q; want w1:p1's transcript", res.Reasons)
	}
	mw.claudeTranscript(whole)
	if res := only(t, mw.tick(time.Minute)); !sentCommand(res) {
		t.Errorf("the next round after the line was written: %+v; want sent", res)
	}
}

// TestAutoSendHold checks that a plan PR whose auto-send field is hold is
// not sent and is proposed with the reason.
func TestAutoSendHold(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, runplanDocs(t, "marker-hold.md"))
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/runplan 0001`")
	res := only(t, mw.tick(time.Minute))
	if sentCommand(res) || !slices.Contains(res.Reasons, "the plan PR's auto-send field is hold") {
		t.Fatalf("auto send = %+v; want the hold reason", res)
	}
	if res.Proposal == nil || res.Proposal.Text != "/runplan 0001" {
		t.Errorf("proposal = %+v", res.Proposal)
	}
}

// TestAutoSendUnobservedMerge checks that a merge no earlier round of the
// session saw open is not sent and stays a proposal: the first tick after
// the merge, and a tick whose previous round is observeWindow or more
// before it. A previous round just inside the window sends.
func TestAutoSendUnobservedMerge(t *testing.T) {
	t.Parallel()
	t.Run("the first tick", func(t *testing.T) {
		mw := newMergeWorld(t, mkarchDocs)
		mw.merge(nextBranch, "`/mkarch 0001`")
		out := mw.tick(time.Minute)
		if len(out.AutoSends) != 0 || len(mw.rec.prompts()) != 0 {
			t.Fatalf("an unobserved merge was considered: %+v", out.AutoSends)
		}
		if row := rowOf(t, out.Snapshot, "ws"); row.State != StateProposeNext || row.Next == nil || row.Next.Text != "/mkarch 0001" {
			t.Errorf("row = %+v; want /mkarch 0001 proposed", row)
		}
	})
	for gap, sends := range map[time.Duration]bool{observeWindow: false, observeWindow - time.Second: true} {
		mw := newMergeWorld(t, mkarchDocs)
		mw.tick(time.Minute)
		mw.merge(nextBranch, "`/mkarch 0001`")
		out := mw.tick(gap)
		if got := len(out.AutoSends) == 1 && sentCommand(out.AutoSends[0]); got != sends {
			t.Errorf("a previous round %s before: sent %v, want %v (%+v)", gap, got, sends, out.AutoSends)
		}
	}
}

// TestAutoSendOlderObservation checks that an observation of a round before
// the previous one never counts: the PR seen open, then a round that could
// not read the PR list, then the merge.
func TestAutoSendOlderObservation(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.rec.failIn(mw.tree, "gh pr list --head "+taskBranch+" --state open --json "+prListFields, errors.New("gh failed"))
	if out := mw.tick(time.Minute); len(out.AutoSends) != 0 {
		t.Fatalf("the round of the still open PR considered %+v", out.AutoSends)
	}
	mw.merge(nextBranch, "`/mkarch 0001`")
	if out := mw.tick(time.Minute); len(out.AutoSends) != 0 || len(mw.rec.prompts()) != 0 {
		t.Errorf("an observation older than the previous round was sent: %+v", out.AutoSends)
	}
}

// TestAutoSendTaskMismatch checks that a merged PR whose head branch names
// another task than the observation's is not sent.
func TestAutoSendTaskMismatch(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/mkarch 0001`")
	mw.rec.replyIn(mw.tree, prStateLine, []byte(`{"headRefName":"user/0002-other-task-01","number":42,"state":"MERGED"}`))
	res := only(t, mw.tick(time.Minute))
	if sentCommand(res) || len(mw.rec.prompts()) != 0 {
		t.Fatalf("a PR of another task was sent: %+v", res)
	}
	if !slices.ContainsFunc(res.Reasons, func(r string) bool { return strings.HasPrefix(r, `the head branch "user/0002-other-task-01"`) }) {
		t.Errorf("reasons = %q; want the head branch's", res.Reasons)
	}
}

// TestAutoSendDetached checks a detached HEAD: /runplan is sent when the one
// /runpr pane's last report names the merged PR and the command, and not
// when it names another PR.
func TestAutoSendDetached(t *testing.T) {
	t.Parallel()
	for pr, sends := range map[int]bool{42: true, 43: false} {
		mw := newMergeWorld(t, runplanDocs(t, "marker-opus.md"))
		mw.tick(time.Minute)
		mw.merge(detachedHead, "`/runplan 0001`")
		if pr != 42 {
			mw.byPane["w1:p2"].screen = runprReportScreen(t, pr, "`/runplan 0001`")
		}
		res := only(t, mw.tick(time.Minute))
		if sentCommand(res) != sends {
			t.Errorf("a report naming #%d: sent %v, want %v (%+v)", pr, sentCommand(res), sends, res)
		}
		if !sends && !slices.ContainsFunc(res.Reasons, func(r string) bool { return strings.HasPrefix(r, "HEAD is detached and") }) {
			t.Errorf("a report naming #%d: reasons %q; want the detached HEAD's", pr, res.Reasons)
		}
	}
	testClaudeDetached(t)
}

// testClaudeDetached checks a detached HEAD when /runpr is routed to Claude
// Code: the /runpr pane w1:p1's last report is read from its transcript, and
// /runplan is sent only when it names the merged PR and the command. No
// report, a missing session file, a transcript that cannot be read, the
// working directory's characters, and a report the screen alone shows stop
// the send, the reason saying why.
func testClaudeDetached(t *testing.T) {
	report := func(pr int, next string) func(*mergeWorld) {
		return func(mw *mergeWorld) { mw.runprTranscript(pr, next) }
	}
	for _, c := range []struct {
		name  string
		tree  string
		setup func(*mergeWorld)
		// reason is a part of the detached HEAD's reason; empty when sent.
		reason string
	}{
		{name: "the report names the PR and the command", setup: func(*mergeWorld) {}},
		{name: "the report names another PR", setup: report(43, "`/runplan 0001`"), reason: "does not name #42"},
		{name: "the report names another command", setup: report(42, "`/runplan 0002`"), reason: "does not name /runplan 0001"},
		// The NEXT check lets a report with no NEXT line pass, so only the
		// detached HEAD's check stops this one.
		{name: "the report has no NEXT", setup: report(42, ""), reason: "does not name /runplan 0001"},
		{name: "no last report", setup: func(mw *mergeWorld) { mw.claudeTranscript() }, reason: "the /runpr pane has no last report"},
		{name: "the session's file is missing", setup: (*mergeWorld).removeClaudeTranscript, reason: "does not exist"},
		{name: "the transcript cannot be read", setup: func(mw *mergeWorld) { mw.claudeTranscript(`{"type":"pr-link"}`) }, reason: "the transcript of the /runpr pane cannot be read"},
		{name: "the working directory's characters", tree: unsupportedTree, setup: func(*mergeWorld) {}, reason: "Use a worktree whose path"},
		{name: "the screen alone shows the report", setup: (*mergeWorld).screenOnlyReport, reason: "the /runpr pane has no last report"},
	} {
		t.Run("Claude Code: "+c.name, func(t *testing.T) {
			mw := newClaudeRunprWorld(t, runplanDocs(t, "marker-sonnet.md"), c.tree)
			mw.tick(time.Minute)
			mw.mergeClaude(detachedHead, 42, "`/runplan 0001`")
			c.setup(mw)
			res := only(t, mw.tick(time.Minute))
			if c.reason == "" {
				if !sentCommand(res) || res.Actions[0].Command != "/runplan 0001" {
					t.Errorf("auto send = %+v; want /runplan 0001 sent", res)
				}
				return
			}
			if sentCommand(res) || len(mw.rec.prompts()) != 0 {
				t.Fatalf("sent: %+v", res)
			}
			if !slices.ContainsFunc(res.Reasons, func(r string) bool {
				return strings.HasPrefix(r, "HEAD is detached and") && strings.Contains(r, c.reason)
			}) {
				t.Errorf("reasons = %q; want the detached HEAD's with %q", res.Reasons, c.reason)
			}
		})
	}
}

// TestAutoSendNextRound checks the carry: a merge whose workspace was still
// running in the round that saw it merged is sent by the next round, while
// carryWindow has not run out since the merge was first seen, and not after.
func TestAutoSendNextRound(t *testing.T) {
	t.Parallel()
	for gap, sends := range map[time.Duration]bool{time.Minute: true, carryWindow - time.Second: true, carryWindow: false} {
		mw := newMergeWorld(t, mkarchDocs)
		mw.tick(time.Minute)
		mw.merge(nextBranch, "`/mkarch 0001`")
		mw.byPane["w1:p1"].Status = "working"
		res := only(t, mw.tick(time.Minute))
		if sentCommand(res) || !slices.Contains(res.Reasons, "an agent of the workspace is running") {
			t.Fatalf("the round with a running agent: %+v", res)
		}
		mw.byPane["w1:p1"].Status = "idle"
		out := mw.tick(gap)
		got := len(out.AutoSends) == 1 && sentCommand(out.AutoSends[0])
		if got != sends {
			t.Errorf("the next round %s later: sent %v, want %v (%+v)", gap, got, sends, out.AutoSends)
		}
		if !sends && len(mw.rec.prompts()) != 0 {
			t.Errorf("typed %v after the carry ran out", mw.rec.prompts())
		}
		if !sends {
			if out := mw.tick(time.Minute); len(out.AutoSends) != 0 {
				t.Errorf("the merge was carried after its window ran out: %+v", out.AutoSends)
			}
		}
	}
}

// TestAutoSendTaskComplete checks that the merge of a task's last PR sends
// nothing, says the task is complete, and is not carried.
func TestAutoSendTaskComplete(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, runplanDocs(t, "marker-all-merged.md"))
	mw.tick(time.Minute)
	mw.merge(nextBranch, "")
	res := only(t, mw.tick(time.Minute))
	if sentCommand(res) || !slices.Contains(res.Reasons, "the task is complete") {
		t.Fatalf("the last PR's merge = %+v; want the task complete", res)
	}
	if out := mw.tick(time.Minute); len(out.AutoSends) != 0 {
		t.Errorf("a complete task's merge was carried: %+v", out.AutoSends)
	}
}

// TestAutoSendOnce checks that a merged PR is sent at most once: not again
// by a later observation of it (as after chief restarted), not when its
// automatic-send record cannot be read, and not again after the record was
// written and the send failed before its first input.
func TestAutoSendOnce(t *testing.T) {
	t.Parallel()
	t.Run("observed again after the send", func(t *testing.T) {
		mw := newMergeWorld(t, mkarchDocs)
		mw.tick(time.Minute)
		mw.merge(nextBranch, "`/mkarch 0001`")
		out := mw.tick(time.Minute)
		if !sentCommand(only(t, out)) {
			t.Fatalf("the first send = %+v", out.AutoSends)
		}
		mw.byPane["w1:p1"].Status = "idle"
		mw.byPane["w1:p1"].screen = readScreenSample(t, "claude-idle.ansi")
		mw.byPane["w1:p2"].screen = runprReportScreen(t, 42, "`/mkarch 0001`")
		ids, err := mw.store.sessionRounds(mw.owner().Session)
		if err != nil {
			t.Fatal(err)
		}
		if err := mw.store.RecordObservation(Observation{Session: mw.owner().Session, Round: ids[len(ids)-1], PR: 42, Worktree: mw.tree, Task: "0001", Branch: taskBranch}); err != nil {
			t.Fatal(err)
		}
		before := len(mw.rec.prompts())
		res := only(t, mw.tick(time.Minute))
		if sentCommand(res) || !slices.Contains(res.Reasons, "#42 was already sent automatically") || len(mw.rec.prompts()) != before {
			t.Errorf("a second send = %+v", res)
		}
	})
	t.Run("the record cannot be read", func(t *testing.T) {
		mw := newMergeWorld(t, mkarchDocs)
		mw.tick(time.Minute)
		mw.merge(nextBranch, "`/mkarch 0001`")
		if err := os.WriteFile(filepath.Join(mw.store.Dir(), autoSendName(42)), []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		res := only(t, mw.tick(time.Minute))
		if sentCommand(res) || len(mw.rec.prompts()) != 0 {
			t.Fatalf("sent with an unreadable record: %+v", res)
		}
		if out := mw.tick(time.Minute); len(out.AutoSends) != 0 {
			t.Errorf("an unreadable record was carried: %+v", out.AutoSends)
		}
	})
	t.Run("recorded, then the send record fails", func(t *testing.T) {
		mw := newMergeWorld(t, mkarchDocs)
		mw.tick(time.Minute)
		mw.merge(nextBranch, "`/mkarch 0001`")
		mw.store.beforeCreate = func(name string) error {
			if strings.HasPrefix(name, sendPrefix) {
				return errors.New("disk full")
			}
			return nil
		}
		mw.deps.Store = mw.store
		res := only(t, mw.tick(time.Minute))
		if len(res.Actions) != 1 || res.Actions[0].Outcome != OutcomeRecordedNotSent || len(mw.rec.prompts()) != 0 {
			t.Fatalf("auto send = %+v; want recorded and not sent", res)
		}
		mw.store.beforeCreate = nil
		mw.deps.Store = mw.store
		if out := mw.tick(time.Minute); len(out.AutoSends) != 0 || len(mw.rec.prompts()) != 0 {
			t.Errorf("the used-up send was tried again: %+v", out.AutoSends)
		}
	})
}

// TestAutoSendBusyWorkspace checks that a workspace another send holds is
// not sent to, nothing is recorded, and the next round sends.
func TestAutoSendBusyWorkspace(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/mkarch 0001`")
	records, err := mw.store.Records(Worktree{path: mw.tree})
	if err != nil {
		t.Fatal(err)
	}
	held, err := records.Lock()
	if err != nil {
		t.Fatal(err)
	}
	res := only(t, mw.tick(time.Minute))
	if len(res.Actions) != 1 || res.Actions[0].Reason != NotSentBusy {
		t.Fatalf("auto send to a held workspace = %+v", res)
	}
	if sent, err := mw.store.AutoSent(42); sent || err != nil {
		t.Fatalf("the busy workspace's send was recorded: %v, %v", sent, err)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	if !sentCommand(only(t, mw.tick(time.Minute))) {
		t.Error("the next round did not send")
	}
}

// TestResetAfterAutoSend checks the reset of the /runpr pane: it is emptied
// when the command went to another pane (TestAutoSendAfterMerge), and left
// as it is, with the reason, when the command went to that pane or the
// pane's last report no longer names the merged PR.
func TestResetAfterAutoSend(t *testing.T) {
	t.Parallel()
	t.Run("the command went to the /runpr pane", func(t *testing.T) {
		mw := newMergeWorld(t, runplanDocs(t, "marker-sonnet.md"))
		mw.tick(time.Minute)
		mw.merge(nextBranch, "`/runplan 0001`")
		res := only(t, mw.tick(time.Minute))
		if !sentCommand(res) || res.Actions[0].Pane != "w1:p2" {
			t.Fatalf("auto send = %+v; want /runplan on OpenCode", res)
		}
		if len(res.Actions) != 2 || res.Actions[1].Reason != NotSentSamePane || res.Actions[1].Outcome != OutcomeNotSent {
			t.Errorf("reset = %+v; want none, for the same pane", res.Actions[1:])
		}
	})
	t.Run("the report names another command", func(t *testing.T) {
		mw := newMergeWorld(t, mkarchDocs)
		mw.tick(time.Minute)
		mw.merge(nextBranch, "")
		// The /runpr pane's last message names the PR but no NEXT, which
		// lets the send go on (no report disagrees) and is no report of the
		// command sent, so the pane is not emptied.
		screen := strings.Replace(runprReportScreen(t, 42, ""), runprNoneLine+"\n", "", 1)
		if !strings.Contains(screen, "#42") || strings.Contains(screen, "NEXT:") {
			t.Fatal("the edited report still has its NEXT line or lost its PR")
		}
		mw.byPane["w1:p2"].screen = screen
		res := only(t, mw.tick(time.Minute))
		if !sentCommand(res) || len(res.Actions) != 2 || res.Actions[1].Reason != NotSentNoReport {
			t.Fatalf("auto send = %+v; want the command sent and no reset", res)
		}
		// A report read whole is another report, not a missing one.
		checkOffered(t, mw.deps.Store, mw.tree, res.Actions[1], skipNotOfferedNote)
	})
	t.Run("the report names another PR", func(t *testing.T) {
		mw := newMergeWorld(t, mkarchDocs)
		mw.tick(time.Minute)
		mw.merge(nextBranch, "`/mkarch 0001`")
		mw.byPane["w1:p2"].screen = runprReportScreen(t, 43, "`/mkarch 0001`")
		res := only(t, mw.tick(time.Minute))
		if !sentCommand(res) || len(res.Actions) != 2 || res.Actions[1].Reason != NotSentNoReport {
			t.Fatalf("auto send = %+v; want the command sent and no reset", res)
		}
		if slices.Contains(mw.rec.prompts(), "w1:p2 /new") {
			t.Error("the /runpr pane was emptied")
		}
		checkOffered(t, mw.deps.Store, mw.tree, res.Actions[1], skipNotOfferedNote)
	})
	testClaudeResetAfterAutoSend(t)
}

// testClaudeResetAfterAutoSend checks the reset of the /runpr pane when
// /runpr is routed to Claude Code: /runplan goes to the OpenCode pane, and
// the /runpr pane w1:p1 is emptied only when the last report in its
// transcript names the merged PR and the command sent. A report of another
// PR or with no NEXT, no report, a missing session file, and a report the
// screen alone shows leave it with no_report; a transcript that cannot be
// read by then leaves it with no_transcript.
func testClaudeResetAfterAutoSend(t *testing.T) {
	report := func(pr int, next string) func(*mergeWorld) {
		return func(mw *mergeWorld) { mw.runprTranscript(pr, next) }
	}
	for _, c := range []struct {
		name  string
		setup func(*mergeWorld)
		// reason is why the pane is not emptied; NotSentUnknown when it is.
		reason NotSentReason
		// detail, when set, is the start of the reset's detail. The screen
		// path gives the same reason as the transcript path, so the row of a
		// report on the screen alone tells them apart by this wording.
		detail string
	}{
		{name: "the report names the PR and the command", setup: func(*mergeWorld) {}},
		{name: "the report names another PR", setup: report(43, "`/runplan 0001`"), reason: NotSentNoReport},
		{name: "the report has no NEXT", setup: report(42, ""), reason: NotSentNoReport},
		{name: "no last report", setup: func(mw *mergeWorld) { mw.claudeTranscript() }, reason: NotSentNoReport},
		{name: "the session's file is missing", setup: (*mergeWorld).removeClaudeTranscript, reason: NotSentNoReport},
		{name: "the screen alone shows the report", setup: (*mergeWorld).screenOnlyReport, reason: NotSentNoReport, detail: "the /runpr pane has no last report"},
		{name: "the transcript cannot be read once the command is typed", setup: func(mw *mergeWorld) {
			mw.react = func(p *simPane, text string) error {
				if text == "/runplan 0001" {
					mw.setTranscript(mw.byPane["w1:p1"], `{"type":"assistant"`)
				}
				return mw.realReact(p, text)
			}
		}, reason: NotSentNoTranscript},
	} {
		t.Run("Claude Code: "+c.name, func(t *testing.T) {
			mw := newClaudeRunprWorld(t, runplanDocs(t, "marker-sonnet.md"), "")
			mw.tick(time.Minute)
			mw.mergeClaude(nextBranch, 42, "`/runplan 0001`")
			c.setup(mw)
			res := only(t, mw.tick(time.Minute))
			if !sentCommand(res) || res.Actions[0].Pane != "w1:p2" || len(res.Actions) != 2 {
				t.Fatalf("auto send = %+v; want /runplan 0001 sent to w1:p2 and a reset", res)
			}
			reset, cleared := res.Actions[1], slices.Contains(mw.rec.prompts(), "w1:p1 /clear")
			if reset.Input != InputReset || reset.Pane != "w1:p1" {
				t.Fatalf("reset = %+v; want the reset of w1:p1", reset)
			}
			// None of these is offered: no report after a human input that
			// is not /runpr, another report, or another reason.
			checkOffered(t, mw.deps.Store, mw.tree, reset, notOfferedNote(reset))
			if c.reason == NotSentUnknown {
				if reset.Outcome != OutcomeSent || !cleared {
					t.Errorf("reset = %+v; want w1:p1 emptied", reset)
				}
				return
			}
			if reset.Outcome != OutcomeNotSent || reset.Reason != c.reason || cleared {
				t.Errorf("reset = %+v, emptied %v; want not sent for %s", reset, cleared, c.reason)
			}
			if !strings.HasPrefix(reset.Detail, c.detail) {
				t.Errorf("reset detail = %q, want it to start with %q", reset.Detail, c.detail)
			}
		})
	}
}

// TestAutoSendStopsForANewOwner checks that a tick whose chief session was
// replaced while it ran sends nothing: the owner is checked again under the
// workspace's exclusion, before the first input, by the lock (another
// session took it over) and, on its own, by the session chief's pane has
// now (the session was cleared and nothing took the lock yet).
func TestAutoSendStopsForANewOwner(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		paneToo bool
		// call is the read of the merged PR's state before which the
		// change comes: 1, before the exclusion; 2, while the conditions
		// are read again under it.
		call int
	}{
		{"the lock is taken over", false, 1},
		{"only the pane's session changes", true, 1},
		{"the lock is taken over under the exclusion", false, 2},
	} {
		paneToo := c.paneToo
		t.Run(c.name, func(t *testing.T) {
			mw := newMergeWorld(t, mkarchDocs)
			mw.tick(time.Minute)
			mw.merge(nextBranch, "`/mkarch 0001`")
			old := mw.owner()
			// The change comes while the tick reads the merged PR, after
			// it read the previous round's observations and before it takes
			// the exclusion.
			took, calls := false, 0
			mw.rec.replyFunc(prStateLine, func() reply {
				calls++
				if calls == c.call {
					took = true
					cleared := mw.chief
					cleared.Session = "00000000-0000-4000-8000-0000000000c9"
					if paneToo {
						mw.chief = cleared
						mw.rec.reply("herdr agent get "+worldChiefPane, agentGetOutput(cleared))
					} else if _, err := mw.store.Start(context.Background(), herdrWith(t, cleared), Owner{Pane: cleared.Pane, Session: cleared.Session}, mw.now); err != nil {
						t.Error(err)
					}
				}
				return reply{out: []byte(prMergedJSON)}
			})
			mw.now = mw.now.Add(time.Minute)
			out, err := Tick(context.Background(), mw.deps, old)
			if err != nil {
				t.Fatal(err)
			}
			res := only(t, out)
			if !took || len(res.Actions) != 1 || res.Actions[0].Outcome != OutcomeNotSent || len(mw.rec.prompts()) != 0 {
				t.Fatalf("auto send of the replaced owner = %+v (took over %v), prompts %v", res, took, mw.rec.prompts())
			}
			if sent, _ := mw.store.AutoSent(42); sent {
				t.Error("the replaced owner recorded the automatic send")
			}
		})
	}
}

// TestTickWithoutRound checks that a tick whose round cannot be recorded
// records no observation of the open PR, considers no merge, and says why.
func TestTickWithoutRound(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	observations := func() int {
		entries, err := os.ReadDir(mw.store.Dir())
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), observePrefix) {
				n++
			}
		}
		return n
	}
	before := observations()
	mw.store.beforeCreate = func(name string) error {
		if strings.HasPrefix(name, roundPrefix) {
			return errors.New("disk full")
		}
		return nil
	}
	mw.deps.Store = mw.store
	out := mw.tick(time.Minute)
	if got := observations(); got != before {
		t.Errorf("observations = %d, want %d: the tick without its round observed the open PR", got, before)
	}
	if !slices.ContainsFunc(out.Snapshot.Problems, func(p string) bool { return strings.Contains(p, "the round cannot be recorded") }) {
		t.Errorf("problems = %v; want the round's failure", out.Snapshot.Problems)
	}
	// The tick without its round still lays out the table from the sources
	// it read, at the chief pane's width.
	tableFirstLines(t, out.Snapshot.Table, len(out.Snapshot.Rows))
	if w := utf8.RuneCountInString(out.Snapshot.Table[3]); w != worldChiefWidth-tableMarginWhole {
		t.Errorf("rule %d wide, want the chief pane's width less the margin", w)
	}
	mw.merge(nextBranch, "`/mkarch 0001`")
	if out := mw.tick(time.Minute); len(out.AutoSends) != 0 || len(mw.rec.prompts()) != 0 {
		t.Errorf("a tick without its round considered %+v", out.AutoSends)
	}
}

// TestGitClean runs the clean check on a real repository: clean, an
// ignored file, an untracked file, and a changed tracked file.
func TestGitClean(t *testing.T) {
	repo := newTestRepo(t)
	repo.Write(".gitignore", "ignored.txt\n")
	repo.CommitAll("ignore")
	// The real git runs from the test tools only for this test; herdr and
	// gh are still not found.
	t.Setenv("PATH", testToolsDir)
	git := NewGitReader(NewCommands(func(o cmdrunner.Options) cmdrunner.Runner { return cmdrunner.NewOS(o) }, repo.Env()))
	clean := func() bool {
		t.Helper()
		ok, err := git.Clean(context.Background(), repo.Dir)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !clean() {
		t.Fatal("a clean worktree reads as changed")
	}
	repo.Write("ignored.txt", "x\n")
	if !clean() {
		t.Error("an ignored file reads as a change")
	}
	repo.Git("config", "status.showUntrackedFiles", "no")
	repo.Write("new.txt", "x\n")
	if clean() {
		t.Error("an untracked file reads as clean")
	}
	if err := os.Remove(filepath.Join(repo.Dir, "new.txt")); err != nil {
		t.Fatal(err)
	}
	repo.Write("README.md", "changed\n")
	if clean() {
		t.Error("a changed tracked file reads as clean")
	}
}

// TestParsePRState reads the state of a PR as gh gives it, and rejects a
// view of another PR, of an unknown state, or without a head branch.
func TestParsePRState(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		out     string
		want    PRState
		wantErr bool
	}{
		"merged":           {prMergedJSON, PRStateMerged, false},
		"open":             {prOpenJSON, PRStateOpen, false},
		"another PR":       {strings.Replace(prMergedJSON, `42`, `43`, 1), PRStateUnknown, true},
		"an unknown state": {strings.Replace(prMergedJSON, `MERGED`, `DRAFT`, 1), PRStateUnknown, true},
		"no head branch":   {strings.Replace(prMergedJSON, `"headRefName":"user/0001-test-task-02",`, ``, 1), PRStateUnknown, true},
	}
	for name, c := range cases {
		got, head, err := parsePRState([]byte(c.out), 42)
		if got != c.want || errors.Is(err, errGHOutput) != c.wantErr || (err == nil && head != taskBranch) {
			t.Errorf("%s: %d, %q, %v; want %d, error %v", name, got, head, err, c.want, c.wantErr)
		}
	}
}

// TestAutoSendRechecksUnderTheExclusion changes the world between the first
// reading of the conditions and their reading under the workspace's
// exclusion: an agent starts, another send starts, or the next command
// changes. Each time nothing is typed.
func TestAutoSendRechecksUnderTheExclusion(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		// call is the read of the merged PR's state (1: the first reading,
		// 2: the reading under the exclusion) before which change runs.
		call int
		// docs are the documents before the change; empty is mkarchDocs.
		docs   *fakeDocs
		change func(mw *mergeWorld)
		check  func(t *testing.T, res AutoSendResult)
	}{
		{name: "the route of the next command changes", call: 2, docs: new(runplanDocs(t, "marker-opus.md")), change: func(mw *mergeWorld) {
			mw.docs(mw.tree, runplanDocs(mw.t, "marker-sonnet.md"))
		}},
		{name: "an agent starts", call: 1, change: func(mw *mergeWorld) { mw.byPane["w1:p1"].Status = "working" }},
		{name: "another send starts", call: 1, change: func(mw *mergeWorld) {
			records, err := mw.store.Records(Worktree{path: mw.tree})
			if err != nil {
				mw.t.Fatal(err)
			}
			held, err := records.Lock()
			if err != nil {
				mw.t.Fatal(err)
			}
			defer func() { _ = held.Close() }()
			id, err := held.BeginSend(SendRecord{Pane: "w1:p1", Input: InputCommand.String(), Command: "/mkarch 0001"}, mw.now)
			if err != nil {
				mw.t.Fatal(err)
			}
			if err := held.EndSend(id, OutcomeSent.String(), "", StepCommand, mw.now); err != nil {
				mw.t.Fatal(err)
			}
		}},
		{name: "the next command changes", call: 2, change: func(mw *mergeWorld) {
			mw.docs(mw.tree, fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved})
		}, check: func(t *testing.T, res AutoSendResult) {
			if res.Proposal == nil || res.Proposal.Text != "/mkplan 0001" {
				t.Errorf("proposal = %+v; want the changed /mkplan 0001", res.Proposal)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			docs := mkarchDocs
			if c.docs != nil {
				docs = *c.docs
			}
			mw := newMergeWorld(t, docs)
			mw.tick(time.Minute)
			mw.merge(nextBranch, "")
			// A pane with no NEXT line agrees with any next command.
			mw.byPane["w1:p2"].screen = readScreenSample(t, "opencode-done.ansi")
			calls := 0
			mw.rec.replyFunc(prStateLine, func() reply {
				calls++
				if calls == c.call {
					c.change(mw)
				}
				return reply{out: []byte(prMergedJSON)}
			})
			res := only(t, mw.tick(time.Minute))
			if calls < 2 {
				t.Fatalf("the state was read %d times; the test reached no reading under the exclusion", calls)
			}
			if sentCommand(res) || len(mw.rec.prompts()) != 0 {
				t.Fatalf("sent after %s: %+v, prompts %v", c.name, res, mw.rec.prompts())
			}
			if sent, _ := mw.store.AutoSent(42); sent {
				t.Error("the automatic send was recorded")
			}
			if c.check != nil {
				c.check(t, res)
			}
		})
	}
}

// TestAutoSendCarryKeepsTheFirstSighting carries a merge through two rounds
// with a running agent and checks that the carry window counts from the
// round that first saw the merge, not from the last carry.
func TestAutoSendCarryKeepsTheFirstSighting(t *testing.T) {
	t.Parallel()
	for last, sends := range map[time.Duration]bool{carryWindow - time.Second: true, carryWindow: false} {
		mw := newMergeWorld(t, mkarchDocs)
		mw.tick(time.Minute)
		mw.merge(nextBranch, "`/mkarch 0001`")
		mw.byPane["w1:p1"].Status = "working"
		first := mw.now.Add(time.Minute)
		mw.tick(time.Minute)
		mw.tick(time.Minute)
		mw.byPane["w1:p1"].Status = "idle"
		out := mw.tick(first.Add(last).Sub(mw.now))
		got := len(out.AutoSends) == 1 && sentCommand(out.AutoSends[0])
		if got != sends {
			t.Errorf("%s after the first sighting: sent %v, want %v (%+v)", last, got, sends, out.AutoSends)
		}
	}
}

// TestAutoSendAfterAFailedTick checks that a tick that fails to read Herdr
// records no round, so the next tick still counts the observation before
// it and sends.
func TestAutoSendAfterAFailedTick(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	errBusy := errors.New("herdr is busy")
	mw.rec.fail("herdr workspace list", errBusy)
	mw.now = mw.now.Add(time.Minute)
	if _, err := Tick(context.Background(), mw.deps, mw.owner()); !errors.Is(err, errBusy) {
		t.Fatal("the tick with a failing Herdr did not fail")
	}
	mw.rec.reply("herdr workspace list", workspaceListOutput(mw.labels))
	mw.merge(nextBranch, "`/mkarch 0001`")
	if res := only(t, mw.tick(time.Minute)); !sentCommand(res) {
		t.Errorf("auto send after a failed tick = %+v", res)
	}
}

// TestAutoSendUncheckedConditions checks that a merge that cannot be
// confirmed (its state cannot be read, or its workspace is gone) names that
// reason and says the other conditions were not checked, never claiming a
// value of a fact it did not read.
func TestAutoSendUncheckedConditions(t *testing.T) {
	t.Parallel()
	notChecked := "the other conditions were not checked, since the merge could not be confirmed"
	for name, edit := range map[string]func(*autoSendFacts){
		"the state cannot be read": func(f *autoSendFacts) { f.stateErr = errors.New("gh failed") },
		"the workspace is gone":    func(f *autoSendFacts) { f.present = false },
	} {
		f := autoSendFacts{obs: Observation{PR: 42, Worktree: "/w", Task: "0001"}, present: true, state: PRStateMerged, headRef: taskBranch, partial: true}
		edit(&f)
		why := autoSendConditions(f)
		if len(why) != 2 || why[1] != notChecked {
			t.Errorf("%s: reasons %q; want its own reason and %q", name, why, notChecked)
		}
	}
}

// TestSentSince checks the boundary of SentSince: a send started at the
// given time counts, one started before it does not.
func TestSentSince(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	records, err := store.Records(Worktree{path: "/w"})
	if err != nil {
		t.Fatal(err)
	}
	held, err := records.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	at := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	if _, err := held.BeginSend(SendRecord{Pane: "w1:p1"}, at); err != nil {
		t.Fatal(err)
	}
	for since, want := range map[time.Time]bool{at: true, at.Add(time.Nanosecond): false, at.Add(-time.Second): true} {
		if got, err := records.SentSince(since); err != nil || got != want {
			t.Errorf("SentSince(%s) = %v, %v; want %v", since, got, err, want)
		}
	}
}

// TestAutoSendFailureAfterInput checks an automatic send whose command fails
// after an input: the row needs a check, the workspace is stopped, and the
// used-up send is not tried again.
func TestAutoSendFailureAfterInput(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/mkarch 0001`")
	mw.react = func(p *simPane, text string) error {
		if text == "/mkarch 0001" {
			return errors.New("herdr lost the pane")
		}
		return mw.realReact(p, text)
	}
	out := mw.tick(time.Minute)
	res := only(t, out)
	if len(res.Actions) != 1 || res.Actions[0].Outcome != OutcomeSentThenFailed {
		t.Fatalf("auto send = %+v; want sent, then failed", res)
	}
	// The stop the failed send made calls the human in this round.
	if row := rowOf(t, out.Snapshot, "ws"); row.State != StateNeedsCheck || row.Stopped == nil || row.Urgency != UrgencyNow || row.Turn != TurnHuman {
		t.Errorf("row = %+v; want needs check, stopped, now, human", row)
	}
	if records, ok, err := mw.store.existingRecords(Worktree{path: mw.tree}); err != nil || !ok {
		t.Fatalf("records = %v, %v", ok, err)
	} else if stop, err := records.Stopped(); err != nil || stop == nil {
		t.Errorf("stop = %+v, %v; want the workspace stopped", stop, err)
	}
	before := len(mw.rec.prompts())
	if out := mw.tick(time.Minute); len(out.AutoSends) != 0 || len(mw.rec.prompts()) != before {
		t.Errorf("the failed send was tried again: %+v", out.AutoSends)
	}
}

// TestAutoSendStopUnreadableAfterInput checks that a stop that cannot be
// read when the automatic send's stop is read again marks the row's stop
// unreadable in the round of the send, calling the human, and is named as a
// problem of the round.
func TestAutoSendStopUnreadableAfterInput(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/mkarch 0001`")
	mw.react = func(p *simPane, text string) error {
		if text == "/mkarch 0001" {
			dir, err := mw.store.WorkspaceDir(Worktree{path: mw.tree})
			if err != nil {
				return err
			}
			if _, err := privatefile.Create(filepath.Join(dir, stopFile), []byte("not json")); err != nil {
				return err
			}
		}
		return mw.realReact(p, text)
	}
	out := mw.tick(time.Minute)
	if !sentCommand(only(t, out)) {
		t.Fatalf("auto send = %+v; want the command sent", out.AutoSends)
	}
	if row := rowOf(t, out.Snapshot, "ws"); !row.StopUnreadable || row.Urgency != UrgencyNow || row.Turn != TurnHuman {
		t.Errorf("row = %+v; want stop unreadable, now, human", row)
	}
	if len(out.Snapshot.Problems) != 1 {
		t.Errorf("problems = %v; want the stop read again", out.Snapshot.Problems)
	}
}

// TestAutoSendStateUnreadable checks that a merge whose state cannot be read
// is not sent, gives that reason, and is not carried to the next round.
func TestAutoSendStateUnreadable(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/mkarch 0001`")
	mw.rec.failIn(mw.tree, prStateLine, errors.New("gh failed"))
	if res := only(t, mw.tick(time.Minute)); sentCommand(res) || !slices.ContainsFunc(res.Reasons, func(r string) bool { return strings.HasPrefix(r, "the state of #42 cannot be read") }) {
		t.Fatalf("auto send without the PR's state = %+v; want its reason", res)
	}
	mw.rec.replyIn(mw.tree, prStateLine, []byte(prMergedJSON))
	if out := mw.tick(time.Minute); len(out.AutoSends) != 0 {
		t.Errorf("an unread state was carried: %+v", out.AutoSends)
	}
}

// sendByHand records a command the human sent by hand to pane at, as a run of
// chief's send would.
func (mw *mergeWorld) sendByHand(pane, command string, at time.Time) {
	mw.t.Helper()
	records, err := mw.store.Records(Worktree{path: mw.tree})
	if err != nil {
		mw.t.Fatal(err)
	}
	held, err := records.Lock()
	if err != nil {
		mw.t.Fatal(err)
	}
	id, err := held.BeginSend(SendRecord{Pane: pane, Input: InputCommand.String(), Command: command}, at)
	if err == nil {
		err = held.EndSend(id, OutcomeSent.String(), "", StepCommand, at)
	}
	if cerr := held.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		mw.t.Fatal(err)
	}
}

// TestAutoSendAfterAManualSend checks that a command the human sent by hand
// after the round that saw the PR open is not sent again by itself, though
// the command ended and left the workspace waiting: when the next round sees
// the merge at once, when the merge is carried through a round in which the
// command ran, and when a start of the same session ran before the tick.
func TestAutoSendAfterAManualSend(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name         string
		carry, start bool
	}{
		{name: "the next round"},
		{name: "after a carry", carry: true},
		{name: "after a start", start: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			mw := newMergeWorld(t, mkarchDocs)
			mw.tick(time.Minute)
			mw.now = mw.now.Add(time.Second)
			mw.sendByHand("w1:p1", "/mkarch 0001", mw.now)
			mw.merge(nextBranch, "`/mkarch 0001`")
			if c.carry {
				// The command sent by hand runs through the round that first
				// sees the merge, so the merge is carried.
				mw.byPane["w1:p1"].Status = "working"
				if res := only(t, mw.tick(time.Minute)); sentCommand(res) {
					t.Fatalf("sent with a running agent: %+v", res)
				}
				mw.byPane["w1:p1"].Status = "idle"
			}
			if c.start {
				if _, err := mw.store.Start(context.Background(), NewHerdr(mw.deps.Cmds), mw.owner(), mw.now); err != nil {
					t.Fatal(err)
				}
			}
			res := only(t, mw.tick(time.Minute))
			if sentCommand(res) || len(mw.rec.prompts()) != 0 {
				t.Errorf("the command sent by hand was sent again: %+v", res)
			}
		})
	}
}

// TestTickRecordsTheRoundBeforeItReads checks that a round is recorded with
// the time its reading began: when the PR merges and the human sends the next
// command by hand while the round reads the workspace, the round that sends
// next still sees the send, so the same command is not sent again.
func TestTickRecordsTheRoundBeforeItReads(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	// The second round reads the PR open; while it reads the rest, the PR
	// merges and the human sends the next command by hand.
	reads := 0
	mw.rec.replyFunc("gh pr list --head "+taskBranch+" --state open --json "+prListFields, func() reply {
		reads++
		if reads > 1 {
			return reply{out: []byte(openPRJSON)}
		}
		mw.now = mw.now.Add(time.Second)
		mw.sendByHand("w1:p1", "/mkarch 0001", mw.now)
		mw.merge(nextBranch, "`/mkarch 0001`")
		mw.now = mw.now.Add(time.Second)
		return reply{out: []byte(openPRJSON)}
	})
	mw.tick(time.Minute)
	res := only(t, mw.tick(time.Minute))
	if sentCommand(res) || len(mw.rec.prompts()) != 0 {
		t.Fatalf("the command sent by hand during the read was sent again: %+v", res)
	}
}

// addSharingWorkspace adds a Herdr workspace w2 on the worktree of w1, with
// a Claude Code agent of status, to the replies of Herdr from now on.
func (mw *mergeWorld) addSharingWorkspace(status string) {
	mw.t.Helper()
	p := &simPane{fakeAgent: fakeAgent{Pane: "w2:p1", Workspace: "w2", Kind: "claude", Status: status, Dir: mw.tree, Seq: 10, Session: mw.newSession()}, screen: readScreenSample(mw.t, "claude-idle.ansi")}
	if err := mw.writeTranscript(p, p.Session, modeLine(p.Session)); err != nil {
		mw.t.Fatal(err)
	}
	for _, src := range []string{"visible", "recent"} {
		mw.rec.replyFunc("herdr agent read "+p.Pane+" --source "+src+" --lines 200 --format ansi", func() reply { return reply{out: []byte(p.screen)} })
	}
	mw.rec.replyFunc("herdr agent get "+p.Pane, func() reply { return reply{out: agentGetOutput(p.fakeAgent)} })
	mw.panes = append(mw.panes, p)
	mw.byPane[p.Pane] = p
	mw.labels = append(mw.labels, [2]string{"w2", "ws2"})
	mw.rec.reply("herdr workspace list", workspaceListOutput(mw.labels))
}

// TestAutoSendSharedWorktree checks that a worktree two Herdr workspaces
// hold gets no automatic send, whichever is listed first, as a send the
// human asks for does not: when the round sees both, and when the second
// opens after the round read Herdr, which only the reading under the
// exclusion sees.
func TestAutoSendSharedWorktree(t *testing.T) {
	t.Parallel()
	for _, underExclusion := range []bool{false, true} {
		t.Run(map[bool]string{false: "in the round", true: "under the exclusion"}[underExclusion], func(t *testing.T) {
			mw := newMergeWorld(t, mkarchDocs)
			mw.tick(time.Minute)
			mw.merge(nextBranch, "`/mkarch 0001`")
			if underExclusion {
				// The second opens after the round read Herdr, while the
				// first reading of the merge runs.
				calls := 0
				mw.rec.replyFunc(prStateLine, func() reply {
					calls++
					if calls == 1 {
						mw.mu.Lock()
						mw.addSharingWorkspace("idle")
						mw.mu.Unlock()
					}
					return reply{out: []byte(prMergedJSON)}
				})
			} else {
				mw.addSharingWorkspace("working")
				// With no one workspace there, the state is read in chief's
				// worktree, as for a workspace that is gone.
				mw.rec.replyIn(mw.chiefTree, prStateLine, []byte(prMergedJSON))
			}
			res := only(t, mw.tick(time.Minute))
			if sentCommand(res) || len(mw.rec.prompts()) != 0 {
				t.Fatalf("sent to a worktree two workspaces hold: %+v, prompts %v", res, mw.rec.prompts())
			}
			if sent, _ := mw.store.AutoSent(42); sent {
				t.Error("the automatic send was recorded")
			}
			if !underExclusion && !slices.ContainsFunc(res.Reasons, func(r string) bool { return strings.Contains(r, "2 Herdr workspaces") }) {
				t.Errorf("reasons = %v; want the two workspaces named", res.Reasons)
			}
		})
	}
}

// TestResetChecksAgain checks that the /runpr pane is not emptied when,
// while the command was typed, the pane moved (its last message still the
// report) or chief's session changed.
func TestResetChecksAgain(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		change func(mw *mergeWorld)
	}{
		{"the /runpr pane moved", func(mw *mergeWorld) { mw.byPane["w1:p2"].Seq++ }},
		{"chief's session changed", func(mw *mergeWorld) {
			cleared := mw.chief
			cleared.Session = "00000000-0000-4000-8000-0000000000c9"
			mw.chief = cleared
			mw.rec.reply("herdr agent get "+worldChiefPane, agentGetOutput(cleared))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			mw := newMergeWorld(t, mkarchDocs)
			mw.tick(time.Minute)
			mw.merge(nextBranch, "`/mkarch 0001`")
			mw.react = func(p *simPane, text string) error {
				if text == "/mkarch 0001" {
					c.change(mw)
				}
				return mw.realReact(p, text)
			}
			res := only(t, mw.tick(time.Minute))
			if !sentCommand(res) {
				t.Fatalf("auto send = %+v; want the command sent", res)
			}
			if len(res.Actions) != 2 || res.Actions[1].Input != InputReset || res.Actions[1].Outcome != OutcomeNotSent {
				t.Errorf("reset = %+v; want none", res.Actions[1:])
			}
			if slices.Contains(mw.rec.prompts(), "w1:p2 /new") {
				t.Error("the /runpr pane was emptied")
			}
		})
	}
	// A reset that fails after its input stops the workspace: the row of
	// the command it follows calls the human in the round of the send,
	// though the command runs.
	t.Run("the reset fails after its input", func(t *testing.T) {
		mw := newMergeWorld(t, mkarchDocs)
		mw.tick(time.Minute)
		mw.merge(nextBranch, "`/mkarch 0001`")
		mw.react = func(p *simPane, text string) error {
			if text == "/new" {
				return errors.New("herdr lost the pane")
			}
			return mw.realReact(p, text)
		}
		out := mw.tick(time.Minute)
		res := only(t, out)
		if !sentCommand(res) || len(res.Actions) != 2 || res.Actions[1].Input != InputReset || res.Actions[1].Outcome != OutcomeSentThenFailed {
			t.Fatalf("auto send = %+v; want the command sent and the reset failed after its input", res)
		}
		if row := rowOf(t, out.Snapshot, "ws"); row.State != StateRunning || row.Stopped == nil || row.Urgency != UrgencyNow || row.Turn != TurnHuman {
			t.Errorf("row = %+v; want running, stopped, now, human", row)
		}
	})
	// With /runpr routed to Claude Code, its pane w1:p1 still holds the
	// report in its transcript but moved while the command was typed.
	t.Run("the Claude Code /runpr pane moved", func(t *testing.T) {
		mw := newClaudeRunprWorld(t, runplanDocs(t, "marker-sonnet.md"), "")
		mw.tick(time.Minute)
		mw.mergeClaude(nextBranch, 42, "`/runplan 0001`")
		mw.react = func(p *simPane, text string) error {
			if text == "/runplan 0001" {
				mw.byPane["w1:p1"].Seq++
			}
			return mw.realReact(p, text)
		}
		res := only(t, mw.tick(time.Minute))
		if !sentCommand(res) {
			t.Fatalf("auto send = %+v; want the command sent", res)
		}
		if len(res.Actions) != 2 || res.Actions[1].Input != InputReset || res.Actions[1].Pane != "w1:p1" || res.Actions[1].Outcome != OutcomeNotSent || res.Actions[1].Reason != NotSentPaneChanged {
			t.Errorf("reset = %+v; want none, for the pane that moved", res.Actions[1:])
		}
		if slices.Contains(mw.rec.prompts(), "w1:p1 /clear") {
			t.Error("the /runpr pane was emptied")
		}
	})
}

// TestTickOutputRows checks the JSON of tick's rows: the same members as
// snapshot's, with the row an automatic send went to showing the command
// sent and its model, its progress creating, and its urgency wait.
func TestTickOutputRows(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/mkarch 0001`")
	out := mw.tick(time.Minute)
	if !sentCommand(only(t, out)) {
		t.Fatalf("auto send = %+v; want the command sent", out.AutoSends)
	}
	rows := rowsJSON(t, out.Output())
	checkRowMembers(t, rows)
	if len(rows) != 1 {
		t.Fatalf("rows = %v, want one", rows)
	}
	r := rows[0]
	running, _ := r["running"].(map[string]any)
	pos, _ := r["position"].(map[string]any)
	if running["command"] != "/mkarch 0001" || running["model"] != "opus" || pos["progress"] != "creating" || pos["document"] != "architecture" || r["urgency"] != "wait" || r["turn"] != "ai" {
		t.Errorf("row = %v; want /mkarch 0001 on opus, creating the architecture document, wait, ai", r)
	}
}

// TestResetAfterAutoSendSkipOffer checks which skips of the reset of the
// /runpr pane after an automatic send are kept as reset items: an OpenCode
// pane showing no report, or a report whose start is above the screen and
// whose rest names the command sent but not the PR, and a Claude Code pane
// whose transcript holds no report after /runpr, are kept, and the next
// round offers the item; a report read whole naming another PR, a report
// naming another NEXT (clipped or not), and a skip whose other conditions
// do not hold or whose record cannot be written are not. Every one keeps
// the reset's outcome and reason, and the detail of each no_report differs
// by what the report lacked.
func TestResetAfterAutoSendSkipOffer(t *testing.T) {
	t.Parallel()
	const mkarch = "`/mkarch 0001`"
	opencode := func(screen func(t *testing.T) string, react func(mw *mergeWorld)) func(t *testing.T) (*mergeWorld, string) {
		return func(t *testing.T) (*mergeWorld, string) {
			mw := newMergeWorld(t, mkarchDocs)
			mw.tick(time.Minute)
			mw.merge(nextBranch, mkarch)
			mw.byPane["w1:p2"].screen = screen(t)
			if react != nil {
				mw.react = func(p *simPane, text string) error {
					if text == "/mkarch 0001" {
						react(mw)
					}
					return mw.realReact(p, text)
				}
			}
			return mw, "w1:p2"
		}
	}
	clipped := func(next string) func(t *testing.T) string {
		return func(t *testing.T) string { return clippedRunprReport(t, next) }
	}
	sample := func(name string) func(t *testing.T) string {
		return func(t *testing.T) string { return readScreenSample(t, name) }
	}
	whole := func(pr int, next string) func(t *testing.T) string {
		return func(t *testing.T) string {
			if next == "" {
				return noNextReport(t, pr)
			}
			return runprReportScreen(t, pr, next)
		}
	}
	claude := func(lines ...string) func(t *testing.T) (*mergeWorld, string) {
		return func(t *testing.T) (*mergeWorld, string) {
			mw := newClaudeRunprWorld(t, runplanDocs(t, "marker-sonnet.md"), "")
			mw.tick(time.Minute)
			// PR 42 merged as /runpr in w1:p1 leaves it, with lines as its
			// transcript.
			mw.merge(nextBranch, "")
			mw.byPane["w1:p2"].Status, mw.byPane["w1:p2"].screen = "idle", readScreenSample(t, "opencode-done.ansi")
			mw.claudeTranscript(lines...)
			return mw, "w1:p1"
		}
	}
	for _, c := range []struct {
		name  string
		world func(t *testing.T) (*mergeWorld, string)
		// note is what the detail says of the offer: skipNotOfferedNote
		// when empty.
		note string
	}{
		{name: "OpenCode: the start of the report is above the screen", world: opencode(clipped(mkarch), nil), note: skipOfferedNote},
		{name: "OpenCode: no report on the screen", world: opencode(sample("opencode-after-new.ansi"), nil), note: skipOfferedNote},
		{name: "OpenCode: a clipped report with no NEXT", world: opencode(clipped(""), nil)},
		{name: "OpenCode: the pane moved while the command was typed", world: opencode(clipped(mkarch), func(mw *mergeWorld) { mw.byPane["w1:p2"].Seq++ })},
		{name: "OpenCode: the pane works by then", world: opencode(clipped(mkarch), func(mw *mergeWorld) { mw.byPane["w1:p2"].Status = "working" })},
		{name: "OpenCode: the record cannot be written", world: func(t *testing.T) (*mergeWorld, string) {
			mw, pane := opencode(clipped(mkarch), nil)(t)
			mw.deps.Store.beforeCreate = failCreates(skipPrefix)
			return mw, pane
		}, note: skipUnwrittenNote},
		{name: "Claude Code: no report after /runpr", world: claude(commandLine("/runpr 42"), prRecordLine(42)), note: skipOfferedNote},
		{name: "Claude Code: no report after another command", world: claude(commandLine("/runplan 0001"))},
		{name: "Claude Code: the pane moved while the command was typed", world: func(t *testing.T) (*mergeWorld, string) {
			mw, pane := claude(commandLine("/runpr 42"), prRecordLine(42))(t)
			mw.react = func(p *simPane, text string) error {
				if text == "/runplan 0001" {
					mw.byPane["w1:p1"].Seq++
				}
				return mw.realReact(p, text)
			}
			return mw, pane
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			mw, pane := c.world(t)
			res := only(t, mw.tick(time.Minute))
			if !sentCommand(res) || len(res.Actions) != 2 {
				t.Fatalf("auto send = %+v; want the command sent and a reset result", res)
			}
			reset := res.Actions[1]
			if reset.Pane != pane || reset.Outcome != OutcomeNotSent || reset.Reason != NotSentNoReport {
				t.Fatalf("reset = %+v; want %s not sent, no_report", reset, pane)
			}
			mw.deps.Store.beforeCreate = nil
			note := cmp.Or(c.note, skipNotOfferedNote)
			checkOffered(t, mw.deps.Store, mw.tree, reset, note)
			if note != skipOfferedNote {
				return
			}
			next := mw.tick(time.Minute).Snapshot.Pending
			i := slices.IndexFunc(next, func(p PendingItem) bool { return p.Kind == PendingReset })
			if i < 0 || next[i].Reset.Pane.String() != pane || next[i].Reset.Scene != sceneAfterAutoSend || next[i].Reset.Command.text() != "/runpr 42" {
				t.Errorf("the next round's pending = %+v; want the reset of %s after the automatic send", next, pane)
			}
		})
	}
	t.Run("the details tell the skips apart", func(t *testing.T) {
		details := map[string]bool{}
		for _, screen := range []func(t *testing.T) string{sample("opencode-after-new.ansi"), clipped(mkarch), whole(43, mkarch), whole(42, "")} {
			mw, _ := opencode(screen, nil)(t)
			res := only(t, mw.tick(time.Minute))
			if len(res.Actions) != 2 || res.Actions[1].Reason != NotSentNoReport {
				t.Fatalf("auto send = %+v; want a reset skipped with no_report", res)
			}
			// The detail before the note on the offer says what the report
			// lacked.
			detail := res.Actions[1].Detail
			lacked, _, _ := strings.Cut(detail, skipNotOfferedNote)
			lacked, _, _ = strings.Cut(lacked, skipOfferedNote)
			details[lacked] = true
		}
		if len(details) != 4 {
			t.Errorf("details = %v; want four different ones", details)
		}
	})
}

// TestTickSkipsAutoSendWhileCreating holds the creation exclusion, as a
// creation does, over the tick that would send after a merge, and checks
// that the tick types nothing, says why, and carries the PR, so the next
// tick, which takes the exclusion, sends it.
func TestTickSkipsAutoSendWhileCreating(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/mkarch 0001`")
	lock, err := mw.deps.Store.LockCreation()
	if err != nil {
		t.Fatal(err)
	}
	out := mw.tick(time.Minute)
	if res := only(t, out); sentCommand(res) || len(res.Reasons) == 0 {
		t.Fatalf("auto send while creating = %+v; want nothing sent and a reason", res)
	}
	if got := mw.rec.prompts(); len(got) != 0 {
		t.Fatalf("typed %v while creating", got)
	}
	if len(out.Snapshot.Problems) == 0 {
		t.Error("the round shows no problem for the exclusion it could not take")
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if res := only(t, mw.tick(time.Minute)); !sentCommand(res) {
		t.Fatalf("auto send after the creation = %+v; want the carried PR sent", res)
	}
}

// TestAutoSendLeavesRemovalItems runs the ticks around a merge in a round
// that also proposes the removal of a workspace chief made: the merged
// task's command is sent to its own pane only, nothing is closed or removed
// (no such write is allowed, so one would fail the test), the removal stays
// a proposal, and every record of the made workspace stays on disk.
func TestAutoSendLeavesRemovalItems(t *testing.T) {
	t.Parallel()
	var rs *removalSetup
	mw := newMergeWorldWith(t, mkarchDocs, "", func(sw *sendWorld) {
		rs = addRemovalWorkspace(t, sw)
		// A stop of the made workspace is another of its records.
		held := rs.held()
		if err := held.Stop("a test stop", "", "", sw.now); err != nil {
			t.Fatal(err)
		}
		if err := held.Close(); err != nil {
			t.Fatal(err)
		}
	})
	prompt := mw.rec.onPrompt
	mw.rec.onPrompt = func(pane, text string) error {
		if !strings.HasPrefix(pane, "w1:") {
			t.Errorf("a prompt went to %s, outside the merged task's workspace", pane)
		}
		return prompt(pane, text)
	}
	recordsDir := filepath.Dir(rs.createdPath())
	before := stateEntries(t, recordsDir)
	if out := mw.tick(time.Minute); len(out.AutoSends) != 0 || len(removalItems(out.Snapshot)) != 1 {
		t.Fatalf("the tick of the open PR: auto sends %+v, pending %+v", out.AutoSends, out.Snapshot.Pending)
	}
	mw.merge(nextBranch, "`/mkarch 0001`")
	out := mw.tick(time.Minute)
	if res := only(t, out); !sentCommand(res) || res.Actions[0].Pane != "w1:p1" {
		t.Fatalf("auto send = %+v", res)
	}
	items := removalItems(out.Snapshot)
	if len(items) != 1 || items[0].Workspace != rs.tree {
		t.Errorf("removal items = %+v, want the removal still proposed", items)
	}
	if row := rowOf(t, out.Snapshot, removalLabel); !row.RemovalRow {
		t.Errorf("row = %+v, want the removal row", row)
	}
	for _, c := range mw.rec.recorded() {
		if (c.name == herdrProgram && len(c.args) > 1 && c.args[0] == herdrWorkspace && c.args[1] == "close") || (c.name == gitProgram && len(c.args) > 1 && c.args[0] == gitWorktree && c.args[1] == "remove") {
			t.Errorf("ran %s", c.line())
		}
	}
	if after := stateEntries(t, recordsDir); !slices.Equal(after, before) || !slices.Contains(after, "/"+createdFile) || !slices.Contains(after, "/"+stopFile) {
		t.Errorf("the made workspace's records %v, were %v", after, before)
	}
}

// TestTickTableShowsAutoSend checks that tick's table shows the row an
// automatic send went to as it is after the send: running, with the mark
// and the status word table.go gives the row's urgency and progress.
func TestTickTableShowsAutoSend(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/mkarch 0001`")
	out := mw.tick(time.Minute)
	if !sentCommand(only(t, out)) {
		t.Fatalf("auto send = %+v; want the command sent", out.AutoSends)
	}
	row := rowOf(t, out.Snapshot, "ws")
	if row.State != StateRunning || row.Position.Progress != ProgressCreating {
		t.Fatalf("row = %+v; want it running after the send", row)
	}
	first := tableFirstLines(t, out.Snapshot.Table, 1)[0]
	if want := urgencyMark(row.Urgency) + " " + progressWord(row.Position.Progress) + " "; !strings.HasPrefix(first, want) {
		t.Errorf("table row = %q, want it to start with %q", first, want)
	}
}

// TestTickTableSourcesUnreadable runs the ticks around a merge twice, once
// with every table source read and once with the tab list and the chief
// pane's layout failing: the automatic send, its inputs, the rows, and the
// problems are the same, and the second table is laid out at 80 columns and
// shows the question pane by its ID, with table_unreadable saying why.
func TestTickTableSourcesUnreadable(t *testing.T) {
	t.Parallel()
	type sent struct {
		pane, command, model string
		input                InputKind
		outcome              ActionOutcome
	}
	type round struct {
		sends    []sent
		prompts  []string
		rows     []string
		problems []string
		table    []string
		notes    []string
	}
	run := func(broken bool) round {
		// A second workspace waits on a question, so the table shows a tab.
		mw := newMergeWorldWith(t, mkarchDocs, "", func(sw *sendWorld) {
			sw.addTask(fakeWorkspace{ID: "w2", Label: "ask", Branch: "main"}, "claude")
			sw.ask(sw.byPane["w2:p1"], "claude-question-single.ansi")
		})
		if broken {
			mw.rec.replyFunc("herdr tab list", func() reply { return reply{err: errors.New("herdr is down")} })
			mw.rec.fail("herdr pane layout --pane "+worldChiefPane, errors.New("herdr is down"))
		}
		mw.tick(time.Minute)
		mw.merge(nextBranch, "`/mkarch 0001`")
		out := mw.tick(time.Minute)
		var r round
		for _, res := range out.AutoSends {
			for _, a := range res.Actions {
				r.sends = append(r.sends, sent{a.Pane, a.Command, a.Model, a.Input, a.Outcome})
			}
		}
		r.prompts = mw.rec.prompts()
		for _, row := range out.Snapshot.Rows {
			r.rows = append(r.rows, fmt.Sprintf("%s %v %v %v", row.Label, row.State, row.Urgency, row.Position))
		}
		r.problems, r.table, r.notes = out.Snapshot.Problems, out.Snapshot.Table, out.Snapshot.TableUnreadable
		tableFirstLines(t, r.table, len(r.rows))
		return r
	}
	read, got := run(false), run(true)
	if len(read.sends) == 0 || !slices.Equal(got.sends, read.sends) || !slices.Equal(got.prompts, read.prompts) {
		t.Errorf("sends %+v and prompts %v, want %+v and %v", got.sends, got.prompts, read.sends, read.prompts)
	}
	if !slices.Equal(got.rows, read.rows) || !slices.Equal(got.problems, read.problems) {
		t.Errorf("rows %v and problems %v, want %v and %v", got.rows, got.problems, read.rows, read.problems)
	}
	// The notes are one for each lost source and one for the question pane
	// shown by its ID.
	if w := utf8.RuneCountInString(got.table[3]); w != tablePaneDefault-tableMarginWhole || len(read.notes) != 0 || len(got.notes) != 3 {
		t.Errorf("rule %d wide, notes %v then %v; want 80 columns and three notes", w, read.notes, got.notes)
	}
	if !slices.ContainsFunc(read.table, func(l string) bool { return strings.Contains(l, "[claude]") }) || !slices.ContainsFunc(got.table, func(l string) bool { return strings.Contains(l, "[w2:p1]") }) {
		t.Errorf("tables\n%s\nthen\n%s\nwant the question's tab label, then its pane ID", strings.Join(read.table, "\n"), strings.Join(got.table, "\n"))
	}
}

// noFixprTyped fails the test when a prompt typed through sw is a /fixpr.
func noFixprTyped(t *testing.T, sw *sendWorld) {
	t.Helper()
	for _, p := range sw.rec.prompts() {
		if _, text, _ := strings.Cut(p, " "); strings.HasPrefix(text, "/fixpr") {
			t.Errorf("an automatic send typed %q", p)
		}
	}
}

// TestAutoSendNeverCreatesFixpr checks that the send after a merge types no
// /fixpr, though it sends the next command of the task.
func TestAutoSendNeverCreatesFixpr(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/mkarch 0001`")
	if res := only(t, mw.tick(time.Minute)); !sentCommand(res) {
		t.Fatalf("auto send = %+v; the test reached no send", res)
	}
	noFixprTyped(t, mw.sendWorld)
}

// TestAutoSendBlockedByStaff checks that automatic sends after a merge refuse
// when staff-active.json is present or unreadable, typing nothing and showing
// no proposal.
func TestAutoSendBlockedByStaff(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		data   []byte
		reason NotSentReason
	}{
		{"staff active", validStaffActiveJSON("w1:p9", 4321), NotSentStaffActive},
		{"staff active unreadable", []byte("{bad"), NotSentStaffUnreadable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mw := newMergeWorld(t, mkarchDocs)
			mw.tick(time.Minute)
			mw.merge(nextBranch, "`/mkarch 0001`")
			recs, err := mw.store.Records(Worktree{path: mw.tree})
			if err != nil {
				t.Fatal(err)
			}
			writeStaffFile(t, recs, staffActiveFile, tc.data)
			out := mw.tick(time.Minute)
			res := only(t, out)
			if sentCommand(res) || len(res.Actions) != 1 || res.Actions[0].Outcome != OutcomeNotSent || res.Actions[0].Reason != tc.reason {
				t.Fatalf("auto send = %+v; want not_sent/%v", res, tc.reason)
			}
			if prompts := mw.rec.prompts(); len(prompts) != 0 {
				t.Errorf("typed %v, want nothing", prompts)
			}
			if len(out.Snapshot.Pending) != 0 {
				t.Errorf("pending = %+v, want none while staff active/unreadable", out.Snapshot.Pending)
			}
		})
	}

	// Mid-tick refusal: staff-active.json appears after buildRows (so the row's
	// StaffActive/StaffUnreadable flags are still false) and before autoSender
	// takes the exclusion; applyMidTickStaffBlock must update the row and
	// suppress any PendingProposal.
	for _, tc := range []struct {
		name           string
		data           []byte
		reason         NotSentReason
		wantActive     bool
		wantUnreadable bool
	}{
		{"mid-tick staff active", validStaffActiveJSON("w1:p9", 4321), NotSentStaffActive, true, false},
		{"mid-tick staff active unreadable", []byte("{bad"), NotSentStaffUnreadable, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mw := newMergeWorld(t, mkarchDocs)
			mw.tick(time.Minute)
			mw.merge(nextBranch, "`/mkarch 0001`")
			recs, err := mw.store.Records(Worktree{path: mw.tree})
			if err != nil {
				t.Fatal(err)
			}
			// Inject staff-active.json when autoSender checks the remote
			// (after buildRows finished, before holdWorkspace/settleHeld).
			mw.rec.replyFunc("git ls-remote origin "+remoteMainRef, func() reply {
				writeStaffFile(t, recs, staffActiveFile, tc.data)
				return reply{out: []byte(mainCommit + "\trefs/heads/main\n")}
			})
			out := mw.tick(time.Minute)
			res := only(t, out)
			if sentCommand(res) || len(res.Actions) != 1 || res.Actions[0].Reason != tc.reason {
				t.Fatalf("mid-tick auto send = %+v; want %v", res, tc.reason)
			}
			if prompts := mw.rec.prompts(); len(prompts) != 0 {
				t.Errorf("typed %v, want nothing", prompts)
			}
			if len(out.Snapshot.Pending) != 0 {
				t.Errorf("pending = %+v, want fallback proposal suppressed on mid-tick %v", out.Snapshot.Pending, tc.reason)
			}
			row := rowOf(t, out.Snapshot, "ws")
			if row.StaffActive != tc.wantActive || row.StaffUnreadable != tc.wantUnreadable {
				t.Errorf("row = %+v; want StaffActive=%v StaffUnreadable=%v", row, tc.wantActive, tc.wantUnreadable)
			}
			if tc.wantUnreadable && row.State != StateNeedsCheck {
				t.Errorf("row.State = %v, want StateNeedsCheck on mid-tick unreadable", row.State)
			}
		})
	}
}

// TestAutoSendAfterStaffReleased checks that a merged PR observed while staff
// was active is not sent until staff-active.json is removed, and is sent
// automatically on the first tick after staff is released.
func TestAutoSendAfterStaffReleased(t *testing.T) {
	t.Parallel()
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/mkarch 0001`")
	recs, err := mw.store.Records(Worktree{path: mw.tree})
	if err != nil {
		t.Fatal(err)
	}
	activePath := writeStaffFile(t, recs, staffActiveFile, validStaffActiveJSON("w1:p9", 4321))

	blocked := mw.tick(time.Minute)
	resBlocked := only(t, blocked)
	if sentCommand(resBlocked) || len(resBlocked.Actions) != 1 || resBlocked.Actions[0].Reason != NotSentStaffActive {
		t.Fatalf("while staff active: auto send = %+v; want NotSentStaffActive", resBlocked)
	}
	if len(mw.rec.prompts()) != 0 {
		t.Fatalf("typed %v while staff active", mw.rec.prompts())
	}

	if err := os.Remove(activePath); err != nil {
		t.Fatal(err)
	}
	released := mw.tick(time.Minute)
	resReleased := only(t, released)
	if !sentCommand(resReleased) {
		t.Fatalf("after staff release: auto send = %+v; want sent", resReleased)
	}
	if want := []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /mkarch 0001", "w1:p2 /new"}; !slices.Equal(mw.rec.prompts(), want) {
		t.Errorf("typed %v, want %v", mw.rec.prompts(), want)
	}
}

// TestAutoSendStaffPane checks that automatic sends skip a verified staff pane
// when selecting the target pane, and refuse with NotSentStaffUnreadable when
// the staff pane's foreground process group changed or staff-pane.json is
// unreadable.
func TestAutoSendStaffPane(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		status string
		screen string
	}{
		{"skips verified idle staff pane", "idle", "claude-idle.ansi"},
		{"skips verified working staff pane in quietness", "working", "claude-working.ansi"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mw := newMergeWorldWith(t, mkarchDocs, "", func(sw *sendWorld) {
				p := &simPane{fakeAgent: fakeAgent{
					Pane: "w1:p3", Workspace: "w1", Kind: "claude", Status: tc.status,
					Dir: sw.byPane["w1:p1"].Dir, Seq: 10, Session: sw.newSession(),
				}, screen: readScreenSample(t, tc.screen)}
				sw.panes = append(sw.panes, p)
				sw.byPane[p.Pane] = p
				sw.agents = append(sw.agents, p.fakeAgent)
			})
			mw.tick(time.Minute)
			mw.merge(nextBranch, "`/mkarch 0001`")
			recs, err := mw.store.Records(Worktree{path: mw.tree})
			if err != nil {
				t.Fatal(err)
			}
			writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p3", 4321))
			mw.rec.reply("herdr pane list", paneListOutput([]fakePane{
				{Pane: "w1:p1", Tab: "w1:t1", Workspace: "w1", Dir: mw.tree, Agent: "claude"},
				{Pane: "w1:p2", Tab: "w1:t2", Workspace: "w1", Dir: mw.tree, Agent: "opencode"},
				{Pane: "w1:p3", Tab: "w1:t3", Workspace: "w1", Dir: mw.tree, Agent: "claude"},
			}))
			mw.rec.reply("herdr pane process-info --pane w1:p3", processInfoOutput("w1:p3", 1000, 4321, 4321))

			res := only(t, mw.tick(time.Minute))
			if !sentCommand(res) || res.Actions[0].Pane != "w1:p1" {
				t.Fatalf("auto send = %+v; want sent to w1:p1", res)
			}
			for _, p := range mw.rec.prompts() {
				if strings.HasPrefix(p, "w1:p3 ") {
					t.Errorf("typed into staff pane: %v", mw.rec.prompts())
				}
			}
		})
	}

	for _, tc := range []struct {
		name        string
		wantProcess StaffPaneStatus
		setup       func(t *testing.T, mw *mergeWorld, recs WorkspaceRecords)
	}{
		{"process group changed blocks auto send", StaffPaneStatusChanged, func(t *testing.T, mw *mergeWorld, recs WorkspaceRecords) {
			writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p1", 4321))
			mw.rec.reply("herdr pane list", paneListOutput([]fakePane{
				{Pane: "w1:p1", Tab: "w1:t1", Workspace: "w1", Dir: mw.tree, Agent: "claude"},
				{Pane: "w1:p2", Tab: "w1:t2", Workspace: "w1", Dir: mw.tree, Agent: "opencode"},
			}))
			mw.rec.reply("herdr pane process-info --pane w1:p1", processInfoOutput("w1:p1", 1000, 9999, 9999))
		}},
		{"unreadable staff-pane blocks auto send", StaffPaneStatusUnreadable, func(t *testing.T, _ *mergeWorld, recs WorkspaceRecords) {
			writeStaffFile(t, recs, staffPaneFile, []byte("{bad"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mw := newMergeWorld(t, mkarchDocs)
			mw.tick(time.Minute)
			mw.merge(nextBranch, "`/mkarch 0001`")
			recs, err := mw.store.Records(Worktree{path: mw.tree})
			if err != nil {
				t.Fatal(err)
			}
			tc.setup(t, mw, recs)

			out := mw.tick(time.Minute)
			res := only(t, out)
			if sentCommand(res) || len(res.Actions) != 1 || res.Actions[0].Reason != NotSentStaffUnreadable {
				t.Fatalf("auto send = %+v; want NotSentStaffUnreadable", res)
			}
			if got := mw.rec.prompts(); len(got) != 0 {
				t.Errorf("typed %v, want nothing", got)
			}
			if row := rowOf(t, out.Snapshot, "ws"); row.State != StateNeedsCheck || row.StaffPaneProcess != tc.wantProcess {
				t.Errorf("row = %+v; want StateNeedsCheck and StaffPaneProcess %v", row, tc.wantProcess)
			}
		})
	}
}
