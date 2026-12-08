//go:build test

package chief

import (
	"strings"
	"testing"
)

// The lines below copy the shapes of the records Claude Code writes for a
// background run, read from a real session's transcript; the IDs and texts
// are made up.

// bashStartLine is the tool result of a Bash call run in the background.
func bashStartLine(id string) string {
	return `{"type":"user","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","content":"Command running in background"}]},"toolUseResult":{"stdout":"","stderr":"","interrupted":false,"isImage":false,"noOutputExpected":false,"backgroundTaskId":"` + id + `","backgroundOutputPath":"/tmp/x/tasks/` + id + `.output"}}`
}

// agentStartLine is the tool result of a subagent started in the
// background.
func agentStartLine(id string) string {
	return `{"type":"user","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","content":"Async agent launched"}]},"toolUseResult":{"isAsync":true,"status":"async_launched","agentId":"` + id + `","description":"review","prompt":"p","outputFile":"/tmp/x","canReadOutputFile":true,"canContinueAgent":true,"resolvedModel":"m"}}`
}

// notificationText is a task notification's text naming id.
func notificationText(id string) string {
	return `<task-notification>\n<task-id>` + id + `</task-id>\n<status>completed</status>\n</task-notification>`
}

// deliveredLine is a task notification delivered to a waiting session.
func deliveredLine(id string) string {
	return `{"type":"user","isSidechain":false,"origin":{"kind":"task-notification","producer":"session-task"},"promptSource":"system","message":{"role":"user","content":"` + notificationText(id) + `"}}`
}

// queuedLine is a task notification delivered while the agent worked.
func queuedLine(id string) string {
	return `{"type":"attachment","isSidechain":false,"attachment":{"type":"queued_command","commandMode":"task-notification","origin":{"kind":"task-notification","producer":"session-task"},"prompt":"` + notificationText(id) + `"}}`
}

// enqueuedLine is the queue operation written when a notification is
// queued, before it is delivered.
func enqueuedLine(id string) string {
	return `{"type":"queue-operation","operation":"enqueue","content":"` + notificationText(id) + `"}`
}

// stopLine is TaskStop's tool result.
func stopLine(id string) string {
	return `{"type":"user","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","content":"stopped"}]},"toolUseResult":{"message":"Successfully stopped task: ` + id + `","task_id":"` + id + `","task_type":"local_bash","command":"sleep 1800"}}`
}

// TestReadBackgroundRuns checks which background runs a transcript leaves
// open: each start needs a delivered notification or a stop naming its ID,
// a queued notification not yet delivered does not end a run, and a record
// of another shape makes the transcript unreadable.
func TestReadBackgroundRuns(t *testing.T) {
	head := modeLine("00000000-0000-4000-8000-000000000001")
	cases := []struct {
		name  string
		lines []string
		want  BackgroundRuns
	}{
		{"no background run", []string{commandLine("/fixpr 42"), answerLine("m1", "done")}, BackgroundRunsNone},
		{"a command left", []string{bashStartLine("b1")}, BackgroundRunsLeft},
		{"a command delivered", []string{bashStartLine("b1"), deliveredLine("b1")}, BackgroundRunsNone},
		{"a subagent delivered mid-turn", []string{agentStartLine("a1"), queuedLine("a1")}, BackgroundRunsNone},
		{"a subagent left", []string{agentStartLine("a2"), bashStartLine("b1"), deliveredLine("b1")}, BackgroundRunsLeft},
		{"a command stopped", []string{bashStartLine("b1"), stopLine("b1")}, BackgroundRunsNone},
		{"another run's notification", []string{bashStartLine("b1"), deliveredLine("b2")}, BackgroundRunsLeft},
		{"only queued", []string{bashStartLine("b1"), enqueuedLine("b1")}, BackgroundRunsLeft},
		{"a line that is not JSON", []string{bashStartLine("b1"), deliveredLine("b1"), `{"type":`}, BackgroundRunsUnreadable},
		{"a start without a string ID", []string{strings.Replace(bashStartLine("b1"), `"b1"`, `7`, 1)}, BackgroundRunsUnreadable},
		{"a start with an ID of another form", []string{bashStartLine("B-1")}, BackgroundRunsUnreadable},
		{"a notification naming two runs", []string{bashStartLine("b1"), deliveredLine("b1</task-id><task-id>b2")}, BackgroundRunsUnreadable},
		{"a notification naming none", []string{bashStartLine("b1"), strings.Replace(deliveredLine("b1"), "task-id", "task", 2)}, BackgroundRunsUnreadable},
		{"a subagent started in the foreground", []string{strings.Replace(agentStartLine("a1"), `"isAsync":true`, `"isAsync":false`, 1)}, BackgroundRunsNone},
		{"a background subagent of another status", []string{strings.Replace(agentStartLine("a1"), "async_launched", "completed", 1)}, BackgroundRunsUnreadable},
		{"a stop without its type", []string{bashStartLine("b1"), strings.Replace(stopLine("b1"), `,"task_type":"local_bash"`, "", 1)}, BackgroundRunsUnreadable},
		{"a notification origin without a kind", []string{bashStartLine("b1"), strings.Replace(deliveredLine("b1"), `"kind":"task-notification",`, "", 1)}, BackgroundRunsUnreadable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text := strings.Join(append([]string{head}, tc.lines...), "\n") + "\n"
			if got := readBackgroundRuns([]byte(text)); got != tc.want {
				t.Errorf("readBackgroundRuns = %v, want %v", got, tc.want)
			}
		})
	}
}
