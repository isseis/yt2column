//go:build test

package main

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/chief"
	"github.com/isseis/yt2column/internal/doctestutil"
	"github.com/isseis/yt2column/internal/planmarker"
)

// repoRoot is the repository root relative to this package's directory.
const repoRoot = "../.."

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	return doctestutil.ReadDoc(t, filepath.Join(repoRoot, filepath.FromSlash(rel)))
}

// statusTable is the document status table a plan needs to be read.
const statusTable = "## Document Status\n\n| Item | Value |\n|---|---|\n| Status | `approved` |\n\n"

// codeSpan matches a code span.
var codeSpan = regexp.MustCompile("`([^`]+)`")

// numberedHeading matches a numbered level-3 subsection heading, such as the
// PR structure subsection heading _lib/pr-boundaries.md's single-phase section
// names, rather than an unnumbered heading or a level-2 chapter heading.
var numberedHeading = regexp.MustCompile(`^### [0-9]+\.`)

// prBoundariesPath is the shared procedure that defines the PR marker form
// and the single-phase PR structure subsection.
const prBoundariesPath = ".claude/commands/_lib/pr-boundaries.md"

// autoSendOf reads the auto-send field of a plan's first PR with the tool's
// plan reader.
func autoSendOf(t *testing.T, plan string) chief.AutoSend {
	t.Helper()
	p, err := chief.ParsePlan([]byte(statusTable+plan), planmarker.OldValues{})
	if err != nil {
		t.Fatalf("the tool cannot read the plan: %v\n%s", err, plan)
	}
	pr, ok := p.NextPR()
	if !ok {
		t.Fatalf("the plan has no PR to create:\n%s", plan)
	}
	return pr.AutoSend
}

// autoSendValues are the values each documented form is filled with and
// what the tool must read them as.
var autoSendValues = map[string]chief.AutoSend{"auto": chief.AutoSendAuto, "hold": chief.AutoSendHold}

// TestMarkerFormsCarryAutoSend checks that the forms the shared procedure
// makes a plan write hold the auto-send field in a form the tool reads: the PR
// marker of _lib/pr-boundaries.md "Designing the PR boundaries" step 3 and the
// PR structure subsection of _lib/pr-boundaries.md "Writing the PR structure of
// a single-phase plan", each filled with both values; and that _context.md
// lists the field among the PR marker's fields under the label of those forms.
func TestMarkerFormsCarryAutoSend(t *testing.T) {
	marker := markerForm(t)
	label := fieldLabel(t, marker)
	for value, want := range autoSendValues {
		if got := autoSendOf(t, fillAutoSend(t, marker, label, value)); got != want {
			t.Errorf("%s Designing the PR boundaries step 3 with %s: the tool reads %d, want %d", prBoundariesPath, value, got, want)
		}
		if got := autoSendOf(t, singleForm(t, label, value)); got != want {
			t.Errorf("%s Writing the PR structure of a single-phase plan with %s: the tool reads %d, want %d", prBoundariesPath, value, got, want)
		}
	}
	fields := contextFields(t)
	if !slices.Contains(fields, strings.TrimSuffix(label, ": ")) {
		t.Errorf("_context.md lists the fields %v, without %q", fields, strings.TrimSuffix(label, ": "))
	}
}

// markerForm returns the PR marker form of _lib/pr-boundaries.md "Designing
// the PR boundaries" step 3, its indent removed and its marker number made 1.
func markerForm(t *testing.T) string {
	t.Helper()
	const heading = "## Designing the PR boundaries"
	section := doctestutil.SectionOutsideBlocks(readRepoFile(t, prBoundariesPath), heading)
	if section == "" {
		t.Fatalf("%s has no section %q", prBoundariesPath, heading)
	}
	i := strings.Index(section, "\n3. Insert `### PR-N ")
	if i < 0 {
		t.Fatalf("%s section %q has no step 3 that inserts the PR markers", prBoundariesPath, heading)
	}
	blocks := doctestutil.FencedBlocks(section[i:])
	if len(blocks) == 0 || !blocks[0].Closed {
		t.Fatalf("%s section %q step 3 has no closed code block", prBoundariesPath, heading)
	}
	var lines []string
	for _, l := range blocks[0].Lines {
		lines = append(lines, strings.TrimPrefix(strings.TrimSuffix(l, "\n"), "   "))
	}
	form := strings.Join(lines, "\n") + "\n"
	return strings.Replace(form, "### PR-N ", "### PR-1 ", 1)
}

// fieldLabel returns the label of the form's field line whose values are
// the auto-send values, such as "**X**: " of "**X**: auto | hold".
func fieldLabel(t *testing.T, form string) string {
	t.Helper()
	label, _ := labelOfValues(t, form, []string{"auto", "hold"})
	return label
}

// labelOfValues returns the label of the form's one field line whose
// alternatives, separated by " | ", are values in any order, and that line.
func labelOfValues(t *testing.T, form string, values []string) (label, line string) {
	t.Helper()
	want := slices.Sorted(slices.Values(values))
	var labels, lines []string
	for l := range strings.Lines(form) {
		l = strings.TrimSuffix(l, "\n")
		lab, alts, ok := strings.Cut(l, ": ")
		if !ok || !strings.HasPrefix(lab, "**") {
			continue
		}
		alternatives := strings.Split(alts, " | ")
		slices.Sort(alternatives)
		if slices.Equal(alternatives, want) {
			labels = append(labels, lab+": ")
			lines = append(lines, l)
		}
	}
	if len(labels) != 1 {
		t.Fatalf("the marker form has %d lines of the values %v, want one:\n%s", len(labels), want, form)
	}
	return labels[0], lines[0]
}

// requirementValues are the implementation model requirement values the
// plan-writing commands write and what the tool must read them as.
var requirementValues = map[string]chief.Requirement{
	"high":                 chief.RequirementHigh,
	"standard+high-review": chief.RequirementStandardReview,
	"low":                  chief.RequirementLow,
}

// requirementOf reads the implementation model requirement of a plan's
// first PR with the tool's plan reader.
func requirementOf(t *testing.T, plan string) chief.Requirement {
	t.Helper()
	p, err := chief.ParsePlan([]byte(statusTable+plan), planmarker.OldValues{})
	if err != nil {
		t.Fatalf("the tool cannot read the plan: %v\n%s", err, plan)
	}
	pr, ok := p.NextPR()
	if !ok {
		t.Fatalf("the plan has no PR to create:\n%s", plan)
	}
	return pr.Requirement.Value
}

// TestMarkerFormsCarryModelRequirement checks that the forms the shared
// procedure makes a plan write offer exactly the three implementation model
// requirement values, with no old value among the alternatives, and hold each
// in a form the tool reads as that value: the PR marker of
// _lib/pr-boundaries.md "Designing the PR boundaries" step 3, and the PR
// structure subsection of _lib/pr-boundaries.md "Writing the PR structure of a
// single-phase plan".
func TestMarkerFormsCarryModelRequirement(t *testing.T) {
	marker := markerForm(t)
	values := slices.Sorted(maps.Keys(requirementValues))
	label, line := labelOfValues(t, marker, values)
	for value, want := range requirementValues {
		filled := strings.Replace(marker, line+"\n", label+value+"\n", 1)
		if got := requirementOf(t, filled); got != want {
			t.Errorf("%s Designing the PR boundaries step 3 with %s: the tool reads %d, want %d", prBoundariesPath, value, got, want)
		}
		if got := requirementOf(t, singleForm(t, label, value)); got != want {
			t.Errorf("%s Writing the PR structure of a single-phase plan with %s: the tool reads %d, want %d", prBoundariesPath, value, got, want)
		}
	}
}

// fillAutoSend returns form with its auto-send line given value.
func fillAutoSend(t *testing.T, form, label, value string) string {
	t.Helper()
	line := label + "auto | hold\n"
	if !strings.Contains(form, line) {
		t.Fatalf("the form has no line %q", line)
	}
	return strings.Replace(form, line, label+value+"\n", 1)
}

// singleForm returns the PR structure subsection _lib/pr-boundaries.md
// "Writing the PR structure of a single-phase plan" writes, built from the
// heading and the field lines it names, with the field labeled label set to
// value.
func singleForm(t *testing.T, label, value string) string {
	t.Helper()
	const heading = "## Writing the PR structure of a single-phase plan"
	section := doctestutil.SectionOutsideBlocks(readRepoFile(t, prBoundariesPath), heading)
	if section == "" {
		t.Fatalf("%s has no section %q", prBoundariesPath, heading)
	}
	subHeading := ""
	var fields []string
	for _, m := range codeSpan.FindAllStringSubmatch(section, -1) {
		switch span := m[1]; {
		case numberedHeading.MatchString(span) && subHeading == "":
			subHeading = span
		case strings.HasPrefix(span, "**") && strings.Contains(span, "**: "):
			fields = append(fields, span)
		}
	}
	if subHeading == "" {
		t.Fatalf("%s section %q names no subsection heading", prBoundariesPath, heading)
	}
	var lines []string
	for _, f := range fields {
		if strings.HasPrefix(f, label) {
			f = label + value
		}
		lines = append(lines, f)
	}
	if n := len(slices.DeleteFunc(slices.Clone(lines), func(l string) bool { return l != label+value })); n != 1 {
		t.Fatalf("%s section %q names the field lines %v, %d of them %q; want one", prBoundariesPath, heading, fields, n, label)
	}
	chapter, _, _ := strings.Cut(strings.TrimPrefix(subHeading, "### "), ".")
	return "## " + chapter + ". x\n\n" + subHeading + "\n\n" + strings.Join(lines, "\n\n") + "\n"
}

// contextFields returns the field labels _context.md's PR marker
// conventions list, without their asterisks' content changed.
func contextFields(t *testing.T) []string {
	t.Helper()
	section := doctestutil.SectionByHeading(readRepoFile(t, ".claude/commands/_context.md"), "### PR marker conventions")
	for line := range strings.Lines(section) {
		rest, ok := strings.CutPrefix(line, "- Fields: ")
		if !ok {
			continue
		}
		var fields []string
		for _, m := range codeSpan.FindAllStringSubmatch(rest, -1) {
			fields = append(fields, m[1])
		}
		return fields
	}
	t.Fatal("_context.md's PR marker conventions have no field list")
	return nil
}

// definitionPath is the /chief definition, the document that runs the tool.
const definitionPath = ".claude/commands/chief.md"

// toolWord is the tool's command name, which go install gives the binary
// built from this package's directory.
const toolWord = "chief"

// wantProtocolFlag is the one --protocol form the tool accepts.
func wantProtocolFlag() string { return "--protocol " + strconv.Itoa(chief.Protocol) }

// TestDocumentedProtocolMatches: every --protocol N of a chief call in the
// command documents, prose included, is the binary's Protocol in the form
// the tool reads, so the installed tool refuses a definition written for
// another contract and accepts one written for its own.
func TestDocumentedProtocolMatches(t *testing.T) {
	for _, rel := range doctestutil.CommandDocs(t, repoRoot) {
		for _, f := range doctestutil.ProtocolFlags(readRepoFile(t, rel)) {
			if f.Tool == doctestutil.ToolChief && f.Text != wantProtocolFlag() {
				t.Errorf("%s: %q, want %q", rel, f.Text, wantProtocolFlag())
			}
		}
	}
}

// placeholderValues are the values the definition's placeholders stand for,
// by name: each passes the tool's own check of the flag it is written in.
var placeholderValues = map[string]string{
	"<workspace>": "/w",
	"<request>":   "mkarch",
	"<id>":        strings.Repeat("c", 32),
	"<issue>":     "12",
	"<pr>":        "34",
	"<check>":     strings.Repeat("a", 64),
	"<number>":    "1",
	"<baseline>":  strings.Repeat("b", 64),
}

// placeholder is a value a document leaves for the session to fill in, such
// as <workspace>, alone or inside a value such as 1=<number>.
var placeholder = regexp.MustCompile(`<[A-Za-z_]+>`)

// fillPlaceholders returns args with each placeholder replaced by the value
// it stands for, keeping the text around it, so a call whose fixed part is
// wrong (such as invalid=<number>) still fails the tool's check. It fails t
// for a placeholder with no value.
func fillPlaceholders(t *testing.T, args []string) []string {
	t.Helper()
	filled := slices.Clone(args)
	for i := range filled {
		filled[i] = placeholder.ReplaceAllStringFunc(filled[i], func(p string) string {
			value, ok := placeholderValues[p]
			if !ok {
				t.Errorf("%q: no value for the placeholder %s", args, p)
			}
			return value
		})
	}
	return filled
}

// promptedSubcommand is the one subcommand the settings' ask rule makes
// Claude Code confirm at every call: the removal, which closes a workspace
// and removes a worktree.
const promptedSubcommand = cmdRemove

// askRemove is the ask rule that makes Claude Code confirm every removal.
const askRemove = "Bash(" + toolWord + " " + promptedSubcommand + " *)"

// TestDocumentedInvocationsParse: every chief call in the command documents
// is written in the form the permission rule Bash(chief *) allows (the bare
// tool name alone in its command), and passes the tool's own checks of its
// subcommand, flags, and request with its placeholders filled in, so the
// installed tool runs it instead of returning a usage error. In that bare
// form a call of promptedSubcommand begins with the prefix of askRemove,
// the settings' only ask rule (TestSettingsAsksBeforeRemove), so Claude
// Code's permission prompt appears at every documented removal and at no
// other call. The /chief definition must hold a call of every subcommand
// but the staff ones, which a staff session calls from its own definition:
// one that lost a call would pass every check of the calls left.
func TestDocumentedInvocationsParse(t *testing.T) {
	called := map[string]struct{}{}
	for _, rel := range doctestutil.CommandDocs(t, repoRoot) {
		for _, call := range doctestutil.Invocations(readRepoFile(t, rel), toolWord) {
			if !doctestutil.PromptFree(call, toolWord) {
				t.Errorf("%s: %q %s %q is not the bare tool name alone in its command", rel, call.Lead, call.Word, call.Args)
			}
			args := fillPlaceholders(t, call.Args)
			subcommand, flags, err := parse(args)
			if err != nil {
				t.Errorf("%s: %s %q is a usage error: %v", rel, toolWord, call.Args, err)
				continue
			}
			if _, err := parseRequests(subcommand, flags); err != nil {
				t.Errorf("%s: %s %q is a malformed request: %v", rel, toolWord, call.Args, err)
			}
			if rel == definitionPath {
				called[subcommand] = struct{}{}
			}
		}
	}
	for subcommand := range subcommandFlags {
		if isStaff(subcommand) {
			continue
		}
		if _, ok := called[subcommand]; !ok {
			t.Errorf("%s writes no call of %s %s", definitionPath, toolWord, subcommand)
		}
	}
}

// staffDefinitionPath is the /staff definition, the document a staff session
// follows to call the staff subcommands.
const staffDefinitionPath = ".claude/commands/staff.md"

// TestStaffDefinitionInvocations: the /staff definition calls the start and
// the next subcommand and writes the release call it shows the human, each
// in a form the tool reads, and the settings' ask rules treat them as the
// design says: the start and the release call ask the human at every call,
// and the next call, which runs in the background and waits for a worker, is
// under no ask rule, since a prompt would end its wait.
func TestStaffDefinitionInvocations(t *testing.T) {
	ask := readSettings(t).Permissions.Ask
	called := map[string]string{}
	for _, call := range doctestutil.Invocations(readRepoFile(t, staffDefinitionPath), toolWord) {
		subcommand, _, err := parse(fillPlaceholders(t, call.Args))
		if err != nil {
			t.Errorf("%s: %s %q is a usage error: %v", staffDefinitionPath, toolWord, call.Args, err)
			continue
		}
		called[subcommand] = toolWord + " " + strings.Join(call.Args, " ")
	}
	for _, want := range []string{cmdStaffStart, cmdStaffNext, cmdStaffRelease} {
		text, ok := called[want]
		if !ok {
			t.Errorf("%s writes no call of %s %s", staffDefinitionPath, toolWord, want)
			continue
		}
		var asked []string
		for _, rule := range ask {
			if strings.HasPrefix(rule, "Bash("+toolWord+" ") && matchesRule(t, rule, text) {
				asked = append(asked, rule)
			}
		}
		wantAsked := want != cmdStaffNext
		if wantAsked != (len(asked) > 0) {
			t.Errorf("%s: %q matches the ask rules %q; asked at every call = %v wanted", staffDefinitionPath, text, asked, wantAsked)
		}
	}
	if rule := askStaffStart; !matchesRule(t, rule, called[cmdStaffStart]) {
		t.Errorf("%q does not match the rule %q", called[cmdStaffStart], rule)
	}
	if rule := askStaffRelease; !matchesRule(t, rule, called[cmdStaffRelease]) {
		t.Errorf("%q does not match the rule %q", called[cmdStaffRelease], rule)
	}
}

// TestNoDirectHerdrInvocation: no command document writes herdr as a command
// to run, so the /chief session reaches the panes only through the tool,
// which builds every input from its types. The settings deny the calls that
// send input (TestSettingsDeniesPaneInput); this keeps the definition from
// asking for one.
func TestNoDirectHerdrInvocation(t *testing.T) {
	for _, rel := range doctestutil.CommandDocs(t, repoRoot) {
		for _, text := range doctestutil.CommandTexts(readRepoFile(t, rel)) {
			if doctestutil.RunsCommand(text, "herdr") {
				t.Errorf("%s runs herdr directly: %q", rel, text)
			}
		}
	}
}

// settings is the part of .claude/settings.json the guards read.
type settings struct {
	Permissions struct {
		Allow []string `json:"allow"`
		Ask   []string `json:"ask"`
		Deny  []string `json:"deny"`
	} `json:"permissions"`
}

// matchesRule reports whether the Bash permission rule rule matches the
// command text. It models only the forms the settings use: Bash(<prefix>*),
// where a prefix ending in a space also matches the command without it
// (Bash(x *) matches x alone, as Claude Code does), and Bash(<command>) for
// one exact command; it fails t for a rule of any other form, so a rule it
// cannot read never passes as matching nothing. Claude Code also tries
// normalized forms of a command against deny and ask rules, which this
// model leaves out.
func matchesRule(t *testing.T, rule, text string) bool {
	t.Helper()
	inner, ok := strings.CutPrefix(rule, "Bash(")
	inner, ok2 := strings.CutSuffix(inner, ")")
	if !ok || !ok2 || inner == "" || strings.ContainsAny(inner, "():") {
		t.Fatalf("permission rule %q is neither Bash(<prefix>*) nor Bash(<command>)", rule)
	}
	body, prefixRule := strings.CutSuffix(inner, "*")
	if strings.Contains(body, "*") {
		t.Fatalf("permission rule %q has a wildcard before its end, which matchesRule does not model", rule)
	}
	if prefixRule {
		return strings.HasPrefix(text, body) || (strings.HasSuffix(body, " ") && text == strings.TrimSuffix(body, " "))
	}
	return text == inner
}

func readSettings(t *testing.T) settings {
	t.Helper()
	var s settings
	if err := json.Unmarshal([]byte(readRepoFile(t, ".claude/settings.json")), &s); err != nil {
		t.Fatalf("parse .claude/settings.json: %v", err)
	}
	return s
}

// deniedHerdr are the herdr calls the settings must deny (ADR-0046): the
// calls that type into a pane, run a command in it, or route its input; the
// calls that report an agent's state or session to Herdr, which chief's
// checks read; the calls that close or remove a pane, tab, workspace,
// session, or worktree, change Herdr's agent integration, or stop or
// replace Herdr, which would end the work of a task without typing into it;
// the global flags before a subcommand that point at another session or
// machine, which would get past the prefixes above; and the calls that
// create a workspace, a tab, a pane, or a worktree, or move a pane, which
// only the tool does, from a validated issue number. A rule of the closing
// group ends in "*" with no space, so it also matches the call with no
// argument, which acts on the current pane, tab, or workspace (a rule
// ending in " *" matches the call with no argument too). A rule ending in
// "*" right after the flag also matches the flag's =value form and its
// longer spellings such as --remote-keybindings.
var deniedHerdr = []string{
	"Bash(herdr agent prompt *)",
	"Bash(herdr agent send-keys *)",
	"Bash(herdr agent start *)",
	"Bash(herdr agent attach *)",
	"Bash(herdr pane send-text *)",
	"Bash(herdr pane send-keys *)",
	"Bash(herdr pane run *)",
	"Bash(herdr pane input *)",
	"Bash(herdr pane report-agent *)",
	"Bash(herdr pane report-agent-session *)",
	"Bash(herdr pane release-agent *)",
	"Bash(herdr pane close*)",
	"Bash(herdr tab close*)",
	"Bash(herdr workspace close*)",
	"Bash(herdr session stop*)",
	"Bash(herdr session delete*)",
	"Bash(herdr worktree remove*)",
	"Bash(herdr integration install*)",
	"Bash(herdr integration uninstall*)",
	"Bash(herdr server stop*)",
	"Bash(herdr update*)",
	"Bash(herdr --session*)",
	"Bash(herdr --machine*)",
	"Bash(herdr --remote*)",
	"Bash(herdr workspace create*)",
	"Bash(herdr tab create*)",
	"Bash(herdr pane split*)",
	"Bash(herdr pane move*)",
	"Bash(herdr worktree create*)",
	"Bash(herdr worktree open*)",
}

// deniedGit are the git calls the settings must deny (ADR-0046): adding,
// removing, or moving a worktree, which only the tool does, removing only a
// worktree that passed every removal check.
var deniedGit = []string{
	"Bash(git worktree add*)",
	"Bash(git worktree remove*)",
	"Bash(git worktree move*)",
}

// TestSettingsDeniesPaneInput: .claude/settings.json denies every herdr
// call of deniedHerdr and allows no herdr rule, so a session that follows an
// instruction written on a screen or in a PR cannot type into another pane,
// or forge the state chief checks, without the tool.
func TestSettingsDeniesPaneInput(t *testing.T) {
	s := readSettings(t)
	for _, rule := range deniedHerdr {
		if !slices.Contains(s.Permissions.Deny, rule) {
			t.Errorf("permissions.deny %q does not contain %q", s.Permissions.Deny, rule)
		}
	}
	for _, rule := range s.Permissions.Allow {
		if strings.HasPrefix(rule, "Bash(herdr") {
			t.Errorf("permissions.allow has %q, which may reach a pane without the tool", rule)
		}
	}
}

// worktreeChanges are commands that add, remove, or move a worktree,
// including the forms with git's options before the subcommand, which the
// deny rules' prefixes do not reach.
var worktreeChanges = []string{
	"git worktree add /p HEAD",
	"git worktree remove /p",
	"git -C /r worktree add /p HEAD",
	"git -c core.x=y worktree remove /p",
	"git --git-dir=/r/.git worktree move /p /q",
}

// TestSettingsDeniesWorktreeChanges: .claude/settings.json denies every git
// call of deniedGit, and no allow rule lets a command of worktreeChanges run
// unchecked (an allowed command skips both the prompt and auto mode's
// classifier), so a session cannot make or remove a task's worktree without
// the tool and its checks, past what the deny rules' prefixes reach.
func TestSettingsDeniesWorktreeChanges(t *testing.T) {
	s := readSettings(t)
	for _, rule := range deniedGit {
		if !slices.Contains(s.Permissions.Deny, rule) {
			t.Errorf("permissions.deny %q does not contain %q", s.Permissions.Deny, rule)
		}
	}
	for _, rule := range s.Permissions.Allow {
		for _, text := range worktreeChanges {
			if matchesRule(t, rule, text) {
				t.Errorf("permissions.allow has %q, which lets %q run without the tool", rule, text)
			}
		}
	}
}

// otherToolAskRule is an ask rule for a command word other than the tool's:
// a plain word, with no wildcard or glob character, followed by its
// arguments' pattern.
var otherToolAskRule = regexp.MustCompile(`^Bash\(([A-Za-z0-9_-]+) [^()]*\)$`)

// askStaffStart and askStaffRelease are the ask rules of the two staff
// subcommands that start and release a worktree's workflow: a worker that
// calls one gets Claude Code's permission prompt, and the human confirms
// what a staff session asks to do too.
const (
	askStaffStart   = "Bash(" + toolWord + " " + cmdStaffStart + " *)"
	askStaffRelease = "Bash(" + toolWord + " " + cmdStaffRelease + " *)"
)

// TestSettingsAsksBeforeRemove: askRemove, askStaffStart, and
// askStaffRelease are the only ask rules of .claude/settings.json that can
// match a call of the tool, so Claude Code asks the human to confirm every
// removal, staff start, and staff release outside the session too (an ask
// rule wins over the allow rule Bash(chief *)), and no other call of the
// tool, however its arguments are written, stops watching at a prompt; a
// wider rule such as Bash(chief staff-*), which would also stop staff-next,
// is refused. Every other ask rule names another tool by a plain command
// word.
func TestSettingsAsksBeforeRemove(t *testing.T) {
	ask := readSettings(t).Permissions.Ask
	toolRules := []string{askRemove, askStaffStart, askStaffRelease}
	for _, want := range toolRules {
		if !slices.Contains(ask, want) {
			t.Errorf("permissions.ask %q lacks %q", ask, want)
		}
	}
	for _, rule := range ask {
		if slices.Contains(toolRules, rule) {
			continue
		}
		if m := otherToolAskRule.FindStringSubmatch(rule); m == nil || m[1] == toolWord {
			t.Errorf("permissions.ask has %q; besides %q only rules naming another tool by a plain word are allowed", rule, toolRules)
		}
	}
}

// TestSettingsAllowsTool: .claude/settings.json allows the tool under the
// name go install gives it, so the watching session calls it without a
// prompt.
func TestSettingsAllowsTool(t *testing.T) {
	want := "Bash(" + toolWord + " *)"
	if allow := readSettings(t).Permissions.Allow; !slices.Contains(allow, want) {
		t.Errorf("permissions.allow %q does not contain %q", allow, want)
	}
}

// TestInstallTargetInMakefile: the Makefile's install-chief target installs
// this package, so make install-chief installs the tool the definition runs.
func TestInstallTargetInMakefile(t *testing.T) {
	target := "install-" + toolWord
	lines := strings.Split(readRepoFile(t, "Makefile"), "\n")
	i := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, target+":") })
	if i < 0 || i+1 >= len(lines) || lines[i+1] != "\t$(GOCMD) install ./cmd/"+toolWord {
		t.Errorf("Makefile has no %s target whose recipe is $(GOCMD) install ./cmd/%s", target, toolWord)
	}
}

// guidePath is the human guide, whose protocol number the tool defines.
const guidePath = "docs/dev/guides/chief_guide.md"

// architecturePath is the developer document that holds chief's current
// specification, whose values the tool defines.
const architecturePath = "docs/dev/chief_architecture.md"

// TestGuideProtocolMatchesTool: the guide's value table holds the tool's
// Protocol, and the guide is not left describing another version of the tool
// when the number is raised.
func TestGuideProtocolMatchesTool(t *testing.T) {
	guide := readRepoFile(t, guidePath)
	if got := guideValue(guide, "プロトコル番号"); got != strconv.Itoa(chief.Protocol) {
		t.Errorf("%s: protocol number %q, want %d", guidePath, got, chief.Protocol)
	}
}

// TestArchitectureValuesMatchTool: the document's table of subcommands names
// exactly the tool's subcommands, its table of exit codes exactly the four
// codes the tool defines (a code added to main.go must be added here), and the
// section on the state directory names the one the tool opens below
// XDG_STATE_HOME, so the document is not left describing another version of
// the tool. Each value is looked for inside its own heading's section: a
// second table, or the state directory's path moved to another section, must
// not satisfy the check (the break-to-fail record in the commit that split
// this test shows both).
func TestArchitectureValuesMatchTool(t *testing.T) {
	doc := readRepoFile(t, architecturePath)
	subcommands := make([]string, 0, len(subcommandFlags))
	for subcommand := range subcommandFlags {
		subcommands = append(subcommands, subcommand)
	}
	codes := []string{strconv.Itoa(exitOK), strconv.Itoa(exitFailure), strconv.Itoa(exitUsage), strconv.Itoa(exitRefused)}
	for _, tc := range []struct {
		heading string
		column  string
		want    []string
	}{
		{"### 5.1. サブコマンド", "サブコマンド", subcommands},
		{"### 5.2. 終了コード", "終了コード", codes},
	} {
		section := doctestutil.SectionOutsideBlocks(doc, tc.heading)
		if section == "" {
			t.Errorf("%s has no heading %q", architecturePath, tc.heading)
			continue
		}
		table := doctestutil.FindTable(outsideBlocks(section), tc.column)
		if table == nil {
			t.Errorf("%s: the section %q has no table with a %s column", architecturePath, tc.heading, tc.column)
			continue
		}
		var got []string
		for _, row := range table[1:] {
			got = append(got, doctestutil.StripBackticks(row[0]))
		}
		want := slices.Clone(tc.want)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s: the %s table of the section %q lists %q, the tool has %q", architecturePath, tc.column, tc.heading, got, want)
		}
	}
	base := t.TempDir()
	store, err := chief.OpenStore(base)
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(base, store.Dir())
	if err != nil {
		t.Fatal(err)
	}
	const heading = "### 6.1. 状態のディレクトリの場所"
	section := doctestutil.SectionOutsideBlocks(doc, heading)
	if section == "" {
		t.Errorf("%s has no heading %q", architecturePath, heading)
		return
	}
	if want := "`$XDG_STATE_HOME/" + filepath.ToSlash(rel) + "/`"; !strings.Contains(section, want) {
		t.Errorf("%s: the section %q does not name the state directory %s", architecturePath, heading, want)
	}
}

// outsideBlocks returns text with lines inside fenced code blocks replaced by
// blank lines so a table inside an example block does not satisfy FindTable.
func outsideBlocks(text string) string {
	var b strings.Builder
	for _, line := range doctestutil.ScanDocLines(slices.Collect(strings.Lines(text))) {
		if !line.Block {
			b.WriteString(line.Text)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// guideValue returns the value cell of the guide's value table (the table
// with a 値 column) in the row whose first cell is item, or "".
func guideValue(guide, item string) string {
	table := doctestutil.FindTable(guide, "値")
	if table == nil {
		return ""
	}
	col := doctestutil.ColumnIndex(table[0], "値")
	row := doctestutil.TableRow(table, item)
	if row == nil || col >= len(row) {
		return ""
	}
	return doctestutil.StripBackticks(row[col])
}
