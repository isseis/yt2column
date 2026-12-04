package chief

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/fixprguard"
)

// RunningCommand is a command a running row's agents run: one of the seven
// commands (the six task commands and /fixpr), with its argument only when
// the argument is a number of the form chief accepts for the kind. Contract: a value shown is one the
// constructor made, or one Text and Kind re-validate; a kind outside the seven
// shows nothing and an argument that does not validate is dropped, so a
// literal built inside the package with unvalidated members never reaches
// the output as typed.
type RunningCommand struct {
	kind paneinput.CommandKind
	arg  string
}

// errRunningCommand reports a kind outside the seven commands.
var errRunningCommand = fmt.Errorf("%w: not a command kind", paneinput.ErrInvalid)

// newRunningCommand returns the command of kind with arg, the argument as the
// pane showed it. An empty arg is a command with no argument; an arg that is
// not of the form the kind accepts (a control character, a text that is not a
// number, a second argument) is dropped and reported by dropped, so a caller
// that compares commands can tell a command with no argument from one whose
// argument could not be shown. A kind outside the seven is an error.
func newRunningCommand(kind paneinput.CommandKind, arg string) (cmd RunningCommand, dropped bool, err error) {
	if kind.Name() == "" {
		return RunningCommand{}, false, fmt.Errorf("%w: kind %d", errRunningCommand, int(kind))
	}
	if arg == "" {
		return RunningCommand{kind: kind}, false, nil
	}
	canonical, ok := validRunningArg(kind, arg)
	if !ok {
		return RunningCommand{kind: kind}, true, nil
	}
	return RunningCommand{kind: kind, arg: canonical}, false, nil
}

// validRunningArg returns arg in its canonical form when it is a number of
// the form the kind accepts: an issue number for /mkreq, a task number for
// /mkarch, /mkplan, and /runplan, and a PR number for /runpr, /mergemain, and /fixpr.
func validRunningArg(kind paneinput.CommandKind, arg string) (string, bool) {
	switch kind {
	case paneinput.CommandMkreq:
		n, err := paneinput.ParseIssueNumber(arg)
		return n.String(), err == nil
	case paneinput.CommandMkarch, paneinput.CommandMkplan, paneinput.CommandRunplan:
		id, err := paneinput.ParseTaskID(arg)
		return id.String(), err == nil
	case paneinput.CommandRunpr:
		parsed, err := paneinput.ParseRunprArg(arg)
		if err != nil {
			return "", false
		}
		return parsed.String(), true
	case paneinput.CommandMergemain, paneinput.CommandFixpr:
		pr, err := fixprguard.ParsePRNumber(arg)
		return pr.String(), err == nil
	default:
		return "", false
	}
}

// Kind returns the command's kind, CommandUnknown for a value of a kind
// outside the seven.
func (c RunningCommand) Kind() paneinput.CommandKind {
	if c.kind.Name() == "" {
		return paneinput.CommandUnknown
	}
	return c.kind
}

// Text returns the command line, such as "/runplan 0093", or the name alone,
// such as "/runpr", for a command with no argument or one that does not
// validate again. It returns "" for a kind outside the seven, which shows no
// command.
func (c RunningCommand) Text() string {
	name := c.kind.Name()
	if name == "" {
		return ""
	}
	if arg, ok := validRunningArg(c.kind, c.arg); ok {
		return "/" + name + " " + arg
	}
	return "/" + name
}

// RunningUnknown is why no running command is decided for a running row.
// The zero value is RunningUnknownNone: a command is decided.
type RunningUnknown int

const (
	// RunningUnknownNone is a decided command.
	RunningUnknownNone RunningUnknown = iota
	// RunningUnknownNoSession is a Claude Code pane Herdr reports no session
	// for, or a session ID not of the form Herdr gives.
	RunningUnknownNoSession
	// RunningUnknownUnsupportedPath is a transcript whose place cannot be
	// decided from the pane's working directory.
	RunningUnknownUnsupportedPath
	// RunningUnknownUnreadable is a transcript or a send record that cannot
	// be read. A pane of no known agent reads so too: neither of its records
	// can be read.
	RunningUnknownUnreadable
	// RunningUnknownOverCap is a transcript over the read cap.
	RunningUnknownOverCap
	// RunningUnknownPartialLine is a transcript that still ends inside a line
	// after its re-reads.
	RunningUnknownPartialLine
	// RunningUnknownNotTaskCommand is a session in which the human typed none
	// of the commands of the side that was read: none of the seven on the
	// display side, none of the six task commands on the condition side, where
	// a session that typed only /fixpr is this too.
	RunningUnknownNotTaskCommand
	// RunningUnknownNoSentCommand is an OpenCode pane whose last send from
	// chief is not a command recorded as sent.
	RunningUnknownNoSentCommand
	// RunningUnknownPanesDisagree is working panes that do not name one
	// command: different commands, or an argument dropped on one of two or
	// more, which cannot be compared.
	RunningUnknownPanesDisagree
	// RunningUnknownStaffOnly is a running row whose only working pane is
	// the verified staff pane, which is excluded from worker command reads.
	RunningUnknownStaffOnly
)

// RunningShown is what a running row shows: the command, whether the human
// typed something after it (Later), and the model of chief's send record
// when the conditions of the design (3.5) hold, "" otherwise.
type RunningShown struct {
	Command RunningCommand
	Later   bool
	Model   string
}

// lastCommand is chief's last send to a pane, a relay aside, when it was a
// command whose end says it was sent: the command its record declares, and
// the record's model. ok is false when there is no such send.
type lastCommand struct {
	cmd     RunningCommand
	dropped bool
	// agent is the agent label the record declares it was sent to.
	agent string
	model string
	ok    bool
}

// lastSentCommand reads chief's last send to pane for the running command.
// Contract: the command is read only from the record's declared kind and
// argument, never from its command text; a send that is not a command (a
// reset), a record without a kind of the seven (one written before the kind
// was declared), and a send whose end is missing or not sent is no command;
// a record that cannot be read is an error.
func (r WorkspaceRecords) lastSentCommand(pane string) (lastCommand, error) {
	rec, err := r.LastSend(pane)
	if err != nil || rec == nil || rec.Input != InputCommand.String() {
		return lastCommand{}, err
	}
	kind, err := paneinput.ParseCommandKind(rec.Kind)
	if err != nil {
		return lastCommand{}, nil
	}
	end, err := r.sendEnded(rec.ID)
	if err != nil || end == nil || end.Outcome != OutcomeSent.String() {
		return lastCommand{}, err
	}
	cmd, dropped, err := newRunningCommand(kind, rec.Arg)
	if err != nil {
		return lastCommand{}, nil
	}
	return lastCommand{cmd: cmd, dropped: dropped, agent: rec.Agent, model: rec.Model, ok: true}, nil
}

// paneRunning is the running command of one working pane, or why none is
// decided, and chief's last command sent to the pane.
//
// cmd, dropped, input, and why are the display side: the command shown, of
// the seven. cond is the condition side, which the automatic /mergemain send and
// the manual /mergemain's conversation-loss warning read (a reset reads the
// name of the human's last command instead): the last of the six task
// commands only, with /fixpr counted as a
// human input typed after it. The two sides are the same when no /fixpr
// was typed.
type paneRunning struct {
	cmd     RunningCommand
	dropped bool
	// input says whether the human typed something after cmd, on a Claude
	// Code pane; its zero value, LaterInputUnreadable, on any other.
	input LaterInput
	why   RunningUnknown
	cond  runningSide
	sent  lastCommand
}

// undecidedPane is a pane whose running command is undecided for why, on
// both sides, with input as the Claude Code pane's later-input reading.
func undecidedPane(why RunningUnknown, input LaterInput) paneRunning {
	return paneRunning{why: why, input: input, cond: runningSide{input: input, why: why}}
}

// later reports whether the human typed something after the pane's command.
func (p paneRunning) later() bool { return p.input == LaterInputAfter }

// runningOfPane decides the running command of one working pane, by its
// agent: a Claude Code pane by its session's last human input, an OpenCode
// pane by chief's last command sent to it, a send to another agent the
// pane held before counting as none. Contract: the screen is never
// read, and nothing read here changes a row's state or a send; sends reads
// chief's last send to a pane, and its error makes only an OpenCode pane
// undecided, since a Claude Code pane reads it for the model alone.
func runningOfPane(ctx context.Context, deps Deps, a Agent, sends func(pane string) (lastCommand, error)) paneRunning {
	sent, sentErr := sends(a.Pane.String())
	if sentErr == nil && sent.agent != agentLabel(a.Kind) {
		// The send went to another agent the pane held then: it says
		// nothing of the agent working there now.
		sent = lastCommand{}
	}
	switch a.Kind {
	case paneinput.AgentClaudeCode:
		if sentErr != nil {
			sent = lastCommand{}
		}
		if !sessionIDForm.MatchString(a.Session) {
			return undecidedPane(RunningUnknownNoSession, LaterInputUnreadable)
		}
		path, err := transcriptPath(deps.Env, a.Dir, a.Session)
		switch {
		case errors.Is(err, errUnsupportedPath):
			return undecidedPane(RunningUnknownUnsupportedPath, LaterInputUnreadable)
		case err != nil:
			return undecidedPane(RunningUnknownUnreadable, LaterInputUnreadable)
		}
		data, err := readCompleteTranscript(ctx, deps.Sleep, path, sessionTranscriptLimit)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			// A session /clear has just started has written no file yet:
			// it shows no command, and says so apart from one unreadable.
			return undecidedPane(RunningUnknownUnreadable, LaterInputNoTranscript)
		case errors.Is(err, errOverCap):
			return undecidedPane(RunningUnknownOverCap, LaterInputUnreadable)
		case errors.Is(err, errPartialLine):
			return undecidedPane(RunningUnknownPartialLine, LaterInputUnreadable)
		case err != nil:
			return undecidedPane(RunningUnknownUnreadable, LaterInputUnreadable)
		}
		shown, condition := readRunningCommand(data)
		return paneRunning{cmd: shown.cmd, dropped: shown.dropped, input: shown.input, why: shown.why, cond: condition, sent: sent}
	case paneinput.AgentOpenCode:
		switch {
		case sentErr != nil:
			return undecidedPane(RunningUnknownUnreadable, LaterInputUnreadable)
		case !sent.ok:
			return undecidedPane(RunningUnknownNoSentCommand, LaterInputUnreadable)
		}
		// An OpenCode pane has no human input record, so its condition side
		// reads no later input; /fixpr is no task command there either.
		cond := runningSide{cmd: sent.cmd, dropped: sent.dropped}
		if !sent.cmd.Kind().IsConditionTaskCommand() {
			cond = runningSide{why: RunningUnknownNoSentCommand}
		}
		return paneRunning{cmd: sent.cmd, dropped: sent.dropped, cond: cond, sent: sent}
	default:
		return undecidedPane(RunningUnknownUnreadable, LaterInputUnreadable)
	}
}

// runningOfWorkers decides the running command of a running row after
// excluding any verified staff pane. When the only working pane in agents is
// the verified staff pane, it returns RunningUnknownStaffOnly instead of
// RunningUnknownPanesDisagree.
func runningOfWorkers(ctx context.Context, deps Deps, agents []Agent, staffPane StaffPaneCheck, sends func(pane string) (lastCommand, error)) (*RunningShown, RunningUnknown) {
	filtered := staffPane.FilterAgents(agents)
	hasWorkingWorker := slices.ContainsFunc(filtered, func(a Agent) bool { return a.Status == AgentWorking })
	if !hasWorkingWorker && slices.ContainsFunc(agents, func(a Agent) bool { return a.Status == AgentWorking && staffPane.Excludes(a.Pane) }) {
		return nil, RunningUnknownStaffOnly
	}
	return runningOf(ctx, deps, filtered, sends)
}

// runningOf decides the running command of a running row from its working
// panes, in Herdr's order. Contract: a command is shown only when every
// working pane decides one and all of them name the same command, with no
// argument dropped on any pane when there are two or more; otherwise
// nothing is shown, with the reason of the first undecided pane, or
// RunningUnknownPanesDisagree. Later is true when the human typed something
// after the command on any of the panes. The model of chief's send record
// is shown only for exactly one working pane whose last command sent is the
// command shown, the argument whole on both, and with nothing typed after
// it, since a later input can switch the model.
func runningOf(ctx context.Context, deps Deps, agents []Agent, sends func(pane string) (lastCommand, error)) (*RunningShown, RunningUnknown) {
	var panes []paneRunning
	for _, a := range agents {
		if a.Status != AgentWorking {
			continue
		}
		panes = append(panes, runningOfPane(ctx, deps, a, sends))
	}
	if len(panes) == 0 {
		// classify makes a row running only for a working pane, so this is a
		// caller's mistake; no pane names a command, and nothing is shown.
		return nil, RunningUnknownPanesDisagree
	}
	for _, p := range panes {
		if p.why != RunningUnknownNone {
			return nil, p.why
		}
	}
	first := panes[0]
	if len(panes) > 1 {
		for _, p := range panes {
			if p.dropped || p.cmd != first.cmd {
				return nil, RunningUnknownPanesDisagree
			}
		}
	}
	shown := &RunningShown{Command: first.cmd}
	for _, p := range panes {
		shown.Later = shown.Later || p.later()
	}
	if len(panes) == 1 && !first.later() && first.sent.ok && !first.dropped && !first.sent.dropped && first.sent.cmd == first.cmd {
		shown.Model = first.sent.model
	}
	return shown, RunningUnknownNone
}
