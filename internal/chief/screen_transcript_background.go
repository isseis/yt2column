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

// notificationTaskID is the one task ID element of a task notification's
// text, which Claude Code writes.
var notificationTaskID = regexp.MustCompile(`<task-id>([^<]*)</task-id>`)

// taskNotificationOrigin is the origin kind of a task notification, on the
// user line Claude Code writes when it delivers one to a waiting session
// and on the attachment it writes when it delivers one mid-turn.
const taskNotificationOrigin = "task-notification"

// asyncLaunched is the status of the tool result of a subagent started in
// the background.
const asyncLaunched = "async_launched"

// readBackgroundRuns reads whether the session started a background run
// that has not ended. Contract: a run's start is only the tool result
// Claude Code writes for a background command (its "backgroundTaskId") or
// for a subagent started in the background ("isAsync", "agentId", and the
// status async_launched); its end is only a delivered task notification
// naming its ID, on a user line or a queued_command attachment whose origin
// kind is task-notification; its stop is only TaskStop's tool result naming
// its ID. A notification only queued and not yet delivered is not an end.
// A line that is not one JSON object, or a record of one of these kinds of
// another shape, makes the whole transcript BackgroundRunsUnreadable; the
// agent's own text is never read.
func readBackgroundRuns(transcript []byte) BackgroundRuns {
	started := map[string]struct{}{}
	settled := map[string]struct{}{}
	for line := range bytes.SplitSeq(transcript, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		object, err := strictjson.ParseObject(line)
		if err != nil {
			return BackgroundRunsUnreadable
		}
		if !backgroundRecordOf(object, started, settled) {
			return BackgroundRunsUnreadable
		}
	}
	for id := range started {
		if _, ok := settled[id]; !ok {
			return BackgroundRunsLeft
		}
	}
	return BackgroundRunsNone
}

// backgroundRecordOf adds the start, end, or stop one line records to
// started and settled, and reports whether the line could be read.
func backgroundRecordOf(object strictjson.Object, started, settled map[string]struct{}) bool {
	members, err := object.Collect("type", "origin", "message", "attachment", "toolUseResult")
	if err != nil {
		return false
	}
	kind, err := strictjson.RequiredString(members, "type")
	if err != nil {
		return false
	}
	switch kind {
	case transcriptTypeUser:
		if result, ok := members["toolUseResult"]; ok {
			if !toolResultRecord(result, started, settled) {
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
		return notificationEnd(message, "content", settled)
	case transcriptTypeAttachment:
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
		return notificationEnd(value, "prompt", settled)
	}
	return true
}

// toolResultRecord reads a user line's tool result: a background command's
// or a background subagent's start, or TaskStop's stop. Any other result,
// an object of another kind or a string or a list, records nothing.
func toolResultRecord(value strictjson.Value, started, settled map[string]struct{}) bool {
	result, err := value.AsObject()
	if err != nil {
		return true
	}
	fields, err := result.Collect("backgroundTaskId", "isAsync", "agentId", "status", "task_id", "task_type")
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
		if _, typed := fields["task_type"]; err != nil || !typed || !backgroundTaskID.MatchString(id) {
			return false
		}
		settled[id] = struct{}{}
	}
	return true
}

// notificationEnd reads the text member key of a task notification's
// object and records the one task ID it names as ended.
func notificationEnd(value strictjson.Value, key string, settled map[string]struct{}) bool {
	text, err := objectString(value, key)
	if err != nil {
		return false
	}
	ids := notificationTaskID.FindAllStringSubmatch(text, -1)
	if len(ids) != 1 || !backgroundTaskID.MatchString(ids[0][1]) {
		return false
	}
	settled[ids[0][1]] = struct{}{}
	return true
}
