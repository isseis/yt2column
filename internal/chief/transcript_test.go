//go:build test && unix

package chief

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// TestReadClaudeReport checks the kind and the reason the report entry gives
// for each state of a pane's transcript: a place that cannot be decided, a
// file that cannot be read, is too large, or is outside the accepted shape is
// unreadable; a missing file is no report, and its detail says whether the
// transcript directory is missing too.
func TestReadClaudeReport(t *testing.T) {
	t.Parallel()
	const session = "00000000-0000-4000-8000-000000000001"
	config := t.TempDir()
	env := Env{ClaudeConfigDir: config}
	claude := func(dir string) Agent {
		return Agent{Pane: PaneID{}, Kind: paneinput.AgentClaudeCode, Session: session, Dir: dir}
	}
	// place makes the transcript directory of a working directory and
	// returns the session's transcript path in it.
	place := func(t *testing.T, dir string) string {
		t.Helper()
		path, err := transcriptPath(env, dir, session)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write := func(t *testing.T, dir, content string) {
		t.Helper()
		if err := os.WriteFile(place(t, dir), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	report := joined(transcriptSample(t, "claude-runpr-report.jsonl"))
	// The sampled report padded with blank lines to one byte over the cap:
	// only the cap refuses it, since its shape reads as a report.
	overCap := report + strings.Repeat("\n", sessionTranscriptLimit+1-len(report))
	if got := readSessionReport([]byte(overCap)); got.Kind != SessionReportFound {
		t.Fatalf("the padded report reads as %v without the cap; want a report", got.Kind)
	}

	cases := []struct {
		name   string
		env    Env
		agent  Agent
		setup  func(t *testing.T, dir string)
		kind   SessionReportKind
		reason NotSentReason
	}{
		{"a readable report", env, claude("/work/found"), func(t *testing.T, dir string) { write(t, dir, report) }, SessionReportFound, NotSentUnknown},
		{"a readable transcript without a report", env, claude("/work/absent"), func(t *testing.T, dir string) { write(t, dir, commandLine("/runpr 940")) }, SessionReportAbsent, NotSentNoReport},
		{"no session", env, Agent{Kind: paneinput.AgentClaudeCode, Dir: "/work/a"}, nil, SessionReportUnreadable, NotSentNoTranscript},
		{"a working directory with an unsampled character", env, claude("/work/a_b"), nil, SessionReportUnreadable, NotSentPathUnsupported},
		{"no configuration directory", Env{}, claude("/work/a"), nil, SessionReportUnreadable, NotSentNoTranscript},
		{"content outside the accepted shape", env, claude("/work/broken"), func(t *testing.T, dir string) { write(t, dir, report+"\n{\"type\":") }, SessionReportUnreadable, NotSentNoTranscript},
		{"a file that cannot be opened", env, claude("/work/closed"), func(t *testing.T, dir string) {
			if os.Geteuid() == 0 {
				t.Skip("root opens a file of mode 0")
			}
			write(t, dir, report)
			path := place(t, dir)
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
		}, SessionReportUnreadable, NotSentNoTranscript},
		{"a file one byte over the cap", env, claude("/work/large"), func(t *testing.T, dir string) { write(t, dir, overCap) }, SessionReportUnreadable, NotSentNoTranscript},
		{"a FIFO", env, claude("/work/fifo"), func(t *testing.T, dir string) {
			if err := syscall.Mkfifo(place(t, dir), 0o600); err != nil {
				t.Fatal(err)
			}
		}, SessionReportUnreadable, NotSentNoTranscript},
		// Reading a directory fails anyway; the FIFO row is the one that
		// needs the regular-file check, since a FIFO without a writer reads
		// as empty.
		{"a directory", env, claude("/work/dir"), func(t *testing.T, dir string) {
			if err := os.Mkdir(place(t, dir), 0o700); err != nil {
				t.Fatal(err)
			}
		}, SessionReportUnreadable, NotSentNoTranscript},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.setup != nil {
				c.setup(t, c.agent.Dir)
			}
			got := readClaudeReport(c.env, c.agent)
			if got.Report.Kind != c.kind || got.Reason != c.reason {
				t.Fatalf("readClaudeReport = kind %v, reason %v (%s); want kind %v, reason %v", got.Report.Kind, got.Reason, got.Detail, c.kind, c.reason)
			}
			if (c.kind == SessionReportFound) != (got.Detail == "") {
				t.Errorf("Detail = %q; want one exactly when there is no report", got.Detail)
			}
			if c.kind == SessionReportFound && !strings.HasPrefix(got.Report.Text, runprReportHead) {
				t.Errorf("Text = %q; want the sampled report", got.Report.Text)
			}
		})
	}

	// The same session file, missing with and without its transcript
	// directory: both are no report, and only the detail tells them apart.
	nodir := readClaudeReport(env, claude("/work/nodir"))
	place(t, "/work/nodir")
	nofile := readClaudeReport(env, claude("/work/nodir"))
	for _, got := range []ClaudeReport{nodir, nofile} {
		if got.Report.Kind != SessionReportAbsent || got.Reason != NotSentNoReport || got.Detail == "" || got.Report.LastHuman != (HumanInput{Kind: HumanInputNone}) {
			t.Errorf("a missing session file = %+v; want no report with a detail", got)
		}
	}
	if !strings.HasPrefix(nodir.Detail, nofile.Detail) || len(nodir.Detail) <= len(nofile.Detail) {
		t.Errorf("a missing transcript directory gives the detail %q; want the missing file's %q with more", nodir.Detail, nofile.Detail)
	}
}

// TestReadCompleteTranscript checks the read for display: a transcript that
// ends in a newline, or is empty, is read at once; one that does not is read
// again after each wait of 200 ms, up to three times, and is returned once its line ends; one
// whose line never ends, or whose wait fails, is errPartialLine; and one over
// the cap is errOverCap.
func TestReadCompleteTranscript(t *testing.T) {
	t.Parallel()
	const line = `{"type":"user"}` + "\n"
	const half = `{"type":"us`
	cases := []struct {
		name string
		// first is the file's content at the first read.
		first string
		// endAt is the wait after which the rest of the line is written, 0
		// for never.
		endAt int
		// fail makes the waits fail.
		fail      bool
		limit     int64
		wantWaits int
		wantErr   error
		want      string
	}{
		{name: "a transcript ending in a newline", first: line, limit: 1 << 10, want: line},
		{name: "an empty transcript", first: "", limit: 1 << 10, want: ""},
		{name: "a line that ends after the last wait", first: line + half, endAt: 3, limit: 1 << 10, wantWaits: 3, want: line + line},
		{name: "a line that never ends", first: line + half, limit: 1 << 10, wantWaits: 3, wantErr: errPartialLine},
		{name: "a wait that fails", first: line + half, fail: true, limit: 1 << 10, wantWaits: 1, wantErr: errPartialLine},
		{name: "a transcript over the cap", first: line + line, limit: int64(len(line)), wantErr: errOverCap},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "s.jsonl")
			if err := os.WriteFile(path, []byte(c.first), 0o600); err != nil {
				t.Fatal(err)
			}
			waits := 0
			sleep := func(_ context.Context, d time.Duration) error {
				waits++
				// The plan decided 200 ms; a wait of another length is a change
				// of that decision, not of the constant alone.
				if d != 200*time.Millisecond {
					t.Errorf("wait %d is %v, want 200ms", waits, d)
				}
				if c.fail {
					return context.Canceled
				}
				if waits == c.endAt {
					return os.WriteFile(path, []byte(line+line), 0o600)
				}
				return nil
			}
			got, err := readCompleteTranscript(context.Background(), sleep, path, c.limit)
			if waits != c.wantWaits {
				t.Errorf("waited %d times, want %d", waits, c.wantWaits)
			}
			if c.wantErr != nil {
				if !errors.Is(err, c.wantErr) {
					t.Errorf("error = %v, want %v", err, c.wantErr)
				}
				return
			}
			if err != nil || string(got) != c.want {
				t.Errorf("readCompleteTranscript = %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

// TestReadEffortSwitch reads the /effort records of the two sampled
// transcripts (saved as default, and this session only) and of variants:
// the last record decides, only the five ClaudeEffort values match whole,
// /effort lines carry no human origin, and a broken JSON line makes the
// transcript unreadable.
func TestReadEffortSwitch(t *testing.T) {
	t.Parallel()
	defaultSample := readTestdata(t, "transcript/claude-effort-switch.jsonl")
	sessionSample := readTestdata(t, "transcript/claude-effort-session-only.jsonl")
	defaultLines := strings.Split(strings.TrimSpace(string(defaultSample)), "\n")

	// Neither /effort sample carries a human origin on its command or stdout lines.
	for name, data := range map[string][]byte{"default": defaultSample, "session-only": sessionSample} {
		if got := readLastHumanInput(data); got != (HumanInput{Kind: HumanInputNone}) {
			t.Errorf("%s sample: readLastHumanInput = %+v; want HumanInputNone", name, got)
		}
	}

	lineOf := func(content string) string {
		return `{"type":"user","message":{"role":"user","content":"` + content + `"}}` + "\n"
	}
	cases := []struct {
		name string
		text string
		want EffortSwitch
	}{
		{"default sample (medium then high)", string(defaultSample), EffortSwitch{Kind: SwitchFound, Effort: paneinput.ClaudeEffortHigh}},
		{"session-only sample (high)", string(sessionSample), EffortSwitch{Kind: SwitchFound, Effort: paneinput.ClaudeEffortHigh}},
		{"up to first switch (medium)", strings.Join(defaultLines[:3], "\n"), EffortSwitch{Kind: SwitchFound, Effort: paneinput.ClaudeEffortMedium}},
		{"before any stdout line", strings.Join(defaultLines[:2], "\n"), EffortSwitch{Kind: SwitchNone}},
		{"low", lineOf("<local-command-stdout>Set effort level to low (saved as your default for new sessions): Quick answers</local-command-stdout>"), EffortSwitch{Kind: SwitchFound, Effort: paneinput.ClaudeEffortLow}},
		{"xhigh", lineOf("<local-command-stdout>Set effort level to xhigh (this session only): Deep analysis</local-command-stdout>"), EffortSwitch{Kind: SwitchFound, Effort: paneinput.ClaudeEffortXHigh}},
		{"max", lineOf("<local-command-stdout>Set effort level to max (saved as your default for new sessions): Maximum effort</local-command-stdout>"), EffortSwitch{Kind: SwitchFound, Effort: paneinput.ClaudeEffortMax}},
		{"unknown effort level", lineOf("<local-command-stdout>Set effort level to ultra (this session only): Unknown level</local-command-stdout>"), EffortSwitch{Kind: SwitchFound, Effort: paneinput.ClaudeEffortUnknown}},
		{"wrong case effort level", lineOf("<local-command-stdout>Set effort level to High (this session only): Wrong case</local-command-stdout>"), EffortSwitch{Kind: SwitchFound, Effort: paneinput.ClaudeEffortUnknown}},
		{"unrecognized persistence note", lineOf("<local-command-stdout>Set effort level to high (for this project): Other note</local-command-stdout>"), EffortSwitch{Kind: SwitchNone}},
		{"missing description", lineOf("<local-command-stdout>Set effort level to high (this session only)</local-command-stdout>"), EffortSwitch{Kind: SwitchNone}},
		{"broken JSON line", string(defaultSample) + "{\"type\":", EffortSwitch{Kind: SwitchUnreadable}},
		{"empty transcript", "", EffortSwitch{Kind: SwitchNone}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := readEffortSwitch([]byte(c.text)); got != c.want {
				t.Errorf("readEffortSwitch = %+v; want %+v", got, c.want)
			}
		})
	}
}

// TestAnswerIsHumanInput checks that staff's answer reader accepts only the
// sampled safe forms (declared AskUserQuestion option with empty annotations,
// non-AskUserQuestion config or user_temporary permission accept, and plain
// rejection without text) and counts non-option/free-text answers, annotated
// answers, rejections with text, and unverifiable shapes as human input
// without changing chief's own readLastHumanInput.
func TestAnswerIsHumanInput(t *testing.T) {
	t.Parallel()
	fixtureCases := []struct {
		file      string
		wantHuman bool
	}{
		{"claude-answer-select.jsonl", false},
		{"claude-answer-relayed.jsonl", false},
		{"claude-answer-non-option.jsonl", true},
		{"claude-answer-annotated.jsonl", true},
		{"claude-answer-permission-accept.jsonl", false},
		{"claude-tool-config-accept.jsonl", false},
		{"claude-answer-reject-plain-bash.jsonl", false},
		{"claude-answer-reject-plain-question.jsonl", false},
		{"claude-answer-reject-text-bash.jsonl", true},
		{"claude-answer-reject-text-question.jsonl", true},
	}
	cmdPrefix := commandLine("/runplan 0093") + "\n"
	for _, c := range fixtureCases {
		t.Run("fixture/"+c.file, func(t *testing.T) {
			data := readTestdata(t, "transcript/"+c.file)
			if got := readLastHumanInput(data); got != (HumanInput{Kind: HumanInputNone}) {
				t.Errorf("readLastHumanInput = %+v; want HumanInputNone", got)
			}
			alone := readStaffRunningCommand(data)
			wantAlone := LaterInputNoTaskEmpty
			if c.wantHuman {
				wantAlone = LaterInputNoTaskInput
			}
			if alone.input != wantAlone {
				t.Errorf("alone readStaffRunningCommand.input = %v; want %v", alone.input, wantAlone)
			}
			afterCmd := readStaffRunningCommand([]byte(cmdPrefix + string(data)))
			wantAfter := LaterInputNone
			if c.wantHuman {
				wantAfter = LaterInputAfter
			}
			if afterCmd.input != wantAfter {
				t.Errorf("after command readStaffRunningCommand.input = %v; want %v", afterCmd.input, wantAfter)
			}
		})
	}

	const (
		askToolUse      = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_q1","name":"AskUserQuestion","input":{"questions":[{"question":"Proceed?","header":"Confirm","multiSelect":false,"options":[{"label":"Yes","description":"Continue"},{"label":"No","description":"Stop"}]}]}}]}}`
		multiAskToolUse = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_q2","name":"AskUserQuestion","input":{"questions":[{"question":"Proceed?","options":[{"label":"Yes"},{"label":"No"}]},{"question":"Mode?","options":[{"label":"Fast"},{"label":"Full"}]}]}}]}}`
		bashToolUse     = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_b1","name":"Bash","input":{"command":"go test ./..."}}]}}`
		plainReject     = `The user doesn't want to proceed with this tool use. The tool use was rejected (eg. if it was a file edit, the new_string was NOT written to the file). STOP what you are doing and wait for the user to tell you how to proceed.`
	)
	synthCases := []struct {
		name      string
		lines     []string
		wantInput LaterInput
		wantWhy   RunningUnknown
	}{
		{
			name: "AskUserQuestion matching declared option",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputNone,
		},
		{
			name: "AskUserQuestion custom free-text answer",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Please wait first"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion with questions member matching declared option",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"questions":[],"answers":{"Proceed?":"Yes"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputNone,
		},
		{
			name: "AskUserQuestion toolUseResult with unsampled member",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes"},"annotations":{},"otherText":"please wait"},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion toolUseResult with duplicate questions member",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"questions":[],"questions":[],"answers":{"Proceed?":"Yes"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion missing annotations field",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes"}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion extra unanswered question key in answers",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes","Extra?":"Yes"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion missing tool_use declaration",
			lines: []string{
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_missing","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion duplicate tool_use_id fails closed",
			lines: []string{
				askToolUse,
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion duplicate question text in tool_use fails closed",
			lines: []string{
				`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_q1","name":"AskUserQuestion","input":{"questions":[{"question":"Proceed?","options":[{"label":"Yes"}]},{"question":"Proceed?","options":[{"label":"No"}]}]}}]}}`,
				// "No" is the last duplicate's option, so only the duplicate
				// check makes this answer human input.
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"No"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion accept with is_error true fails closed",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","is_error":true,"content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion missing tool_result content fails closed",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1"}]},"toolUseResult":{"answers":{"Proceed?":"Yes"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion accept with config source fails closed",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"config"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "Bash config-allowed tool call including non-zero exit error",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","is_error":true,"content":"Exit code 1"}]},"toolUseResult":"Error: Exit code 1","permissionDecision":{"decision":"accept","source":"config"}}`,
			},
			wantInput: LaterInputNone,
		},
		{
			name: "AskUserQuestion multi-question all declared options match",
			lines: []string{
				multiAskToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q2","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes","Mode?":"Full"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputNone,
		},
		{
			name: "AskUserQuestion multi-question missing one answer key fails closed",
			lines: []string{
				multiAskToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q2","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion non-string answer value fails closed",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":123},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion non-object annotations fails closed",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes"},"annotations":[]},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion empty questions array in tool_use fails closed",
			lines: []string{
				`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_q1","name":"AskUserQuestion","input":{"questions":[]}}]}}`,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "AskUserQuestion missing input in tool_use fails closed",
			lines: []string{
				`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_q1","name":"AskUserQuestion"}]}}`,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "userFeedback on an accept line fails closed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","content":"ok"}]},"userFeedback":"note","permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "holdsPersonsWords false on accept line is allowed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","content":"ok"}]},"holdsPersonsWords":false,"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputNone,
		},
		{
			name: "holdsPersonsWords wrong type fails closed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","content":"ok"}]},"holdsPersonsWords":"false","permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "answer metadata without tool_result block fails closed",
			lines: []string{
				`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"something"}]},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "Bash config reject fails closed (unsampled shape)",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","is_error":true,"content":"Denied by classifier"}]},"toolDenialKind":"automode-blocked","permissionDecision":{"decision":"reject","source":"config"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "fixpr after task command counts as later input on condition side",
			lines: []string{
				commandLine("/fixpr 42"),
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "plain rejection with modified content text fails closed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","is_error":true,"content":"` + plainReject + ` Extra note"}]},"toolUseResult":"User rejected tool use","toolDenialKind":"user-rejected"}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "plain rejection with is_error false fails closed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","is_error":false,"content":"` + plainReject + `"}]},"toolUseResult":"User rejected tool use","toolDenialKind":"user-rejected"}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "plain rejection with holdsPersonsWords true fails closed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","is_error":true,"content":"` + plainReject + `"}]},"toolUseResult":"User rejected tool use","toolDenialKind":"user-rejected","holdsPersonsWords":true}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "tool_result without permissionDecision or toolDenialKind fails closed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","is_error":true,"content":"<tool_use_error>No such tool</tool_use_error>"}]},"toolUseResult":"Error: No such tool"}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "plain rejection with another toolDenialKind fails closed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","is_error":true,"content":"` + plainReject + `"}]},"toolUseResult":"User rejected tool use","toolDenialKind":"other"}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "plain rejection with another toolUseResult fails closed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","is_error":true,"content":"` + plainReject + `"}]},"toolUseResult":"User rejected tool use: wait for me","toolDenialKind":"user-rejected"}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "accept with toolDenialKind fails closed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","content":"ok"}]},"permissionDecision":{"decision":"accept","source":"config"},"toolDenialKind":"user-rejected"}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "multiple tool_result blocks on one line fail closed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","content":"ok"},{"type":"tool_result","tool_use_id":"toolu_b1","content":"ok"}]},"permissionDecision":{"decision":"accept","source":"config"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "non-object content element alongside tool_result fails closed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":["extra",{"type":"tool_result","tool_use_id":"toolu_b1","content":"ok"}]},"permissionDecision":{"decision":"accept","source":"config"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "unknown permissionDecision decision fails closed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","content":"ok"}]},"permissionDecision":{"decision":"defer","source":"user_temporary"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "unknown permissionDecision source fails closed",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","content":"ok"}]},"permissionDecision":{"decision":"accept","source":"other"}}`,
			},
			wantInput: LaterInputAfter,
		},
		{
			name: "duplicate top-level member makes transcript unreadable",
			lines: []string{
				bashToolUse,
				`{"type":"user","permissionDecision":{"decision":"accept","source":"config"},"permissionDecision":{"decision":"accept","source":"config"},"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","content":"ok"}]}}`,
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate tool_result tool_use_id before later task command stays unreadable",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","tool_use_id":"toolu_b2","content":"ok"}]},"permissionDecision":{"decision":"accept","source":"config"}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate tool_use_id in the tool_result of a two-block line stays unreadable",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"x"},{"type":"tool_result","tool_use_id":"toolu_b1","tool_use_id":"toolu_b2","content":"ok"}]},"permissionDecision":{"decision":"accept","source":"config"}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate tool_use_id in a single non-tool_result block with answer fields stays unreadable",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"text","tool_use_id":"toolu_b1","tool_use_id":"toolu_b2","content":"ok"}]},"permissionDecision":{"decision":"accept","source":"config"}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate content in an assistant message stays unreadable",
			lines: []string{
				`{"type":"assistant","message":{"role":"assistant","content":[],"content":[]}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate permissionDecision member before later task command stays unreadable",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","content":"ok"}]},"permissionDecision":{"decision":"accept","decision":"reject","source":"config"}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate permissionDecision member with userFeedback before later task command stays unreadable",
			lines: []string{
				bashToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","content":"ok"}]},"userFeedback":"note","permissionDecision":{"decision":"accept","decision":"reject","source":"config"}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate toolUseResult member before later task command stays unreadable",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes"},"answers":{"Proceed?":"No"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate consumed question key in answers before later task command stays unreadable",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Extra?":"x","Proceed?":"Yes","Proceed?":"No"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate consumed question key in answers with userFeedback before later task command stays unreadable",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"userFeedback":"note","toolUseResult":{"answers":{"Proceed?":"Yes","Proceed?":"No"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate toolUseResult member with userFeedback before later task command stays unreadable",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"userFeedback":"note","toolUseResult":{"answers":{"Proceed?":"Yes"},"answers":{"Proceed?":"No"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate consumed question key in answers with holdsPersonsWords true before later task command stays unreadable",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"holdsPersonsWords":true,"toolUseResult":{"answers":{"Proceed?":"Yes","Proceed?":"No"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate consumed question key in answers with non-empty annotations before later task command stays unreadable",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes","Proceed?":"No"},"annotations":{"Proceed?":{"notes":"hi"}}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate toolUseResult annotations member with userFeedback before later task command stays unreadable",
			lines: []string{
				askToolUse,
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"userFeedback":"note","toolUseResult":{"answers":{"Proceed?":"Yes"},"annotations":{},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate AskUserQuestion input questions member before later task command stays unreadable",
			lines: []string{
				`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_q1","name":"AskUserQuestion","input":{"questions":[],"questions":[{"question":"Proceed?","options":[{"label":"Yes"}]}]}}]}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate AskUserQuestion question member before later task command stays unreadable",
			lines: []string{
				`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_q1","name":"AskUserQuestion","input":{"questions":[{"question":"A","question":"B","options":[{"label":"Yes"}]}]}}]}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
		{
			name: "duplicate AskUserQuestion option label member before later task command stays unreadable",
			lines: []string{
				`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_q1","name":"AskUserQuestion","input":{"questions":[{"question":"Proceed?","options":[{"label":"Yes","label":"No"}]}]}}]}}`,
				commandLine("/runplan 0094"),
			},
			wantInput: LaterInputUnreadable,
			wantWhy:   RunningUnknownUnreadable,
		},
	}
	for _, c := range synthCases {
		t.Run("synthetic/"+c.name, func(t *testing.T) {
			transcript := cmdPrefix + strings.Join(c.lines, "\n") + "\n"
			got := readStaffRunningCommand([]byte(transcript))
			if got.input != c.wantInput || got.why != c.wantWhy {
				t.Errorf("readStaffRunningCommand = %+v; want input=%v why=%v", got, c.wantInput, c.wantWhy)
			}
		})
	}
	t.Run("partial trailing line", func(t *testing.T) {
		got := readStaffRunningCommand([]byte(cmdPrefix + bashToolUse))
		if got.input != LaterInputUnreadable || got.why != RunningUnknownPartialLine {
			t.Errorf("partial line = %+v; want LaterInputUnreadable/RunningUnknownPartialLine", got)
		}
	})
}

// TestHumanOriginLines verifies matchStaffSessionInputs across its three
// outcomes: a session holding only staff's sent command (with built-in
// /clear, /model, /effort, non-human origins, and safe answers allowed),
// a session with any other human input or human-input answer, and an
// unreadable transcript or invalid expected command.
func TestHumanOriginLines(t *testing.T) {
	t.Parallel()
	clearModel := string(readTestdata(t, "transcript/claude-clear-model.jsonl"))
	effortSwitch := string(readTestdata(t, "transcript/claude-effort-switch.jsonl"))
	effortSessionOnly := string(readTestdata(t, "transcript/claude-effort-session-only.jsonl"))
	selectAnswer := string(readTestdata(t, "transcript/claude-answer-select.jsonl"))
	nonOptionAnswer := string(readTestdata(t, "transcript/claude-answer-non-option.jsonl"))
	annotatedAnswer := string(readTestdata(t, "transcript/claude-answer-annotated.jsonl"))
	permAccept := string(readTestdata(t, "transcript/claude-answer-permission-accept.jsonl"))
	configAccept := string(readTestdata(t, "transcript/claude-tool-config-accept.jsonl"))
	plainRejectBash := string(readTestdata(t, "transcript/claude-answer-reject-plain-bash.jsonl"))
	plainRejectQuestion := string(readTestdata(t, "transcript/claude-answer-reject-plain-question.jsonl"))
	queuedLines := strings.Split(strings.TrimSpace(string(readTestdata(t, "transcript/claude-queued-input.jsonl"))), "\n")
	autoCont := `{"type":"user","isMeta":true,"origin":{"kind":"auto-continuation"},"message":{"role":"user","content":"Continue."}}` + "\n"
	harnessInterrupt := `{"type":"user","rowSource":"harness","message":{"role":"user","content":[{"type":"text","text":"[Request interrupted by user for tool use]"}]}}` + "\n"

	runprStaffCmd := commandLine("/runpr 42 --staff") + "\n"
	fixprCmd := commandLine("/fixpr 42") + "\n"

	cases := []struct {
		name     string
		text     string
		sentKind paneinput.CommandKind
		sentArg  string
		want     StaffSessionInputKind
	}{
		{
			name:     "clear, model, effort, and /runpr <PR> --staff only",
			text:     clearModel + effortSwitch + runprStaffCmd,
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputOnlyStaff,
		},
		{
			name:     "session-only effort and /fixpr <PR> only",
			text:     clearModel + effortSessionOnly + fixprCmd,
			sentKind: paneinput.CommandFixpr,
			sentArg:  "42",
			want:     StaffSessionInputOnlyStaff,
		},
		{
			name:     "sent command with safe answers, config-allowed tool, non-human origins, and harness interrupt",
			text:     clearModel + effortSwitch + runprStaffCmd + configAccept + selectAnswer + permAccept + plainRejectBash + harnessInterrupt + plainRejectQuestion + queuedLines[0] + "\n" + queuedLines[1] + "\n" + autoCont,
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputOnlyStaff,
		},
		{
			name:     "empty transcript has no matching command",
			text:     "",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputOther,
		},
		{
			name:     "built-ins only with no human command",
			text:     clearModel + effortSwitch,
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputOther,
		},
		{
			name:     "extra human typed message after sent command",
			text:     clearModel + runprStaffCmd + typedLine("stop and check") + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputOther,
		},
		{
			name:     "queued human message while running",
			text:     clearModel + runprStaffCmd + queuedLines[2] + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputOther,
		},
		{
			name:     "same command typed twice",
			text:     clearModel + runprStaffCmd + runprStaffCmd,
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputOther,
		},
		{
			name:     "missing --staff flag does not match",
			text:     clearModel + commandLine("/runpr 42") + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputOther,
		},
		{
			name:     "different PR number does not match",
			text:     clearModel + commandLine("/runpr 43 --staff") + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputOther,
		},
		{
			name:     "different command kind does not match",
			text:     clearModel + fixprCmd,
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputOther,
		},
		{
			name:     "human-input answer after sent command",
			text:     clearModel + runprStaffCmd + nonOptionAnswer,
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputOther,
		},
		{
			name:     "human typed message before sent command",
			text:     clearModel + typedLine("earlier note") + "\n" + runprStaffCmd,
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputOther,
		},
		{
			name:     "human-input answer before sent command",
			text:     clearModel + annotatedAnswer + runprStaffCmd,
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputOther,
		},
		{
			name:     "partial trailing line is unreadable",
			text:     clearModel + strings.TrimSuffix(runprStaffCmd, "\n"),
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputUnreadable,
		},
		{
			name:     "broken JSON line is unreadable",
			text:     clearModel + runprStaffCmd + `{"type":` + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputUnreadable,
		},
		{
			name:     "unsampled origin kind is unreadable",
			text:     clearModel + runprStaffCmd + `{"type":"user","origin":{"kind":"scheduled"},"message":{"role":"user","content":"ping"}}` + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputUnreadable,
		},
		{
			name:     "null origin is unreadable",
			text:     clearModel + runprStaffCmd + `{"type":"user","origin":null,"message":{"role":"user","content":"ping"}}` + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputUnreadable,
		},
		{
			name:     "invalid sentKind is unreadable",
			text:     clearModel + runprStaffCmd,
			sentKind: paneinput.CommandUnknown,
			sentArg:  "42 --staff",
			want:     StaffSessionInputUnreadable,
		},
		{
			name:     "duplicate consumed member in assistant tool_use is unreadable",
			text:     clearModel + runprStaffCmd + `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_1","id":"toolu_2","name":"Bash"}]}}` + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputUnreadable,
		},
		{
			name:     "duplicate content member in user message is unreadable",
			text:     clearModel + runprStaffCmd + `{"type":"user","message":{"role":"user","content":"a","content":"b"}}` + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputUnreadable,
		},
		{
			name:     "duplicate content member in human-origin user message is unreadable",
			text:     clearModel + runprStaffCmd + `{"type":"user","origin":{"kind":"human"},"message":{"role":"user","content":"a","content":"b"}}` + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputUnreadable,
		},
		{
			name:     "duplicate tool_use_id in tool_result block is unreadable",
			text:     clearModel + runprStaffCmd + `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_b1","name":"Bash","input":{"command":"true"}}]}}` + "\n" + `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","tool_use_id":"toolu_b2","content":"ok"}]},"permissionDecision":{"decision":"accept","source":"config"}}` + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputUnreadable,
		},
		{
			name:     "duplicate decision in permissionDecision is unreadable",
			text:     clearModel + runprStaffCmd + `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_b1","name":"Bash","input":{"command":"true"}}]}}` + "\n" + `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_b1","content":"ok"}]},"permissionDecision":{"decision":"accept","decision":"reject","source":"config"}}` + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputUnreadable,
		},
		{
			name:     "duplicate answers key in toolUseResult is unreadable",
			text:     clearModel + runprStaffCmd + `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_q1","name":"AskUserQuestion","input":{"questions":[{"question":"Proceed?","options":[{"label":"Yes"}]}]}}]}}` + "\n" + `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"toolUseResult":{"answers":{"Proceed?":"Yes","Proceed?":"No"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}` + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputUnreadable,
		},
		{
			name:     "duplicate answers key in toolUseResult with userFeedback is unreadable",
			text:     clearModel + runprStaffCmd + `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_q1","name":"AskUserQuestion","input":{"questions":[{"question":"Proceed?","options":[{"label":"Yes"}]}]}}]}}` + "\n" + `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_q1","content":"ok"}]},"userFeedback":"note","toolUseResult":{"answers":{"Proceed?":"Yes","Proceed?":"No"},"annotations":{}},"permissionDecision":{"decision":"accept","source":"user_temporary"}}` + "\n",
			sentKind: paneinput.CommandRunpr,
			sentArg:  "42 --staff",
			want:     StaffSessionInputUnreadable,
		},
		{
			name:     "invalid sentArg is unreadable",
			text:     clearModel + runprStaffCmd,
			sentKind: paneinput.CommandRunpr,
			sentArg:  "042 --staff",
			want:     StaffSessionInputUnreadable,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := matchStaffSessionInputs([]byte(c.text), c.sentKind, c.sentArg); got != c.want {
				t.Errorf("matchStaffSessionInputs = %v; want %v", got, c.want)
			}
		})
	}
}
