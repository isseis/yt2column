package chief

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Fixed lines of Claude Code screens, as the samples show them. The question
// shapes are those of 2.1.357; the permission prompt has the footers of both
// 2.1.322 and 2.1.357.
const (
	claudeFooterSingle        = "  ↑/↓ to navigate · enter to select · esc to cancel"
	claudeFooterMulti         = "  ↑/↓ to navigate · space to toggle · esc to cancel"
	claudeFooterTabs          = "  ↑/↓ to navigate · ←/→ to switch · enter to select · esc to cancel"
	claudeFooterPermission    = " Esc to cancel · Tab to amend"
	claudeFooterPermissionNew = " tab to amend · esc to cancel"
	claudeProceed             = " Do you want to proceed?"
	claudeHeaderPrefix        = "  Ask · "
	claudeTabBarPrefix        = "  Ask  "
	claudeTabSeparator        = "   "
	claudeTabSubmit           = "Submit"
	claudeTabAnsweredSuffix   = " ✔"
	claudeTextIndent          = "  "
	claudeTextBar             = "│"
	claudeTextBarPrefix       = "│ "
	claudeOptionIndent        = "  "
	claudeFreeText            = "Type something else"
	claudeMultiSubmit         = "       Submit"
	claudeReviewSubmit        = "Submit answers"
	claudeReviewCancel        = "Cancel"
	claudeCursor              = "❯ "
	claudeNoCursor            = "  "
	claudePromptMark          = "❯\u00a0"
	claudeEmptyPrompt         = "❯"
	claudeDescIndent          = "       "
	claudeMultiDescIndent     = "           "
	claudeMultiBox            = "[ ] "
	claudePermissionIndent    = " "
	claudePermissionWrap      = "      "
	claudeStatusIndent        = "  "
)

// Line counts of the fixed parts of Claude Code widgets.
const (
	// claudeWidgetTail is a blank line and the footer.
	claudeWidgetTail = 2
	// claudeWidgetHeadLines is the header line and the blank line under it.
	claudeWidgetHeadLines = 2
	// claudePermissionTail is a blank line and the footer.
	claudePermissionTail = 2
	// claudeMinTabs is the fewest tabs of a tabbed question.
	claudeMinTabs = 2
)

// claudeMergeStart matches a squeezed text that begins with the merge
// question, whatever follows it.
var claudeMergeStart = regexp.MustCompile(strings.TrimSuffix(mergeQuestionSqueezed.String(), "$"))

// claudePlaceholderText matches the placeholder of an empty input line: one
// quoted suggestion after "Try".
var claudePlaceholderText = regexp.MustCompile(`^Try "[^"\n]+"$`)

// parseClaudeScreen reads a Claude Code pane screen. Contract: it returns a
// question or a prompt only for the shapes of the samples, with every line of
// the widget accounted for; any other screen is ScreenUnmatched.
func parseClaudeScreen(raw string) Screen {
	all, err := parseANSIScreen(raw)
	if err != nil {
		return unmatched
	}
	lines := trimmedLines(all)
	if len(lines) == 0 {
		return unmatched
	}
	var q *Question
	switch lines[len(lines)-1].text {
	case claudeFooterSingle:
		q = claudeSingleQuestion(lines)
	case claudeFooterMulti:
		q = claudeMultiQuestion(lines)
	case claudeFooterTabs:
		q = claudeTabbedQuestion(lines)
	case claudeFooterPermission, claudeFooterPermissionNew:
		q = claudePermission(lines)
	default:
		return claudePrompt(lines)
	}
	if q == nil || !finishQuestion(q) {
		return unmatched
	}
	return Screen{Kind: ScreenQuestion, Question: q}
}

// claudeOptionLine is an option line split into its parts.
type claudeOptionLine struct {
	cursor bool
	number int
	label  string
}

// claudeOption splits an option line into its cursor mark, number, and
// label. indent is the text before the cursor column.
func claudeOption(text, indent string) (claudeOptionLine, bool) {
	body, found := strings.CutPrefix(text, indent)
	if !found {
		return claudeOptionLine{}, false
	}
	var o claudeOptionLine
	switch {
	case strings.HasPrefix(body, claudeCursor):
		o.cursor, body = true, body[len(claudeCursor):]
	case strings.HasPrefix(body, claudeNoCursor):
		body = body[len(claudeNoCursor):]
	default:
		return claudeOptionLine{}, false
	}
	m := numberedOption.FindStringSubmatch(body)
	if m == nil {
		return claudeOptionLine{}, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return claudeOptionLine{}, false
	}
	o.number, o.label = n, m[2]
	return o, true
}

// lastRuleBefore returns the index of the last box-drawing rule (U+2500)
// before end, or -1.
func lastRuleBefore(lines []screenLine, end int) int {
	for i := end - 1; i >= 0; i-- {
		if isRule(lines[i].text, '─') {
			return i
		}
	}
	return -1
}

// claudeTitledRule matches the input box's top rule when Claude Code draws
// the session's title in it (claude-titled-rule.ansi): rules, a space, the
// title, a space, and rules.
var claudeTitledRule = regexp.MustCompile(`^─{3,} [^─]*[^─ ] ─+$`)

// boxTopBefore returns the index of the input box's top rule above bottom: the
// last line before it that is a rule, plain or with a title, or -1.
func boxTopBefore(lines []screenLine, bottom int) int {
	for i := bottom - 1; i >= 0; i-- {
		if isRule(lines[i].text, '─') || claudeTitledRule.MatchString(lines[i].text) {
			return i
		}
	}
	return -1
}

// claudeWidgetTop returns the index of the rule that opens a question widget,
// or -1.
func claudeWidgetTop(lines []screenLine) int {
	return lastRuleBefore(lines, len(lines)-claudeWidgetTail)
}

// claudeQuestionTop returns the index of the rule that opens the question
// widget at the bottom of lines, or -1. It chooses the widget by its last
// line, as parseClaudeScreen does.
func claudeQuestionTop(lines []screenLine) int {
	switch lines[len(lines)-1].text {
	case claudeFooterSingle, claudeFooterMulti, claudeFooterTabs:
		return claudeWidgetTop(lines)
	case claudeFooterPermission, claudeFooterPermissionNew:
		if f, ok := claudePermissionFrame(lines); ok {
			return f.top
		}
		return -1
	default:
		return -1
	}
}

// nonBlank returns the lines of a widget without its blank spacer lines.
func nonBlank(lines []screenLine) []screenLine {
	out := make([]screenLine, 0, len(lines))
	for _, l := range lines {
		if l.text != "" {
			out = append(out, l)
		}
	}
	return out
}

// claudeWidget is a question widget without its blank lines: the header line
// and the lines between the blank line under it and the blank line above the
// footer.
type claudeWidget struct {
	header string
	body   []screenLine
}

// claudeWidgetOf splits a question widget: it runs from the last rule to the
// footer, with a blank line under its header and above the footer.
func claudeWidgetOf(lines []screenLine) (claudeWidget, bool) {
	end := len(lines) - claudeWidgetTail
	if end < 0 || lines[end].text != "" {
		return claudeWidget{}, false
	}
	top := claudeWidgetTop(lines)
	start := top + 1 + claudeWidgetHeadLines
	if top < 0 || start > end || lines[top+2].text != "" {
		return claudeWidget{}, false
	}
	return claudeWidget{header: lines[top+1].text, body: nonBlank(lines[start:end])}, true
}

// claudeSingleQuestion reads a single-select question.
func claudeSingleQuestion(lines []screenLine) *Question {
	w, ok := claudeWidgetOf(lines)
	if !ok || !claudeIsHeader(w.header) {
		return nil
	}
	q, cursor, ok := claudeAsk(w.body, false)
	if !ok {
		return nil
	}
	q.Kind, q.Relay, q.Cursor = QuestionSingle, RelayAllowed, cursor
	return q
}

// claudeMultiQuestion reads a multi-select question: its last line is the
// submit line.
func claudeMultiQuestion(lines []screenLine) *Question {
	w, ok := claudeWidgetOf(lines)
	if !ok || !claudeIsHeader(w.header) || len(w.body) == 0 || w.body[len(w.body)-1].text != claudeMultiSubmit {
		return nil
	}
	q, _, ok := claudeAsk(w.body[:len(w.body)-1], true)
	if !ok {
		return nil
	}
	q.Kind, q.Relay = QuestionMulti, RelayBlockMulti
	return q
}

// claudeTabbedQuestion reads the current tab of a tabbed question, or its
// last page, which asks to submit the answers given so far. The two have the
// same footer and are told apart by their options.
func claudeTabbedQuestion(lines []screenLine) *Question {
	w, ok := claudeWidgetOf(lines)
	if !ok {
		return nil
	}
	tabs, ok := claudeTabNames(w.header)
	if !ok {
		return nil
	}
	q := claudeReview(w.body)
	if q == nil {
		if q, _, ok = claudeAsk(w.body, false); !ok {
			return nil
		}
	}
	q.Kind, q.Relay, q.Tabs = QuestionTabs, RelayBlockTabs, tabs
	return q
}

// claudeIsHeader reports whether text is the header of a question without
// tabs.
func claudeIsHeader(text string) bool {
	name, ok := strings.CutPrefix(text, claudeHeaderPrefix)
	return ok && name != ""
}

// claudeTabNames reads the tab bar of a tabbed question: two or more names,
// an answered one marked, then Submit.
func claudeTabNames(bar string) ([]string, bool) {
	rest, ok := strings.CutPrefix(bar, claudeTabBarPrefix)
	if !ok {
		return nil, false
	}
	entries := strings.Split(rest, claudeTabSeparator)
	last := len(entries) - 1
	if last < claudeMinTabs || entries[last] != claudeTabSubmit {
		return nil, false
	}
	names := make([]string, 0, last)
	for _, e := range entries[:last] {
		name := strings.TrimSuffix(e, claudeTabAnsweredSuffix)
		if name == "" || strings.TrimSpace(name) != name {
			return nil, false
		}
		names = append(names, name)
	}
	return names, true
}

// claudeFirstOption returns the index of the line of option 1, or len(body).
func claudeFirstOption(body []screenLine) int {
	for i, l := range body {
		if o, ok := claudeOption(l.text, claudeOptionIndent); ok && o.number == 1 {
			return i
		}
	}
	return len(body)
}

// claudeAsk reads the question text and the options of a question, the last
// of which is the free-text option. It returns the number of the option the
// cursor is on.
func claudeAsk(body []screenLine, multi bool) (*Question, int, bool) {
	first := claudeFirstOption(body)
	if first == 0 || first == len(body) {
		return nil, 0, false
	}
	text, ok := claudeQuestionText(body[:first])
	if !ok {
		return nil, 0, false
	}
	q := &Question{Text: text}
	cursor, ok := claudeOptions(q, body[first:], multi)
	if !ok {
		return nil, 0, false
	}
	return q, cursor, true
}

// claudeTextLines strips the indent every line of a widget's text has.
func claudeTextLines(lines []screenLine) ([]string, bool) {
	texts := make([]string, 0, len(lines))
	for _, l := range lines {
		t, ok := strings.CutPrefix(l.text, claudeTextIndent)
		if !ok {
			return nil, false
		}
		texts = append(texts, t)
	}
	return texts, true
}

// claudeQuestionText reads the text of a question. Contract: it accepts only
// the two shapes of the samples, one line without a bar, or two or more
// lines each starting with the bar; and it refuses several lines that begin
// with the merge question, wrapped or not, which would otherwise read as an
// ordinary question.
func claudeQuestionText(lines []screenLine) (string, bool) {
	texts, ok := claudeTextLines(lines)
	if !ok {
		return "", false
	}
	if len(texts) == 1 {
		return texts[0], !strings.HasPrefix(texts[0], claudeTextBar)
	}
	for i, t := range texts {
		if texts[i], ok = strings.CutPrefix(t, claudeTextBarPrefix); !ok {
			return "", false
		}
	}
	joined := joinTexts(texts)
	if claudeMergeStart.MatchString(strings.Join(strings.Fields(joined), "")) {
		return "", false
	}
	return joined, true
}

// claudeReview reads the options of the last page of a tabbed question and
// the list of answers above them, or returns nil for any other body.
func claudeReview(body []screenLine) *Question {
	first := claudeFirstOption(body)
	if first == 0 || len(body)-first != 2 {
		return nil
	}
	submit, ok1 := claudeOption(body[first].text, claudeOptionIndent)
	cancel, ok2 := claudeOption(body[first+1].text, claudeOptionIndent)
	if !ok1 || !ok2 || submit.label != claudeReviewSubmit || cancel.label != claudeReviewCancel ||
		cancel.number != submit.number+1 || submit.cursor == cancel.cursor {
		return nil
	}
	texts, ok := claudeTextLines(body[:first])
	if !ok || slices.ContainsFunc(texts, func(t string) bool { return strings.HasPrefix(t, claudeTextBar) }) {
		return nil
	}
	return &Question{
		Text:    joinTexts(texts),
		Options: []Option{{Number: submit.number, Label: submit.label}, {Number: cancel.number, Label: cancel.label}},
	}
}

// claudeOptions reads numbered options, each followed by its description
// lines, ending with the free-text option, into q. Exactly one option carries
// the cursor, and it is not the free-text one: with the cursor there, the
// number a relay sends might be typed as the answer. So a question it accepts
// has at least one other option. It returns the number of that option.
func claudeOptions(q *Question, lines []screenLine, multi bool) (cursor int, ok bool) {
	descIndent := claudeDescIndent
	if multi {
		descIndent = claudeMultiDescIndent
	}
	freeText, cursors := false, 0
	for i := 0; i < len(lines); {
		o, isOption := claudeOption(lines[i].text, claudeOptionIndent)
		if freeText || !isOption || o.number != len(q.Options)+1 {
			return 0, false
		}
		label := o.label
		if multi {
			var boxed bool
			if label, boxed = strings.CutPrefix(label, claudeMultiBox); !boxed {
				return 0, false
			}
		}
		freeText = label == claudeFreeText
		if o.cursor {
			if freeText {
				return 0, false
			}
			cursor, cursors = o.number, cursors+1
		}
		var desc []string
		for i++; i < len(lines); i++ {
			d, isDesc := strings.CutPrefix(lines[i].text, descIndent)
			if !isDesc || d == "" || d[0] == ' ' {
				break
			}
			desc = append(desc, d)
		}
		if freeText && len(desc) > 0 {
			return 0, false
		}
		q.Options = append(q.Options, Option{Number: o.number, Label: label, Description: joinTexts(desc), Relayable: !freeText})
	}
	if multi && freeText {
		// The free-text option of a multi-select question keeps its box in
		// the label shown to the human, as the screen draws it.
		q.Options[len(q.Options)-1].Label = claudeMultiBox + claudeFreeText
	}
	return cursor, cursors == 1 && freeText
}

// boolCount is 1 for true and 0 for false.
func boolCount(b bool) int {
	if b {
		return 1
	}
	return 0
}

// claudePermissionBounds is where the parts of a permission prompt are: the
// rule that opens it, the first option line, and the line after the last.
type claudePermissionBounds struct {
	top, first, end int
}

// claudePermissionFrame finds the bounds of a permission prompt at the bottom
// of lines: numbered options (with the wrapped lines of long labels) above a
// blank line and the footer, the proceed line above them, and the rule above
// that.
func claudePermissionFrame(lines []screenLine) (claudePermissionBounds, bool) {
	end := len(lines) - claudePermissionTail
	if end < 1 || lines[end].text != "" {
		return claudePermissionBounds{}, false
	}
	first := end
	for first > 0 {
		text := lines[first-1].text
		if _, ok := claudeOption(text, claudePermissionIndent); !ok && !isPermissionWrap(text) {
			break
		}
		first--
	}
	if first == end || first == 0 || lines[first-1].text != claudeProceed {
		return claudePermissionBounds{}, false
	}
	top := lastRuleBefore(lines, first-1)
	if top < 0 {
		return claudePermissionBounds{}, false
	}
	return claudePermissionBounds{top: top, first: first, end: end}, true
}

// claudePermission reads a permission prompt: from a rule, a tool header and
// its details (blank lines among them), the proceed line, numbered options indented by one space
// (a long label wrapped onto lines indented to its column), a blank line,
// and the footer.
func claudePermission(lines []screenLine) *Question {
	f, ok := claudePermissionFrame(lines)
	if !ok {
		return nil
	}
	top, first, end := f.top, f.first, f.end
	q := &Question{Kind: QuestionPermission, Relay: RelayBlockPermission}
	var text []string
	for _, l := range lines[top+1 : first] {
		// A blank line separates a warning from the proceed line, as in
		// claude-permission-warning.ansi.
		t, ok := strings.CutPrefix(l.text, claudePermissionIndent)
		if !ok && !isRule(l.text, '╌') && l.text != "" {
			return nil
		}
		text = append(text, t)
	}
	q.Text = joinTexts(text)
	cursors := 0
	for _, l := range lines[first:end] {
		if isPermissionWrap(l.text) {
			// The rest of the previous option's label, as in
			// claude-permission-wrapped.ansi; the terminal broke it at a
			// blank.
			if len(q.Options) == 0 {
				return nil
			}
			last := &q.Options[len(q.Options)-1]
			last.Label += " " + strings.TrimPrefix(l.text, claudePermissionWrap)
			continue
		}
		o, _ := claudeOption(l.text, claudePermissionIndent)
		if o.number != len(q.Options)+1 {
			return nil
		}
		cursors += boolCount(o.cursor)
		q.Options = append(q.Options, Option{Number: o.number, Label: o.label})
	}
	if cursors != 1 {
		return nil
	}
	return q
}

// isPermissionWrap reports whether text continues a permission option's
// label: indented to the label's column, then a non-blank character.
func isPermissionWrap(text string) bool {
	rest, ok := strings.CutPrefix(text, claudePermissionWrap)
	return ok && rest != "" && rest[0] != ' '
}

// claudePrompt reads the input box at the bottom of a Claude Code screen: a
// rule, the input lines (the first starts with the prompt mark), a rule, and
// one or more status lines. Placeholder text is drawn dim, so the input is
// empty when every visible character on it is dim.
func claudePrompt(lines []screenLine) Screen {
	bottom := lastRuleBefore(lines, len(lines))
	if bottom < 0 || bottom == len(lines)-1 {
		return unmatched
	}
	for _, l := range lines[bottom+1:] {
		if !strings.HasPrefix(l.text, claudeStatusIndent) {
			return unmatched
		}
	}
	top := boxTopBefore(lines, bottom)
	if top < 0 || top+1 == bottom {
		return unmatched
	}
	input := lines[top+1 : bottom]
	if input[0].text != claudeEmptyPrompt && !strings.HasPrefix(input[0].text, claudePromptMark) {
		return unmatched
	}
	// Every input line starts with two columns: the prompt mark and its
	// space, or the continuation indent.
	lead := len([]rune(claudePromptMark))
	var left []string
	allDim := true
	for k, l := range input {
		if k > 0 && !strings.HasPrefix(l.text, claudeStatusIndent) {
			return unmatched
		}
		var b strings.Builder
		for _, c := range l.cells[min(len(l.cells), lead):] {
			b.WriteRune(c.r)
			if c.r != ' ' && !c.dim {
				allDim = false
			}
		}
		left = append(left, b.String())
	}
	// Only the terminal's ASCII padding is trimmed: any other blank, such as
	// a full-width space, is text the human typed.
	text := strings.Trim(joinTexts(left), " \n")
	// The input is empty when it holds nothing, or only the placeholder: the
	// sampled placeholder form, which has no line break, every visible
	// character dim.
	empty := text == "" || (allDim && claudePlaceholderText.MatchString(text))
	screen := Screen{Kind: ScreenPrompt, Input: InputLine{Empty: empty}}
	if !empty {
		screen.Input.Left = text
	}
	return screen
}
