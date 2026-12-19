//go:build test

package chief

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cachelock"
	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/harnessmapping"
)

// The staff tests run one at a time, never in parallel with other tests: a
// staff subcommand takes the staff exclusion and the worktree's exclusion
// again soon after it or an earlier call closed them, and flock(2) keeps a
// lock while a process forked by another test, not yet past its exec, still
// holds the descriptor. Run in parallel with tests that start processes, the
// second take would fail now and then for that reason alone.

// staffNextOK runs staff-next and requires it to return without an error.
func staffNextOK(t *testing.T, deps Deps) StaffNextOutcome {
	t.Helper()
	out, err := StaffNext(context.Background(), deps)
	if err != nil {
		t.Fatalf("StaffNext: %v", err)
	}
	return out
}

// activeState returns whether the worktree is staff-active.
func (w *staffWorld) activeState(deps Deps) StaffActiveState {
	w.t.Helper()
	records, ok, err := deps.Store.existingRecords(mustTree(w.t, deps, w.tree))
	if err != nil {
		w.t.Fatal(err)
	}
	if !ok {
		return StaffActiveNone
	}
	state, _, err := records.StaffActive()
	if err != nil {
		w.t.Fatal(err)
	}
	return state
}

// active returns the staff-active record, which must exist.
func (w *staffWorld) active(deps Deps) StaffActiveRecord {
	w.t.Helper()
	state, rec, err := w.records(deps).StaffActive()
	if err != nil || state != StaffActivePresent {
		w.t.Fatalf("staff-active = %v, %v", state, err)
	}
	return *rec
}

// assignments returns the run's assignments.
func (w *staffWorld) assignments(deps Deps, run string) []Assignment {
	w.t.Helper()
	as, err := w.records(deps).Assignments(run)
	if err != nil {
		w.t.Fatal(err)
	}
	return as
}

// runEnd returns the run's end record, which must exist.
func (w *staffWorld) runEnd(deps Deps, run string) StaffRunEnd {
	w.t.Helper()
	end, err := w.records(deps).ReadStaffRunEnd(run)
	if err != nil || end == nil {
		w.t.Fatalf("run end = %+v, %v", end, err)
	}
	return *end
}

// requireStop checks a stopped outcome's reason and whether it released
// the worktree, and that the run's end and staff-active agree.
func requireStop(t *testing.T, w *staffWorld, deps Deps, run string, out StaffNextOutcome, reason StaffStopReason, released bool) {
	t.Helper()
	if out.Kind != StaffNextStopped || out.Stop != reason || out.Released != released {
		t.Fatalf("outcome = %+v; want stopped %s, released %t", out, reason.Name(), released)
	}
	if !released {
		if w.activeState(deps) != StaffActivePresent {
			t.Error("staff-active was removed by a stop that keeps it")
		}
		return
	}
	if w.activeState(deps) != StaffActiveNone {
		t.Error("staff-active is left after a stop that released it")
	}
	if end := w.runEnd(deps, run); end.Result != staffRunStopped || end.Stop == nil || *end.Stop != reason.Name() {
		t.Errorf("run end = %+v; want stopped %s", end, reason.Name())
	}
}

// TestStaffStartConditions checks each start condition: one that does not
// hold leaves the worktree as it was and is returned with its number and
// reason, and the PR's three conditions are returned together.
func TestStaffStartConditions(t *testing.T) {
	type failure = StaffStartFailure
	cases := map[string]struct {
		setup func(w *staffWorld, deps Deps)
		want  []failure
		// active is set where staff-active exists before the start.
		active bool
	}{
		"closed":     {setup: func(w *staffWorld, _ Deps) { w.state = "CLOSED" }, want: []failure{{1, staffPRNotOpen}}},
		"merged":     {setup: func(w *staffWorld, _ Deps) { w.state = "MERGED" }, want: []failure{{1, staffPRNotOpen}}},
		"other base": {setup: func(w *staffWorld, _ Deps) { w.baseRef = "release" }, want: []failure{{2, staffBaseNotMain}}},
		"fork":       {setup: func(w *staffWorld, _ Deps) { w.cross = true }, want: []failure{{3, staffCrossRepository}}},
		"all three of the PR": {
			setup: func(w *staffWorld, _ Deps) { w.state, w.baseRef, w.cross = "CLOSED", "release", true },
			want:  []failure{{1, staffPRNotOpen}, {2, staffBaseNotMain}, {3, staffCrossRepository}},
		},
		"other branch": {setup: func(w *staffWorld, _ Deps) { w.headRef = "other" }, want: []failure{{4, staffBranchMismatch}}},
		"other head":   {setup: func(w *staffWorld, _ Deps) { w.prHead = strings.Repeat("1", 40) }, want: []failure{{5, staffHeadMismatch}}},
		"untracked file": {
			setup: func(w *staffWorld, _ Deps) { writeRepoFile(w.t, w.tree, "new.txt", "x\n") },
			want:  []failure{{6, staffWorkTreeDirty}},
		},
		"hidden change": {
			setup: func(w *staffWorld, _ Deps) {
				writeRepoFile(w.t, w.tree, "docs/tasks/0001_test_task/01_requirements.md", "edited\n")
				runGit(w.t, w.tree, w.gitEnv, "update-index", "--assume-unchanged", "docs/tasks/0001_test_task/01_requirements.md")
			},
			want: []failure{{6, staffWorkTreeDirty}},
		},
		"active": {
			setup:  func(w *staffWorld, deps Deps) { w.start(deps) },
			want:   []failure{{7, staffActiveExists}},
			active: true,
		},
		"unfinished assignment": {
			setup: func(w *staffWorld, deps Deps) {
				held := w.lock(deps)
				defer func() { _ = held.Close() }()
				if err := held.BeginAssignment(validAssignmentStart(testStaffRunID, 1, WorkflowStepRunpr)); err != nil {
					w.t.Fatal(err)
				}
			},
			want: []failure{{8, staffUnfinished}},
		},
		"chief stopped": {
			setup: func(w *staffWorld, deps Deps) {
				held := w.lock(deps)
				defer func() { _ = held.Close() }()
				if err := held.Stop("unknown", "", "", w.now()); err != nil {
					w.t.Fatal(err)
				}
			},
			want: []failure{{9, staffChiefStopped}},
		},
		"chief sending": {
			setup: func(w *staffWorld, deps Deps) {
				held := w.lock(deps)
				w.t.Cleanup(func() { _ = held.Close() })
			},
			want: []failure{{9, staffWorkspaceBusy}},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newStaffWorld(t)
			deps := w.finish()
			tc.setup(w, deps)
			before := w.stateFiles()
			out, err := StaffStart(context.Background(), deps, prNumber(t, "42"))
			if err != nil {
				t.Fatalf("StaffStart: %v", err)
			}
			if out.Started || !slices.Equal(out.Failures, tc.want) {
				t.Errorf("outcome = %+v; want not started with %v", out, tc.want)
			}
			// A check under the worktree's exclusion takes the staff
			// exclusion's lock first, which leaves its lock file.
			if after := w.stateFiles(); !maps.Equal(withoutStaffNext(before), withoutStaffNext(after)) {
				t.Errorf("a failed check changed the state directory:\nbefore %v\nafter  %v", before, after)
			}
			if !tc.active && w.activeState(deps) == StaffActivePresent {
				t.Error("staff-active was created")
			}
		})
	}
	// Every condition holds: the workflow starts.
	w := newStaffWorld(t)
	w.start(w.finish())
}

// withoutStaffNext returns files without the staff exclusion's directory.
func withoutStaffNext(files map[string]string) map[string]string {
	out := maps.Clone(files)
	maps.DeleteFunc(out, func(name, _ string) bool { return strings.Contains(name, "/"+staffNextDir+"/") })
	return out
}

// lock takes the worktree's exclusion, creating its directory.
func (w *staffWorld) lock(deps Deps) *HeldWorkspace {
	w.t.Helper()
	records, err := deps.Store.Records(mustTree(w.t, deps, w.tree))
	if err != nil {
		w.t.Fatal(err)
	}
	held, err := records.Lock()
	if err != nil {
		w.t.Fatal(err)
	}
	return held
}

// TestStaffStartFetchRetry checks that staff-start tries a failed fetch again
// staffFetchRetryWait apart: one that passes on the third try starts, and
// one that fails three times does not, with nothing created.
func TestStaffStartFetchRetry(t *testing.T) {
	for failures, started := range map[int]bool{2: true, 3: false} {
		w := newStaffWorld(t)
		deps := w.finish()
		tries := 0
		w.rec.replyFunc("git fetch origin main", func() reply {
			if tries++; tries <= failures {
				return reply{err: errors.New("cannot lock ref")}
			}
			return reply{}
		})
		var waits []time.Duration
		w.onSleep = func(_ time.Time, d time.Duration) { waits = append(waits, d) }
		before := w.stateFiles()
		out, err := StaffStart(context.Background(), deps, prNumber(t, "42"))
		if err != nil {
			t.Fatal(err)
		}
		if !started && !maps.Equal(before, w.stateFiles()) {
			t.Errorf("%d failures: the start that did not start changed the state directory", failures)
		}
		if out.Started != started || tries != 3 || !slices.Equal(waits, []time.Duration{staffFetchRetryWait, staffFetchRetryWait}) {
			t.Errorf("%d failures: started %t after %d tries and waits %v", failures, out.Started, tries, waits)
		}
		if !started && !slices.Equal(out.Failures, []StaffStartFailure{{0, staffFetchFailed}}) {
			t.Errorf("failures = %v", out.Failures)
		}
	}
}

// TestStaffStartCreatesActiveOnce checks the records a start writes: the
// staff-active record with a random run ID, the PR, the staff pane and its
// process group, and the blob IDs of the start definitions at the head; the
// staff pane record; the staff row's model pattern in the output; and that
// a second start fails on condition 7 and changes nothing.
func TestStaffStartCreatesActiveOnce(t *testing.T) {
	w := newStaffWorld(t)
	deps := w.finish()
	out, err := StaffStart(context.Background(), deps, prNumber(t, "42"))
	if err != nil || !out.Started {
		t.Fatalf("StaffStart = %+v, %v", out, err)
	}
	if out.StaffModelPattern != "claude-haiku-*" || out.PR != staffPR {
		t.Errorf("output = %+v", out)
	}
	rec := w.active(deps)
	blob := func(path string) string {
		return strings.TrimSpace(runGit(t, w.tree, w.gitEnv, "rev-parse", w.head+":"+path))
	}
	want := StaffStartDefs{RunprMD: blob(staffRunprDef), FixprMD: blob(staffFixprDef), SettingsJSON: blob(staffSettingsDef)}
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(rec.Run) || rec.PR != staffPR || rec.Pane.String() != staffPaneID || rec.PGID != 900 || rec.StartDefs != want || rec.Workflow != staffWorkflowRunpr {
		t.Errorf("staff-active = %+v; want defs %+v", rec, want)
	}
	pane, err := w.records(deps).StaffPane()
	if err != nil || pane == nil || pane.Pane.String() != staffPaneID || pane.PGID != 900 {
		t.Errorf("staff pane = %+v, %v", pane, err)
	}
	before := w.stateFiles()
	again, err := StaffStart(context.Background(), deps, prNumber(t, "42"))
	if err != nil || again.Started || !slices.Equal(again.Failures, []StaffStartFailure{{7, staffActiveExists}}) {
		t.Errorf("second start = %+v, %v", again, err)
	}
	if after := w.stateFiles(); !maps.Equal(before, after) {
		t.Error("the second start changed the records")
	}
}

// TestStaffStartFromOpenCodePane checks that a start called under the
// OpenCode worker's pane does not start, and that one called from no pane of
// the worktree is refused, both with nothing written.
func TestStaffStartFromOpenCodePane(t *testing.T) {
	w := newStaffWorld(t)
	w.ps += "  970   930\n"
	w.ppid = 970
	deps := w.finish()
	before := w.stateFiles()
	out, err := StaffStart(context.Background(), deps, prNumber(t, "42"))
	if err != nil || out.Started || !slices.Equal(out.Failures, []StaffStartFailure{{0, staffNotClaude}}) {
		t.Errorf("from the OpenCode pane: %+v, %v", out, err)
	}
	deps.Env.PPID = 1
	if _, err := StaffStart(context.Background(), deps, prNumber(t, "42")); !errors.Is(err, errNotStaffPane) {
		t.Errorf("from no pane: error = %v, want a refusal", err)
	}
	if after := w.stateFiles(); !maps.Equal(before, after) {
		t.Error("a start that did not start changed the state directory")
	}
}

// TestStaffStartRefusesNonClaudeStaffRow checks that a staff row of C's
// routing table that names OpenCode keeps the workflow from starting.
func TestStaffStartRefusesNonClaudeStaffRow(t *testing.T) {
	w := newStaffWorld(t)
	w.commit("main", func() {
		edited := strings.Replace(string(repoContext(t)), "| `staff` | `/staff` | Claude Code | `claude-haiku-*` | `-` |", "| `staff` | `/staff` | OpenCode | `claude-haiku-*` | `-` |", 1)
		writeRepoFile(t, w.tree, ".claude/commands/_context.md", edited)
	})
	deps := w.finish()
	out, err := StaffStart(context.Background(), deps, prNumber(t, "42"))
	if err != nil || out.Started || !slices.Equal(out.Failures, []StaffStartFailure{{0, staffRowNotClaude}}) {
		t.Errorf("outcome = %+v, %v; want not started on the staff row", out, err)
	}
	if w.activeState(deps) == StaffActivePresent {
		t.Error("staff-active was created")
	}
}

// TestStaffNextAssignmentStartAndEnd runs a workflow from its start: with an
// unresolved thread the first call sends /fixpr to the Claude Code worker on
// the documents row, waits for it to end, and records the end; with the
// thread resolved the second sends /runpr --staff to the OpenCode worker;
// with the PR merged the workflow ends and staff-active is removed.
func TestStaffNextAssignmentStartAndEnd(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	w.start(deps)
	run := w.active(deps).Run
	w.onSleep = w.finishAfter(w.claude, 2*time.Minute, func() { w.threads = []bool{true} })
	out := staffNextOK(t, deps)
	if out.Kind != StaffNextAssigned || out.Step != WorkflowStepFixpr || out.Pane != "w1:p1" || out.Assignment != 1 ||
		out.Outcome != AssignmentOutcomeNoThreads || out.Model != "opus" || out.Effort != "medium" || out.Agent != paneinput.AgentClaudeCode {
		t.Fatalf("first call = %+v", out)
	}
	w.onSleep = w.finishAfter(w.opencode, 2*time.Minute, func() { w.state = "MERGED" })
	out = staffNextOK(t, deps)
	if out.Kind != StaffNextEnded || out.Step != WorkflowStepRunpr || out.Pane != "w1:p2" || out.Assignment != 2 || !out.Released || out.Outcome != AssignmentOutcomeMerged {
		t.Fatalf("second call = %+v", out)
	}
	want := []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /effort medium", "w1:p1 /fixpr 42", "w1:p2 /new", "w1:p2 /runpr 42 --staff"}
	if got := w.rec.prompts(); !slices.Equal(got, want) {
		t.Errorf("prompts = %q, want %q", got, want)
	}
	as := w.assignments(deps, run)
	if len(as) != 2 || as[0].End == nil || as[1].End == nil {
		t.Fatalf("assignments = %+v", as)
	}
	first, second := as[0], as[1]
	if s := first.Start; s.Step != "fixpr" || s.Command != "fixpr" || s.Pane != "w1:p1" || s.Agent != "claude_code" || s.Model != "opus" || s.Effort != "medium" ||
		s.Head != w.head || s.Threads != 1 || s.Class == nil || *s.Class != "documents" || s.Branch != "feature" || s.PR == nil || *s.PR != staffPR {
		t.Errorf("first start = %+v", s)
	}
	if e := first.End; e.Result != assignmentResultOutcome || e.Outcome == nil || *e.Outcome != "no_threads" || e.Next == nil || *e.Next != "runpr" ||
		!slices.Equal(e.Inputs, []string{"clear", "model", "effort", "command"}) || e.Session == nil || *e.Session != w.claude.Session || e.Threads == nil || *e.Threads != 0 {
		t.Errorf("first end = %+v", e)
	}
	if s := second.Start; s.Step != "runpr" || s.Command != "runpr" || s.Agent != "opencode" || s.Model != repositoryModel(t, "runpr") || s.Effort != "high" || s.Class != nil || s.Threads != 0 {
		t.Errorf("second start = %+v", s)
	}
	if e := second.End; e.Outcome == nil || *e.Outcome != "merged" || e.Next == nil || *e.Next != staffNextEnd || !slices.Equal(e.Inputs, []string{"new", "command"}) || e.Session != nil {
		t.Errorf("second end = %+v", e)
	}
	if end := w.runEnd(deps, run); end.Result != staffRunEnded || end.Stop != nil || end.PR != staffPR {
		t.Errorf("run end = %+v", end)
	}
	if w.activeState(deps) != StaffActiveNone {
		t.Error("staff-active is left after the workflow ended")
	}
}

// TestStaffNextEndsOnMergedOrClosed checks that a workflow whose PR is
// merged or closed before its first assignment ends without a send.
func TestStaffNextEndsOnMergedOrClosed(t *testing.T) {
	for _, state := range []string{"MERGED", "CLOSED"} {
		w := newStaffWorld(t)
		deps := w.finish()
		w.start(deps)
		run := w.active(deps).Run
		w.state = state
		// The worktree's checks are not made for a PR that is no longer open.
		w.headRef = "other"
		out := staffNextOK(t, deps)
		if out.Kind != StaffNextEnded || !out.Released || len(w.rec.prompts()) != 0 {
			t.Errorf("%s: outcome = %+v, prompts %q", state, out, w.rec.prompts())
		}
		if end := w.runEnd(deps, run); end.Result != staffRunEnded {
			t.Errorf("%s: run end = %+v", state, end)
		}
	}
}

// TestStaffNextFromOtherPaneTypesNothing checks that staff-next called from
// a worker's pane, from staff's pane after its process changed, or with no
// staff-active record is refused with nothing typed and the state directory
// unchanged byte for byte, the staff exclusion's directory included.
func TestStaffNextFromOtherPaneTypesNothing(t *testing.T) {
	w := newStaffWorld(t)
	deps := w.finish()
	none, err := StaffNext(context.Background(), deps)
	if r, ok := ancestryRefusalOf(err); !ok || r != AncestryUnverifiable {
		t.Errorf("no staff-active: %+v, %v; want an unverifiable refusal", none, err)
	}
	w.start(deps)
	before := w.stateFiles()
	worker := deps
	worker.Env.PPID = workerPPID
	if _, err := StaffNext(context.Background(), worker); !errors.Is(err, errNotStaffPane) {
		t.Errorf("from the worker: error = %v", err)
	} else if r, _ := ancestryRefusalOf(err); r != AncestryNotAncestor {
		t.Errorf("from the worker: refusal = %v, want not_ancestor", r)
	}
	w.rec.reply("herdr pane process-info --pane "+staffPaneID, processInfoOutput(staffPaneID, 800, 901, 901))
	if _, err := StaffNext(context.Background(), deps); !errors.Is(err, errNotStaffPane) {
		t.Errorf("after the process changed: error = %v", err)
	} else if r, _ := ancestryRefusalOf(err); r != AncestryProcessChanged {
		t.Errorf("after the process changed: refusal = %v, want process_changed", r)
	}
	if p := w.rec.prompts(); len(p) != 0 {
		t.Errorf("prompts = %q", p)
	}
	if after := w.stateFiles(); !maps.Equal(before, after) {
		t.Errorf("the state directory changed:\nbefore %v\nafter  %v", before, after)
	}
}

// TestStaffNextStopReasons checks the stops found before any input: each
// types nothing, writes the run's end with its reason, and removes
// staff-active.
func TestStaffNextStopReasons(t *testing.T) {
	cases := map[string]struct {
		before func(w *staffWorld) // before finish
		after  func(w *staffWorld) // after the start
		reason StaffStopReason
		detail string
	}{
		"conflict":          {after: func(w *staffWorld) { w.mergeable = "CONFLICTING" }, reason: StaffStopConflict},
		"branch moved away": {after: func(w *staffWorld) { w.headRef = "other" }, reason: StaffStopDrift, detail: staffBranchMismatch},
		"head moved":        {after: func(w *staffWorld) { w.prHead = strings.Repeat("1", 40) }, reason: StaffStopDrift, detail: staffHeadMismatch},
		"base moved":        {after: func(w *staffWorld) { w.baseRef = "release" }, reason: StaffStopDrift, detail: staffBaseNotMain},
		"start definition changed": {
			after: func(w *staffWorld) {
				w.commit("feature", func() { writeRepoFile(w.t, w.tree, staffRunprDef, "# changed\n") })
			},
			reason: StaffStopDefinition, detail: staffDefsChanged,
		},
		"fixpr definition differs from C": {
			after: func(w *staffWorld) {
				w.threads = []bool{false}
				w.commit("main", func() { writeRepoFile(w.t, w.tree, staffFixprDef, "# newer\n") })
			},
			reason: StaffStopDefinition, detail: conflictReasonDefinitionDiffers,
		},
		"work tree changed": {
			after:  func(w *staffWorld) { writeRepoFile(w.t, w.tree, "new.txt", "x\n") },
			reason: StaffStopDefinition, detail: staffWorkTreeDirty,
		},
		"routing table unreadable": {
			after: func(w *staffWorld) {
				w.commit("main", func() {
					edited := strings.Replace(string(repoContext(w.t)), "| `runpr` | `/runpr` | OpenCode |", "| `runpr` | `/runpr` | Nobody |", 1)
					writeRepoFile(w.t, w.tree, ".claude/commands/_context.md", edited)
				})
			},
			reason: StaffStopRoutingTable, detail: staffRoutingUnreadable,
		},
		"no destination": {
			before: func(w *staffWorld) {
				w.panes = slices.DeleteFunc(w.panes, func(p *simPane) bool { return p == w.opencode })
			},
			reason: StaffStopNoPane, detail: staffPaneAmbiguous,
		},
		"input left": {
			before: func(w *staffWorld) { w.claude.screen = readScreenSample(w.t, "claude-input-left.ansi") },
			after:  func(w *staffWorld) { w.threads = []bool{false} },
			reason: StaffStopInputLeft, detail: NotSentInputLeft.String(),
		},
		"human input": {
			before: func(w *staffWorld) { w.claude.ran = "/mkarch 0001" },
			after: func(w *staffWorld) {
				w.threads = []bool{false}
				w.appendTranscript(w.claude, typedLine("look at this first"))
			},
			reason: StaffStopHumanInput,
		},
		"PR unreadable":      {after: func(w *staffWorld) { w.viewErr = errors.New("offline") }, reason: StaffStopUnreadable, detail: staffPRUnreadable},
		"threads unreadable": {after: func(w *staffWorld) { w.threadsErr = errors.New("offline") }, reason: StaffStopUnreadable, detail: staffThreadsUnreadable},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newStaffWorld(t)
			if tc.before != nil {
				tc.before(w)
			}
			deps := w.finish()
			w.start(deps)
			run := w.active(deps).Run
			if tc.after != nil {
				tc.after(w)
			}
			out := staffNextOK(t, deps)
			requireStop(t, w, deps, run, out, tc.reason, true)
			if out.Detail != tc.detail {
				t.Errorf("detail = %q, want %q", out.Detail, tc.detail)
			}
			if p := w.rec.prompts(); len(p) != 0 {
				t.Errorf("prompts = %q; a stop before input types nothing", p)
			}
		})
	}
}

// TestStaffNextModelOrEffortStops checks a model or effort that is not
// confirmed: before the assignment begins (OpenCode's status line without
// the effort) nothing is typed or recorded and the run is released; after an
// input (a /model with no record) the assignment's start is kept without an
// end and staff-active stays.
func TestStaffNextModelOrEffortStops(t *testing.T) {
	t.Run("before the first input", func(t *testing.T) {
		w := newStaffWorld(t)
		w.opencode.screen = readScreenSample(t, "opencode-model-no-effort.ansi")
		deps := w.finish()
		w.start(deps)
		run := w.active(deps).Run
		out := staffNextOK(t, deps)
		requireStop(t, w, deps, run, out, StaffStopModelOrEffort, true)
		if len(w.rec.prompts()) != 0 {
			t.Errorf("prompts = %q", w.rec.prompts())
		}
		// The status line is read before the assignment begins, so no
		// assignment is recorded.
		if as := w.assignments(deps, run); len(as) != 0 {
			t.Errorf("assignments = %+v; want none", as)
		}
	})
	// A /model or /effort that the transcript records as a switch to
	// another model or effort stops the workflow after an input.
	for _, tc := range []struct {
		input    string
		switchTo func(w *staffWorld, p *simPane) error
	}{
		{"/model ", func(w *staffWorld, p *simPane) error {
			return w.writeTranscript(p, p.Session, switchLine("Sonnet 5.5"))
		}},
		{"/effort ", func(w *staffWorld, p *simPane) error {
			return w.writeTranscript(p, p.Session, effortSwitchLine("low", "this session only"))
		}},
	} {
		t.Run("after an input switching to another "+tc.input, func(t *testing.T) {
			w := newStaffWorld(t)
			w.threads = []bool{false}
			deps := w.finish()
			prev := w.react
			typed := false
			w.react = func(p *simPane, text string) error {
				if strings.HasPrefix(text, tc.input) {
					typed = true
					return tc.switchTo(w, p)
				}
				return prev(p, text)
			}
			w.start(deps)
			run := w.active(deps).Run
			out := staffNextOK(t, deps)
			if !typed {
				t.Fatalf("no %s was typed; the case reaches nothing", tc.input)
			}
			requireStop(t, w, deps, run, out, StaffStopModelOrEffort, false)
			if as := w.assignments(deps, run); len(as) != 1 || as[0].End != nil {
				t.Errorf("assignments = %+v; want the start kept without an end", as)
			}
		})
	}
}

// TestStaffNextKeepsRecordsAfterInput checks a command that does not start:
// the stop keeps staff-active and the assignment's start; the next call
// stops on the send whose arrival is unknown with nothing typed or written;
// and staff-release then closes the assignment as released and the run.
func TestStaffNextKeepsRecordsAfterInput(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	prev := w.react
	w.react = func(p *simPane, text string) error {
		if strings.HasPrefix(text, "/fixpr ") {
			return nil
		}
		return prev(p, text)
	}
	w.start(deps)
	run := w.active(deps).Run
	out := staffNextOK(t, deps)
	requireStop(t, w, deps, run, out, StaffStopNotStarted, false)
	if out.Assignment != 1 || out.Pane != "w1:p1" {
		t.Errorf("outcome = %+v", out)
	}
	prompts := w.rec.prompts()
	before := w.stateFiles()
	again := staffNextOK(t, deps)
	requireStop(t, w, deps, run, again, StaffStopUnknownSend, false)
	if got := w.rec.prompts(); !slices.Equal(got, prompts) {
		t.Errorf("the unknown send typed %q", got[len(prompts):])
	}
	if after := w.stateFiles(); !maps.Equal(before, after) {
		t.Error("the stop on the unknown send changed the records")
	}
	rel, err := StaffRelease(context.Background(), deps)
	if err != nil || !rel.Released {
		t.Fatalf("StaffRelease = %+v, %v", rel, err)
	}
	as := w.assignments(deps, run)
	if len(as) != 1 || as[0].End == nil || as[0].End.Result != assignmentResultReleased {
		t.Errorf("assignments = %+v; want the start closed as released", as)
	}
	if end := w.runEnd(deps, run); end.Result != staffRunReleased || end.Stop != nil {
		t.Errorf("run end = %+v", end)
	}
	if w.activeState(deps) != StaffActiveNone {
		t.Error("staff-active is left after the release")
	}
	pane, err := w.records(deps).StaffPane()
	if err != nil || pane == nil || pane.Pane.String() != staffPaneID {
		t.Errorf("staff pane = %+v, %v", pane, err)
	}
}

// TestStaffNextAssignmentOutcomeStops checks the stops phase 12 decides: a
// /fixpr that leaves a thread unresolved and a /runpr that ends with the PR
// open and no thread. Both end the assignment and release the run.
func TestStaffNextAssignmentOutcomeStops(t *testing.T) {
	t.Run("threads left", func(t *testing.T) {
		w := newStaffWorld(t)
		w.threads = []bool{false}
		deps := w.finish()
		w.start(deps)
		run := w.active(deps).Run
		w.onSleep = w.finishAfter(w.claude, time.Minute+30*time.Second, nil)
		out := staffNextOK(t, deps)
		requireStop(t, w, deps, run, out, StaffStopThreadsLeft, true)
		as := w.assignments(deps, run)
		if len(as) != 1 || as[0].End == nil || *as[0].End.Outcome != "threads" || *as[0].End.Next != staffNextStop {
			t.Errorf("assignments = %+v", as)
		}
	})
	// An OpenCode /runpr that ends with no question goes on to the
	// runpr_merge_gate step (TestStaffNextMergeGateFlow); one that stopped
	// on a question, which leaves a wait record, stops.
	t.Run("runpr without a merge", func(t *testing.T) {
		w := newStaffWorld(t)
		deps := w.finish()
		w.start(deps)
		run := w.active(deps).Run
		polls := 0
		w.onSleep = func(_ time.Time, d time.Duration) {
			if d == staffPollInterval && w.opencode.Status == "working" {
				if polls++; polls == 3 {
					w.question(w.opencode)
				}
			}
		}
		if out := staffNextOK(t, deps); out.Kind != StaffNextWaitingHuman {
			t.Fatalf("the question = %+v", out)
		}
		polls = 0
		w.onSleep = func(_ time.Time, d time.Duration) {
			if d != staffPollInterval {
				return
			}
			switch polls++; polls {
			case 1:
				w.opencode.Status, w.opencode.Seq = "working", w.opencode.Seq+1
			case 3:
				w.idle(w.opencode)
			}
		}
		out := staffNextOK(t, deps)
		requireStop(t, w, deps, run, out, StaffStopRunprNoMerge, true)
		if out.Outcome != AssignmentOutcomeNoThreads {
			t.Errorf("outcome = %s, want no_threads", out.Outcome.Name())
		}
	})
}

// TestStaffNextTimeouts checks the waits' limits: an assignment that ends
// at exactly its step's limit goes on and one that ends one poll later stops
// with the records kept; the wait for the agents before a send likewise,
// except that its stop releases the run.
func TestStaffNextTimeouts(t *testing.T) {
	limitPolls := func(d time.Duration) int { return int(d / staffPollInterval) }
	for _, tc := range []struct {
		name    string
		threads []bool
		limit   time.Duration
	}{{"fixpr", []bool{false}, designFixprWait}, {"runpr", nil, designRunprWait}} {
		for _, past := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s past %t", tc.name, past), func(t *testing.T) {
				w := newStaffWorld(t)
				w.threads = tc.threads
				deps := w.finish()
				w.start(deps)
				run := w.active(deps).Run
				pane := w.claude
				if tc.threads == nil {
					pane = w.opencode
				}
				polls := limitPolls(tc.limit)
				if past {
					polls++
				}
				w.onSleep = w.finishAtPoll(pane, polls, func() { w.threads, w.state = []bool{true}, "MERGED" })
				out := staffNextOK(t, deps)
				if past {
					requireStop(t, w, deps, run, out, StaffStopTimeout, false)
					return
				}
				// The worker merged the PR, so the workflow ends.
				if out.Kind != StaffNextEnded {
					t.Errorf("an assignment that ended at the limit: %+v; want the workflow ended", out)
				}
			})
		}
	}
	// The runpr_merge_gate step, reached from the OpenCode /runpr.
	for _, past := range []bool{false, true} {
		t.Run(fmt.Sprintf("runpr_merge_gate past %t", past), func(t *testing.T) {
			w := newStaffWorld(t)
			deps := w.finish()
			run := runOpenCodeRunpr(t, w, deps)
			polls := limitPolls(designMergeGateWait)
			if past {
				polls++
			}
			w.onSleep = w.finishAtPoll(w.claude, polls, func() { w.state = "MERGED" })
			out := staffNextOK(t, deps)
			if past {
				requireStop(t, w, deps, run, out, StaffStopTimeout, false)
				return
			}
			if out.Kind != StaffNextEnded || out.Step != WorkflowStepRunprMergeGate {
				t.Errorf("an assignment that ended at the limit: %+v; want the workflow ended", out)
			}
		})
	}
	for _, past := range []bool{false, true} {
		t.Run("before the send", func(t *testing.T) {
			w := newStaffWorld(t)
			w.claude.Status = "working"
			deps := w.finish()
			w.start(deps)
			run := w.active(deps).Run
			polls, n := limitPolls(designBeforeSendWait), 0
			if past {
				polls++
			}
			finish := w.finishAfter(w.opencode, time.Minute+30*time.Second, func() { w.state = "MERGED" })
			w.onSleep = func(now time.Time, d time.Duration) {
				if d == staffPollInterval && w.claude.Status == "working" {
					if n++; n == polls {
						w.idle(w.claude)
					}
				}
				finish(now, d)
			}
			out := staffNextOK(t, deps)
			if past {
				requireStop(t, w, deps, run, out, StaffStopTimeout, true)
				if len(w.rec.prompts()) != 0 {
					t.Errorf("prompts = %q", w.rec.prompts())
				}
				return
			}
			if out.Kind != StaffNextEnded {
				t.Errorf("agents that waited at the limit: %+v; want the send made and the workflow ended", out)
			}
		})
	}
}

// question makes p stop on a question; w.mu is held.
func (w *staffWorld) question(p *simPane) {
	sample := "claude-question-single.ansi"
	if p.Kind == "opencode" {
		sample = "opencode-question-single.ansi"
	}
	p.Status, p.Seq, p.screen = "blocked", p.Seq+1, readScreenSample(w.t, sample)
}

// TestStaffNextWaitingHuman checks a question during an assignment: the
// call answers waiting_human with a wait record that keeps the session, the
// inputs, and the time waited; the next call waits, with no limit, for the
// question to go, then for the assignment to end, and writes its end with
// the session and inputs the wait record kept. A question before the send
// answers waiting_human with nothing typed.
func TestStaffNextWaitingHuman(t *testing.T) {
	t.Run("during the assignment", func(t *testing.T) {
		w := newStaffWorld(t)
		w.threads = []bool{false}
		deps := w.finish()
		w.start(deps)
		run := w.active(deps).Run
		polls := 0
		w.onSleep = func(_ time.Time, d time.Duration) {
			if d == staffPollInterval && w.claude.Status == "working" {
				if polls++; polls == 3 {
					w.question(w.claude)
				}
			}
		}
		out := staffNextOK(t, deps)
		if out.Kind != StaffNextWaitingHuman || !slices.Equal(out.WaitingPanes, []string{"w1:p1"}) || out.Assignment != 1 {
			t.Fatalf("outcome = %+v", out)
		}
		waits, err := w.records(deps).StaffWaits(run)
		if err != nil || len(waits) != 1 {
			t.Fatalf("waits = %+v, %v", waits, err)
		}
		wait := waits[0]
		if wait.Phase != staffWaitAssignmentEnd || wait.Assignment == nil || *wait.Assignment != 1 || wait.MaxAssignment != 1 ||
			wait.Session == nil || *wait.Session != w.claude.Session || !slices.Equal(wait.Inputs, []string{"clear", "model", "effort", "command"}) ||
			wait.WaitedMillis != 3*staffPollInterval.Milliseconds() {
			t.Errorf("wait = %+v", wait)
		}
		prompts := w.rec.prompts()
		session := w.claude.Session
		// The question stays for an hour past every limit, then the human
		// answers it and the assignment ends.
		polls = 0
		w.onSleep = func(_ time.Time, d time.Duration) {
			if d != staffPollInterval {
				return
			}
			polls++
			switch polls {
			case limitAnswered:
				w.claude.Status, w.claude.Seq = "working", w.claude.Seq+1
			case limitAnswered + 2:
				w.idle(w.claude)
				w.threads = []bool{true}
			}
		}
		out = staffNextOK(t, deps)
		if out.Kind != StaffNextAssigned || out.Assignment != 1 || out.Outcome != AssignmentOutcomeNoThreads {
			t.Fatalf("after the answer: %+v", out)
		}
		if got := w.rec.prompts(); !slices.Equal(got, prompts) {
			t.Errorf("the call after the answer typed %q", got[len(prompts):])
		}
		as := w.assignments(deps, run)
		if e := as[0].End; e == nil || e.Session == nil || *e.Session != session || !slices.Equal(e.Inputs, []string{"clear", "model", "effort", "command"}) {
			t.Errorf("end = %+v", e)
		}
	})
	t.Run("before the send", func(t *testing.T) {
		w := newStaffWorld(t)
		w.question(w.claude)
		deps := w.finish()
		w.start(deps)
		run := w.active(deps).Run
		out := staffNextOK(t, deps)
		if out.Kind != StaffNextWaitingHuman || !slices.Equal(out.WaitingPanes, []string{"w1:p1"}) || out.Assignment != 0 || len(w.rec.prompts()) != 0 {
			t.Fatalf("outcome = %+v, prompts %q", out, w.rec.prompts())
		}
		waits, err := w.records(deps).StaffWaits(run)
		if err != nil || len(waits) != 1 || waits[0].Phase != staffWaitBeforeSend || waits[0].Assignment != nil || waits[0].MaxAssignment != 0 {
			t.Fatalf("waits = %+v, %v", waits, err)
		}
		w.onSleep = func(_ time.Time, _ time.Duration) {
			if w.claude.Status == "blocked" {
				w.idle(w.claude)
			}
		}
		finish := w.finishAfter(w.opencode, time.Minute+30*time.Second, func() { w.state = "MERGED" })
		prev := w.onSleep
		w.onSleep = func(now time.Time, d time.Duration) { prev(now, d); finish(now, d) }
		if out := staffNextOK(t, deps); out.Kind != StaffNextEnded {
			t.Errorf("after the answer: %+v", out)
		}
	})
}

// limitAnswered is how many polls a question stays in
// TestStaffNextWaitingHuman: past every wait's limit.
var limitAnswered = int((designRunprWait + time.Hour) / staffPollInterval)

// The wait limits the design sets (its decision 5). The tests derive their
// boundaries from these, not from the constants under test, so a changed
// constant fails them.
const (
	designBeforeSendWait = 30 * time.Minute
	designFixprWait      = 60 * time.Minute
	designRunprWait      = 120 * time.Minute
	designMergeGateWait  = 240 * time.Minute
)

// TestStaffNextRunning checks that staff-next and staff-release do nothing
// while another staff-next holds the staff exclusion.
func TestStaffNextRunning(t *testing.T) {
	w := newStaffWorld(t)
	deps := w.finish()
	w.start(deps)
	lock, err := cachelock.Acquire(filepath.Join(w.records(deps).dir, staffNextDir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Close() })
	before := w.stateFiles()
	if _, err := StaffNext(context.Background(), deps); !errors.Is(err, ErrStaffNextRunning) {
		t.Errorf("StaffNext: error = %v, want ErrStaffNextRunning", err)
	}
	if _, err := StaffRelease(context.Background(), deps); !errors.Is(err, ErrStaffNextRunning) {
		t.Errorf("StaffRelease: error = %v, want ErrStaffNextRunning", err)
	}
	if len(w.rec.prompts()) != 0 {
		t.Errorf("prompts = %q", w.rec.prompts())
	}
	if after := w.stateFiles(); !maps.Equal(before, after) {
		t.Error("the records changed")
	}
}

// TestStaffRelease checks staff-release: with no records it is refused
// from staff's pane, which no record names, and answers that there is
// nothing to release from a shell pane of the workspace, creating nothing
// either way; from a worker's pane it is refused with the records unchanged; with a
// worker at work it releases nothing and names the pane; from staff's pane
// it releases; and after staff's pane is gone, from the workspace's shell
// pane, it releases and removes the staff pane record.
func TestStaffRelease(t *testing.T) {
	w := newStaffWorld(t)
	w.ps += "  840   700\n  980   840\n"
	deps := w.finish()
	w.rec.reply("herdr pane process-info --pane w1:p8", processInfoOutput("w1:p8", 840, 840, 840))
	w.mu.Lock()
	w.shells = append(w.shells, fakePane{Pane: "w1:p8", Tab: "w1:t1", Workspace: "w1", Dir: w.tree})
	w.mu.Unlock()
	shell := deps
	shell.Env.PPID = 980
	empty := w.stateFiles()
	if _, err := StaffRelease(context.Background(), deps); !refusedAs(err, AncestryNotAncestor) {
		t.Errorf("with no records, from staff: error = %v, want not_ancestor", err)
	}
	if out, err := StaffRelease(context.Background(), shell); err != nil || out.Released || out.Reason != staffNothingToRelease {
		t.Errorf("with no records, from the shell: %+v, %v", out, err)
	}
	if after := w.stateFiles(); !maps.Equal(empty, after) {
		t.Errorf("with no records, the state directory changed: %v -> %v", empty, after)
	}
	w.start(deps)
	run := w.active(deps).Run
	before := w.stateFiles()
	worker := deps
	worker.Env.PPID = workerPPID
	if _, err := StaffRelease(context.Background(), worker); !errors.Is(err, errNotStaffPane) {
		t.Errorf("from the worker: error = %v, want a refusal", err)
	}
	w.mu.Lock()
	w.claude.Status = "working"
	w.mu.Unlock()
	if after := w.stateFiles(); !maps.Equal(before, after) {
		t.Error("the refused release changed the state directory")
	}
	if out, err := StaffRelease(context.Background(), deps); err != nil || out.Released || out.Reason != staffAgentsNotWaiting || !slices.Equal(out.Panes, []string{"w1:p1"}) {
		t.Errorf("with a worker at work: %+v, %v", out, err)
	}
	// Taking the staff exclusion leaves its lock file; the records stay.
	if after := w.stateFiles(); !maps.Equal(withoutStaffNext(before), withoutStaffNext(after)) {
		t.Error("a release that did not release changed the records")
	}
	w.mu.Lock()
	w.idle(w.claude)
	w.mu.Unlock()
	if out, err := StaffRelease(context.Background(), deps); err != nil || !out.Released {
		t.Fatalf("from staff: %+v, %v", out, err)
	}
	if end := w.runEnd(deps, run); end.Result != staffRunReleased || w.activeState(deps) != StaffActiveNone {
		t.Errorf("run end = %+v, staff-active %v", end, w.activeState(deps))
	}
	// Staff's pane closes; the human releases from a shell pane of the
	// workspace.
	w.mu.Lock()
	w.panes = slices.DeleteFunc(w.panes, func(p *simPane) bool { return p == w.staff })
	w.mu.Unlock()
	if out, err := StaffRelease(context.Background(), shell); err != nil || !out.Released {
		t.Fatalf("from the shell: %+v, %v", out, err)
	}
	if pane, err := w.records(deps).StaffPane(); err != nil || pane != nil {
		t.Errorf("staff pane = %+v, %v; want none", pane, err)
	}
}

// leakToken is a string only the workers' screens and transcripts, the PR's
// title and description, and a thread's body hold: ASCII letters and digits
// that encoding/json does not escape.
const leakToken = "zq7Wk3NoLeakToken"

// TestStaffOutputsCarryNoWorkerText checks that no output of the staff
// subcommands and none of the staff records they write holds text from a
// worker's screen or transcript, the PR's title or description, or a
// thread's body. The transcript holds no report the report reader
// recognizes, so the pane report chief keeps before a send is not reached.
func TestStaffOutputsCarryNoWorkerText(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	w.extra = map[string]any{"title": leakToken + " title", "body": leakToken + " body"}
	w.claude.screen = leakToken + "\n" + w.claude.screen
	w.opencode.screen = leakToken + "\n" + w.opencode.screen
	deps := w.finish()
	w.appendTranscript(w.claude, answerLine("msg_leak", leakToken+" report"))
	var outputs []any
	start, err := StaffStart(context.Background(), deps, prNumber(t, "42"))
	if err != nil || !start.Started {
		t.Fatalf("StaffStart = %+v, %v", start, err)
	}
	outputs = append(outputs, start.Output())
	w.onSleep = w.finishAfter(w.claude, 2*time.Minute, func() {
		w.threads = []bool{true}
		w.claude.screen = leakToken + "\n" + w.claude.screen
		if err := w.writeTranscript(w.claude, w.claude.Session, answerLine("msg_leak2", leakToken+" fixed")); err != nil {
			t.Error(err)
		}
	})
	first := staffNextOK(t, deps)
	w.onSleep = w.finishAfter(w.opencode, 2*time.Minute, func() {
		w.state = "MERGED"
		w.opencode.screen = leakToken + "\n" + w.opencode.screen
	})
	second := staffNextOK(t, deps)
	if first.Kind != StaffNextAssigned || second.Kind != StaffNextEnded {
		t.Fatalf("outcomes = %+v, %+v; the test reached no assignment", first, second)
	}
	outputs = append(outputs, first.Output(), second.Output())
	release, err := StaffRelease(context.Background(), deps)
	if err != nil {
		t.Fatal(err)
	}
	outputs = append(outputs, release.Output())
	// A thread's body: the reader refuses a node with any member but its
	// resolution, so the call stops without the body.
	w.mu.Lock()
	w.state = "OPEN"
	w.mu.Unlock()
	w.start(deps)
	w.mu.Lock()
	w.threadNodes = `[{"isResolved":false,"body":"` + leakToken + `"}]`
	w.mu.Unlock()
	stopped := staffNextOK(t, deps)
	if stopped.Kind != StaffNextStopped || stopped.Stop != StaffStopUnreadable {
		t.Errorf("with a thread body: %+v", stopped)
	}
	outputs = append(outputs, stopped.Output())
	for _, out := range outputs {
		data, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), leakToken) {
			t.Errorf("an output holds the worker's text: %s", data)
		}
	}
	for name, content := range w.stateFiles() {
		if strings.Contains(content, leakToken) {
			t.Errorf("record %s holds the worker's text", name)
		}
	}
}

func TestHerdrFailureOf(t *testing.T) {
	exit := func(code int) error { return &cmdrunner.ExitError{Code: code} }
	tests := []struct {
		name   string
		err    error
		want   herdrFailure
		detail string
	}{
		{"exit status", exit(1), herdrFailureExitStatus, "herdr_exit_status"},
		{"timeout", context.DeadlineExceeded, herdrFailureTimeout, "herdr_timeout"},
		// A command stopped by its time limit returns the context error and
		// the exit error (exit code -1) together; the timeout wins.
		{"timeout joined with exit -1", errors.Join(context.DeadlineExceeded, exit(-1)), herdrFailureTimeout, "herdr_timeout"},
		{"timeout joined with positive exit", errors.Join(context.DeadlineExceeded, exit(2)), herdrFailureTimeout, "herdr_timeout"},
		{"output shape", fmt.Errorf("%w: no pane", errHerdrOutput), herdrFailureOutputUnreadable, "herdr_output_unreadable"},
		{"output too large", fmt.Errorf("herdr: %w", cmdrunner.ErrOutputTooLarge), herdrFailureOutputUnreadable, "herdr_output_unreadable"},
		{"other", errors.New("herdr is gone"), herdrFailureOther, "herdr_failed"},
		{"canceled joined with exit -1", errors.Join(context.Canceled, exit(-1)), herdrFailureOther, "herdr_failed"},
		{"exit -1 alone", exit(-1), herdrFailureOther, "herdr_failed"},
		// Only the cancellation condition separates this from an exit status.
		{"canceled joined with positive exit", errors.Join(context.Canceled, exit(1)), herdrFailureOther, "herdr_failed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := herdrFailureOf(tc.err)
			if got != tc.want {
				t.Errorf("herdrFailureOf = %d, want %d", got, tc.want)
			}
			if d := got.detail(); d != tc.detail {
				t.Errorf("detail = %q, want %q", d, tc.detail)
			}
		})
	}
}

func TestHerdrStreak(t *testing.T) {
	var s herdrStreak
	for i := 1; i < staffHerdrReadAttempts; i++ {
		if s.fail() {
			t.Fatalf("failure %d reached the limit", i)
		}
	}
	s.reset()
	for i := 1; i < staffHerdrReadAttempts; i++ {
		if s.fail() {
			t.Fatalf("failure %d after a reset reached the limit", i)
		}
	}
	if !s.fail() {
		t.Fatal("the last failure did not reach the limit")
	}
	if !s.fail() {
		t.Fatal("a failure past the limit did not reach it")
	}
}

// mappingTable parses a "Harness model mapping" section with rows, each a
// table row of the section, as harnessmapping.Parse reads _context.md.
func mappingTable(t *testing.T, rows ...string) harnessmapping.Table {
	t.Helper()
	doc := "# Project Context\n\n### Harness model mapping\n\n" +
		"| Harness | Role | Launch | Model | Verification pattern |\n|---|---|---|---|---|\n" +
		"| `Claude Code` | `high` | `agent` | `opus` | `claude-opus-*` |\n" +
		strings.Join(rows, "") + "\n### Next\n"
	table, err := harnessmapping.Parse([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return table
}

// TestOpenPROutcome checks each case of the outcome of an open PR: threads,
// the start of a run, an agent whose harness launches the merge gate's
// workers of both roles, each way a harness cannot, the wait record of the
// last assignment and the ones that do not count, and what cannot be read.
func TestOpenPROutcome(t *testing.T) {
	t.Parallel()
	const (
		ocCross      = "| `OpenCode` | `cross-check` | `none` | `fable` | `-` |\n"
		ocLight      = "| `OpenCode` | `cross-check-light` | `none` | `opus` | `-` |\n"
		ocLightAgent = "| `OpenCode` | `cross-check-light` | `agent` | `opus` | `claude-opus-*` |\n"
		ocCrossAgent = "| `OpenCode` | `cross-check` | `agent` | `fable` | `claude-fable-*` |\n"
		ocLightSwarm = "| `OpenCode` | `cross-check-light` | `swarm` | `opus` | `claude-opus-*` |\n"
		ccCross      = "| `Claude Code` | `cross-check` | `agent` | `fable` | `claude-fable-*` |\n"
		ccLight      = "| `Claude Code` | `cross-check-light` | `agent` | `opus` | `claude-opus-*` |\n"
	)
	assign := func(seq int, agent string) Assignment {
		a := validAssignmentStart(testStaffRunID, seq, WorkflowStepRunpr)
		a.Agent = agent
		return Assignment{Start: a}
	}
	opencode := []Assignment{assign(1, "claude_code"), assign(2, "opencode")}
	wait := func(phase string, seq int) StaffWait {
		w := validStaffWait(testStaffRunID, 1, staffTestTime)
		w.Phase, w.Assignment = phase, &seq
		return w
	}
	noRead := errors.New("no read")
	for name, tc := range map[string]struct {
		threads int
		assigns []Assignment
		rows    []string
		waits   []StaffWait
		mapErr  error
		waitErr error
		want    AssignmentOutcome
		wantErr error
	}{
		"threads":                              {threads: 1, assigns: opencode, want: AssignmentOutcomeThreads},
		"the start of a run":                   {want: AssignmentOutcomeNoThreads},
		"claude code launches both":            {assigns: []Assignment{assign(1, "claude_code")}, rows: []string{ccCross, ccLight}, want: AssignmentOutcomeNoThreads},
		"opencode launches both":               {assigns: opencode, rows: []string{ocCrossAgent, ocLightSwarm}, want: AssignmentOutcomeNoThreads},
		"both rows missing":                    {assigns: opencode, rows: []string{ccCross, ccLight}, want: AssignmentOutcomeNoThreadsUnasked},
		"one row missing":                      {assigns: opencode, rows: []string{ocCrossAgent}, want: AssignmentOutcomeNoThreadsUnasked},
		"both rows none":                       {assigns: opencode, rows: []string{ocCross, ocLight}, want: AssignmentOutcomeNoThreadsUnasked},
		"one none, one swarm":                  {assigns: opencode, rows: []string{ocCross, ocLightSwarm}, want: AssignmentOutcomeNoThreadsUnasked},
		"one agent, one none":                  {assigns: opencode, rows: []string{ocCrossAgent, ocLight}, want: AssignmentOutcomeNoThreadsUnasked},
		"a question during it":                 {assigns: opencode, waits: []StaffWait{wait(staffWaitAssignmentEnd, 2)}, want: AssignmentOutcomeNoThreads},
		"a question during another":            {assigns: opencode, waits: []StaffWait{wait(staffWaitAssignmentEnd, 1)}, want: AssignmentOutcomeNoThreadsUnasked},
		"a question before its send":           {assigns: opencode, waits: []StaffWait{wait(staffWaitBeforeSend, 2)}, want: AssignmentOutcomeNoThreadsUnasked},
		"the table cannot be read":             {assigns: opencode, mapErr: noRead, wantErr: errOutcomeMapping},
		"an agent of no harness":               {assigns: []Assignment{assign(1, "antigravity")}, wantErr: errOutcomeRecords},
		"the waits cannot be read":             {assigns: opencode, waitErr: noRead, wantErr: errOutcomeRecords},
		"a ready harness reads no waits":       {assigns: []Assignment{assign(1, "claude_code")}, rows: []string{ccCross, ccLight}, waitErr: noRead, want: AssignmentOutcomeNoThreads},
		"threads read neither table nor waits": {threads: 2, assigns: opencode, mapErr: noRead, waitErr: noRead, want: AssignmentOutcomeThreads},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src := outcomeSources{
				mapping: func() (harnessmapping.Table, error) {
					if tc.mapErr != nil {
						return harnessmapping.Table{}, tc.mapErr
					}
					return mappingTable(t, tc.rows...), nil
				},
				waits: func() ([]StaffWait, error) { return tc.waits, tc.waitErr },
			}
			got, err := openPROutcome(tc.threads, tc.assigns, src)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) || got != AssignmentOutcomeUnreadable {
					t.Errorf("openPROutcome = %s, %v; want unreadable, %v", got.Name(), err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Errorf("openPROutcome = %s, %v; want %s", got.Name(), err, tc.want.Name())
			}
		})
	}
}
