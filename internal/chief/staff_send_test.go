//go:build test

package chief

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// staffReact is what typing text into p does in a staff send's world; held
// is the records the send writes to.
type staffReact func(sw *sendWorld, held *HeldWorkspace, p *simPane, text string) error

// staffSend runs the send path of /runpr in a world of one task pane of
// agent ("claude" or "opencode") with staff's recorder. react, when set,
// replaces what typing does; writer, when set, replaces the writer.
func staffSend(t *testing.T, agent string, react staffReact, writer func(sc sendContext) promptWriter) (sendContext, *staffSendRecorder, ActionResult) {
	t.Helper()
	sw := newSendWorld(t)
	sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, agent)
	deps := sw.finish()
	sc := sw.sendContextOf(deps)
	if react != nil {
		sw.react = func(p *simPane, text string) error { return react(sw, sc.held, p, text) }
	}
	rec, err := newStaffSendRecorder(sc.held, validAssignmentStart(testStaffRunID, 1, WorkflowStepRunpr), func() time.Time { return sw.now })
	if err != nil {
		t.Fatal(err)
	}
	w := promptWriter(sc.writer)
	if writer != nil {
		w = writer(sc)
	}
	route := opus(t)
	if agent == "opencode" {
		route = flash(t)
	}
	res := sc.sendCommandWith(context.Background(), runprCmd(t), route, sendOptions{recorder: rec, writer: w, commandStartWait: chiefCommandStartWait})
	return sc, rec, res
}

// requireNoChiefRecords checks that a staff send left no chief send record
// and no stop.json.
func requireNoChiefRecords(t *testing.T, sc sendContext) {
	t.Helper()
	starts, ends, err := sc.held.sendFiles()
	if err != nil || len(starts) != 0 || len(ends) != 0 {
		t.Errorf("chief send files = %v %v %v; want none", starts, ends, err)
	}
	if _, err := os.Lstat(filepath.Join(sc.held.dir, stopFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stop.json: %v; want none", err)
	}
}

// fileExists reports whether name is in held's directory.
func fileExists(t *testing.T, held *HeldWorkspace, name string) bool {
	t.Helper()
	_, err := os.Lstat(filepath.Join(held.dir, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

// TestStaffRecorderWritesStartBeforeInput checks that the assignment's start
// is on disk when the pane receives the first input, and that a send that
// went through leaves the start without an end, with the inputs and the
// session after /clear kept for the end that stage 12 writes.
func TestStaffRecorderWritesStartBeforeInput(t *testing.T) {
	t.Parallel()
	var seen []bool
	sc, rec, res := staffSend(t, "claude", func(sw *sendWorld, held *HeldWorkspace, p *simPane, text string) error {
		seen = append(seen, fileExists(t, held, assignmentFile(testStaffRunID, 1, "start")))
		return sw.realReact(p, text)
	}, nil)
	if res.Outcome != OutcomeSent {
		t.Fatalf("result = %+v; want sent", res)
	}
	if len(seen) == 0 || !seen[0] {
		t.Errorf("the start was on disk at each input: %v; want it at the first", seen)
	}
	got, err := sc.held.Assignments(testStaffRunID)
	if err != nil || len(got) != 1 || got[0].End != nil || got[0].Start.SentAt.IsZero() {
		t.Fatalf("assignments = %+v, %v; want one start without an end", got, err)
	}
	if want := []string{"clear", "model", "command"}; !slices.Equal(rec.Inputs(), want) {
		t.Errorf("inputs = %v, want %v", rec.Inputs(), want)
	}
	if session, ok := rec.Session(); !ok || session == "" {
		t.Errorf("session = %q, %v; want the one after /clear", session, ok)
	}
	requireNoChiefRecords(t, sc)
}

// TestStaffSendThroughStaffWriter checks that the send path types through
// staff's writer into the worker pane of staff's workspace, and that the
// same send names the staff pane only to be refused with nothing typed.
func TestStaffSendThroughStaffWriter(t *testing.T) {
	t.Parallel()
	staffWriter := func(staffPane string) func(sc sendContext) promptWriter {
		return func(sc sendContext) promptWriter {
			w, err := NewStaffPaneWriter(sc.deps.Cmds, staffCaller{process: staffProcess{pane: PaneID{id: staffPane}, pgid: 900}}, "w1")
			if err != nil {
				t.Fatal(err)
			}
			return w
		}
	}
	sc, _, res := staffSend(t, "claude", nil, staffWriter("w1:p99"))
	if res.Outcome != OutcomeSent {
		t.Fatalf("result = %+v; want sent", res)
	}
	requireNoChiefRecords(t, sc)
	pane := sc.ws.Agents[0].Pane.String()
	sc, _, res = staffSend(t, "claude", nil, staffWriter(pane))
	if res.Outcome != OutcomeNotSent {
		t.Fatalf("to the staff pane: %+v; want not_sent", res)
	}
	requireNoChiefRecords(t, sc)
}

// TestStaffRecorderNeverWritesStop checks that staff's recorder writes no
// stop.json and no chief send record whatever the send ends with: a failure
// after an input leaves the start without an end, so whether the input
// arrived stays unknown; a refusal before the first input writes the end as
// stopped; and a start that cannot be written types nothing.
func TestStaffRecorderNeverWritesStop(t *testing.T) {
	t.Parallel()
	t.Run("a failure after an input", func(t *testing.T) {
		t.Parallel()
		// The command never starts in the OpenCode pane.
		sc, rec, res := staffSend(t, "opencode", func(sw *sendWorld, _ *HeldWorkspace, p *simPane, text string) error {
			if text == "/new" {
				return sw.realReact(p, text)
			}
			return nil
		}, nil)
		if res.Outcome != OutcomeSentThenFailed {
			t.Fatalf("result = %+v; want sent_then_failed", res)
		}
		requireNoChiefRecords(t, sc)
		if !fileExists(t, sc.held, assignmentFile(testStaffRunID, 1, "start")) || fileExists(t, sc.held, assignmentFile(testStaffRunID, 1, "end")) {
			t.Error("want the start without an end")
		}
		if want := []string{"new"}; !slices.Equal(rec.Inputs(), want) {
			t.Errorf("inputs = %v, want %v", rec.Inputs(), want)
		}
	})
	t.Run("a failure after /clear keeps the session /clear made", func(t *testing.T) {
		t.Parallel()
		// The model switch never shows in the Claude Code pane.
		var cleared string
		sc, rec, res := staffSend(t, "claude", func(sw *sendWorld, _ *HeldWorkspace, p *simPane, text string) error {
			if text != "/clear" {
				return nil
			}
			err := sw.realReact(p, text)
			cleared = p.Session
			return err
		}, nil)
		if res.Outcome != OutcomeSentThenFailed || res.Step != StepModel {
			t.Fatalf("result = %+v; want sent_then_failed at model", res)
		}
		requireNoChiefRecords(t, sc)
		if session, ok := rec.Session(); !ok || session != cleared {
			t.Errorf("session = %q, %v; want %q", session, ok, cleared)
		}
	})
	t.Run("a refusal before the first input", func(t *testing.T) {
		t.Parallel()
		refuse := spyPromptWriter{fn: func(context.Context, Agent, paneinput.Prompt) error { return errWriteRefused }}
		sc, _, res := staffSend(t, "claude", nil, func(sendContext) promptWriter { return refuse })
		if res.Outcome != OutcomeNotSent {
			t.Fatalf("result = %+v; want not_sent", res)
		}
		requireNoChiefRecords(t, sc)
		got, err := sc.held.Assignments(testStaffRunID)
		if err != nil || len(got) != 1 || got[0].End == nil {
			t.Fatalf("assignments = %+v, %v; want one with an end", got, err)
		}
		if end := got[0].End; end.Result != "stopped" || *end.Stop != StaffStopUnreadable.Name() || len(end.Inputs) != 0 {
			t.Errorf("end = %+v; want stopped as unreadable with no input", end)
		}
	})
	t.Run("a start that cannot be written", func(t *testing.T) {
		t.Parallel()
		sw := newSendWorld(t)
		sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "claude")
		sc := sw.sendContextOf(sw.finish())
		// An assignment of the same number exists already.
		if err := sc.held.BeginAssignment(validAssignmentStart(testStaffRunID, 1, WorkflowStepFixpr)); err != nil {
			t.Fatal(err)
		}
		before := recordsSnapshot(t, sc.held.WorkspaceRecords)
		rec, err := newStaffSendRecorder(sc.held, validAssignmentStart(testStaffRunID, 1, WorkflowStepRunpr), func() time.Time { return sw.now })
		if err != nil {
			t.Fatal(err)
		}
		res := sc.sendCommandWith(context.Background(), runprCmd(t), opus(t), sendOptions{recorder: rec, writer: sc.writer, commandStartWait: chiefCommandStartWait})
		if res.Outcome != OutcomeNotSent {
			t.Fatalf("result = %+v; want not_sent", res)
		}
		if got := sw.rec.prompts(); len(got) != 0 {
			t.Errorf("typed %v, want nothing", got)
		}
		if after := recordsSnapshot(t, sc.held.WorkspaceRecords); !maps.Equal(after, before) {
			t.Error("the records changed")
		}
	})
}

// TestStaffStopOfNotSent pins the stop a refusal before the first input
// names.
func TestStaffStopOfNotSent(t *testing.T) {
	t.Parallel()
	for reason, want := range map[NotSentReason]StaffStopReason{
		NotSentInputLeft:     StaffStopInputLeft,
		NotSentModelMismatch: StaffStopModelOrEffort,
		NotSentPaneAmbiguous: StaffStopNoPane,
		NotSentUnreadable:    StaffStopUnreadable,
		NotSentBusy:          StaffStopUnreadable,
	} {
		if got := staffStopOfNotSent(reason); got != want {
			t.Errorf("%v: %s, want %s", reason, got.Name(), want.Name())
		}
	}
}
