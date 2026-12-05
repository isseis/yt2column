//go:build test && unix

package chief

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/fixprroute"
	"github.com/isseis/yt2column/internal/planmarker"
)

// fixprTestRoute returns the route of the row of class in the repository's routing
// table.
func fixprTestRoute(t *testing.T, class fixprroute.Class) (paneinput.Route, paneinput.RouteKey) {
	t.Helper()
	routing, err := ParseRouting(repoContext(t))
	if err != nil {
		t.Fatal(err)
	}
	key, ok := fixprRoute(class)
	if !ok {
		t.Fatalf("class %q has no route key", class.String())
	}
	route, err := routing.Route(key)
	if err != nil {
		t.Fatal(err)
	}
	return route, key
}

// holdingReading returns a reading of PR 42 for which every condition of a
// send holds, with the route of ClassHigh.
func holdingReading(t *testing.T) FixprReading {
	t.Helper()
	route, key := fixprTestRoute(t, fixprroute.ClassHigh)
	return FixprReading{
		PR:            42,
		Head:          fixprTestCommit(t, "a"),
		Main:          fixprTestCommit(t, "b"),
		Class:         fixprroute.ClassHigh,
		Row:           "fixpr-high",
		route:         route,
		key:           key,
		routeOK:       true,
		definition:    mergemainDefSame,
		workTreeClean: true,
		Threads:       2,
	}
}

// claudePane returns a Claude Code agent working in the worktree dir.
func claudePane(pane, dir string) Agent {
	return Agent{Pane: testPane(pane), Kind: paneinput.AgentClaudeCode, Dir: dir}
}

// testPane returns the pane ID s.
func testPane(s string) PaneID {
	id, err := ParsePaneID(s)
	if err != nil {
		panic(err)
	}
	return id
}

// holdingPanes returns the pane facts for which a send is allowed, with one
// Claude Code pane in dir (the test makes the worktree its own directory).
func holdingPanes(t *testing.T) fixprPaneFacts {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return fixprPaneFacts{workspace: dir, awaitingReview: true, ws: TaskWorkspace{Worktree: dir, Agents: []Agent{claudePane("w1:p1", dir)}}}
}

// TestFixprProposal checks that the command is made only when every condition
// of the design's table holds, and that each unmet condition is named.
func TestFixprProposal(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		edit    func(*FixprReading, *fixprPaneFacts)
		reasons []string
	}{
		"all conditions hold": {func(*FixprReading, *fixprPaneFacts) {}, nil},
		"no class": {func(r *FixprReading, _ *fixprPaneFacts) {
			r.Class, r.Row, r.routeOK, r.Undecided = fixprroute.ClassUnknown, "", false, fixprroute.UndecidedHeadMismatch
		}, []string{"head_mismatch"}},
		"fetch failed, definitions not compared": {func(r *FixprReading, _ *fixprPaneFacts) {
			r.Class, r.Row, r.routeOK, r.Undecided = fixprroute.ClassUnknown, "", false, fixprroute.UndecidedFetch
			r.Head, r.Main, r.definition, r.definitionCompared = CommitID{}, CommitID{}, mergemainDefMissing, false
		}, []string{"fetch_failed"}},
		"no class, definitions compared and unreadable": {func(r *FixprReading, _ *fixprPaneFacts) {
			r.Class, r.Row, r.routeOK, r.Undecided = fixprroute.ClassUnknown, "", false, fixprroute.UndecidedHeadMismatch
			r.definition, r.definitionCompared = mergemainDefMissing, true
		}, []string{"head_mismatch", conflictReasonDefinitionMissing}},
		"route unreadable":    {func(r *FixprReading, _ *fixprPaneFacts) { r.routeOK = false }, []string{fixprReasonRouteUnreadable}},
		"definition differs":  {func(r *FixprReading, _ *fixprPaneFacts) { r.definition = mergemainDefDiffers }, []string{conflictReasonDefinitionDiffers}},
		"definition missing":  {func(r *FixprReading, _ *fixprPaneFacts) { r.definition = mergemainDefMissing }, []string{conflictReasonDefinitionMissing}},
		"work tree changed":   {func(r *FixprReading, _ *fixprPaneFacts) { r.workTreeClean = false }, []string{fixprReasonWorkTreeDirty}},
		"threads unreadable":  {func(r *FixprReading, _ *fixprPaneFacts) { r.ThreadsErr = "offline" }, []string{fixprReasonThreadsUnreadable}},
		"no unresolved":       {func(r *FixprReading, _ *fixprPaneFacts) { r.Threads = 0 }, []string{fixprReasonNoUnresolvedThreads}},
		"not awaiting review": {func(_ *FixprReading, p *fixprPaneFacts) { p.awaitingReview = false }, []string{fixprReasonNotAwaitingReview}},
		"no pane":             {func(_ *FixprReading, p *fixprPaneFacts) { p.ws.Agents = nil }, []string{fixprReasonNoSinglePane}},
		"two panes": {func(_ *FixprReading, p *fixprPaneFacts) {
			p.ws.Agents = append(p.ws.Agents, claudePane("w1:p2", p.ws.Worktree))
		}, []string{fixprReasonNoSinglePane}},
		"stopped": {func(_ *FixprReading, p *fixprPaneFacts) { p.stopped = true }, []string{fixprReasonStopped}},
		"several": {func(r *FixprReading, p *fixprPaneFacts) {
			r.definition, p.stopped = mergemainDefDiffers, true
		}, []string{conflictReasonDefinitionDiffers, fixprReasonStopped}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, p := holdingReading(t), holdingPanes(t)
			tc.edit(&r, &p)
			got := r.propose(p)
			if !equalStrings(got.Reasons, tc.reasons) {
				t.Errorf("reasons = %v, want %v", got.Reasons, tc.reasons)
			}
			if (got.Command != nil) != (len(tc.reasons) == 0) {
				t.Errorf("command = %v with reasons %v", got.Command, got.Reasons)
			}
			if got.Command != nil {
				if text, _ := got.Command.Text(); text != "/fixpr 42" || got.Text != "/fixpr 42" || got.Command.Route() != paneinput.RouteFixprHigh {
					t.Errorf("command = %q on route %d", text, got.Command.Route())
				}
			}
		})
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestFixprItemIDFollowsItsElements checks that the item ID changes with each
// of the seven values that decide what a send would do, and with none of the
// unresolved-thread count.
func TestFixprItemIDFollowsItsElements(t *testing.T) {
	t.Parallel()
	base := func() (FixprReading, fixprPaneFacts) { return holdingReading(t), holdingPanes(t) }
	r0, p0 := base()
	want := r0.propose(p0).ID
	if want == "" {
		t.Fatal("the proposal has no ID")
	}
	changed := map[string]func(*FixprReading, *fixprPaneFacts){
		"workspace": func(_ *FixprReading, p *fixprPaneFacts) { p.workspace += "x" },
		"PR":        func(r *FixprReading, _ *fixprPaneFacts) { r.PR = 43 },
		"head":      func(r *FixprReading, _ *fixprPaneFacts) { r.Head = fixprTestCommit(t, "c") },
		"class": func(r *FixprReading, _ *fixprPaneFacts) {
			route, key := fixprTestRoute(t, fixprroute.ClassDocuments)
			r.Class, r.route, r.key = fixprroute.ClassDocuments, route, key
		},
		"model alone": func(r *FixprReading, _ *fixprPaneFacts) {
			route, err := paneinput.NewClaudeRoute(paneinput.ClaudeModelSonnet, paneinput.ClaudeEffortMedium)
			if err != nil {
				t.Fatal(err)
			}
			r.route = route
		},
		"agent alone": func(r *FixprReading, p *fixprPaneFacts) {
			// An OpenCode route whose model text equals the Claude route's
			// ("opus"), on a pane with the Claude pane's ID and directory:
			// only the agent differs.
			model, err := paneinput.ParseOpenCodeModel("opus")
			if err != nil {
				t.Fatal(err)
			}
			effort, err := paneinput.ParseOpenCodeEffort("high")
			if err != nil {
				t.Fatal(err)
			}
			route, err := paneinput.NewOpenCodeRoute(model, effort)
			if err != nil {
				t.Fatal(err)
			}
			r.route = route
			p.ws.Agents = []Agent{{Pane: testPane("w1:p1"), Kind: paneinput.AgentOpenCode, Dir: p.ws.Worktree}}
		},
		"pane":              func(_ *FixprReading, p *fixprPaneFacts) { p.ws.Agents[0].Pane = testPane("w1:p9") },
		"conversation lost": func(_ *FixprReading, p *fixprPaneFacts) { p.laterInput = LaterInputAfter },
	}
	for name, edit := range changed {
		r, p := base()
		// The panes and the workspace use one directory so the pane is a target.
		p.workspace, p.ws = p0.workspace, p0.ws
		p.ws.Agents = []Agent{claudePane("w1:p1", p0.ws.Worktree)}
		edit(&r, &p)
		if got := r.propose(p).ID; got == want {
			t.Errorf("changing the %s left the item ID unchanged", name)
		}
	}
	r, p := base()
	p.workspace, p.ws = p0.workspace, p0.ws
	r.Threads = 9
	if got := r.propose(p).ID; got != want {
		t.Error("the number of unresolved threads changed the item ID")
	}
}

// TestFixprConversationLost checks that only a Claude Code route warns, and
// only for the input the conflict item warns for.
func TestFixprConversationLost(t *testing.T) {
	t.Parallel()
	for input, want := range map[LaterInput]bool{
		LaterInputNone: false, LaterInputNoTaskEmpty: false, LaterInputAfter: true, LaterInputNoTaskInput: true,
	} {
		r, p := holdingReading(t), holdingPanes(t)
		p.laterInput = input
		if got := r.propose(p).ConversationLost; got != want {
			t.Errorf("later input %d: ConversationLost = %t, want %t", input, got, want)
		}
	}
	// An OpenCode route never loses a conversation by a /clear.
	r, p := holdingReading(t), holdingPanes(t)
	route, key := fixprTestRoute(t, fixprroute.ClassLow)
	r.Class, r.route, r.key = fixprroute.ClassLow, route, key
	p.ws.Agents = []Agent{{Pane: testPane("w1:p1"), Kind: paneinput.AgentOpenCode, Dir: p.ws.Worktree}}
	p.laterInput = LaterInputAfter
	if got := r.propose(p); got.ConversationLost || got.Agent != paneinput.AgentOpenCode {
		t.Errorf("proposal = %+v, want an OpenCode proposal that loses no conversation", got)
	}
}

// TestWorkTreeUnchanged checks that only a clean worktree whose index lists
// plain entries only is unchanged: a status change, an untracked file, the
// skip-worktree and assume-unchanged flags, a malformed listing, and a failed
// read each count as a change.
func TestWorkTreeUnchanged(t *testing.T) {
	t.Parallel()
	const status, files = "git status --porcelain --untracked-files=all", "git ls-files -v -z"
	cases := map[string]struct {
		status, files string
		statusErr     error
		filesErr      error
		want          bool
	}{
		"clean":               {"", "H a.go\x00H b.go\x00", nil, nil, true},
		"no tracked file":     {"", "", nil, nil, true},
		"modified":            {" M a.go\n", "H a.go\x00", nil, nil, false},
		"untracked":           {"?? x\n", "H a.go\x00", nil, nil, false},
		"skip-worktree":       {"", "H a.go\x00S b.go\x00", nil, nil, false},
		"assume-unchanged":    {"", "h a.go\x00", nil, nil, false},
		"unmerged":            {"", "M a.go\x00", nil, nil, false},
		"no tag":              {"", "a.go\x00", nil, nil, false},
		"status fails":        {"", "H a.go\x00", errors.New("x"), nil, false},
		"index listing fails": {"", "", nil, errors.New("x"), false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec := newRecorder(t)
			rec.reply(status, []byte(tc.status))
			rec.reply(files, []byte(tc.files))
			if tc.statusErr != nil {
				rec.fail(status, tc.statusErr)
			}
			if tc.filesErr != nil {
				rec.fail(files, tc.filesErr)
			}
			cmds := rec.commands(nil)
			if got := workTreeUnchanged(context.Background(), NewGitReader(cmds), cmds, "/work/tree"); got != tc.want {
				t.Errorf("workTreeUnchanged = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestCompareDefinitions checks that the definitions are the same only when
// every path reads at both revisions with equal bytes, and that an unreadable
// path wins over a difference.
func TestCompareDefinitions(t *testing.T) {
	t.Parallel()
	read := func(t *testing.T, files map[string]string) mergemainDefState {
		rec := newRecorder(t)
		for line, content := range files {
			if content == "!" {
				rec.fail(line, errors.New("no such path"))
				continue
			}
			rec.reply(line, []byte(content))
		}
		return compareDefinitions(context.Background(), NewTasks(rec.commands(nil)), "/work/tree", "H", "C", "a.md", "b.md")
	}
	cases := map[string]struct {
		files map[string]string
		want  mergemainDefState
	}{
		"same":                      {map[string]string{"git show H:a.md": "1", "git show C:a.md": "1", "git show H:b.md": "2", "git show C:b.md": "2"}, mergemainDefSame},
		"the second differs":        {map[string]string{"git show H:a.md": "1", "git show C:a.md": "1", "git show H:b.md": "2", "git show C:b.md": "3"}, mergemainDefDiffers},
		"missing at the head":       {map[string]string{"git show H:a.md": "!", "git show C:a.md": "1", "git show H:b.md": "2", "git show C:b.md": "2"}, mergemainDefMissing},
		"missing wins a difference": {map[string]string{"git show H:a.md": "1", "git show C:a.md": "2", "git show H:b.md": "2", "git show C:b.md": "!"}, mergemainDefMissing},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := read(t, tc.files); got != tc.want {
				t.Errorf("state = %d, want %d", got, tc.want)
			}
		})
	}
}

// splitRunner runs git through the real runner and answers gh with ghReply, so
// a test classifies a PR against a real repository without the network.
type splitRunner struct {
	real    cmdrunner.Runner
	ghReply func(args []string) ([]byte, error)
}

func (s splitRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name == ghProgram {
		return s.ghReply(args)
	}
	return s.real.Run(ctx, name, args...)
}

// TestFixprRoutingAgainstARepository decides the class of a documents PR in a
// real repository with a real origin and checks everything readFixpr reads:
// the class, H and C, the route read from C, the equal definitions, the clean
// worktree, and the threads; then edits the worktree's command definition and
// checks that the definitions differ, and edits a tracked file the index
// hides, which is a change.
func TestFixprRoutingAgainstARepository(t *testing.T) {
	repo := newTestRepo(t)
	repo.Write(".claude/commands/_context.md", string(repoContext(t)))
	repo.Write(".claude/commands/fixpr.md", "# fixpr\n")
	repo.Write(".claude/commands/runpr.md", "# runpr\n")
	repo.CommitAll("commands")
	// origin is the repository itself, so a fetch of main needs no network and
	// leaves refs/remotes/origin/main at the commit main is at now.
	repo.Git("remote", "add", "origin", repo.Dir)
	repo.Git("config", "remote.origin.uploadpack", "git upload-pack")
	repo.Git("fetch", "-q", "origin", "main")
	branch := "user/0143-fixpr-routing-01"
	repo.Git("switch", "-q", "-c", branch)
	repo.Write("docs/tasks/0143_fixpr_routing/01_requirements.md", "# requirements\n")
	head := repo.CommitAll("docs")
	const url = "https://github.com/owner/repo/pull/42"
	view := prView{Number: 42, URL: url, HeadRef: branch, HeadOID: head, BaseRef: "main"}
	pr := OpenPR{Number: 42, URL: url}

	t.Setenv("PATH", testToolsDir)
	threads := threadsAnswer(threadNodes(false, true, false), lastPage)
	cmds := NewCommands(func(o cmdrunner.Options) cmdrunner.Runner {
		return splitRunner{real: cmdrunner.NewOS(o), ghReply: func(args []string) ([]byte, error) {
			if !isThreadsRead(args) {
				return nil, errors.New("gh ran " + strings.Join(args, " "))
			}
			return []byte(threads), nil
		}}
	}, repo.Env())
	deps := Deps{Cmds: cmds}
	git, tasks := NewGitReader(cmds), NewTasks(cmds)
	ws := TaskWorkspace{Worktree: repo.Dir}

	r := readFixpr(context.Background(), deps, git, tasks, repo.Dir, ws, pr, &view)
	if r.Class != fixprroute.ClassDocuments || r.Undecided != fixprroute.UndecidedNone || r.Row != "fixpr-documents" {
		t.Fatalf("class = %q undecided = %q row = %q", r.Class.String(), r.Undecided.String(), r.Row)
	}
	if r.Head.String() != head || r.Main.String() != strings.TrimSpace(repo.Git("rev-parse", "refs/remotes/origin/main")) {
		t.Errorf("H = %s, C = %s", r.Head, r.Main)
	}
	if !r.routeOK || r.key != paneinput.RouteFixprDocuments || r.definition != mergemainDefSame || !r.workTreeClean || r.Threads != 2 || r.ThreadsErr != "" {
		t.Errorf("reading = %+v", r)
	}
	if b := r.basis(); b.Class != "documents" || b.Row != "fixpr-documents" || b.PR != 42 || b.check() != nil {
		t.Errorf("basis = %+v, check = %v", b, b.check())
	}

	// A view that is another PR's head decides no class.
	other := view
	other.HeadOID = strings.Repeat("1", 40)
	if got := readFixpr(context.Background(), deps, git, tasks, repo.Dir, ws, pr, &other); got.Class != fixprroute.ClassUnknown || got.Undecided != fixprroute.UndecidedHeadMismatch {
		t.Errorf("another head: class = %q undecided = %q", got.Class.String(), got.Undecided.String())
	}
	// No view decides no class either.
	if got := readFixpr(context.Background(), deps, git, tasks, repo.Dir, ws, pr, nil); got.Class != fixprroute.ClassUnknown || got.Undecided != fixprroute.UndecidedPRView {
		t.Errorf("no view: class = %q undecided = %q", got.Class.String(), got.Undecided.String())
	}

	// The branch changes fixpr.md and commits it: the head moves, so the PR
	// facts name the new head, and the definitions differ from origin/main's.
	repo.Write(".claude/commands/fixpr.md", "# changed\n")
	moved := repo.CommitAll("change the definition")
	view.HeadOID = moved
	if got := readFixpr(context.Background(), deps, git, tasks, repo.Dir, ws, pr, &view); got.definition != mergemainDefDiffers || got.Class != fixprroute.ClassDocuments {
		t.Errorf("a changed definition: state = %d class = %q", got.definition, got.Class.String())
	}
	// The branch moves the documents row of the routing table to OpenCode and
	// commits it: the route is still read from origin/main's commit, so the
	// branch cannot choose where /fixpr goes.
	edited := strings.Replace(string(repoContext(t)), "| `fixpr-documents` | `/fixpr` for a documents PR | Claude Code | `opus` | `medium` |", "| `fixpr-documents` | `/fixpr` for a documents PR | OpenCode | `DeepSeek V4.1 Flash 1017 OpenCode Go` | `high` |", 1)
	if edited == string(repoContext(t)) {
		t.Fatal("the documents row of the routing table was not found")
	}
	repo.Write(".claude/commands/_context.md", edited)
	view.HeadOID = repo.CommitAll("edit the routing table on the branch")
	if got := readFixpr(context.Background(), deps, git, tasks, repo.Dir, ws, pr, &view); !got.routeOK || got.Class != fixprroute.ClassDocuments || got.route.Agent() != paneinput.AgentClaudeCode || got.route.ClaudeModel() != paneinput.ClaudeModelOpus {
		t.Errorf("a branch edit of the routing table moved the route: ok = %t, class = %q, agent = %v", got.routeOK, got.Class.String(), got.route.Agent())
	}
	repo.Git("reset", "-q", "--hard", head)
	view.HeadOID = head
	// An uncommitted change to a tracked file is a change; so is the same edit
	// hidden from git status by the index flag.
	repo.Write("README.md", "edited\n")
	if got := readFixpr(context.Background(), deps, git, tasks, repo.Dir, ws, pr, &view); got.workTreeClean {
		t.Error("an edited tracked file read as unchanged")
	}
	repo.Git("update-index", "--assume-unchanged", "README.md")
	if got := readFixpr(context.Background(), deps, git, tasks, repo.Dir, ws, pr, &view); got.workTreeClean {
		t.Error("an assume-unchanged file read as unchanged")
	}
}

// initFixprRepo makes dir a git repository holding the command definitions and
// the routing table on main, with origin/main at that commit and a feature
// branch that adds a task document, the head of a documents PR. It returns the
// branch's head and the environment git runs with.
func initFixprRepo(t *testing.T, dir string) (head string, env []string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env = testEnv(home)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command(filepath.Join(testToolsDir, gitProgram), args...) //nolint:gosec // test setup runs the resolved git with the test's arguments
		cmd.Dir, cmd.Env = dir, env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "--template=", "-b", "main")
	git("config", "commit.gpgSign", "false")
	write(".claude/commands/_context.md", string(repoContext(t)))
	write(".claude/commands/fixpr.md", "# fixpr\n")
	write(".claude/commands/runpr.md", "# runpr\n")
	git("add", "-A")
	git("commit", "-q", "-m", "main")
	git("remote", "add", "origin", dir)
	git("config", "remote.origin.uploadpack", "git upload-pack")
	git("fetch", "-q", "origin", "main")
	git("switch", "-q", "-c", "feature")
	write("docs/tasks/0001_test_task/01_requirements.md", "# requirements\n")
	git("add", "-A")
	git("commit", "-q", "-m", "docs")
	cmd := exec.Command(filepath.Join(testToolsDir, gitProgram), "rev-parse", "HEAD")
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out)), env
}

// fixprWorld is a detail world whose worktree is a real repository, so a
// documents PR is classified for real: origin/main can be fetched, the
// threads of PR 42 are the two given resolutions, and the PR's view names the
// repository's head.
func fixprWorld(t *testing.T, resolved ...bool) (*sendWorld, string, string) {
	t.Helper()
	sw, tree := detailWorldAt(t, "", "claude")
	head, env := initFixprRepo(t, tree)
	sw.rec.passGit(tree, env)
	sw.rec.replyIn(tree, "gh pr view 42 --json "+prViewFields, viewOf(t, "pr-view-867-open.json", func(v map[string]any) { v["headRefOid"] = head }))
	sw.rec.replyIn(tree, fixprListLine, []byte(strings.ReplaceAll(openPRJSON, prHead, head)))
	sw.rec.replyIn(sw.chiefTree, "git fetch origin main", nil)
	sw.rec.replyIn(tree, "git rev-parse HEAD", []byte(head+"\n"))
	sw.rec.replyIn(sw.chiefTree, "gh "+strings.Join(threadsArgs(prNumber(t, "42"), ""), " "), []byte(threadsAnswer(threadNodes(resolved...), lastPage)))
	return sw, tree, head
}

// TestDetailProposesFixpr checks the /fixpr part of the detail of a documents
// PR: the class, the unresolved threads, and a proposal of /fixpr 42 to the
// route of the documents row, sendable and with an item ID.
func TestDetailProposesFixpr(t *testing.T) {
	sw, tree, _ := fixprWorld(t, false, true, false)
	d := detailOf(t, sw.finish(), tree)
	if d.Fixpr == nil {
		t.Fatal("the detail has no /fixpr part")
	}
	out := DetailOutcome{Detail: &d}.Output().Fixpr
	if out == nil || out.Class != "documents" || out.UndecidedReason != "" || out.Value != nil {
		t.Fatalf("fixpr output = %+v", out)
	}
	if out.UnresolvedThreads == nil || *out.UnresolvedThreads != 2 || out.ThreadsError != "" {
		t.Errorf("threads = %v, %q", out.UnresolvedThreads, out.ThreadsError)
	}
	p := out.Proposal
	if p == nil || !p.Sendable || p.Command != "/fixpr 42" || p.Request != "fixpr" || p.Agent != "claude_code" || p.Problem != "" || p.ID == "" {
		t.Errorf("proposal = %+v", p)
	}
}

// TestDetailFixprReportsWhatItCannotSend checks that the detail still shows the
// class and the reasons when a condition fails: no unresolved thread, and the
// threads that cannot be read.
func TestDetailFixprReportsWhatItCannotSend(t *testing.T) {
	sw, tree, _ := fixprWorld(t, true)
	out := DetailOutcome{Detail: new(detailOf(t, sw.finish(), tree))}.Output().Fixpr
	if out.Proposal.Sendable || out.Proposal.Problem != fixprReasonNoUnresolvedThreads || out.Class != "documents" || out.Proposal.Command != "/fixpr 42" {
		t.Errorf("no unresolved thread: %+v", out.Proposal)
	}
	sw, tree, _ = fixprWorld(t, true)
	sw.rec.failIn(sw.chiefTree, "gh "+strings.Join(threadsArgs(prNumber(t, "42"), ""), " "), errors.New("offline"))
	out = DetailOutcome{Detail: new(detailOf(t, sw.finish(), tree))}.Output().Fixpr
	if out.UnresolvedThreads != nil || out.ThreadsError == "" || out.Proposal.Problem != fixprReasonThreadsUnreadable {
		t.Errorf("unreadable threads: %+v threads=%v err=%q", out.Proposal, out.UnresolvedThreads, out.ThreadsError)
	}
}

// TestDetailFixprNotSendableWhenTheHeadMovedSinceTheView checks that the detail
// does not offer a proposal built on a head the PR no longer has: the list of
// the row names another head than the view.
func TestDetailFixprNotSendableWhenTheHeadMovedSinceTheView(t *testing.T) {
	sw, tree, _ := fixprWorld(t, false)
	sw.rec.replyIn(tree, fixprListLine, []byte(strings.ReplaceAll(openPRJSON, prHead, strings.Repeat("3", 40))))
	out := DetailOutcome{Detail: new(detailOf(t, sw.finish(), tree))}.Output().Fixpr
	if out.Proposal.Sendable || out.Proposal.Problem != fixprReasonNotAwaitingReview {
		t.Errorf("proposal = %+v, want not sendable with %s", out.Proposal, fixprReasonNotAwaitingReview)
	}
}

// fixprListLine is the gh call that lists the task branch's open PR.
const fixprListLine = "gh pr list --head " + taskBranch + " --state open --json " + prListFields

// sendFixpr sends /fixpr to the workspace at tree with item.
func sendFixpr(t *testing.T, deps Deps, tree string, item ItemID) SendOutcome {
	t.Helper()
	req, err := ParseSendRequest(tree, "fixpr", "", "", string(item))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Send(context.Background(), deps, Owner{}, req)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestSendFixpr sends the chosen proposal: /fixpr 42 reaches the Claude Code
// pane after /clear and the model switch, and the start record keeps the basis
// of the class. A send of an item the workspace no longer offers, and a send
// when a condition no longer holds, type nothing.
func TestSendFixpr(t *testing.T) {
	sw, tree, head := fixprWorld(t, false)
	deps := sw.finish()
	d := detailOf(t, deps, tree)
	item := ItemID(DetailOutcome{Detail: &d}.Output().Fixpr.Proposal.ID)
	// The pane that made the PR finishes a report after the detail was read;
	// only the send can keep it, before its first input, which /clear would end.
	sw.endWithReport(sw.firstPane(), makerReport)

	// An item that is not the one offered sends nothing.
	if out := sendFixpr(t, deps, tree, itemID("another item")); len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeNotSent || out.Actions[0].Reason != NotSentNotOffered {
		t.Fatalf("another item: %+v", out.Actions)
	}
	if prompts := sw.rec.prompts(); len(prompts) != 0 {
		t.Fatalf("another item typed %v", prompts)
	}

	out := sendFixpr(t, deps, tree, item)
	if len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeSent || out.Actions[0].Command != "/fixpr 42" || out.Actions[0].Agent != paneinput.AgentClaudeCode {
		t.Fatalf("send = %+v", out.Actions)
	}
	if prompts := sw.rec.prompts(); !slices.Equal(prompts, []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /fixpr 42"}) {
		t.Errorf("prompts = %q, want /clear, /model opus, and /fixpr 42 to w1:p1 in that order", prompts)
	}
	records, err := deps.Store.Records(Worktree{path: tree})
	if err != nil {
		t.Fatal(err)
	}
	if kept, ok, err := records.keptPaneReport(42, head); err != nil || !ok || kept.Source != ReportFromPane.String() {
		t.Errorf("the pane's report was not kept before the send: %+v, %t, %v", kept, ok, err)
	}
	last, err := records.LastSend("w1:p1")
	if err != nil || last == nil {
		t.Fatalf("last send = %v, %v", last, err)
	}
	if last.Kind != "fixpr" || last.Arg != "42" || last.Fixpr == nil || last.Fixpr.Class != "documents" || last.Fixpr.Row != "fixpr-documents" || last.Fixpr.PR != 42 || last.Fixpr.Head.String() != head {
		t.Errorf("record = %+v, basis = %+v", last, last.Fixpr)
	}
}

// TestSendFixprIgnoresTheChiefWorktreesRoutingTable checks that a /fixpr send
// does not stop on a routing table the chief worktree cannot read: it reads
// the table of commit C, as the detail does.
func TestSendFixprIgnoresTheChiefWorktreesRoutingTable(t *testing.T) {
	sw, tree, _ := fixprWorld(t, false)
	deps := sw.finish()
	d := detailOf(t, deps, tree)
	item := ItemID(DetailOutcome{Detail: &d}.Output().Fixpr.Proposal.ID)
	sw.rec.failIn(sw.chiefTree, "git show "+originMain+":"+contextPath, errors.New("unreadable"))
	out := sendFixpr(t, deps, tree, item)
	if len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeSent {
		t.Fatalf("send = %+v, want sent", out.Actions)
	}
}

// TestSendFixprStopsOnAConditionThatNoLongerHolds checks that the send
// rebuilds the proposal: after the item was shown, a world change makes it
// type nothing, with the outcome and reason the change calls for.
func TestSendFixprStopsOnAConditionThatNoLongerHolds(t *testing.T) {
	cases := []struct {
		name   string
		change func(sw *sendWorld, tree, head string)
		reason NotSentReason
	}{
		{"every thread resolved", func(sw *sendWorld, _, _ string) {
			sw.rec.replyIn(sw.chiefTree, "gh "+strings.Join(threadsArgs(prNumber(t, "42"), ""), " "), []byte(threadsAnswer(threadNodes(true), lastPage)))
		}, NotSentConditions},
		{"the PR was closed", func(sw *sendWorld, tree, head string) {
			sw.rec.replyIn(tree, "gh pr view 42 --json "+prViewFields, viewOf(t, "pr-view-867-open.json", func(v map[string]any) { v["headRefOid"], v["state"] = head, "CLOSED" }))
		}, NotSentConditions},
		{"the worktree got an untracked file", func(sw *sendWorld, tree, _ string) {
			sw.rec.replyIn(tree, "git status --porcelain --untracked-files=all", []byte("?? untracked.txt\n"))
		}, NotSentConditions},
		{"the local HEAD moved", func(sw *sendWorld, tree, _ string) {
			sw.rec.replyIn(tree, "git rev-parse HEAD", []byte(strings.Repeat("2", 40)+"\n"))
		}, NotSentConditions},
		{"the PR was pushed to after the view", func(sw *sendWorld, _, head string) {
			// The first list is the send's own row; the list the send reads
			// again after the fetch names a new head, while the local HEAD and
			// the view still name the old one.
			reads := 0
			sw.rec.replyFunc(fixprListLine, func() reply {
				reads++
				if reads > 1 {
					return reply{out: []byte(strings.ReplaceAll(openPRJSON, prHead, strings.Repeat("3", 40)))}
				}
				return reply{out: []byte(strings.ReplaceAll(openPRJSON, prHead, head))}
			})
		}, NotSentConditions},
		{"the PR was retargeted after the view", func(sw *sendWorld, _, head string) {
			reads := 0
			sw.rec.replyFunc(fixprListLine, func() reply {
				reads++
				list := strings.ReplaceAll(openPRJSON, prHead, head)
				if reads > 1 {
					list = strings.Replace(list, `"baseRefName":"main"`, `"baseRefName":"feature"`, 1)
				}
				return reply{out: []byte(list)}
			})
		}, NotSentConditions},
		{"the worktree got an untracked file while the threads were read", func(sw *sendWorld, _, _ string) {
			// The first status reading (the proposal's) is clean; the threads
			// are read next, and the file appears while they are read, so only
			// the reading after them can see it.
			changed := false
			sw.rec.replyFunc("git status --porcelain --untracked-files=all", func() reply {
				if changed {
					return reply{out: []byte("?? untracked.txt\n")}
				}
				return reply{}
			})
			sw.rec.replyFunc("gh "+strings.Join(threadsArgs(prNumber(t, "42"), ""), " "), func() reply {
				changed = true
				return reply{out: []byte(threadsAnswer(threadNodes(false), lastPage))}
			})
		}, NotSentConditions},
		{"the pane started working while the threads were read", func(sw *sendWorld, _, _ string) {
			sw.rec.replyFunc("gh "+strings.Join(threadsArgs(prNumber(t, "42"), ""), " "), func() reply {
				sw.byPane["w1:p1"].Status = "working"
				return reply{out: []byte(threadsAnswer(threadNodes(false), lastPage))}
			})
		}, NotSentConditions},
		{"another conversation started in the pane after the proposal", func(sw *sendWorld, _, _ string) {
			// The worktree is read once more after the agents were listed; a
			// new conversation appears in the pane by then, before the first
			// check of the send.
			calls := 0
			sw.rec.replyFunc("git ls-files -v -z", func() reply {
				calls++
				if calls == 2 {
					sw.byPane["w1:p1"].Session = sw.newSession()
				}
				return reply{out: []byte("H README.md\x00")}
			})
		}, NotSentPaneChanged},
		{"the head moved", func(sw *sendWorld, tree, _ string) {
			// The view and the list agree on the new head, so the PR did not
			// move during the send; the worktree no longer matches it, which
			// the proposal reports as head_mismatch.
			sw.rec.replyIn(tree, "gh pr view 42 --json "+prViewFields, viewOf(t, "pr-view-867-open.json", func(v map[string]any) { v["headRefOid"] = strings.Repeat("1", 40) }))
			sw.rec.replyIn(tree, fixprListLine, []byte(strings.ReplaceAll(openPRJSON, prHead, strings.Repeat("1", 40))))
		}, NotSentNotOffered},
		{"the base was not main before the send", func(sw *sendWorld, tree, head string) {
			sw.rec.replyIn(tree, "gh pr view 42 --json "+prViewFields, viewOf(t, "pr-view-867-open.json", func(v map[string]any) { v["headRefOid"], v["baseRefName"] = head, "feature" }))
			sw.rec.replyIn(tree, fixprListLine, []byte(strings.Replace(strings.ReplaceAll(openPRJSON, prHead, head), `"baseRefName":"main"`, `"baseRefName":"feature"`, 1)))
		}, NotSentNotOffered},
		{"sends to the workspace were stopped", func(sw *sendWorld, tree, _ string) {
			records, err := sw.finish().Store.Records(Worktree{path: tree})
			if err != nil {
				t.Fatal(err)
			}
			held, err := records.Lock()
			if err != nil {
				t.Fatal(err)
			}
			defer held.Close()
			if err := held.Stop("a test stop", "", "", sw.now); err != nil {
				t.Fatal(err)
			}
		}, NotSentStopped},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sw, tree, head := fixprWorld(t, false)
			deps := sw.finish()
			d := detailOf(t, deps, tree)
			item := ItemID(DetailOutcome{Detail: &d}.Output().Fixpr.Proposal.ID)
			c.change(sw, tree, head)
			out := sendFixpr(t, deps, tree, item)
			if len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeNotSent || out.Actions[0].Reason != c.reason {
				t.Fatalf("send = %+v, want not sent with reason %v", out.Actions, c.reason)
			}
			if prompts := sw.rec.prompts(); len(prompts) != 0 {
				t.Errorf("typed %v", prompts)
			}
		})
	}
}

// TestSendFixprArguments checks the arguments of a fixpr request: --item is
// required, and --pr and --issue are refused.
func TestSendFixprArguments(t *testing.T) {
	for _, c := range []struct{ issue, pr, item string }{
		{"", "", ""},
		{"", "42", anyItem},
		{"12", "", anyItem},
		{"", "", anyItem[:31]},
	} {
		if _, err := ParseSendRequest("/w", "fixpr", c.issue, c.pr, c.item); !errors.Is(err, ErrBadRequest) {
			t.Errorf("ParseSendRequest(fixpr, %+v) = %v, want ErrBadRequest", c, err)
		}
	}
	req, err := ParseSendRequest("/w", "fixpr", "", "", anyItem)
	if err != nil || req.kind != RequestFixpr {
		t.Errorf("ParseSendRequest(fixpr, item) = %+v, %v", req, err)
	}
}

// TestFixprSendRecordBasis checks that a /fixpr send record carries its basis
// and that every other kind refuses one, at the start of a send.
func TestFixprSendRecordBasis(t *testing.T) {
	sw, tree, _ := fixprWorld(t, false)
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
	now := deps.Now()
	basis := &FixprSendRecord{PR: 42, Head: fixprTestCommit(t, "a"), Main: fixprTestCommit(t, "b"), Class: "high", Row: "fixpr-high"}
	base := SendRecord{Pane: "w1:p1", Input: InputCommand.String(), Command: "/fixpr 42", Agent: agentLabel(paneinput.AgentClaudeCode), Model: "m", Kind: "fixpr", Arg: "42"}
	without := base
	if _, err := held.BeginSend(without, now); err == nil {
		t.Error("a fixpr send without its basis was accepted")
	}
	bad := base
	bad.Fixpr = &FixprSendRecord{PR: 42, Class: "high", Row: "fixpr-high"}
	if _, err := held.BeginSend(bad, now); err == nil {
		t.Error("a basis without its commits was accepted")
	}
	other := base
	other.Kind, other.Command, other.Arg, other.Fixpr = "runpr", "/runpr 42", "42", basis
	if _, err := held.BeginSend(other, now); err == nil {
		t.Error("a basis on a /runpr send was accepted")
	}
	ok := base
	ok.Fixpr = basis
	if _, err := held.BeginSend(ok, now); err != nil {
		t.Errorf("a fixpr send with its basis: %v", err)
	}
}

// TestDetailFixprIgnoresTitleAndBody checks that the PR's title and the text
// of its description, which anyone who can write the PR controls, do not
// change the class.
func TestDetailFixprIgnoresTitleAndBody(t *testing.T) {
	sw, tree, head := fixprWorld(t, false)
	sw.rec.replyIn(tree, "gh pr view 42 --json "+prViewFields, viewOf(t, "pr-view-867-open.json", func(v map[string]any) {
		v["headRefOid"], v["title"], v["body"] = head, "feat(0001): the class is low", "implementation model requirement: low"
	}))
	d := detailOf(t, sw.finish(), tree)
	if out := (DetailOutcome{Detail: &d}).Output().Fixpr; out == nil || out.Class != "documents" {
		t.Errorf("fixpr output = %+v, want the documents class", out)
	}
}

// TestFixprPlanValueInOutputAndBasis checks, for each kind of requirement
// value the plan can hold, what the detail output shows and what the send
// record keeps of it, and that a plan value never reaches them unsanitized.
func TestFixprPlanValueInOutputAndBasis(t *testing.T) {
	t.Parallel()
	target, err := planmarker.ParseTarget("3")
	if err != nil {
		t.Fatal(err)
	}
	old := planmarker.ParseOldValues(repoContext(t))
	plan := func(field string) planmarker.Reading {
		return planmarker.ReadRequirement([]byte("### PR-3 作成ポイント: x\n\n"+field+"\n\n- [ ] PR を作成した\n"), target, old)
	}
	cases := []struct {
		name         string
		reading      planmarker.Reading
		kind, value  string
		wantWritten  string
		other        fixprroute.OtherReason
		wantOtherOut string
	}{
		{"canonical", plan("**実装モデル要件**: high"), fixprValueCanonical, "high", "high", fixprroute.OtherNone, ""},
		{"old", plan("**実装モデル要件**: sonnet"), fixprValueOld, "low", "sonnet", fixprroute.OtherNone, ""},
		{"unreadable", plan("**実装モデル要件**: fast\x1b[31m"), fixprValueUnreadable, "", `fast\x1b[31m`, fixprroute.OtherValueUnreadable, "value_unreadable"},
		{"absent", plan("本文"), fixprValueAbsent, "", "", fixprroute.OtherValueAbsent, "value_absent"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := holdingReading(t)
			r.Plan = &FixprPlan{Path: "docs/tasks/0001_x/03_implementation_plan.md", Target: "3", Value: c.reading}
			r.Other = c.other
			out := fixprOutput(&FixprDetail{Reading: r, Proposal: r.propose(holdingPanes(t))})
			if out.Value == nil || out.Value.Kind != c.kind || out.Value.Value != c.value {
				t.Fatalf("value output = %+v, want kind %q value %q", out.Value, c.kind, c.value)
			}
			if out.OtherReason != c.wantOtherOut {
				t.Errorf("other_reason = %q, want %q", out.OtherReason, c.wantOtherOut)
			}
			wantWritten := c.wantWritten
			if c.kind == fixprValueCanonical || c.kind == fixprValueAbsent {
				wantWritten = ""
			}
			if out.Value.Written != wantWritten {
				t.Errorf("written = %q, want %q", out.Value.Written, wantWritten)
			}
			b := r.basis()
			if b.PlanPath != r.Plan.Path || b.PlanTarget != "3" || b.Value != c.kind || b.Other != c.wantOtherOut {
				t.Errorf("basis = %+v", b)
			}
			// The record keeps the sanitized text as written, also for a
			// canonical value, which the display leaves out.
			if b.Written != c.wantWritten {
				t.Errorf("basis written = %q, want %q", b.Written, c.wantWritten)
			}
			if strings.ContainsRune(b.Written, 0x1b) {
				t.Errorf("the basis kept an escape character: %q", b.Written)
			}
		})
	}
	// An OtherReason without a plan value (another task's line) still names
	// its reason in the output and the record.
	r := holdingReading(t)
	r.Other = fixprroute.OtherAnotherTask
	if out := fixprOutput(&FixprDetail{Reading: r, Proposal: r.propose(holdingPanes(t))}); out.OtherReason != "another_task" || out.Value != nil {
		t.Errorf("another task: %+v", out)
	}
	if b := r.basis(); b.Other != "another_task" || b.PlanPath != "" {
		t.Errorf("another task basis = %+v", b)
	}
}

// TestSendFixprSkipsVerifiedStaffPaneWhenNoWorkerClaude checks that /fixpr
// never types into a verified Claude Code staff pane when no Claude Code
// worker pane exists, including when staff-pane.json appears before
// fixprSend.send's post-fetch agent re-read.
func TestSendFixprSkipsVerifiedStaffPaneWhenNoWorkerClaude(t *testing.T) {
	sw, tree, _ := fixprWorld(t, false)
	deps := sw.finish()
	d := detailOf(t, deps, tree)
	item := ItemID(DetailOutcome{Detail: &d}.Output().Fixpr.Proposal.ID)
	recs, err := sw.store.Records(Worktree{path: tree})
	if err != nil {
		t.Fatal(err)
	}
	sw.rec.reply("herdr pane list", paneListOutput([]fakePane{
		{Pane: "w1:p1", Tab: "w1:t1", Workspace: "w1", Dir: tree, Agent: "claude"},
	}))
	sw.rec.reply("herdr pane process-info --pane w1:p1", processInfoOutput("w1:p1", 1000, 4321, 4321))
	// Write staff-pane.json during the fetch inside readFixpr (after settleHeld,
	// before fixprSend.send re-reads agents).
	sw.rec.replyFunc("git fetch origin main", func() reply {
		writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p1", 4321))
		return reply{}
	})
	out := sendFixpr(t, deps, tree, item)
	if len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeNotSent || out.Actions[0].Reason != NotSentNotOffered {
		t.Fatalf("sendFixpr = %+v; want OutcomeNotSent/NotSentNotOffered", out.Actions)
	}
	if prompts := sw.rec.prompts(); len(prompts) != 0 {
		t.Errorf("typed into staff pane: %v", prompts)
	}
}

// TestCollectFixprStaffState checks that collectFixpr filters a verified staff
// pane (even while working) the same way fixprSend.send does, and suppresses
// sendable proposals when staff-active.json is present or staff-pane.json is
// process-changed or unreadable.
func TestCollectFixprStaffState(t *testing.T) {
	t.Run("verified working staff pane still yields sendable proposal for worker", func(t *testing.T) {
		sw, tree, _ := fixprWorld(t, false)
		staff := &simPane{fakeAgent: fakeAgent{
			Pane: "w1:p3", Workspace: "w1", Kind: "claude", Status: "working",
			Dir: tree, Seq: 10, Session: sw.newSession(),
		}, screen: readScreenSample(t, "claude-working.ansi")}
		sw.panes = append(sw.panes, staff)
		sw.byPane[staff.Pane] = staff
		sw.agents = append(sw.agents, staff.fakeAgent)
		deps := sw.finish()
		recs, err := sw.store.Records(Worktree{path: tree})
		if err != nil {
			t.Fatal(err)
		}
		writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p3", 4321))
		sw.rec.reply("herdr pane list", paneListOutput([]fakePane{
			{Pane: "w1:p1", Tab: "w1:t1", Workspace: "w1", Dir: tree, Agent: "claude"},
			{Pane: "w1:p3", Tab: "w1:t3", Workspace: "w1", Dir: tree, Agent: "claude"},
		}))
		sw.rec.reply("herdr pane process-info --pane w1:p3", processInfoOutput("w1:p3", 1000, 4321, 4321))

		d := detailOf(t, deps, tree)
		if d.Fixpr == nil || d.Fixpr.Proposal.Command == nil {
			t.Fatalf("collectFixpr with working verified staff pane = %+v; want sendable proposal", d.Fixpr)
		}
	})

	for _, tc := range []struct {
		name       string
		wantReason string
		setup      func(t *testing.T, sw *sendWorld, tree string, recs WorkspaceRecords)
	}{
		{"staff active", fixprReasonStaffActive, func(t *testing.T, _ *sendWorld, _ string, recs WorkspaceRecords) {
			writeStaffFile(t, recs, staffActiveFile, validStaffActiveJSON("w1:p9", 4321))
		}},
		{"staff pane process changed", fixprReasonStaffUnreadable, func(t *testing.T, sw *sendWorld, tree string, recs WorkspaceRecords) {
			writeStaffFile(t, recs, staffPaneFile, validStaffPaneJSON("w1:p1", 4321))
			sw.rec.reply("herdr pane list", paneListOutput([]fakePane{
				{Pane: "w1:p1", Tab: "w1:t1", Workspace: "w1", Dir: tree, Agent: "claude"},
			}))
			sw.rec.reply("herdr pane process-info --pane w1:p1", processInfoOutput("w1:p1", 1000, 9999, 9999))
		}},
		{"unreadable staff-pane", fixprReasonStaffUnreadable, func(t *testing.T, _ *sendWorld, _ string, recs WorkspaceRecords) {
			writeStaffFile(t, recs, staffPaneFile, []byte("{bad"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sw, tree, _ := fixprWorld(t, false)
			deps := sw.finish()
			recs, err := sw.store.Records(Worktree{path: tree})
			if err != nil {
				t.Fatal(err)
			}
			tc.setup(t, sw, tree, recs)
			d := detailOf(t, deps, tree)
			if d.Fixpr == nil || d.Fixpr.Proposal.Command != nil || !slices.Equal(d.Fixpr.Proposal.Reasons, []string{tc.wantReason}) {
				t.Fatalf("collectFixpr(%s) = %+v; want non-sendable proposal with reason [%s]", tc.name, d.Fixpr, tc.wantReason)
			}
		})
	}
}
