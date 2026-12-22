//go:build test

package main

import (
	"encoding"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	cmdrunnertestutil "github.com/isseis/yt2column/internal/cmdrunner/testutil"
	"github.com/isseis/yt2column/internal/doctestutil"
	"github.com/isseis/yt2column/internal/fixprguard"
	"github.com/isseis/yt2column/internal/fixprguard/fixprguardtest"
	"github.com/isseis/yt2column/internal/ghci"
	"github.com/isseis/yt2column/internal/gitstate"
)

// repoRoot returns the repository root, found from the package directory the
// test binary started in (the working directory is an isolated empty one).
func repoRoot() string { return filepath.Join(isolation.PackageDir, "..", "..") }

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	return doctestutil.ReadDoc(t, filepath.Join(repoRoot(), filepath.FromSlash(rel)))
}

// TestGuidePathExists: a usage error's diagnostic names the guide, and that
// file exists, so a user who sees the diagnostic can open it.
func TestGuidePathExists(t *testing.T) {
	t.Parallel()
	const guide = "docs/dev/guides/fixprguard_guide.md"
	r := newTestRun(t, t.TempDir(), t.TempDir(), nil)
	if code := r.Run(t); code != exitUsage {
		t.Fatalf("no arguments: exit %d, want %d (%s)", code, exitUsage, r.Stderr)
	}
	if want := "(see " + guide + ")"; !strings.Contains(r.Stderr.String(), want) {
		t.Errorf("stderr = %q, want it to contain %q", r.Stderr, want)
	}
	if _, err := os.Stat(filepath.Join(repoRoot(), guide)); err != nil {
		t.Errorf("the guide %q does not exist: %v", guide, err)
	}
}

// TestGuideCoversStopKindsAndScope: the guide names, in code spans, every stop
// kind the tool can print. In chapter 6, every deny-list item is in the
// execution-related file table and every allow-list item in the allow-list
// table. The values come from internal/fixprguard, so a kind or an item added
// there without the guide fails here. Reading the tables alone keeps a code
// span in the prose around them from standing in for a row.
func TestGuideCoversStopKindsAndScope(t *testing.T) {
	t.Parallel()
	guide := readRepoFile(t, guidePath)
	for _, kind := range fixprguard.StopKinds() {
		if !strings.Contains(guide, "`"+kind+"`") {
			t.Errorf("%s does not name stop kind `%s`", guidePath, kind)
		}
	}
	scope := section(guide, "## 6.")
	execTable := guideTable(scope, "**実行関連ファイル。**")
	allowTable := guideTable(scope, "**許可リスト。**")
	for _, table := range []struct {
		name, text string
		patterns   []string
	}{
		{"execution-related file", execTable, fixprguard.ExecutionFilePatterns()},
		{"allow-list", allowTable, fixprguard.AllowListPatterns()},
	} {
		for _, pattern := range table.patterns {
			if !strings.Contains(table.text, "`"+pattern+"`") {
				t.Errorf("%s: the %s table in chapter 6 does not list `%s`", guidePath, table.name, pattern)
			}
		}
	}
}

// TestGuideListsInteractionLimitsValues: the interaction-limits section of
// chapter 5 lists, in code spans, every state the tool prints in its state
// table and every reason in its reason table. Reading the two tables alone
// keeps the same value elsewhere in the guide (chapter 10 names several) from
// standing in for a row.
func TestGuideListsInteractionLimitsValues(t *testing.T) {
	t.Parallel()
	sub := subsection(readRepoFile(t, guidePath), "### `interaction-limits PR`")
	states := guideTable(sub, "**状態。**")
	reasons := guideTable(sub, "**確かめられない理由。**")
	if states == "" || reasons == "" {
		t.Fatalf("%s: the interaction-limits section has no state table or no reason table", guidePath)
	}
	for _, state := range fixprguard.InteractionStates() {
		name, err := state.MarshalText()
		if err != nil {
			t.Fatalf("MarshalText(%d) = %v", state, err)
		}
		if !strings.Contains(states, "`"+string(name)+"`") {
			t.Errorf("%s: the interaction-limits state table does not list `%s`", guidePath, name)
		}
	}
	for _, reason := range fixprguard.UnverifiableReasons() {
		if !strings.Contains(reasons, "`"+string(reason)+"`") {
			t.Errorf("%s: the interaction-limits reason table does not list `%s`", guidePath, reason)
		}
	}
}

type guideValueListing struct {
	marker string
	names  []string
}

func marshalEnumNames[T encoding.TextMarshaler](t *testing.T, vals []T) []string {
	t.Helper()
	names := make([]string, 0, len(vals))
	for _, v := range vals {
		name, err := v.MarshalText()
		if err != nil {
			t.Fatalf("MarshalText(%v) = %v", v, err)
		}
		names = append(names, string(name))
	}
	return names
}

func checkGuideValueTables(t *testing.T, sectionName, heading string, listings []guideValueListing) {
	t.Helper()
	sub := subsection(readRepoFile(t, guidePath), heading)
	for _, l := range listings {
		table := guideTable(sub, l.marker)
		if table == "" {
			t.Errorf("%s: the %s section has no table after %s", guidePath, sectionName, l.marker)
			continue
		}
		for _, name := range l.names {
			if !strings.Contains(table, "`"+name+"`") {
				t.Errorf("%s: the %s table after %s does not list `%s`", guidePath, sectionName, l.marker, name)
			}
		}
	}
}

// TestGuideListsReviewStateValues: the review-state section of chapter 5
// lists, in code spans, every profile, state, auto-review state, unreadable
// reason, indeterminate reason and run kind the tool prints, each in its own
// table. Reading the tables alone keeps the same word elsewhere in the section
// from standing in for a row.
func TestGuideListsReviewStateValues(t *testing.T) {
	t.Parallel()
	checkGuideValueTables(t, "review-state", "### `review-state ", []guideValueListing{
		{"**プロファイル。**", marshalEnumNames(t, fixprguard.ReviewProfiles())},
		{"**状態。**", marshalEnumNames(t, fixprguard.RequestStates())},
		{"**自動の PR レビューの状態。**", marshalEnumNames(t, fixprguard.AutoReviewStates())},
		{"**読めない理由。**", marshalEnumNames(t, fixprguard.UnreadableReasons())},
		{"**決まらない理由。**", marshalEnumNames(t, fixprguard.IndeterminateReasons())},
		// The classification table of the section, which names the kinds the
		// tool prints for a check run across all profiles.
		{"**応答の分類。**", marshalEnumNames(t, fixprguard.RunKinds())},
	})
}

// TestGuideListsRelayTakeValues: the relay-take section of chapter 5 lists
// every comparison result, location kind, and rejection rule the tool prints,
// each in its own table.
func TestGuideListsRelayTakeValues(t *testing.T) {
	t.Parallel()
	checkGuideValueTables(t, "relay-take", "### `relay-take ", []guideValueListing{
		{"**比べの結果。**", marshalEnumNames(t, fixprguard.Comparisons())},
		{"**場所の種類。**", marshalEnumNames(t, fixprguard.LocationKinds())},
		{"**拒否の規則。**", marshalEnumNames(t, fixprguard.RelayRejections())},
	})
}

// TestGuideListsMentionsValues: the mentions section of chapter 5 lists every
// state, unreadable reason, stage, and source in its own table.
func TestGuideListsMentionsValues(t *testing.T) {
	t.Parallel()
	checkGuideValueTables(t, "mentions", "### `mentions ", []guideValueListing{
		{"**状態。**", marshalEnumNames(t, fixprguard.MentionScanStates())},
		{"**読めない理由。**", marshalEnumNames(t, fixprguard.UnreadableReasons())},
		{"**段。**", marshalEnumNames(t, fixprguard.MentionScanStages())},
		{"**発生元。**", marshalEnumNames(t, fixprguard.MentionSources())},
	})
}

// TestGuideListsCIChecksValues: the ci-checks section of chapter 5 lists every
// ghci state and unreadable reason in its own table.
func TestGuideListsCIChecksValues(t *testing.T) {
	t.Parallel()
	checkGuideValueTables(t, "ci-checks", "### `ci-checks ", []guideValueListing{
		{"**状態。**", marshalEnumNames(t, ghci.States())},
		{"**読めない理由。**", marshalEnumNames(t, ghci.UnreadableReasons())},
	})
}

// TestGuideListsPRStateValues: the pr-state section of chapter 5 lists every
// item and every headMatch result and reason, each in its own table, and the
// table of chapter 4 has a row for every flag pr-state takes that names
// pr-state.
func TestGuideListsPRStateValues(t *testing.T) {
	t.Parallel()
	checkGuideValueTables(t, cmdPRState, "### `pr-state ", []guideValueListing{
		{"**項目。**", marshalEnumNames(t, prStateItems())},
		{"**一致の結果。**", marshalEnumNames(t, fixprguard.HeadMatchResults())},
		{"**一致の理由。**", marshalEnumNames(t, fixprguard.HeadMatchReasons())},
	})
	checkChapter4NamesSubcommand(t, cmdPRState)
}

// TestGuideListsWaitValues: the wait section of chapter 5 lists every
// target, return reason, whole-wait limit, and limit item, each in its own
// table, and the table of chapter 4 has a row for every flag wait takes that
// names wait.
func TestGuideListsWaitValues(t *testing.T) {
	t.Parallel()
	sub := subsection(readRepoFile(t, guidePath), "### `wait ")
	for _, l := range []guideValueListing{
		{"**待つ対象。**", marshalEnumNames(t, fixprguard.WaitTargets())},
		{"**戻る理由。**", marshalEnumNames(t, fixprguard.WaitReturns())},
		{"**待機全体の上限。**", marshalEnumNames(t, fixprguard.WaitLimits())},
		{"**上限の項目。**", marshalEnumNames(t, fixprguard.WaitLimitItems())},
	} {
		// Each value is a row of its own, in any order: another row's text
		// naming the value does not stand in for it.
		got := slices.Sorted(slices.Values(firstCells(guideTable(sub, l.marker))))
		if want := slices.Sorted(slices.Values(l.names)); !slices.Equal(got, want) {
			t.Errorf("%s: the wait table after %s has the rows %q, want %q", guidePath, l.marker, got, want)
		}
	}
	checkChapter4NamesSubcommand(t, cmdWait)
}

// firstCells returns the code span of the first cell of each body row of
// table, in order: the header row and the delimiter row are skipped, and a
// first cell that is not one code span gives "".
func firstCells(table string) []string {
	var cells []string
	for i, line := range slices.Collect(strings.Lines(table)) {
		if i < 2 {
			continue
		}
		cell, _, _ := strings.Cut(strings.TrimPrefix(line, "|"), "|")
		cell = strings.TrimSpace(cell)
		name, opened := strings.CutPrefix(cell, "`")
		name, closed := strings.CutSuffix(name, "`")
		if !opened || !closed || strings.Contains(name, "`") {
			name = ""
		}
		cells = append(cells, name)
	}
	return cells
}

// checkChapter4NamesSubcommand fails unless the table of chapter 4 has a row
// for every flag the subcommand takes, and each such row names it.
func checkChapter4NamesSubcommand(t *testing.T, name string) {
	t.Helper()
	rows := map[string]string{}
	for line := range strings.Lines(section(readRepoFile(t, guidePath), "## 4. ")) {
		if rest, ok := strings.CutPrefix(line, "| `--"); ok {
			flag, _, _ := strings.Cut(rest, " ")
			flag, _, _ = strings.Cut(flag, "`")
			rows[flag] = line
		}
	}
	for _, flag := range specs[name].flags {
		row, ok := rows[flag]
		if !ok {
			t.Errorf("%s: chapter 4 has no row for --%s", guidePath, flag)
			continue
		}
		if !strings.Contains(row, "`"+name+"`") {
			t.Errorf("%s: chapter 4's row for --%s does not name `%s`", guidePath, flag, name)
		}
	}
}

// guideTable returns the lines of the first table after the line of doc that
// starts with marker. It returns "" when there is no such line or another
// bold heading comes before a table, so a missing table never borrows the
// next one.
func guideTable(doc, marker string) string {
	_, rest, ok := strings.Cut(doc, "\n"+marker)
	if !ok {
		return ""
	}
	_, rest, _ = strings.Cut(rest, "\n")
	var table strings.Builder
	for line := range strings.Lines(rest) {
		switch {
		case strings.HasPrefix(line, "|"):
			table.WriteString(line)
		case table.Len() > 0, strings.HasPrefix(line, "**"):
			return table.String()
		}
	}
	return table.String()
}

// TestGuideTable: guideTable takes the table's lines only, stops where the
// table ends, and finds nothing for a missing marker or table.
func TestGuideTable(t *testing.T) {
	t.Parallel()
	doc := "## 6\n**A.** a `p`\n\n| h |\n|---|\n| `x` |\nafter `y`\n\n| `w` |\n**B.** b\n**C.** c\n\n| `z` |\n"
	for _, tc := range []struct {
		name   string
		doc    string
		marker string
		want   string
	}{
		{"stops_at_table_end", doc, "**A.**", "| h |\n|---|\n| `x` |\n"},
		{"table_after_prose", doc, "**C.**", "| `z` |\n"},
		// Bullets and a paragraph between the marker and the table, as in
		// the guide.
		{"table_after_bullets", "x\n**E.** e\n- bullet `q`\npara\n\n| `v` |\n", "**E.**", "| `v` |\n"},
		// The next bold heading comes before any table.
		{"no_table_before_next_heading", doc, "**B.**", ""},
		{"missing_marker", doc, "**D.**", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := guideTable(tc.doc, tc.marker); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// Placeholders the command documents write instead of literal reviewer logins,
// profiles, or review request strings.
const (
	reviewerPlaceholder        = "<reviewer>"
	prReviewerPlaceholder      = "<pr-reviewer>"
	prProfilePlaceholder       = "<pr-profile>"
	acceptedRequestPlaceholder = "\"<accepted-request>\""
	observedBotPlaceholder     = "<observed-bot>"
	reviewPlaceholder          = "<review>"
	reviewRequestPlaceholder   = "\"<review-request>\""
)

var (
	errReviewerCount    = errors.New("--reviewer not given exactly once")
	errReviewerValue    = errors.New("--reviewer is not the placeholder")
	errProfileValue     = errors.New("--profile is not the placeholder")
	errRequestCount     = errors.New("--request not given exactly once")
	errRequestValue     = errors.New("--request is not the placeholder")
	errObservedBotCount = errors.New("--observed-bot not given exactly once")
	errObservedBotValue = errors.New("--observed-bot is not the placeholder")
	errPlaceholderCount = errors.New("value flag not given exactly once")
	errPlaceholderValue = errors.New("value flag is not its placeholder")
)

// prStatePlaceholders are the placeholders of pr-state's value flags; a
// documented pr-state call gives each flag of the items it reads exactly once.
var prStatePlaceholders = map[string]string{
	flagReviewer:      reviewerPlaceholder,
	flagObservedBot:   observedBotPlaceholder,
	flagRequest:       acceptedRequestPlaceholder,
	flagReview:        reviewPlaceholder,
	flagReviewRequest: reviewRequestPlaceholder,
}

// headPlaceholder is the placeholder of pr-state's --head value.
const headPlaceholder = "<head>"

// checkDocumentedPRState checks a documented pr-state call: its shape passes
// the tool's own check (each value flag only with the item that takes it),
// each repeatable value flag it gives appears once, as its placeholder, and
// --head, when given, is its placeholder.
func checkDocumentedPRState(inv invocation) error {
	if _, err := prStateItemsOf(inv); err != nil {
		return err
	}
	for flag, want := range prStatePlaceholders {
		values := inv.multi[flag]
		if len(values) == 0 {
			continue
		}
		if len(values) != 1 {
			return fmt.Errorf("%w: --%s: %d values", errPlaceholderCount, flag, len(values))
		}
		if values[0] != want {
			return fmt.Errorf("%w: --%s: %q", errPlaceholderValue, flag, values[0])
		}
	}
	if head, ok := inv.values[flagHead]; ok && head != headPlaceholder {
		return fmt.Errorf("%w: --%s: %q", errPlaceholderValue, flagHead, head)
	}
	return nil
}

// waitPlaceholders are the placeholders of wait's value flags; a documented
// wait call gives each flag it passes exactly once, as its placeholder. The
// lists are quoted, since an empty list is an empty argument; the token is
// not, since it never holds a shell character.
var waitPlaceholders = func() map[string]string {
	m := maps.Clone(prStatePlaceholders)
	m[flagHead] = headPlaceholder
	m[flagResume] = "<resume>"
	m[flagKnownThreads] = "\"<known-threads>\""
	m[flagWaitingRows] = "\"<waiting-rows>\""
	m[flagApprovedURLs] = "\"<approved-urls>\""
	m[flagPostedRequest] = "<posted-id>"
	return m
}()

// checkDocumentedWait checks a documented wait call: its shape passes the
// tool's own shape check, which reads no value, and each value flag it
// gives appears once, as its placeholder.
func checkDocumentedWait(inv invocation) error {
	if _, err := waitTargetOf(inv); err != nil {
		return err
	}
	for flag, want := range waitPlaceholders {
		values := inv.multi[flag]
		if v, ok := inv.values[flag]; ok {
			values = []string{v}
		}
		if len(values) == 0 {
			continue
		}
		if len(values) != 1 {
			return fmt.Errorf("%w: --%s: %d values", errPlaceholderCount, flag, len(values))
		}
		if values[0] != want {
			return fmt.Errorf("%w: --%s: %q", errPlaceholderValue, flag, values[0])
		}
	}
	return nil
}

// checkDocumentedReviewer checks a parsed documented call: subcommands taking
// --reviewer must pass it once with their placeholder (<pr-reviewer> for
// review-state, <reviewer> for the rest), review-state must also pass
// --profile <pr-profile> and one --request "<accepted-request>", and mentions
// must pass one --observed-bot <observed-bot> and one --request
// "<accepted-request>". A pr-state call is checked by checkDocumentedPRState,
// and a wait call by checkDocumentedWait.
func checkDocumentedReviewer(inv invocation) error {
	switch inv.name {
	case cmdPRState:
		return checkDocumentedPRState(inv)
	case cmdWait:
		return checkDocumentedWait(inv)
	}
	if slices.Contains(specs[inv.name].flags, flagReviewer) {
		values := inv.multi[flagReviewer]
		if len(values) != 1 {
			return fmt.Errorf("%w: %d values", errReviewerCount, len(values))
		}
		wantReviewer := reviewerPlaceholder
		if inv.name == cmdReviewState {
			wantReviewer = prReviewerPlaceholder
		}
		if values[0] != wantReviewer {
			return fmt.Errorf("%w: %q", errReviewerValue, values[0])
		}
	}
	if inv.name == cmdReviewState {
		if got := inv.values[flagProfile]; got != prProfilePlaceholder {
			return fmt.Errorf("%w: %q", errProfileValue, got)
		}
		reqs := inv.multi[flagRequest]
		if len(reqs) != 1 {
			return fmt.Errorf("%w: %d values", errRequestCount, len(reqs))
		}
		if reqs[0] != acceptedRequestPlaceholder {
			return fmt.Errorf("%w: %q", errRequestValue, reqs[0])
		}
	}
	if inv.name == cmdMentions {
		bots := inv.multi[flagObservedBot]
		if len(bots) != 1 {
			return fmt.Errorf("%w: %d values", errObservedBotCount, len(bots))
		}
		if bots[0] != observedBotPlaceholder {
			return fmt.Errorf("%w: %q", errObservedBotValue, bots[0])
		}
		reqs := inv.multi[flagRequest]
		if len(reqs) != 1 {
			return fmt.Errorf("%w: %d values", errRequestCount, len(reqs))
		}
		if reqs[0] != acceptedRequestPlaceholder {
			return fmt.Errorf("%w: %q", errRequestValue, reqs[0])
		}
	}
	return nil
}

// documentedInvocations returns the argument lists of the fixprguard calls in
// doc's fenced code blocks, one per line that starts with "fixprguard ". A
// blockquote marker is dropped first, so a block inside an agent prompt is
// read too.
func documentedInvocations(doc string) [][]string {
	var calls [][]string
	inBlock := false
	for line := range strings.Lines(doc) {
		trimmed := strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(trimmed, ">"); ok {
			trimmed = strings.TrimSpace(rest)
		}
		if strings.HasPrefix(trimmed, "```") {
			inBlock = !inBlock
			continue
		}
		if rest, ok := strings.CutPrefix(trimmed, "fixprguard "); inBlock && ok {
			calls = append(calls, strings.Fields(rest))
		}
	}
	return calls
}

// TestDocumentedInvocationsParse runs every fixprguard call written in
// fixpr.md, runpr.md, _lib/pr-review-request.md, and relayreview.md through
// the tool's own command-line parser: the
// subcommand, the flag names, the positional argument, and --protocol must be
// what this binary accepts, and --reviewer must be given once, as the
// placeholder for the names in _context.md. Each document must also call the
// subcommands it uses.
func TestDocumentedInvocationsParse(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		rel   string
		want  []string
		items []prStateItem
	}{
		{".claude/commands/fixpr.md", []string{cmdPRState, cmdBegin, cmdFence, cmdInspect, cmdFinish, cmdPush, cmdReply, cmdEditPR, cmdAppendPR}, []prStateItem{itemInteractionLimits, itemMentions}},
		{".claude/commands/runpr.md", []string{cmdPRState, cmdWait, cmdReviewBegin, cmdReviewCheck, cmdReviewPush, cmdReply, cmdEditPR}, prStateItems()},
		{".claude/commands/_lib/pr-review-request.md", []string{cmdPRState, cmdWait, cmdReviewBegin, cmdReviewCheck, cmdReviewPush, cmdAppendPR}, []prStateItem{itemHead, itemInteractionLimits, itemMentions, itemReviewState}},
		{".claude/commands/relayreview.md", []string{cmdRelayCheck, cmdRelayPrompt, cmdRelayTake, cmdRelayChanges, cmdRelayFinish, cmdRelayRecord, cmdRelayPush, cmdRelaySection}, nil},
	} {
		calls := documentedInvocations(readRepoFile(t, tc.rel))
		seen := map[string]struct{}{}
		read := map[prStateItem]struct{}{}
		for _, args := range calls {
			inv, err := parse(args)
			if err != nil {
				t.Errorf("%s: fixprguard %s: %v", tc.rel, strings.Join(args, " "), err)
				continue
			}
			seen[inv.name] = struct{}{}
			if err := checkDocumentedReviewer(inv); err != nil {
				t.Errorf("%s: fixprguard %s: %v", tc.rel, inv.name, err)
			}
			if inv.name == cmdPRState {
				items, _ := prStateItemsOf(inv)
				for _, item := range items {
					read[item] = struct{}{}
				}
			}
		}
		for _, name := range tc.want {
			if _, ok := seen[name]; !ok {
				t.Errorf("%s has no fixprguard %s call", tc.rel, name)
			}
		}
		var gotItems []prStateItem
		for _, item := range prStateItems() {
			if _, ok := read[item]; ok {
				gotItems = append(gotItems, item)
			}
		}
		if !slices.Equal(gotItems, tc.items) {
			t.Errorf("%s: pr-state calls read the items %v, want %v", tc.rel, itemNames(gotItems), itemNames(tc.items))
		}
	}
}

// itemNames names items, for a test's message.
func itemNames(items []prStateItem) []string {
	names := make([]string, 0, len(items))
	for _, item := range items {
		names = append(names, mustName(item))
	}
	return names
}

// TestCheckDocumentedReviewer runs the documented-call check on synthesized
// calls, so a check loosened later fails here and not only when a document
// happens to break it.
func TestCheckDocumentedReviewer(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		args []string
		want error
	}{
		{"one_placeholder", args(cmdList, "--reviewer", reviewerPlaceholder, testPR), nil},
		{"no_reviewer_subcommand", args(cmdHead, testPR), nil},
		{"ci_checks_subcommand", args(cmdCIChecks, "--head", "<head>", testPR), nil},
		{"review_state_placeholders", args(cmdReviewState, "--profile", prProfilePlaceholder, "--reviewer", prReviewerPlaceholder, "--request", acceptedRequestPlaceholder, testPR), nil},
		{"review_state_wrong_profile", args(cmdReviewState, "--profile", "coderabbit", "--reviewer", prReviewerPlaceholder, "--request", acceptedRequestPlaceholder, testPR), errProfileValue},
		{"review_state_wrong_reviewer", args(cmdReviewState, "--profile", prProfilePlaceholder, "--reviewer", reviewerPlaceholder, "--request", acceptedRequestPlaceholder, testPR), errReviewerValue},
		{"review_state_wrong_request", args(cmdReviewState, "--profile", prProfilePlaceholder, "--reviewer", prReviewerPlaceholder, "--request", "literal", testPR), errRequestValue},
		{"review_state_two_requests", args(cmdReviewState, "--profile", prProfilePlaceholder, "--reviewer", prReviewerPlaceholder, "--request", acceptedRequestPlaceholder, "--request", acceptedRequestPlaceholder, testPR), errRequestCount},
		{"mentions_placeholders", args(cmdMentions, "--observed-bot", observedBotPlaceholder, "--request", acceptedRequestPlaceholder, testPR), nil},
		{"mentions_wrong_bot", args(cmdMentions, "--observed-bot", "coderabbit=coderabbitai", "--request", acceptedRequestPlaceholder, testPR), errObservedBotValue},
		{"mentions_two_bots", args(cmdMentions, "--observed-bot", observedBotPlaceholder, "--observed-bot", observedBotPlaceholder, "--request", acceptedRequestPlaceholder, testPR), errObservedBotCount},
		{"mentions_wrong_request", args(cmdMentions, "--observed-bot", observedBotPlaceholder, "--request", "literal", testPR), errRequestValue},
		{"mentions_two_requests", args(cmdMentions, "--observed-bot", observedBotPlaceholder, "--request", acceptedRequestPlaceholder, "--request", acceptedRequestPlaceholder, testPR), errRequestCount},
		{"pr_state_without_list", args(cmdPRState, "--read", "mentions", "--observed-bot", observedBotPlaceholder, "--request", acceptedRequestPlaceholder, testPR), nil},
		{"pr_state_placeholders", args(cmdPRState, "--read", "review-state", "--read", "list", "--review", reviewPlaceholder, "--review-request", reviewRequestPlaceholder, "--reviewer", reviewerPlaceholder, testPR), nil},
		{"pr_state_reviewer_without_list", args(cmdPRState, "--read", "head", "--reviewer", reviewerPlaceholder, testPR), errUsage},
		{"pr_state_two_reviewers", args(cmdPRState, "--read", "list", "--reviewer", reviewerPlaceholder, "--reviewer", reviewerPlaceholder, testPR), errPlaceholderCount},
		{"pr_state_wrong_review", args(cmdPRState, "--read", "review-state", "--review", "coderabbit=coderabbitai", "--review-request", reviewRequestPlaceholder, testPR), errPlaceholderValue},
		{"pr_state_wrong_review_request", args(cmdPRState, "--read", "review-state", "--review", reviewPlaceholder, "--review-request", acceptedRequestPlaceholder, testPR), errPlaceholderValue},
		{"pr_state_head", args(cmdPRState, "--read", "ci-checks", "--head", headPlaceholder, testPR), nil},
		{"pr_state_wrong_head", args(cmdPRState, "--read", "ci-checks", "--head", strings.Repeat("a", 40), testPR), errPlaceholderValue},
		{"wait_ci_start", args(cmdWait, "--for", "ci", "--start", "--head", headPlaceholder, "--known-threads", "\"<known-threads>\"", "--reviewer", reviewerPlaceholder, testPR), nil},
		{"wait_reviews_start", args(cmdWait, "--for", "reviews", "--start", "--observed-bot", observedBotPlaceholder, "--request", acceptedRequestPlaceholder,
			"--review", reviewPlaceholder, "--review-request", reviewRequestPlaceholder, "--waiting-rows", "\"<waiting-rows>\"", "--approved-urls", "\"<approved-urls>\"", testPR), nil},
		{"wait_chosen_resume", args(cmdWait, "--for", "chosen-review", "--resume", "<resume>", "--observed-bot", observedBotPlaceholder, "--request", acceptedRequestPlaceholder,
			"--review", reviewPlaceholder, "--review-request", reviewRequestPlaceholder, "--approved-urls", "\"<approved-urls>\"", "--posted-request", "<posted-id>", testPR), nil},
		{"wait_shape", args(cmdWait, "--for", "reviews", "--resume", "<resume>", "--observed-bot", observedBotPlaceholder, "--request", acceptedRequestPlaceholder,
			"--review", reviewPlaceholder, "--review-request", reviewRequestPlaceholder, "--waiting-rows", "\"<waiting-rows>\"", testPR), errUsage},
		{"wait_unquoted_list", args(cmdWait, "--for", "ci", "--start", "--head", headPlaceholder, "--known-threads", "<known-threads>", "--reviewer", reviewerPlaceholder, testPR), errPlaceholderValue},
		{"wait_quoted_resume", args(cmdWait, "--for", "ci", "--resume", "\"<resume>\"", "--head", headPlaceholder, "--known-threads", "\"<known-threads>\"", "--reviewer", reviewerPlaceholder, testPR), errPlaceholderValue},
		{"wait_literal_head", args(cmdWait, "--for", "ci", "--start", "--head", strings.Repeat("a", 40), "--known-threads", "\"<known-threads>\"", "--reviewer", reviewerPlaceholder, testPR), errPlaceholderValue},
		{"wait_two_reviewers", args(cmdWait, "--for", "ci", "--start", "--head", headPlaceholder, "--known-threads", "\"<known-threads>\"", "--reviewer", reviewerPlaceholder, "--reviewer", reviewerPlaceholder, testPR), errPlaceholderCount},
		{"two_placeholders", args(cmdBegin, "--reviewer", reviewerPlaceholder, "--reviewer", reviewerPlaceholder, testPR), errReviewerCount},
		{"placeholder_and_name", args(cmdBegin, "--reviewer", reviewerPlaceholder, "--reviewer", testReviewer, testPR), errReviewerCount},
		{"name_itself", args(cmdInspect, "--reviewer", testReviewer, "--baseline", "<b>", testPR), errReviewerValue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			inv, err := parse(tc.args)
			if err != nil {
				t.Fatalf("parse(%q) = %v", tc.args, err)
			}
			if err := checkDocumentedReviewer(inv); !errors.Is(err, tc.want) {
				t.Errorf("checkDocumentedReviewer = %v, want %v", err, tc.want)
			}
		})
	}
}

// singleLine returns the one line of doc that starts with prefix, failing when
// there is none or more than one.
func singleLine(t *testing.T, rel, doc, prefix string) string {
	t.Helper()
	var found []string
	for line := range strings.Lines(doc) {
		if strings.HasPrefix(line, prefix) {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		t.Errorf("%s has %d lines starting with %q, want 1", rel, len(found), prefix)
		return ""
	}
	return found[0]
}

// section returns the text of doc from the heading line that starts with
// heading up to the next level-2 heading.
func section(doc, heading string) string { return cutSection(doc, heading, "\n## ") }

// subsection returns the text of doc from the line that starts with heading
// up to the next heading of level 2 or 3.
func subsection(doc, heading string) string { return cutSection(doc, heading, "\n## ", "\n### ") }

// cutSection returns the text of doc from the line that starts with heading
// up to the first of ends, or "" when there is no such line.
func cutSection(doc, heading string, ends ...string) string {
	_, rest, ok := strings.Cut(doc, "\n"+heading)
	if !ok {
		return ""
	}
	end := len(rest)
	for _, next := range ends {
		if i := strings.Index(rest, next); i >= 0 && i < end {
			end = i
		}
	}
	return rest[:end]
}

// TestGuideDescribesReviewerList: the subcommand headings that write
// "--reviewer LOGIN" in the guide are exactly the subcommands whose spec takes
// --reviewer, and the ones that write "--reviewer LOGIN ..." (a name repeated
// once per reviewer) are those but review-state, which takes one name. A
// subcommand that starts or stops taking the flag fails here until the guide
// changes too.
func TestGuideDescribesReviewerList(t *testing.T) {
	t.Parallel()
	takesReviewer := map[string]struct{}{}
	repeats := map[string]struct{}{}
	for name, sp := range specs {
		if slices.Contains(sp.flags, flagReviewer) {
			takesReviewer[name] = struct{}{}
			if name != cmdReviewState {
				repeats[name] = struct{}{}
			}
		}
	}
	headed := map[string]struct{}{}
	headedRepeating := map[string]struct{}{}
	for line := range strings.Lines(readRepoFile(t, guidePath)) {
		rest, ok := strings.CutPrefix(line, "### `")
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(rest, " ")
		if strings.Contains(rest, "--reviewer LOGIN") {
			headed[name] = struct{}{}
		}
		if strings.Contains(rest, "--reviewer LOGIN ...") {
			headedRepeating[name] = struct{}{}
		}
	}
	if !maps.Equal(headed, takesReviewer) {
		t.Errorf("headings with --reviewer LOGIN are %v, want the subcommands taking --reviewer %v", slices.Sorted(maps.Keys(headed)), slices.Sorted(maps.Keys(takesReviewer)))
	}
	if !maps.Equal(headedRepeating, repeats) {
		t.Errorf("headings with --reviewer LOGIN ... are %v, want the subcommands taking it repeatedly %v", slices.Sorted(maps.Keys(headedRepeating)), slices.Sorted(maps.Keys(repeats)))
	}
}

// protocolFlag and protocolOutput match the spellings the documents use:
// --protocol N or --protocol=N, and "protocol":N with optional space.
var (
	protocolFlag   = regexp.MustCompile("--protocol[ =]([0-9]+)")
	protocolOutput = regexp.MustCompile(`"protocol":\s*([0-9]+)`)
)

// TestDocumentedProtocolMatches: every protocol number the documents write
// is the binary's Protocol: each --protocol N in the guide and in every
// command document under .claude/commands (prose included, not only code
// blocks) outside another tool's call, each "protocol":N of the output examples in the guide and runpr.md
// (the command document that shows fixprguard's output), and the current
// number chapter 4 of the guide states. The guide must write each at least
// once, so a guide that stops writing them is not read as agreeing; that
// fixpr.md and runpr.md write them is TestDocumentedInvocationsParse's check.
func TestDocumentedProtocolMatches(t *testing.T) {
	t.Parallel()
	want := strconv.Itoa(fixprguard.Protocol)
	check := func(rel, doc string, re *regexp.Regexp, required bool) {
		t.Helper()
		found := re.FindAllStringSubmatch(doc, -1)
		if required && len(found) == 0 {
			t.Errorf("%s has no %s", rel, re)
		}
		for _, m := range found {
			if m[1] != want {
				t.Errorf("%s: %q, want %s", rel, m[0], want)
			}
		}
	}
	for _, rel := range doctestutil.CommandDocs(t, repoRoot()) {
		for _, text := range fixprguardProtocolMismatches(readRepoFile(t, rel)) {
			t.Errorf("%s: %q, want %s", rel, text, want)
		}
	}
	check(".claude/commands/runpr.md", readRepoFile(t, ".claude/commands/runpr.md"), protocolOutput, true)
	guide := readRepoFile(t, guidePath)
	check(guidePath, guide, protocolFlag, true)
	check(guidePath, guide, protocolOutput, true)
	check(guidePath, singleLine(t, guidePath, guide, "| `--protocol N` |"), regexp.MustCompile("現在の番号は `([0-9]+)`"), true)
}

// fixprguardProtocolMismatches returns the --protocol flags of doc that this
// guard checks, every one doctestutil.ProtocolFlags gives to fixprguard or to
// no tool, whose value is not Protocol. Another tool's flags are its own
// guard's.
func fixprguardProtocolMismatches(doc string) []string {
	var mismatches []string
	for _, f := range doctestutil.ProtocolFlags(doc) {
		if (f.Tool == doctestutil.ToolFixprguard || f.Tool == "") && f.Value != strconv.Itoa(fixprguard.Protocol) {
			mismatches = append(mismatches, f.Text)
		}
	}
	return mismatches
}

// TestFixprguardProtocolMismatches: the check skips the other tools' flags
// only, so a wrong number in a fixprguard call, or in prose naming no tool,
// is still found next to another tool's call.
func TestFixprguardProtocolMismatches(t *testing.T) {
	t.Parallel()
	right := strconv.Itoa(fixprguard.Protocol)
	wrong := strconv.Itoa(fixprguard.Protocol + 1)
	for _, tc := range []struct {
		name string
		doc  string
		want []string
	}{
		{"chief_call_skipped", "chief snapshot --protocol " + wrong + "\n", nil},
		{"wrong_fixprguard_call_after_chief", "chief snapshot --protocol " + wrong + " && fixprguard head --protocol " + wrong + "\n", []string{"--protocol " + wrong}},
		{"mergepr_call_skipped", "mergepr discard --protocol " + wrong + " --state s\n", nil},
		{"wrong_fixprguard_call_after_mergepr", "mergepr discard --protocol " + wrong + " --state s && fixprguard head --protocol " + wrong + "\n", []string{"--protocol " + wrong}},
		{"wrong_number_in_prose", "pass `--protocol=" + wrong + "`\n", []string{"--protocol=" + wrong}},
		{"right_number", "fixprguard head --protocol " + right + "\n", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := fixprguardProtocolMismatches(tc.doc); !slices.Equal(got, tc.want) {
				t.Errorf("mismatches = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestGuideDescribesMentionCheck: the guide names, in 7.1 and 7.2, every
// mention reply, edit-pr, append-pr, and finish reject, taking the values from
// internal/fixprguard, so changing RejectedMentions without the guide fails
// here. Whether the prose around them is right is checked by review, not
// pinned by wording.
func TestGuideDescribesMentionCheck(t *testing.T) {
	t.Parallel()
	mentions := fixprguard.RejectedMentions()
	if len(mentions) == 0 {
		t.Fatal("fixprguard.RejectedMentions() is empty")
	}
	guide := readRepoFile(t, guidePath)
	for _, heading := range []string{"### 7.1", "### 7.2"} {
		sub := subsection(guide, heading)
		for _, m := range mentions {
			mention := "`" + m + "`"
			if !strings.Contains(sub, mention) {
				t.Errorf("%s %s does not name %s", guidePath, heading, mention)
			}
		}
	}
}

// TestCutSection: the extraction the guards read through stops where it
// should. A section that ran on would let a later passage supply a phrase
// the checked one lacks.
func TestCutSection(t *testing.T) {
	t.Parallel()
	doc := "intro\n## A\na\n### B\nb\n### C\nc\n## D\nd\n### E\ne\n"
	for _, tc := range []struct {
		name string
		got  string
		want string
	}{
		{"section_runs_past_level_3", section(doc, "## A"), "\na\n### B\nb\n### C\nc"},
		{"subsection_stops_at_level_3", subsection(doc, "### B"), "\nb"},
		// A level-3 heading follows, but the level-2 one comes first.
		{"subsection_stops_at_level_2", subsection(doc, "### C"), "\nc"},
		{"section_runs_to_the_end", section(doc, "## D"), "\nd\n### E\ne\n"},
		{"missing_heading", subsection(doc, "### F"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.got != tc.want {
				t.Errorf("got %q, want %q", tc.got, tc.want)
			}
		})
	}
}

// codeSpan matches one inline code span.
var codeSpan = regexp.MustCompile("`([^`]+)`")

// codeSpans returns the set of code spans in text.
func codeSpans(text string) map[string]struct{} {
	spans := map[string]struct{}{}
	for _, m := range codeSpan.FindAllStringSubmatch(text, -1) {
		spans[m[1]] = struct{}{}
	}
	return spans
}

// TestGuideListsWatchList: the table after the watch list marker in 7.1 lists
// exactly the patterns WatchListPatterns returns, no more and no fewer. Only
// the table is read: most items also appear in chapter 6 and in prose, which
// would hide an item missing from the table.
func TestGuideListsWatchList(t *testing.T) {
	t.Parallel()
	want := map[string]struct{}{}
	for _, p := range gitstate.WatchListPatterns() {
		want[p] = struct{}{}
	}
	table := guideTable(subsection(readRepoFile(t, guidePath), "### 7.1"), "**監視の一覧。**")
	if got := codeSpans(table); !maps.Equal(got, want) {
		t.Errorf("the watch list table lists %v, want %v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	}
}

// TestGuideNamesGitStateParts: the list of parts in the git-state-changed
// row of chapter 8 in the guide names every value parts can hold. Only the
// list is read, since the row's other cells name parts too.
func TestGuideNamesGitStateParts(t *testing.T) {
	t.Parallel()
	row := singleLine(t, guidePath, readRepoFile(t, guidePath), "| `git-state-changed` |")
	_, rest, ok := strings.Cut(row, "`parts`（")
	list, _, closed := strings.Cut(rest, "）")
	if !ok || !closed {
		t.Errorf("%s: the git-state-changed row has no list after %q", guidePath, "`parts`（")
	} else {
		spans := codeSpans(list)
		for _, part := range fixprguard.GitStateParts() {
			if _, ok := spans[part]; !ok {
				t.Errorf("%s: the git-state-changed row's parts do not name `%s`", guidePath, part)
			}
		}
	}
}

// TestGuideListsHeadLineRules: the first column of the head rule table in
// chapter 8 names exactly the rules HeadLineRules returns. Only the first
// column is read, since the meaning column names flags and branches too.
func TestGuideListsHeadLineRules(t *testing.T) {
	t.Parallel()
	want := map[string]struct{}{}
	for _, rule := range fixprguard.HeadLineRules() {
		want[rule] = struct{}{}
	}
	table := guideTable(section(readRepoFile(t, guidePath), "## 8."), "**`head` の規則の名前。**")
	got := map[string]struct{}{}
	for line := range strings.Lines(table) {
		if cells := strings.Split(line, "|"); len(cells) > 2 {
			maps.Copy(got, codeSpans(cells[1]))
		}
	}
	if !maps.Equal(got, want) {
		t.Errorf("the head rule table lists %v, want %v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	}
}

// TestGuideDescribesIgnoredFiles: in 8.2 the guide lists every rule
// IgnoredFailureRules names. fixpr.md recognizes an ignored-file rule by
// "contains ignored, or is .git name below .claude", so every rule must fit
// that.
func TestGuideDescribesIgnoredFiles(t *testing.T) {
	t.Parallel()
	const claudeGitRule = ".git name below .claude"
	for _, rule := range fixprguard.IgnoredFailureRules() {
		if !strings.Contains(rule, fixprguard.PartIgnored) && rule != claudeGitRule {
			t.Errorf("rule %q contains neither %q nor is %q, so fixpr.md would not recognize it", rule, fixprguard.PartIgnored, claudeGitRule)
		}
	}
	guide := readRepoFile(t, guidePath)
	spans := codeSpans(guideTable(subsection(guide, "### 8.2"), "| 規則の名前 | 原因 | 対処 |"))
	for _, rule := range fixprguard.IgnoredFailureRules() {
		if _, ok := spans[rule]; !ok {
			t.Errorf("%s: the 8.2 table does not list `%s`", guidePath, rule)
		}
	}
}

// diffLine is one line of the 8.1 block's diff of two records: a change
// command, the separator, or a whole record line on either side.
var diffLine = regexp.MustCompile(`^([0-9,]+[acd][0-9,]+|---|[<>] [0-9a-f]{64} "[ -~]*")$`)

// guideBlock returns the first sh code block of the guide's subsection.
func guideBlock(t *testing.T, rel, heading string) string {
	t.Helper()
	return guideBlocks(t, rel, heading)[0]
}

// guideBlocks returns the sh code blocks of the guide's subsection, in order;
// it fails when there is none or one is not closed.
func guideBlocks(t *testing.T, rel, heading string) []string {
	t.Helper()
	var blocks []string
	rest := subsection(readRepoFile(t, rel), heading)
	for {
		_, after, ok := strings.Cut(rest, "\n```sh\n")
		if !ok {
			break
		}
		block, tail, closed := strings.Cut(after, "\n```\n")
		if !closed {
			t.Fatalf("%s %s has an unclosed sh code block", rel, heading)
		}
		blocks = append(blocks, block+"\n")
		rest = "\n" + tail
	}
	if len(blocks) == 0 {
		t.Fatalf("%s %s has no sh code block", rel, heading)
	}
	return blocks
}

// TestGuideMergeGateRecovery runs the guide's 8.3 as the user would in the
// four states its restore treats differently (an uncommitted fix, a stale
// tracking branch, local commits ahead of the remote, and a branch diverged
// from it), and checks that review-begin then takes a baseline: the work tree
// is clean and HEAD is the remote branch's OID, even when the local tracking
// branch is stale. The restore keeps what it removes: the uncommitted changes
// in the stash and the old HEAD on the backup branch. The inspection block
// fetches the remote branch too, so it runs first only in the case without a
// stale tracking branch; the others run the restore alone, so its own fetch
// is what corrects the stale one.
func TestGuideMergeGateRecovery(t *testing.T) {
	t.Parallel()
	blocks := guideBlocks(t, guidePath, "### 8.3")
	if len(blocks) != 2 {
		t.Fatalf("8.3 has %d sh blocks, want 2 (inspect, restore)", len(blocks))
	}
	commit := func(repo *testRepo, content string) string {
		repo.Write(testFile, content)
		repo.Git("commit", "-q", "-am", content)
		return strings.TrimSpace(repo.Git("rev-parse", "HEAD"))
	}
	for _, tc := range []struct {
		name    string
		inspect bool
		// stop leaves repo as the stop does and returns the OID the remote
		// branch is at.
		stop func(repo *testRepo) string
	}{
		{"fix_left_uncommitted", true, func(repo *testRepo) string {
			remote := strings.TrimSpace(repo.Git("rev-parse", "HEAD"))
			repo.Write(testFile, "fix not committed\n")
			repo.Write("untracked.txt", "new\n")
			return remote
		}},
		{"push_arrived_tracking_stale", false, func(repo *testRepo) string {
			before := strings.TrimSpace(repo.Git("rev-parse", "HEAD"))
			pushed := commit(repo, "gate fix\n")
			repo.Git("push", "-q", "origin", "HEAD:refs/heads/"+testBranch)
			repo.Git("update-ref", "refs/remotes/origin/"+testBranch, before)
			return pushed
		}},
		{"line_too_long", false, func(repo *testRepo) string {
			remote := strings.TrimSpace(repo.Git("rev-parse", "HEAD"))
			for i := range 33 {
				commit(repo, fmt.Sprintf("commit %d\n", i))
			}
			return remote
		}},
		{"diverged_from_remote", false, func(repo *testRepo) string {
			base := strings.TrimSpace(repo.Git("rev-parse", "HEAD"))
			theirs := commit(repo, "pushed elsewhere\n")
			repo.Git("push", "-q", "origin", "HEAD:refs/heads/"+testBranch)
			repo.Git("reset", "-q", "--hard", base)
			repo.Git("update-ref", "refs/remotes/origin/"+testBranch, base)
			commit(repo, "local only\n")
			return theirs
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			want := tc.stop(repo)
			oldHead := strings.TrimSpace(repo.Git("rev-parse", "HEAD"))
			dirty := strings.TrimSpace(repo.Git("status", "--porcelain")) != ""
			run := blocks[1:]
			if tc.inspect {
				run = blocks
			}
			for i, block := range run {
				cmd := exec.Command("sh", "-c", block) //nolint:gosec // the guide's own code block, run in the test's repository
				cmd.Dir = repo.Dir
				cmd.Env = fixprguardtest.Env(repo.Home, repo.Dir)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("block %d of %d: %v\n%s", i+1, len(run), err, out)
				}
			}
			if got := strings.TrimSpace(repo.Git("rev-parse", "HEAD")); got != want {
				t.Errorf("HEAD after the restore = %s, want the remote branch's %s", got, want)
			}
			if got := strings.TrimSpace(repo.Git("rev-parse", "merge-gate-backup/"+testBranch)); got != oldHead {
				t.Errorf("backup branch = %s, want the old HEAD %s", got, oldHead)
			}
			if stashed := strings.TrimSpace(repo.Git("stash", "list")) != ""; stashed != dirty {
				t.Errorf("stash holds an entry = %v, want %v", stashed, dirty)
			}
			r := newTestRun(t, repo.Dir, repo.Home, []cmdrunnertestutil.Step{headStep(sameRepositoryHead)})
			if code := r.Run(t, args(cmdReviewBegin, testPR)...); code != exitContinue {
				t.Errorf("review-begin after the restore: exit %d (%s)", code, r.Stderr)
			}
		})
	}
}

// TestGuideMergeGateRestoreStops runs the restore block of 8.3 where one of
// its steps fails: a backup branch left by an earlier recovery, a fetch that
// cannot reach the remote, and an ignored file at a path that only the
// remote branch, or only HEAD, tracks. The block stops at the failing step, so
// HEAD stays where it was and the uncommitted fix stays in the work tree,
// neither stashed nor discarded by a reset to the stale tracking branch.
func TestGuideMergeGateRestoreStops(t *testing.T) {
	t.Parallel()
	blocks := guideBlocks(t, guidePath, "### 8.3")
	if len(blocks) != 2 {
		t.Fatalf("8.3 has %d sh blocks, want 2 (inspect, restore)", len(blocks))
	}
	const fix = "fix not committed\n"
	for _, tc := range []struct {
		name      string
		breakStep func(t *testing.T, repo *testRepo)
	}{
		{"backup_branch_exists", func(_ *testing.T, repo *testRepo) {
			repo.Git("branch", "merge-gate-backup/"+testBranch, "HEAD")
		}},
		{"fetch_fails", func(t *testing.T, repo *testRepo) {
			repo.Git("remote", "set-url", "origin", filepath.Join(t.TempDir(), "missing.git"))
		}},
		// The remote branch alone tracks the ignored file: a local commit
		// stopped tracking it.
		{"ignored_at_remote_path", func(t *testing.T, repo *testRepo) {
			repo.Git("rm", "-q", "--cached", testFile)
			repo.Git("commit", "-q", "-m", "untrack")
			ignorePath(t, repo, testFile)
		}},
		// HEAD alone tracks the ignored file: its deletion is staged, so the
		// stash would restore HEAD's file over it.
		{"ignored_at_head_path", func(t *testing.T, repo *testRepo) {
			const name = "docs/notes/local.md"
			repo.Write(name, "committed locally\n")
			repo.Git("add", name)
			repo.Git("commit", "-q", "-m", "local file")
			if got := repo.Git("ls-tree", "--name-only", "refs/remotes/origin/"+testBranch, "--", name); got != "" {
				t.Fatalf("the remote branch tracks %s: %q", name, got)
			}
			repo.Git("rm", "-q", "--cached", name)
			ignorePath(t, repo, name)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			head := strings.TrimSpace(repo.Git("rev-parse", "HEAD"))
			repo.Git("commit", "-q", "--allow-empty", "-m", "local only")
			repo.Write(testFile, fix)
			tc.breakStep(t, repo)
			local := strings.TrimSpace(repo.Git("rev-parse", "HEAD"))
			cmd := exec.Command("sh", "-c", blocks[1]) //nolint:gosec // the guide's own code block, run in the test's repository
			cmd.Dir = repo.Dir
			cmd.Env = fixprguardtest.Env(repo.Home, repo.Dir)
			if out, err := cmd.CombinedOutput(); err == nil {
				t.Fatalf("the restore block passed\n%s", out)
			}
			if got := strings.TrimSpace(repo.Git("rev-parse", "HEAD")); got != local {
				t.Errorf("HEAD = %s, want the local commit %s (the remote is at %s)", got, local, head)
			}
			got, err := os.ReadFile(filepath.Join(repo.Dir, testFile))
			if err != nil || string(got) != fix {
				t.Errorf("work tree file = %q, %v; want the uncommitted fix", got, err)
			}
			if list := strings.TrimSpace(repo.Git("stash", "list")); list != "" {
				t.Errorf("stash holds %q, want no entry", list)
			}
		})
	}
}

// ignorePath makes git ignore name in repo through the repository's
// info/exclude file.
func ignorePath(t *testing.T, repo *testRepo, name string) {
	t.Helper()
	exclude := strings.TrimSpace(repo.Git("rev-parse", "--git-path", "info/exclude"))
	if !filepath.IsAbs(exclude) {
		exclude = filepath.Join(repo.Dir, exclude)
	}
	if err := os.MkdirAll(filepath.Dir(exclude), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(exclude, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("/" + name + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if got := repo.Git("ls-files", "--others", "--ignored", "--exclude-standard", "--", name); strings.TrimSpace(got) != name {
		t.Fatalf("git does not list %s as ignored: %q", name, got)
	}
}

// ignoredNoRecordLine is the line 8.1's block prints when the token is of no
// kind or a relay token comes without a prompt ID.
const ignoredNoRecordLine = "baseline: not a v4, mg4, or rb4 token with its prompt, check token and prompt\n"

// TestGuideIgnoredCommands runs the guide's record check of 8.1 as the user
// would, on the records of each baseline kind: begin's records after inspect
// stopped, and review-begin's after review-check stopped. With the token the
// subcommand printed it reports a match and diff names the path that changed;
// with the record the baseline was taken with rewritten it reports no match
// and runs no diff; with a token of neither kind it says so and reads no
// record. The block prefers sha256sum and falls back to shasum, so it is run
// once with each alone on PATH; each installed tool runs, and at least one
// must be installed.
func TestGuideIgnoredCommands(t *testing.T) {
	t.Parallel()
	block := guideBlock(t, guidePath, "### 8.1")
	// pathWith is a PATH directory holding the block's tools and one of
	// the two SHA-256 commands, so the block takes that command's branch.
	pathWith := func(sha string) (string, bool) {
		dir := t.TempDir()
		for _, tool := range []string{sha, "sed", "cut", "diff", "cat"} {
			target, err := exec.LookPath(tool)
			if err != nil {
				return "", false
			}
			if err := os.Symlink(target, filepath.Join(dir, tool)); err != nil {
				t.Fatal(err)
			}
		}
		return dir, true
	}
	var paths []string
	for _, sha := range []string{"sha256sum", "shasum"} {
		if dir, ok := pathWith(sha); ok {
			paths = append(paths, dir)
		}
	}
	if len(paths) == 0 {
		t.Fatal("unsupported test environment: neither sha256sum nor shasum is installed")
	}
	// ignoredRepo is a repository whose ignored build/ holds two Go files,
	// with the commit that ignores it pushed.
	ignoredRepo := func(t *testing.T) *testRepo {
		repo := newTestRepo(t)
		repo.Ignore("build/")
		repo.Git("push", "-q")
		repo.Write("build/kept.go", "package x\n")
		repo.Write("build/changed.go", "package x\n")
		return repo
	}
	for _, tc := range []struct {
		name string
		// stop takes the baseline in repo, changes build/changed.go, and
		// stops the next comparison; it returns the token, the record file
		// the baseline was taken with, and the prompt ID of a relay review.
		stop func(t *testing.T, repo *testRepo) (token, record, prompt string)
	}{
		{"begin", func(t *testing.T, repo *testRepo) (string, string, string) {
			r := newTestRun(t, repo.Dir, repo.Home, beginSteps(threadsPage(t, false)))
			if code := r.Run(t, args(cmdBegin, "--reviewer", testReviewer, testPR)...); code != exitContinue {
				t.Fatalf("begin: exit %d (%s)", code, r.Stderr)
			}
			var out beginJSON
			r.Decode(t, &out)
			repo.Write("build/changed.go", "package y\n")
			inspect := newTestRun(t, repo.Dir, repo.Home, nil)
			if code := inspect.Run(t, args(cmdInspect, "--reviewer", testReviewer, "--baseline", out.Baseline, testPR)...); code != exitStop {
				t.Fatalf("inspect: exit %d, want %d (%s)", code, exitStop, inspect.Stderr)
			}
			return out.Baseline, filepath.Join(repo.Dir, beginRecordName), ""
		}},
		{"review-begin", func(t *testing.T, repo *testRepo) (string, string, string) {
			r := newTestRun(t, repo.Dir, repo.Home, []cmdrunnertestutil.Step{headStep(sameRepositoryHead)})
			if code := r.Run(t, args(cmdReviewBegin, testPR)...); code != exitContinue {
				t.Fatalf("review-begin: exit %d (%s)", code, r.Stderr)
			}
			var out map[string]any
			r.Decode(t, &out)
			token, _ := out["baseline"].(string)
			repo.Write("build/changed.go", "package y\n")
			check := newTestRun(t, repo.Dir, repo.Home, nil)
			if code := check.Run(t, args(cmdReviewCheck, "--baseline", token)...); code != exitStop {
				t.Fatalf("review-check: exit %d, want %d (%s)", code, exitStop, check.Stderr)
			}
			return token, reviewBeginRecord(repo), ""
		}},
		{"relay", func(t *testing.T, repo *testRepo) (string, string, string) {
			r := relayRun{repo: repo, head: strings.TrimSpace(repo.Git("rev-parse", "HEAD"))}
			r.base = strings.TrimSpace(repo.Git("rev-parse", "HEAD^"))
			repo.Git("update-ref", "refs/remotes/origin/main", r.base)
			run := r.run(t, prSteps(r.head))
			if code := run.Run(t, r.promptArgs(t, nil)...); code != exitContinue {
				t.Fatalf("relay-prompt: exit %d (%s)", code, run.Stderr)
			}
			run.Decode(t, &r.prompt)
			r.writeResult(t, r.result())
			repo.Write("build/changed.go", "package y\n")
			take := r.run(t, nil)
			if code := take.Run(t, r.takeArgs(t)...); code != exitStop {
				t.Fatalf("relay-take: exit %d, want %d (%s)", code, exitStop, take.Stderr)
			}
			// The stop prints the baseline the record check takes.
			var out struct {
				Baseline string `json:"baseline"`
			}
			take.Decode(t, &out)
			return out.Baseline, filepath.Join(repo.Dir, ".git", "fixprguard-relay-"+r.prompt.PromptID+"-begin"), r.prompt.PromptID
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := ignoredRepo(t)
			token, record, prompt := tc.stop(t, repo)
			runBlock := func(path, token, prompt string) string {
				t.Helper()
				cmd := exec.Command("sh", "-c", block) //nolint:gosec // the guide's own code block, run in the test's repository
				cmd.Dir = repo.Dir
				cmd.Env = append(fixprguardtest.Env(repo.Home, repo.Dir), "token="+token, "prompt="+prompt, "PATH="+path)
				got, err := cmd.Output()
				// diff exits 1 when the records differ; any other failure is one.
				if exitErr, ok := errors.AsType[*exec.ExitError](err); err != nil && (!ok || exitErr.ExitCode() != 1) {
					t.Fatalf("run the block: %v\n%s", err, got)
				}
				return string(got)
			}
			for _, path := range paths {
				got := runBlock(path, token, prompt)
				if !strings.HasPrefix(got, "begin record: matches the baseline\n") || !strings.Contains(got, `"build/changed.go"`) || strings.Contains(got, `"build/kept.go"`) {
					t.Errorf("PATH %s: block output = %q, want the match and a diff naming build/changed.go only", path, got)
				}
				// Each diff line is whole: a tool that wraps long lines (GNU sed's
				// l does) would split a record line inside its path.
				for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n")[1:] {
					if !diffLine.MatchString(line) {
						t.Errorf("PATH %s: diff line %q is not a whole diff or record line", path, line)
					}
				}
				if got := runBlock(path, "x"+token, prompt); got != ignoredNoRecordLine {
					t.Errorf("PATH %s: block output with a token of neither kind = %q", path, got)
				}
				if prompt != "" {
					for _, bad := range []string{"", "relay-../x", "x" + prompt} {
						if got := runBlock(path, token, bad); got != ignoredNoRecordLine {
							t.Errorf("PATH %s: block output with prompt %q = %q", path, bad, got)
						}
					}
				}
			}
			f, err := os.OpenFile(record, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.WriteString("0 \"forged\"\n"); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			for _, path := range paths {
				if got := runBlock(path, token, prompt); got != "begin record: does not match the baseline, do not trust it\n" {
					t.Errorf("PATH %s: block output with the record rewritten = %q", path, got)
				}
			}
		})
	}
}
