//go:build test

package chief

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/privatefile"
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

	t.Run("unsafe file mode and symlink", func(t *testing.T) {
		fixUmask(t)
		recs := newTestWorkspaceRecords(t)
		p := writeStaffFile(t, recs, staffActiveFile, validStaffActiveJSON("w1:p9", 4321))
		if err := os.Chmod(p, 0o644); err != nil {
			t.Fatal(err)
		}
		if state, _, err := recs.StaffActive(); err == nil || state != StaffActiveUnreadable {
			t.Errorf("mode 0644 StaffActive() = %d, %v; want error", state, err)
		}

		target := filepath.Join(t.TempDir(), "real.json")
		if err := os.WriteFile(target, validStaffPaneJSON("w1:p9", 4321), privatefile.Mode); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(recs.dir, staffPaneFile)
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, err := recs.StaffPane(); err == nil {
			t.Error("symlink StaffPane() succeeded, want error")
		}
	})

	t.Run("malformed staff-active payloads", func(t *testing.T) {
		valid := string(validStaffActiveJSON("w1:p9", 4321))
		cases := map[string][]byte{
			"unknown field":      []byte(strings.TrimSuffix(valid, "}") + `,"extra":1}`),
			"duplicate field":    []byte(strings.TrimSuffix(valid, "}") + `,"pr":42}`),
			"invalid utf8":       append([]byte(strings.TrimSuffix(valid, "}")+`,"run":"`), 0xff, '"', '}'),
			"unpaired surrogate": []byte(strings.Replace(valid, testStaffRunID, `\uD800`, 1)),
			"trailing data":      []byte(valid + " {}"),
			"unsupported ver":    []byte(strings.Replace(valid, `"version":1`, `"version":2`, 1)),
			"bad run id":         []byte(strings.Replace(valid, testStaffRunID, "not-hex", 1)),
			"unknown workflow":   []byte(strings.Replace(valid, `"runpr"`, `"other"`, 1)),
			"zero pr":            []byte(strings.Replace(valid, `"pr":42`, `"pr":0`, 1)),
			"ten digit pr":       []byte(strings.Replace(valid, `"pr":42`, `"pr":1234567890`, 1)),
			"bad pane":           []byte(strings.Replace(valid, `"w1:p9"`, `"bad"`, 1)),
			"zero pgid":          []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":0`, 1)),
			"negative pgid":      []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":-1`, 1)),
			"float pgid":         []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":4321.5`, 1)),
			"dot zero pgid":      []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":4321.0`, 1)),
			"overflow pgid":      []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":9223372036854775808`, 1)),
			"bad blob":           []byte(strings.Replace(valid, testBlobRunpr, "short", 1)),
			"extra start_def":    []byte(strings.Replace(valid, testBlobSet+`"}`, testBlobSet+`","x":"`+testBlobSet+`"}`, 1)),
			"bad timestamp":      []byte(strings.Replace(valid, "2026-12-04T10:00:00Z", "not-a-time", 1)),
			"zero timestamp":     []byte(strings.Replace(valid, "2026-12-04T10:00:00Z", "0001-01-01T00:00:00Z", 1)),
			"missing field":      []byte(`{"version":1,"run":"` + testStaffRunID + `"}`),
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
			"unknown field":      []byte(strings.TrimSuffix(valid, "}") + `,"extra":true}`),
			"duplicate field":    []byte(strings.TrimSuffix(valid, "}") + `,"pgid":4321}`),
			"invalid utf8":       append([]byte(`{"version":1,"pane":"w1:p9","pgid":4321,"written_at":"`), 0xff, '"', '}'),
			"unpaired surrogate": []byte(strings.Replace(valid, `"w1:p9"`, `"\uD800"`, 1)),
			"trailing data":      []byte(valid + " 123"),
			"unsupported ver":    []byte(strings.Replace(valid, `"version":1`, `"version":99`, 1)),
			"bad pane":           []byte(strings.Replace(valid, `"w1:p9"`, `"not-a-pane"`, 1)),
			"zero pgid":          []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":0`, 1)),
			"negative pgid":      []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":-5`, 1)),
			"float pgid":         []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":1.5`, 1)),
			"overflow pgid":      []byte(strings.Replace(valid, `"pgid":4321`, `"pgid":9223372036854775808`, 1)),
			"bad timestamp":      []byte(strings.Replace(valid, "2026-12-04T10:00:00Z", "yesterday", 1)),
			"zero timestamp":     []byte(strings.Replace(valid, "2026-12-04T10:00:00Z", "0001-01-01T00:00:00Z", 1)),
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

// TestStaffActiveState checks missing, present, unreadable, and zero-value
// StaffActiveState behavior.
func TestStaffActiveState(t *testing.T) {
	t.Parallel()
	var zero StaffActiveState
	if zero != StaffActiveUnreadable {
		t.Fatalf("zero StaffActiveState = %d, want StaffActiveUnreadable", zero)
	}
	recs := newTestWorkspaceRecords(t)
	if state, rec, err := recs.StaffActive(); err != nil || state != StaffActiveNone || rec != nil {
		t.Fatalf("missing StaffActive() = %d, %+v, %v; want StaffActiveNone", state, rec, err)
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
