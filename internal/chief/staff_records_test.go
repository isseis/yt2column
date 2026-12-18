//go:build test

package chief

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/privatefile"
	"github.com/isseis/yt2column/internal/strictjson"
)

const (
	testStaffRunID = "0123456789abcdef0123456789abcdef"
	testBlobRunpr  = "1111111111111111111111111111111111111111"
	testBlobFixpr  = "2222222222222222222222222222222222222222"
	testBlobSet    = "3333333333333333333333333333333333333333"
)

func validStaffActiveJSON(pane string, pgid int64) []byte {
	return fmt.Appendf(nil,
		`{"version":1,"run":%q,"workflow":"runpr","pr":42,"pane":%q,"pgid":%d,"start_defs":{"runpr_md":%q,"fixpr_md":%q,"settings_json":%q},"started_at":"2026-12-04T10:00:00Z"}`,
		testStaffRunID, pane, pgid, testBlobRunpr, testBlobFixpr, testBlobSet,
	)
}

func validStaffPaneJSON(pane string, pgid int64) []byte {
	return fmt.Appendf(nil,
		`{"version":1,"pane":%q,"pgid":%d,"written_at":"2026-12-04T10:00:00Z"}`,
		pane, pgid,
	)
}

func writeStaffFile(t *testing.T, recs WorkspaceRecords, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(recs.dir, name)
	if err := os.WriteFile(path, data, privatefile.Mode); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func newTestWorkspaceRecords(t *testing.T) WorkspaceRecords {
	t.Helper()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	recs, err := store.Records(Worktree{path: "/tmp/worktree-staff-test"})
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

// TestStaffRecordsStrictRead verifies strict reading of staff-active.json and
// staff-pane.json: accepted shapes, exact recordLimit, recordLimit+1, file
// permissions, symlinks, unknown/duplicate members, invalid UTF-8, unpaired
// surrogates, trailing data, and invalid field values.
func TestStaffRecordsStrictRead(t *testing.T) {
	t.Run("valid staff-active and staff-pane", func(t *testing.T) {
		recs := newTestWorkspaceRecords(t)
		writeStaffFile(t, recs, staffActiveFile, validStaffActiveJSON("w1:p9", 4321))
		writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p9", 4321))

		state, active, err := recs.StaffActive()
		if err != nil || state != StaffActivePresent || active == nil {
			t.Fatalf("StaffActive() = %d, %+v, %v", state, active, err)
		}
		if active.Version != 1 || active.Run != testStaffRunID || active.Workflow != staffWorkflowRunpr || active.PR != 42 || active.Pane.String() != "w1:p9" || active.PGID != 4321 {
			t.Errorf("active = %+v", active)
		}
		if active.StartDefs.RunprMD != testBlobRunpr || active.StartDefs.FixprMD != testBlobFixpr || active.StartDefs.SettingsJSON != testBlobSet {
			t.Errorf("start_defs = %+v", active.StartDefs)
		}
		if !active.StartedAt.Equal(time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)) {
			t.Errorf("started_at = %v", active.StartedAt)
		}

		paneRec, err := recs.StaffPane()
		if err != nil || paneRec == nil {
			t.Fatalf("StaffPane() = %+v, %v", paneRec, err)
		}
		if paneRec.Version != 1 || paneRec.Pane.String() != "w1:p9" || paneRec.PGID != 4321 {
			t.Errorf("paneRec = %+v", paneRec)
		}
	})

	t.Run("size limit boundary", func(t *testing.T) {
		recs := newTestWorkspaceRecords(t)
		base := validStaffActiveJSON("w2:p8", 5432)
		exact := append(append([]byte{}, base...), make([]byte, recordLimit-len(base))...)
		for i := len(base); i < len(exact); i++ {
			exact[i] = ' '
		}
		writeStaffFile(t, recs, staffActiveFile, exact)
		if state, _, err := recs.StaffActive(); err != nil || state != StaffActivePresent {
			t.Fatalf("exact recordLimit StaffActive() = %d, %v; want StaffActivePresent", state, err)
		}
		over := append(slices.Clone(exact), ' ')
		writeStaffFile(t, recs, staffActiveFile, over)
		if state, _, err := recs.StaffActive(); !errors.Is(err, privatefile.ErrTooLarge) || state != StaffActiveUnreadable {
			t.Errorf("recordLimit+1 StaffActive() = %d, %v; want ErrTooLarge", state, err)
		}

		paneBase := validStaffPaneJSON("w2:p8", 5432)
		paneExact := append(append([]byte{}, paneBase...), make([]byte, recordLimit-len(paneBase))...)
		for i := len(paneBase); i < len(paneExact); i++ {
			paneExact[i] = ' '
		}
		writeStaffFile(t, recs, staffPaneFile, paneExact)
		if rec, err := recs.StaffPane(); err != nil || rec == nil {
			t.Fatalf("exact recordLimit StaffPane() = %+v, %v", rec, err)
		}
		writeStaffFile(t, recs, staffPaneFile, append(slices.Clone(paneExact), ' '))
		if _, err := recs.StaffPane(); !errors.Is(err, privatefile.ErrTooLarge) {
			t.Errorf("recordLimit+1 StaffPane() error = %v, want ErrTooLarge", err)
		}
	})

	t.Run("missing records", func(t *testing.T) {
		recs := newTestWorkspaceRecords(t)
		if state, rec, err := recs.StaffActive(); err != nil || state != StaffActiveNone || rec != nil {
			t.Fatalf("missing StaffActive() = %d, %+v, %v; want StaffActiveNone", state, rec, err)
		}
		if rec, err := recs.StaffPane(); err != nil || rec != nil {
			t.Fatalf("missing StaffPane() = %+v, %v; want nil", rec, err)
		}
	})

	t.Run("unsafe file mode and symlink", func(t *testing.T) {
		fixUmask(t)
		recs := newTestWorkspaceRecords(t)
		p := writeStaffFile(t, recs, staffActiveFile, validStaffActiveJSON("w1:p9", 4321))
		if err := os.Chmod(p, 0o644); err != nil {
			t.Fatal(err)
		}
		if state, _, err := recs.StaffActive(); !errors.Is(err, privatefile.ErrUnsafe) || state != StaffActiveUnreadable {
			t.Errorf("mode 0644 StaffActive() = %d, %v; want ErrUnsafe", state, err)
		}

		target := filepath.Join(t.TempDir(), "real.json")
		if err := os.WriteFile(target, validStaffPaneJSON("w1:p9", 4321), privatefile.Mode); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(recs.dir, staffPaneFile)
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, err := recs.StaffPane(); !errors.Is(err, privatefile.ErrUnsafe) {
			t.Errorf("symlink StaffPane() error = %v, want ErrUnsafe", err)
		}
	})

	t.Run("malformed staff-active payloads", func(t *testing.T) {
		valid := string(validStaffActiveJSON("w1:p9", 4321))
		cases := map[string][]byte{
			"unknown field":    []byte(strings.TrimSuffix(valid, "}") + `,"extra":1}`),
			"duplicate field":  []byte(strings.TrimSuffix(valid, "}") + `,"pr":42}`),
			"trailing data":    []byte(valid + " {}"),
			"unsupported ver":  []byte(strings.Replace(valid, `"version":1`, `"version":2`, 1)),
			"bad run id":       []byte(strings.Replace(valid, testStaffRunID, "not-hex", 1)),
			"unknown workflow": []byte(strings.Replace(valid, `"runpr"`, `"other"`, 1)),
			"zero pr":          []byte(strings.Replace(valid, `"pr":42`, `"pr":0`, 1)),
			"ten digit pr":     []byte(strings.Replace(valid, `"pr":42`, `"pr":1234567890`, 1)),
			"bad pane":         []byte(strings.Replace(valid, `"w1:p9"`, `"bad"`, 1)),
			"zero pgid":        []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":0`, 1)),
			"negative pgid":    []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":-1`, 1)),
			"float pgid":       []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":4321.5`, 1)),
			"dot zero pgid":    []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":4321.0`, 1)),
			"overflow pgid":    []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":9223372036854775808`, 1)),
			"bad blob":         []byte(strings.Replace(valid, testBlobRunpr, "short", 1)),
			"extra start_def":  []byte(strings.Replace(valid, testBlobSet+`"}`, testBlobSet+`","x":"`+testBlobSet+`"}`, 1)),
			"bad timestamp":    []byte(strings.Replace(valid, "2026-12-04T10:00:00Z", "not-a-time", 1)),
			"zero timestamp":   []byte(strings.Replace(valid, "2026-12-04T10:00:00Z", "0001-01-01T00:00:00Z", 1)),
			"missing field":    []byte(`{"version":1,"run":"` + testStaffRunID + `"}`),
		}
		for name, body := range cases {
			t.Run(name, func(t *testing.T) {
				recs := newTestWorkspaceRecords(t)
				writeStaffFile(t, recs, staffActiveFile, body)
				if state, rec, err := recs.StaffActive(); !errors.Is(err, errRecord) || state != StaffActiveUnreadable || rec != nil {
					t.Errorf("StaffActive() = %d, %+v, %v; want StaffActiveUnreadable and errRecord", state, rec, err)
				}
			})
		}
	})

	t.Run("malformed staff-pane payloads", func(t *testing.T) {
		valid := string(validStaffPaneJSON("w1:p9", 4321))
		cases := map[string][]byte{
			"unknown field":   []byte(strings.TrimSuffix(valid, "}") + `,"extra":true}`),
			"duplicate field": []byte(strings.TrimSuffix(valid, "}") + `,"pgid":4321}`),
			"trailing data":   []byte(valid + " 123"),
			"unsupported ver": []byte(strings.Replace(valid, `"version":1`, `"version":99`, 1)),
			"bad pane":        []byte(strings.Replace(valid, `"w1:p9"`, `"not-a-pane"`, 1)),
			"zero pgid":       []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":0`, 1)),
			"negative pgid":   []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":-5`, 1)),
			"float pgid":      []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":1.5`, 1)),
			"overflow pgid":   []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":9223372036854775808`, 1)),
			"bad timestamp":   []byte(strings.Replace(valid, "2026-12-04T10:00:00Z", "yesterday", 1)),
			"zero timestamp":  []byte(strings.Replace(valid, "2026-12-04T10:00:00Z", "0001-01-01T00:00:00Z", 1)),
		}
		for name, body := range cases {
			t.Run(name, func(t *testing.T) {
				recs := newTestWorkspaceRecords(t)
				writeStaffFile(t, recs, staffPaneFile, body)
				if rec, err := recs.StaffPane(); !errors.Is(err, errRecord) || rec != nil {
					t.Errorf("StaffPane() = %+v, %v; want nil and errRecord", rec, err)
				}
			})
		}
	})
}

// TestReadStrictObjectStringValidation directly tests readStrictObject on a
// minimal object so invalid UTF-8 and unpaired surrogates cannot be masked by
// higher-level field schema checks.
func TestReadStrictObjectStringValidation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		data    []byte
		want    string
		wantErr bool
	}{
		{"valid utf8", []byte(`{"k":"hello"}`), "hello", false},
		{"valid surrogate pair", []byte(`{"k":"\uD83D\uDE00"}`), "\U0001F600", false},
		{"invalid utf8 byte", append([]byte(`{"k":"a`), 0xff, 'b', '"', '}'), "", true},
		{"unpaired high surrogate", []byte(`{"k":"\uD800"}`), "", true},
		{"unpaired low surrogate", []byte(`{"k":"\uDC00"}`), "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recs := newTestWorkspaceRecords(t)
			writeStaffFile(t, recs, staffPaneFile, tc.data)
			obj, err := recs.readStrictObject(staffPaneFile)
			if tc.wantErr {
				if !errors.Is(err, errRecord) {
					t.Fatalf("readStrictObject(%s) = %v, err=%v; want errRecord", tc.name, obj, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("readStrictObject(%s) err = %v; want nil", tc.name, err)
			}
			fields, err := obj.CollectOnly("k")
			if err != nil {
				t.Fatalf("CollectOnly err = %v", err)
			}
			got, err := strictjson.RequiredString(fields, "k")
			if err != nil || got != tc.want {
				t.Fatalf("RequiredString(k) = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

// TestCheckStaffPane verifies all outcomes of staff-pane.json verification
// against Herdr and ensures that an unreadable pane list never looks like a
// missing pane and the zero value fails closed.
func TestCheckStaffPane(t *testing.T) {
	t.Parallel()
	var zero StaffPaneCheck
	if zero.Kind() != StaffPaneUnreadable || !zero.BlocksSend() || zero.Excludes(testPane("w1:p9")) {
		t.Fatalf("zero StaffPaneCheck = %+v; want fail-closed", zero)
	}

	pane9 := testPane("w1:p9")
	pane1 := testPane("w1:p1")
	wsAgents := []Agent{
		{Pane: pane1, Workspace: "w1", Kind: paneinput.AgentClaudeCode, Status: AgentIdle},
		{Pane: pane9, Workspace: "w1", Kind: paneinput.AgentClaudeCode, Status: AgentIdle},
	}

	t.Run("no record skips herdr", func(t *testing.T) {
		recs := newTestWorkspaceRecords(t)
		rec := newRecorder(t)
		called := false
		got := checkStaffPane(context.Background(), NewHerdr(rec.commands(nil)), &recs, nil, "w1", wsAgents, func() ([]listedPane, error) {
			called = true
			return nil, nil
		})
		if called || got.Kind() != StaffPaneNone || got.BlocksSend() || len(rec.recorded()) != 0 {
			t.Fatalf("got = %+v, called=%t, cmds=%+v", got, called, rec.recorded())
		}
	})

	t.Run("nil records with dirErr is unreadable", func(t *testing.T) {
		rec := newRecorder(t)
		got := checkStaffPane(context.Background(), NewHerdr(rec.commands(nil)), nil, errors.New("bad dir"), "w1", wsAgents, nil)
		if got.Kind() != StaffPaneUnreadable || !got.BlocksSend() || got.Detail() == "" {
			t.Fatalf("got = %+v", got)
		}
	})

	t.Run("verified exclude filters staff pane", func(t *testing.T) {
		recs := newTestWorkspaceRecords(t)
		writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p9", 4321))
		rec := newRecorder(t)
		rec.reply("herdr pane process-info --pane w1:p9", processInfoOutput("w1:p9", 1000, 4321, 4321))
		panes := []listedPane{{ID: pane9, Workspace: "w1", HasAgent: true, Kind: paneinput.AgentClaudeCode}}
		got := checkStaffPane(context.Background(), NewHerdr(rec.commands(nil)), &recs, nil, "w1", wsAgents, func() ([]listedPane, error) {
			return panes, nil
		})
		if got.Kind() != StaffPaneExclude || got.BlocksSend() || got.Pane() != pane9 || !got.Excludes(pane9) || got.Excludes(pane1) {
			t.Fatalf("got = %+v", got)
		}
		filtered := got.FilterAgents(wsAgents)
		if len(filtered) != 1 || filtered[0].Pane != pane1 {
			t.Errorf("FilterAgents = %+v, want only w1:p1", filtered)
		}
	})

	t.Run("pane missing from readable pane list", func(t *testing.T) {
		recs := newTestWorkspaceRecords(t)
		writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p9", 4321))
		rec := newRecorder(t)
		panes := []listedPane{{ID: pane1, Workspace: "w1", HasAgent: true, Kind: paneinput.AgentClaudeCode}}
		got := checkStaffPane(context.Background(), NewHerdr(rec.commands(nil)), &recs, nil, "w1", wsAgents[:1], func() ([]listedPane, error) {
			return panes, nil
		})
		if got.Kind() != StaffPaneMissing || got.BlocksSend() || got.Pane() != pane9 {
			t.Fatalf("got = %+v", got)
		}
		held, err := recs.Lock()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = held.Close() }()
		if err := held.RemoveStaffPane(); err != nil {
			t.Fatalf("RemoveStaffPane: %v", err)
		}
		if r, err := recs.StaffPane(); err != nil || r != nil {
			t.Errorf("StaffPane after remove = %+v, %v; want nil", r, err)
		}
	})

	t.Run("pane list unreadable never treated as missing", func(t *testing.T) {
		recs := newTestWorkspaceRecords(t)
		writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p9", 4321))
		rec := newRecorder(t)
		got := checkStaffPane(context.Background(), NewHerdr(rec.commands(nil)), &recs, nil, "w1", wsAgents, func() ([]listedPane, error) {
			return nil, errors.New("herdr down")
		})
		if got.Kind() != StaffPaneUnreadable || !got.BlocksSend() {
			t.Fatalf("got = %+v; want StaffPaneUnreadable", got)
		}
	})

	t.Run("pane present with no agent", func(t *testing.T) {
		recs := newTestWorkspaceRecords(t)
		writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p9", 4321))
		rec := newRecorder(t)
		panes := []listedPane{{ID: pane9, Workspace: "w1", HasAgent: false}}
		got := checkStaffPane(context.Background(), NewHerdr(rec.commands(nil)), &recs, nil, "w1", wsAgents[:1], func() ([]listedPane, error) {
			return panes, nil
		})
		if got.Kind() != StaffPaneNoAgent || got.BlocksSend() || got.Pane() != pane9 {
			t.Fatalf("got = %+v", got)
		}
	})

	t.Run("process group changed blocks send", func(t *testing.T) {
		recs := newTestWorkspaceRecords(t)
		writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w2:p9", 4321))
		rec := newRecorder(t)
		rec.reply("herdr pane process-info --pane w2:p9", processInfoOutput("w2:p9", 1000, 9999, 9999))
		w2Pane := testPane("w2:p9")
		panes := []listedPane{{ID: w2Pane, Workspace: "w2", HasAgent: true, Kind: paneinput.AgentClaudeCode}}
		got := checkStaffPane(context.Background(), NewHerdr(rec.commands(nil)), &recs, nil, "w2", wsAgents, func() ([]listedPane, error) {
			return panes, nil
		})
		if got.Kind() != StaffPaneProcessChanged || !got.BlocksSend() || got.Pane() != w2Pane || got.Detail() == "" {
			t.Fatalf("got = %+v", got)
		}
	})

	t.Run("process-info error blocks send", func(t *testing.T) {
		recs := newTestWorkspaceRecords(t)
		writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p9", 4321))
		rec := newRecorder(t)
		rec.fail("herdr pane process-info --pane w1:p9", errors.New("boom"))
		panes := []listedPane{{ID: pane9, Workspace: "w1", HasAgent: true, Kind: paneinput.AgentClaudeCode}}
		got := checkStaffPane(context.Background(), NewHerdr(rec.commands(nil)), &recs, nil, "w1", wsAgents, func() ([]listedPane, error) {
			return panes, nil
		})
		if got.Kind() != StaffPaneUnreadable || !got.BlocksSend() {
			t.Fatalf("got = %+v", got)
		}
	})

	t.Run("recorded pane in another workspace is unreadable", func(t *testing.T) {
		recs := newTestWorkspaceRecords(t)
		writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w2:p9", 4321))
		rec := newRecorder(t)
		panes := []listedPane{{ID: testPane("w2:p9"), Workspace: "w2", HasAgent: true, Kind: paneinput.AgentClaudeCode}}
		got := checkStaffPane(context.Background(), NewHerdr(rec.commands(nil)), &recs, nil, "w1", wsAgents, func() ([]listedPane, error) {
			return panes, nil
		})
		if got.Kind() != StaffPaneUnreadable || !got.BlocksSend() {
			t.Fatalf("got = %+v", got)
		}
	})
}

// TestStaffPaneStatusBlocksSend checks that StaffPaneStatus.BlocksSend allows
// only the four explicit safe statuses and fails closed for changed,
// unreadable, and unknown values, and that both Row.suppressesSendItems and
// applyMidTickStaffBlock share that check.
func TestStaffPaneStatusBlocksSend(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		status StaffPaneStatus
		want   bool
	}{
		{"none", StaffPaneStatusNone, false},
		{"match", StaffPaneStatusMatch, false},
		{"missing", StaffPaneStatusMissing, false},
		{"no_agent", StaffPaneStatusNoAgent, false},
		{"changed", StaffPaneStatusChanged, true},
		{"unreadable", StaffPaneStatusUnreadable, true},
		{"unknown", StaffPaneStatus(99), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.status.BlocksSend(); got != tc.want {
				t.Errorf("StaffPaneStatus(%d).BlocksSend() = %v, want %v", tc.status, got, tc.want)
			}
			row := Row{StaffPaneProcess: tc.status}
			if got := row.suppressesSendItems(); got != tc.want {
				t.Errorf("Row{StaffPaneProcess:%d}.suppressesSendItems() = %v, want %v", tc.status, got, tc.want)
			}
		})
	}

	// applyMidTickStaffBlock treats an unknown StaffPaneStatus as already
	// blocked and does not duplicate needs-check annotations, while a safe
	// status transitions to StateNeedsCheck on mid-tick unreadable.
	alreadyBlocked := Row{State: StateNeedsCheck, StaffPaneProcess: StaffPaneStatus(99)}
	applyMidTickStaffBlock(&alreadyBlocked, &ActionResult{Outcome: OutcomeNotSent, Reason: NotSentStaffUnreadable, Detail: "unreadable"})
	if alreadyBlocked.StaffUnreadable || len(alreadyBlocked.Unreadable) != 0 {
		t.Errorf("already-blocked row modified: %+v", alreadyBlocked)
	}

	safe := Row{State: StateProposeNext, StaffPaneProcess: StaffPaneStatusMatch, Next: &Next{Text: "/mkarch 0001"}}
	applyMidTickStaffBlock(&safe, &ActionResult{Outcome: OutcomeNotSent, Reason: NotSentStaffUnreadable, Detail: "unreadable"})
	if !safe.StaffUnreadable || safe.State != StateNeedsCheck || safe.Next != nil || len(safe.Unreadable) != 1 {
		t.Errorf("safe row after mid-tick unreadable = %+v; want StateNeedsCheck, StaffUnreadable, Next=nil", safe)
	}
}

const otherStaffRunID = "fedcba9876543210fedcba9876543210"

var staffTestTime = time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

// heldStaffRecords returns the held records of a new worktree directory.
func heldStaffRecords(t *testing.T) *HeldWorkspace {
	t.Helper()
	held, err := newTestWorkspaceRecords(t).Lock()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	return held
}

func validAssignmentStart(run string, seq int, step WorkflowStep) AssignmentStart {
	a := AssignmentStart{
		Version: 1, Run: run, Seq: seq, Workflow: "runpr", Step: step.Name(), Branch: "isseis/0149-x", PR: new(42),
		Command: "runpr", Pane: "w1:p2", Agent: "claude_code", Model: "opus", Effort: "medium",
		Head: strings.Repeat("a", 40), Threads: 0, SentAt: staffTestTime,
	}
	if step == WorkflowStepFixpr {
		a.Command, a.Class, a.Threads = "fixpr", new("high"), 2
	}
	return a
}

func validAssignmentEnd(run string, seq int, ended time.Time) AssignmentEnd {
	return AssignmentEnd{
		Version: 1, Run: run, Seq: seq, EndedAt: ended, Session: new("session-1"), Inputs: []string{"clear", "command"},
		State: new("open"), Head: new(strings.Repeat("b", 40)), Threads: new(0),
		Result: "outcome", Outcome: new("no_threads"), Next: new("runpr"),
	}
}

func validStaffWait(run string, seq int, created time.Time) StaffWait {
	return StaffWait{
		Version: 1, Run: run, Seq: seq, Phase: "assignment_end", MaxAssignment: 1, Assignment: new(1),
		Session: new("session-1"), Inputs: []string{"clear"}, WaitedMillis: 1500, CreatedAt: created,
	}
}

func validStaffRunEnd(run string, at time.Time) StaffRunEnd {
	return StaffRunEnd{Version: 1, Run: run, PR: 42, Result: "stopped", Stop: new("threads_left"), At: at}
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestStaffActiveNotOverwritten checks that staff-active.json is written in
// the form its strict reader reads back and never over one that exists.
func TestStaffActiveNotOverwritten(t *testing.T) {
	t.Parallel()
	held := heldStaffRecords(t)
	pane, err := ParsePaneID("w1:p9")
	if err != nil {
		t.Fatal(err)
	}
	rec := StaffActiveRecord{
		Run: testStaffRunID, Workflow: "runpr", PR: 42, Pane: pane, PGID: 4321,
		StartDefs: StaffStartDefs{RunprMD: testBlobRunpr, FixprMD: testBlobFixpr, SettingsJSON: testBlobSet}, StartedAt: staffTestTime,
	}
	if err := held.CreateStaffActive(rec); err != nil {
		t.Fatal(err)
	}
	state, got, err := held.StaffActive()
	rec.Version = 1
	if err != nil || state != StaffActivePresent || *got != rec {
		t.Fatalf("read back %v, %+v, %v; want %+v", state, got, err, rec)
	}
	before := readFile(t, held.dir, staffActiveFile)
	other := rec
	other.Run = otherStaffRunID
	if err := held.CreateStaffActive(other); !errors.Is(err, privatefile.ErrExist) {
		t.Errorf("second create: %v, want ErrExist", err)
	}
	if after := readFile(t, held.dir, staffActiveFile); after != before {
		t.Errorf("the record changed: %s", after)
	}
	bad := rec
	bad.PGID = 0
	if err := heldStaffRecords(t).CreateStaffActive(bad); !errors.Is(err, errRecord) {
		t.Errorf("a record of another form: %v, want errRecord", err)
	}
}

// TestStaffPaneReplaced checks that staff-pane.json is replaced by rename,
// read back in its strict form, and that a symbolic link in its place is
// refused and kept.
func TestStaffPaneReplaced(t *testing.T) {
	t.Parallel()
	held := heldStaffRecords(t)
	write := func(pane string, pgid int64) error {
		id, err := ParsePaneID(pane)
		if err != nil {
			t.Fatal(err)
		}
		return held.ReplaceStaffPane(StaffPaneRecord{Pane: id, PGID: pgid, WrittenAt: staffTestTime})
	}
	if err := write("w1:p1", 900); err != nil {
		t.Fatal(err)
	}
	if err := write("w1:p1", 905); err != nil {
		t.Fatalf("replacing: %v", err)
	}
	got, err := held.StaffPane()
	if err != nil || got == nil || got.Pane.String() != "w1:p1" || got.PGID != 905 || !got.WrittenAt.Equal(staffTestTime) {
		t.Fatalf("read back %+v, %v; want w1:p1 and 905", got, err)
	}
	if err := write("w1:p1", 0); !errors.Is(err, errRecord) {
		t.Errorf("a record of another form: %v, want errRecord", err)
	}
	// A link in its place is refused, and the link is kept.
	path := filepath.Join(held.dir, staffPaneFile)
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, validStaffPaneJSON("w1:p1", 900), privatefile.Mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if _, ok := errors.AsType[*privatefile.UnsafeError](write("w1:p1", 910)); !ok {
		t.Errorf("over a link: %v, want UnsafeError", err)
	}
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was not kept: %v", err)
	}
}

// TestAssignmentRecordNotOverwritten checks that an assignment's start and
// end are written in the form their strict reader reads back, never over
// ones that exist, and listed in order of number.
func TestAssignmentRecordNotOverwritten(t *testing.T) {
	t.Parallel()
	held := heldStaffRecords(t)
	first := validAssignmentStart(testStaffRunID, 2, WorkflowStepFixpr)
	if err := held.BeginAssignment(first); err != nil {
		t.Fatal(err)
	}
	second := validAssignmentStart(testStaffRunID, 10, WorkflowStepRunpr)
	second.Branch = "isseis/caf\u00e9" // git accepts a branch name beyond ASCII
	second.Agent = agentLabel(paneinput.AgentOpenCode)
	second.Model = "DeepSeek V4.1 Flash 1017 OpenCode Go"
	second.Effort = "-"
	if err := held.BeginAssignment(second); err != nil {
		t.Fatal(err)
	}
	end := validAssignmentEnd(testStaffRunID, 2, staffTestTime.Add(time.Hour))
	if err := held.EndAssignment(end); err != nil {
		t.Fatal(err)
	}
	// Another run's assignment is not listed with this run's.
	if err := held.BeginAssignment(validAssignmentStart(otherStaffRunID, 1, WorkflowStepRunpr)); err != nil {
		t.Fatal(err)
	}
	before := recordsSnapshot(t, held.WorkspaceRecords)
	again := first
	again.Threads = 7
	if err := held.BeginAssignment(again); !errors.Is(err, privatefile.ErrExist) {
		t.Errorf("second start: %v, want ErrExist", err)
	}
	if err := held.EndAssignment(end); !errors.Is(err, privatefile.ErrExist) {
		t.Errorf("second end: %v, want ErrExist", err)
	}
	if after := recordsSnapshot(t, held.WorkspaceRecords); !maps.Equal(after, before) {
		t.Error("a record changed")
	}
	got, err := held.Assignments(testStaffRunID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Start.Seq != 2 || got[1].Start.Seq != 10 {
		t.Fatalf("assignments = %+v, want 2 then 10", got)
	}
	if got[0].End == nil || got[1].End != nil {
		t.Errorf("ends = %v, %v; want the first only", got[0].End, got[1].End)
	}
	if *got[0].Start.Class != "high" || got[0].Start.Step != "fixpr" || !slices.Equal(got[0].End.Inputs, end.Inputs) || *got[0].End.Outcome != "no_threads" {
		t.Errorf("read back %+v / %+v", got[0].Start, *got[0].End)
	}
	if got[1].Start.Agent != second.Agent || got[1].Start.Model != second.Model || got[1].Start.Effort != second.Effort {
		t.Errorf("read back opencode %+v", got[1].Start)
	}
}

// TestStaffRecordsRejectOtherForms checks that a record of another form is
// never written: each change breaks one rule of its kind.
func TestStaffRecordsRejectOtherForms(t *testing.T) {
	t.Parallel()
	starts := map[string]func(a *AssignmentStart){
		"run":                              func(a *AssignmentStart) { a.Run = "x" },
		"number":                           func(a *AssignmentStart) { a.Seq = 0 },
		"workflow":                         func(a *AssignmentStart) { a.Workflow = "fixpr" },
		"step":                             func(a *AssignmentStart) { a.Step = "mergemain" },
		"command":                          func(a *AssignmentStart) { a.Command = "fixpr" },
		"branch":                           func(a *AssignmentStart) { a.Branch = "" },
		"pr":                               func(a *AssignmentStart) { a.PR = new(0) },
		"pane":                             func(a *AssignmentStart) { a.Pane = "p2" },
		"agent":                            func(a *AssignmentStart) { a.Agent = "codex" },
		"head":                             func(a *AssignmentStart) { a.Head = "abc" },
		"class on runpr":                   func(a *AssignmentStart) { a.Class = new("high") },
		"time":                             func(a *AssignmentStart) { a.SentAt = time.Time{} },
		"negative threads":                 func(a *AssignmentStart) { a.Threads = -1 },
		"model":                            func(a *AssignmentStart) { a.Model = "" },
		"model with a blank":               func(a *AssignmentStart) { a.Model = "opus 5" },
		"claude unknown model":             func(a *AssignmentStart) { a.Model = "DeepSeek V4.1 Flash 1017 OpenCode Go" },
		"claude unknown effort":            func(a *AssignmentStart) { a.Effort = "-" },
		"opencode model with a line":       func(a *AssignmentStart) { a.Agent = agentLabel(paneinput.AgentOpenCode); a.Model = "DeepSeek\nV4.1" },
		"opencode model with double space": func(a *AssignmentStart) { a.Agent = agentLabel(paneinput.AgentOpenCode); a.Model = "DeepSeek  V4.1" },
		"opencode effort with a blank": func(a *AssignmentStart) {
			a.Agent = agentLabel(paneinput.AgentOpenCode)
			a.Model = "DeepSeek V4.1"
			a.Effort = "high low"
		},
		"branch with a line": func(a *AssignmentStart) { a.Branch = "b\nx" },
		"effort with a tab":  func(a *AssignmentStart) { a.Effort = "\thigh" },
		"version":            func(a *AssignmentStart) { a.Version = 2 },
		"effort":             func(a *AssignmentStart) { a.Effort = "" },
		"no PR is accepted":  nil,
		"fixpr has no class": nil,
	}
	for name, change := range starts {
		a := validAssignmentStart(testStaffRunID, 1, WorkflowStepRunpr)
		switch name {
		case "no PR is accepted":
			a.PR = nil
			if err := heldStaffRecords(t).BeginAssignment(a); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		case "fixpr has no class":
			a = validAssignmentStart(testStaffRunID, 1, WorkflowStepFixpr)
			a.Class = nil
		default:
			change(&a)
		}
		if err := heldStaffRecords(t).BeginAssignment(a); !errors.Is(err, errRecord) {
			t.Errorf("start %s: %v, want errRecord", name, err)
		}
	}
	ends := map[string]func(e *AssignmentEnd){
		"input":                func(e *AssignmentEnd) { e.Inputs = []string{"none"} },
		"no inputs":            func(e *AssignmentEnd) { e.Inputs = nil },
		"state":                func(e *AssignmentEnd) { e.State = new("draft") },
		"result":               func(e *AssignmentEnd) { e.Result = "done" },
		"outcome and stop":     func(e *AssignmentEnd) { e.Stop = new("timeout") },
		"stopped without stop": func(e *AssignmentEnd) { e.Result, e.Outcome = "stopped", nil },
		"unknown stop":         func(e *AssignmentEnd) { e.Result, e.Outcome, e.Stop = "stopped", nil, new("other") },
		"released with one":    func(e *AssignmentEnd) { e.Result = "released" },
		"unreadable outcome":   func(e *AssignmentEnd) { e.Outcome = new("unreadable") },
		"next":                 func(e *AssignmentEnd) { e.Next = new("again") },
		"empty session":        func(e *AssignmentEnd) { e.Session = new("") },
	}
	for name, change := range ends {
		e := validAssignmentEnd(testStaffRunID, 1, staffTestTime)
		change(&e)
		if err := heldStaffRecords(t).EndAssignment(e); !errors.Is(err, errRecord) {
			t.Errorf("end %s: %v, want errRecord", name, err)
		}
	}
	waits := map[string]func(w *StaffWait){
		"phase":                    func(w *StaffWait) { w.Phase = "later" },
		"assignment past the last": func(w *StaffWait) { w.Assignment = new(2) },
		"before send with inputs":  func(w *StaffWait) { w.Phase, w.Assignment, w.Session = "before_send", nil, nil },
		"negative wait":            func(w *StaffWait) { w.WaitedMillis = -1 },
	}
	for name, change := range waits {
		w := validStaffWait(testStaffRunID, 1, staffTestTime)
		change(&w)
		if err := heldStaffRecords(t).CreateStaffWait(w); !errors.Is(err, errRecord) {
			t.Errorf("wait %s: %v, want errRecord", name, err)
		}
	}
	runEnds := map[string]func(e *StaffRunEnd){
		"stopped without a reason": func(e *StaffRunEnd) { e.Stop = nil },
		"ended with a reason":      func(e *StaffRunEnd) { e.Result = "ended" },
		"result":                   func(e *StaffRunEnd) { e.Result = "gone" },
		"pr":                       func(e *StaffRunEnd) { e.PR = 0 },
	}
	for name, change := range runEnds {
		e := validStaffRunEnd(testStaffRunID, staffTestTime)
		change(&e)
		if err := heldStaffRecords(t).CreateStaffRunEnd(e); !errors.Is(err, errRecord) {
			t.Errorf("run end %s: %v, want errRecord", name, err)
		}
	}
}

// TestStaffWaitAndRunEndRecords checks that a wait and a run end are read
// back in their strict form and never written over ones that exist.
func TestStaffWaitAndRunEndRecords(t *testing.T) {
	t.Parallel()
	held := heldStaffRecords(t)
	before := validStaffWait(testStaffRunID, 1, staffTestTime)
	before.Phase, before.Assignment, before.Session, before.Inputs, before.MaxAssignment = "before_send", nil, nil, []string{}, 0
	for _, w := range []StaffWait{before, validStaffWait(testStaffRunID, 2, staffTestTime)} {
		if err := held.CreateStaffWait(w); err != nil {
			t.Fatal(err)
		}
	}
	if err := held.CreateStaffWait(validStaffWait(testStaffRunID, 2, staffTestTime)); !errors.Is(err, privatefile.ErrExist) {
		t.Errorf("second wait: %v, want ErrExist", err)
	}
	waits, err := held.StaffWaits(testStaffRunID)
	if err != nil || len(waits) != 2 || waits[0].Phase != "before_send" || *waits[1].Assignment != 1 || waits[1].WaitedMillis != 1500 {
		t.Fatalf("waits = %+v, %v", waits, err)
	}
	if got, err := held.ReadStaffRunEnd(testStaffRunID); err != nil || got != nil {
		t.Fatalf("no run end: %+v, %v", got, err)
	}
	if err := held.CreateStaffRunEnd(validStaffRunEnd(testStaffRunID, staffTestTime)); err != nil {
		t.Fatal(err)
	}
	if err := held.CreateStaffRunEnd(validStaffRunEnd(testStaffRunID, staffTestTime)); !errors.Is(err, privatefile.ErrExist) {
		t.Errorf("second run end: %v, want ErrExist", err)
	}
	got, err := held.ReadStaffRunEnd(testStaffRunID)
	if err != nil || got == nil || *got.Stop != "threads_left" || got.PR != 42 {
		t.Fatalf("run end = %+v, %v", got, err)
	}
}

// TestStaffRecordsStrictReadOfRun checks that the readers of the run's
// records refuse a member they do not know or see twice, a string that is
// not UTF-8, a missing member, and a record naming another run, and that one
// such record makes the whole list unreadable.
func TestStaffRecordsStrictReadOfRun(t *testing.T) {
	t.Parallel()
	start := `{"version":1,"run":"` + testStaffRunID + `","seq":2,"workflow":"runpr","step":"runpr","branch":"b","pr":42,"command":"runpr","pane":"w1:p2","agent":"claude_code","model":"opus","effort":"medium","head":"` + strings.Repeat("a", 40) + `","threads":0,"class":null,"sent_at":"2026-12-04T10:00:00Z"}`
	readRunEnd := func(r WorkspaceRecords) error {
		_, err := r.ReadStaffRunEnd(testStaffRunID)
		return err
	}
	cases := map[string]struct {
		name    string
		data    string
		wantErr string
		read    func(r WorkspaceRecords) error
	}{
		"unknown member":     {"start", strings.Replace(start, `"threads":0`, `"threads":0,"title":"x"`, 1), "", nil},
		"member twice":       {"start", strings.Replace(start, `"threads":0`, `"threads":0,"threads":1`, 1), "", nil},
		"not UTF-8":          {"start", strings.Replace(start, `"branch":"b"`, "\"branch\":\"b\xff\"", 1), "UTF-8", nil},
		"missing member":     {"start", strings.Replace(start, `"class":null,`, ``, 1), "", nil},
		"another run":        {"start", strings.Replace(start, testStaffRunID, otherStaffRunID, 1), "", nil},
		"wrong kind":         {"start", strings.Replace(start, `"threads":0`, `"threads":"0"`, 1), "", nil},
		"trailing data":      {"start", start + "{}", "", nil},
		"end key input":      {"end", `{"version":1,"run":"` + testStaffRunID + `","seq":2,"ended_at":"2026-12-04T10:00:00Z","session":null,"inputs":["key"],"state":null,"head":null,"threads":null,"result":"released","outcome":null,"stop":null,"next":null}`, "", nil},
		"end unknown member": {"end", `{"version":1,"run":"` + testStaffRunID + `","seq":2,"ended_at":"2026-12-04T10:00:00Z","session":null,"inputs":[],"state":null,"head":null,"threads":null,"result":"released","outcome":null,"stop":null,"next":null,"screen":"x"}`, "", nil},
		"wait member twice": {"wait", `{"version":1,"version":1,"run":"` + testStaffRunID + `","seq":1,"phase":"before_send","max_assignment":0,"assignment":null,"session":null,"inputs":[],"waited_ms":0,"created_at":"2026-12-04T10:00:00Z"}`, "", func(r WorkspaceRecords) error {
			_, err := r.StaffWaits(testStaffRunID)
			return err
		}},
		"run end member twice": {"run end", `{"version":1,"version":1,"run":"` + testStaffRunID + `","pr":42,"result":"ended","stop":null,"at":"2026-12-04T10:00:00Z"}`, "", readRunEnd},
		"run end not UTF-8":    {"run end", "{\"version\":1,\"run\":\"" + testStaffRunID + "\",\"pr\":42,\"result\":\"ended\",\"stop\":null,\"at\":\"2026-12-04T10:00:00Z\xff\"}", "UTF-8", readRunEnd},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			held := heldStaffRecords(t)
			// A readable first assignment, read before the bad one, so the
			// list fails as a whole and returns nothing of it.
			if err := held.BeginAssignment(validAssignmentStart(testStaffRunID, 1, WorkflowStepRunpr)); err != nil {
				t.Fatal(err)
			}
			switch c.name {
			case "start":
				writeStaffFile(t, held.WorkspaceRecords, assignmentFile(testStaffRunID, 2, "start"), []byte(c.data))
			case "end":
				if err := held.BeginAssignment(validAssignmentStart(testStaffRunID, 2, WorkflowStepRunpr)); err != nil {
					t.Fatal(err)
				}
				writeStaffFile(t, held.WorkspaceRecords, assignmentFile(testStaffRunID, 2, "end"), []byte(c.data))
			case "wait":
				writeStaffFile(t, held.WorkspaceRecords, staffWaitFile(testStaffRunID, 1), []byte(c.data))
			case "run end":
				writeStaffFile(t, held.WorkspaceRecords, staffRunEndFile(testStaffRunID), []byte(c.data))
			}
			read := c.read
			if read == nil {
				read = func(r WorkspaceRecords) error {
					got, err := r.Assignments(testStaffRunID)
					if got != nil {
						t.Errorf("read %+v", got)
					}
					return err
				}
			}
			err := read(held.WorkspaceRecords)
			if !errors.Is(err, errRecord) {
				t.Errorf("error = %v, want errRecord", err)
			}
			if c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)) {
				t.Errorf("error = %v, want %q", err, c.wantErr)
			}
		})
	}
}

// TestStaffRecordOverTheSizeIsNotWritten checks that a record the reader
// would refuse for its size is not written, so a run's list stays readable.
func TestStaffRecordOverTheSizeIsNotWritten(t *testing.T) {
	t.Parallel()
	held := heldStaffRecords(t)
	if err := held.BeginAssignment(validAssignmentStart(testStaffRunID, 1, WorkflowStepRunpr)); err != nil {
		t.Fatal(err)
	}
	end := validAssignmentEnd(testStaffRunID, 1, staffTestTime.Add(time.Hour))
	end.Session = new(strings.Repeat("s", recordLimit))
	if err := held.EndAssignment(end); !errors.Is(err, errRecord) {
		t.Fatalf("EndAssignment = %v, want errRecord", err)
	}
	if _, ok := recordsSnapshot(t, held.WorkspaceRecords)[assignmentFile(testStaffRunID, 1, partEnd)]; ok {
		t.Error("the end over the size was written")
	}
}

// TestCleanupStaffRecords checks what chief's start removes of the staff
// records and what it keeps: records of exactly 14 days are kept and older
// ones removed; an assignment without an end, every record of the active
// run, and the staff-active and staff-pane records are kept; and nothing is
// removed while the staff-active record cannot be read.
func TestCleanupStaffRecords(t *testing.T) {
	t.Parallel()
	now := staffTestTime.Add(30 * 24 * time.Hour)
	// The 14 days are written apart from the constant, so a change of it
	// fails this test.
	exactly := now.Add(-14 * 24 * time.Hour)
	older := exactly.Add(-time.Nanosecond)
	const (
		runOld = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		runNew = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)
	setup := func(t *testing.T, active []byte) *HeldWorkspace {
		t.Helper()
		held := heldStaffRecords(t)
		for _, run := range []string{runOld, runNew, testStaffRunID} {
			ended := older
			if run == runNew {
				ended = exactly
			}
			// 1: ended; 2: no end.
			for seq := 1; seq <= 2; seq++ {
				if err := held.BeginAssignment(validAssignmentStart(run, seq, WorkflowStepRunpr)); err != nil {
					t.Fatal(err)
				}
			}
			if err := held.EndAssignment(validAssignmentEnd(run, 1, ended)); err != nil {
				t.Fatal(err)
			}
			if err := held.CreateStaffWait(validStaffWait(run, 1, ended)); err != nil {
				t.Fatal(err)
			}
			if err := held.CreateStaffRunEnd(validStaffRunEnd(run, ended)); err != nil {
				t.Fatal(err)
			}
		}
		if active != nil {
			writeStaffFile(t, held.WorkspaceRecords, staffActiveFile, active)
		}
		writeStaffFile(t, held.WorkspaceRecords, staffPaneFile, validStaffPaneJSON("w1:p1", 900))
		return held
	}

	t.Run("removes only old finished records of other runs", func(t *testing.T) {
		t.Parallel()
		// The active run is testStaffRunID, whose records are all old.
		held := setup(t, validStaffActiveJSON("w1:p1", 900))
		before := recordsSnapshot(t, held.WorkspaceRecords)
		if _, err := held.cleanup(now); err != nil {
			t.Fatal(err)
		}
		got := slices.Sorted(maps.Keys(recordsSnapshot(t, held.WorkspaceRecords)))
		// Only runOld's ended assignment, wait, and run end are older than
		// 14 days and of a run that is not active.
		for _, name := range []string{assignmentFile(runOld, 1, "start"), assignmentFile(runOld, 1, "end"), staffWaitFile(runOld, 1), staffRunEndFile(runOld)} {
			delete(before, name)
		}
		if want := slices.Sorted(maps.Keys(before)); !slices.Equal(got, want) {
			t.Errorf("left %v\nwant %v", got, want)
		}
	})
	t.Run("removes old records of every run when no run is active", func(t *testing.T) {
		t.Parallel()
		held := setup(t, nil)
		if _, err := held.cleanup(now); err != nil {
			t.Fatal(err)
		}
		left := recordsSnapshot(t, held.WorkspaceRecords)
		if _, ok := left[staffRunEndFile(testStaffRunID)]; ok {
			t.Error("the old run end of a run no longer active was kept")
		}
		if _, ok := left[assignmentFile(testStaffRunID, 2, "start")]; !ok {
			t.Error("an assignment without an end was removed")
		}
	})
	t.Run("keeps everything when the active record cannot be read", func(t *testing.T) {
		t.Parallel()
		held := setup(t, []byte(`{"version":1}`))
		before := recordsSnapshot(t, held.WorkspaceRecords)
		if _, err := held.cleanup(now); !errors.Is(err, errRecord) {
			t.Errorf("error = %v, want errRecord", err)
		}
		if after := recordsSnapshot(t, held.WorkspaceRecords); !maps.Equal(after, before) {
			t.Error("records were removed")
		}
	})
	t.Run("removes an old end left without its start", func(t *testing.T) {
		t.Parallel()
		held := setup(t, validStaffActiveJSON("w1:p1", 900))
		for _, run := range []string{runNew, runOld, testStaffRunID} {
			if err := os.Remove(filepath.Join(held.dir, assignmentFile(run, 1, partStart))); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := held.cleanup(now); err != nil {
			t.Fatal(err)
		}
		left := recordsSnapshot(t, held.WorkspaceRecords)
		for run, kept := range map[string]bool{runOld: false, runNew: true, testStaffRunID: true} {
			if _, ok := left[assignmentFile(run, 1, partEnd)]; ok != kept {
				t.Errorf("the end of %s left alone: kept %v, want %v", run, ok, kept)
			}
		}
	})
	t.Run("keeps an unreadable record and reports it", func(t *testing.T) {
		t.Parallel()
		held := setup(t, nil)
		writeStaffFile(t, held.WorkspaceRecords, staffRunEndFile(runOld), []byte(`{}`))
		if _, err := held.cleanup(now); !errors.Is(err, errRecord) {
			t.Errorf("error = %v, want errRecord", err)
		}
		if _, ok := recordsSnapshot(t, held.WorkspaceRecords)[staffRunEndFile(runOld)]; !ok {
			t.Error("the unreadable record was removed")
		}
	})
}

// recordsSnapshot returns the names and contents of the files in records'
// directory, a directory (an exclusion) by its name.
func recordsSnapshot(t *testing.T, records WorkspaceRecords) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(records.dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		if e.IsDir() {
			out[e.Name()] = "<directory>"
			continue
		}
		data, err := os.ReadFile(filepath.Join(records.dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = string(data)
	}
	return out
}

// TestMergeGateAssignmentRecords checks the records of the runpr_merge_gate
// step: its start sends the runpr command and is read back with the step's
// name, an end with no_threads_unasked and runpr_merge_gate next is read back
// as written, and a start of the step with another command or with a class
// is rejected.
func TestMergeGateAssignmentRecords(t *testing.T) {
	t.Parallel()
	held := heldStaffRecords(t)
	first := validAssignmentStart(testStaffRunID, 1, WorkflowStepRunpr)
	end := validAssignmentEnd(testStaffRunID, 1, staffTestTime)
	end.Outcome, end.Next = new("no_threads_unasked"), new("runpr_merge_gate")
	gate := validAssignmentStart(testStaffRunID, 2, WorkflowStepRunprMergeGate)
	if gate.Command != "runpr" {
		t.Fatalf("the step's start sends %q", gate.Command)
	}
	if err := held.BeginAssignment(first); err != nil {
		t.Fatal(err)
	}
	if err := held.EndAssignment(end); err != nil {
		t.Fatal(err)
	}
	if err := held.BeginAssignment(gate); err != nil {
		t.Fatal(err)
	}
	as, err := held.Assignments(testStaffRunID)
	if err != nil || len(as) != 2 || as[0].End == nil {
		t.Fatalf("Assignments = %+v, %v", as, err)
	}
	if e := as[0].End; *e.Outcome != "no_threads_unasked" || *e.Next != "runpr_merge_gate" {
		t.Errorf("end read back = %+v", e)
	}
	if s := as[1].Start; s.Step != "runpr_merge_gate" || s.Command != "runpr" {
		t.Errorf("start read back = %+v", s)
	}
	for name, change := range map[string]func(a *AssignmentStart){
		"command fixpr":       func(a *AssignmentStart) { a.Command = "fixpr" },
		"command of its name": func(a *AssignmentStart) { a.Command = "runpr_merge_gate" },
		"a class":             func(a *AssignmentStart) { a.Class = new("high") },
	} {
		a := validAssignmentStart(testStaffRunID, 1, WorkflowStepRunprMergeGate)
		change(&a)
		if err := heldStaffRecords(t).BeginAssignment(a); !errors.Is(err, errRecord) {
			t.Errorf("start %s: %v, want errRecord", name, err)
		}
	}
}
