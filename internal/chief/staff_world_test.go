//go:build test

package chief

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// The processes of staffWorld: the staff pane's shell 800 and Claude Code
// 900, the tool's Bash 950 under it; the Claude Code worker's shell 810 and
// agent 910, with 960 a Bash under the worker; the OpenCode worker's shell
// 830 and agent 930.
const staffWorldPS = "    1     0\n  700     1\n  800   700\n  900   800\n  950   900\n  810   700\n  910   810\n  960   910\n  830   700\n  930   830\n"

// The parents the tool has when staff and when a worker calls it.
const (
	staffPPID  = 950
	workerPPID = 960
)

// staffPaneID is the staff pane of staffWorld.
const staffPaneID = "w1:p9"

// staffPR is the PR staffWorld's workflow runs on.
const staffPR = 42

// staffWorld is a send world whose worktree is a real repository on the
// branch feature, with the staff pane, a Claude Code worker, and an OpenCode
// worker in workspace w1. The tool runs under the staff pane unless a test
// changes ppid. Its clock moves only when the tool sleeps, and react and
// onSleep make the workers do what a test needs.
type staffWorld struct {
	*sendWorld
	tree, head string
	gitEnv     []string
	staff      *simPane
	claude     *simPane
	opencode   *simPane
	ppid       int64
	// ps is the process list; shells are panes with no agent.
	ps     string
	shells []fakePane

	clockMu sync.Mutex
	clock   time.Time

	// The PR as gh shows it; guarded by sendWorld.mu. extra are members
	// gh would not print for the fields asked, which the tool must ignore.
	state     string
	mergeable string
	prHead    string
	baseRef   string
	headRef   string
	cross     bool
	threads   []bool
	// threadNodes, when set, replaces the nodes made from threads.
	threadNodes string
	extra       map[string]any
	// viewErr and threadsErr make the reads fail.
	viewErr, threadsErr error
	// typed are the commands (not /clear, /model, /effort, /new) typed into
	// each pane, with the clock when each was typed.
	typed map[string][]staffTyped
	// onSleep runs at each sleep of the tool, after the clock moved by d,
	// with sendWorld.mu held.
	onSleep func(now time.Time, d time.Duration)
}

// staffTyped is one command typed into a pane.
type staffTyped struct {
	text string
	at   time.Time
}

// staffTemplate is the repository every staffWorld copies, made once: main
// holds the command definitions, the routing table, and the settings, and
// feature adds a task document on top of main, so its PR is a documents PR.
var staffTemplate struct {
	once      sync.Once
	root, dir string
	head      string
	err       error
}

// removeStaffTemplate removes the template; TestMain calls it.
func removeStaffTemplate() {
	if staffTemplate.root != "" {
		_ = os.RemoveAll(staffTemplate.root)
	}
}

// buildStaffTemplate makes staffTemplate's repository.
func buildStaffTemplate(routing []byte) (root, dir, head string, err error) {
	root, err = os.MkdirTemp("/tmp", "chief-staff-template-")
	if err != nil {
		return "", "", "", err
	}
	dir, home := filepath.Join(root, "repo"), filepath.Join(root, "home")
	for _, d := range []string{dir, home} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return root, "", "", err
		}
	}
	env := testEnv(home)
	git := func(args ...string) (string, error) {
		cmd := exec.Command(filepath.Join(testToolsDir, gitProgram), args...) //nolint:gosec // test setup runs the resolved git with the test's arguments
		cmd.Dir, cmd.Env = dir, env
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("git %v: %w: %s", args, err, out)
		}
		return string(out), nil
	}
	// Git starts its automatic maintenance in the background after a commit
	// or a fetch, and that run creates and removes objects/maintenance.lock;
	// copyTree could list the lock and then fail to read it. Turn it off.
	for _, args := range [][]string{
		{"init", "-q", "--template=", "-b", "main"},
		{"config", "commit.gpgSign", "false"},
		{"config", "gc.auto", "0"},
		{"config", "maintenance.auto", "false"},
	} {
		if _, err := git(args...); err != nil {
			return root, "", "", err
		}
	}
	for rel, content := range map[string]string{
		".claude/commands/_context.md": string(routing),
		staffFixprDef:                  "# fixpr\n",
		staffRunprDef:                  "# runpr\n",
		staffSettingsDef:               "{}\n",
	} {
		if err := writeTemplateFile(dir, rel, content); err != nil {
			return root, "", "", err
		}
	}
	for _, args := range [][]string{
		{"add", "-A"},
		{"commit", "-q", "-m", "main"},
		{"remote", "add", "origin", dir},
		{"config", "remote.origin.uploadpack", "git upload-pack"},
		{"fetch", "-q", "origin", "main"},
		{"switch", "-q", "-c", "feature"},
	} {
		if _, err := git(args...); err != nil {
			return root, "", "", err
		}
	}
	if err := writeTemplateFile(dir, "docs/tasks/0001_test_task/01_requirements.md", "# requirements\n"); err != nil {
		return root, "", "", err
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "docs"}} {
		if _, err := git(args...); err != nil {
			return root, "", "", err
		}
	}
	out, err := git("rev-parse", "HEAD")
	return root, dir, strings.TrimSpace(out), err
}

// writeTemplateFile writes content to rel under dir.
func writeTemplateFile(dir, rel, content string) error {
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o600)
}

// copyTree copies the files and directories under src to dst.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		data, err := os.ReadFile(path) //nolint:gosec // copies the test's own template
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
}

// newStaffWorld builds the world; finish builds its Deps.
func newStaffWorld(t *testing.T) *staffWorld {
	t.Helper()
	staffTemplate.once.Do(func() {
		staffTemplate.root, staffTemplate.dir, staffTemplate.head, staffTemplate.err = buildStaffTemplate(repoContext(t))
	})
	if staffTemplate.err != nil {
		t.Fatal(staffTemplate.err)
	}
	sw := newSendWorld(t)
	tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: "feature"}, "claude", "opencode")
	if err := copyTree(staffTemplate.dir, tree); err != nil {
		t.Fatal(err)
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env := testEnv(home)
	runGit(t, tree, env, "remote", "set-url", "origin", tree)
	head := staffTemplate.head
	sw.rec.passGit(tree, env)
	w := &staffWorld{
		sendWorld: sw, tree: tree, head: head, gitEnv: env, ppid: staffPPID, ps: staffWorldPS,
		clock: sw.now, state: "OPEN", mergeable: "MERGEABLE", prHead: head, baseRef: "main", headRef: "feature",
		typed: map[string][]staffTyped{},
	}
	w.claude, w.opencode = sw.byPane["w1:p1"], sw.byPane["w1:p2"]
	w.staff = &simPane{fakeAgent: fakeAgent{Pane: staffPaneID, Workspace: "w1", Kind: "claude", Status: "working", Dir: tree, Seq: 5, Session: sw.newSession()}}
	w.staff.screen = readScreenSample(t, "claude-working.ansi")
	sw.panes = append(sw.panes, w.staff)
	sw.byPane[w.staff.Pane] = w.staff
	return w
}

// runGit runs the test's git in dir with env and returns its output.
func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(filepath.Join(testToolsDir, gitProgram), args...) //nolint:gosec // test setup runs the resolved git with the test's arguments
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

// writeRepoFile writes content to rel under dir.
func writeRepoFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// now returns the world's clock.
func (w *staffWorld) now() time.Time {
	w.clockMu.Lock()
	defer w.clockMu.Unlock()
	return w.clock
}

// prView is gh's view of the PR as the world holds it now.
func (w *staffWorld) prView() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	v := map[string]any{
		"number": staffPR, "url": prURL, "state": w.state, "baseRefName": w.baseRef, "headRefOid": w.prHead,
		"headRefName": w.headRef, "isCrossRepository": w.cross, "mergeable": w.mergeable,
	}
	maps.Copy(v, w.extra)
	out, err := json.Marshal(v)
	if err != nil {
		w.t.Fatal(err)
	}
	return out
}

// fakePanes are the panes `herdr pane list` shows.
func (w *staffWorld) fakePanes() []fakePane {
	panes := []fakePane{{Pane: worldChiefPane, Tab: "wc:t1", Workspace: "wc", Dir: w.chiefTree, Agent: "claude"}}
	for _, p := range w.panes {
		panes = append(panes, fakePane{Pane: p.Pane, Tab: p.tab(), Workspace: p.Workspace, Dir: p.Dir, Agent: p.Kind})
	}
	return append(panes, w.shells...)
}

// finish builds the Deps the staff subcommands run with.
func (w *staffWorld) finish() Deps {
	w.t.Helper()
	deps := w.sendWorld.finish()
	prev := w.react
	w.react = func(p *simPane, text string) error {
		if !strings.HasPrefix(text, "/clear") && !strings.HasPrefix(text, "/model ") && !strings.HasPrefix(text, "/effort ") && text != "/new" {
			w.typed[p.Pane] = append(w.typed[p.Pane], staffTyped{text: text, at: w.now()})
		}
		return prev(p, text)
	}
	w.rec.reply(psProgram+" "+strings.Join(psArgs, " "), []byte(w.ps))
	w.rec.replyFunc("herdr pane list", func() reply {
		w.mu.Lock()
		defer w.mu.Unlock()
		return reply{out: paneListOutput(w.fakePanes())}
	})
	w.rec.reply("herdr pane process-info --pane "+staffPaneID, processInfoOutput(staffPaneID, 800, 900, 900))
	w.rec.reply("herdr pane process-info --pane w1:p1", processInfoOutput("w1:p1", 810, 910, 910))
	w.rec.reply("herdr pane process-info --pane w1:p2", processInfoOutput("w1:p2", 830, 930, 930))
	w.rec.replyFunc("gh pr view 42 --json "+staffPRFields, func() reply {
		w.mu.Lock()
		err := w.viewErr
		w.mu.Unlock()
		if err != nil {
			return reply{err: err}
		}
		return reply{out: w.prView()}
	})
	w.rec.replyFunc("gh "+strings.Join(threadsArgs(prNumber(w.t, "42"), ""), " "), func() reply {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.threadsErr != nil {
			return reply{err: w.threadsErr}
		}
		nodes := w.threadNodes
		if nodes == "" {
			nodes = threadNodes(w.threads...)
		}
		return reply{out: []byte(threadsAnswer(nodes, lastPage))}
	})
	deps.Env.WorkDir = w.tree
	deps.Env.PPID = w.ppid
	deps.Now = w.now
	deps.Sleep = func(ctx context.Context, d time.Duration) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		w.clockMu.Lock()
		w.clock = w.clock.Add(d)
		now := w.clock
		w.clockMu.Unlock()
		if w.onSleep != nil {
			w.mu.Lock()
			w.onSleep(now, d)
			w.mu.Unlock()
		}
		return nil
	}
	deps.parents = psParents(deps.Cmds)
	return deps
}

// finishAfter makes the pane's last command end, its pane idle again, d after
// it was typed, and then runs effect; it is an onSleep.
func (w *staffWorld) finishAfter(p *simPane, d time.Duration, effect func()) func(time.Time, time.Duration) {
	return func(now time.Time, _ time.Duration) {
		typed := w.typed[p.Pane]
		if p.Status != "working" || len(typed) == 0 || now.Sub(typed[len(typed)-1].at) < d {
			return
		}
		w.idle(p)
		if effect != nil {
			effect()
		}
	}
}

// finishAtPoll makes the pane's last command end at the n-th sleep of
// staffPollInterval after it was typed, and then runs effect: the wait for
// an assignment's end has then waited n polls. It is an onSleep.
func (w *staffWorld) finishAtPoll(p *simPane, n int, effect func()) func(time.Time, time.Duration) {
	polls := 0
	return func(_ time.Time, d time.Duration) {
		if p.Status != "working" || len(w.typed[p.Pane]) == 0 || d != staffPollInterval {
			return
		}
		if polls++; polls == n {
			w.idle(p)
			if effect != nil {
				effect()
			}
		}
	}
}

// idle makes p wait for input on its prompt screen; w.mu is held.
func (w *staffWorld) idle(p *simPane) {
	p.Status, p.Seq = "idle", p.Seq+1
	if p.Kind == "claude" {
		p.screen = readScreenSample(w.t, "claude-idle.ansi")
	} else {
		p.screen = readScreenSample(w.t, "opencode-done.ansi")
	}
}

// commit commits the edit on branch and moves origin/main to main, leaving
// the worktree on feature; a commit on feature moves the PR's head too.
func (w *staffWorld) commit(branch string, edit func()) {
	w.t.Helper()
	if branch != "feature" {
		runGit(w.t, w.tree, w.gitEnv, "switch", "-q", branch)
	}
	edit()
	runGit(w.t, w.tree, w.gitEnv, "add", "-A")
	runGit(w.t, w.tree, w.gitEnv, "commit", "-q", "-m", "edit")
	runGit(w.t, w.tree, w.gitEnv, "fetch", "-q", "origin", "main")
	if branch != "feature" {
		runGit(w.t, w.tree, w.gitEnv, "switch", "-q", "feature")
		return
	}
	head := strings.TrimSpace(runGit(w.t, w.tree, w.gitEnv, "rev-parse", "HEAD"))
	w.mu.Lock()
	w.head, w.prHead = head, head
	w.mu.Unlock()
}

// stateFiles returns every file and directory under the state directory,
// with each file's content.
func (w *staffWorld) stateFiles() map[string]string {
	w.t.Helper()
	files := map[string]string{}
	root := w.env.XDGStateHome
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			files[rel+"/"] = ""
			return nil
		}
		data, err := os.ReadFile(path)
		files[rel] = string(data)
		return err
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return files
}

// start runs staff-start for PR 42 and requires it to start.
func (w *staffWorld) start(deps Deps) {
	w.t.Helper()
	out, err := StaffStart(context.Background(), deps, prNumber(w.t, "42"))
	if err != nil || !out.Started {
		w.t.Fatalf("StaffStart = %+v, %v; want started", out, err)
	}
}

// records returns the worktree's records.
func (w *staffWorld) records(deps Deps) WorkspaceRecords {
	w.t.Helper()
	r, ok, err := deps.Store.existingRecords(mustTree(w.t, deps, w.tree))
	if err != nil || !ok {
		w.t.Fatalf("records: %v, %v", ok, err)
	}
	return r
}

// mustTree returns the worktree of dir.
func mustTree(t *testing.T, deps Deps, dir string) Worktree {
	t.Helper()
	tree, err := CanonicalWorktree(context.Background(), deps.Cmds, dir)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}
