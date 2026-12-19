// Package paneinput holds the only types that describe an input chief may send
// to an agent's pane: a task command, the inputs that reset a pane, and the
// switch of a Claude Code model. The part of chief that writes to Herdr takes
// these types and never a string, so what can be sent is limited by the type.
//
// Every struct here has unexported fields and is built only by its
// constructors, which validate their arguments. The enumerations can still be
// converted from any integer outside this package, so every constructor and
// every method that chooses by an enumeration rejects a value outside its
// range in the default branch of its switch. The zero value of every type here
// is never sent.
package paneinput

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/isseis/yt2column/internal/fixprguard"
)

// ErrInvalid reports a value that cannot become part of an input: a malformed
// number, a zero value, an enumeration outside its range, or a combination the
// routing table does not allow.
var ErrInvalid = errors.New("invalid pane input")

// TaskID is a task's four-digit number, the prefix of its directory under
// docs/tasks. The zero value is no task.
type TaskID struct {
	digits string
}

// taskIDDigits is the number of digits a task number has.
const taskIDDigits = 4

// ParseTaskID accepts exactly four ASCII digits.
func ParseTaskID(s string) (TaskID, error) {
	if len(s) != taskIDDigits {
		return TaskID{}, fmt.Errorf("%w: task number %q is not four digits", ErrInvalid, s)
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return TaskID{}, fmt.Errorf("%w: task number %q is not four digits", ErrInvalid, s)
		}
	}
	return TaskID{digits: s}, nil
}

// String returns the four digits, or "" for the zero value.
func (t TaskID) String() string { return t.digits }

// IsZero reports whether t is the zero value.
func (t TaskID) IsZero() bool { return t.digits == "" }

// IssueNumber is a GitHub issue number. The zero value is no issue.
type IssueNumber struct {
	n int
}

// maxIssueDigits bounds an issue number's length, as fixprguard bounds a PR
// number's.
const maxIssueDigits = 9

// ParseIssueNumber accepts decimal digits only: no sign, no leading zero, and
// at most maxIssueDigits digits.
func ParseIssueNumber(s string) (IssueNumber, error) {
	if s == "" || len(s) > maxIssueDigits || s[0] == '0' {
		return IssueNumber{}, fmt.Errorf("%w: issue number %q", ErrInvalid, s)
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return IssueNumber{}, fmt.Errorf("%w: issue number %q", ErrInvalid, s)
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return IssueNumber{}, fmt.Errorf("%w: issue number %q", ErrInvalid, s)
	}
	return IssueNumber{n: n}, nil
}

// String returns the number in decimal, or "" for the zero value.
func (i IssueNumber) String() string {
	if i.n <= 0 {
		return ""
	}
	return strconv.Itoa(i.n)
}

// CommandKind is a command chief reads or may submit: the six task commands
// and /fixpr, which chief reads for display only. The zero value is never
// sent.
type CommandKind int

const (
	// CommandUnknown is no command.
	CommandUnknown CommandKind = iota
	// CommandMkreq is /mkreq <issue>.
	CommandMkreq
	// CommandMkarch is /mkarch <task>.
	CommandMkarch
	// CommandMkplan is /mkplan <task>.
	CommandMkplan
	// CommandRunplan is /runplan <task>.
	CommandRunplan
	// CommandRunpr is /runpr <PR>.
	CommandRunpr
	// CommandMergemain is /mergemain <PR>.
	CommandMergemain
	// CommandFixpr is /fixpr <PR>. It is shown as a running command but is not
	// a condition task command (IsConditionTaskCommand). NewFixpr makes it.
	CommandFixpr
)

// Name returns the command's name without its slash ("mkreq", "mkarch",
// "mkplan", "runplan", "runpr", "mergemain", "fixpr"), or "" for a kind
// outside the seven.
func (k CommandKind) Name() string {
	switch k {
	case CommandMkreq:
		return "mkreq"
	case CommandMkarch:
		return "mkarch"
	case CommandMkplan:
		return "mkplan"
	case CommandRunplan:
		return "runplan"
	case CommandRunpr:
		return "runpr"
	case CommandMergemain:
		return "mergemain"
	case CommandFixpr:
		return "fixpr"
	default:
		return ""
	}
}

// IsConditionTaskCommand reports whether the kind is one of the six task
// commands that the conditions of the automatic /mergemain send and the
// manual /mergemain's conversation-loss warning read as the human's task
// command (a reset compares the name of the human's last command instead). CommandFixpr is shown as a running command but is
// not one of them: after it, the conditions read a human input, as they did
// before it was read at all. Contract: the answer is by kind, never by name,
// and a kind outside the seven is false.
func (k CommandKind) IsConditionTaskCommand() bool {
	switch k {
	case CommandMkreq, CommandMkarch, CommandMkplan, CommandRunplan, CommandRunpr, CommandMergemain:
		return true
	default:
		return false
	}
}

// commandKinds are the seven command kinds that have a name.
var commandKinds = []CommandKind{CommandMkreq, CommandMkarch, CommandMkplan, CommandRunplan, CommandRunpr, CommandMergemain, CommandFixpr}

// ParseCommandKind returns the kind whose Name is name. Contract: only the
// seven names Name returns are accepted, compared whole; any other text, ""
// included, is ErrInvalid, never a guessed kind.
func ParseCommandKind(name string) (CommandKind, error) {
	for _, k := range commandKinds {
		if k.Name() == name {
			return k, nil
		}
	}
	return CommandUnknown, fmt.Errorf("%w: command name %q", ErrInvalid, name)
}

// RouteKey names one row of the routing table in _context.md. The zero value
// has no route, so nothing is sent.
type RouteKey int

const (
	// RouteUnknown is no route.
	RouteUnknown RouteKey = iota
	// RouteTaskDocuments is the row of /mkreq, /mkarch, and /mkplan.
	RouteTaskDocuments
	// RouteRunplanHigh is /runplan for the requirement high.
	RouteRunplanHigh
	// RouteRunplanStandardReview is /runplan for the requirement
	// standard+high-review.
	RouteRunplanStandardReview
	// RouteRunplanLow is /runplan for the requirement low.
	RouteRunplanLow
	// RouteRunplanTakeover is /runplan handed back to open the PR after an
	// OpenCode run stopped before it.
	RouteRunplanTakeover
	// RouteRunpr is /runpr.
	RouteRunpr
	// RouteRunprMergeGate is the /runpr staff sends after a /runpr of the
	// runpr row stopped without a question, to an agent that can launch the
	// merge gate's worker. chief itself never sends to it.
	RouteRunprMergeGate
	// RouteMergemain is /mergemain.
	RouteMergemain
	// RouteFixprDocuments is /fixpr for a documents PR.
	RouteFixprDocuments
	// RouteFixprHigh is /fixpr for a plan PR of the requirement high.
	RouteFixprHigh
	// RouteFixprStandardReview is /fixpr for a plan PR of the requirement
	// standard+high-review.
	RouteFixprStandardReview
	// RouteFixprLow is /fixpr for a plan PR of the requirement low.
	RouteFixprLow
	// RouteFixprOther is /fixpr for any other PR.
	RouteFixprOther
)

// RouteKeys lists every route key with a row, in the order of the routing
// table.
func RouteKeys() []RouteKey {
	return []RouteKey{
		RouteTaskDocuments,
		RouteRunplanHigh,
		RouteRunplanStandardReview,
		RouteRunplanLow,
		RouteRunplanTakeover,
		RouteRunpr,
		RouteRunprMergeGate,
		RouteMergemain,
		RouteFixprDocuments,
		RouteFixprHigh,
		RouteFixprStandardReview,
		RouteFixprLow,
		RouteFixprOther,
	}
}

// AgentKind is the agent a route sends to. The zero value is no agent.
type AgentKind int

const (
	// AgentUnknown is no agent.
	AgentUnknown AgentKind = iota
	// AgentClaudeCode is Claude Code.
	AgentClaudeCode
	// AgentOpenCode is OpenCode.
	AgentOpenCode
)

// ClaudeModel is the argument of Claude Code's /model. Only the values the
// routing table may name exist; the zero value is no model.
type ClaudeModel int

const (
	// ClaudeModelUnknown is no model.
	ClaudeModelUnknown ClaudeModel = iota
	// ClaudeModelOpus is /model opus.
	ClaudeModelOpus
	// ClaudeModelSonnet is /model sonnet.
	ClaudeModelSonnet
)

// argument returns the /model argument of m, rejecting the zero value and a
// value outside the range.
func (m ClaudeModel) argument() (string, error) {
	switch m {
	case ClaudeModelOpus:
		return "opus", nil
	case ClaudeModelSonnet:
		return "sonnet", nil
	default:
		return "", fmt.Errorf("%w: Claude Code model %d", ErrInvalid, int(m))
	}
}

// ParseClaudeModel accepts the /model arguments the routing table may name:
// "opus" and "sonnet".
func ParseClaudeModel(s string) (ClaudeModel, error) {
	switch s {
	case "opus":
		return ClaudeModelOpus, nil
	case "sonnet":
		return ClaudeModelSonnet, nil
	default:
		return ClaudeModelUnknown, fmt.Errorf("%w: Claude Code model %q", ErrInvalid, s)
	}
}

// OpenCodeModel is a routing-table cell that names the model an OpenCode
// status line shows between its first and last middle-dot separators
// (" \u00b7 "). The cell is either a model name, such as
// "DeepSeek V4.1 Flash 1017 OpenCode Go", compared with the shown text as a
// whole, or a pattern in which one word is the version placeholder
// "{version}", such as "DeepSeek V4.1 Flash {version} OpenCode Go". A pattern
// matches only two exact texts: the words before and after the placeholder
// with one word of ASCII digits in its place, or with no word in its place.
// The cell declares the pattern; the shown text never chooses it. The value
// stays comparable with == and the zero value is no model: a parsed value
// always has a non-empty name.
type OpenCodeModel struct {
	name      string
	versioned bool
	// before and after are the words before and after the placeholder,
	// joined by single spaces; each is empty when the placeholder is the
	// first or the last word. Both are empty when versioned is false.
	before string
	after  string
}

// maxOpenCodeModelLength bounds a model name; a routing-table cell longer than
// this is not a model name.
const maxOpenCodeModelLength = 128

// openCodeVersionWord is the word of a routing-table cell that marks where an
// OpenCode status line shows the model's version.
const openCodeVersionWord = "{version}"

// ParseOpenCodeModel accepts words of printable ASCII other than the space,
// separated by single spaces, with no space at either end. A word that is
// exactly "{version}" makes the cell a pattern; it may appear once, and the
// cell must hold another word. A brace in any other word is rejected, so a
// misspelled placeholder never reads as a model name.
func ParseOpenCodeModel(s string) (OpenCodeModel, error) {
	if s == "" || len(s) > maxOpenCodeModelLength || s[0] == ' ' || s[len(s)-1] == ' ' {
		return OpenCodeModel{}, fmt.Errorf("%w: OpenCode model %q", ErrInvalid, s)
	}
	for i := range len(s) {
		c := s[i]
		if c < ' ' || c > '~' || (c == ' ' && s[i-1] == ' ') {
			return OpenCodeModel{}, fmt.Errorf("%w: OpenCode model %q", ErrInvalid, s)
		}
	}
	words := strings.Split(s, " ")
	at := -1
	for i, w := range words {
		switch {
		case w == openCodeVersionWord:
			if at >= 0 {
				return OpenCodeModel{}, fmt.Errorf("%w: OpenCode model %q has more than one %s", ErrInvalid, s, openCodeVersionWord)
			}
			at = i
		case strings.ContainsAny(w, "{}"):
			return OpenCodeModel{}, fmt.Errorf("%w: OpenCode model %q has a brace outside %s", ErrInvalid, s, openCodeVersionWord)
		}
	}
	if at < 0 {
		return OpenCodeModel{name: s}, nil
	}
	if len(words) == 1 {
		return OpenCodeModel{}, fmt.Errorf("%w: OpenCode model %q has no word other than %s", ErrInvalid, s, openCodeVersionWord)
	}
	return OpenCodeModel{
		name:      s,
		versioned: true,
		before:    strings.Join(words[:at], " "),
		after:     strings.Join(words[at+1:], " "),
	}, nil
}

// String returns the routing-table cell as written, "{version}" included, or
// "" for the zero value.
func (m OpenCodeModel) String() string { return m.name }

// Matches reports whether the text an OpenCode status line shows between its
// first and last middle-dot separators is this model. A model name matches
// only the same text. A pattern matches only the text of the words before and
// after the placeholder joined by single spaces, either with no word in the
// placeholder's place or with one word of ASCII digits there; the two forms
// are compared separately, as whole texts. The zero value matches nothing.
func (m OpenCodeModel) Matches(shown string) bool {
	if m.name == "" {
		return false
	}
	if !m.versioned {
		return shown == m.name
	}
	if shown == joinNonEmpty(m.before, m.after) {
		return true
	}
	prefix, suffix := m.before, m.after
	if prefix != "" {
		prefix += " "
	}
	if suffix != "" {
		suffix = " " + suffix
	}
	if len(shown) <= len(prefix)+len(suffix) || !strings.HasPrefix(shown, prefix) || !strings.HasSuffix(shown, suffix) {
		return false
	}
	version := shown[len(prefix) : len(shown)-len(suffix)]
	for i := range len(version) {
		if version[i] < '0' || version[i] > '9' {
			return false
		}
	}
	return true
}

// joinNonEmpty joins a and b with one space, leaving out an empty side and its
// space.
func joinNonEmpty(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	default:
		return a + " " + b
	}
}

// ClaudeEffort is the argument of Claude Code's /effort. Only the five values
// Claude Code accepts exist; the zero value is no effort.
type ClaudeEffort int

const (
	// ClaudeEffortUnknown is no effort.
	ClaudeEffortUnknown ClaudeEffort = iota
	// ClaudeEffortLow is /effort low.
	ClaudeEffortLow
	// ClaudeEffortMedium is /effort medium.
	ClaudeEffortMedium
	// ClaudeEffortHigh is /effort high.
	ClaudeEffortHigh
	// ClaudeEffortXHigh is /effort xhigh.
	ClaudeEffortXHigh
	// ClaudeEffortMax is /effort max.
	ClaudeEffortMax
)

// argument returns the /effort argument of e, rejecting the zero value and a
// value outside the range.
func (e ClaudeEffort) argument() (string, error) {
	switch e {
	case ClaudeEffortLow:
		return "low", nil
	case ClaudeEffortMedium:
		return "medium", nil
	case ClaudeEffortHigh:
		return "high", nil
	case ClaudeEffortXHigh:
		return "xhigh", nil
	case ClaudeEffortMax:
		return "max", nil
	default:
		return "", fmt.Errorf("%w: Claude Code effort %d", ErrInvalid, int(e))
	}
}

// String returns the /effort argument of e, or "" for the zero value or a value
// outside the range.
func (e ClaudeEffort) String() string {
	s, err := e.argument()
	if err != nil {
		return ""
	}
	return s
}

// ParseClaudeEffort accepts the five /effort arguments Claude Code accepts:
// "low", "medium", "high", "xhigh", and "max".
func ParseClaudeEffort(s string) (ClaudeEffort, error) {
	switch s {
	case "low":
		return ClaudeEffortLow, nil
	case "medium":
		return ClaudeEffortMedium, nil
	case "high":
		return ClaudeEffortHigh, nil
	case "xhigh":
		return ClaudeEffortXHigh, nil
	case "max":
		return ClaudeEffortMax, nil
	default:
		return ClaudeEffortUnknown, fmt.Errorf("%w: Claude Code effort %q", ErrInvalid, s)
	}
}

// OpenCodeEffort is the reasoning effort after the last middle-dot separator
// (" \u00b7 ") of an OpenCode status line, or explicitly none ("-" in the
// routing table, matching a status line with only one separator). The zero
// value is unset and matches nothing.
type OpenCodeEffort struct {
	word string
	set  bool
}

// maxOpenCodeEffortLength bounds an OpenCode effort word; a routing-table cell
// longer than this is not an effort word.
const maxOpenCodeEffortLength = 64

// ParseOpenCodeEffort accepts a single word of printable ASCII without spaces,
// or "-" for a model with no reasoning effort.
func ParseOpenCodeEffort(s string) (OpenCodeEffort, error) {
	if s == "-" {
		return OpenCodeEffort{set: true}, nil
	}
	if s == "" || len(s) > maxOpenCodeEffortLength {
		return OpenCodeEffort{}, fmt.Errorf("%w: OpenCode effort %q", ErrInvalid, s)
	}
	for i := range len(s) {
		if s[i] < '!' || s[i] > '~' {
			return OpenCodeEffort{}, fmt.Errorf("%w: OpenCode effort %q", ErrInvalid, s)
		}
	}
	return OpenCodeEffort{word: s, set: true}, nil
}

// String returns the routing-table spelling ("-" for none, the word when set,
// or "" for the zero value).
func (e OpenCodeEffort) String() string {
	if !e.set {
		return ""
	}
	if e.word == "" {
		return "-"
	}
	return e.word
}

// Matches reports whether shown, the text after the last middle-dot separator
// of an OpenCode status line ("" when the status line has only one separator),
// matches this effort. The zero value matches nothing.
func (e OpenCodeEffort) Matches(shown string) bool {
	return e.set && shown == e.word
}

// Route is one parsed row of the routing table: the agent, its model, and its
// effort. The zero value has no agent and is never sent to.
type Route struct {
	agent          AgentKind
	claude         ClaudeModel
	claudeEffort   ClaudeEffort
	openCode       OpenCodeModel
	openCodeEffort OpenCodeEffort
}

// NewClaudeRoute returns a Claude Code route with model m and effort e.
func NewClaudeRoute(m ClaudeModel, e ClaudeEffort) (Route, error) {
	if _, err := m.argument(); err != nil {
		return Route{}, err
	}
	if _, err := e.argument(); err != nil {
		return Route{}, err
	}
	return Route{agent: AgentClaudeCode, claude: m, claudeEffort: e}, nil
}

// NewOpenCodeRoute returns an OpenCode route with model m and effort e.
func NewOpenCodeRoute(m OpenCodeModel, e OpenCodeEffort) (Route, error) {
	if m.name == "" {
		return Route{}, fmt.Errorf("%w: OpenCode route without a model", ErrInvalid)
	}
	if !e.set {
		return Route{}, fmt.Errorf("%w: OpenCode route without an effort", ErrInvalid)
	}
	return Route{agent: AgentOpenCode, openCode: m, openCodeEffort: e}, nil
}

// Agent returns the route's agent, AgentUnknown for the zero value.
func (r Route) Agent() AgentKind { return r.agent }

// ClaudeModel returns the model of a Claude Code route, ClaudeModelUnknown
// otherwise.
func (r Route) ClaudeModel() ClaudeModel { return r.claude }

// ClaudeEffort returns the effort of a Claude Code route, ClaudeEffortUnknown
// otherwise.
func (r Route) ClaudeEffort() ClaudeEffort { return r.claudeEffort }

// OpenCodeModel returns the model of an OpenCode route, the zero value
// otherwise.
func (r Route) OpenCodeModel() OpenCodeModel { return r.openCode }

// OpenCodeEffort returns the effort of an OpenCode route, the zero value
// otherwise.
func (r Route) OpenCodeEffort() OpenCodeEffort { return r.openCodeEffort }

// ModelText returns the model as the routing table names it, for display.
func (r Route) ModelText() (string, error) {
	switch r.agent {
	case AgentClaudeCode:
		return r.claude.argument()
	case AgentOpenCode:
		if r.openCode.name == "" {
			return "", fmt.Errorf("%w: OpenCode route without a model", ErrInvalid)
		}
		return r.openCode.name, nil
	default:
		return "", fmt.Errorf("%w: route agent %d", ErrInvalid, int(r.agent))
	}
}

// EffortText returns the effort as the routing table names it, for display.
func (r Route) EffortText() (string, error) {
	switch r.agent {
	case AgentClaudeCode:
		return r.claudeEffort.argument()
	case AgentOpenCode:
		if !r.openCodeEffort.set {
			return "", fmt.Errorf("%w: OpenCode route without an effort", ErrInvalid)
		}
		return r.openCodeEffort.String(), nil
	default:
		return "", fmt.Errorf("%w: route agent %d", ErrInvalid, int(r.agent))
	}
}

// RunprMode is whether a /runpr invocation runs in normal mode or staff mode
// (--staff). The zero value is RunprModeUnknown.
type RunprMode int

const (
	// RunprModeUnknown is no /runpr mode.
	RunprModeUnknown RunprMode = iota
	// RunprModeNormal is /runpr <PR>.
	RunprModeNormal
	// RunprModeStaff is /runpr <PR> --staff.
	RunprModeStaff
)

// RunprArg is a validated /runpr argument: the PR number and its mode. Only
// ParseRunprArg builds one.
type RunprArg struct {
	pr   fixprguard.PRNumber
	mode RunprMode
}

// PR returns the validated PR number.
func (a RunprArg) PR() fixprguard.PRNumber { return a.pr }

// Mode returns the /runpr mode (RunprModeNormal or RunprModeStaff).
func (a RunprArg) Mode() RunprMode { return a.mode }

// String formats a validated RunprArg in its canonical form ("<PR>" or
// "<PR> --staff"), or "" for the zero value.
func (a RunprArg) String() string {
	if a.pr == (fixprguard.PRNumber{}) {
		return ""
	}
	switch a.mode {
	case RunprModeNormal:
		return a.pr.String()
	case RunprModeStaff:
		return a.pr.String() + " --staff"
	default:
		return ""
	}
}

// ParseRunprArg parses a /runpr argument: "<PR>" (RunprModeNormal) or
// "<PR> --staff" (RunprModeStaff). Any other form is ErrInvalid.
func ParseRunprArg(arg string) (RunprArg, error) {
	head, rest, hasSpace := strings.Cut(arg, " ")
	pr, err := fixprguard.ParsePRNumber(head)
	if err != nil {
		return RunprArg{}, fmt.Errorf("%w: /runpr argument %q: %w", ErrInvalid, arg, err)
	}
	if !hasSpace {
		return RunprArg{pr: pr, mode: RunprModeNormal}, nil
	}
	if rest == "--staff" {
		return RunprArg{pr: pr, mode: RunprModeStaff}, nil
	}
	return RunprArg{}, fmt.Errorf("%w: /runpr argument %q", ErrInvalid, arg)
}

// Command is a validated task command; only its constructors make one. The
// route is decided by the constructor from the command kind (and, for
// /runplan, from the route key the caller read from the plan), never from
// text.
type Command struct {
	kind  CommandKind
	task  TaskID
	issue IssueNumber
	pr    fixprguard.PRNumber
	route RouteKey
	// staff marks the staff /runpr, which carries --staff after the PR.
	staff bool
}

// NewMkreq returns /mkreq <issue>.
func NewMkreq(issue IssueNumber) (Command, error) {
	if issue.n <= 0 {
		return Command{}, fmt.Errorf("%w: /mkreq without an issue", ErrInvalid)
	}
	return Command{kind: CommandMkreq, issue: issue, route: RouteTaskDocuments}, nil
}

// NewMkarch returns /mkarch <task>.
func NewMkarch(task TaskID) (Command, error) {
	return newTaskCommand(CommandMkarch, task, RouteTaskDocuments)
}

// NewMkplan returns /mkplan <task>.
func NewMkplan(task TaskID) (Command, error) {
	return newTaskCommand(CommandMkplan, task, RouteTaskDocuments)
}

// NewRunplan returns /runplan <task> sent by route, which must be one of the
// /runplan routes.
func NewRunplan(task TaskID, route RouteKey) (Command, error) {
	switch route {
	case RouteRunplanHigh, RouteRunplanStandardReview, RouteRunplanLow, RouteRunplanTakeover:
		return newTaskCommand(CommandRunplan, task, route)
	default:
		return Command{}, fmt.Errorf("%w: route %d is not a /runplan route", ErrInvalid, int(route))
	}
}

// NewRunpr returns /runpr <pr>.
func NewRunpr(pr fixprguard.PRNumber) (Command, error) {
	if pr == (fixprguard.PRNumber{}) {
		return Command{}, fmt.Errorf("%w: /runpr without a PR number", ErrInvalid)
	}
	return Command{kind: CommandRunpr, pr: pr, route: RouteRunpr}, nil
}

// NewStaffRunpr returns /runpr <pr> --staff sent by route, the /runpr staff
// sends: the same command as NewRunpr's, told apart by its constructor and
// never by text, so chief, which builds only NewRunpr's, never types it.
// route is RouteRunpr or RouteRunprMergeGate; any other route is ErrInvalid.
func NewStaffRunpr(pr fixprguard.PRNumber, route RouteKey) (Command, error) {
	if pr == (fixprguard.PRNumber{}) {
		return Command{}, fmt.Errorf("%w: /runpr without a PR number", ErrInvalid)
	}
	switch route {
	case RouteRunpr, RouteRunprMergeGate:
		return Command{kind: CommandRunpr, pr: pr, route: route, staff: true}, nil
	default:
		return Command{}, fmt.Errorf("%w: route %d is not a staff /runpr route", ErrInvalid, int(route))
	}
}

// NewMergemain returns /mergemain <pr>.
func NewMergemain(pr fixprguard.PRNumber) (Command, error) {
	if pr == (fixprguard.PRNumber{}) {
		return Command{}, fmt.Errorf("%w: /mergemain without a PR number", ErrInvalid)
	}
	return Command{kind: CommandMergemain, pr: pr, route: RouteMergemain}, nil
}

// NewFixpr returns /fixpr <pr> sent by route, which must be one of the five
// /fixpr routes. The route is decided from the PR's class by the caller,
// never from text.
func NewFixpr(pr fixprguard.PRNumber, route RouteKey) (Command, error) {
	if pr == (fixprguard.PRNumber{}) {
		return Command{}, fmt.Errorf("%w: /fixpr without a PR number", ErrInvalid)
	}
	switch route {
	case RouteFixprDocuments, RouteFixprHigh, RouteFixprStandardReview, RouteFixprLow, RouteFixprOther:
		return Command{kind: CommandFixpr, pr: pr, route: route}, nil
	default:
		return Command{}, fmt.Errorf("%w: route %d is not a /fixpr route", ErrInvalid, int(route))
	}
}

func newTaskCommand(kind CommandKind, task TaskID, route RouteKey) (Command, error) {
	if task.IsZero() {
		return Command{}, fmt.Errorf("%w: command %d without a task", ErrInvalid, int(kind))
	}
	return Command{kind: kind, task: task, route: route}, nil
}

// Route returns the routing-table row the command is sent by, RouteUnknown
// for the zero value.
func (c Command) Route() RouteKey { return c.route }

// Text returns the command line typed into the pane, such as
// "/runplan 0088". It rejects the zero value and a kind outside the range, so
// a Command that no constructor made is never typed.
func (c Command) Text() (string, error) {
	switch c.kind {
	case CommandMkreq:
		if c.issue.n <= 0 {
			break
		}
		return "/mkreq " + c.issue.String(), nil
	case CommandMkarch:
		return c.taskText("/mkarch ")
	case CommandMkplan:
		return c.taskText("/mkplan ")
	case CommandRunplan:
		return c.taskText("/runplan ")
	case CommandRunpr:
		if c.pr == (fixprguard.PRNumber{}) {
			break
		}
		return "/runpr " + c.runprArg(), nil
	case CommandMergemain:
		if c.pr == (fixprguard.PRNumber{}) {
			break
		}
		return "/mergemain " + c.pr.String(), nil
	case CommandFixpr:
		if c.pr == (fixprguard.PRNumber{}) {
			break
		}
		return "/fixpr " + c.pr.String(), nil
	}
	return "", fmt.Errorf("%w: command %d", ErrInvalid, int(c.kind))
}

// Parts returns the command's kind and its argument as Text types it, such
// as CommandRunplan and "0093". It rejects the zero value and a kind outside
// the range, as Text does, so the parts of a Command no constructor made are
// never read.
func (c Command) Parts() (CommandKind, string, error) {
	if _, err := c.Text(); err != nil {
		return CommandUnknown, "", err
	}
	switch c.kind {
	case CommandMkreq:
		return c.kind, c.issue.String(), nil
	case CommandMkarch, CommandMkplan, CommandRunplan:
		return c.kind, c.task.String(), nil
	case CommandRunpr:
		return c.kind, c.runprArg(), nil
	case CommandMergemain, CommandFixpr:
		return c.kind, c.pr.String(), nil
	default:
		return CommandUnknown, "", fmt.Errorf("%w: command %d", ErrInvalid, int(c.kind))
	}
}

// runprArg returns the argument of a /runpr: the PR, and --staff after it
// for the staff /runpr, in the form ParseRunprArg reads.
func (c Command) runprArg() string {
	mode := RunprModeNormal
	if c.staff {
		mode = RunprModeStaff
	}
	return RunprArg{pr: c.pr, mode: mode}.String()
}

func (c Command) taskText(prefix string) (string, error) {
	if c.task.IsZero() {
		return "", fmt.Errorf("%w: command %d without a task", ErrInvalid, int(c.kind))
	}
	return prefix + c.task.String(), nil
}

// PromptKind is the kind of one line typed into a pane. The zero value is
// never typed.
type PromptKind int

const (
	// PromptUnknown is no input.
	PromptUnknown PromptKind = iota
	// PromptClear is Claude Code's /clear, which starts a new session.
	PromptClear
	// PromptNew is OpenCode's /new, which starts a new session.
	PromptNew
	// PromptModel is Claude Code's /model <model>.
	PromptModel
	// PromptEffort is Claude Code's /effort <effort>.
	PromptEffort
	// PromptCommand is a task command.
	PromptCommand
)

// Prompt is one line chief or staff types into a pane: a reset, a model or
// effort switch, or a task command. Only its constructors make one.
type Prompt struct {
	kind    PromptKind
	model   ClaudeModel
	effort  ClaudeEffort
	command Command
}

// ClearSession returns Claude Code's /clear.
func ClearSession() Prompt { return Prompt{kind: PromptClear} }

// NewSession returns OpenCode's /new.
func NewSession() Prompt { return Prompt{kind: PromptNew} }

// SwitchModel returns Claude Code's /model <m>.
func SwitchModel(m ClaudeModel) (Prompt, error) {
	if _, err := m.argument(); err != nil {
		return Prompt{}, err
	}
	return Prompt{kind: PromptModel, model: m}, nil
}

// SwitchEffort returns Claude Code's /effort <e>.
func SwitchEffort(e ClaudeEffort) (Prompt, error) {
	if _, err := e.argument(); err != nil {
		return Prompt{}, err
	}
	return Prompt{kind: PromptEffort, effort: e}, nil
}

// TypeCommand returns the line that submits c.
func TypeCommand(c Command) (Prompt, error) {
	if _, err := c.Text(); err != nil {
		return Prompt{}, err
	}
	return Prompt{kind: PromptCommand, command: c}, nil
}

// Text returns the line to type. It rejects the zero value and a kind outside
// the range.
func (p Prompt) Text() (string, error) {
	switch p.kind {
	case PromptClear:
		return "/clear", nil
	case PromptNew:
		return "/new", nil
	case PromptModel:
		arg, err := p.model.argument()
		if err != nil {
			return "", err
		}
		return "/model " + arg, nil
	case PromptEffort:
		arg, err := p.effort.argument()
		if err != nil {
			return "", err
		}
		return "/effort " + arg, nil
	case PromptCommand:
		return p.command.Text()
	default:
		return "", fmt.Errorf("%w: prompt %d", ErrInvalid, int(p.kind))
	}
}

// MaxOptionNumber is the highest option number a relay can select. The
// samples showed that one digit key selects its option at once, so an option
// numbered 10 or more could not be chosen by its number.
const MaxOptionNumber = 9

// RelayKey is the key press that answers a single-select question with one
// of its options. Contract: it is made only from an agent whose keys were
// checked on its real screens and an option number, never from an option's
// text; the key selects the option by its number wherever the selection is,
// as both agents did when sampled.
type RelayKey struct {
	agent  AgentKind
	number int
}

// SelectOption returns the key that selects option number of a question in
// agent's pane.
func SelectOption(agent AgentKind, number int) (RelayKey, error) {
	k := RelayKey{agent: agent, number: number}
	if _, err := k.Key(); err != nil {
		return RelayKey{}, err
	}
	return k, nil
}

// Key returns the key name herdr agent send-keys takes. It rejects the zero
// value, an agent outside the range, and a number outside 1 to
// MaxOptionNumber.
func (k RelayKey) Key() (string, error) {
	switch k.agent {
	case AgentClaudeCode, AgentOpenCode:
		if k.number < 1 || k.number > MaxOptionNumber {
			return "", fmt.Errorf("%w: option number %d", ErrInvalid, k.number)
		}
		return strconv.Itoa(k.number), nil
	default:
		return "", fmt.Errorf("%w: relay to agent %d", ErrInvalid, int(k.agent))
	}
}
