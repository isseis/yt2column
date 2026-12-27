//go:build test && unix

package chief

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/fixprguard"
)

// openCodeModel is the model the OpenCode samples show.
const openCodeModel = "DeepSeek V4.1 Flash 1017 OpenCode Go"

func claudeRoute(t *testing.T, m paneinput.ClaudeModel) paneinput.Route {
	t.Helper()
	r, err := paneinput.NewClaudeRoute(m, paneinput.ClaudeEffortMedium)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func openCodeRoute(t *testing.T, name string) paneinput.Route {
	t.Helper()
	m, err := paneinput.ParseOpenCodeModel(name)
	if err != nil {
		t.Fatal(err)
	}
	e, err := paneinput.ParseOpenCodeEffort("high")
	if err != nil {
		t.Fatal(err)
	}
	r, err := paneinput.NewOpenCodeRoute(m, e)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func runplanCmd(t *testing.T) paneinput.Command {
	t.Helper()
	c, err := paneinput.NewRunplan(taskID(t, "0001"), paneinput.RouteRunplanHigh)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func runprCmd(t *testing.T) paneinput.Command {
	t.Helper()
	pr, err := fixprguard.ParsePRNumber("42")
	if err != nil {
		t.Fatal(err)
	}
	c, err := paneinput.NewRunpr(pr)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// sendContextOf returns the send context of workspace w1 with its exclusion
// held.
func (sw *sendWorld) sendContextOf(deps Deps) sendContext {
	sw.t.Helper()
	const id = "w1"
	tree := sw.trees[id]
	var agents []Agent
	for _, p := range sw.panes {
		if p.Workspace != id {
			continue
		}
		a, err := parseAgentGet(agentGetOutput(p.fakeAgent))
		if err != nil {
			sw.t.Fatal(err)
		}
		agents = append(agents, a)
	}
	ws := TaskWorkspace{ID: id, Worktree: tree, Tree: Worktree{path: tree}, Agents: agents}
	records, err := deps.Store.Records(ws.Tree)
	if err != nil {
		sw.t.Fatal(err)
	}
	held, err := records.Lock()
	if err != nil {
		sw.t.Fatal(err)
	}
	sw.t.Cleanup(func() { _ = held.Close() })
	writer, err := NewPaneWriter(deps.Cmds, PaneID{id: worldChiefPane}, "wc")
	if err != nil {
		sw.t.Fatal(err)
	}
	return sendContext{deps: deps, herdr: NewHerdr(deps.Cmds), writer: writer, held: held, ws: ws}
}

// sendRecordNames returns the names of the send and stop records of a held
// workspace.
func sendRecordNames(t *testing.T, h *HeldWorkspace) []string {
	t.Helper()
	entries, err := os.ReadDir(h.dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if sendFileName.MatchString(e.Name()) || e.Name() == stopFile {
			names = append(names, e.Name())
		}
	}
	return names
}

// startRecords returns the start records of the sends to the worktree at
// tree, oldest first.
func startRecords(t *testing.T, deps Deps, tree string) []SendRecord {
	t.Helper()
	records, err := deps.Store.Records(Worktree{path: tree})
	if err != nil {
		t.Fatal(err)
	}
	starts, _, err := records.sendFiles()
	if err != nil {
		t.Fatal(err)
	}
	var recs []SendRecord
	for _, id := range starts {
		var rec SendRecord
		if err := records.store().read(sendPrefix+id+startSuffix, &rec); err != nil {
			t.Fatal(err)
		}
		recs = append(recs, rec)
	}
	return recs
}

// TestSendNeedsOnePaneOfTheAgent checks that a workspace with no pane, or
// with two panes, of the route's agent gets nothing, and that the result
// lists its panes.
func TestSendNeedsOnePaneOfTheAgent(t *testing.T) {
	t.Parallel()
	for name, kinds := range map[string][]string{
		"no Claude Code pane":   {"opencode"},
		"two Claude Code panes": {"claude", "claude", "opencode"},
	} {
		t.Run(name, func(t *testing.T) {
			sw := newSendWorld(t)
			sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, kinds...)
			deps := sw.finish()
			sc := sw.sendContextOf(deps)
			res := sc.sendCommand(context.Background(), runplanCmd(t), claudeRoute(t, paneinput.ClaudeModelOpus))
			if res.Outcome != OutcomeNotSent || res.Reason != NotSentPaneAmbiguous || len(res.Panes) != len(kinds) {
				t.Errorf("result = %+v, want not sent, pane ambiguous, %d panes listed", res, len(kinds))
			}
			if got := sw.rec.prompts(); len(got) != 0 {
				t.Errorf("typed %v", got)
			}
		})
	}
}

// TestSendChecksBeforeFirstInput checks each check before the first input:
// when one fails nothing is typed, no send record is written, and the result
// says why (with the unsent text for an input line that holds some).
func TestSendChecksBeforeFirstInput(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		kind   string
		route  func(*testing.T) paneinput.Route
		set    func(sw *sendWorld, p *simPane)
		reason NotSentReason
		left   string
	}{
		{"working", "claude", opus, func(_ *sendWorld, p *simPane) { p.Status = "working" }, NotSentNotAccepting, ""},
		{"idle with a question on screen", "claude", opus, func(sw *sendWorld, p *simPane) {
			p.screen = readScreenSample(sw.t, "claude-question-single.ansi")
		}, NotSentNotAccepting, ""},
		{"a screen of no known shape", "claude", opus, func(_ *sendWorld, p *simPane) { p.screen = "no known shape\n" }, NotSentUnreadable, ""},
		{"unsent text", "claude", opus, func(sw *sendWorld, p *simPane) {
			p.screen = readScreenSample(sw.t, "claude-input-left.ansi")
		}, NotSentInputLeft, "unsent draft text"},
		{"no agent session", "claude", opus, func(_ *sendWorld, p *simPane) { p.Session = "" }, NotSentNoTranscript, ""},
		{"OpenCode unsent text", "opencode", flash, func(sw *sendWorld, p *simPane) {
			p.screen = readScreenSample(sw.t, "opencode-input-left.ansi")
		}, NotSentInputLeft, "unsent draft text"},
		{"OpenCode of another model", "opencode", func(t *testing.T) paneinput.Route { return openCodeRoute(t, "DeepSeek V4.1 Pro 1017 OpenCode Go") }, func(*sendWorld, *simPane) {}, NotSentModelMismatch, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sw := newSendWorld(t)
			sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, c.kind)
			deps := sw.finish()
			c.set(sw, sw.firstPane())
			sc := sw.sendContextOf(deps)
			cmd := runplanCmd(t)
			if c.kind == "opencode" {
				cmd = runprCmd(t)
			}
			res := sc.sendCommand(context.Background(), cmd, c.route(t))
			if res.Outcome != OutcomeNotSent || res.Reason != c.reason || res.Left != c.left {
				t.Errorf("result = %+v, want not sent, %s, left %q", res, c.reason, c.left)
			}
			if got := sw.rec.prompts(); len(got) != 0 {
				t.Errorf("typed %v", got)
			}
			if names := sendRecordNames(t, sc.held); len(names) != 0 {
				t.Errorf("records written: %v", names)
			}
		})
	}
}

func opus(t *testing.T) paneinput.Route  { return claudeRoute(t, paneinput.ClaudeModelOpus) }
func flash(t *testing.T) paneinput.Route { return openCodeRoute(t, openCodeModel) }

// TestSendInputsInOrder checks the inputs of a send that succeeds: Claude
// Code gets /clear, /model, and the command; OpenCode gets /new and the
// command; the send's start and end records are written.
func TestSendInputsInOrder(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		kind  string
		cmd   func(*testing.T) paneinput.Command
		route func(*testing.T) paneinput.Route
		want  []string
		// cmdKind and arg are what the start record declares of the command.
		cmdKind, arg string
	}{
		{"Claude Code", "claude", runplanCmd, opus, []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /runplan 0001"}, "runplan", "0001"},
		{"OpenCode", "opencode", runprCmd, flash, []string{"w1:p1 /new", "w1:p1 /runpr 42"}, "runpr", "42"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sw := newSendWorld(t)
			sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, c.kind)
			deps := sw.finish()
			sc := sw.sendContextOf(deps)
			res := sc.sendCommand(context.Background(), c.cmd(t), c.route(t))
			if res.Outcome != OutcomeSent || res.Pane != "w1:p1" {
				t.Fatalf("result = %+v, want sent to w1:p1", res)
			}
			if got := sw.rec.prompts(); !slices.Equal(got, c.want) {
				t.Errorf("typed %v, want %v", got, c.want)
			}
			starts, ends, err := sc.held.sendFiles()
			if _, ok := ends[starts[0]]; err != nil || len(starts) != 1 || len(ends) != 1 || !ok {
				t.Errorf("records = %v %v %v, want one start and its end", starts, ends, err)
			}
			if recs := startRecords(t, deps, sw.trees["w1"]); len(recs) != 1 || recs[0].Kind != c.cmdKind || recs[0].Arg != c.arg {
				t.Errorf("start records = %+v; want one declaring %s %s", recs, c.cmdKind, c.arg)
			}
		})
	}
}

// TestSendToNewSession checks that a Claude Code session nobody has typed
// into yet, which has no transcript file, is sent to: /clear starts a new
// session, and the /model check reads that session's transcript.
func TestSendToNewSession(t *testing.T) {
	t.Parallel()
	sw := newSendWorld(t)
	sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "claude")
	deps := sw.finish()
	p := sw.firstPane()
	if err := os.Remove(sw.transcript(p, p.Session)); err != nil {
		t.Fatal(err)
	}
	res := sw.sendContextOf(deps).sendCommand(context.Background(), runplanCmd(t), opus(t))
	if res.Outcome != OutcomeSent {
		t.Errorf("result = %+v, want sent", res)
	}
	if got, want := sw.rec.prompts(), []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /runplan 0001"}; !slices.Equal(got, want) {
		t.Errorf("typed %v, want %v", got, want)
	}
}

// TestSendStopsBetweenInputs checks a failure after an input: nothing more
// is typed, the workspace is stopped, the send ends as sent-then-failed with
// the last input typed, and the pane's state and screen are returned.
func TestSendStopsBetweenInputs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		react  func(sw *sendWorld, p *simPane, text string) error
		typed  int
		step   SentStep
		reason NotSentReason
	}{
		{"text appears after /clear", func(sw *sendWorld, p *simPane, text string) error {
			err := sw.realReact(p, text)
			p.screen = readScreenSample(sw.t, "claude-input-left.ansi")
			return err
		}, 1, StepClear, NotSentInputLeft},
		{"the agent starts working after /clear", func(sw *sendWorld, p *simPane, text string) error {
			err := sw.realReact(p, text)
			p.Status = "working"
			return err
		}, 1, StepClear, NotSentNotAccepting},
		{"the pane's directory changes during the wait", func(sw *sendWorld, p *simPane, text string) error {
			err := sw.realReact(p, text)
			p.Dir += "-other"
			return err
		}, 1, StepClear, NotSentUnreadable},
		{"the pane moves to another workspace during the wait", func(sw *sendWorld, p *simPane, text string) error {
			err := sw.realReact(p, text)
			p.Workspace = "w9"
			return err
		}, 1, StepClear, NotSentUnreadable},
		{"the session changes after /model", func(sw *sendWorld, p *simPane, text string) error {
			err := sw.realReact(p, text)
			if strings.HasPrefix(text, "/model ") {
				p.Session = sw.newSession()
			}
			return err
		}, 2, StepModel, NotSentPaneChanged},
		{"/clear keeps the session", func(sw *sendWorld, p *simPane, text string) error {
			if text == "/clear" {
				return nil
			}
			return sw.realReact(p, text)
		}, 1, StepClear, NotSentNoStep},
		{"the command does not start", func(sw *sendWorld, p *simPane, text string) error {
			if strings.HasPrefix(text, "/runplan") {
				return nil
			}
			return sw.realReact(p, text)
		}, 3, StepCommand, NotSentNoStep},
		// Seen in the live check: the command was typed but not submitted,
		// and the pane's state changed for another reason.
		{"the command stays in the input line", func(sw *sendWorld, p *simPane, text string) error {
			if strings.HasPrefix(text, "/runplan") {
				p.Seq++
				p.screen = readScreenSample(sw.t, "claude-input-left.ansi")
				return nil
			}
			return sw.realReact(p, text)
		}, 3, StepCommand, NotSentNoStep},
		{"herdr fails to type the command", func(sw *sendWorld, p *simPane, text string) error {
			if strings.HasPrefix(text, "/runplan") {
				return errNoReply
			}
			return sw.realReact(p, text)
		}, 3, StepCommand, NotSentUnreadable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sw := newSendWorld(t)
			sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "claude")
			deps := sw.finish()
			sw.react = func(p *simPane, text string) error { return c.react(sw, p, text) }
			var created []string
			deps.Store.beforeCreate = func(name string) error {
				created = append(created, name)
				return nil
			}
			sc := sw.sendContextOf(deps)
			res := sc.sendCommand(context.Background(), runplanCmd(t), opus(t))
			stopAt := slices.Index(created, stopFile)
			endAt := slices.IndexFunc(created, func(n string) bool { return strings.HasSuffix(n, endSuffix) })
			if stopAt < 0 || endAt < 0 || stopAt > endAt {
				t.Errorf("records created %v; want the stop before the end", created)
			}
			if res.Outcome != OutcomeSentThenFailed || res.Step != c.step || res.Reason != c.reason {
				t.Errorf("result = %+v, want sent then failed after %s, %s", res, c.step, c.reason)
			}
			if res.Status == AgentStatusUnknown {
				t.Errorf("the result has no pane status: %+v", res)
			}
			if got := sw.rec.prompts(); len(got) != c.typed {
				t.Errorf("typed %v, want %d inputs", got, c.typed)
			}
			stop, err := sc.held.Stopped()
			if err != nil || stop == nil {
				t.Fatalf("Stopped = %v, %v; want the workspace stopped", stop, err)
			}
			starts, ends, err := sc.held.sendFiles()
			if err != nil || len(starts) != 1 || len(ends) != 1 {
				t.Errorf("send records: %v %v %v; want the start and its end", starts, ends, err)
			}
		})
	}
}

// TestSendWaitsForAnAcceptingPane checks that a pane Herdr still reports as
// working after an input finished is waited for, not stopped: seen live,
// Herdr reported working for a while after /clear gave the pane a new
// session and its screen showed the empty prompt. The pane reads working for
// a few reads after the input, then idle, and the send goes through.
func TestSendWaitsForAnAcceptingPane(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		kind  string
		after string
		cmd   func(*testing.T) paneinput.Command
		route func(*testing.T) paneinput.Route
	}{
		{"Claude Code after /clear", "claude", "/clear", runplanCmd, opus},
		{"Claude Code after /model", "claude", "/model opus", runplanCmd, opus},
		{"OpenCode after /new", "opencode", "/new", runprCmd, flash},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sw := newSendWorld(t)
			sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, c.kind)
			deps := sw.finish()
			// lag is the number of waits the pane still reads working.
			lag := 0
			sw.react = func(p *simPane, text string) error {
				err := sw.realReact(p, text)
				if text == c.after {
					p.Status, lag = "working", 3
				}
				return err
			}
			deps.Sleep = func(context.Context, time.Duration) error {
				sw.mu.Lock()
				defer sw.mu.Unlock()
				if lag > 0 {
					lag--
					if lag == 0 {
						sw.firstPane().Status = "idle"
					}
				}
				return nil
			}
			res := sw.sendContextOf(deps).sendCommand(context.Background(), c.cmd(t), c.route(t))
			if res.Outcome != OutcomeSent {
				t.Errorf("result = %+v, want sent", res)
			}
		})
	}
}

// TestSendFailureAfterInputStops checks that a workspace a failed send
// stopped takes nothing more: a later send, made by a tool built anew on the
// same state directory, types nothing and says the workspace is stopped.
func TestSendFailureAfterInputStops(t *testing.T) {
	t.Parallel()
	sw := newSendWorld(t)
	sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved, Plan: planSample(t, "marker-opus.md")}}, "claude")
	deps := sw.finish()
	sw.react = func(p *simPane, text string) error {
		if text == "/clear" {
			return nil
		}
		return sw.realReact(p, text)
	}
	req := chosenReq(t, deps, sw.owner(), sw.trees["w1"], "runplan")
	out, err := Send(context.Background(), deps, sw.owner(), req)
	if err != nil || len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeSentThenFailed {
		t.Fatalf("first send = %+v, %v; want sent then failed", out, err)
	}
	sw.react = sw.realReact
	store, err := OpenStore(sw.env.XDGStateHome)
	if err != nil {
		t.Fatal(err)
	}
	deps.Store = store
	typed := len(sw.rec.prompts())
	out, err = Send(context.Background(), deps, sw.owner(), req)
	if err != nil || len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeNotSent || out.Actions[0].Reason != NotSentStopped {
		t.Fatalf("second send = %+v, %v; want not sent, stopped", out, err)
	}
	if got := sw.rec.prompts(); len(got) != typed {
		t.Errorf("the second send typed %v", got[typed:])
	}
}

// TestClaudeModelSwitchCheck checks the confirmation of /model in the new
// session's transcript: the route's model passes, another model, no record,
// and a transcript that cannot be read each stop the send before the
// command.
func TestClaudeModelSwitchCheck(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		record func(sw *sendWorld, p *simPane) error
		ok     bool
		reason NotSentReason
	}{
		{"the route's model", func(sw *sendWorld, p *simPane) error {
			return sw.writeTranscript(p, p.Session, switchLine("Opus 5.5"))
		}, true, 0},
		{"another model", func(sw *sendWorld, p *simPane) error {
			return sw.writeTranscript(p, p.Session, switchLine("Sonnet 5.5"))
		}, false, NotSentModelMismatch},
		{"a name holding both models", func(sw *sendWorld, p *simPane) error {
			return sw.writeTranscript(p, p.Session, switchLine("Opus Sonnet"))
		}, false, NotSentModelMismatch},
		{"a name holding the model inside a word", func(sw *sendWorld, p *simPane) error {
			return sw.writeTranscript(p, p.Session, switchLine("Opusx 5.5"))
		}, false, NotSentModelMismatch},
		{"no record", func(*sendWorld, *simPane) error { return nil }, false, NotSentNoTranscript},
		{"a line that is not JSON", func(sw *sendWorld, p *simPane) error {
			return sw.writeTranscript(p, p.Session, switchLine("Opus 5.5"), "{")
		}, false, NotSentNoTranscript},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sw := newSendWorld(t)
			sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "claude")
			deps := sw.finish()
			sw.react = func(p *simPane, text string) error {
				if strings.HasPrefix(text, "/model ") {
					p.screen = readScreenSample(sw.t, "claude-after-model.ansi")
					return c.record(sw, p)
				}
				return sw.realReact(p, text)
			}
			sc := sw.sendContextOf(deps)
			res := sc.sendCommand(context.Background(), runplanCmd(t), opus(t))
			typed := sw.rec.prompts()
			if c.ok {
				if res.Outcome != OutcomeSent || len(typed) != 3 {
					t.Errorf("result = %+v, typed %v; want sent", res, typed)
				}
				return
			}
			if res.Outcome != OutcomeSentThenFailed || res.Step != StepModel || res.Reason != c.reason || len(typed) != 2 {
				t.Errorf("result = %+v, typed %v; want sent then failed after /model, %s, no command", res, typed, c.reason)
			}
		})
	}
}

// TestOpenCodeModelMatch checks that OpenCode's model is compared whole: a
// route model that is a prefix of the shown one sends nothing, the exact one
// sends, and a pane that shows another model after /new gets no command.
func TestOpenCodeModelMatch(t *testing.T) {
	t.Parallel()
	t.Run("a prefix of the shown model", func(t *testing.T) {
		sw := newSendWorld(t)
		sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "opencode")
		sc := sw.sendContextOf(sw.finish())
		res := sc.sendCommand(context.Background(), runprCmd(t), openCodeRoute(t, "DeepSeek V4.1 Flash"))
		if res.Outcome != OutcomeNotSent || res.Reason != NotSentModelMismatch || len(sw.rec.prompts()) != 0 {
			t.Errorf("result = %+v, typed %v; want not sent, model mismatch", res, sw.rec.prompts())
		}
	})
	t.Run("another model after /new", func(t *testing.T) {
		sw := newSendWorld(t)
		sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "opencode")
		deps := sw.finish()
		sw.react = func(p *simPane, text string) error {
			err := sw.realReact(p, text)
			if text == "/new" {
				p.screen = strings.ReplaceAll(p.screen, "DeepSeek V4.1 Flash 1017", "DeepSeek V4.1 Pro 1017")
			}
			return err
		}
		sc := sw.sendContextOf(deps)
		res := sc.sendCommand(context.Background(), runprCmd(t), flash(t))
		if res.Outcome != OutcomeSentThenFailed || res.Step != StepNew || res.Reason != NotSentModelMismatch || len(sw.rec.prompts()) != 1 {
			t.Errorf("result = %+v, typed %v; want sent then failed after /new, model mismatch", res, sw.rec.prompts())
		}
	})
}

// TestTranscriptPath checks where a transcript is looked for, that a place
// the sampled rule does not decide is an error, and that a directory with a
// character the rule does not cover gets its own reason with the remedy (the
// remedy's wording is checked because it is what the human is shown).
func TestTranscriptPath(t *testing.T) {
	t.Parallel()
	session := sessionPrefix + "01"
	cases := []struct {
		env     Env
		dir     string
		session string
		want    string
	}{
		{Env{Home: "/home/u"}, "/work/a.b/c", session, "/home/u/.claude/projects/-work-a-b-c/" + session + ".jsonl"},
		{Env{Home: "/home/u", ClaudeConfigDir: "/cfg"}, "/work/x-y", session, "/cfg/projects/-work-x-y/" + session + ".jsonl"},
		{Env{Home: "/home/u"}, "/work/x_y", session, "unsupported"},
		{Env{Home: "/home/u"}, "/work/a b", session, ""},
		{Env{Home: "/home/u"}, "relative", session, ""},
		{Env{Home: "/home/u"}, "/work", "", ""},
		{Env{Home: "/home/u"}, "/work", "../x", ""},
		{Env{}, "/work", session, ""},
		{Env{ClaudeConfigDir: "rel"}, "/work", session, ""},
	}
	for _, c := range cases {
		got, err := transcriptPath(c.env, c.dir, c.session)
		if c.want == "unsupported" {
			reason, detail := transcriptFailure(err)
			if !errors.Is(err, errTranscript) || reason != NotSentPathUnsupported || !strings.Contains(detail, "type the command in the pane yourself") {
				t.Errorf("transcriptPath(%q) = %q, %v; failure %s; want the unsupported path with its remedy", c.dir, got, err, reason)
			}
			continue
		}
		if c.want == "" {
			if !errors.Is(err, errTranscript) {
				t.Errorf("transcriptPath(%+v, %q, %q) = %q, %v; want errTranscript", c.env, c.dir, c.session, got, err)
			}
			continue
		}
		if err != nil || got != filepath.FromSlash(c.want) {
			t.Errorf("transcriptPath(%+v, %q, %q) = %q, %v; want %q", c.env, c.dir, c.session, got, err, c.want)
		}
	}
}

// sendReq parses a send request, failing the test when it is malformed.
func sendReq(t *testing.T, workspace, command, issue, pr, item string) SendRequest {
	t.Helper()
	req, err := ParseSendRequest(workspace, command, issue, pr, item)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

// chosenReq is the send of the proposal a snapshot shows for workspace
// whose --command value is command, with the item ID the output gives it,
// as the /chief session passes both back.
func chosenReq(t *testing.T, deps Deps, owner Owner, workspace, command string) SendRequest {
	t.Helper()
	snap, err := TakeSnapshot(context.Background(), deps, owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range snap.Output().Pending {
		if p.Kind == "proposal" && p.Workspace == workspace && p.Proposal != nil && p.Proposal.Request == command {
			return sendReq(t, workspace, command, "", "", string(p.ID))
		}
	}
	t.Fatalf("no proposal of %s for %s in %+v", command, workspace, snap.Output().Pending)
	return SendRequest{}
}

// anyItem is an item ID of the right form that no item has.
const anyItem = "0123456789abcdef0123456789abcdef"

// TestMkreqTarget checks that /mkreq goes, with the human's issue number,
// only to a workspace without a task, and never to one with a task.
func TestMkreqTarget(t *testing.T) {
	t.Parallel()
	sw := newSendWorld(t)
	free := sw.addTask(fakeWorkspace{ID: "w1", Label: "free", Branch: "user/feature"}, "claude")
	busy := sw.addTask(fakeWorkspace{ID: "w2", Label: "task", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved, Plan: planSample(t, "marker-opus.md")}}, "claude")
	deps := sw.finish()
	out, err := Send(context.Background(), deps, sw.owner(), sendReq(t, busy, "mkreq", "12", "", ""))
	if err != nil || out.Actions[0].Outcome != OutcomeNotSent || out.Actions[0].Reason != NotSentNotOffered {
		t.Fatalf("mkreq to a task workspace = %+v, %v; want not offered", out, err)
	}
	if got := sw.rec.prompts(); len(got) != 0 {
		t.Fatalf("typed %v", got)
	}
	out, err = Send(context.Background(), deps, sw.owner(), sendReq(t, free, "mkreq", "12", "", ""))
	if err != nil || out.Actions[0].Outcome != OutcomeSent {
		t.Fatalf("mkreq to a free workspace = %+v, %v; want sent", out, err)
	}
	want := []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /mkreq 12"}
	if got := sw.rec.prompts(); !slices.Equal(got, want) {
		t.Errorf("typed %v, want %v", got, want)
	}
}

// TestRequestNameSendsTheOffer: the --command value the output gives each
// kind of offer (NextOutput.Request) makes a request that send reads as that
// offer, so the /chief session never derives it from the command line.
func TestRequestNameSendsTheOffer(t *testing.T) {
	t.Parallel()
	task, err := paneinput.ParseTaskID("0088")
	if err != nil {
		t.Fatal(err)
	}
	cmd, err := paneinput.NewMkarch(task)
	if err != nil {
		t.Fatal(err)
	}
	// Every kind of offer but none; a kind added to TaskNextKind must be
	// added here.
	kinds := []TaskNextKind{TaskNextMkreq, TaskNextMkarch, TaskNextMkplan, TaskNextRunplan, TaskNextRunplanTakeover, TaskNextRunpr}
	for _, kind := range kinds {
		offer := &Next{Kind: kind, Command: &cmd}
		row := Row{State: StateProposeNext, Next: offer}
		issue, pr, item := "", "", anyItem
		switch kind {
		case TaskNextMkreq:
			issue, item, offer.Command = "12", "", nil
		case TaskNextRunpr:
			pr, item, row.State, row.PR = "34", "", StateAwaitingReview, &OpenPR{Number: 34}
		case TaskNextRunplanTakeover:
			row.Next, row.Takeover = &Next{Kind: TaskNextRunplan, Command: &cmd}, offer
		}
		name := nextOutput(offer).Request
		if name == "" {
			t.Errorf("offer kind %d has no --command value in the output", kind)
			continue
		}
		req, err := ParseSendRequest("/w", name, issue, pr, item)
		if err != nil {
			t.Errorf("offer kind %d: --command %q is refused: %v", kind, name, err)
			continue
		}
		if _, _, why := offered(row, req); why != "" {
			t.Errorf("offer kind %d: --command %q does not send the offer: %s", kind, name, why)
		}
	}
}

// TestSendArgumentValidation checks the arguments of a send: the parser's
// combinations, then requests the tool does not offer for the workspace now
// (another next command, a PR number that is not the open PR, a takeover
// not proposed, a path that is no task workspace), none of which types
// anything.
func TestSendArgumentValidation(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ workspace, command, issue, pr, item string }{
		{"/w", "weakreview", "", "", ""},
		{"/w", "", "", "", ""},
		{"w", "mkarch", "", "", anyItem},
		{"/w", "mkreq", "", "", ""},
		{"/w", "mkreq", "0", "", ""},
		{"/w", "mkarch", "3", "", anyItem},
		{"/w", "runpr", "", "", ""},
		{"/w", "runpr", "", "042", ""},
		{"/w", "runplan", "", "42", anyItem},
		{"/w", "runpr", "3", "42", ""},
		// --item: missing for a task command, given for another, or of
		// another form (31 or 33 digits, upper case, not hexadecimal).
		{"/w", "mkarch", "", "", ""},
		{"/w", "mkplan", "", "", ""},
		{"/w", "runplan", "", "", ""},
		{"/w", "runplan-takeover", "", "", ""},
		{"/w", "mkreq", "12", "", anyItem},
		{"/w", "runpr", "", "42", anyItem},
		{"/w", "mkplan", "", "", anyItem[:31]},
		{"/w", "mkplan", "", "", anyItem + "0"},
		{"/w", "mkplan", "", "", strings.ToUpper(anyItem)},
		{"/w", "mkplan", "", "", "g" + anyItem[1:]},
	} {
		if _, err := ParseSendRequest(c.workspace, c.command, c.issue, c.pr, c.item); !errors.Is(err, ErrBadRequest) {
			t.Errorf("ParseSendRequest(%+v) = %v, want ErrBadRequest", c, err)
		}
	}
	for _, c := range []struct{ command, issue, pr, item string }{{"mkreq", "12", "", ""}, {"mkarch", "", "", anyItem}, {"runplan-takeover", "", "", anyItem}, {"runpr", "", "42", ""}} {
		if _, err := ParseSendRequest("/w", c.command, c.issue, c.pr, c.item); err != nil {
			t.Errorf("ParseSendRequest(%+v) = %v, want a request", c, err)
		}
	}
	if _, err := Send(context.Background(), Deps{}, Owner{}, SendRequest{}); !errors.Is(err, ErrBadRequest) {
		t.Errorf("Send of the zero request = %v, want ErrBadRequest", err)
	}
	sw := newSendWorld(t)
	propose := sw.addTask(fakeWorkspace{ID: "w1", Label: "propose", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved, Plan: planSample(t, "marker-opus.md")}}, "claude")
	review := sw.addTask(fakeWorkspace{ID: "w2", Label: "review", Branch: taskBranch, PRs: openPRJSON}, "claude", "opencode")
	deps := sw.finish()
	// The kind's refusals pass the item the workspace offers (its
	// /runplan), so only the check of the kind can refuse them.
	offer := string(chosenReq(t, deps, sw.owner(), propose, "runplan").item)
	cases := []struct {
		name   string
		req    SendRequest
		reason NotSentReason
	}{
		{"mkplan when the next is runplan", sendReq(t, propose, "mkplan", "", "", offer), NotSentNotOffered},
		{"a takeover not proposed", sendReq(t, propose, "runplan-takeover", "", "", offer), NotSentNotOffered},
		{"runpr where no PR is open", sendReq(t, propose, "runpr", "", "42", ""), NotSentNotOffered},
		{"runpr of another PR", sendReq(t, review, "runpr", "", "43", ""), NotSentNotOffered},
		{"runplan to a workspace awaiting review", sendReq(t, review, "runplan", "", "", anyItem), NotSentNotOffered},
		{"no task workspace", sendReq(t, propose+"-elsewhere", "runplan", "", "", anyItem), NotSentNoWorkspace},
	}
	for _, c := range cases {
		out, err := Send(context.Background(), deps, sw.owner(), c.req)
		if err != nil || len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeNotSent || out.Actions[0].Reason != c.reason || strings.HasPrefix(out.Actions[0].Detail, otherItemDetail) {
			t.Errorf("%s: Send = %+v, %v; want not sent, %s, for the kind", c.name, out, err, c.reason)
		}
	}
	if got := sw.rec.prompts(); len(got) != 0 {
		t.Errorf("typed %v", got)
	}
}

// TestActionResults checks that the output of a send tells what was sent
// from what was not: a sent command names its workspace, pane, command,
// agent, and model; a command not sent has its reason and no step; a send
// that failed after an input has its reason, its last input, the pane's
// status, and its screen.
func TestActionResults(t *testing.T) {
	t.Parallel()
	run := func(t *testing.T, react func(sw *sendWorld, p *simPane, text string) error, set func(sw *sendWorld)) ActionOutput {
		t.Helper()
		sw := newSendWorld(t)
		tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved, Plan: planSample(t, "marker-opus.md")}}, "claude")
		deps := sw.finish()
		req := chosenReq(t, deps, sw.owner(), tree, "runplan")
		if react != nil {
			sw.react = func(p *simPane, text string) error { return react(sw, p, text) }
		}
		if set != nil {
			set(sw)
		}
		out, err := Send(context.Background(), deps, sw.owner(), req)
		if err != nil || len(out.Actions) != 1 {
			t.Fatalf("Send = %+v, %v", out, err)
		}
		got := out.Output().Actions[0]
		if got.Workspace != tree || got.Pane != "w1:p1" || got.Command != "/runplan 0001" || got.Agent != "claude_code" || got.Model != "opus" || got.Input != "command" {
			t.Errorf("result = %+v; want workspace, pane, command, agent, and model", got)
		}
		return got
	}
	t.Run("sent", func(t *testing.T) {
		got := run(t, nil, nil)
		if got.Outcome != "sent" || got.Reason != "" || got.Step != "" {
			t.Errorf("result = %+v, want sent with no reason", got)
		}
	})
	t.Run("not sent", func(t *testing.T) {
		got := run(t, nil, func(sw *sendWorld) {
			sw.firstPane().Session = ""
		})
		if got.Outcome != "not_sent" || got.Reason != "no_transcript" || got.Step != "" {
			t.Errorf("result = %+v, want not sent, no_transcript, no step", got)
		}
	})
	t.Run("sent then failed", func(t *testing.T) {
		got := run(t, func(sw *sendWorld, p *simPane, text string) error {
			err := sw.realReact(p, text)
			if text == "/clear" {
				p.screen = readScreenSample(sw.t, "claude-input-left.ansi")
			}
			return err
		}, nil)
		if got.Outcome != "sent_then_failed" || got.Reason != "input_left" || got.Step != "clear" || got.Status != "idle" || got.Left != "unsent draft text" || !strings.Contains(got.Screen, "unsent draft text") {
			t.Errorf("result = %+v, want sent then failed after clear with the status and the screen", got)
		}
	})
}

// TestSendTakeover checks that a /runplan handed back to Claude Code goes,
// when the tool proposes it, to the Claude Code pane with the takeover row's
// model, though the plan's route is OpenCode.
func TestSendTakeover(t *testing.T) {
	t.Parallel()
	sw, tree, deps := takeoverWorld(t)
	out, err := Send(context.Background(), deps, sw.owner(), chosenReq(t, deps, sw.owner(), tree, "runplan-takeover"))
	if err != nil || len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeSent {
		t.Fatalf("Send = %+v, %v; want sent", out, err)
	}
	want := []string{"w1:p1 /clear", "w1:p1 /model sonnet", "w1:p1 /runplan 0001"}
	if got := sw.rec.prompts(); !slices.Equal(got, want) {
		t.Errorf("typed %v, want %v", got, want)
	}
	// The takeover is /runplan to the pane, so its record declares runplan,
	// not the routing row it was sent by.
	if recs := startRecords(t, deps, tree); len(recs) != 1 || recs[0].Kind != "runplan" || recs[0].Arg != "0001" {
		t.Errorf("start records = %+v; want one declaring runplan 0001", recs)
	}
}

// takeoverWorld is a workspace whose plan's /runplan goes to OpenCode while
// a Claude Code pane waits, with commits beyond origin/main and every step
// of the next PR done: the row proposes the takeover.
func takeoverWorld(t *testing.T) (*sendWorld, string, Deps) {
	t.Helper()
	sw := newSendWorld(t)
	routed := strings.Replace(string(repoContext(t)), "| `runplan-high` | `/runplan` for the requirement `high` | Claude Code | `opus` | `medium` |", "| `runplan-high` | `/runplan` for the requirement `high` | OpenCode | `"+openCodeModel+"` | `high` |", 1)
	if routed == string(repoContext(t)) {
		t.Fatal("the routing row to change was not found in _context.md")
	}
	tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved, Plan: planSample(t, "marker-opus.md")}}, "claude", "opencode")
	sw.rec.reply("git show refs/remotes/origin/main:.claude/commands/_context.md", []byte(routed))
	sw.git(tree, "rev-list --count refs/remotes/origin/main..HEAD", "3\n")
	sw.git(tree, "show HEAD:docs/tasks/"+taskDir+"/"+planFile, string(planSample(t, "marker-opus.md")))
	return sw, tree, sw.finish()
}

// TestSendWriterRefusalSendsNothing checks that a prompt the writer refuses
// before anything was typed ends the send as not sent, without a stop.
func TestSendWriterRefusalSendsNothing(t *testing.T) {
	t.Parallel()
	sw := newSendWorld(t)
	sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "claude")
	deps := sw.finish()
	sc := sw.sendContextOf(deps)
	var err error
	// A writer that takes w1 for chief's workspace refuses every pane of it.
	if sc.writer, err = NewPaneWriter(deps.Cmds, PaneID{id: worldChiefPane}, "w1"); err != nil {
		t.Fatal(err)
	}
	res := sc.sendCommand(context.Background(), runplanCmd(t), opus(t))
	if res.Outcome != OutcomeNotSent || len(sw.rec.prompts()) != 0 {
		t.Fatalf("result = %+v, typed %v; want not sent", res, sw.rec.prompts())
	}
	if stop, err := sc.held.Stopped(); err != nil || stop != nil {
		t.Errorf("Stopped = %+v, %v; want no stop", stop, err)
	}
	if starts, ends, err := sc.held.sendFiles(); err != nil || len(starts) != 1 || len(ends) != 1 {
		t.Errorf("send records = %v %v %v; want the start and its end", starts, ends, err)
	}
}

// TestSendStopsWithoutANewSession checks that an OpenCode pane that shows no
// new session after /new gets no command and stops the workspace.
func TestSendStopsWithoutANewSession(t *testing.T) {
	t.Parallel()
	sw := newSendWorld(t)
	sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "opencode")
	deps := sw.finish()
	sw.react = func(p *simPane, text string) error {
		if text == "/new" {
			return nil
		}
		return sw.realReact(p, text)
	}
	sc := sw.sendContextOf(deps)
	res := sc.sendCommand(context.Background(), runprCmd(t), flash(t))
	if res.Outcome != OutcomeSentThenFailed || res.Step != StepNew || res.Reason != NotSentNoStep || len(sw.rec.prompts()) != 1 {
		t.Errorf("result = %+v, typed %v; want sent then failed after /new, the step not finished", res, sw.rec.prompts())
	}
	if stop, _ := sc.held.Stopped(); stop == nil {
		t.Error("the workspace was not stopped")
	}
}

// TestSendStopUnwritten checks a failure after an input whose stop cannot be
// written: the end is not written either, so the start alone stops the
// workspace at the next settle.
func TestSendStopUnwritten(t *testing.T) {
	t.Parallel()
	sw := newSendWorld(t)
	sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "claude")
	deps := sw.finish()
	sw.react = func(p *simPane, text string) error {
		if text == "/clear" {
			return nil
		}
		return sw.realReact(p, text)
	}
	deps.Store.beforeCreate = func(name string) error {
		if name == stopFile {
			return errNoReply
		}
		return nil
	}
	sc := sw.sendContextOf(deps)
	res := sc.sendCommand(context.Background(), runplanCmd(t), opus(t))
	if res.Outcome != OutcomeSentThenFailed {
		t.Fatalf("result = %+v, want sent then failed", res)
	}
	starts, ends, err := sc.held.sendFiles()
	if err != nil || len(starts) != 1 || len(ends) != 0 {
		t.Fatalf("send records = %v %v %v; want the start without an end", starts, ends, err)
	}
	sc.held.beforeCreate = nil
	if n, err := sc.held.SettleUnfinished(deps.Now()); err != nil || n != 1 {
		t.Fatalf("SettleUnfinished = %d, %v", n, err)
	}
	if stop, _ := sc.held.Stopped(); stop == nil {
		t.Error("the start did not stop the workspace")
	}
}

// TestTranscriptMissingRefused checks that a transcript that does not exist
// (the location changed, or the session wrote none yet) is errTranscript, so
// the check after /model fails instead of reading nothing as no switch.
func TestTranscriptMissingRefused(t *testing.T) {
	t.Parallel()
	_, err := readTranscript(filepath.Join(t.TempDir(), "missing.jsonl"), transcriptLimit)
	if !errors.Is(err, errTranscript) || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v, want errTranscript caused by a missing file", err)
	}
}

// TestTranscriptFIFORefused checks that a FIFO in the transcript's place is
// refused at once instead of blocking the open until a writer comes.
func TestTranscriptFIFORefused(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := readTranscript(path, transcriptLimit)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, errTranscript) {
			t.Errorf("err = %v, want errTranscript", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the open of a FIFO blocked")
	}
}

// TestSendRereadsAgentsUnderTheLock checks that the row is classified from
// the agents as Herdr lists them once the exclusion is held: an agent that
// starts working between the first list and the lock makes the row running,
// so the command is not offered and nothing is typed.
func TestSendRereadsAgentsUnderTheLock(t *testing.T) {
	t.Parallel()
	sw := newSendWorld(t)
	tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved, Plan: planSample(t, "marker-opus.md")}}, "claude")
	deps := sw.finish()
	req := chosenReq(t, deps, sw.owner(), tree, "runplan")
	lists := 0
	sw.rec.replyFunc("herdr agent list", func() reply {
		sw.mu.Lock()
		defer sw.mu.Unlock()
		lists++
		if lists == 2 {
			sw.byPane["w1:p1"].Status = "working"
		}
		agents := []fakeAgent{sw.chief}
		for _, p := range sw.panes {
			agents = append(agents, p.fakeAgent)
		}
		return reply{out: agentListOutput(agents)}
	})
	out, err := Send(context.Background(), deps, sw.owner(), req)
	if err != nil || out.Actions[0].Outcome != OutcomeNotSent || out.Actions[0].Reason != NotSentNotOffered {
		t.Fatalf("Send = %+v, %v; want not offered", out, err)
	}
	if got := sw.rec.prompts(); len(got) != 0 {
		t.Errorf("typed %v", got)
	}
}

// TestSendRefusesAWorktreeOfTwoWorkspaces checks that a worktree two Herdr
// workspaces hold gets nothing: neither workspace is chosen.
func TestSendRefusesAWorktreeOfTwoWorkspaces(t *testing.T) {
	t.Parallel()
	sw := newSendWorld(t)
	tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "one", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved, Plan: planSample(t, "marker-opus.md")}}, "claude")
	p := &simPane{fakeAgent: fakeAgent{Pane: "w2:p1", Workspace: "w2", Kind: "claude", Status: "idle", Session: sw.newSession(), Dir: tree, Seq: 10}, screen: readScreenSample(t, "claude-idle.ansi")}
	sw.panes = append(sw.panes, p)
	sw.byPane[p.Pane] = p
	sw.labels = append(sw.labels, [2]string{"w2", "two"})
	deps := sw.finish()
	out, err := Send(context.Background(), deps, sw.owner(), sendReq(t, tree, "runplan", "", "", anyItem))
	if err != nil || out.Actions[0].Outcome != OutcomeNotSent || out.Actions[0].Reason != NotSentNoWorkspace {
		t.Fatalf("Send = %+v, %v; want no workspace", out, err)
	}
	if got := sw.rec.prompts(); len(got) != 0 {
		t.Errorf("typed %v", got)
	}
}

// TestTargetPaneStaysInTheWorktree checks that only a pane whose directory is
// the workspace's worktree root is a target: not one in another worktree,
// and not one below the root, where another worktree may be nested.
func TestTargetPaneStaysInTheWorktree(t *testing.T) {
	t.Parallel()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tree, other, below := filepath.Join(root, "tree"), filepath.Join(root, "tree-other"), filepath.Join(root, "tree", "sub")
	for _, d := range []string{tree, other, below} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	agent := func(pane, dir string) Agent {
		return Agent{Pane: PaneID{id: pane}, Workspace: "w1", Kind: paneinput.AgentOpenCode, Dir: dir}
	}
	if _, _, ok := targetPane(TaskWorkspace{Worktree: tree, Agents: []Agent{agent("w1:p1", other)}}, paneinput.AgentOpenCode); ok {
		t.Error("a pane in another worktree was chosen")
	}
	if _, _, ok := targetPane(TaskWorkspace{Worktree: tree, Agents: []Agent{agent("w1:p1", below)}}, paneinput.AgentOpenCode); ok {
		t.Error("a pane below the worktree's root was chosen; another worktree may be nested there")
	}
	if a, _, ok := targetPane(TaskWorkspace{Worktree: tree, Agents: []Agent{agent("w1:p1", tree)}}, paneinput.AgentOpenCode); !ok || a.Pane.id != "w1:p1" {
		t.Errorf("the pane at the worktree's root was not chosen: %v %v", a, ok)
	}
}

// The detail of a send refused because the row offers the same kind of
// command for another item; the wording is the output the human reads.
const otherItemDetail = "the workspace no longer offers the chosen item (it offers "

// TestSendChecksTheChosenItem checks the send of a task command against
// the item the human chose: the proposal the row offers when it is read
// again under the exclusion must be that item. A worktree on main
// identified as 0001 gets /mkplan 0001, through the checks of any send, and
// the send is recorded. A row that offers the same kind of command for
// another item (another task, an automatic send's proposal of another task
// than the row's, the takeover's ID for /runplan) refuses with the item's
// reason; a row on main that no longer identifies the task (another
// session, another task's event, a record that cannot be read) offers
// nothing, and refuses for the kind as before.
func TestSendChecksTheChosenItem(t *testing.T) {
	t.Parallel()
	mainWorld := func(t *testing.T) (*sendWorld, string, Deps) {
		sw := newSendWorld(t)
		tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "main", Branch: mainBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved}}, "claude")
		sw.putHistory(tree, mergedOn(t, 7, taskBranch)...)
		return sw, tree, sw.finish()
	}
	t.Run("the chosen item on main is sent", func(t *testing.T) {
		sw, tree, deps := mainWorld(t)
		out, err := Send(context.Background(), deps, sw.owner(), chosenReq(t, deps, sw.owner(), tree, "mkplan"))
		if err != nil || len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeSent {
			t.Fatalf("Send = %+v, %v; want sent", out, err)
		}
		if want := []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /mkplan 0001"}; !slices.Equal(sw.rec.prompts(), want) {
			t.Errorf("typed %v, want %v", sw.rec.prompts(), want)
		}
		records, err := sw.store.Records(Worktree{path: tree})
		if err != nil {
			t.Fatal(err)
		}
		if last, err := records.LastSend("w1:p1"); err != nil || last == nil || last.Command != "/mkplan 0001" {
			t.Errorf("last send = %+v, %v; want /mkplan 0001 recorded", last, err)
		}
	})
	for _, c := range []struct {
		name   string
		change func(t *testing.T, sw *sendWorld, tree string) Owner
	}{
		{"another session", func(_ *testing.T, sw *sendWorld, _ string) Owner {
			return Owner{Pane: sw.chief.Pane, Session: "00000000-0000-4000-8000-0000000000c9"}
		}},
		{"another task's event", func(t *testing.T, sw *sendWorld, tree string) Owner {
			sw.putHistory(tree, traceEvent{Round: traceRound(3), Kind: traceBranchTask, Task: taskID(t, "0002")})
			return sw.owner()
		}},
		{"a record that cannot be read", func(t *testing.T, sw *sendWorld, tree string) Owner {
			putTrace(t, sw.store, Worktree{path: tree}, "trace-broken.json", []byte("{}"))
			return sw.owner()
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			sw, tree, deps := mainWorld(t)
			req := chosenReq(t, deps, sw.owner(), tree, "mkplan")
			out, err := Send(context.Background(), deps, c.change(t, sw, tree), req)
			// The row needs a check, so it offers no /mkplan.
			if err != nil || len(out.Actions) != 1 || out.Actions[0].Reason != NotSentNotOffered || out.Actions[0].Detail != "the workspace's next command is not this one (state needs_check)" {
				t.Errorf("Send = %+v, %v; want not offered for the kind", out, err)
			}
			if got := sw.rec.prompts(); len(got) != 0 {
				t.Errorf("typed %v", got)
			}
		})
	}
	t.Run("another task on the branch", func(t *testing.T) {
		sw := newSendWorld(t)
		tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved}}, "claude")
		deps := sw.finish()
		req := chosenReq(t, deps, sw.owner(), tree, "mkplan")
		sw.git(tree, "rev-parse --abbrev-ref HEAD", otherTaskBranch+"\n")
		sw.rec.replyIn(tree, "gh pr list --head "+otherTaskBranch+" --state open --json "+prListFields, []byte("[]"))
		sw.docs(tree, fakeDocs{Dir: otherTaskDir, Req: reqApproved, Arch: archApproved})
		assertOtherItem(t, sw, deps, req, "/mkplan 0002")
	})
	t.Run("an automatic send's proposal of another task", func(t *testing.T) {
		mw := newMergeWorld(t, mkarchDocs)
		mw.tick(time.Minute)
		// PR 42 of 0001 is merged and the worktree moved to a branch of
		// 0002, whose next command is /mkarch 0002: the automatic send
		// proposes /mkarch 0001, which the row does not offer.
		mw.merge(otherTaskBranch, "`/mkarch 0001`")
		mw.docs(mw.tree, fakeDocs{Dir: otherTaskDir, Req: reqApproved})
		mw.docs(mw.tree, mkarchDocs)
		mw.rec.replyIn(mw.tree, "git ls-tree -z --name-only refs/remotes/origin/main -- docs/tasks/", []byte("docs/tasks/"+taskDir+"\x00docs/tasks/"+otherTaskDir+"\x00"))
		out := mw.tick(time.Minute)
		var item ItemID
		for _, p := range out.Output().Pending {
			if p.Kind == "proposal" && p.Proposal != nil && p.Proposal.Command == "/mkarch 0001" {
				item = p.ID
			}
		}
		if item == "" || rowOf(t, out.Snapshot, "ws").Next == nil || rowOf(t, out.Snapshot, "ws").Next.Text != "/mkarch 0002" {
			t.Fatalf("pending %+v; want the automatic send's /mkarch 0001 next to the row's /mkarch 0002", out.Output().Pending)
		}
		assertOtherItem(t, mw.sendWorld, mw.deps, sendReq(t, mw.tree, "mkarch", "", "", string(item)), "/mkarch 0002")
	})
	t.Run("/runplan of another PR of the plan", func(t *testing.T) {
		// The plan's next PR moves from PR-2 to PR-3 after the item was
		// shown: the command line is the same, the item is not.
		sw := newSendWorld(t)
		tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved, Plan: planSample(t, "marker-opus.md")}}, "claude")
		deps := sw.finish()
		req := chosenReq(t, deps, sw.owner(), tree, "runplan")
		sw.docs(tree, fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved, Plan: planSample(t, "marker-real-forms.md")})
		assertOtherItem(t, sw, deps, req, "/runplan 0001")
	})
	t.Run("the takeover's item for /runplan", func(t *testing.T) {
		sw, tree, deps := takeoverWorld(t)
		takeover := chosenReq(t, deps, sw.owner(), tree, "runplan-takeover")
		assertOtherItem(t, sw, deps, sendReq(t, tree, "runplan", "", "", string(takeover.item)), "/runplan 0001")
	})
}

// assertOtherItem sends req and checks it is refused because the row offers
// the same kind of command as another item, offer, and types nothing.
func assertOtherItem(t *testing.T, sw *sendWorld, deps Deps, req SendRequest, offer string) {
	t.Helper()
	out, err := Send(context.Background(), deps, sw.owner(), req)
	if err != nil || len(out.Actions) != 1 || out.Actions[0].Reason != NotSentNotOffered || out.Actions[0].Detail != otherItemDetail+offer+" now)" {
		t.Errorf("Send = %+v, %v; want not offered for another item, %s", out, err, offer)
	}
	if got := sw.rec.prompts(); len(got) != 0 {
		t.Errorf("typed %v", got)
	}
}

// TestSendMkreqToMainRefused checks that /mkreq is never sent to a worktree
// on main, whether its history identifies a task or not.
func TestSendMkreqToMainRefused(t *testing.T) {
	t.Parallel()
	for _, identified := range []bool{false, true} {
		sw := newSendWorld(t)
		tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "main", Branch: mainBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved}}, "claude")
		if identified {
			sw.putHistory(tree, mergedOn(t, 7, taskBranch)...)
		}
		deps := sw.finish()
		out, err := Send(context.Background(), deps, sw.owner(), sendReq(t, tree, "mkreq", "12", "", ""))
		if err != nil || len(out.Actions) != 1 || out.Actions[0].Reason != NotSentNotOffered {
			t.Errorf("identified %v: Send = %+v, %v; want not offered", identified, out, err)
		}
		if got := sw.rec.prompts(); len(got) != 0 {
			t.Errorf("identified %v: typed %v", identified, got)
		}
	}
}

// TestSendMergemainUncertainStopsWorkspace checks that a /mergemain send
// whose outcome is uncertain stops the workspace and records the reached step
// so conflictPhaseOf never treats it as unsent: failing after /mergemain,
// failing after /clear or /model, failing to write the end record, writer
// refusal before the first input, and refusing when PR or head is missing.
func TestSendMergemainUncertainStopsWorkspace(t *testing.T) {
	t.Parallel()
	head, err := ParseCommitID(strings.Repeat("b", 40))
	if err != nil {
		t.Fatal(err)
	}
	prNum, err := fixprguard.ParsePRNumber("77")
	if err != nil {
		t.Fatal(err)
	}
	mmCmd, err := paneinput.NewMergemain(prNum)
	if err != nil {
		t.Fatal(err)
	}
	pr := OpenPR{Number: 77, Mergeable: MergeableConflicting, Head: head, BaseIsMain: true}
	route := claudeRoute(t, paneinput.ClaudeModelOpus)

	setup := func(t *testing.T) (*sendWorld, Deps, sendContext, *HeldWorkspace) {
		t.Helper()
		sw := newSendWorld(t)
		tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "claude")
		deps := sw.finish()
		records, err := deps.Store.Records(Worktree{path: tree})
		if err != nil {
			t.Fatal(err)
		}
		held, err := records.Lock()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = held.Close() })
		loc, err := locate(context.Background(), deps, tree)
		if err != nil || !loc.found {
			t.Fatalf("locate = %+v, %v", loc, err)
		}
		writer, err := NewPaneWriter(deps.Cmds, loc.chiefPane, loc.chief.Workspace)
		if err != nil {
			t.Fatal(err)
		}
		sc := sendContext{
			deps: deps, herdr: NewHerdr(deps.Cmds), writer: writer, held: held, ws: loc.ws,
			mergemainPR: pr.Number, mergemainHead: pr.Head,
		}
		return sw, deps, sc, held
	}

	t.Run("command fails to start after typing", func(t *testing.T) {
		sw, _, sc, held := setup(t)
		sw.react = func(p *simPane, text string) error {
			if strings.HasPrefix(text, "/mergemain") {
				// Simulate /mergemain typed without the agent becoming working.
				return nil
			}
			return sw.realReact(p, text)
		}
		res := sc.sendCommand(context.Background(), mmCmd, route)
		if res.Outcome != OutcomeSentThenFailed || res.Step != StepCommand {
			t.Fatalf("res = %+v, want OutcomeSentThenFailed at StepCommand", res)
		}
		if stop, err := held.Stopped(); err != nil || stop == nil {
			t.Fatalf("Stopped = %+v, %v; want stopped", stop, err)
		}
		if phase := conflictPhaseOf(held.WorkspaceRecords, pr); phase != ConflictOutcomeUnknown {
			t.Errorf("conflictPhaseOf = %v, want ConflictOutcomeUnknown", phase)
		}
	})

	t.Run("fails after /clear before /mergemain", func(t *testing.T) {
		sw, _, sc, held := setup(t)
		sw.react = func(p *simPane, text string) error {
			if text == "/clear" {
				// Session does not change after /clear.
				return nil
			}
			return sw.realReact(p, text)
		}
		res := sc.sendCommand(context.Background(), mmCmd, route)
		if res.Outcome != OutcomeSentThenFailed || res.Step != StepClear {
			t.Fatalf("res = %+v, want OutcomeSentThenFailed at StepClear", res)
		}
		if stop, err := held.Stopped(); err != nil || stop == nil {
			t.Fatalf("Stopped = %+v, %v; want stopped", stop, err)
		}
		if phase := conflictPhaseOf(held.WorkspaceRecords, pr); phase != ConflictEndedBeforeCommand {
			t.Errorf("conflictPhaseOf = %v, want ConflictEndedBeforeCommand", phase)
		}
		if _, err := held.Release(sw.now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if phase := conflictPhaseOf(held.WorkspaceRecords, pr); phase != ConflictEndedBeforeCommand {
			t.Errorf("conflictPhaseOf after release = %v, want ConflictEndedBeforeCommand", phase)
		}
	})

	t.Run("end record write fails after send", func(t *testing.T) {
		sw, _, sc, held := setup(t)
		held.beforeCreate = func(name string) error {
			if strings.HasSuffix(name, endSuffix) {
				return errors.New("disk full")
			}
			return nil
		}
		res := sc.sendCommand(context.Background(), mmCmd, route)
		if res.Outcome != OutcomeSent {
			t.Fatalf("res = %+v, want OutcomeSent", res)
		}
		if stop, err := held.Stopped(); err != nil || stop == nil {
			t.Fatalf("Stopped = %+v, %v; want stopped", stop, err)
		}
		if phase := conflictPhaseOf(held.WorkspaceRecords, pr); phase != ConflictSending {
			t.Errorf("conflictPhaseOf before release = %v, want ConflictSending", phase)
		}
		held.beforeCreate = nil
		if _, err := held.Release(sw.now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if phase := conflictPhaseOf(held.WorkspaceRecords, pr); phase != ConflictOutcomeUnknown {
			t.Errorf("conflictPhaseOf after release = %v, want ConflictOutcomeUnknown", phase)
		}
	})

	t.Run("writer refuses before first input", func(t *testing.T) {
		_, deps, sc, held := setup(t)
		// Point the writer's own workspace at the target workspace so the
		// writer refuses before invoking herdr.
		badWriter, err := NewPaneWriter(deps.Cmds, sc.ws.Agents[0].Pane, sc.ws.ID)
		if err != nil {
			t.Fatal(err)
		}
		sc.writer = badWriter
		res := sc.sendCommand(context.Background(), mmCmd, route)
		if res.Outcome != OutcomeNotSent {
			t.Fatalf("res = %+v, want OutcomeNotSent", res)
		}
		if stop, err := held.Stopped(); err != nil || stop != nil {
			t.Fatalf("Stopped = %+v, %v; want not stopped", stop, err)
		}
		if phase := conflictPhaseOf(held.WorkspaceRecords, pr); phase != ConflictEndedBeforeCommand {
			t.Errorf("conflictPhaseOf = %v, want ConflictEndedBeforeCommand", phase)
		}
	})

	t.Run("missing PR or head refuses without typing", func(t *testing.T) {
		sw, _, sc, _ := setup(t)
		sc.mergemainHead = CommitID{}
		res := sc.sendCommand(context.Background(), mmCmd, route)
		if res.Outcome != OutcomeNotSent || res.Reason != NotSentUnreadable {
			t.Fatalf("res = %+v, want OutcomeNotSent/NotSentUnreadable", res)
		}
		if got := sw.rec.prompts(); len(got) != 0 {
			t.Errorf("typed %v, want nothing", got)
		}
	})

	t.Run("mismatched mergemainPR refuses without typing", func(t *testing.T) {
		sw, _, sc, _ := setup(t)
		sc.mergemainPR = 99
		res := sc.sendCommand(context.Background(), mmCmd, route)
		if res.Outcome != OutcomeNotSent || res.Reason != NotSentUnreadable {
			t.Fatalf("res = %+v, want OutcomeNotSent/NotSentUnreadable", res)
		}
		if got := sw.rec.prompts(); len(got) != 0 {
			t.Errorf("typed %v, want nothing", got)
		}
	})

	t.Run("fails after /model before /mergemain", func(t *testing.T) {
		sw, _, sc, held := setup(t)
		sw.react = func(p *simPane, text string) error {
			if strings.HasPrefix(text, "/model ") {
				// Simulate /model typed without writing a switch line.
				return nil
			}
			return sw.realReact(p, text)
		}
		res := sc.sendCommand(context.Background(), mmCmd, route)
		if res.Outcome != OutcomeSentThenFailed || res.Step != StepModel {
			t.Fatalf("res = %+v, want OutcomeSentThenFailed at StepModel", res)
		}
		if phase := conflictPhaseOf(held.WorkspaceRecords, pr); phase != ConflictEndedBeforeCommand {
			t.Errorf("conflictPhaseOf = %v, want ConflictEndedBeforeCommand", phase)
		}
	})

	t.Run("OpenCode route refused by sendCommand", func(t *testing.T) {
		sw := newSendWorld(t)
		tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "opencode")
		deps := sw.finish()
		records, err := deps.Store.Records(Worktree{path: tree})
		if err != nil {
			t.Fatal(err)
		}
		held, err := records.Lock()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = held.Close() })
		loc, err := locate(context.Background(), deps, tree)
		if err != nil || !loc.found {
			t.Fatalf("locate = %+v, %v", loc, err)
		}
		writer, err := NewPaneWriter(deps.Cmds, loc.chiefPane, loc.chief.Workspace)
		if err != nil {
			t.Fatal(err)
		}
		ocModel, err := paneinput.ParseOpenCodeModel(openCodeModel)
		if err != nil {
			t.Fatal(err)
		}
		ocEffort, err := paneinput.ParseOpenCodeEffort("high")
		if err != nil {
			t.Fatal(err)
		}
		ocRoute, err := paneinput.NewOpenCodeRoute(ocModel, ocEffort)
		if err != nil {
			t.Fatal(err)
		}
		sc := sendContext{
			deps: deps, herdr: NewHerdr(deps.Cmds), writer: writer, held: held, ws: loc.ws,
			mergemainPR: pr.Number, mergemainHead: pr.Head,
		}
		res := sc.sendCommand(context.Background(), mmCmd, ocRoute)
		if res.Outcome != OutcomeNotSent || res.Reason != NotSentUnreadable {
			t.Fatalf("res = %+v, want OutcomeNotSent/NotSentUnreadable", res)
		}
		if got := sw.rec.prompts(); len(got) != 0 {
			t.Errorf("typed %v, want nothing", got)
		}
	})

	t.Run("writer refusal on command after model records StepModel", func(t *testing.T) {
		sw, deps, sc, held := setup(t)
		badWriter, err := NewPaneWriter(deps.Cmds, sc.ws.Agents[0].Pane, sc.ws.ID)
		if err != nil {
			t.Fatal(err)
		}
		sc.writer = badWriter
		typeCmd, err := paneinput.TypeCommand(mmCmd)
		if err != nil {
			t.Fatal(err)
		}
		id, err := held.BeginSend(SendRecord{
			Pane: sc.ws.Agents[0].Pane.String(), Input: InputCommand.String(), Command: "/mergemain 77",
			Agent: claudeCodeLabel, Model: "opus", Kind: paneinput.CommandMergemain.Name(), Arg: "77",
			PR: pr.Number, Head: pr.Head,
		}, sw.now)
		if err != nil {
			t.Fatal(err)
		}
		opts := sendOptions{
			recorder: &chiefSendRecorder{held: held, now: deps.Now, id: id},
			writer:   &chiefPromptWriter{writer: badWriter, held: held},
		}
		res, ok := sc.prompt(context.Background(), opts, ActionResult{Workspace: sc.ws.Worktree, Pane: sc.ws.Agents[0].Pane.String(), Input: InputCommand, Command: "/mergemain 77"}, sc.ws.Agents[0], step{kind: StepCommand, prompt: typeCmd}, StepModel)
		if ok || res.Outcome != OutcomeSentThenFailed || res.Step != StepModel {
			t.Fatalf("prompt = %+v, %v; want OutcomeSentThenFailed at StepModel", res, ok)
		}
		if stop, err := held.Stopped(); err != nil || stop == nil {
			t.Fatalf("Stopped = %+v, %v; want stopped", stop, err)
		}
		if phase := conflictPhaseOf(held.WorkspaceRecords, pr); phase != ConflictEndedBeforeCommand {
			t.Errorf("conflictPhaseOf = %v, want ConflictEndedBeforeCommand", phase)
		}
	})
}

// TestSendBlockedByStaffAndRemovesStaleStaffPane checks that Send refuses a
// workspace with staff-active.json (present or unreadable) under the
// exclusion, and removes a stale staff-pane.json whose pane is gone from Herdr.
func TestSendBlockedByStaffAndRemovesStaleStaffPane(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		data   []byte
		reason NotSentReason
	}{
		{"staff active", validStaffActiveJSON("w1:p9", 4321), NotSentStaffActive},
		{"staff active unreadable", []byte("{bad"), NotSentStaffUnreadable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sw := newSendWorld(t)
			tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved}}, "claude")
			deps := sw.finish()
			req := chosenReq(t, deps, sw.owner(), tree, "mkplan")
			recs, err := sw.store.Records(Worktree{path: tree})
			if err != nil {
				t.Fatal(err)
			}
			writeStaffFile(t, recs, staffActiveFile, tc.data)
			out, err := Send(context.Background(), deps, sw.owner(), req)
			if err != nil || len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeNotSent || out.Actions[0].Reason != tc.reason {
				t.Fatalf("Send = %+v, %v; want not_sent/%v", out, err, tc.reason)
			}
			if got := sw.rec.prompts(); len(got) != 0 {
				t.Errorf("typed %v, want nothing", got)
			}
		})
	}

	t.Run("stale staff-pane record removed under exclusion", func(t *testing.T) {
		sw := newSendWorld(t)
		tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved}}, "claude")
		deps := sw.finish()
		req := chosenReq(t, deps, sw.owner(), tree, "mkplan")
		recs, err := sw.store.Records(Worktree{path: tree})
		if err != nil {
			t.Fatal(err)
		}
		panePath := writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p9", 4321))
		sw.rec.reply("herdr pane list", paneListOutput([]fakePane{
			{Pane: "w1:p1", Tab: "w1:t1", Workspace: "w1", Dir: tree, Agent: "claude"},
		}))
		out, err := Send(context.Background(), deps, sw.owner(), req)
		if err != nil || len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeSent {
			t.Fatalf("Send = %+v, %v; want sent", out, err)
		}
		if _, err := os.Lstat(panePath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("stale staff-pane.json after Send: %v, want not exist", err)
		}
	})
}

// TestTargetPaneSkipsStaffPane checks that a verified staff pane recorded in
// staff-pane.json is excluded from target pane selection: Send picks the lone
// remaining worker pane when one exists, and returns NotSentPaneAmbiguous
// without typing into the staff pane when no worker pane of that agent exists.
func TestTargetPaneSkipsStaffPane(t *testing.T) {
	t.Parallel()
	t.Run("picks worker pane when verified staff pane also exists", func(t *testing.T) {
		sw := newSendWorld(t)
		tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved}}, "claude", "claude")
		deps := sw.finish()
		recs, err := sw.store.Records(Worktree{path: tree})
		if err != nil {
			t.Fatal(err)
		}
		writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p2", 4321))
		sw.rec.reply("herdr pane list", paneListOutput([]fakePane{
			{Pane: "w1:p1", Tab: "w1:t1", Workspace: "w1", Dir: tree, Agent: "claude"},
			{Pane: "w1:p2", Tab: "w1:t2", Workspace: "w1", Dir: tree, Agent: "claude"},
		}))
		sw.rec.reply("herdr pane process-info --pane w1:p2", processInfoOutput("w1:p2", 1000, 4321, 4321))
		req := chosenReq(t, deps, sw.owner(), tree, "mkplan")
		out, err := Send(context.Background(), deps, sw.owner(), req)
		if err != nil || len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeSent || out.Actions[0].Pane != "w1:p1" {
			t.Fatalf("Send = %+v, %v; want sent to w1:p1", out, err)
		}
		for _, p := range sw.rec.prompts() {
			if strings.HasPrefix(p, "w1:p2 ") {
				t.Errorf("typed into staff pane: %v", sw.rec.prompts())
			}
		}
	})

	t.Run("does not type into staff pane when no worker pane exists", func(t *testing.T) {
		sw := newSendWorld(t)
		tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved}}, "claude")
		deps := sw.finish()
		recs, err := sw.store.Records(Worktree{path: tree})
		if err != nil {
			t.Fatal(err)
		}
		writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p1", 4321))
		sw.rec.reply("herdr pane list", paneListOutput([]fakePane{
			{Pane: "w1:p1", Tab: "w1:t1", Workspace: "w1", Dir: tree, Agent: "claude"},
		}))
		sw.rec.reply("herdr pane process-info --pane w1:p1", processInfoOutput("w1:p1", 1000, 4321, 4321))
		req := chosenReq(t, deps, sw.owner(), tree, "mkplan")
		out, err := Send(context.Background(), deps, sw.owner(), req)
		if err != nil || len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeNotSent || out.Actions[0].Reason != NotSentPaneAmbiguous {
			t.Fatalf("Send = %+v, %v; want not_sent/pane_ambiguous", out, err)
		}
		if got := sw.rec.prompts(); len(got) != 0 {
			t.Errorf("typed %v, want nothing", got)
		}
	})
}

// TestTargetPaneStaffProcessChanged checks that Send refuses with
// NotSentStaffUnreadable and types nothing when the recorded staff pane's
// foreground process group changed or staff-pane.json is unreadable.
func TestTargetPaneStaffProcessChanged(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		panes []string
		setup func(t *testing.T, sw *sendWorld, tree string, recs WorkspaceRecords)
	}{
		{"process group changed", []string{"claude", "claude"}, func(t *testing.T, sw *sendWorld, tree string, recs WorkspaceRecords) {
			writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p2", 4321))
			sw.rec.reply("herdr pane list", paneListOutput([]fakePane{
				{Pane: "w1:p1", Tab: "w1:t1", Workspace: "w1", Dir: tree, Agent: "claude"},
				{Pane: "w1:p2", Tab: "w1:t2", Workspace: "w1", Dir: tree, Agent: "claude"},
			}))
			sw.rec.reply("herdr pane process-info --pane w1:p2", processInfoOutput("w1:p2", 1000, 9999, 9999))
		}},
		{"unreadable staff-pane record", []string{"claude"}, func(t *testing.T, _ *sendWorld, _ string, recs WorkspaceRecords) {
			writeStaffFile(t, recs, staffPaneFile, []byte("{bad"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sw := newSendWorld(t)
			tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved}}, tc.panes...)
			deps := sw.finish()
			req := chosenReq(t, deps, sw.owner(), tree, "mkplan")
			recs, err := sw.store.Records(Worktree{path: tree})
			if err != nil {
				t.Fatal(err)
			}
			tc.setup(t, sw, tree, recs)
			out, err := Send(context.Background(), deps, sw.owner(), req)
			if err != nil || len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeNotSent || out.Actions[0].Reason != NotSentStaffUnreadable {
				t.Fatalf("Send = %+v, %v; want not_sent/staff_unreadable", out, err)
			}
			if got := sw.rec.prompts(); len(got) != 0 {
				t.Errorf("typed %v, want nothing", got)
			}
		})
	}
}

// spySendRecorder captures every callback of sendRecorder in order, without
// writing chief's send records or stop.json.
type spySendRecorder struct {
	events        []string
	typedSession  []string
	failStep      SentStep
	failConfirmed SentStep
	failReason    NotSentReason
	abortReason   NotSentReason
	beginErr      error
	typedErr      error
}

func (r *spySendRecorder) begin(context.Context) error {
	r.events = append(r.events, "begin")
	return r.beginErr
}

func (r *spySendRecorder) abort(_ context.Context, reason NotSentReason, _ string) error {
	r.events = append(r.events, "abort")
	r.abortReason = reason
	return nil
}

func (r *spySendRecorder) typed(_ context.Context, step SentStep, session string) error {
	r.events = append(r.events, "typed:"+step.String())
	r.typedSession = append(r.typedSession, session)
	return r.typedErr
}

func (r *spySendRecorder) fail(_ context.Context, attempted, last SentStep, f *checkFailure) error {
	r.events = append(r.events, "fail:"+attempted.String())
	r.failStep = attempted
	r.failConfirmed = last
	r.failReason = f.reason
	return nil
}

func (r *spySendRecorder) end(_ context.Context, last SentStep) error {
	r.events = append(r.events, "end:"+last.String())
	return nil
}

// spyPromptWriter delegates to a function, allowing tests to inject refusals
// without going through PaneWriter.
type spyPromptWriter struct {
	fn func(ctx context.Context, target Agent, p paneinput.Prompt) error
}

func (w spyPromptWriter) Prompt(ctx context.Context, target Agent, p paneinput.Prompt) error {
	return w.fn(ctx, target, p)
}

// TestSendCommandWithCustomRecorderAndWait checks that sendCommandWith routes
// all record writes through sendRecorder (recording each confirmed step and
// the post-/clear session via typed, aborting on a pre-input refusal, and
// writing no chief send record or stop.json) and respects commandStartWait.
func TestSendCommandWithCustomRecorderAndWait(t *testing.T) {
	t.Parallel()
	t.Run("success calls begin, typed with post-/clear session, and end without chief records", func(t *testing.T) {
		sw := newSendWorld(t)
		sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "claude")
		deps := sw.finish()
		sc := sw.sendContextOf(deps)
		origSession := sw.firstPane().Session
		rec := &spySendRecorder{}
		res := sc.sendCommandWith(context.Background(), runplanCmd(t), opus(t), sendOptions{
			recorder:         rec,
			writer:           sc.writer,
			commandStartWait: chiefCommandStartWait,
		})
		if res.Outcome != OutcomeSent {
			t.Fatalf("result = %+v; want sent", res)
		}
		wantEvents := []string{"begin", "typed:clear", "typed:model", "typed:command", "end:command"}
		if !slices.Equal(rec.events, wantEvents) {
			t.Errorf("events = %v, want %v", rec.events, wantEvents)
		}
		newSession := sw.firstPane().Session
		if newSession == origSession {
			t.Fatal("session did not change after /clear")
		}
		wantSessions := []string{newSession, newSession, newSession}
		if !slices.Equal(rec.typedSession, wantSessions) {
			t.Errorf("typed sessions = %v, want %v", rec.typedSession, wantSessions)
		}
		starts, ends, err := sc.held.sendFiles()
		if err != nil || len(starts) != 0 || len(ends) != 0 {
			t.Errorf("chief send files = %v %v %v; want none", starts, ends, err)
		}
		if stop, err := sc.held.Stopped(); err != nil || stop != nil {
			t.Errorf("stop = %+v, %v; want none", stop, err)
		}
	})

	t.Run("commandStartWait bounds command-start polling attempts and rejects non-positive wait", func(t *testing.T) {
		// 1 poll for /new + 1 poll for awaitAccepting after /new + ceiling(wait/500ms) command-start polls.
		waitCases := []struct {
			name       string
			wait       time.Duration
			wantSleeps int
		}{
			{"exact multiple 2s (4 command polls)", 2 * time.Second, 6},
			{"non-multiple 600ms rounds up (2 command polls)", 600 * time.Millisecond, 4},
		}
		for _, c := range waitCases {
			t.Run(c.name, func(t *testing.T) {
				sw := newSendWorld(t)
				sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "opencode")
				deps := sw.finish()
				sleeps := 0
				deps.Sleep = func(_ context.Context, d time.Duration) error {
					if d == pollInterval {
						sleeps++
					}
					return nil
				}
				sw.react = func(p *simPane, text string) error {
					if text == "/new" {
						return sw.realReact(p, text)
					}
					return nil
				}
				sc := sw.sendContextOf(deps)
				rec := &spySendRecorder{}
				res := sc.sendCommandWith(context.Background(), runprCmd(t), flash(t), sendOptions{
					recorder:         rec,
					writer:           sc.writer,
					commandStartWait: c.wait,
				})
				if res.Outcome != OutcomeSentThenFailed || res.Step != StepCommand || res.Reason != NotSentNoStep {
					t.Fatalf("result = %+v; want sent_then_failed at command/step_not_finished", res)
				}
				if sleeps != c.wantSleeps {
					t.Errorf("poll sleeps = %d; want %d", sleeps, c.wantSleeps)
				}
				if rec.failStep != StepCommand || rec.failReason != NotSentNoStep {
					t.Errorf("fail = (%v, %v); want (command, step_not_finished)", rec.failStep, rec.failReason)
				}
				if slices.Contains(rec.events, "typed:command") || rec.events[len(rec.events)-1] != "fail:command" {
					t.Errorf("events = %v; want fail:command last and no typed:command", rec.events)
				}
				if stop, err := sc.held.Stopped(); err != nil || stop != nil {
					t.Errorf("stop = %+v, %v; want none with custom recorder", stop, err)
				}
			})
		}

		// Non-positive wait fails closed before touching the pane or recorder.
		for _, wait := range []time.Duration{0, -time.Second} {
			sw := newSendWorld(t)
			sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "opencode")
			deps := sw.finish()
			sc := sw.sendContextOf(deps)
			rec := &spySendRecorder{}
			res := sc.sendCommandWith(context.Background(), runprCmd(t), flash(t), sendOptions{
				recorder:         rec,
				writer:           sc.writer,
				commandStartWait: wait,
			})
			if res.Outcome != OutcomeNotSent || res.Reason != NotSentUnreadable {
				t.Errorf("commandStartWait=%v: got %+v; want not_sent/unreadable", wait, res)
			}
			if got := sw.rec.prompts(); len(got) != 0 {
				t.Errorf("commandStartWait=%v: prompts = %v; want none", wait, got)
			}
			if len(rec.events) != 0 {
				t.Errorf("commandStartWait=%v: events = %v; want none", wait, rec.events)
			}
		}
	})

	t.Run("recorder and writer error paths", func(t *testing.T) {
		cases := []struct {
			name         string
			makeOpts     func(sc sendContext, rec *spySendRecorder) sendOptions
			wantOut      ActionOutcome
			wantReason   NotSentReason
			wantStep     SentStep
			wantPrompts  []string
			wantEvents   []string
			wantAbort    NotSentReason
			wantFailSt   SentStep
			wantFailLast SentStep
		}{
			{
				name: "nil recorder with non-nil writer fails closed",
				makeOpts: func(sc sendContext, _ *spySendRecorder) sendOptions {
					return sendOptions{writer: sc.writer, commandStartWait: chiefCommandStartWait}
				},
				wantOut:    OutcomeNotSent,
				wantReason: NotSentUnreadable,
			},
			{
				name: "nil writer with non-nil recorder fails closed",
				makeOpts: func(_ sendContext, rec *spySendRecorder) sendOptions {
					return sendOptions{recorder: rec, commandStartWait: chiefCommandStartWait}
				},
				wantOut:    OutcomeNotSent,
				wantReason: NotSentUnreadable,
			},
			{
				name: "recorder begin error stops before typing",
				makeOpts: func(sc sendContext, rec *spySendRecorder) sendOptions {
					rec.beginErr = errors.New("begin failed")
					return sendOptions{recorder: rec, writer: sc.writer, commandStartWait: chiefCommandStartWait}
				},
				wantOut:    OutcomeNotSent,
				wantReason: NotSentUnreadable,
				wantEvents: []string{"begin"},
			},
			{
				name: "writer refusal before first input calls abort",
				makeOpts: func(_ sendContext, rec *spySendRecorder) sendOptions {
					return sendOptions{
						recorder: rec,
						writer: spyPromptWriter{fn: func(context.Context, Agent, paneinput.Prompt) error {
							return errWriteRefused
						}},
						commandStartWait: chiefCommandStartWait,
					}
				},
				wantOut:    OutcomeNotSent,
				wantReason: NotSentUnreadable,
				wantEvents: []string{"begin", "abort"},
				wantAbort:  NotSentUnreadable,
			},
			{
				name: "recorder typed error fails after confirmed step",
				makeOpts: func(sc sendContext, rec *spySendRecorder) sendOptions {
					rec.typedErr = errors.New("typed record failed")
					return sendOptions{recorder: rec, writer: sc.writer, commandStartWait: chiefCommandStartWait}
				},
				wantOut:      OutcomeSentThenFailed,
				wantReason:   NotSentUnreadable,
				wantStep:     StepClear,
				wantPrompts:  []string{"w1:p1 /clear"},
				wantEvents:   []string{"begin", "typed:clear", "fail:clear"},
				wantFailSt:   StepClear,
				wantFailLast: StepClear,
			},
			{
				name: "writer refusal after first input calls fail with previous step",
				makeOpts: func(sc sendContext, rec *spySendRecorder) sendOptions {
					calls := 0
					return sendOptions{
						recorder: rec,
						writer: spyPromptWriter{fn: func(ctx context.Context, target Agent, p paneinput.Prompt) error {
							calls++
							if calls == 2 {
								return errWriteRefused
							}
							return sc.writer.Prompt(ctx, target, p)
						}},
						commandStartWait: chiefCommandStartWait,
					}
				},
				wantOut:      OutcomeSentThenFailed,
				wantReason:   NotSentUnreadable,
				wantStep:     StepClear,
				wantPrompts:  []string{"w1:p1 /clear"},
				wantEvents:   []string{"begin", "typed:clear", "fail:clear"},
				wantFailSt:   StepClear,
				wantFailLast: StepClear,
			},
			{
				name: "non-refusal Prompt error calls fail with attempted step",
				makeOpts: func(_ sendContext, rec *spySendRecorder) sendOptions {
					return sendOptions{
						recorder: rec,
						writer: spyPromptWriter{fn: func(context.Context, Agent, paneinput.Prompt) error {
							return errors.New("herdr prompt failed")
						}},
						commandStartWait: chiefCommandStartWait,
					}
				},
				wantOut:    OutcomeSentThenFailed,
				wantReason: NotSentUnreadable,
				wantStep:   StepClear,
				wantEvents: []string{"begin", "fail:clear"},
				wantFailSt: StepClear,
				// Nothing was confirmed: the write of /clear may have reached
				// the pane, but its completion did not.
				wantFailLast: StepUnknown,
			},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				sw := newSendWorld(t)
				sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "claude")
				deps := sw.finish()
				sc := sw.sendContextOf(deps)
				rec := &spySendRecorder{}
				res := sc.sendCommandWith(context.Background(), runplanCmd(t), opus(t), c.makeOpts(sc, rec))
				if res.Outcome != c.wantOut || res.Reason != c.wantReason || res.Step != c.wantStep {
					t.Fatalf("result = %+v; want outcome=%v reason=%v step=%v", res, c.wantOut, c.wantReason, c.wantStep)
				}
				if got := sw.rec.prompts(); !slices.Equal(got, c.wantPrompts) {
					t.Errorf("prompts = %v; want %v", got, c.wantPrompts)
				}
				if !slices.Equal(rec.events, c.wantEvents) {
					t.Errorf("events = %v; want %v", rec.events, c.wantEvents)
				}
				if rec.abortReason != c.wantAbort {
					t.Errorf("abortReason = %v; want %v", rec.abortReason, c.wantAbort)
				}
				if rec.failStep != c.wantFailSt {
					t.Errorf("failStep = %v; want %v", rec.failStep, c.wantFailSt)
				}
				if rec.failConfirmed != c.wantFailLast {
					t.Errorf("failConfirmed = %v; want %v", rec.failConfirmed, c.wantFailLast)
				}
			})
		}
	})
}

// TestSendEffortStep checks Claude Code's /effort input and transcript
// confirmation when checkEffort is enabled, and that chief's sendCommand
// neither types /effort nor records StepEffort.
func TestSendEffortStep(t *testing.T) {
	t.Parallel()
	opusHigh, err := paneinput.NewClaudeRoute(paneinput.ClaudeModelOpus, paneinput.ClaudeEffortHigh)
	if err != nil {
		t.Fatal(err)
	}
	appendRawTranscript := func(sw *sendWorld, p *simPane, raw string) error {
		f, err := os.OpenFile(sw.transcript(p, p.Session), os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		_, err = f.WriteString(raw)
		return err
	}

	cases := []struct {
		name    string
		react   func(sw *sendWorld, p *simPane, text string) error
		setup   func(sw *sendWorld, p *simPane, deps *Deps)
		wantOut ActionOutcome
		wantRsn NotSentReason
		wantSt  SentStep
		prompts []string
	}{
		{
			name:    "switched to requested effort (default note)",
			wantOut: OutcomeSent,
			prompts: []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /effort high", "w1:p1 /runplan 0001"},
		},
		{
			name: "switched to requested effort (session only)",
			react: func(sw *sendWorld, p *simPane, text string) error {
				if text == "/effort high" {
					return sw.writeTranscript(p, p.Session, effortSwitchLine("high", "this session only"))
				}
				return sw.realReact(p, text)
			},
			wantOut: OutcomeSent,
			prompts: []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /effort high", "w1:p1 /runplan 0001"},
		},
		{
			name: "earlier /effort record naming another effort is ignored",
			setup: func(sw *sendWorld, p *simPane, deps *Deps) {
				// The earlier record is written before the send; the switch
				// itself is written only after the first wait, so the first
				// read still holds only the earlier record.
				typed, sleeps := false, 0
				sw.react = func(p *simPane, text string) error {
					if text == "/effort high" {
						typed = true
						return nil
					}
					if err := sw.realReact(p, text); err != nil {
						return err
					}
					if text == "/model opus" {
						return sw.writeTranscript(p, p.Session, effortSwitchLine("low", "this session only"))
					}
					return nil
				}
				deps.Sleep = func(context.Context, time.Duration) error {
					if !typed {
						return nil
					}
					sleeps++
					if sleeps != 2 {
						return nil
					}
					typed = false
					return sw.writeTranscript(p, p.Session, effortSwitchLine("high", "saved as your default for new sessions"))
				}
			},
			wantOut: OutcomeSent,
			prompts: []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /effort high", "w1:p1 /runplan 0001"},
		},
		{
			name: "earlier /effort record naming the wanted effort does not confirm this switch",
			setup: func(sw *sendWorld, p *simPane, deps *Deps) {
				// The earlier record names the wanted effort; the switch this
				// send makes names another, so reading the earlier record as
				// this one would send the command unconfirmed.
				typed, sleeps := false, 0
				sw.react = func(p *simPane, text string) error {
					if text == "/effort high" {
						typed = true
						return nil
					}
					if err := sw.realReact(p, text); err != nil {
						return err
					}
					if text == "/model opus" {
						return sw.writeTranscript(p, p.Session, effortSwitchLine("high", "this session only"))
					}
					return nil
				}
				deps.Sleep = func(context.Context, time.Duration) error {
					if !typed {
						return nil
					}
					sleeps++
					if sleeps != 2 {
						return nil
					}
					typed = false
					return sw.writeTranscript(p, p.Session, effortSwitchLine("low", "saved as your default for new sessions"))
				}
			},
			wantOut: OutcomeSentThenFailed,
			wantRsn: NotSentEffortMismatch,
			wantSt:  StepEffort,
			prompts: []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /effort high"},
		},
		{
			name: "switched to another effort",
			react: func(sw *sendWorld, p *simPane, text string) error {
				if text == "/effort high" {
					return sw.writeTranscript(p, p.Session, effortSwitchLine("low", "saved as your default for new sessions"))
				}
				return sw.realReact(p, text)
			},
			wantOut: OutcomeSentThenFailed,
			wantRsn: NotSentEffortMismatch,
			wantSt:  StepEffort,
			prompts: []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /effort high"},
		},
		{
			name: "no /effort record in transcript",
			react: func(sw *sendWorld, p *simPane, text string) error {
				if text == "/effort high" {
					return nil
				}
				return sw.realReact(p, text)
			},
			wantOut: OutcomeSentThenFailed,
			wantRsn: NotSentNoTranscript,
			wantSt:  StepEffort,
			prompts: []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /effort high"},
		},
		{
			name: "broken transcript line after /effort",
			react: func(sw *sendWorld, p *simPane, text string) error {
				if text == "/effort high" {
					return sw.writeTranscript(p, p.Session, `{"type":`)
				}
				return sw.realReact(p, text)
			},
			wantOut: OutcomeSentThenFailed,
			wantRsn: NotSentNoTranscript,
			wantSt:  StepEffort,
			prompts: []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /effort high"},
		},
		{
			name: "incomplete earlier /effort record completes before /effort is typed",
			setup: func(sw *sendWorld, p *simPane, deps *Deps) {
				older := effortSwitchLine("low", "this session only")
				head, tail, _ := strings.Cut(older, ": ")
				afterModel, partialPending, typed := false, false, false
				modelSleeps, effortSleeps := 0, 0
				sw.react = func(p *simPane, text string) error {
					if text == "/effort high" {
						typed = true
						return nil
					}
					if err := sw.realReact(p, text); err != nil {
						return err
					}
					if text == "/model opus" {
						afterModel = true
					}
					return nil
				}
				deps.Sleep = func(context.Context, time.Duration) error {
					if afterModel {
						modelSleeps++
						if modelSleeps == 2 {
							afterModel = false
							partialPending = true
							return appendRawTranscript(sw, p, head)
						}
						return nil
					}
					if partialPending {
						partialPending = false
						return appendRawTranscript(sw, p, ": "+tail+"\n")
					}
					if !typed {
						return nil
					}
					effortSleeps++
					if effortSleeps != 2 {
						return nil
					}
					typed = false
					return sw.writeTranscript(p, p.Session, effortSwitchLine("high", "saved as your default for new sessions"))
				}
			},
			wantOut: OutcomeSent,
			prompts: []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /effort high", "w1:p1 /runplan 0001"},
		},
		{
			name: "incomplete earlier /effort record matching wanted effort does not confirm this switch",
			setup: func(sw *sendWorld, p *simPane, deps *Deps) {
				older := effortSwitchLine("high", "this session only")
				head, tail, _ := strings.Cut(older, ": ")
				afterModel, partialPending, typed := false, false, false
				modelSleeps, effortSleeps := 0, 0
				sw.react = func(p *simPane, text string) error {
					if text == "/effort high" {
						typed = true
						return nil
					}
					if err := sw.realReact(p, text); err != nil {
						return err
					}
					if text == "/model opus" {
						afterModel = true
					}
					return nil
				}
				deps.Sleep = func(context.Context, time.Duration) error {
					if afterModel {
						modelSleeps++
						if modelSleeps == 2 {
							afterModel = false
							partialPending = true
							return appendRawTranscript(sw, p, head)
						}
						return nil
					}
					if partialPending {
						partialPending = false
						return appendRawTranscript(sw, p, ": "+tail+"\n")
					}
					if !typed {
						return nil
					}
					effortSleeps++
					if effortSleeps != 2 {
						return nil
					}
					typed = false
					return sw.writeTranscript(p, p.Session, effortSwitchLine("low", "saved as your default for new sessions"))
				}
			},
			wantOut: OutcomeSentThenFailed,
			wantRsn: NotSentEffortMismatch,
			wantSt:  StepEffort,
			prompts: []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /effort high"},
		},
		{
			name: "unterminated trailing line before /effort fails before typing /effort",
			setup: func(sw *sendWorld, p *simPane, deps *Deps) {
				afterModel := false
				modelSleeps := 0
				sw.react = func(p *simPane, text string) error {
					if err := sw.realReact(p, text); err != nil {
						return err
					}
					if text == "/model opus" {
						afterModel = true
					}
					return nil
				}
				deps.Sleep = func(context.Context, time.Duration) error {
					if !afterModel {
						return nil
					}
					modelSleeps++
					if modelSleeps == 2 {
						afterModel = false
						return appendRawTranscript(sw, p, `{"type":`)
					}
					return nil
				}
			},
			wantOut: OutcomeSentThenFailed,
			wantRsn: NotSentNoTranscript,
			wantSt:  StepModel,
			prompts: []string{"w1:p1 /clear", "w1:p1 /model opus"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sw := newSendWorld(t)
			sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "claude")
			deps := sw.finish()
			if c.react != nil {
				sw.react = func(p *simPane, text string) error { return c.react(sw, p, text) }
			}
			if c.setup != nil {
				c.setup(sw, sw.firstPane(), &deps)
			}
			sc := sw.sendContextOf(deps)
			rec := &spySendRecorder{}
			res := sc.sendCommandWith(context.Background(), runplanCmd(t), opusHigh, sendOptions{
				recorder:         rec,
				writer:           sc.writer,
				commandStartWait: chiefCommandStartWait,
				checkEffort:      true,
			})
			if res.Outcome != c.wantOut || res.Reason != c.wantRsn || res.Step != c.wantSt {
				t.Fatalf("result = %+v; want outcome=%v reason=%v step=%v", res, c.wantOut, c.wantRsn, c.wantSt)
			}
			if got := sw.rec.prompts(); !slices.Equal(got, c.prompts) {
				t.Errorf("prompts = %v; want %v", got, c.prompts)
			}
			wantEvents := []string{"begin", "typed:clear", "typed:model", "typed:effort", "typed:command", "end:command"}
			if c.wantOut != OutcomeSent {
				// A step whose wait failed is never reported as typed.
				wantEvents = []string{"begin", "typed:clear", "typed:model", "fail:" + c.wantSt.String()}
			}
			if !slices.Equal(rec.events, wantEvents) {
				t.Errorf("events = %v; want %v", rec.events, wantEvents)
			}
			if c.wantOut != OutcomeSent && rec.failConfirmed != StepModel {
				t.Errorf("failConfirmed = %v; want the model confirmed before the effort", rec.failConfirmed)
			}
		})
	}

	t.Run("chief sendCommand does not type /effort or record an effort prompt", func(t *testing.T) {
		sw := newSendWorld(t)
		sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "claude")
		deps := sw.finish()
		sc := sw.sendContextOf(deps)
		res := sc.sendCommand(context.Background(), runplanCmd(t), opusHigh)
		if res.Outcome != OutcomeSent {
			t.Fatalf("result = %+v; want sent", res)
		}
		wantPrompts := []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /runplan 0001"}
		if got := sw.rec.prompts(); !slices.Equal(got, wantPrompts) {
			t.Errorf("prompts = %v; want %v", got, wantPrompts)
		}
		starts, ends, err := sc.held.sendFiles()
		if err != nil || len(starts) != 1 || len(ends) != 1 {
			t.Fatalf("sendFiles = %v %v %v; want 1/1", starts, ends, err)
		}
		var start SendRecord
		if err := sc.held.store().read(sendPrefix+starts[0]+startSuffix, &start); err != nil {
			t.Fatal(err)
		}
		wantRecorded := []string{"/clear", "/model opus", "/runplan 0001"}
		if !slices.Equal(start.Prompts, wantRecorded) {
			t.Errorf("start.Prompts = %v; want %v", start.Prompts, wantRecorded)
		}
		var end sendEnd
		if err := sc.held.store().read(sendPrefix+starts[0]+endSuffix, &end); err != nil {
			t.Fatal(err)
		}
		if end.Step == nil || *end.Step != StepCommand.String() {
			t.Errorf("end.Step = %v; want %q", end.Step, StepCommand.String())
		}
	})

	t.Run("StepEffort round-trips through recordStepName and parseRecordStep", func(t *testing.T) {
		name, ok := recordStepName(StepEffort)
		if !ok || name != "effort" {
			t.Fatalf("recordStepName(StepEffort) = %q, %v; want effort, true", name, ok)
		}
		if got, ok := parseRecordStep(name); !ok || got != StepEffort {
			t.Errorf("parseRecordStep(%q) = %v, %v; want StepEffort, true", name, got, ok)
		}
	})
}

// TestSendOpenCodeEffortMatch checks OpenCode effort matching before /new and
// before the command after /new when checkEffort is enabled, and that chief's
// sendCommand ignores effort mismatches.
func TestSendOpenCodeEffortMatch(t *testing.T) {
	t.Parallel()
	makeRoute := func(t *testing.T, model, effort string) paneinput.Route {
		t.Helper()
		m, err := paneinput.ParseOpenCodeModel(model)
		if err != nil {
			t.Fatal(err)
		}
		e, err := paneinput.ParseOpenCodeEffort(effort)
		if err != nil {
			t.Fatal(err)
		}
		r, err := paneinput.NewOpenCodeRoute(m, e)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	const noEffortModel = "DeepSeek V4 Pro OpenCode Go"

	cases := []struct {
		name     string
		route    paneinput.Route
		initial  string
		afterNew string
		wantOut  ActionOutcome
		wantRsn  NotSentReason
		wantSt   SentStep
		prompts  []string
	}{
		{
			name:     "matching effort",
			route:    makeRoute(t, openCodeModel, "high"),
			initial:  "opencode-done.ansi",
			afterNew: "opencode-after-new.ansi",
			wantOut:  OutcomeSent,
			prompts:  []string{"w1:p1 /new", "w1:p1 /runpr 42"},
		},
		{
			name:    "mismatched effort before /new",
			route:   makeRoute(t, openCodeModel, "medium"),
			initial: "opencode-done.ansi",
			wantOut: OutcomeNotSent,
			wantRsn: NotSentEffortMismatch,
		},
		{
			name:     "effort changes after /new",
			route:    makeRoute(t, openCodeModel, "high"),
			initial:  "opencode-done.ansi",
			afterNew: "opencode-after-new-low",
			wantOut:  OutcomeSentThenFailed,
			wantRsn:  NotSentEffortMismatch,
			wantSt:   StepNew,
			prompts:  []string{"w1:p1 /new"},
		},
		{
			name:     "no-effort status line matches -",
			route:    makeRoute(t, noEffortModel, "-"),
			initial:  "opencode-model-no-effort.ansi",
			afterNew: "opencode-model-no-effort.ansi",
			wantOut:  OutcomeSent,
			prompts:  []string{"w1:p1 /new", "w1:p1 /runpr 42"},
		},
		{
			name:    "no-effort status line mismatches named effort",
			route:   makeRoute(t, noEffortModel, "high"),
			initial: "opencode-model-no-effort.ansi",
			wantOut: OutcomeNotSent,
			wantRsn: NotSentEffortMismatch,
		},
		{
			name:    "named-effort status line mismatches -",
			route:   makeRoute(t, openCodeModel, "-"),
			initial: "opencode-done.ansi",
			wantOut: OutcomeNotSent,
			wantRsn: NotSentEffortMismatch,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sw := newSendWorld(t)
			sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "opencode")
			sw.firstPane().screen = readScreenSample(t, c.initial)
			deps := sw.finish()
			if c.afterNew != "" {
				sw.react = func(p *simPane, text string) error {
					if text == "/new" {
						if c.afterNew == "opencode-after-new-low" {
							p.screen = strings.Replace(readScreenSample(t, "opencode-after-new.ansi"), "high", "low", 1)
						} else {
							p.screen = readScreenSample(t, c.afterNew)
						}
						return nil
					}
					return sw.realReact(p, text)
				}
			}
			sc := sw.sendContextOf(deps)
			rec := &spySendRecorder{}
			res := sc.sendCommandWith(context.Background(), runprCmd(t), c.route, sendOptions{
				recorder:         rec,
				writer:           sc.writer,
				commandStartWait: chiefCommandStartWait,
				checkEffort:      true,
			})
			if res.Outcome != c.wantOut || res.Reason != c.wantRsn || res.Step != c.wantSt {
				t.Fatalf("result = %+v; want outcome=%v reason=%v step=%v", res, c.wantOut, c.wantRsn, c.wantSt)
			}
			if got := sw.rec.prompts(); !slices.Equal(got, c.prompts) {
				t.Errorf("prompts = %v; want %v", got, c.prompts)
			}
		})
	}

	t.Run("chief sendCommand does not return NotSentEffortMismatch", func(t *testing.T) {
		sw := newSendWorld(t)
		sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "opencode")
		deps := sw.finish()
		sc := sw.sendContextOf(deps)
		// Route declares effort "medium" while opencode-done.ansi shows "high".
		res := sc.sendCommand(context.Background(), runprCmd(t), makeRoute(t, openCodeModel, "medium"))
		if res.Outcome != OutcomeSent || res.Reason != NotSentUnknown {
			t.Errorf("chief sendCommand = %+v; want sent without effort_mismatch", res)
		}
	})
}

// gateTest runs one send or relay in a round of a real staffJob, and holds the
// job at one moment: when the nth event of a kind comes after typed inputs.
type gateTest struct {
	*sendWorld
	job   *staffJob
	round context.Context
	event gateEvent
	typed int
	nth   int
	seen  int
	// cutsRead makes the read the hold comes in fail, as a canceled herdr call
	// does; otherwise it ends just in time.
	cutsRead bool
}

type gateEvent int

const (
	gateNever gateEvent = iota
	gateRead            // a screen is read
	gateSleep           // a wait begins
	gateInput           // herdr types an input
)

func newGateTest(t *testing.T, sw *sendWorld, event gateEvent, typed, nth int) *gateTest {
	t.Helper()
	g := &gateTest{sendWorld: sw, job: newStaffJob(longLimit), event: event, typed: typed, nth: nth}
	g.job.settle = 0
	round, err := g.job.proceed()
	if err != nil {
		t.Fatal(err)
	}
	g.round = round
	return g
}

// happens notes an event after typed inputs and holds the job at the one the
// test names.
func (g *gateTest) happens(event gateEvent, typed int) {
	if event != g.event || typed != g.typed {
		return
	}
	if g.seen++; g.seen == g.nth {
		g.job.hold()
	}
}

// watch reports the screen reads and waits of the first pane to happens; typed
// counts the inputs so far. Call it after finish.
func (g *gateTest) watch(deps *Deps, typed func() int) {
	p := g.firstPane()
	g.rec.replyFunc("herdr agent read "+p.Pane+" --source visible --lines 200 --format ansi", func() reply {
		g.happens(gateRead, typed())
		if g.cutsRead && g.round.Err() != nil {
			return reply{err: g.round.Err()}
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		return reply{out: []byte(p.screen)}
	})
	deps.Sleep = func(ctx context.Context, _ time.Duration) error {
		g.happens(gateSleep, typed())
		return ctx.Err()
	}
}

// input runs do, the herdr call of an input, and checks that a hold during it
// does not reach its context.
func (g *gateTest) input(ctx context.Context, typed int, do func() error) error {
	g.happens(gateInput, typed)
	if err := ctx.Err(); err != nil {
		g.t.Errorf("the herdr call of an input was canceled: %v", err)
	}
	return do()
}

// promptWriterFunc is a promptWriter that runs a function.
type promptWriterFunc func(ctx context.Context, target Agent, p paneinput.Prompt) error

func (f promptWriterFunc) Prompt(ctx context.Context, target Agent, p paneinput.Prompt) error {
	return f(ctx, target, p)
}

// refusingGate is a gate that lets no send begin.
type refusingGate struct{ sendGate }

func (refusingGate) beginSend(context.Context) bool { return false }

// waitingGate is a gate that runs a function while a send waits to begin.
type waitingGate struct {
	sendGate
	during func()
}

func (g waitingGate) beginSend(ctx context.Context) bool {
	g.during()
	return g.sendGate.beginSend(ctx)
}

// TestSendChecksAfterGate checks that a pane that stopped on a question while
// the gate waited is typed nothing.
func TestSendChecksAfterGate(t *testing.T) {
	t.Parallel()
	sw := newSendWorld(t)
	sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "claude")
	deps := sw.finish()
	sc := sw.sendContextOf(deps)
	job := newStaffJob(longLimit)
	job.settle = 0
	sc.gate = waitingGate{job, func() { sw.ask(sw.firstPane(), "claude-question-single.ansi") }}
	rec := &recordingRecorder{}
	res := sc.sendCommandWith(context.Background(), runprCmd(t), opus(t), sendOptions{recorder: rec, writer: sc.writer, commandStartWait: chiefCommandStartWait})
	if res.Outcome != OutcomeNotSent || res.Reason == NotSentHalted {
		t.Errorf("result = %+v, want not sent because of the pane", res)
	}
	if got := sw.rec.prompts(); len(got) != 0 || len(rec.calls) != 0 {
		t.Errorf("typed %q and recorded %v, want nothing", got, rec.calls)
	}
}

// TestSendHaltsBetweenInputs holds a send of three inputs at each moment it may
// be stopped. Before the start record nothing is sent or recorded; after it the
// herdr call in progress ends, nothing more is typed, and the recorder is told
// of no failure and no end.
func TestSendHaltsBetweenInputs(t *testing.T) {
	t.Parallel()
	inputs := []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /runpr 42"}
	for name, c := range map[string]struct {
		event      gateEvent
		typed, nth int
		cutsRead   bool
		refuse     bool
		sent       int // how many of inputs are typed
		calls      []string
		step       SentStep
	}{
		"not held":                         {event: gateNever, sent: 3, calls: []string{"begin", "typed", "typed", "typed", "end"}},
		"during the first check":           {event: gateRead, nth: 1, cutsRead: true},
		"right before the record":          {refuse: true},
		"during the first input":           {event: gateInput, nth: 1, sent: 1, calls: []string{"begin"}, step: StepClear},
		"after the first input confirmed":  {event: gateSleep, typed: 1, nth: 2, sent: 1, calls: []string{"begin", "typed"}, step: StepClear},
		"in the check before the second":   {event: gateRead, typed: 1, nth: 3, sent: 1, calls: []string{"begin", "typed"}, step: StepClear},
		"during the last input":            {event: gateInput, typed: 2, nth: 1, sent: 3, calls: []string{"begin", "typed", "typed"}, step: StepCommand},
		"while the last is confirmed":      {event: gateSleep, typed: 3, nth: 1, sent: 3, calls: []string{"begin", "typed", "typed"}, step: StepCommand},
		"in the read that confirms it all": {event: gateRead, typed: 3, nth: 1, sent: 3, calls: []string{"begin", "typed", "typed", "typed"}, step: StepCommand},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sw := newSendWorld(t)
			sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, "claude")
			deps := sw.finish()
			g := newGateTest(t, sw, c.event, c.typed, c.nth)
			g.cutsRead = c.cutsRead
			typed := func() int { return len(sw.rec.prompts()) }
			g.watch(&deps, typed)
			sc := sw.sendContextOf(deps)
			sc.gate = g.job
			if c.refuse {
				sc.gate = refusingGate{g.job}
			}
			rec := &recordingRecorder{}
			writer := promptWriterFunc(func(ctx context.Context, target Agent, p paneinput.Prompt) error {
				return g.input(ctx, typed(), func() error { return sc.writer.Prompt(ctx, target, p) })
			})
			res := sc.sendCommandWith(g.round, runprCmd(t), opus(t), sendOptions{recorder: rec, writer: writer, commandStartWait: chiefCommandStartWait})
			want := ActionResult{Outcome: OutcomeSentThenFailed, Reason: NotSentHalted, Step: c.step}
			switch {
			case c.event == gateNever && !c.refuse:
				want = ActionResult{Outcome: OutcomeSent}
			case c.sent == 0:
				want.Outcome = OutcomeNotSent
			}
			if res.Outcome != want.Outcome || res.Reason != want.Reason || res.Step != want.Step {
				t.Errorf("result = %+v; want %v, %v, step %v", res, want.Outcome, want.Reason, want.Step)
			}
			if got := sw.rec.prompts(); !slices.Equal(got, inputs[:c.sent]) {
				t.Errorf("typed %q, want %q", got, inputs[:c.sent])
			}
			if !slices.Equal(rec.calls, c.calls) {
				t.Errorf("recorder calls = %v, want %v", rec.calls, c.calls)
			}
		})
	}
}
