//go:build test

package chief

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// simPane is one agent pane of the simulated Herdr: its agent as Herdr
// reports it and the screen it shows now.
type simPane struct {
	fakeAgent
	screen string
	// ran is a command the pane's first session ran before the test, such as
	// "/mkarch 0001"; finish records it as the session's human input.
	ran string
}

// sendWorld is a world whose task panes change when chief types into them,
// as the real agents did while sampling: /clear gives a Claude Code pane a
// new session, /model writes its record to the new session's transcript,
// /new shows OpenCode's new-session screen, and a command makes the agent
// work. A test changes react to make one of these go wrong.
type sendWorld struct {
	*world
	mu       sync.Mutex
	panes    []*simPane
	byPane   map[string]*simPane
	config   string
	sessions int
	// react is what typing text into p does.
	react func(p *simPane, text string) error
	// keyReact is what pressing key in p does.
	keyReact func(p *simPane, key string) error
}

// sessionPrefix makes the session IDs of the simulated Claude Code panes.
const sessionPrefix = "00000000-0000-4000-8000-1000000000"

func newSendWorld(t *testing.T) *sendWorld {
	t.Helper()
	w := newWorld(t)
	sw := &sendWorld{world: w, byPane: map[string]*simPane{}, config: filepath.Join(filepath.Dir(w.chiefTree), "claude")}
	w.env.ClaudeConfigDir = sw.config
	sw.react = sw.realReact
	sw.keyReact = sw.realKeyReact
	return sw
}

// realKeyReact is what the sampled agents did with an option's number key on
// a question: they answered it and worked on.
func (sw *sendWorld) realKeyReact(p *simPane, _ string) error {
	p.Status, p.Seq = "working", p.Seq+1
	if p.Kind == "claude" {
		p.screen = readScreenSample(sw.t, "claude-working.ansi")
	} else {
		// No working OpenCode screen was sampled; its prompt screen stands
		// for the question gone.
		p.screen = readScreenSample(sw.t, "opencode-done.ansi")
	}
	return nil
}

// ask makes pane p show the question of a screen sample, blocked on it.
func (sw *sendWorld) ask(p *simPane, sample string) {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	p.Status, p.Seq, p.screen = "blocked", p.Seq+1, readScreenSample(sw.t, sample)
}

// addTask adds a task workspace with one pane of each kind given ("claude",
// "opencode"), idle on its prompt, and returns its worktree.
func (sw *sendWorld) addTask(ws fakeWorkspace, kinds ...string) string {
	sw.t.Helper()
	tree := sw.addTree(ws)
	for i, kind := range kinds {
		p := &simPane{fakeAgent: fakeAgent{Pane: fmt.Sprintf("%s:p%d", ws.ID, i+1), Workspace: ws.ID, Kind: kind, Status: "idle", Dir: tree, Seq: 10}}
		switch kind {
		case "claude":
			p.Session = sw.newSession()
			p.screen = readScreenSample(sw.t, "claude-idle.ansi")
		default:
			p.screen = readScreenSample(sw.t, "opencode-done.ansi")
		}
		sw.panes = append(sw.panes, p)
		sw.byPane[p.Pane] = p
		sw.agents = append(sw.agents, p.fakeAgent)
	}
	return tree
}

// newSession returns a new session ID.
func (sw *sendWorld) newSession() string {
	sw.sessions++
	id := fmt.Sprintf("%s%02d", sessionPrefix, sw.sessions)
	return id
}

// transcript returns the path of a pane's transcript for session.
func (sw *sendWorld) transcript(p *simPane, session string) string {
	return filepath.Join(sw.config, "projects", strings.NewReplacer("/", "-", ".", "-").Replace(p.Dir), session+".jsonl")
}

// writeTranscript appends lines to the transcript of a pane's session.
func (sw *sendWorld) writeTranscript(p *simPane, session string, lines ...string) error {
	path := sw.transcript(p, session)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for _, l := range lines {
		if _, err := f.WriteString(l + "\n"); err != nil {
			return err
		}
	}
	return nil
}

// modeLine is the first line of a new transcript.
func modeLine(session string) string {
	return fmt.Sprintf(`{"type":"mode","mode":"normal","sessionId":%q}`, session)
}

// switchLine is the transcript record of /model to the display name shown.
func switchLine(shown string) string {
	return fmt.Sprintf(`{"type":"user","message":{"role":"user","content":"<local-command-stdout>Set model to `+"`%s`"+` and saved as your default for new sessions</local-command-stdout>"}}`, shown)
}

// effortSwitchLine is the transcript record of /effort to level with note.
func effortSwitchLine(level, note string) string {
	return fmt.Sprintf(`{"type":"user","message":{"role":"user","content":"<local-command-stdout>Set effort level to %s (%s): Sample description</local-command-stdout>"}}`, level, note)
}

// commandLine is the transcript record of a custom command the human typed,
// in the sampled form.
func commandLine(command string) string {
	name, args, _ := strings.Cut(strings.TrimPrefix(command, "/"), " ")
	content := fmt.Sprintf("<command-message>%s</command-message>\n<command-name>/%s</command-name>\n<command-args>%s</command-args>", name, name, args)
	return fmt.Sprintf(`{"type":"user","origin":{"kind":"human"},"turnOrigin":"human","message":{"role":"user","content":%q}}`, content)
}

// typedLine is the transcript record of free text the human typed.
func typedLine(text string) string {
	return fmt.Sprintf(`{"type":"user","origin":{"kind":"human"},"promptSource":"typed","turnOrigin":"human","message":{"role":"user","content":%q}}`, text)
}

// answerLine is the transcript record of a finished response of the main
// session whose one text part is text, in the sampled form.
func answerLine(id, text string) string {
	return fmt.Sprintf(`{"type":"assistant","isSidechain":false,"message":{"id":%q,"model":"claude-opus-5-5","stop_reason":"end_turn","content":[{"type":"text","text":%q}]}}`, id, text)
}

// prRecordLine is the transcript record Claude Code writes for a PR of the
// test repository the session made or worked on, in the sampled form.
func prRecordLine(pr int) string {
	return fmt.Sprintf(`{"type":"pr-link","prNumber":%d,"prUrl":"https://github.com/owner/yt2column/pull/%d","prRepository":"owner/yt2column"}`, pr, pr)
}

// prURLRecordLine is the transcript record Claude Code writes for the PR with
// this number and URL of the repository owner/repo (that of openPRJSON), in
// the sampled form.
func prURLRecordLine(pr int, url string) string {
	return fmt.Sprintf(`{"type":"pr-link","prNumber":%d,"prUrl":%q,"prRepository":"owner/repo"}`, pr, url)
}

// appendTranscript appends lines to the transcript of a pane's current
// session.
func (sw *sendWorld) appendTranscript(p *simPane, lines ...string) {
	sw.t.Helper()
	if err := sw.writeTranscript(p, p.Session, lines...); err != nil {
		sw.t.Fatal(err)
	}
}

// setTranscript replaces the transcript of a pane's current session with
// its first line followed by lines.
func (sw *sendWorld) setTranscript(p *simPane, lines ...string) {
	sw.t.Helper()
	if err := os.Remove(sw.transcript(p, p.Session)); err != nil && !os.IsNotExist(err) {
		sw.t.Fatal(err)
	}
	if err := sw.writeTranscript(p, p.Session, append([]string{modeLine(p.Session)}, lines...)...); err != nil {
		sw.t.Fatal(err)
	}
}

// modelNames are the display names /model reported in the samples.
var modelNames = map[string]string{"opus": "Opus 5.5", "sonnet": "Sonnet 5.5"}

// realReact is what the sampled agents did with each input.
func (sw *sendWorld) realReact(p *simPane, text string) error {
	switch {
	case p.Kind == "claude" && text == "/clear":
		p.Session = sw.newSession()
		p.screen = readScreenSample(sw.t, "claude-after-clear.ansi")
		return sw.writeTranscript(p, p.Session, modeLine(p.Session))
	case p.Kind == "claude" && strings.HasPrefix(text, "/model "):
		p.screen = readScreenSample(sw.t, "claude-after-model.ansi")
		return sw.writeTranscript(p, p.Session, switchLine(modelNames[strings.TrimPrefix(text, "/model ")]))
	case p.Kind == "claude" && strings.HasPrefix(text, "/effort "):
		level := strings.TrimPrefix(text, "/effort ")
		return sw.writeTranscript(p, p.Session, effortSwitchLine(level, "saved as your default for new sessions"))
	case p.Kind == "opencode" && text == "/new":
		p.screen = readScreenSample(sw.t, "opencode-after-new.ansi")
		return nil
	default:
		p.Status, p.Seq = "working", p.Seq+1
		if p.Kind == "claude" {
			p.screen = readScreenSample(sw.t, "claude-working.ansi")
			return sw.writeTranscript(p, p.Session, commandLine(text))
		}
		return nil
	}
}

// firstPane returns the first pane of workspace w1.
func (sw *sendWorld) firstPane() *simPane {
	sw.t.Helper()
	p, ok := sw.byPane["w1:p1"]
	if !ok {
		sw.t.Fatal("no pane w1:p1")
	}
	return p
}

// servePane sets the replies of a pane's screen and agent reads, read from
// the pane as it is when read.
func (sw *sendWorld) servePane(p *simPane) {
	for _, src := range []string{"visible", "recent"} {
		sw.rec.replyFunc("herdr agent read "+p.Pane+" --source "+src+" --lines 200 --format ansi", func() reply {
			sw.mu.Lock()
			defer sw.mu.Unlock()
			return reply{out: []byte(p.screen)}
		})
	}
	sw.rec.replyFunc("herdr agent get "+p.Pane, func() reply {
		sw.mu.Lock()
		defer sw.mu.Unlock()
		return reply{out: agentGetOutput(p.fakeAgent)}
	})
}

// finish sets the replies: the Herdr reads come from the panes as they are
// when read, a prompt changes its pane through react, and the transcripts of
// the panes' first sessions exist.
func (sw *sendWorld) finish() Deps {
	sw.t.Helper()
	deps := sw.world.finish()
	for _, p := range sw.panes {
		if p.Kind == "claude" {
			lines := []string{modeLine(p.Session)}
			if p.ran != "" {
				lines = append(lines, commandLine(p.ran))
			}
			if err := sw.writeTranscript(p, p.Session, lines...); err != nil {
				sw.t.Fatal(err)
			}
		}
		sw.servePane(p)
	}
	sw.rec.replyFunc("herdr agent list", func() reply {
		sw.mu.Lock()
		defer sw.mu.Unlock()
		agents := []fakeAgent{sw.chief}
		for _, p := range sw.panes {
			agents = append(agents, p.fakeAgent)
		}
		return reply{out: agentListOutput(agents)}
	})
	sw.rec.replyFunc("herdr tab list", func() reply {
		sw.mu.Lock()
		defer sw.mu.Unlock()
		agents := []fakeAgent{sw.chief}
		for _, p := range sw.panes {
			agents = append(agents, p.fakeAgent)
		}
		return reply{out: tabListOutput(agents)}
	})
	sw.rec.onPrompt = func(pane, text string) error {
		sw.mu.Lock()
		defer sw.mu.Unlock()
		p, ok := sw.byPane[pane]
		if !ok {
			sw.t.Errorf("a prompt went to %s, which is no task pane", pane)
			return errNoReply
		}
		return sw.react(p, text)
	}
	sw.rec.onKeys = func(pane, key string) error {
		sw.mu.Lock()
		defer sw.mu.Unlock()
		p, ok := sw.byPane[pane]
		if !ok {
			sw.t.Errorf("a key went to %s, which is no task pane", pane)
			return errNoReply
		}
		return sw.keyReact(p, key)
	}
	deps.Sleep = func(context.Context, time.Duration) error { return nil }
	return deps
}

// TestSimConflictAutoSend simulates multiple tick rounds for a conflicting
// PR: round 1 keeps the pane report and sends strictly /clear, /model opus,
// and /mergemain 50; round 2 after the pane becomes idle at the same head
// does not resend and shows ConflictUnresolved; round 3 after the PR head
// changes resends for the new head.
func TestSimConflictAutoSend(t *testing.T) {
	t.Parallel()
	cw := newConflictWorld(t)
	cw.appendTranscript(cw.firstPane(), prURLRecordLine(50, "https://github.com/o/r/pull/50"), answerLine("m1", "PR 50 summary"))

	// Round 1: automatic /mergemain send on headA.
	r1 := cw.tick()
	want1 := []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /mergemain 50"}
	if got := cw.rec.prompts(); !slices.Equal(got, want1) {
		t.Fatalf("round 1 prompts = %q, want %q", got, want1)
	}
	if len(r1.ConflictSends) != 1 || r1.ConflictSends[0].Action == nil || r1.ConflictSends[0].Action.Outcome != OutcomeSent {
		t.Fatalf("round 1 ConflictSends = %+v, want sent", r1.ConflictSends)
	}
	if row := rowOf(t, r1.Snapshot, "ws"); row.State != StateRunning || row.Position.Progress != ProgressResolving {
		t.Errorf("round 1 row = %+v, want StateRunning/ProgressResolving", row)
	}
	records, err := cw.store.Records(Worktree{path: cw.tree})
	if err != nil {
		t.Fatal(err)
	}
	if rec, ok, err := records.keptPaneReport(50, conflictTestHeadA); err != nil || !ok || rec.Text != "PR 50 summary" {
		t.Errorf("round 1 keptPaneReport = %+v, %v, %v; want kept report", rec, ok, err)
	}

	// Pane finishes running /mergemain 50, PR still conflicting at headA.
	cw.firstPane().Status = "idle"
	cw.firstPane().screen = readScreenSample(t, "claude-idle.ansi")

	// Round 2: same head -> no resend, row becomes ConflictUnresolved.
	r2 := cw.tick()
	if got := cw.rec.prompts(); !slices.Equal(got, want1) {
		t.Fatalf("round 2 prompts = %q, want unchanged %q", got, want1)
	}
	if len(r2.ConflictSends) != 0 {
		t.Errorf("round 2 ConflictSends = %+v, want empty", r2.ConflictSends)
	}
	if row := rowOf(t, r2.Snapshot, "ws"); row.State != StateConflict || row.Conflict != ConflictUnresolved || row.Position.Progress != ProgressConflictUnresolved {
		t.Errorf("round 2 row = %+v, want StateConflict/ConflictUnresolved/ProgressConflictUnresolved", row)
	}

	// PR head and local HEAD advance to headB, still conflicting.
	cw.git(cw.tree, "rev-parse HEAD", conflictTestHeadB+"\n")
	cw.rec.replyIn(cw.tree, "gh pr list --head "+taskBranch+" --state open --json "+prListFields,
		[]byte(prListEntryJSON(taskBranch, 50, "Conflict PR", conflictTestHeadB, "CONFLICTING", mainBranch, false)))

	// Round 3: new head -> resends /clear, /model opus, /mergemain 50.
	r3 := cw.tick()
	want3 := append(slices.Clone(want1), want1...)
	if got := cw.rec.prompts(); !slices.Equal(got, want3) {
		t.Fatalf("round 3 prompts = %q, want %q", got, want3)
	}
	if len(r3.ConflictSends) != 1 || r3.ConflictSends[0].Head.String() != conflictTestHeadB || r3.ConflictSends[0].Action == nil || r3.ConflictSends[0].Action.Outcome != OutcomeSent {
		t.Fatalf("round 3 ConflictSends = %+v, want sent for %s", r3.ConflictSends, conflictTestHeadB)
	}
	if row := rowOf(t, r3.Snapshot, "ws"); row.State != StateRunning || row.Position.Progress != ProgressResolving {
		t.Errorf("round 3 row = %+v, want StateRunning/ProgressResolving", row)
	}
}
