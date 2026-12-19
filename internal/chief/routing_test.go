//go:build test

package chief

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/fixprroute"
)

// repositoryRow returns the row of the repository's routing table whose Row
// cell is rowName, so a test finds a route without pinning the row's other
// text: the agent and model of a row are values the table is free to change.
func repositoryRow(t *testing.T, rowName string) string {
	t.Helper()
	for line := range strings.SplitSeq(string(repoContext(t)), "\n") {
		if strings.HasPrefix(line, "| `"+rowName+"` |") {
			return line
		}
	}
	t.Fatalf("_context.md has no row %q", rowName)
	return ""
}

// repositoryModel returns the Model cell of the repository's routing row
// rowName without its backquotes, as written, so a test compares an output
// model with the table rather than with a pinned model name.
func repositoryModel(t *testing.T, rowName string) string {
	t.Helper()
	cells := strings.Split(repositoryRow(t, rowName), " | ")
	if len(cells) != 5 || len(cells[3]) < 2 || cells[3][0] != '`' || cells[3][len(cells[3])-1] != '`' {
		t.Fatalf("row %q has no Model cell in a code span", rowName)
	}
	return cells[3][1 : len(cells[3])-1]
}

// rowWithCell returns a routing row with cell i replaced, cells being numbered
// from the Row cell at 0.
func rowWithCell(t *testing.T, row string, i int, cell string) string {
	t.Helper()
	cells := strings.Split(row, " | ")
	if len(cells) != 5 || i < 0 || i > 4 {
		t.Fatalf("row %q cannot be edited at cell %d", row, i)
	}
	cells[i] = cell
	if i == 0 {
		cells[0] = "| " + cell
	}
	if i == 4 {
		cells[4] = cell + " |"
	}
	return strings.Join(cells, " | ")
}

// TestRoutingReadsRepositoryContext reads the routing table of the
// repository's own _context.md: every route key has a route.
func TestRoutingReadsRepositoryContext(t *testing.T) {
	t.Parallel()
	routing, err := ParseRouting(repoContext(t))
	if err != nil {
		t.Fatalf("ParseRouting(_context.md): %v", err)
	}
	for _, key := range paneinput.RouteKeys() {
		route, err := routing.Route(key)
		if err != nil {
			t.Errorf("route %d: %v", key, err)
			continue
		}
		if _, err := route.ModelText(); err != nil {
			t.Errorf("route %d has no model: %v", key, err)
		}
		if _, err := route.EffortText(); err != nil {
			t.Errorf("route %d has no effort: %v", key, err)
		}
	}
	// The row staff sends its /runpr to after a stopped /runpr is a Claude
	// Code row; its model and effort are the table's to change.
	if gate, err := routing.Route(paneinput.RouteRunprMergeGate); err != nil || gate.Agent() != paneinput.AgentClaudeCode {
		t.Errorf("runpr-merge-gate route = %+v, %v; want a Claude Code route", gate, err)
	}
	staff, err := routing.Staff()
	if err != nil {
		t.Fatalf("Staff(): %v", err)
	}
	if staff.Agent() != paneinput.AgentClaudeCode || staff.PatternText() == "" {
		t.Errorf("Staff() = %d %q", staff.Agent(), staff.PatternText())
	}
	for _, key := range []paneinput.RouteKey{paneinput.RouteUnknown, paneinput.RouteKey(42)} {
		if _, err := routing.Route(key); !errors.Is(err, errRouting) {
			t.Errorf("Route(%d) error = %v, want errRouting", key, err)
		}
	}
	if _, err := (Routing{}).Staff(); !errors.Is(err, errRouting) {
		t.Errorf("zero Routing Staff() error = %v, want errRouting", err)
	}
}

// TestRoutingRowsMapToTheirKeys gives every row of a table a distinct model
// and checks that each route key gets its own row's.
func TestRoutingRowsMapToTheirKeys(t *testing.T) {
	t.Parallel()
	rows := map[paneinput.RouteKey]string{
		paneinput.RouteTaskDocuments:         "task-documents",
		paneinput.RouteRunplanHigh:           "runplan-high",
		paneinput.RouteRunplanStandardReview: "runplan-standard+high-review",
		paneinput.RouteRunplanLow:            "runplan-low",
		paneinput.RouteRunplanTakeover:       "runplan-takeover",
		paneinput.RouteRunpr:                 "runpr",
		paneinput.RouteRunprMergeGate:        "runpr-merge-gate",
		paneinput.RouteMergemain:             "mergemain",
		paneinput.RouteFixprDocuments:        "fixpr-documents",
		paneinput.RouteFixprHigh:             "fixpr-high",
		paneinput.RouteFixprStandardReview:   "fixpr-standard+high-review",
		paneinput.RouteFixprLow:              "fixpr-low",
		paneinput.RouteFixprOther:            "fixpr-other",
	}
	doc := "### Command routing\n\n| Row | Command | Agent | Model | Effort |\n|---|---|---|---|---|\n"
	for _, name := range rows {
		doc += "| `" + name + "` | x | OpenCode | `Model " + name + "` | `high` |\n"
	}
	doc += "| `staff` | `/staff` | Claude Code | `claude-haiku-*` | `-` |\n"
	routing, err := ParseRouting([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	for key, name := range rows {
		route, err := routing.Route(key)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := route.ModelText(); got != "Model "+name {
			t.Errorf("route %d has the model of %q, want row %q", key, got, name)
		}
	}
}

// TestRoutingRowChangesOneRoute moves the standard+high-review row to the other
// agent in a copy of _context.md and checks that only that route changes.
func TestRoutingRowChangesOneRoute(t *testing.T) {
	t.Parallel()
	doc := string(repoContext(t))
	before, err := ParseRouting([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	current, err := before.Route(paneinput.RouteRunplanStandardReview)
	if err != nil {
		t.Fatal(err)
	}
	// Move the route to the other agent, so the edit changes the row whichever
	// agent the table currently sends it to.
	agent, model := "OpenCode", "DeepSeek V4.1 Flash 1017 OpenCode Go"
	wantAgent := paneinput.AgentOpenCode
	if current.Agent() == paneinput.AgentOpenCode {
		agent, model = "Claude Code", "opus"
		wantAgent = paneinput.AgentClaudeCode
	}
	row := repositoryRow(t, "runplan-standard+high-review")
	moved := rowWithCell(t, rowWithCell(t, row, 2, agent), 3, "`"+model+"`")
	edited := strings.Replace(doc, row, moved, 1)
	if edited == doc {
		t.Fatalf("_context.md has no row for runplan-standard+high-review")
	}
	after, err := ParseRouting([]byte(edited))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range paneinput.RouteKeys() {
		was, _ := before.Route(key)
		now, _ := after.Route(key)
		changed := was != now
		if changed != (key == paneinput.RouteRunplanStandardReview) {
			t.Errorf("route %d changed = %v (%+v -> %+v)", key, changed, was, now)
		}
	}
	now, _ := after.Route(paneinput.RouteRunplanStandardReview)
	if text, _ := now.ModelText(); now.Agent() != wantAgent || text != model {
		t.Errorf("moved route = %d %q, want %d %q", now.Agent(), text, wantAgent, model)
	}
}

// TestRoutingRejects edits the repository's table into shapes the reader
// must reject as a whole.
func TestRoutingRejects(t *testing.T) {
	t.Parallel()
	doc := string(repoContext(t))
	review := repositoryRow(t, "runplan-standard+high-review")
	low := repositoryRow(t, "runplan-low")
	runpr := repositoryRow(t, "runpr")
	mergeGate := repositoryRow(t, "runpr-merge-gate")
	staff := repositoryRow(t, "staff")
	edits := map[string][2]string{
		"missing row":                            {review + "\n", ""},
		"missing staff row":                      {staff + "\n", ""},
		"repeated row":                           {review, review + "\n" + review},
		"repeated staff row":                     {staff, staff + "\n" + staff},
		"missing runpr-merge-gate row":           {mergeGate + "\n", ""},
		"repeated runpr-merge-gate row":          {mergeGate, mergeGate + "\n" + mergeGate},
		"unknown row":                            {review, review + "\n| `runpr-fast` | `/runpr` | OpenCode | `a` | `high` |"},
		"old row name":                           {review, rowWithCell(t, review, 0, "`runplan-sonnet+opus-review`")},
		"row name not code":                      {review, rowWithCell(t, review, 0, "runplan-standard+high-review")},
		"extra column":                           {review, review + " x |"},
		"four columns":                           {"| Row | Command | Agent | Model | Effort |", "| Row | Command | Agent | Model |"},
		"other agent":                            {runpr, rowWithCell(t, runpr, 2, "Codex")},
		"Antigravity agent":                      {runpr, rowWithCell(t, runpr, 2, "Antigravity")},
		"Claude model outside":                   {review, rowWithCell(t, rowWithCell(t, review, 2, "Claude Code"), 3, "`haiku`")},
		"Claude model as name":                   {review, rowWithCell(t, rowWithCell(t, review, 2, "Claude Code"), 3, "`claude-sonnet-5-5`")},
		"model not code":                         {review, rowWithCell(t, rowWithCell(t, review, 2, "Claude Code"), 3, "sonnet")},
		"OpenCode model blank":                   {low, rowWithCell(t, rowWithCell(t, low, 2, "OpenCode"), 3, "`DeepSeek  V4.1`")},
		"OpenCode model misspelled version":      {low, rowWithCell(t, rowWithCell(t, low, 2, "OpenCode"), 3, "`DeepSeek V4.1 Flash {Version} OpenCode Go`")},
		"Claude effort dash":                     {review, rowWithCell(t, rowWithCell(t, review, 2, "Claude Code"), 4, "`-`")},
		"Claude effort unknown":                  {review, rowWithCell(t, rowWithCell(t, review, 2, "Claude Code"), 4, "`ultra`")},
		"effort not code":                        {review, rowWithCell(t, review, 4, "medium")},
		"OpenCode effort spaces":                 {runpr, rowWithCell(t, rowWithCell(t, runpr, 2, "OpenCode"), 4, "`very high`")},
		"staff effort non-dash":                  {staff, rowWithCell(t, staff, 4, "`medium`")},
		"staff model dash":                       {staff, rowWithCell(t, staff, 3, "`-`")},
		"staff model uppercase":                  {staff, rowWithCell(t, staff, 3, "`Claude-Haiku-*`")},
		"staff model wildcard only":              {staff, rowWithCell(t, staff, 3, "`*`")},
		"staff model double wildcard":            {staff, rowWithCell(t, staff, 3, "`claude-haiku-**`")},
		"staff model space":                      {staff, rowWithCell(t, staff, 3, "`claude haiku`")},
		"staff other agent":                      {staff, rowWithCell(t, staff, 2, "Codex")},
		"empty command":                          {runpr, rowWithCell(t, runpr, 1, "")},
		"header changed":                         {"| Row | Command | Agent | Model | Effort |", "| Row | Command | Model | Agent | Effort |"},
		"heading twice":                          {"### PR title and squash subject\n", "### Command routing\n\n| Row | Command | Agent | Model | Effort |\n|---|---|---|---|---|\n\n### PR title and squash subject\n"},
		"heading missing":                        {"### Command routing\n", "### Command table\n"},
		"missing fixpr-other row":                {repositoryRow(t, "fixpr-other") + "\n", ""},
		"missing fixpr-documents row":            {repositoryRow(t, "fixpr-documents") + "\n", ""},
		"missing fixpr-high row":                 {repositoryRow(t, "fixpr-high") + "\n", ""},
		"missing fixpr-standard+high-review row": {repositoryRow(t, "fixpr-standard+high-review") + "\n", ""},
		"missing fixpr-low row":                  {repositoryRow(t, "fixpr-low") + "\n", ""},
		"repeated fixpr row":                     {repositoryRow(t, "fixpr-low"), repositoryRow(t, "fixpr-low") + "\n" + repositoryRow(t, "fixpr-low")},
		"fixpr unknown class":                    {repositoryRow(t, "fixpr-low"), repositoryRow(t, "fixpr-low") + "\n| `fixpr-unknown` | `/fixpr` | OpenCode | `a` | `high` |"},
		"fixpr other agent":                      {repositoryRow(t, "fixpr-high"), rowWithCell(t, repositoryRow(t, "fixpr-high"), 2, "Codex")},
		"fixpr model outside":                    {repositoryRow(t, "fixpr-documents"), rowWithCell(t, rowWithCell(t, repositoryRow(t, "fixpr-documents"), 2, "Claude Code"), 3, "`haiku`")},
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			edited := strings.Replace(doc, edit[0], edit[1], 1)
			if edited == doc {
				t.Fatalf("_context.md has no %q", edit[0])
			}
			if _, err := ParseRouting([]byte(edited)); !errors.Is(err, errRouting) {
				t.Errorf("error = %v, want errRouting", err)
			}
		})
	}
}

// TestReadRoutingFromOriginMain checks that the table is read from
// origin/main's _context.md in the worktree.
func TestReadRoutingFromOriginMain(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	rec.reply("git show refs/remotes/origin/main:.claude/commands/_context.md", repoContext(t))
	if _, err := ReadRouting(context.Background(), rec.commands(nil), "/work/tree"); err != nil {
		t.Fatal(err)
	}
	if calls := rec.recorded(); len(calls) != 1 || calls[0].dir != "/work/tree" {
		t.Errorf("calls = %+v", calls)
	}
}

// TestRoutingMergemainRow reads the repository's mergemain row as Claude
// Code, the only agent the row may name (its model is the table's to
// change), and a copy whose mergemain row names OpenCode as a table that is
// still read, with that agent: the restriction to Claude Code is the
// sender's, not the table reader's.
func TestRoutingMergemainRow(t *testing.T) {
	t.Parallel()
	doc := string(repoContext(t))
	routing, err := ParseRouting([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	route, err := routing.Route(paneinput.RouteMergemain)
	if err != nil {
		t.Fatal(err)
	}
	if route.Agent() != paneinput.AgentClaudeCode {
		t.Errorf("mergemain route agent = %d, want Claude Code", route.Agent())
	}
	row := repositoryRow(t, "mergemain")
	edited := strings.Replace(doc, row, rowWithCell(t, rowWithCell(t, row, 2, "OpenCode"), 3, "`DeepSeek V4.1 Flash 1017 OpenCode Go`"), 1)
	openCode, err := ParseRouting([]byte(edited))
	if err != nil {
		t.Fatalf("a mergemain row naming OpenCode: %v", err)
	}
	if route, err := openCode.Route(paneinput.RouteMergemain); err != nil || route.Agent() != paneinput.AgentOpenCode {
		t.Errorf("mergemain route = %+v, %v; want OpenCode", route, err)
	}
}

// TestFixprRouteMapsClassesToKeys checks that the route key of each routing
// class is the one of its own row, and that a class with no row has none.
func TestFixprRouteMapsClassesToKeys(t *testing.T) {
	t.Parallel()
	want := map[fixprroute.Class]paneinput.RouteKey{
		fixprroute.ClassDocuments:          paneinput.RouteFixprDocuments,
		fixprroute.ClassHigh:               paneinput.RouteFixprHigh,
		fixprroute.ClassStandardHighReview: paneinput.RouteFixprStandardReview,
		fixprroute.ClassLow:                paneinput.RouteFixprLow,
		fixprroute.ClassOther:              paneinput.RouteFixprOther,
	}
	for class, key := range want {
		if got, ok := fixprRoute(class); !ok || got != key {
			t.Errorf("fixprRoute(%q) = %d, %t; want %d", class.String(), got, ok, key)
		}
	}
	for _, class := range []fixprroute.Class{fixprroute.ClassUnknown, fixprroute.Class(99)} {
		if got, ok := fixprRoute(class); ok || got != paneinput.RouteUnknown {
			t.Errorf("fixprRoute(%d) = %d, %t; want no route", int(class), got, ok)
		}
	}
}

// TestReadRoutingAtCommit checks that the table is read from the named
// commit's _context.md, not from origin/main's ref, and that a zero commit is
// refused without running git.
func TestReadRoutingAtCommit(t *testing.T) {
	t.Parallel()
	const commit = "0123456789abcdef0123456789abcdef01234567"
	id, err := fixprroute.ParseCommitID(commit)
	if err != nil {
		t.Fatal(err)
	}
	rec := newRecorder(t)
	rec.reply("git show "+commit+":.claude/commands/_context.md", repoContext(t))
	routing, err := ReadRoutingAt(context.Background(), rec.commands(nil), "/work/tree", id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := routing.Route(paneinput.RouteFixprLow); err != nil {
		t.Errorf("fixpr-low route: %v", err)
	}
	if calls := rec.recorded(); len(calls) != 1 || calls[0].dir != "/work/tree" {
		t.Errorf("calls = %+v", calls)
	}
	zero := newRecorder(t)
	if _, err := ReadRoutingAt(context.Background(), zero.commands(nil), "/work/tree", fixprroute.CommitID{}); !errors.Is(err, errRouting) {
		t.Errorf("zero commit error = %v, want errRouting", err)
	}
	if calls := zero.recorded(); len(calls) != 0 {
		t.Errorf("a zero commit ran git: %+v", calls)
	}
}

// TestRoutingStaffRow checks the staff row: prefix and literal patterns in
// the modelpattern grammar, OpenCode as a readable non-Claude agent (the
// restriction to Claude Code is staff-start's, not the table reader's), and
// OpenCode routes with "-" effort.
func TestRoutingStaffRow(t *testing.T) {
	t.Parallel()
	doc := string(repoContext(t))
	staffRow := repositoryRow(t, "staff")

	// Prefix pattern on Claude Code parses cleanly and matches by prefix.
	prefixEdited := strings.Replace(doc, staffRow, rowWithCell(t, rowWithCell(t, staffRow, 2, "Claude Code"), 3, "`claude-haiku-*`"), 1)
	r1, err := ParseRouting([]byte(prefixEdited))
	if err != nil {
		t.Fatalf("staff row with Claude Code and prefix pattern: %v", err)
	}
	staff, err := r1.Staff()
	if err != nil || staff.Agent() != paneinput.AgentClaudeCode || staff.PatternText() != "claude-haiku-*" {
		t.Fatalf("staff = %+v, %v; want Claude Code claude-haiku-*", staff, err)
	}
	if !staff.Pattern().Matches("claude-haiku-4-5") || staff.Pattern().Matches("claude-opus-4-6") {
		t.Errorf("staff pattern %q match mismatch", staff.PatternText())
	}

	// Literal model ID and OpenCode agent both parse cleanly.
	edited := strings.Replace(doc, staffRow, rowWithCell(t, rowWithCell(t, staffRow, 2, "OpenCode"), 3, "`deepseek-chat`"), 1)
	if edited == doc {
		t.Fatal("staff row not replaced")
	}
	r2, err := ParseRouting([]byte(edited))
	if err != nil {
		t.Fatalf("staff row with OpenCode and literal model: %v", err)
	}
	s2, err := r2.Staff()
	if err != nil || s2.Agent() != paneinput.AgentOpenCode || s2.PatternText() != "deepseek-chat" || !s2.Pattern().Matches("deepseek-chat") {
		t.Errorf("s2 = %+v, %v", s2, err)
	}

	// OpenCode route with "-" effort parses cleanly and matches empty status-line effort.
	runprRow := repositoryRow(t, "runpr")
	ocNoEffortRow := rowWithCell(t, rowWithCell(t, rowWithCell(t, runprRow, 2, "OpenCode"), 3, "`DeepSeek V4.1 Flash 1017 OpenCode Go`"), 4, "`-`")
	noEffort := strings.Replace(doc, runprRow, ocNoEffortRow, 1)
	if noEffort == doc {
		t.Fatal("runpr row not replaced")
	}
	r3, err := ParseRouting([]byte(noEffort))
	if err != nil {
		t.Fatalf("OpenCode row with - effort: %v", err)
	}
	route, err := r3.Route(paneinput.RouteRunpr)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := route.EffortText(); err != nil || got != "-" || !route.OpenCodeEffort().Matches("") || route.OpenCodeEffort().Matches("high") {
		t.Errorf("OpenCode - effort = %q, %v", got, err)
	}
}

// TestRoutingChiefRowsUnchanged checks that changing the staff row's model to
// a value outside chief's Claude model grammar (such as "haiku" or a third-party
// model ID) or changing its agent leaves every route unchanged: the twelve
// chief sends to and the runpr-merge-gate row only staff sends to.
func TestRoutingChiefRowsUnchanged(t *testing.T) {
	t.Parallel()
	doc := string(repoContext(t))
	base, err := ParseRouting([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	staffRow := repositoryRow(t, "staff")
	for name, editedRow := range map[string]string{
		"haiku literal":      rowWithCell(t, staffRow, 3, "`haiku`"),
		"third-party prefix": rowWithCell(t, staffRow, 3, "`deepseek-v4-*`"),
		"opencode agent":     rowWithCell(t, rowWithCell(t, staffRow, 2, "OpenCode"), 3, "`deepseek-chat`"),
	} {
		t.Run(name, func(t *testing.T) {
			edited := strings.Replace(doc, staffRow, editedRow, 1)
			if edited == doc {
				t.Fatal("staff row not replaced")
			}
			got, err := ParseRouting([]byte(edited))
			if err != nil {
				t.Fatalf("ParseRouting: %v", err)
			}
			for _, key := range paneinput.RouteKeys() {
				wantRoute, err := base.Route(key)
				if err != nil {
					t.Fatal(err)
				}
				gotRoute, err := got.Route(key)
				if err != nil {
					t.Fatal(err)
				}
				if gotRoute != wantRoute {
					t.Errorf("route %d = %+v, want %+v", key, gotRoute, wantRoute)
				}
			}
		})
	}
}
