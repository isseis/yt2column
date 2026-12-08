package chief

import (
	"bytes"
	"regexp"

	"github.com/isseis/yt2column/internal/strictjson"
)

// BackgroundRuns is what a Claude Code transcript, or an OpenCode prompt
// screen, says about the background runs the session started. The zero
// value is BackgroundRunsUnreadable.
type BackgroundRuns int

const (
	// BackgroundRunsUnreadable is a transcript with a line outside the
	// accepted shape, or a screen of another form: whether a run is left
	// cannot be told.
	BackgroundRunsUnreadable BackgroundRuns = iota
	// BackgroundRunsNone is a transcript in which every background run the
	// session started has its end notification or a stop.
	BackgroundRunsNone
	// BackgroundRunsLeft is a transcript in which some background run has
	// neither.
	BackgroundRunsLeft
)

// backgroundTaskID is the form of the ID Claude Code gives a background
// command or an asynchronous subagent, as the samples show it.
var backgroundTaskID = regexp.MustCompile(`^[a-z0-9]{1,64}$`)

// notificationHead is the head of a task notification's text, which
// Claude Code writes: the notification's opening tag, the task ID element,
// and then either the run's end (the optional tool use ID and output file
// elements and the status element) or a Monitor's event (the summary
// element right after the task ID, with no status). The first group is the
// task ID; the second is set for an event, which does not end the run.
// Only the head is read, so a subagent's result or a watched command's
// output that the notification carries further on is never taken for its
// ID or its end.
var notificationHead = regexp.MustCompile(`\A<task-notification>\n<task-id>([^<\n]*)</task-id>\n(?:(?:<tool-use-id>[^<\n]*</tool-use-id>\n)?(?:<output-file>[^<\n]*</output-file>\n)?<status>[^<\n]+</status>\n|(<summary>))`)

// taskNotificationOrigin is the origin kind of a task notification, on the
// user line Claude Code writes when it delivers one to a waiting session
// and on the attachment it writes when it delivers one mid-turn.
const taskNotificationOrigin = "task-notification"

// transcriptTypeSystem and turnDuration are the type and subtype of the
// line Claude Code writes when a turn ends, after the turn's last
// assistant line.
const (
	transcriptTypeSystem = "system"
	turnDuration         = "turn_duration"
)

// asyncLaunched is the status of the tool result of a subagent or a
// workflow started in the background.
const asyncLaunched = "async_launched"

// localWorkflow is the task type of the tool result of a workflow started
// in the background.
const localWorkflow = "local_workflow"

// readBackgroundRuns reads whether the session started a background run
// that has not ended. Contract: a run's start is only the tool result
// Claude Code writes for a background command (its "backgroundTaskId"), for
// a subagent started in the background ("isAsync", "agentId", and the
// status async_launched), for a Monitor ("taskId" with "timeoutMs" and
// "persistent"), or for a workflow started in the background ("taskId"
// with the task type local_workflow and the status async_launched); its end
// is only a delivered task notification naming its ID with a status
// element, on a user line or a queued_command attachment whose origin kind
// is task-notification; its stop is only TaskStop's tool result naming its
// ID. A Monitor's event, a delivered notification with no status, starts a
// turn but does not end the run; a Monitor that expired tells so only in
// its event's text, which is the watched command's output and is not read,
// so it stays a run left until it is stopped. A notification only queued
// and not yet delivered is not an end.
// A delivered notification starts the turn that takes it in, so the run
// counts as left until a turn's end (a system line of subtype
// turn_duration) follows the last delivered notification: the agent may
// still wait for input, as Herdr last saw it, while that turn starts.
// A line that is not one JSON object, or a record of one of these kinds of
// another shape, makes the whole transcript BackgroundRunsUnreadable; the
// agent's own text is never read.
func readBackgroundRuns(transcript []byte) BackgroundRuns {
	runs := backgroundReading{started: map[string]struct{}{}, settled: map[string]struct{}{}}
	for line := range bytes.SplitSeq(transcript, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		object, err := strictjson.ParseObject(line)
		if err != nil {
			return BackgroundRunsUnreadable
		}
		if !runs.record(object) {
			return BackgroundRunsUnreadable
		}
	}
	if runs.turnOpen {
		return BackgroundRunsLeft
	}
	for id := range runs.started {
		if _, ok := runs.settled[id]; !ok {
			return BackgroundRunsLeft
		}
	}
	return BackgroundRunsNone
}

// backgroundReading is what readBackgroundRuns has read so far: the runs
// started, the runs ended or stopped, and whether a notification was
// delivered with no turn's end after it.
type backgroundReading struct {
	started, settled map[string]struct{}
	turnOpen         bool
}

// record adds the start, end, stop, or turn's end one line records, and
// reports whether the line could be read.
func (r *backgroundReading) record(object strictjson.Object) bool {
	members, err := object.Collect("type", "subtype", "origin", "message", "attachment", "toolUseResult")
	if err != nil {
		return false
	}
	kind, err := strictjson.RequiredString(members, "type")
	if err != nil {
		return false
	}
	switch kind {
	case transcriptTypeSystem:
		return r.system(members)
	case transcriptTypeUser:
		return r.user(members)
	case transcriptTypeAttachment:
		return r.attachment(members)
	}
	return true
}

// system reads a system line: one of subtype turn_duration ends the turn
// a delivered notification started.
func (r *backgroundReading) system(members map[string]strictjson.Value) bool {
	if _, ok := members["subtype"]; !ok {
		return true
	}
	subtype, err := strictjson.RequiredString(members, "subtype")
	if err != nil {
		return false
	}
	if subtype == turnDuration {
		r.turnOpen = false
	}
	return true
}

// user reads a user line: a tool result's start or stop, and a
// notification delivered to a waiting session.
func (r *backgroundReading) user(members map[string]strictjson.Value) bool {
	if result, ok := members["toolUseResult"]; ok {
		if !toolResultRecord(result, r.started, r.settled) {
			return false
		}
	}
	origin, ok := members["origin"]
	if !ok {
		return true
	}
	if kind, err := objectString(origin, "kind"); err != nil || kind != taskNotificationOrigin {
		return err == nil
	}
	message, err := strictjson.Required(members, "message")
	if err != nil {
		return false
	}
	r.turnOpen = true
	return notificationEnd(message, "content", r.settled)
}

// attachment reads an attachment line: a notification delivered while the
// agent worked.
func (r *backgroundReading) attachment(members map[string]strictjson.Value) bool {
	value, ok := members["attachment"]
	if !ok {
		return false
	}
	attachment, err := value.AsObject()
	if err != nil {
		return false
	}
	fields, err := attachment.Collect("type", "origin")
	if err != nil {
		return false
	}
	if kind, err := strictjson.RequiredString(fields, "type"); err != nil || kind != queuedCommand {
		return err == nil
	}
	origin, ok := fields["origin"]
	if !ok {
		return false
	}
	if kind, err := objectString(origin, "kind"); err != nil || kind != taskNotificationOrigin {
		return err == nil
	}
	r.turnOpen = true
	return notificationEnd(value, "prompt", r.settled)
}

// toolResultRecord reads a user line's tool result: a background command's,
// a background subagent's, a Monitor's, or a background workflow's start,
// or TaskStop's stop. Any other result, an object of another kind (a task
// list update's "taskId" included) or a string or a list, records nothing.
func toolResultRecord(value strictjson.Value, started, settled map[string]struct{}) bool {
	result, err := value.AsObject()
	if err != nil {
		return true
	}
	fields, err := result.Collect("backgroundTaskId", "isAsync", "agentId", "status", "task_id", "task_type", "taskId", "timeoutMs", "persistent", "taskType")
	if err != nil {
		return false
	}
	if _, ok := fields["backgroundTaskId"]; ok {
		id, err := strictjson.RequiredString(fields, "backgroundTaskId")
		if err != nil || !backgroundTaskID.MatchString(id) {
			return false
		}
		started[id] = struct{}{}
		return true
	}
	if value, ok := fields["isAsync"]; ok {
		async, err := value.AsBool()
		if err != nil {
			return false
		}
		if !async {
			return true
		}
		id, err := strictjson.RequiredString(fields, "agentId")
		status, statusErr := strictjson.RequiredString(fields, "status")
		if err != nil || statusErr != nil || status != asyncLaunched || !backgroundTaskID.MatchString(id) {
			return false
		}
		started[id] = struct{}{}
		return true
	}
	if _, ok := fields["task_id"]; ok {
		id, err := strictjson.RequiredString(fields, "task_id")
		taskType, typeErr := strictjson.RequiredString(fields, "task_type")
		if err != nil || typeErr != nil || taskType == "" || !backgroundTaskID.MatchString(id) {
			return false
		}
		settled[id] = struct{}{}
		return true
	}
	return taskStartRecord(fields, started)
}

// taskStartRecord reads the start of a Monitor (a "timeoutMs" member with a
// boolean "persistent") or of a background workflow (a "taskType" member,
// which must be local_workflow with the status async_launched), named by
// "taskId". A result with a "taskId" and neither member, such as a task
// list update, records nothing.
func taskStartRecord(fields map[string]strictjson.Value, started map[string]struct{}) bool {
	_, monitor := fields["timeoutMs"]
	_, workflow := fields["taskType"]
	switch {
	case monitor && workflow:
		return false
	case monitor:
		persistent, ok := fields["persistent"]
		if !ok {
			return false
		}
		if _, err := persistent.AsBool(); err != nil {
			return false
		}
	case workflow:
		taskType, err := strictjson.RequiredString(fields, "taskType")
		status, statusErr := strictjson.RequiredString(fields, "status")
		if err != nil || statusErr != nil || taskType != localWorkflow || status != asyncLaunched {
			return false
		}
	default:
		return true
	}
	id, err := strictjson.RequiredString(fields, "taskId")
	if err != nil || !backgroundTaskID.MatchString(id) {
		return false
	}
	started[id] = struct{}{}
	return true
}

// notificationEnd reads the text member key of a task notification's
// object and records the task ID its head names as ended, unless the head
// is a Monitor's event.
func notificationEnd(value strictjson.Value, key string, settled map[string]struct{}) bool {
	text, err := objectString(value, key)
	if err != nil {
		return false
	}
	head := notificationHead.FindStringSubmatch(text)
	if head == nil || !backgroundTaskID.MatchString(head[1]) {
		return false
	}
	if head[2] == "" {
		settled[head[1]] = struct{}{}
	}
	return true
}
