//go:build test

package chief

import (
	"slices"
	"testing"
	"time"
)

// TestStaffRecordFate: whether the run's records are kept follows the work
// staff left, the same however the run ended: the ending reads each pane whose
// end can still be told once, and keeps the records for any work it cannot
// call ended.
func TestStaffRecordFate(t *testing.T) {
	t.Parallel()
	pane, other := PaneID{id: "w1:p2"}, PaneID{id: "w1:p3"}
	start := staffTestNow
	answered := func(w *staffWork) { w.sending(pane); w.sent(pane, start) }
	const ended, unread = true, false
	for name, tc := range map[string]struct {
		before     func(*staffWork)
		unfinished []PaneID
		at         time.Duration // when the run ends, after the key
		read       bool          // what the last reading says
		reads      int
		want       []PaneID
	}{
		"nothing started":                     {before: func(*staffWork) {}, at: time.Hour, read: unread},
		"an unfinished assignment":            {before: func(*staffWork) {}, unfinished: []PaneID{pane}, at: time.Hour, read: ended, want: []PaneID{pane}},
		"an answer that ended":                {before: answered, at: staffPollInterval, read: ended, reads: 1},
		"an answer that runs or is not read":  {before: answered, at: time.Hour, read: unread, reads: 1, want: []PaneID{pane}},
		"just after the key":                  {before: answered, at: staffPollInterval - 1, read: ended, want: []PaneID{pane}},
		"a key still being sent":              {before: func(w *staffWork) { w.sending(pane) }, at: time.Hour, read: ended, want: []PaneID{pane}},
		"a key that may have arrived":         {before: func(w *staffWork) { w.sending(pane); w.lost(pane) }, at: time.Hour, read: ended, want: []PaneID{pane}},
		"an assignment that may have arrived": {before: func(w *staffWork) { w.lost(pane) }, at: time.Hour, read: ended, want: []PaneID{pane}},
		"a key refused before it was sent":    {before: func(w *staffWork) { w.sending(pane); w.notSent(pane) }, at: time.Hour, read: unread},
		"a refused key after an answer": {
			before: func(w *staffWork) { answered(w); w.sending(pane); w.notSent(pane) }, at: time.Hour, read: unread, reads: 1, want: []PaneID{pane},
		},
		"an end read in time":  {before: func(w *staffWork) { answered(w); w.settled(pane, start.Add(staffPollInterval)) }, at: time.Hour, read: unread},
		"an end read too soon": {before: func(w *staffWork) { answered(w); w.settled(pane, start.Add(staffPollInterval-1)) }, at: time.Hour, read: unread, reads: 1, want: []PaneID{pane}},
		"another pane's end": {
			before: func(w *staffWork) { answered(w); w.settled(other, start.Add(time.Minute)) }, at: time.Hour, read: unread, reads: 1, want: []PaneID{pane},
		},
		"work of both kinds": {
			before: answered, unfinished: []PaneID{other, pane}, at: time.Hour, read: unread, reads: 1, want: []PaneID{pane, other},
		},
	} {
		w := newStaffWork()
		tc.before(w)
		reads := 0
		got := w.remaining(tc.unfinished, func() time.Time { return start.Add(tc.at) }, func(p PaneID) bool {
			reads++
			if p != pane {
				t.Errorf("%s: read pane %s", name, p)
			}
			return tc.read
		})
		if !slices.Equal(got, tc.want) || reads != tc.reads {
			t.Errorf("%s: remaining %v after %d readings, want %v after %d", name, got, reads, tc.want, tc.reads)
		}
	}
}

// TestStaffUnknownWorkIsNeverReleased: no later event releases work whose end
// cannot be told.
func TestStaffUnknownWorkIsNeverReleased(t *testing.T) {
	t.Parallel()
	pane := PaneID{id: "w1:p2"}
	late := staffTestNow.Add(time.Hour)
	w := newStaffWork()
	w.lost(pane)
	for _, step := range []struct {
		name string
		do   func()
	}{
		{"settled", func() { w.settled(pane, late) }},
		{"notSent", func() { w.sending(pane); w.notSent(pane) }},
		{"sent and settled", func() { w.sending(pane); w.sent(pane, staffTestNow); w.settled(pane, late) }},
		{"the last reading", func() {
			w.remaining(nil, func() time.Time { return late }, func(PaneID) bool { return true })
		}},
	} {
		step.do()
		if got := w.panes[pane]; got.state != staffWorkUnknown || len(w.panes) != 1 {
			t.Fatalf("after %s: %+v", step.name, w.panes)
		}
	}
}
