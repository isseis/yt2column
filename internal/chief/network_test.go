//go:build test && unix

package chief

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestSnapshotRunsOnlyReadsInTheRightPlaces runs a whole snapshot over a
// workspace with an open PR and a workspace proposed a command, with the
// target-redirecting variables set in the process environment, and checks
// every command the tool ran: each is in the recorder's read-only list (the
// recorder fails the test otherwise), gh never sees GH_REPO or GH_HOST, no
// command sees a GIT_ variable, git and gh run only in a task worktree or
// chief's own, and the PR's detail (checks, view) is not gathered.
func TestSnapshotRunsOnlyReadsInTheRightPlaces(t *testing.T) {
	t.Setenv("GH_REPO", "other/repo")
	t.Setenv("GH_HOST", "ghe.example.com")
	t.Setenv("GIT_DIR", "/elsewhere/.git")
	w := newWorld(t)
	review := w.add(fakeWorkspace{ID: "w1", Label: "review", Branch: taskBranch, PRs: openPRJSON})
	propose := w.add(fakeWorkspace{ID: "w2", Label: "propose", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved, Plan: planSample(t, "marker-opus.md")}})
	take(t, w)
	places := []string{w.chiefTree, review, propose}
	sawGH, sawGit := false, false
	for _, c := range w.rec.recorded() {
		switch c.name {
		case ghProgram:
			sawGH = true
			if len(c.args) < 2 || c.args[0] != "pr" || c.args[1] != "list" {
				t.Errorf("gh ran %v; a snapshot reads only the open PR list", c.args)
			}
		case gitProgram:
			sawGit = true
		}
		if c.name != gitProgram && c.name != ghProgram {
			continue
		}
		if !slices.Contains(places, c.dir) {
			t.Errorf("%s ran in %q, not in a task worktree or chief's own", c.line(), c.dir)
		}
		for _, e := range c.env {
			name, _, _ := strings.Cut(e, "=")
			if strings.HasPrefix(name, "GIT_DIR") || strings.HasPrefix(name, "GIT_WORK_TREE") || (c.name == ghProgram && (name == "GH_REPO" || name == "GH_HOST")) {
				t.Errorf("%s ran with %s in its environment", c.line(), name)
			}
		}
	}
	if !sawGH || !sawGit {
		t.Fatalf("the snapshot ran gh=%v git=%v; the test reached nothing", sawGH, sawGit)
	}
}

// TestDetailAndSendRunOnlyReadsInTheRightPlaces runs a detail and a send of
// /runpr with its reset, with the target-redirecting variables set, and
// checks every command: git and gh only read (the recorder fails anything
// outside its read-only list), gh reads only PRs and never sees GH_REPO or
// GH_HOST, both run only in the task worktree or chief's own, and the only
// writes are prompts to the task workspace's panes. It also checks that the
// detail reads only the screens of the workspace's own panes, once each, and
// that the reset reads the screen of the pane it empties once, for the check
// just before its input.
func TestDetailAndSendRunOnlyReadsInTheRightPlaces(t *testing.T) {
	t.Setenv("GH_REPO", "other/repo")
	t.Setenv("GH_HOST", "ghe.example.com")
	sw, tree := detailWorld(t)
	deps := sw.finish()
	sw.endWithReport(sw.firstPane(), makerReport)
	if d, err := Detail(context.Background(), deps, tree); err != nil || d.Detail == nil || d.Detail.Report != ReportFromPane {
		t.Fatalf("Detail = %+v, %v; want the pane's report", d, err)
	}
	isRead := func(c recordedCall) bool {
		return c.name == herdrProgram && len(c.args) > 2 && c.args[0] == herdrAgent && c.args[1] == "read"
	}
	detailCalls := sw.rec.recorded()
	// The detail reads the screens of the workspace's own panes, once each,
	// to rebuild the row the /fixpr proposal depends on (readWorkspace), and
	// no other.
	reads := map[string]int{}
	for _, c := range detailCalls {
		if isRead(c) {
			reads[c.args[2]]++
		}
	}
	for pane, n := range reads {
		if !strings.HasPrefix(pane, "w1:") || n != 1 {
			t.Errorf("the detail read the screen of %s %d times, want the workspace's panes once", pane, n)
		}
	}
	// Every pane of the fixture's workspace is read: a detail that read no
	// screen would pass the loop above.
	for _, p := range sw.panes {
		if reads[p.Pane] != 1 {
			t.Errorf("the detail read the screen of %s %d times, want once", p.Pane, reads[p.Pane])
		}
	}
	out := sendRunpr(t, deps, tree)
	if len(out.Actions) != 2 || out.Actions[1].Outcome != OutcomeSent {
		t.Fatalf("actions = %+v; the test reached no reset", out.Actions)
	}
	// The reset runs from /runpr's input to /clear's; in that span it reads
	// the screen of w1:p1 only for the check just before /clear.
	resetReads, inReset := 0, false
	for _, c := range sw.rec.recorded()[len(detailCalls):] {
		switch {
		case isPrompt(c) && c.args[3] == "/runpr 42":
			inReset = true
		case isPrompt(c) && c.args[3] == "/clear":
			inReset = false
		case inReset && isRead(c) && c.args[2] == "w1:p1":
			resetReads++
		}
	}
	if resetReads != 1 {
		t.Errorf("the reset read the screen of w1:p1 %d times before /clear, want once", resetReads)
	}
	places := []string{sw.chiefTree, tree}
	sawChecks, sawThreads := false, false
	for i, c := range sw.rec.recorded() {
		switch c.name {
		case ghProgram:
			switch {
			case isThreadsRead(c.args):
				// The one GraphQL read the detail makes, for the unresolved
				// threads of the /fixpr proposal; the send of /runpr makes none.
				sawThreads = true
				if c.dir != sw.chiefTree {
					t.Errorf("the threads were read in %q, want chief's own worktree", c.dir)
				}
				if i >= len(detailCalls) {
					t.Errorf("a send of /runpr read the threads: %s", c.line())
				}
			case len(c.args) < 2 || c.args[0] != "pr" || !slices.Contains([]string{"list", "view", "checks"}, c.args[1]):
				t.Errorf("gh ran %v", c.args)
				continue
			default:
				sawChecks = sawChecks || c.args[1] == "checks"
			}
			for _, e := range c.env {
				if name, _, _ := strings.Cut(e, "="); name == "GH_REPO" || name == "GH_HOST" {
					t.Errorf("%s ran with %s", c.line(), name)
				}
			}
		case herdrProgram:
			if isPrompt(c) && !strings.HasPrefix(c.args[2], "w1:") {
				t.Errorf("a prompt went to %s", c.args[2])
			}
			continue
		}
		if !slices.Contains(places, c.dir) {
			t.Errorf("%s ran in %q", c.line(), c.dir)
		}
	}
	if !sawChecks || !sawThreads {
		t.Errorf("gh pr checks ran = %v, the threads read = %v; the test reached no detail", sawChecks, sawThreads)
	}
}

// TestTickRunsOnlyReadsInTheRightPlaces runs the ticks around a merge up to
// its automatic send and the reset, with the target-redirecting variables
// set, and checks every command: git and gh only read (the recorder fails
// anything outside its read-only list), gh reads only PRs and never sees
// GH_REPO or GH_HOST, the remote is read only from chief's worktree, both
// run only in the task worktree or chief's own, and the only writes are
// prompts to the task workspace's panes.
func TestTickRunsOnlyReadsInTheRightPlaces(t *testing.T) {
	t.Setenv("GH_REPO", "other/repo")
	t.Setenv("GH_HOST", "ghe.example.com")
	mw := newMergeWorld(t, mkarchDocs)
	mw.tick(time.Minute)
	mw.merge(nextBranch, "`/mkarch 0001`")
	if res := only(t, mw.tick(time.Minute)); !sentCommand(res) {
		t.Fatalf("auto send = %+v; the test reached no send", res)
	}
	places := []string{mw.chiefTree, mw.tree}
	sawView, sawRemote := false, false
	for _, c := range mw.rec.recorded() {
		switch c.name {
		case ghProgram:
			if len(c.args) < 2 || c.args[0] != "pr" || !slices.Contains([]string{"list", "view"}, c.args[1]) {
				t.Errorf("gh ran %v", c.args)
				continue
			}
			sawView = sawView || c.args[1] == "view"
			for _, e := range c.env {
				if name, _, _ := strings.Cut(e, "="); name == "GH_REPO" || name == "GH_HOST" {
					t.Errorf("%s ran with %s", c.line(), name)
				}
			}
		case gitProgram:
			if c.args[0] == "ls-remote" {
				sawRemote = true
				if c.dir != mw.chiefTree {
					t.Errorf("%s ran in %q, not in chief's worktree", c.line(), c.dir)
				}
			}
		case herdrProgram:
			if isPrompt(c) && !strings.HasPrefix(c.args[2], "w1:") {
				t.Errorf("a prompt went to %s", c.args[2])
			}
			continue
		}
		if !slices.Contains(places, c.dir) {
			t.Errorf("%s ran in %q", c.line(), c.dir)
		}
	}
	if !sawView || !sawRemote {
		t.Errorf("gh pr view ran %v, git ls-remote ran %v; the test reached no merge check", sawView, sawRemote)
	}
}

// TestCreateRunsOnlyInTheRightPlaces runs a whole creation with the
// target-redirecting variables set and checks every command: gh runs only
// the one issue read, in chief's worktree and without GH_REPO or GH_HOST;
// git runs only in chief's worktree and in the worktree made; and every
// write is one the test allowed (the recorder fails any other). The send's
// lookup also reads, with git rev-parse, the directory of every other
// agent; this world has no other agent, so that read is not checked here.
func TestCreateRunsOnlyInTheRightPlaces(t *testing.T) {
	t.Setenv("GH_REPO", "other/repo")
	t.Setenv("GH_HOST", "ghe.example.com")
	cw := newCreateWorld(t, nil)
	if out := cw.create(createIssue); out.Result != CreateMade || out.Mkreq == nil || out.Mkreq.Outcome != OutcomeSent {
		t.Fatalf("Create = %+v; the test reached no send", out)
	}
	ghCalls := 0
	for _, c := range cw.rec.recorded() {
		switch c.name {
		case ghProgram:
			ghCalls++
			if !isIssueRead(c.args) || c.dir != cw.chiefTree {
				t.Errorf("gh ran %s in %q; a creation reads only the issue, in chief's worktree", c.line(), c.dir)
			}
			for _, e := range c.env {
				if name, _, _ := strings.Cut(e, "="); name == "GH_REPO" || name == "GH_HOST" {
					t.Errorf("%s ran with %s", c.line(), name)
				}
			}
		case gitProgram:
			if c.dir != cw.chiefTree && c.dir != cw.tree {
				t.Errorf("%s ran in %q, not in chief's worktree or the one made", c.line(), c.dir)
			}
		}
	}
	if ghCalls != 1 {
		t.Errorf("gh ran %d times, want once", ghCalls)
	}
}

// TestRemoveRunsOnlyInTheRightPlaces runs a whole removal next to another
// task workspace and checks every command: gh never runs; git runs in chief's worktree and in the
// worktree removed, and in the other agent's directory only the two
// rev-parse reads by which the lookup tells task workspaces apart; and the
// only writes are the workspace's close and the worktree's removal (the
// recorder fails any other).
func TestRemoveRunsOnlyInTheRightPlaces(t *testing.T) {
	t.Parallel()
	sw := newSendWorld(t)
	other := sw.addTask(fakeWorkspace{ID: "w1", Label: "other", Branch: taskBranch}, "claude")
	rs := addRemovalWorkspace(t, sw)
	rs.allowRemoval()
	lookup := [][]string{{"rev-parse", "--path-format=absolute", "--git-common-dir"}, {"rev-parse", "--show-toplevel"}}
	if out := rs.remove(sw.finish(), rs.tree); out.Result != RemoveDone {
		t.Fatalf("Remove = %+v; the test reached no removal", out)
	}
	sawTree, sawOther := false, false
	for _, c := range sw.rec.recorded() {
		switch c.name {
		case ghProgram:
			t.Errorf("gh ran %s; a removal reads nothing from GitHub", c.line())
		case gitProgram:
			sawTree = sawTree || c.dir == rs.tree
			if c.dir == other {
				sawOther = true
				if !slices.ContainsFunc(lookup, func(l []string) bool { return slices.Equal(c.args, l) }) {
					t.Errorf("%s ran in the other workspace's directory; only the lookup's reads may", c.line())
				}
				continue
			}
			if c.dir != sw.chiefTree && c.dir != rs.tree {
				t.Errorf("%s ran in %q, not in chief's worktree or the one removed", c.line(), c.dir)
			}
		}
	}
	if !sawTree || !sawOther {
		t.Errorf("git ran in the worktree %v and in the other directory %v; the test reached neither the checks nor the lookup", sawTree, sawOther)
	}
	if got, want := writesOf(sw.rec), rs.removalWrites(); !slices.Equal(got, want) {
		t.Errorf("writes %q, want %q", got, want)
	}
}

// TestFixprSendRunsOnlyReadsInTheRightPlaces sends /fixpr with the
// target-redirecting variables set and checks every command: the only gh calls
// are PR reads and the threads query, none sees GH_REPO or GH_HOST, git runs
// only in the task worktree or chief's own, the only fetch is `fetch origin
// main` in chief's own worktree, and the only writes are prompts to the task
// workspace's panes.
func TestFixprSendRunsOnlyReadsInTheRightPlaces(t *testing.T) {
	t.Setenv("GH_REPO", "other/repo")
	t.Setenv("GH_HOST", "ghe.example.com")
	t.Setenv("GIT_DIR", "/nonexistent")
	sw, tree, _ := fixprWorld(t, false)
	deps := sw.finish()
	d := detailOf(t, deps, tree)
	item := ItemID(DetailOutcome{Detail: &d}.Output().Fixpr.Proposal.ID)
	calls := len(sw.rec.recorded())
	out := sendFixpr(t, deps, tree, item)
	if len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeSent {
		t.Fatalf("send = %+v; the test reached no send", out.Actions)
	}
	sawFetch, sawThreads := false, false
	for _, c := range sw.rec.recorded()[calls:] {
		switch c.name {
		case ghProgram:
			switch {
			case isThreadsRead(c.args):
				sawThreads = true
				if c.dir != sw.chiefTree {
					t.Errorf("the threads were read in %q, want chief's own worktree", c.dir)
				}
			case len(c.args) >= 2 && c.args[0] == "pr" && slices.Contains([]string{"list", "view"}, c.args[1]):
			default:
				t.Errorf("gh ran %v", c.args)
			}
			for _, e := range c.env {
				if name, _, _ := strings.Cut(e, "="); name == "GH_REPO" || name == "GH_HOST" {
					t.Errorf("%s ran with %s", c.line(), name)
				}
			}
		case gitProgram:
			for _, e := range c.env {
				if name, _, _ := strings.Cut(e, "="); name == "GIT_DIR" {
					t.Errorf("%s ran with GIT_DIR", c.line())
				}
			}
			if c.args[0] == "fetch" {
				sawFetch = true
				if c.dir != sw.chiefTree || !slices.Equal(c.args, []string{"fetch", "origin", "main"}) {
					t.Errorf("%s ran in %q, want only `fetch origin main` in chief's own worktree", c.line(), c.dir)
				}
			}
			if !slices.Contains([]string{sw.chiefTree, tree}, c.dir) {
				t.Errorf("%s ran in %q", c.line(), c.dir)
			}
		case herdrProgram:
			if isPrompt(c) && !strings.HasPrefix(c.args[2], "w1:") {
				t.Errorf("a prompt went to %s", c.args[2])
			}
		}
	}
	if !sawFetch || !sawThreads {
		t.Errorf("fetch ran = %v, threads read = %v; the send read neither", sawFetch, sawThreads)
	}
}

// staffGitReads are the git subcommands a staff workflow runs: each reads
// the repository, and fetch updates only origin/main.
var staffGitReads = []string{"diff", "fetch", "grep", "ls-files", "merge-base", "rev-parse", "show", "status"}

// TestStaffRunsOnlyReadsInTheRightPlaces runs a staff workflow from its start
// to its end (/fixpr, then /runpr, then the merge) and a release, with the
// target-redirecting variables set, and checks every command: gh reads only
// the PR's view and its threads, never seeing GH_REPO or GH_HOST; git runs
// only its reads, only in the task worktree, its only fetch `fetch origin main`, never seeing
// GIT_DIR; ps runs only in the form that lists the parents; and the only
// writes are prompts to the worker panes of staff's workspace.
func TestStaffRunsOnlyReadsInTheRightPlaces(t *testing.T) {
	t.Setenv("GH_REPO", "other/repo")
	t.Setenv("GH_HOST", "ghe.example.com")
	t.Setenv("GIT_DIR", "/nonexistent")
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	w.start(deps)
	w.onSleep = w.finishAfter(w.claude, 2*time.Minute, func() { w.threads = []bool{true} })
	staffNextOK(t, deps)
	w.onSleep = w.finishAfter(w.opencode, 2*time.Minute, func() { w.state = "MERGED" })
	if out := staffNextOK(t, deps); out.Kind != StaffNextEnded {
		t.Fatalf("the workflow = %+v; the test reached no end", out)
	}
	if _, err := StaffRelease(context.Background(), deps); err != nil {
		t.Fatal(err)
	}
	saw := map[string]struct{}{}
	for _, c := range w.rec.recorded() {
		switch c.name {
		case ghProgram:
			switch {
			case isThreadsRead(c.args):
				saw["threads"] = struct{}{}
			case slices.Equal(c.args, []string{"pr", "view", "42", "--json", staffPRFields}):
				saw["view"] = struct{}{}
			default:
				t.Errorf("gh ran %v", c.args)
			}
			if c.dir != w.tree {
				t.Errorf("%s ran in %q, want the task worktree", c.line(), c.dir)
			}
			for _, e := range c.env {
				if name, _, _ := strings.Cut(e, "="); name == "GH_REPO" || name == "GH_HOST" {
					t.Errorf("%s ran with %s", c.line(), name)
				}
			}
		case gitProgram:
			for _, e := range c.env {
				if name, _, _ := strings.Cut(e, "="); name == "GIT_DIR" {
					t.Errorf("%s ran with GIT_DIR", c.line())
				}
			}
			if !slices.Contains(staffGitReads, c.args[0]) {
				t.Errorf("git ran %s, which is not a read staff makes", c.line())
			}
			if c.args[0] == "fetch" {
				saw["fetch"] = struct{}{}
				if !slices.Equal(c.args, []string{"fetch", "origin", "main"}) {
					t.Errorf("git ran %s", c.line())
				}
			}
			if c.dir != w.tree {
				t.Errorf("%s ran in %q, want the task worktree", c.line(), c.dir)
			}
		case psProgram:
			saw["ps"] = struct{}{}
			if !slices.Equal(c.args, psArgs) {
				t.Errorf("ps ran %v", c.args)
			}
		case herdrProgram:
			if isPrompt(c) && c.args[2] != "w1:p1" && c.args[2] != "w1:p2" {
				t.Errorf("a prompt went to %s", c.args[2])
			}
		default:
			t.Errorf("%s ran", c.line())
		}
	}
	for _, what := range []string{"threads", "view", "fetch", "ps"} {
		if _, ok := saw[what]; !ok {
			t.Errorf("the workflow ran no %s; the test reached less than it claims", what)
		}
	}
	if got := writesOf(w.rec); len(got) != len(w.rec.prompts()) {
		t.Errorf("writes %q; want only the prompts %q", got, w.rec.prompts())
	}
}

// TestRecorderPassesOnlyTheFixedCIRead pins the recorder's rule for the CI
// read: only the whole call ghci makes passes; another `gh api graphql` call,
// a prefix of the call, or a call with more arguments fails the test.
func TestRecorderPassesOnlyTheFixedCIRead(t *testing.T) {
	t.Parallel()
	good := ciReadArgs("octo-org", "yt2column", 41)
	if good == nil || !isReadOnly(recordedCall{name: ghProgram, args: good}) {
		t.Fatalf("the call of ghci is not read-only: %v", good)
	}
	queryAt := len(good) - 1
	with := func(edit func([]string) []string) []string { return edit(slices.Clone(good)) }
	bad := map[string][]string{
		"a mutation":    with(func(a []string) []string { a[queryAt] = "query=mutation { addComment }"; return a }),
		"another query": with(func(a []string) []string { a[queryAt] += " "; return a }),
		"a method":      with(func(a []string) []string { return append(a, "-X", "POST") }),
		"no query":      good[:queryAt-1],
	}
	for name, args := range bad {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if isReadOnly(recordedCall{name: ghProgram, args: args}) {
				t.Errorf("the recorder passes %v", args)
			}
		})
	}
}
