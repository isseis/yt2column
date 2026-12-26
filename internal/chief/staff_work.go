package chief

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

// This file remembers, per pane, the work staff started by relaying an answer.
// An assignment's own work is known from its record, which has a start and no
// end; an answer leaves no such record, so the process keeps it here.

// staffWorkState is what is known of the work an answer started in a pane. The
// zero value is staffWorkUnknown, which is never released, so a state no code
// set keeps the records. A pane with no work has no state at all.
type staffWorkState int

const (
	// staffWorkUnknown is work whose end cannot be told: whether the input
	// arrived is unknown, or the send was cut short.
	staffWorkUnknown staffWorkState = iota
	// staffWorkStarted is work whose end can be read from the worker.
	staffWorkStarted
)

// paneWork is the work in one pane.
type paneWork struct {
	state staffWorkState
	// sent is when the answer's key was sent; zero while it is being sent.
	sent time.Time
}

// staffWork is the work staff started, by pane. Only the workflow component
// uses it, from one goroutine.
type staffWork struct {
	panes map[PaneID]paneWork
	// undo is what the pane of the key being sent held before it.
	undo map[PaneID]paneWork
}

func newStaffWork() *staffWork {
	return &staffWork{panes: map[PaneID]paneWork{}, undo: map[PaneID]paneWork{}}
}

// sending notes that a relayed answer's key is about to be sent to pane. Call
// it before the key, so work is never started unnoticed. Unknown work stays.
func (w *staffWork) sending(pane PaneID) {
	before, had := w.panes[pane]
	delete(w.undo, pane)
	if had {
		w.undo[pane] = before
		if before.state == staffWorkUnknown {
			return
		}
	}
	w.panes[pane] = paneWork{state: staffWorkStarted}
}

// sent notes that the key arrived, at the time at.
func (w *staffWork) sent(pane PaneID, at time.Time) {
	if p, ok := w.panes[pane]; ok && p.state == staffWorkStarted {
		w.panes[pane] = paneWork{state: staffWorkStarted, sent: at}
	}
}

// notSent takes back sending: the key was refused before it could reach the
// pane, which holds what it held before.
func (w *staffWork) notSent(pane PaneID) {
	if before, had := w.undo[pane]; had {
		w.panes[pane] = before
		return
	}
	delete(w.panes, pane)
}

// lost notes that nobody can tell whether an input, an answer's or an
// assignment's, arrived in pane, or that its send was cut short. Contract:
// nothing releases the pane after this.
func (w *staffWork) lost(pane PaneID) {
	delete(w.undo, pane)
	w.panes[pane] = paneWork{state: staffWorkUnknown}
}

// settled notes a reading, begun at the time from, that pane's work ended: the
// worker waits for input, is not stopped on a question, and has no background
// run left, or the end of an assignment sent to this pane was confirmed. A
// reading that failed is not one. Contract: it releases nothing but work whose
// end can be read, and only by a reading begun a poll interval or more after
// the key was sent, because a worker that has not started moving yet looks
// like one that finished.
func (w *staffWork) settled(pane PaneID, from time.Time) {
	if w.readable(pane, from) {
		delete(w.panes, pane)
	}
}

// readable reports whether a reading begun at the time from can tell that the
// work in pane ended.
func (w *staffWork) readable(pane PaneID, from time.Time) bool {
	p, ok := w.panes[pane]
	return ok && p.state == staffWorkStarted && !p.sent.IsZero() && !from.Before(p.sent.Add(staffPollInterval))
}

// remaining returns the panes with work left when the run ends, in a fixed
// order: the panes of unfinished, the assignments with a start and no end, and
// the panes with work here. read reads whether a pane's work ended, as settled
// says, and reports false when it cannot; it is called once for each pane
// whose end it can still tell. Contract: the records may be released only when
// the result is empty, however the run ended.
func (w *staffWork) remaining(unfinished []PaneID, now func() time.Time, read func(PaneID) bool) []PaneID {
	byID := func(a, b PaneID) int { return cmp.Compare(a.id, b.id) }
	for _, pane := range slices.SortedFunc(maps.Keys(w.panes), byID) {
		from := now()
		if w.readable(pane, from) && read(pane) {
			w.settled(pane, from)
		}
	}
	left := slices.AppendSeq(slices.Clone(unfinished), maps.Keys(w.panes))
	slices.SortFunc(left, byID)
	return slices.Compact(left)
}
