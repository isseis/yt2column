package chief

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/strictjson"
)

// SwitchKind is what a Claude Code transcript says about /model. The zero
// value is SwitchUnreadable: a line of the transcript could not be read, so
// whether the model switched cannot be told.
type SwitchKind int

const (
	// SwitchUnreadable is a transcript with a line that is not a JSON object.
	SwitchUnreadable SwitchKind = iota
	// SwitchNone is a transcript with no record of /model.
	SwitchNone
	// SwitchFound is a transcript whose last /model record names a model.
	SwitchFound
)

// ModelSwitch is the last /model record of a transcript. Model is the
// routing model the record's model name holds as a word, ClaudeModelUnknown
// when it holds neither or both.
type ModelSwitch struct {
	Kind  SwitchKind
	Model paneinput.ClaudeModel
}

// modelSwitchRecord matches the message content Claude Code 2.1.322 wrote
// for /model, as the sample shows it; the group is the model's display name,
// such as "Opus 5.5".
var modelSwitchRecord = regexp.MustCompile("^<local-command-stdout>Set model to `([^`\n]+)` and saved as your default for new sessions</local-command-stdout>$")

// readModelSwitch reads the last /model record of a transcript, one JSON
// object per line. Contract: a line that is not one JSON object makes the
// whole transcript SwitchUnreadable (a line being written reads so, and the
// caller reads again); only a "user" line whose message content is the
// sampled record is a switch, and its model is decided only by a word of the
// display name equal to a routing model, never by a part of a word.
func readModelSwitch(transcript []byte) ModelSwitch {
	result := ModelSwitch{Kind: SwitchNone}
	for line := range bytes.SplitSeq(transcript, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		object, err := strictjson.ParseObject(line)
		if err != nil {
			return ModelSwitch{}
		}
		name, ok := switchedModelName(object)
		if !ok {
			continue
		}
		result = ModelSwitch{Kind: SwitchFound, Model: routingModelOf(name)}
	}
	return result
}

// switchedModelName returns the display name of a /model record line.
func switchedModelName(object strictjson.Object) (string, bool) {
	content, ok := userMessageContent(object)
	if !ok {
		return "", false
	}
	m := modelSwitchRecord.FindStringSubmatch(content)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// EffortSwitch is the last /effort record of a transcript. Effort is the
// routing effort equal as a whole to the record's value, ClaudeEffortUnknown
// when the value is none of the five Claude Code accepts.
type EffortSwitch struct {
	Kind   SwitchKind
	Effort paneinput.ClaudeEffort
}

// effortSwitchRecord matches the message content Claude Code 2.1.333/2.1.337
// wrote for /effort, as the samples show it: the effort value, one of the
// two sampled persistence notes, and a colon-separated description.
var effortSwitchRecord = regexp.MustCompile(`^<local-command-stdout>Set effort level to ([^\s\n]+) \((saved as your default for new sessions|this session only)\): [^\n]+</local-command-stdout>$`)

// readEffortSwitch reads the last /effort record of a transcript, one JSON
// object per line. Contract: a line that is not one JSON object makes the
// whole transcript SwitchUnreadable; only a "user" line whose message
// content matches one of the two sampled persistence forms is a switch, and
// its effort is accepted only when the value equals one of the five
// ClaudeEffort values as a whole.
func readEffortSwitch(transcript []byte) EffortSwitch {
	result := EffortSwitch{Kind: SwitchNone}
	for line := range bytes.SplitSeq(transcript, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		object, err := strictjson.ParseObject(line)
		if err != nil {
			return EffortSwitch{}
		}
		raw, ok := switchedEffortValue(object)
		if !ok {
			continue
		}
		eff, _ := paneinput.ParseClaudeEffort(raw)
		result = EffortSwitch{Kind: SwitchFound, Effort: eff}
	}
	return result
}

// switchedEffortValue returns the raw effort value of a /effort record line.
func switchedEffortValue(object strictjson.Object) (string, bool) {
	content, ok := userMessageContent(object)
	if !ok {
		return "", false
	}
	m := effortSwitchRecord.FindStringSubmatch(content)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// transcriptPosition returns the byte position of the end of session's
// transcript once its last line ends in a newline: every record before it was
// written before the input that follows. A transcript that does not exist yet
// has position 0. A last line still being written is awaited with
// readCompleteTranscript, and one that still does not end in a newline fails
// with errPartialLine so a pre-existing partial line is never included in the
// range read after the input.
func transcriptPosition(ctx context.Context, sleep func(context.Context, time.Duration) error, env Env, dir, session string) (int64, error) {
	path, err := transcriptPath(env, dir, session)
	if err != nil {
		return 0, err
	}
	data, err := readCompleteTranscript(ctx, sleep, path, transcriptLimit)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return int64(len(data)), nil
}

// transcriptTypeUser is the JSON "type" value of a user line in a Claude Code
// transcript.
const transcriptTypeUser = "user"

// transcriptTypeAttachment is the type of a transcript line Claude Code
// writes for an attachment, such as a message delivered mid-turn.
const transcriptTypeAttachment = "attachment"

// userMessageContent returns the string message.content of a "user" line.
func userMessageContent(object strictjson.Object) (string, bool) {
	members, err := object.Collect("type", "message")
	if err != nil {
		return "", false
	}
	if kind, err := strictjson.RequiredString(members, "type"); err != nil || kind != transcriptTypeUser {
		return "", false
	}
	messageValue, err := strictjson.Required(members, "message")
	if err != nil {
		return "", false
	}
	message, err := messageValue.AsObject()
	if err != nil {
		return "", false
	}
	fields, err := message.Collect("content")
	if err != nil {
		return "", false
	}
	content, err := strictjson.RequiredString(fields, "content")
	if err != nil {
		return "", false
	}
	return content, true
}

// routingModelOf returns the routing model a display name holds as exactly
// one of its words, compared without case.
func routingModelOf(name string) paneinput.ClaudeModel {
	found := paneinput.ClaudeModelUnknown
	for word := range strings.FieldsSeq(name) {
		m, err := paneinput.ParseClaudeModel(strings.ToLower(word))
		if err != nil {
			continue
		}
		if found != paneinput.ClaudeModelUnknown && found != m {
			return paneinput.ClaudeModelUnknown
		}
		found = m
	}
	return found
}

// HumanInputKind is what the last human input of a Claude Code session was.
// The zero value is HumanInputUnreadable: a line of the transcript could not
// be read, so the last human input cannot be told.
type HumanInputKind int

const (
	// HumanInputUnreadable is a transcript with a line that is not a JSON
	// object.
	HumanInputUnreadable HumanInputKind = iota
	// HumanInputNone is a session the human typed nothing into.
	HumanInputNone
	// HumanInputCommand is a custom command, such as /mkarch 0088.
	HumanInputCommand
	// HumanInputOther is any other human input: free text, or a line of
	// another shape.
	HumanInputOther
)

// HumanInput is the last line of a session the human typed. Name and Args are
// set for HumanInputCommand: the command's name without its slash, and its
// arguments.
type HumanInput struct {
	Kind HumanInputKind
	Name string
	Args string
}

// customCommandRecord matches the message content Claude Code 2.1.325 wrote
// for a custom command the human typed, as the sample shows it: its name
// twice and its arguments.
var customCommandRecord = regexp.MustCompile(`^<command-message>([a-z0-9-]+)</command-message>\n<command-name>/([a-z0-9-]+)</command-name>\n<command-args>([^<\n]*)</command-args>$`)

// humanOrigin is the origin kind Claude Code declares on a line the human
// typed; a peer's message, a task notification, and the continuation Claude
// Code adds when a usage limit resets declare the others the samples show. A
// line of another kind is not read more widely: it makes the transcript
// unreadable.
const humanOrigin = "human"

// otherOrigins are the sampled origin kinds of lines the human did not type:
// a peer's message, a task notification, and the line Claude Code writes to
// resume the work once a usage limit has reset.
var otherOrigins = []string{"peer", "task-notification", "auto-continuation"}

// queuedCommand is the attachment type of a message delivered while the
// agent works: the human's text typed mid-turn, a peer's message, or a task
// notification, told apart by the attachment's own origin.
const queuedCommand = "queued_command"

// readLastHumanInput reads the last line of a transcript the human typed.
// Contract: a line is the human's only when Claude Code declares it so (a
// "user" line whose origin kind is "human", or a queued-command attachment
// whose own origin kind is "human", the text typed while the agent worked),
// never by its text; a line that
// is not one JSON object, that repeats a member read here, or whose origin is
// of no sampled kind makes the whole transcript HumanInputUnreadable, so a
// line that might be the human's is never skipped; the last human line is a
// command only in the sampled form with its two names equal, and any other
// human line is HumanInputOther.
func readLastHumanInput(transcript []byte) HumanInput {
	result := HumanInput{Kind: HumanInputNone}
	if !scanHumanInputs(transcript, func(in HumanInput) { result = in }) {
		return HumanInput{}
	}
	return result
}

// scanHumanInputs calls visit with each line of the transcript the human
// typed, in order, by the rule readLastHumanInput states, and reports
// whether every line could be read; a caller must not use what it visited
// when it reports false.
func scanHumanInputs(transcript []byte, visit func(HumanInput)) bool {
	for line := range bytes.SplitSeq(transcript, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		object, err := strictjson.ParseObject(line)
		if err != nil {
			return false
		}
		in, human, ok := humanInputOf(object)
		if !ok {
			return false
		}
		if human {
			visit(in)
		}
	}
	return true
}

// humanOriginOf reads an origin object: human is true for the human's kind;
// ok is false for an origin of no sampled kind.
func humanOriginOf(v strictjson.Value) (human, ok bool) {
	origin, err := objectString(v, "kind")
	switch {
	case err != nil:
		return false, false
	case origin == humanOrigin:
		return true, true
	case slices.Contains(otherOrigins, origin):
		return false, true
	default:
		return false, false
	}
}

// queuedInput reads an attachment line: a queued command is the human's
// when its own origin says so, and the human's text typed while the agent
// worked is never a command of the sampled form, so it is HumanInputOther; a
// queued command without an origin of a sampled kind cannot be told.
// Attachments of other types are not the human's.
func queuedInput(members map[string]strictjson.Value) (HumanInput, bool, bool) {
	value, ok := members["attachment"]
	if !ok {
		return HumanInput{}, false, false
	}
	attachment, err := value.AsObject()
	if err != nil {
		return HumanInput{}, false, false
	}
	fields, err := attachment.Collect("type", "origin")
	if err != nil {
		return HumanInput{}, false, false
	}
	if kind, err := strictjson.RequiredString(fields, "type"); err != nil || kind != queuedCommand {
		return HumanInput{}, false, err == nil
	}
	originValue, ok := fields["origin"]
	if !ok {
		return HumanInput{}, false, false
	}
	human, ok := humanOriginOf(originValue)
	if !ok || !human {
		return HumanInput{}, false, ok
	}
	return HumanInput{Kind: HumanInputOther}, true, true
}

// humanInputOf returns the human input of a line and whether the line is
// the human's; ok is false for a line that cannot be told to be or not to
// be the human's.
func humanInputOf(object strictjson.Object) (in HumanInput, human, ok bool) {
	members, err := object.Collect("type", "origin", "message", "attachment")
	if err != nil {
		return HumanInput{}, false, false
	}
	kind, err := strictjson.RequiredString(members, "type")
	if err != nil {
		return HumanInput{}, false, false
	}
	if kind == transcriptTypeAttachment {
		return queuedInput(members)
	}
	originValue, hasOrigin := members["origin"]
	if kind != transcriptTypeUser || !hasOrigin {
		return HumanInput{}, false, true
	}
	return humanUserInput(originValue, members, false)
}

// humanUserInput reads a "user" line whose "origin" member is present. When
// strictMessage is true (staff's reader), a repeated "content" member inside
// message makes the line unreadable (ok = false) instead of HumanInputOther.
func humanUserInput(originValue strictjson.Value, members map[string]strictjson.Value, strictMessage bool) (in HumanInput, human, ok bool) {
	if human, ok := humanOriginOf(originValue); !ok || !human {
		return HumanInput{}, false, ok
	}
	other := HumanInput{Kind: HumanInputOther}
	messageValue, err := strictjson.Required(members, "message")
	if err != nil {
		return other, true, true
	}
	message, err := messageValue.AsObject()
	if err != nil {
		return other, true, true
	}
	fields, err := message.Collect("content")
	if err != nil {
		if strictMessage {
			return HumanInput{}, false, false
		}
		return other, true, true
	}
	content, err := strictjson.RequiredString(fields, "content")
	if err != nil {
		return other, true, true
	}
	m := customCommandRecord.FindStringSubmatch(content)
	if m == nil || m[1] != m[2] {
		return other, true, true
	}
	return HumanInput{Kind: HumanInputCommand, Name: m[2], Args: m[3]}, true, true
}

// LaterInput is whether the human typed anything after the last task
// command of a Claude Code session. The zero value is LaterInputUnreadable.
type LaterInput int

const (
	// LaterInputUnreadable is a transcript that cannot be read, or that ends
	// inside a line.
	LaterInputUnreadable LaterInput = iota
	// LaterInputNoTranscript is a session whose transcript file does not
	// exist yet.
	LaterInputNoTranscript
	// LaterInputNone is no human input after the last task command.
	LaterInputNone
	// LaterInputAfter is a human input after the last task command.
	LaterInputAfter
	// LaterInputNoTaskEmpty is a session with no task command and no human
	// input at all.
	LaterInputNoTaskEmpty
	// LaterInputNoTaskInput is a session with no task command but some human
	// input.
	LaterInputNoTaskInput
)

// runningSide is one reading of a session's transcript: the last command of
// the side's kind set, whether the human typed anything after it, and why no
// command is decided.
type runningSide struct {
	cmd     RunningCommand
	dropped bool
	input   LaterInput
	why     RunningUnknown
}

// sideScan accumulates one runningSide over the human inputs of a transcript.
type sideScan struct {
	cmd     RunningCommand
	dropped bool
	found   bool
	later   bool
}

// command records a command of the side's kind set; later input restarts.
func (s *sideScan) command(c RunningCommand, d bool) {
	s.cmd, s.dropped, s.later, s.found = c, d, false, true
}

// other records a human input that is not a command of the side's kind set.
func (s *sideScan) other() { s.later = s.found }

// side builds the side's reading once the scan is complete; seen says
// whether the human typed anything at all.
func (s sideScan) side(seen bool) runningSide {
	switch {
	case !s.found && seen:
		return runningSide{input: LaterInputNoTaskInput, why: RunningUnknownNotTaskCommand}
	case !s.found:
		return runningSide{input: LaterInputNoTaskEmpty, why: RunningUnknownNotTaskCommand}
	case s.later:
		return runningSide{cmd: s.cmd, dropped: s.dropped, input: LaterInputAfter}
	}
	return runningSide{cmd: s.cmd, dropped: s.dropped, input: LaterInputNone}
}

// readRunningCommand reads, in one scan of a Claude Code session's
// transcript, the command the human last typed for display (shown) and the
// task command the conditions of the automatic /mergemain send and the
// manual /mergemain's conversation-loss warning read (condition), each with whether the human typed anything after it.
// Contract: a transcript that does not end at a line's end is
// RunningUnknownPartialLine and LaterInputUnreadable on both sides, never
// read without its last line; the human inputs are the ones
// readLastHumanInput reads, so a transcript it cannot read is
// RunningUnknownUnreadable and LaterInputUnreadable on both; shown reads the
// last command whose name is one of the seven commands' (the six task
// commands and /fixpr); condition reads the last of the six only
// (paneinput.CommandKind.IsConditionTaskCommand), and a /fixpr after it is a
// human input typed after it, never a task command; input says whether the
// human typed anything after the command, whose text is never read; a
// session with no command of the side's set is
// RunningUnknownNotTaskCommand, with input telling a session with no human
// input at all from one with some; the argument is kept only when it
// validates for the kind, and dropped reports one that did not.
func readRunningCommand(transcript []byte) (shown, condition runningSide) {
	if len(transcript) > 0 && transcript[len(transcript)-1] != '\n' {
		side := runningSide{input: LaterInputUnreadable, why: RunningUnknownPartialLine}
		return side, side
	}
	var display, cond sideScan
	seen := false
	readable := scanHumanInputs(transcript, func(in HumanInput) {
		seen = true
		c, d, ok := taskCommandOf(in)
		if !ok {
			display.other()
			cond.other()
			return
		}
		display.command(c, d)
		if c.Kind().IsConditionTaskCommand() {
			cond.command(c, d)
		} else {
			cond.other()
		}
	})
	if !readable {
		side := runningSide{input: LaterInputUnreadable, why: RunningUnknownUnreadable}
		return side, side
	}
	return display.side(seen), cond.side(seen)
}

// taskCommandOf returns the running command of a human input that is one of
// the seven commands read for display; ok is false for any other input.
func taskCommandOf(in HumanInput) (cmd RunningCommand, dropped, ok bool) {
	if in.Kind != HumanInputCommand {
		return RunningCommand{}, false, false
	}
	kind, err := paneinput.ParseCommandKind(in.Name)
	if err != nil {
		return RunningCommand{}, false, false
	}
	cmd, dropped, err = newRunningCommand(kind, in.Args)
	if err != nil {
		return RunningCommand{}, false, false
	}
	return cmd, dropped, true
}

// Sampled field values Claude Code writes on question and permission tool
// results (versions 2.1.334-2.1.337, backed by testdata/transcript/).
const (
	askUserQuestionTool           = "AskUserQuestion"
	blockTypeToolResult           = "tool_result"
	plainRejectToolUseResult      = "User rejected tool use"
	plainRejectContent            = "The user doesn't want to proceed with this tool use. The tool use was rejected (eg. if it was a file edit, the new_string was NOT written to the file). STOP what you are doing and wait for the user to tell you how to proceed."
	toolDenialUserRejected        = "user-rejected"
	permissionDecisionAccept      = "accept"
	permissionSourceConfig        = "config"
	permissionSourceUserTemporary = "user_temporary"
)

// StaffSessionInputKind is what a Claude Code session transcript holds when
// checked against the command staff recorded sending to that session. The
// zero value is StaffSessionInputUnreadable: a line of the transcript could
// not be read, or the expected command did not validate, so whether the
// session holds only staff's command cannot be told.
type StaffSessionInputKind int

const (
	// StaffSessionInputUnreadable is a transcript that ends inside a line,
	// has invalid JSON, repeats a top-level/message/content-block consumed
	// member, has an unsampled origin, or is checked against an invalid
	// expected command.
	StaffSessionInputUnreadable StaffSessionInputKind = iota
	// StaffSessionInputOnlyStaff is a session whose human-origin lines and
	// human-input answers consist solely of the one command staff sent.
	StaffSessionInputOnlyStaff
	// StaffSessionInputOther is a readable session that holds no matching
	// command, another human-origin input, or a human-input answer (non-option
	// or free-text answer, annotated answer, rejection with text, or an
	// unverifiable nested tool-result structure).
	StaffSessionInputOther
)

// declaredToolUse is a tool_use block recorded from an earlier assistant line.
// valid is false when the same tool_use_id appeared twice or an
// AskUserQuestion input did not match the sampled questions/options shape.
type declaredToolUse struct {
	name      string
	questions map[string][]string
	valid     bool
}

// matchStaffSessionInputs checks a Claude Code session transcript whose
// session ID matched the last assignment record for the pane against the
// command staff sent. Contract: a partial trailing line, invalid JSON, a
// repeated consumed JSON member, an unsampled
// origin, or an invalid sentKind/sentArg is StaffSessionInputUnreadable; the
// session is StaffSessionInputOnlyStaff only when its scanned human inputs
// (human-origin lines and human-input answers) consist of exactly one
// HumanInputCommand equal as a whole to sentKind and the canonical sentArg;
// built-in /clear, /model, and /effort lines carry no origin and are ignored;
// any other human-origin input or human-input answer (non-option or free-text
// answer, annotated answer, rejection with text, or an unverifiable nested
// tool-result structure) is StaffSessionInputOther.
func matchStaffSessionInputs(transcript []byte, sentKind paneinput.CommandKind, sentArg string) StaffSessionInputKind {
	if len(transcript) > 0 && transcript[len(transcript)-1] != '\n' {
		return StaffSessionInputUnreadable
	}
	canonicalArg, ok := validRunningArg(sentKind, sentArg)
	if !ok {
		return StaffSessionInputUnreadable
	}
	wantName := sentKind.Name()
	count := 0
	matched := false
	readable := scanStaffHumanInputs(transcript, func(in HumanInput) {
		count++
		if count == 1 && in.Kind == HumanInputCommand && in.Name == wantName && in.Args == canonicalArg {
			matched = true
			return
		}
		matched = false
	})
	if !readable {
		return StaffSessionInputUnreadable
	}
	if count == 1 && matched {
		return StaffSessionInputOnlyStaff
	}
	return StaffSessionInputOther
}

// readStaffRunningCommand reads the condition side of a Claude Code session's
// transcript for staff when the session does not match an assignment record.
// Contract: identical to readRunningCommand's condition side, except that
// question and permission answers carrying human text, annotations, or an
// unverifiable shape are also counted as human input after the last task
// command.
func readStaffRunningCommand(transcript []byte) runningSide {
	if len(transcript) > 0 && transcript[len(transcript)-1] != '\n' {
		return runningSide{input: LaterInputUnreadable, why: RunningUnknownPartialLine}
	}
	var cond sideScan
	seen := false
	readable := scanStaffHumanInputs(transcript, func(in HumanInput) {
		seen = true
		c, d, ok := taskCommandOf(in)
		if !ok || !c.Kind().IsConditionTaskCommand() {
			cond.other()
			return
		}
		cond.command(c, d)
	})
	if !readable {
		return runningSide{input: LaterInputUnreadable, why: RunningUnknownUnreadable}
	}
	return cond.side(seen)
}

// scanStaffHumanInputs scans transcript in order, calling visit with each
// human-origin input (by humanInputOf's rules) and each user tool_result or
// answer line that counts as human input (as HumanInputOther). It reports
// whether every line could be read.
func scanStaffHumanInputs(transcript []byte, visit func(HumanInput)) bool {
	toolUses := make(map[string]declaredToolUse)
	for line := range bytes.SplitSeq(transcript, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		object, err := strictjson.ParseObject(line)
		if err != nil {
			return false
		}
		in, human, ok := staffLineInput(object, toolUses)
		if !ok {
			return false
		}
		if human {
			visit(in)
		}
	}
	return true
}

// staffLineInput updates toolUses from an assistant line or classifies a user
// or attachment line for staff human-input detection.
func staffLineInput(object strictjson.Object, toolUses map[string]declaredToolUse) (in HumanInput, human, ok bool) {
	members, err := object.Collect(
		"type", "origin", "message", "attachment",
		"permissionDecision", "toolUseResult", "toolDenialKind", "userFeedback", "holdsPersonsWords",
	)
	if err != nil {
		return HumanInput{}, false, false
	}
	kind, err := strictjson.RequiredString(members, "type")
	if err != nil {
		return HumanInput{}, false, false
	}
	switch kind {
	case "assistant":
		if !recordToolUses(members, toolUses) {
			return HumanInput{}, false, false
		}
		return HumanInput{}, false, true
	case transcriptTypeAttachment:
		return queuedInput(members)
	case transcriptTypeUser:
		if originValue, hasOrigin := members["origin"]; hasOrigin {
			return humanUserInput(originValue, members, true)
		}
		isAnswer, humanAnswer, ok := classifyUserAnswer(members, toolUses)
		if !ok {
			return HumanInput{}, false, false
		}
		if isAnswer && humanAnswer {
			return HumanInput{Kind: HumanInputOther}, true, true
		}
		return HumanInput{}, false, true
	default:
		return HumanInput{}, false, true
	}
}

// recordToolUses records every tool_use block in an assistant message so later
// tool_result lines can be verified against the declared tool name and, for
// AskUserQuestion, the declared option labels. It returns false when a
// consumed JSON object repeats a member.
func recordToolUses(members map[string]strictjson.Value, toolUses map[string]declaredToolUse) bool {
	messageVal, ok := members["message"]
	if !ok {
		return true
	}
	message, err := messageVal.AsObject()
	if err != nil {
		return true
	}
	fields, err := message.Collect("content")
	if err != nil {
		return false
	}
	contentVal, ok := fields["content"]
	if !ok {
		return true
	}
	blocks, err := contentVal.AsArray()
	if err != nil {
		return true
	}
	for _, blockVal := range blocks {
		block, err := blockVal.AsObject()
		if err != nil {
			continue
		}
		bf, err := block.Collect("type", "id", "name", "input")
		if err != nil {
			return false
		}
		btype, err := strictjson.RequiredString(bf, "type")
		if err != nil || btype != "tool_use" {
			continue
		}
		id, err := strictjson.RequiredString(bf, "id")
		if err != nil {
			continue
		}
		if _, dup := toolUses[id]; dup {
			toolUses[id] = declaredToolUse{valid: false}
			continue
		}
		name, err := strictjson.RequiredString(bf, "name")
		if err != nil {
			toolUses[id] = declaredToolUse{valid: false}
			continue
		}
		if name == askUserQuestionTool {
			questions, valid, ok := parseAskUserQuestionInput(bf["input"])
			if !ok {
				return false
			}
			toolUses[id] = declaredToolUse{name: name, questions: questions, valid: valid}
			continue
		}
		toolUses[id] = declaredToolUse{name: name, valid: true}
	}
	return true
}

// parseAskUserQuestionInput extracts the map from each declared question text
// to its declared option labels. Duplicate question keys, empty questions, or
// missing option labels return valid=false, ok=true; a repeated consumed JSON
// member returns ok=false so the transcript is treated as unreadable.
func parseAskUserQuestionInput(v strictjson.Value) (questions map[string][]string, valid, ok bool) {
	inputObj, err := v.AsObject()
	if err != nil {
		return nil, false, true
	}
	fields, err := inputObj.Collect("questions")
	if err != nil {
		return nil, false, false
	}
	qVal, err := strictjson.Required(fields, "questions")
	if err != nil {
		return nil, false, true
	}
	qArr, err := qVal.AsArray()
	if err != nil || len(qArr) == 0 {
		return nil, false, true
	}
	questions = make(map[string][]string, len(qArr))
	for _, elem := range qArr {
		qObj, err := elem.AsObject()
		if err != nil {
			return nil, false, true
		}
		qf, err := qObj.Collect("question", "options")
		if err != nil {
			return nil, false, false
		}
		qText, err := strictjson.RequiredString(qf, "question")
		if err != nil {
			return nil, false, true
		}
		if _, dup := questions[qText]; dup {
			return nil, false, true
		}
		optsVal, err := strictjson.Required(qf, "options")
		if err != nil {
			return nil, false, true
		}
		optsArr, err := optsVal.AsArray()
		if err != nil {
			return nil, false, true
		}
		labels := make([]string, 0, len(optsArr))
		for _, optElem := range optsArr {
			optObj, err := optElem.AsObject()
			if err != nil {
				return nil, false, true
			}
			of, err := optObj.Collect("label")
			if err != nil {
				return nil, false, false
			}
			label, err := strictjson.RequiredString(of, "label")
			if err != nil {
				return nil, false, true
			}
			labels = append(labels, label)
		}
		questions[qText] = labels
	}
	return questions, true, true
}

// classifyUserAnswer decides whether a "user" line without an origin is a
// tool result / answer line, and if so whether it counts as human input.
// Contract: only the sampled safe forms are not human input:
//   - an AskUserQuestion accept (user_temporary) with empty annotations and
//     every answer equal as a whole to a declared option label of its tool_use;
//   - a non-AskUserQuestion accept (config or user_temporary) without denial
//     or human feedback fields;
//   - a plain user rejection without text (no permissionDecision,
//     toolDenialKind "user-rejected", exact plain toolUseResult and content).
//
// Any other answer shape, free text, annotation, rejection with text, or
// unverifiable tool_result counts as human input (fail closed).
func classifyUserAnswer(members map[string]strictjson.Value, toolUses map[string]declaredToolUse) (isAnswer, humanInput, ok bool) {
	blocks, hasToolResult, hasNonObject, contentOK := userToolResultBlocks(members)
	if !contentOK {
		return false, false, false
	}
	hasAnswerMeta := hasAnyMember(members, "permissionDecision", "toolUseResult", "toolDenialKind", "userFeedback", "holdsPersonsWords")
	if !hasToolResult && !hasAnswerMeta {
		return false, false, true
	}
	// Check every consumed nested object for repeated members before any
	// human-input decision returns early: the requirements treat an external
	// value with a repeated consumed member as unreadable, and the result
	// must not depend on whether a later task command follows.
	blockFields, tu, isError, valid, ok := singleToolResultBlock(blocks, hasNonObject, toolUses)
	if !ok {
		return false, false, false
	}
	if !permissionDecisionReadable(members) {
		return false, false, false
	}
	if !toolUseResultReadable(members, referencedQuestionKeys(blocks, toolUses)) {
		return false, false, false
	}
	if hasHumanFeedback(members) {
		return true, true, true
	}
	if !valid {
		return true, true, true
	}
	pdVal, hasPD := members["permissionDecision"]
	if !hasPD {
		return true, !isPlainUserRejection(members, blockFields, isError), true
	}
	safe, ok := isSafePermissionDecision(pdVal, members, blockFields, tu, isError)
	if !ok {
		return false, false, false
	}
	return true, !safe, true
}

// permissionDecisionReadable reports whether members' permissionDecision, when
// present as an object, repeats no consumed member. A value of another kind is
// left to the answer check, which counts it as human input.
func permissionDecisionReadable(members map[string]strictjson.Value) bool {
	pdVal, has := members["permissionDecision"]
	if !has {
		return true
	}
	pdObj, err := pdVal.AsObject()
	if err != nil {
		return true
	}
	_, err = pdObj.Collect("decision", "source")
	return err == nil
}

// toolUseResultReadable reports whether members' toolUseResult, when present
// as an object, repeats no consumed member, and whether its answers object
// repeats none of questionKeys. A value of another kind is left to the answer
// check, which counts it as human input or matches a plain rejection.
func toolUseResultReadable(members map[string]strictjson.Value, questionKeys []string) bool {
	turVal, has := members["toolUseResult"]
	if !has {
		return true
	}
	turObj, err := turVal.AsObject()
	if err != nil {
		return true
	}
	turFields, err := turObj.Collect("answers", "annotations")
	if err != nil {
		return false
	}
	if len(questionKeys) == 0 {
		return true
	}
	ansVal, hasAns := turFields["answers"]
	if !hasAns {
		return true
	}
	ansObj, err := ansVal.AsObject()
	if err != nil {
		return true
	}
	_, err = ansObj.Collect(questionKeys...)
	return err == nil
}

// referencedQuestionKeys returns the distinct declared AskUserQuestion
// question texts referenced by any tool_result block in blocks.
func referencedQuestionKeys(blocks []strictjson.Object, toolUses map[string]declaredToolUse) []string {
	var keys []string
	seen := make(map[string]struct{})
	for _, block := range blocks {
		bf, err := block.Collect("type", "tool_use_id")
		if err != nil {
			continue
		}
		btype, err := strictjson.RequiredString(bf, "type")
		if err != nil || btype != blockTypeToolResult {
			continue
		}
		toolUseID, err := strictjson.RequiredString(bf, "tool_use_id")
		if err != nil {
			continue
		}
		declared, found := toolUses[toolUseID]
		if !found || !declared.valid || declared.name != askUserQuestionTool {
			continue
		}
		for q := range declared.questions {
			if _, dup := seen[q]; dup {
				continue
			}
			seen[q] = struct{}{}
			keys = append(keys, q)
		}
	}
	return keys
}

// hasHumanFeedback reports whether members carries userFeedback or a
// holdsPersonsWords value other than false.
func hasHumanFeedback(members map[string]strictjson.Value) bool {
	if _, hasFeedback := members["userFeedback"]; hasFeedback {
		return true
	}
	if hpw, hasHPW := members["holdsPersonsWords"]; hasHPW {
		if b, err := hpw.AsBool(); err != nil || b {
			return true
		}
	}
	return false
}

// singleToolResultBlock verifies that message.content holds exactly one
// tool_result block matching a valid earlier tool_use declaration. A repeated
// consumed JSON member returns ok=false so the transcript is unreadable.
func singleToolResultBlock(
	blocks []strictjson.Object,
	hasNonObject bool,
	toolUses map[string]declaredToolUse,
) (blockFields map[string]strictjson.Value, tu declaredToolUse, isError, valid, ok bool) {
	if hasNonObject || len(blocks) != 1 {
		return nil, declaredToolUse{}, false, false, true
	}
	fields, err := blocks[0].Collect("type", "tool_use_id", "content", "is_error")
	if err != nil {
		return nil, declaredToolUse{}, false, false, false
	}
	btype, err := strictjson.RequiredString(fields, "type")
	if err != nil || btype != blockTypeToolResult {
		return nil, declaredToolUse{}, false, false, true
	}
	toolUseID, err := strictjson.RequiredString(fields, "tool_use_id")
	if err != nil {
		return nil, declaredToolUse{}, false, false, true
	}
	declared, found := toolUses[toolUseID]
	if !found || !declared.valid {
		return nil, declaredToolUse{}, false, false, true
	}
	if errVal, hasErr := fields["is_error"]; hasErr {
		b, err := errVal.AsBool()
		if err != nil {
			return nil, declaredToolUse{}, false, false, true
		}
		isError = b
	}
	return fields, declared, isError, true, true
}

// isSafePermissionDecision reports whether pdVal and members match one of the
// sampled non-human permissionDecision forms for tu. A repeated consumed JSON
// member returns ok=false so the transcript is unreadable.
func isSafePermissionDecision(
	pdVal strictjson.Value,
	members map[string]strictjson.Value,
	blockFields map[string]strictjson.Value,
	tu declaredToolUse,
	isError bool,
) (safe, ok bool) {
	pdObj, err := pdVal.AsObject()
	if err != nil {
		return false, true
	}
	pdFields, err := pdObj.Collect("decision", "source")
	if err != nil {
		return false, false
	}
	decision, err := strictjson.RequiredString(pdFields, "decision")
	if err != nil {
		return false, true
	}
	source, err := strictjson.RequiredString(pdFields, "source")
	if err != nil {
		return false, true
	}
	if decision != permissionDecisionAccept {
		return false, true
	}
	if _, hasDenial := members["toolDenialKind"]; hasDenial {
		return false, true
	}
	if tu.name == askUserQuestionTool {
		if _, err := strictjson.RequiredString(blockFields, "content"); err != nil {
			return false, true
		}
		if source != permissionSourceUserTemporary || isError {
			return false, true
		}
		return isDeclaredOptionAnswer(members, tu.questions)
	}
	return source == permissionSourceConfig || source == permissionSourceUserTemporary, true
}

// userToolResultBlocks returns the object blocks of message.content when
// content is an array, whether any block has type "tool_result", whether any
// element was not a JSON object, and whether message and its blocks had no
// duplicate consumed members.
func userToolResultBlocks(members map[string]strictjson.Value) (blocks []strictjson.Object, hasToolResult, hasNonObject, ok bool) {
	messageVal, present := members["message"]
	if !present {
		return nil, false, false, true
	}
	message, err := messageVal.AsObject()
	if err != nil {
		return nil, false, false, true
	}
	fields, err := message.Collect("content")
	if err != nil {
		return nil, false, false, false
	}
	contentVal, present := fields["content"]
	if !present {
		return nil, false, false, true
	}
	arr, err := contentVal.AsArray()
	if err != nil {
		return nil, false, false, true
	}
	blocks = make([]strictjson.Object, 0, len(arr))
	for _, elem := range arr {
		obj, err := elem.AsObject()
		if err != nil {
			hasNonObject = true
			continue
		}
		bf, err := obj.Collect("type")
		if err != nil {
			return nil, false, false, false
		}
		if t, err := strictjson.RequiredString(bf, "type"); err == nil && t == blockTypeToolResult {
			if _, err := obj.Collect("type", "tool_use_id", "content", "is_error"); err != nil {
				return nil, false, false, false
			}
			hasToolResult = true
		}
		blocks = append(blocks, obj)
	}
	return blocks, hasToolResult, hasNonObject, true
}

// hasAnyMember reports whether members contains any of keys.
func hasAnyMember(members map[string]strictjson.Value, keys ...string) bool {
	for _, k := range keys {
		if _, ok := members[k]; ok {
			return true
		}
	}
	return false
}

// isPlainUserRejection reports whether the tool_result matches the sampled
// plain user rejection without any user-typed text.
func isPlainUserRejection(members, blockFields map[string]strictjson.Value, isError bool) bool {
	if !isError {
		return false
	}
	denial, err := strictjson.RequiredString(members, "toolDenialKind")
	if err != nil || denial != toolDenialUserRejected {
		return false
	}
	tur, err := strictjson.RequiredString(members, "toolUseResult")
	if err != nil || tur != plainRejectToolUseResult {
		return false
	}
	content, err := strictjson.RequiredString(blockFields, "content")
	if err != nil || content != plainRejectContent {
		return false
	}
	return true
}

// isDeclaredOptionAnswer reports whether toolUseResult carries no member other
// than answers, annotations, and questions, empty annotations, and answers
// matching every declared question of questions with one of that question's
// declared option labels. A repeated consumed JSON
// member returns ok=false so the transcript is unreadable.
func isDeclaredOptionAnswer(members map[string]strictjson.Value, questions map[string][]string) (safe, ok bool) {
	turVal, err := strictjson.Required(members, "toolUseResult")
	if err != nil {
		return false, true
	}
	turObj, err := turVal.AsObject()
	if err != nil {
		return false, true
	}
	if _, err := turObj.Collect("answers", "annotations"); err != nil {
		return false, false
	}
	// Every sampled toolUseResult holds exactly these three members; any
	// other member may carry the human's words, so it counts as human input.
	turFields, err := turObj.CollectOnly("answers", "annotations", "questions")
	if err != nil {
		return false, true
	}
	annVal, err := strictjson.Required(turFields, "annotations")
	if err != nil {
		return false, true
	}
	annObj, err := annVal.AsObject()
	if err != nil {
		return false, true
	}
	if _, err := annObj.CollectOnly(); err != nil {
		return false, true
	}
	ansVal, err := strictjson.Required(turFields, "answers")
	if err != nil {
		return false, true
	}
	ansObj, err := ansVal.AsObject()
	if err != nil {
		return false, true
	}
	qKeys := make([]string, 0, len(questions))
	for q := range questions {
		qKeys = append(qKeys, q)
	}
	if _, err := ansObj.Collect(qKeys...); err != nil {
		return false, false
	}
	answers, err := ansObj.CollectOnly(qKeys...)
	if err != nil || len(answers) != len(questions) {
		return false, true
	}
	for q, opts := range questions {
		ans, err := answers[q].AsString()
		if err != nil || !slices.Contains(opts, ans) {
			return false, true
		}
	}
	return true, true
}
