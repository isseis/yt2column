package chief

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/isseis/yt2column/internal/terminal"
)

// This file holds the display's loop: it redraws the screen on the alternate
// screen, and reads the keys of the human's answer. One goroutine runs the
// loop and owns the input; the workflow component only hands it values.

// staffTerminal is the part of *terminal.Terminal the display uses.
type staffTerminal interface {
	EnterKeyMode() error
	ReadKeys(p []byte) (int, error)
	Restore() error
	ReadSize() (terminal.Size, error)
	ForegroundGroup() (int, error)
}

var (
	_ staffTerminal   = (*terminal.Terminal)(nil)
	_ staffFrontend   = (*staffView)(nil)
	_ staffStatusSink = (*staffView)(nil)
	_ staffDisplay    = (*staffView)(nil)
)

// The control sequences of the alternate screen.
const (
	enterAltScreen = "\x1b[?1049h\x1b[?25l"
	leaveAltScreen = "\x1b[?25h\x1b[?1049l"
	cursorHome     = "\x1b[H"
	clearLine      = "\x1b[2K"
	clearBelow     = "\x1b[J"
)

// The redraw interval, and how long a loop whose read came back at once
// waits: a gone terminal and a background read return without waiting.
const (
	staffRedrawEvery = time.Second
	staffQuickRead   = 10 * time.Millisecond
	staffReadPause   = 50 * time.Millisecond
	staffKeyBuffer   = 256
	maxEntry         = 64
	// staffReplaceHold is how long keys are dropped after a question is
	// shown in place of another: a key pressed for the one before cannot be
	// told from one pressed for this one until the human has seen it.
	staffReplaceHold = time.Second
)

// The control bytes the key reading tells apart: ESC, the first printable
// byte, and the parameter bytes of a control sequence, which end below
// sequenceParamsEnd.
const (
	keyEscape         = 0x1b
	firstPrintable    = 0x20
	sequenceParamsEnd = 0x3f
	keyDelete         = 0x7f
)

// escapeState is where the reading of a control sequence stands.
type escapeState int

const (
	escapeNone  escapeState = iota
	escapeAfter             // after ESC
	escapeCSI               // after ESC [
	escapeSS3               // after ESC O
)

// staffView is the display of one run.
type staffView struct {
	term  staffTerminal
	group int // this process's process group
	out   io.Writer
	now   func() time.Time
	sleep func(time.Duration)

	mu       sync.Mutex
	current  staffProgressState
	question *staffQuestion
	status   *staffStatus
	// generation changes whenever the question to answer changes.
	generation int
	// reopen makes the loop enter the alternate screen and draw it anew.
	reopen bool

	answerCh chan staffAnswer
	pauses   chan *staffPause // holds a pause the loop has not seen
	paused   *staffPause      // the pause in effect; belongs to the supervisor
	stop     chan struct{}
	done     chan struct{}
	opened   bool
	finish1  sync.Once

	// The rest belongs to the loop, and to finish once the loop ended.
	altScreen   bool // the alternate screen was entered and not left
	entry       []byte
	entryGen    int // the generation of the question the entry answers
	sending     bool
	escape      escapeState
	discardAll  bool      // drop every key until the queue was seen empty
	dropEnter   bool      // drop Enter until the queue was seen empty
	answerable  bool      // what the screen last written accepted
	shownChosen int       // the option label last written
	shownGen    int       // the generation of the last question written
	holdUntil   time.Time // keys are dropped before this
	lastFrame   string
	lastWrite   time.Time
}

// staffPause asks the loop to stand by: it closes parked once it does, and
// goes on when resume is closed.
type staffPause struct {
	leave          bool // return to the original screen first
	parked, resume chan struct{}
}

// newStaffView returns a display on term that writes to out. It does not
// start the loop; start does.
func newStaffView(term staffTerminal, out io.Writer, now func() time.Time, sleep func(time.Duration)) *staffView {
	return &staffView{
		term:     term,
		group:    syscall.Getpgrp(),
		out:      out,
		now:      now,
		sleep:    sleep,
		answerCh: make(chan staffAnswer, 1),
		pauses:   make(chan *staffPause, 1),
		stop:     make(chan struct{}),
	}
}

// open reads keys one at a time and makes the loop's first step switch to the
// alternate screen. It writes nothing itself: a write may block, and the
// caller also handles the signals.
func (v *staffView) open() error {
	if err := v.term.EnterKeyMode(); err != nil {
		// The settings may have changed before the error.
		_ = v.term.Restore()
		return err
	}
	v.opened, v.reopen = true, true
	return nil
}

// start opens the screen and runs the loop with spawn.
func (v *staffView) start(spawn func(func())) error {
	if err := v.open(); err != nil {
		return err
	}
	v.done = make(chan struct{})
	spawn(func() {
		defer close(v.done)
		for {
			select {
			case <-v.stop:
				return
			case p := <-v.pauses:
				v.park(p)
			default:
				v.step()
			}
		}
	})
	return nil
}

// park stands by until the pause ends or the view finishes.
func (v *staffView) park(p *staffPause) {
	if p.leave && v.altScreen {
		_, _ = io.WriteString(v.out, leaveAltScreen)
		v.altScreen = false
	}
	close(p.parked)
	select {
	case <-p.resume:
	case <-v.stop:
	}
}

// pause makes the loop stand by, after leaving the alternate screen when leave
// is true, and waits for it at most limit: a loop stuck in a write stands by
// only once the write is over. A loop that ended, as one that panicked does,
// is not waited for. Pausing a paused view only leaves the alternate
// screen, when the earlier pause did not. pause and resume are called from one
// goroutine.
func (v *staffView) pause(leave bool, limit time.Duration) {
	if v.paused != nil && (v.paused.leave || !leave) {
		return
	}
	earlier := v.paused
	v.dropUnseenPause()
	p := &staffPause{leave: leave, parked: make(chan struct{}), resume: make(chan struct{})}
	v.paused = p
	v.pauses <- p
	// Only now, so the loop finds the new pause when it leaves the earlier one.
	if earlier != nil {
		close(earlier.resume)
	}
	select {
	case <-p.parked:
	case <-v.done:
	case <-time.After(limit):
	}
}

// endPause lets the loop go on, whether it saw the pause or not.
func (v *staffView) endPause() {
	if v.paused == nil {
		return
	}
	v.dropUnseenPause()
	close(v.paused.resume)
	v.paused = nil
}

func (v *staffView) dropUnseenPause() {
	select {
	case <-v.pauses:
	default:
	}
}

// resume draws the screen anew once the terminal was set up again, and ends a
// pause. The question shown before is withdrawn, with the input typed for it
// and an answer nobody took.
func (v *staffView) resume() {
	v.withdraw()
	select {
	case <-v.answerCh:
	default:
	}
	v.mu.Lock()
	v.reopen = true
	v.mu.Unlock()
	v.endPause()
}

func (v *staffView) progress(p staffProgressState) {
	p.rows = slices.Clone(p.rows)
	v.mu.Lock()
	defer v.mu.Unlock()
	v.current = p
}

func (v *staffView) showStatus(s *staffStatus) {
	if s != nil {
		copied := *s
		s = &copied
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.status = s
}

func (v *staffView) ask(q staffQuestion) {
	q.question.Options = slices.Clone(q.question.Options)
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.question == nil || !sameStaffQuestion(*v.question, q) {
		v.generation++
	}
	v.question = &q
}

func (v *staffView) withdraw() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.generation++
	v.question = nil
}

func (v *staffView) answers() <-chan staffAnswer { return v.answerCh }

// finish stops the loop, leaves the alternate screen, restores the terminal,
// and writes the last list and the result as ordinary output. Write errors are
// ignored: a terminal that is gone gets nothing.
func (v *staffView) finish(end staffEnding) {
	v.finish1.Do(func() { v.close(end) })
}

func (v *staffView) close(end staffEnding) {
	close(v.stop)
	if v.done != nil {
		<-v.done
	}
	size, err := v.term.ReadSize()
	if err != nil || size.Columns <= 0 {
		size.Columns = fallbackColumns
	}
	if v.altScreen {
		_, _ = io.WriteString(v.out, leaveAltScreen)
	}
	// A view that never changed the terminal has nothing to restore.
	if v.opened {
		_ = v.term.Restore()
	}
	v.mu.Lock()
	p := v.current
	v.mu.Unlock()
	_, _ = io.WriteString(v.out, strings.Join(endingLines(end, p, size.Columns, v.now()), "\n")+"\n")
}

// step draws the screen when it changed or a second passed, then handles the
// keys that have arrived. Contract: an answer is accepted only for the
// question and the option label the last written screen showed, by an Enter
// that arrived after that screen was written and the input queue was seen
// empty; keys typed before a new question was written are dropped. While
// another process group has the terminal nothing is written or read: a process
// resumed in the background gets here before its supervisor pauses it.
func (v *staffView) step() {
	if group, err := v.term.ForegroundGroup(); err == nil && group != v.group {
		v.sleep(staffReadPause)
		return
	}
	now := v.now()
	size, sizeErr := v.term.ReadSize()
	v.mu.Lock()
	state := staffScreenState{progress: v.current, status: v.status}
	generation := v.generation
	if v.question != nil {
		q := *v.question
		state.question = &q
	}
	reopen := v.reopen
	v.reopen = false
	v.mu.Unlock()

	if reopen {
		v.altScreen = true
		v.lastFrame = ""
		_, _ = io.WriteString(v.out, enterAltScreen)
	}

	if generation != v.entryGen {
		v.entryGen, v.entry, v.sending = generation, nil, false
		v.escape = escapeNone
		v.discardAll = true
	}
	state.entry, state.sending = v.entry, v.sending
	frame := buildStaffFrame(state, size, sizeErr == nil, now)
	if v.draw(frame, now) && state.question != nil && generation != v.shownGen {
		if v.shownGen != 0 {
			v.holdUntil = v.now().Add(staffReplaceHold)
		}
		v.shownGen = generation
	}

	if !frame.answerable {
		v.entry = nil
	}
	buf := make([]byte, staffKeyBuffer)
	n, err := v.term.ReadKeys(buf)
	if err != nil || n == 0 {
		if err == nil {
			v.discardAll, v.dropEnter = false, false
			// A lone ESC is not the start of a sequence.
			v.escape = escapeNone
		}
		if v.now().Sub(now) < staffQuickRead {
			v.sleep(staffReadPause)
		}
		return
	}
	v.keys(buf[:n])
}

// draw writes frame when it differs from the screen shown or the redraw
// interval passed, notes what the human can now see, and reports whether the
// screen shows frame. The rest of the screen is cleared before the last line
// is written: clearing after it would erase the last character of a line that
// fills the width.
func (v *staffView) draw(frame staffFrame, now time.Time) bool {
	var b bytes.Buffer
	b.WriteString(cursorHome)
	for i, line := range frame.lines {
		if i > 0 {
			b.WriteString("\r\n")
		}
		b.WriteString(clearLine)
		if i == len(frame.lines)-1 {
			b.WriteString(clearBelow)
		}
		b.WriteString(line)
	}
	if len(frame.lines) == 0 {
		b.WriteString(clearBelow)
	}
	text := b.String()
	if text == v.lastFrame && now.Sub(v.lastWrite) < staffRedrawEvery {
		return true
	}
	if _, err := io.WriteString(v.out, text); err != nil {
		// Nothing was shown, so nothing is accepted.
		v.answerable, v.shownChosen = false, 0
		v.lastFrame = ""
		return false
	}
	v.lastFrame, v.lastWrite = text, now
	if frame.answerable && !v.answerable {
		v.discardAll = true
	}
	if frame.chosen != v.shownChosen {
		v.dropEnter = true
	}
	v.answerable, v.shownChosen = frame.answerable, frame.chosen
	return true
}

// keys handles the bytes of one read. Keys that arrive while no answer is
// accepted, or for a question that is no longer the one shown, are dropped.
func (v *staffView) keys(chunk []byte) {
	v.mu.Lock()
	var q *staffQuestion
	if v.question != nil && v.generation == v.entryGen {
		copied := *v.question
		q = &copied
	}
	v.mu.Unlock()
	if v.discardAll || !v.answerable || v.sending || q == nil || v.now().Before(v.holdUntil) {
		return
	}
	for _, c := range chunk {
		if v.sending {
			return
		}
		v.key(c, q)
	}
}

// key handles one byte: digits and other characters are typed, Backspace
// removes the last one, Enter settles, and every control character and
// control sequence is dropped.
func (v *staffView) key(c byte, q *staffQuestion) {
	switch v.escape {
	case escapeAfter:
		switch c {
		case '[':
			v.escape = escapeCSI
		case 'O':
			v.escape = escapeSS3
		case keyEscape:
		default:
			v.escape = escapeNone
		}
		return
	case escapeCSI:
		// Parameter bytes continue the sequence; a final byte or anything
		// else ends it.
		if c < firstPrintable || c > sequenceParamsEnd {
			v.escape = escapeNone
		}
		return
	case escapeSS3:
		v.escape = escapeNone
		return
	}
	switch {
	case c == keyEscape:
		v.escape = escapeAfter
	case c == '\r' || c == '\n':
		v.enter(q)
	case c == keyDelete || c == '\b':
		if len(v.entry) > 0 {
			_, size := utf8.DecodeLastRune(v.entry)
			v.entry = v.entry[:len(v.entry)-size]
		}
	case c < firstPrintable:
	default:
		if len(v.entry) < maxEntry {
			v.entry = append(slices.Clone(v.entry), c)
		}
	}
}

// enter settles the answer when the entry is the one option whose label is on
// the screen; an entry that is no option is cleared, so the human types again.
func (v *staffView) enter(q *staffQuestion) {
	if v.dropEnter {
		return
	}
	option := entryOption(v.entry, q)
	if option == 0 {
		if len(v.entry) > 0 {
			v.entry = nil
		}
		return
	}
	if option != v.shownChosen {
		return
	}
	// An answer the workflow component has not taken is of an earlier
	// question and is replaced.
	select {
	case <-v.answerCh:
	default:
	}
	v.answerCh <- staffAnswer{question: q.id, option: option}
	v.sending = true
	v.entry = nil
}

// entryOption returns the option the entry names: exactly the number of an
// option that may be relayed, else 0.
func entryOption(entry []byte, q *staffQuestion) int {
	for _, o := range q.question.Options {
		if o.Relayable && len(entry) == 1 && int(entry[0]-'0') == o.Number {
			return o.Number
		}
	}
	return 0
}

// sameStaffQuestion reports whether b asks for the answer a asked for, so
// input typed for a may stay.
func sameStaffQuestion(a, b staffQuestion) bool {
	return a.id == b.id && a.pane == b.pane && a.agent == b.agent && a.relayable == b.relayable &&
		a.notice == b.notice && a.question.Text == b.question.Text &&
		slices.Equal(a.question.Options, b.question.Options)
}
