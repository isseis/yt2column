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

// acceptedBashStartLines are the tool use of a Bash call run in the
// background and its tool result, with the permission decision of a call
// the settings allow, as a session writes them for a command a human ran.
func acceptedBashStartLines(id string) []string {
	use := `{"type":"assistant","isSidechain":false,"message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_` + id + `","name":"Bash","input":{"command":"sleep 1800","run_in_background":true}}]}}`
	start := strings.Replace(bashStartLine(id), `{"type":"tool_result",`, `{"type":"tool_result","tool_use_id":"toolu_`+id+`",`, 1)
	start = strings.TrimSuffix(start, "}") + `,"permissionDecision":{"decision":"accept","source":"config"}}`
	return []string{use, start}
}

// agentStartLine is the tool result of a subagent started in the
// background.
func agentStartLine(id string) string {
	return `{"type":"user","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","content":"Async agent launched"}]},"toolUseResult":{"isAsync":true,"status":"async_launched","agentId":"` + id + `","description":"review","prompt":"p","outputFile":"/tmp/x","canReadOutputFile":true,"canContinueAgent":true,"resolvedModel":"m"}}`
}

// monitorStartLine is the tool result of a Monitor call.
func monitorStartLine(id string) string {
	return `{"type":"user","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","content":"Monitor started"}]},"toolUseResult":{"taskId":"` + id + `","timeoutMs":600000,"persistent":false}}`
}

// workflowStartLine is the tool result of a workflow started in the
// background, with the task ID w1.
func workflowStartLine() string {
	return `{"type":"user","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","content":"Workflow launched"}]},"toolUseResult":{"status":"async_launched","taskId":"w1","taskType":"local_workflow","runId":"r","workflowName":"w","summary":"s","transcriptDir":"/tmp/x","scriptPath":"/tmp/x/w.js"}}`
}

// taskUpdateLine is the tool result of a task list update, which names a
// task ID but starts no run.
func taskUpdateLine(id string) string {
	return `{"type":"user","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","content":"Updated"}]},"toolUseResult":{"success":true,"taskId":"` + id + `","updatedFields":["status"],"statusChange":{"from":"pending","to":"in_progress"}}}`
}

// notificationText is a task notification's text naming id.
func notificationText(id string) string {
	return `<task-notification>\n<task-id>` + id + `</task-id>\n<status>completed</status>\n</task-notification>`
}

// fullNotificationText is a task notification's text with the tool use ID
// and the output file before its status, and a result after it.
func fullNotificationText(id, result string) string {
	return `<task-notification>\n<task-id>` + id + `</task-id>\n<tool-use-id>toolu_1</tool-use-id>\n<output-file>/tmp/x/` + id + `.output</output-file>\n<status>completed</status>\n<summary>done</summary>\n<result>` + result + `</result>\n</task-notification>`
}

// eventText is a Monitor event's notification text, which has no status.
func eventText(id, event string) string {
	return `<task-notification>\n<task-id>` + id + `</task-id>\n<summary>Monitor event: \"watch\"</summary>\n<event>` + event + `</event>\n</task-notification>`
}

// deliveredTextLine is a task notification of the given text delivered to
// a waiting session.
func deliveredTextLine(text string) string {
	return `{"type":"user","isSidechain":false,"origin":{"kind":"task-notification","producer":"session-task"},"promptSource":"system","message":{"role":"user","content":"` + text + `"}}`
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

// turnEndLine is the system line written when a turn ends.
func turnEndLine() string {
	return `{"type":"system","subtype":"turn_duration","durationMs":1000,"isMeta":false}`
}

// stopLine is TaskStop's tool result.
func stopLine(id string) string {
	return `{"type":"user","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","content":"stopped"}]},"toolUseResult":{"message":"Successfully stopped task: ` + id + `","task_id":"` + id + `","task_type":"local_bash","command":"sleep 1800"}}`
}

// TestReadBackgroundRuns checks which background runs a transcript leaves
// open: each start needs a delivered notification or a stop naming its ID,
// a queued notification not yet delivered does not end a run, a delivered
// notification counts only once a turn's end follows it, and a record of
// another shape makes the transcript unreadable.
func TestReadBackgroundRuns(t *testing.T) {
	head := modeLine("00000000-0000-4000-8000-000000000001")
	cases := []struct {
		name  string
		lines []string
		want  BackgroundRuns
	}{
		{"no background run", []string{commandLine("/fixpr 42"), answerLine("m1", "done")}, BackgroundRunsNone},
		{"a command left", []string{bashStartLine("b1")}, BackgroundRunsLeft},
		{"a command delivered", []string{bashStartLine("b1"), deliveredLine("b1"), answerLine("m1", "done"), turnEndLine()}, BackgroundRunsNone},
		{"a command delivered, its turn not ended", []string{bashStartLine("b1"), deliveredLine("b1")}, BackgroundRunsLeft},
		{"a command delivered, its turn running", []string{bashStartLine("b1"), turnEndLine(), deliveredLine("b1"), answerLine("m1", "done")}, BackgroundRunsLeft},
		{"a subagent delivered mid-turn", []string{agentStartLine("a1"), queuedLine("a1"), turnEndLine()}, BackgroundRunsNone},
		{"a subagent delivered mid-turn, the turn running", []string{agentStartLine("a1"), queuedLine("a1")}, BackgroundRunsLeft},
		{"a system line of another subtype", []string{bashStartLine("b1"), deliveredLine("b1"), `{"type":"system","subtype":"away_summary"}`}, BackgroundRunsLeft},
		{"a system line with a subtype of another type", []string{`{"type":"system","subtype":7}`}, BackgroundRunsUnreadable},
		{"a notification whose result names another task", []string{bashStartLine("b1"), bashStartLine("b9"), deliveredTextLine(fullNotificationText("b1", `see <task-id>b9</task-id>\\n<status>completed</status>`)), turnEndLine()}, BackgroundRunsLeft},
		{"a notification with its tool use ID and output file", []string{bashStartLine("b1"), deliveredTextLine(fullNotificationText("b1", "ok")), turnEndLine()}, BackgroundRunsNone},
		{"a notification with neither a status nor an event", []string{bashStartLine("b1"), deliveredLine("b1</task-id>\\n<result>x")}, BackgroundRunsUnreadable},
		{"a Monitor left", []string{monitorStartLine("m1")}, BackgroundRunsLeft},
		{"a Monitor's event does not end it", []string{monitorStartLine("m1"), deliveredTextLine(eventText("m1", "ready")), answerLine("m2", "done"), turnEndLine()}, BackgroundRunsLeft},
		{"a Monitor's expiry event does not end it", []string{monitorStartLine("m1"), deliveredTextLine(eventText("m1", "[Monitor expired after 10m with no events delivered.]")), turnEndLine()}, BackgroundRunsLeft},
		{"a Monitor's stream ended", []string{monitorStartLine("m1"), deliveredTextLine(eventText("m1", "ready")), deliveredTextLine(fullNotificationText("m1", "")), turnEndLine()}, BackgroundRunsNone},
		{"a Monitor stopped", []string{monitorStartLine("m1"), stopLine("m1")}, BackgroundRunsNone},
		{"a Monitor without persistent", []string{strings.Replace(monitorStartLine("m1"), `,"persistent":false`, "", 1)}, BackgroundRunsUnreadable},
		{"a Monitor with a persistent of another type", []string{strings.Replace(monitorStartLine("m1"), `"persistent":false`, `"persistent":null`, 1)}, BackgroundRunsUnreadable},
		{"a Monitor with an ID of another form", []string{monitorStartLine("M-1")}, BackgroundRunsUnreadable},
		{"a workflow left", []string{workflowStartLine()}, BackgroundRunsLeft},
		{"a workflow delivered", []string{workflowStartLine(), deliveredTextLine(fullNotificationText("w1", "ok")), turnEndLine()}, BackgroundRunsNone},
		{"a workflow of another task type", []string{strings.Replace(workflowStartLine(), "local_workflow", "local_other", 1)}, BackgroundRunsUnreadable},
		{"a workflow of another status", []string{strings.Replace(workflowStartLine(), "async_launched", "completed", 1)}, BackgroundRunsUnreadable},
		{"a task list update starts no run", []string{taskUpdateLine("1")}, BackgroundRunsNone},
		{"a subagent left", []string{agentStartLine("a2"), bashStartLine("b1"), deliveredLine("b1")}, BackgroundRunsLeft},
		{"a command stopped", []string{bashStartLine("b1"), stopLine("b1")}, BackgroundRunsNone},
		{"a subagent stopped", []string{agentStartLine("a1"), stopLine("a1")}, BackgroundRunsNone},
		{"another run stopped", []string{bashStartLine("b1"), stopLine("b2")}, BackgroundRunsLeft},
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
		{"a stop with a null type", []string{bashStartLine("b1"), strings.Replace(stopLine("b1"), `"task_type":"local_bash"`, `"task_type":null`, 1)}, BackgroundRunsUnreadable},
		{"a stop with an empty type", []string{bashStartLine("b1"), strings.Replace(stopLine("b1"), `"task_type":"local_bash"`, `"task_type":""`, 1)}, BackgroundRunsUnreadable},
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
