package chief

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/terminal"
)

// This file holds the values the workflow component gives the display, and
// the pure builder of the screen's lines, which needs no terminal. The fixed
// words come from staff_text.go; every text from outside is sanitized here,
// and every line of an agent's text starts with a mark the tool wrote, so it
// cannot pass for a line of staff's own.

// StaffExit is the result of one chief staff call. The zero value is a
// failure of the tool.
type StaffExit int

const (
	// StaffExitFailure is a failure of the tool.
	StaffExitFailure StaffExit = iota
	// StaffExitEnded is a run that ended because the PR was merged or closed.
	StaffExitEnded
	// StaffExitReleased is a released workflow.
	StaffExitReleased
	// StaffExitRefused is a call refused without changing anything.
	StaffExitRefused
	// StaffExitStopped is a workflow stopped, by the tool or by the human.
	StaffExitStopped
)

// staffRecordFate is what was done with the staff-active record. The zero
// value is staffRecordLeft, the reading that tells the human to check it.
type staffRecordFate int

const (
	staffRecordLeft staffRecordFate = iota
	staffRecordNotCreated
	staffRecordReleased
)

// staffRow is the values of one line of the list. The display adds the time
// of the running round to the total of the finished rounds.
type staffRow struct {
	name, content string
	state         staffRowState
	rounds, limit int // a limit of 0 means no limit
	elapsed       time.Duration
	running       time.Time // start of the current round; zero when not running
	agent, model  string
	phase         staffPhase
}

// staffProgressState is the whole list.
type staffProgressState struct {
	pr      int
	started time.Time
	rows    []staffRow
}

// staffQuestion is the question to show. When relayable is false, no answer
// is accepted and only the reason it is not relayed and the pane are shown.
type staffQuestion struct {
	id        int // a new number each time a question is shown, from 1
	pane      PaneID
	agent     paneinput.AgentKind
	relayable bool
	blocked   relayBlockKind
	question  Question
	above     aboveText
	remaining int // number of other workers stopped on a question
	notice    staffNotice
}

// staffAnswer is the number of the question shown and the number of the
// option the human chose.
type staffAnswer struct {
	question int
	option   int
}

// staffStatus is what the screen shows of the PR while staff waits. A value
// that was not read is unknown, which the zero value of each field is; only
// the display gets it, never the workflow component.
type staffStatus struct {
	pr          PRState
	threads     int
	threadsRead bool
	ci          staffCIState
}

// staffStatusSink is the part of the display the status reads give values to.
type staffStatusSink interface {
	// showStatus replaces the status shown; nil removes it.
	showStatus(s *staffStatus)
}

// staffRefusal is why the tool refused without changing anything.
type staffRefusal struct {
	kind      staffRefusalKind
	failed    []StaffStartFailure // the start conditions that did not hold
	unchecked []int               // numbers of conditions not checked because of an earlier one
	paths     []string            // files that remain, for old records
	panes     []PaneID            // on release, panes not waiting for input
	detail    string              // error text of an external command; sanitized when shown
}

// staffEnding is how the run ended and what was done with the record.
type staffEnding struct {
	exit      StaffExit
	prState   PRState // the PR's state when the run ended because it did
	stop      StaffStopReason
	refusal   *staffRefusal
	remedy    staffRemedy
	detail    string // sanitized when shown
	record    staffRecordFate
	remaining []PaneID // panes with work remaining
}

// staffFrontend is the display as the workflow component sees it. Every
// method except finish returns without waiting.
type staffFrontend interface {
	progress(p staffProgressState)
	// ask replaces the question shown. It keeps the input typed so far only
	// when the number, the pane, the question, its options, and the notice
	// are unchanged. A question shown again after an answer has a new
	// number: an answer settles the question it was typed for, and no more
	// input is taken for it.
	ask(q staffQuestion)
	// withdraw removes the question and discards the input typed so far.
	withdraw()
	// answers returns the answers the human settled with Enter.
	answers() <-chan staffAnswer
	// finish restores the terminal and writes the last list and the result.
	finish(end staffEnding)
}

// initialStaffRows returns the rows before anything ran: the check before the
// start, the workflow's steps in the order of its display list (each with its
// /fixpr-like cap as the limit), and the check at the end.
func initialStaffRows(w StaffWorkflow) []staffRow {
	rows := []staffRow{{name: staffBeforeCheckName, content: staffBeforeCheckContent}}
	for _, d := range w.display {
		rows = append(rows, staffRow{name: d.name, content: d.content, limit: stepLimit(w, d.step)})
	}
	return append(rows, staffRow{name: staffAfterCheckName, content: staffAfterCheckContent})
}

// stepLimit returns the cap on the assignments of step in one run, 0 for none.
func stepLimit(w StaffWorkflow, step WorkflowStep) int {
	for _, t := range w.table {
		if t.next == step && t.capLimit > 0 {
			return t.capLimit
		}
	}
	return 0
}

// The smallest window of the list: its header, one row, and the line that
// says rows were left out. minCutWidth is the narrowest text an untrusted
// line is wrapped to.
const (
	minListWindow  = 3
	listExtraLines = 2
	minWrapWidth   = 2
)

// firstRepeatRound is the round from which a step with no cap shows its
// round.
const firstRepeatRound = 2

// The units of the clock.
const (
	secondsPerMinute = 60
	minutesPerHour   = 60
	secondsPerHour   = secondsPerMinute * minutesPerHour
)

// aboveMinLines is the room kept for the text above an answerable question:
// at least one line saying what is not shown.
const aboveMinLines = 1

// The sizes used when the terminal's size cannot be read, and the narrowest
// width a question can be answered at.
const (
	fallbackColumns   = 80
	fallbackRows      = 24
	minQuestionColumn = 20
	maxShownEntry     = 16
)

// staffFrame is one screen: its lines, whether an answer may be accepted on
// it, and the option whose label it shows as chosen (0 for none).
type staffFrame struct {
	lines      []string
	answerable bool
	chosen     int
}

// staffScreenState is what the screen is built from.
type staffScreenState struct {
	progress staffProgressState
	question *staffQuestion
	status   *staffStatus
	entry    []byte // the input typed so far
	sending  bool   // an answer to the question shown was accepted
}

// buildStaffFrame builds the lines of the screen for a terminal of size. A
// size that was not read, or is not positive, draws an 80 by 24 screen that
// accepts no answer. The question and its input come first, the list next, then
// the status of the PR, and the text above the question takes what is left, its
// lines nearest the question first. The status is left out when it does not
// fit, or when it would leave no line of the text above. A question that cannot
// be shown whole accepts no answer.
func buildStaffFrame(s staffScreenState, size terminal.Size, sizeRead bool, now time.Time) staffFrame {
	readable := sizeRead && size.Columns > 0 && size.Rows > 0
	if !readable {
		size = terminal.Size{Columns: fallbackColumns, Rows: fallbackRows}
	}
	cols, rows := size.Columns, size.Rows
	list, active := listLines(s.progress, cols, now)

	var q questionLines
	if s.question != nil {
		q = buildQuestion(s, cols, readable)
		// One more line is for the text above, or what was left out of it.
		if q.answerable && (len(q.lines)+aboveMinLines > rows || cols < minQuestionColumn) {
			q = tooSmallQuestion(s.question, cols)
		}
	}

	rest := max(rows-len(q.lines), 0)
	reserved := 0
	if s.question != nil && q.answerable {
		reserved = aboveMinLines
	}
	list = fitList(list, active, rest-reserved, cols)
	rest = max(rest-len(list), 0)
	status := statusLines(s.status, cols)
	if len(status) > rest-reserved {
		status = nil
	}
	var above []string
	if s.question != nil && q.answerable {
		var shown bool
		above, shown = aboveLines(s.question.above, cols, rest-len(status))
		if !shown && len(status) > 0 {
			status = nil
			above, _ = aboveLines(s.question.above, cols, rest)
		}
	}
	out := slices.Concat(list, status, above, q.lines)
	if len(out) > rows {
		out = out[len(out)-rows:]
	}
	return staffFrame{lines: out, answerable: q.answerable && !s.sending, chosen: q.chosen}
}

// statusLines builds the lines of the PR's status, none when there is no
// status to show.
func statusLines(s *staffStatus, cols int) []string {
	if s == nil {
		return nil
	}
	threads := staffTextUnknown
	if s.threadsRead {
		threads = strconv.Itoa(s.threads)
	}
	return wrapText(joinParts([]string{
		staffTextStatusPR + staffPRStateText(s.pr),
		staffTextStatusThreads + threads,
		staffTextStatusCI + staffCIStateText(s.ci),
	}), cols)
}

// listLines builds the header and the rows of the list, and reports the index
// of the line of the running or waiting row, or 0.
func listLines(p staffProgressState, cols int, now time.Time) (lines []string, active int) {
	header := fmt.Sprintf(staffTextHeader, p.pr)
	if !p.started.IsZero() {
		header += "  " + staffTextElapsed + clock(now.Sub(p.started))
	}
	lines = []string{cutText(header, cols)}
	nameWidth := 0
	for _, r := range p.rows {
		nameWidth = max(nameWidth, unitWidth(r.name))
	}
	for i, r := range p.rows {
		current := r.state == staffRowRunning || r.state == staffRowWaitingHuman
		if current {
			active = len(lines)
		}
		lines = append(lines, rowLine(i+1, r, current, nameWidth, cols, now))
		if current {
			if d := rowDetail(r); d != "" {
				lines = append(lines, cutText("      "+d, cols))
			}
		}
	}
	return lines, active
}

// rowLine builds one row. When it does not fit, it drops the content, then the
// destination, the elapsed time, the round, and last the name; the state's
// mark and word are never dropped.
func rowLine(number int, r staffRow, current bool, nameWidth, cols int, now time.Time) string {
	st := staffRowStateText(r.state)
	head := "  " + st.symbol + " " + padText(st.word, stateWordWidth()) + "  "
	name := fmt.Sprintf("%d. ", number) + padText(r.name, nameWidth)
	var dest, round, elapsed string
	if !current && r.agent != "" {
		dest = fmt.Sprintf(staffTextAgentModel, oneLine(r.agent), oneLine(r.model))
	}
	switch {
	case r.limit > 0 && r.rounds > 0:
		round = fmt.Sprintf(staffTextRoundsLimit, r.rounds, r.limit)
	case r.rounds >= firstRepeatRound:
		round = fmt.Sprintf(staffTextRounds, r.rounds)
	}
	if r.state != staffRowPending && r.state != staffRowSkipped {
		total := r.elapsed
		if !r.running.IsZero() {
			total += now.Sub(r.running)
		}
		elapsed = clock(total)
	}
	parts := []string{name, r.content, dest, round, elapsed}
	// The indexes of parts in the order they are dropped.
	for _, drop := range []int{1, 2, 4, 3, 0} {
		if screenWidth(head+joinParts(parts)) <= cols {
			break
		}
		parts[drop] = ""
	}
	return cutText(strings.TrimRight(head+joinParts(parts), " "), cols)
}

// joinParts joins the parts that are not empty with two spaces.
func joinParts(parts []string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, "  ")
}

// rowDetail is the line below the running row: its destination and what it
// waits for.
func rowDetail(r staffRow) string {
	var parts []string
	if r.agent != "" {
		parts = append(parts, fmt.Sprintf(staffTextDestination, oneLine(r.agent), oneLine(r.model)))
	}
	if t := staffPhaseText(r.phase); t != "" {
		parts = append(parts, staffTextPhase+t)
	}
	return joinParts(parts)
}

// stateWordWidth is the width of the widest state word.
func stateWordWidth() int {
	w := 0
	for s := range staffRowStateCount {
		w = max(w, unitWidth(staffRowStateText(s).word))
	}
	return w
}

// fitList keeps at most limit lines of the list: the header and a window that
// holds the active line, with a line saying how many were left out.
func fitList(list []string, active, limit, cols int) []string {
	switch {
	case len(list) <= limit:
		return list
	case limit <= 0:
		return nil
	case limit < minListWindow:
		return list[:1]
	}
	window := limit - listExtraLines // the header and the note
	start := min(max(active, 1), len(list)-window)
	start = max(start, 1)
	out := append([]string{list[0]}, list[start:start+window]...)
	return append(out, cutText(fmt.Sprintf(staffTextSkippedRows, len(list)-1-window), cols))
}

// questionLines is the block of a question.
type questionLines struct {
	lines      []string
	answerable bool
	chosen     int
}

// questionHeadLines builds the lines every question block starts with: whose
// question it is, how many others wait, and why it is shown again.
func questionHeadLines(q *staffQuestion, cols int) []string {
	lines := []string{""}
	lines = append(lines, wrapText(fmt.Sprintf(staffTextQuestionFrom, q.pane.String(), staffAgentText(q.agent)), cols)...)
	if q.remaining > 0 {
		lines = append(lines, wrapText(fmt.Sprintf(staffTextRemaining, q.remaining), cols)...)
	}
	if t := staffNoticeText(q.notice); t != "" {
		lines = append(lines, wrapText(t, cols)...)
	}
	return lines
}

// buildQuestion builds the block of s.question.
func buildQuestion(s staffScreenState, cols int, sizeRead bool) questionLines {
	q := s.question
	pane := q.pane.String()
	lines := questionHeadLines(q, cols)
	if !q.relayable {
		lines = append(lines, wrapText(fmt.Sprintf(staffTextAnswerThere, pane, relayBlockText(q.blocked)), cols)...)
		return questionLines{lines: lines}
	}
	if !sizeRead {
		lines = append(lines, wrapText(fmt.Sprintf(staffTextSizeUnreadable, pane), cols)...)
		return questionLines{lines: lines}
	}
	lines = append(lines, markedLines(staffTextMarkQuestion, "", q.question.Text, cols)...)
	for _, o := range q.question.Options {
		label := fmt.Sprintf("%d. ", o.Number)
		lines = append(lines, markedLines(staffTextMarkQuestion, label, o.Label, cols)...)
		if o.Description != "" {
			lines = append(lines, markedLines(staffTextMarkQuestion, strings.Repeat(" ", len(label)), o.Description, cols)...)
		}
		if !o.Relayable {
			lines = append(lines, wrapText(staffTextNotRelayable, cols)...)
		}
	}
	lines = append(lines, wrapText(staffTextNumberRule, cols)...)
	lines = append(lines, wrapText(fmt.Sprintf(staffTextFreeAnswer, pane), cols)...)
	out := questionLines{answerable: true}
	if s.sending {
		lines = append(lines, wrapText(staffTextSending, cols)...)
		out.lines = lines
		return out
	}
	entry := Sanitize(string(s.entry))
	// The entry is wrapped so it is seen on a narrow screen, with room for the
	// longest one shown.
	prompt := wrapText(staffTextPrompt+CapHead(entry, maxShownEntry).Text, cols)
	promptRoom := len(wrapText(staffTextPrompt+strings.Repeat("0", maxShownEntry), cols))
	lines = append(lines, prompt...)
	for range promptRoom - len(prompt) {
		lines = append(lines, "")
	}
	// The room for the chosen label or the refusal is kept whether or not one
	// is shown, so typing never makes a question that fit stop fitting.
	notOption := wrapText(staffTextNotOption, cols)
	room := len(notOption)
	option := entryOption(s.entry, q)
	var chosen []string
	for _, o := range q.question.Options {
		if !o.Relayable {
			continue
		}
		label := markedLines(staffTextMarkQuestion, fmt.Sprintf(staffTextChosenLead, o.Number), o.Label, cols)
		label = append(label, wrapText(staffTextSendHint, cols)...)
		room = max(room, len(label))
		if o.Number == option {
			chosen, out.chosen = label, o.Number
		}
	}
	if len(chosen) == 0 && len(s.entry) > 0 {
		chosen = notOption
	}
	lines = append(lines, chosen...)
	for range room - len(chosen) {
		lines = append(lines, "")
	}
	out.lines = lines
	return out
}

// tooSmallQuestion is the block shown instead of a question that does not fit:
// no option is shown, so the human cannot choose one that was left out.
func tooSmallQuestion(q *staffQuestion, cols int) questionLines {
	pane := q.pane.String()
	lines := questionHeadLines(q, cols)
	lines = append(lines, wrapText(fmt.Sprintf(staffTextTooSmall, pane), cols)...)
	return questionLines{lines: lines}
}

// aboveLines builds the block of the text above a question in at most limit
// lines: a heading, then as many lines as fit, the ones nearest the question,
// each with the tool's mark, and a line saying how many were left out. shown
// reports that lines hold some of the text, or the message that there is none
// to hold.
func aboveLines(a aboveText, cols, limit int) (lines []string, shown bool) {
	if limit <= 0 {
		return nil, false
	}
	state, texts := a.displayRows()
	switch state {
	case aboveEmpty:
		return wholeOrCut(staffTextAboveEmpty, cols, limit), true
	case abovePresent:
	default:
		return wholeOrCut(staffTextAboveMissing, cols, limit), true
	}
	var marked []string
	for _, t := range texts {
		marked = append(marked, markedLines(staffTextMarkAbove, "", t, cols)...)
	}
	heading := wrapText(staffTextAboveHeading, cols)
	if len(heading)+len(marked) <= limit {
		return append(heading, marked...), true
	}
	keep := limit - len(heading) - 1
	if keep <= 0 {
		return []string{cutText(fmt.Sprintf(staffTextAboveOmitted, len(marked)), cols)}, false
	}
	note := cutText(fmt.Sprintf(staffTextAboveOmitted, len(marked)-keep), cols)
	return slices.Concat(heading, []string{note}, marked[len(marked)-keep:]), true
}

// wholeOrCut wraps a fixed text, or cuts it to one line when it does not fit
// limit lines.
func wholeOrCut(text string, cols, limit int) []string {
	if wrapped := wrapText(text, cols); len(wrapped) <= limit {
		return wrapped
	}
	return []string{cutText(text, cols)}
}

// oneLine sanitizes a value from outside and makes it one line, so it cannot
// start a line that looks like staff's own.
func oneLine(text string) string {
	var b strings.Builder
	for u := range sanitizeUnits(text) {
		if u.kind == unitNewline || u.kind == unitTab {
			b.WriteString(" ")
			continue
		}
		b.WriteString(u.text)
	}
	return b.String()
}

// markedLines wraps untrusted text into lines that each start with mark; the
// first line also starts with lead, and the others with spaces of its width.
func markedLines(mark, lead, text string, cols int) []string {
	indent := strings.Repeat(" ", screenWidth(lead))
	wrapped := wrapText(text, max(cols-screenWidth(mark)-screenWidth(lead), minWrapWidth))
	out := make([]string, len(wrapped))
	for i, w := range wrapped {
		prefix := indent
		if i == 0 {
			prefix = lead
		}
		out[i] = cutText(mark+prefix+w, cols)
	}
	return out
}

// screenWidth returns the columns staff's screen allows for text when it
// wraps, cuts, and leaves parts out: an ASCII byte is 1 and every other
// character 2.
//
// Contract: no terminal setting for East Asian ambiguous characters makes a
// line take more columns than this, so a question counted as shown whole is
// not pushed off the screen by lines the terminal folds. Columns are aligned
// with unitWidth, not with this.
func screenWidth(text string) int {
	width := 0
	for _, r := range text {
		if r < utf8.RuneSelf {
			width++
		} else {
			width += 2
		}
	}
	return width
}

// wrapText sanitizes text and breaks it into lines of at most cols columns,
// between display units; a newline breaks a line and a tab is a space. It
// returns at least one line.
func wrapText(text string, cols int) []string {
	var out []string
	var b strings.Builder
	width := 0
	flush := func() {
		out = append(out, b.String())
		b.Reset()
		width = 0
	}
	for u := range sanitizeUnits(text) {
		s := u.text
		switch u.kind {
		case unitNewline:
			flush()
			continue
		case unitTab:
			s = " "
		}
		w := screenWidth(s)
		if width+w > cols && width > 0 {
			flush()
		}
		b.WriteString(s)
		width += w
	}
	if width > 0 || len(out) == 0 {
		flush()
	}
	return out
}

// cutText cuts text that is already sanitized to cols columns, with an
// ellipsis when something was dropped.
func cutText(text string, cols int) string {
	if screenWidth(text) <= cols {
		return text
	}
	room := cols - screenWidth(staffTextEllipsis)
	width, end := 0, 0
	for i, r := range text {
		w := screenWidth(string(r))
		if width+w > room {
			break
		}
		width += w
		end = i + utf8.RuneLen(r)
	}
	if room < 0 {
		return ""
	}
	return text[:end] + staffTextEllipsis
}

// padText pads text with spaces to width columns.
func padText(text string, width int) string {
	return text + strings.Repeat(" ", max(width-unitWidth(text), 0))
}

// clock shows a duration as m:ss, or h:mm:ss from an hour.
func clock(d time.Duration) string {
	s := int(max(d, 0) / time.Second)
	m := s / secondsPerMinute
	if s >= secondsPerHour {
		return fmt.Sprintf("%d:%02d:%02d", s/secondsPerHour, m%minutesPerHour, s%secondsPerMinute)
	}
	return fmt.Sprintf("%d:%02d", m, s%secondsPerMinute)
}

// endingLines builds the lines written after the screen closes: the last list,
// the result, the reason and what to do, and what was done with the record.
func endingLines(end staffEnding, p staffProgressState, cols int, now time.Time) []string {
	var out []string
	if len(p.rows) > 0 {
		out, _ = listLines(p, cols, now)
		out = append(out, "")
	}
	switch end.exit {
	case StaffExitEnded:
		out = append(out, fmt.Sprintf(staffEndedText(end.prState), p.pr))
	case StaffExitReleased:
		out = append(out, staffTextEndReleased)
	case StaffExitRefused:
		out = append(out, staffTextEndRefused)
		return append(out, refusalLines(end.refusal, cols)...)
	case StaffExitStopped:
		out = append(out, staffTextEndStopped,
			staffTextStopReason+staffStopText(end.stop).reason,
			staffTextStopRemedy+staffRemedyText(end.stop, end.remedy, p.pr))
	default:
		out = append(out, staffTextEndFailure)
	}
	if end.detail != "" {
		out = append(out, markedLines(staffTextMarkAbove, staffTextDetail, end.detail, cols)...)
	}
	if len(end.remaining) > 0 {
		out = append(out, staffTextWorkPanes+paneList(end.remaining))
	}
	switch end.record {
	case staffRecordNotCreated:
		// A release with no staff-active record has nothing to say about it.
		if end.exit == StaffExitReleased {
			break
		}
		out = append(out, staffTextRecordNone)
	case staffRecordReleased:
		out = append(out, staffTextRecordDone)
	default:
		out = append(out, staffTextRecordKept)
	}
	return out
}

// refusalLines builds the reason of a refusal; a nil one says nothing was
// read.
func refusalLines(r *staffRefusal, cols int) []string {
	if r == nil {
		return []string{staffRefusalText(staffRefusalUnverified)}
	}
	out := []string{staffRefusalText(r.kind)}
	for _, f := range r.failed {
		out = append(out, fmt.Sprintf(staffTextCondition, f.Condition, staffConditionText(f.Condition), oneLine(f.Reason)))
	}
	if len(r.unchecked) > 0 {
		var names []string
		for _, n := range r.unchecked {
			names = append(names, fmt.Sprintf(staffTextUncheckedItem, n, staffConditionText(n)))
		}
		out = append(out, staffTextUnchecked+strings.Join(names, staffTextSeparator))
	}
	for _, path := range r.paths {
		// One line, so a long path can be copied whole.
		out = append(out, staffTextFile+oneLine(path))
	}
	if len(r.panes) > 0 {
		out = append(out, staffTextBusyPane+paneList(r.panes))
	}
	if r.detail != "" {
		out = append(out, markedLines(staffTextMarkAbove, staffTextDetail, r.detail, cols)...)
	}
	return out
}

// paneList joins pane IDs.
func paneList(panes []PaneID) string {
	ids := make([]string, len(panes))
	for i, p := range panes {
		ids[i] = Sanitize(p.String())
	}
	return strings.Join(ids, ", ")
}
