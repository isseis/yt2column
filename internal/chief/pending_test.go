//go:build test

package chief

import (
	"slices"
	"testing"
	"time"
)

// TestSortPending checks the order: kind first, a reset item ranked with
// the proposals and a removal after them all, then an idle workspace's items
// last within their kind (but for removals, which follow the wait alone),
// then the longest wait.
func TestSortPending(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	items := []PendingItem{
		{ID: "rm", Kind: PendingRemoval, FirstSeen: t0.Add(-2 * time.Hour)},
		{ID: "rm-idle", Kind: PendingRemoval, Workspace: "/idle", FirstSeen: t0.Add(-3 * time.Hour)},
		{ID: "p-idle", Kind: PendingProposal, Workspace: "/idle", FirstSeen: t0.Add(-time.Hour)},
		{ID: "p-new", Kind: PendingProposal, FirstSeen: t0},
		{ID: "x-new", Kind: PendingReset, FirstSeen: t0.Add(time.Minute)},
		{ID: "r-new", Kind: PendingReview, FirstSeen: t0.Add(time.Hour)},
		{ID: "m", Kind: PendingMergeConfirmation, FirstSeen: t0.Add(3 * time.Hour)},
		{ID: "q-new", Kind: PendingQuestion, FirstSeen: t0.Add(2 * time.Hour)},
		{ID: "q-old", Kind: PendingQuestion, FirstSeen: t0.Add(time.Hour)},
		{ID: "r-old", Kind: PendingReview, FirstSeen: t0},
	}
	sortPending(items, map[string]struct{}{"/idle": {}})
	var ids []ItemID
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	if want := []ItemID{"q-old", "q-new", "m", "r-old", "r-new", "p-new", "x-new", "p-idle", "rm-idle", "rm"}; !slices.Equal(ids, want) {
		t.Errorf("order = %v, want %v", ids, want)
	}
}

// TestPendingWaitsFromTheFirstSighting checks that an item keeps its first
// time across snapshots, so the wait grows, and that two sessions each
// announce it once.
func TestPendingWaitsFromTheFirstSighting(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.add(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, PRs: openPRJSON})
	first := take(t, w)
	w.now = w.now.Add(time.Hour)
	second := take(t, w)
	if len(first.Pending) != 1 || len(second.Pending) != 1 {
		t.Fatalf("pending = %d and %d items, want 1 and 1", len(first.Pending), len(second.Pending))
	}
	if !second.Pending[0].FirstSeen.Equal(first.Pending[0].FirstSeen) || second.Pending[0].New {
		t.Errorf("second sighting = %+v, want the first time and not new", second.Pending[0])
	}
	if first.Pending[0].ID != second.Pending[0].ID {
		t.Error("the item's identity changed between snapshots")
	}
	// After /clear the session changes: the same item is announced again.
	cleared := w.owner()
	cleared.Session = "00000000-0000-4000-8000-0000000000d4"
	snap, err := TakeSnapshot(t.Context(), w.finish(), cleared)
	if err != nil || len(snap.Pending) != 1 || !snap.Pending[0].New {
		t.Errorf("new session: %+v, %v; want the item announced again", snap.Pending, err)
	}
}

// TestPendingQuestionIdentity checks that the same question text is the same
// item and a different option text is another.
func TestPendingQuestionIdentity(t *testing.T) {
	t.Parallel()
	q := Question{Text: "Which?", Options: []Option{{Number: 1, Label: "A"}, {Number: 2, Label: "B"}}}
	same := q
	other := Question{Text: "Which?", Options: []Option{{Number: 1, Label: "A"}, {Number: 2, Label: "C"}}}
	if questionID("/w", q) != questionID("/w", same) {
		t.Error("the same question has two identities")
	}
	if questionID("/w", q) == questionID("/w", other) || questionID("/w", q) == questionID("/x", q) {
		t.Error("different questions or workspaces share an identity")
	}
}

// TestNeedsCheckRowIsNotPending checks that a row that needs a check is
// listed in the table but is no item waiting on a human decision.
func TestNeedsCheckRowIsNotPending(t *testing.T) {
	t.Parallel()
	if items := buildPending([]Row{{State: StateNeedsCheck, Unreadable: []string{"x"}}, {State: StateRunning}, {State: StateTaskDone}}); len(items) != 0 {
		t.Errorf("items = %+v", items)
	}
}

// TestProposalIdentityFollowsTheNextPR checks that the same command line for
// the next plan PR is a new item, so it is announced again.
func TestProposalIdentityFollowsTheNextPR(t *testing.T) {
	t.Parallel()
	row := func(key string) Row {
		return Row{Workspace: "/w", State: StateProposeNext, Next: &Next{Kind: TaskNextRunplan, Text: "/runplan 0001", Key: key}}
	}
	a, b := buildPending([]Row{row("1")}), buildPending([]Row{row("2")})
	if len(a) != 1 || len(b) != 1 || a[0].ID == b[0].ID {
		t.Errorf("identities = %v and %v, want two different ones", a, b)
	}
}

// TestPendingStaffActiveSuppressesSendableItems checks that a staff-active row
// produces no sendable choices (proposals, conflicts, reviews, resets,
// removals, or auto-send fallback proposals via mergePending), while keeping
// questions visible with Relayable=false (empty Check) and preserving urgency.
func TestPendingStaffActiveSuppressesSendableItems(t *testing.T) {
	t.Parallel()
	pr := &OpenPR{Number: 42, Title: "PR"}
	next := &Next{Kind: TaskNextRunplan, Text: "/runplan 0149", Key: "2"}
	rows := []Row{
		{
			Workspace:   "/staff-q",
			Label:       "staff-q",
			State:       StateQuestion,
			StaffActive: true,
			Questions:   []QuestionItem{{Pane: "w1:p1", Question: Question{Text: "Merge?", Merge: true}, Check: "abc"}},
			Removal:     &RemovalProposal{Workspace: "/staff-q"},
			Resets:      []ResetItem{{Pane: testPane("w1:p1")}},
		},
		{
			Workspace:   "/staff-review",
			Label:       "staff-review",
			State:       StateAwaitingReview,
			StaffActive: true,
			PR:          pr,
			Removal:     &RemovalProposal{Workspace: "/staff-review"},
			Resets:      []ResetItem{{Pane: testPane("w2:p1")}},
		},
		{
			Workspace:   "/staff-conflict",
			Label:       "staff-conflict",
			State:       StateConflict,
			Conflict:    ConflictUnsent,
			StaffActive: true,
			PR:          pr,
			Offer:       &ConflictOffer{CanSend: true},
		},
		{
			Workspace:   "/staff-propose",
			Label:       "staff-propose",
			State:       StateProposeNext,
			StaffActive: true,
			Next:        next,
			Takeover:    next,
		},
		{
			Workspace:       "/staff-unreadable",
			Label:           "staff-unreadable",
			State:           StateNeedsCheck,
			StaffUnreadable: true,
			Removal:         &RemovalProposal{Workspace: "/staff-unreadable"},
		},
	}
	for i := range rows {
		finishRow(&rows[i])
	}
	if rows[0].Urgency != UrgencyNow || rows[0].Turn != TurnHuman {
		t.Fatalf("staff-active question row urgency/turn = %v/%v, want now/human", rows[0].Urgency, rows[0].Turn)
	}
	items := buildPending(rows)
	if len(items) != 1 {
		t.Fatalf("buildPending returned %d items (%+v), want only the non-relayable question", len(items), items)
	}
	if items[0].Kind != PendingMergeConfirmation || items[0].Workspace != "/staff-q" {
		t.Errorf("item = %+v, want PendingMergeConfirmation for /staff-q", items[0])
	}
	if items[0].Question == nil || items[0].Question.Check != "" {
		t.Errorf("question check = %q, want empty (non-relayable)", items[0].Question.Check)
	}
	out := questionOutput(*items[0].Question)
	if out.Relayable {
		t.Error("questionOutput.Relayable = true, want false for staff-active row")
	}

	// Extra proposals returned by applyAutoSends must be dropped for staff-active
	// and staff-unreadable workspaces, while kept for normal workspaces.
	normalRow := Row{Workspace: "/normal", Label: "normal", State: StateTaskDone}
	allRows := append(slices.Clone(rows), normalRow)
	extra := []PendingItem{
		{ID: proposalID("/staff-propose", next), Kind: PendingProposal, Workspace: "/staff-propose", Proposal: next},
		{ID: proposalID("/staff-unreadable", next), Kind: PendingProposal, Workspace: "/staff-unreadable", Proposal: next},
		{ID: proposalID("/normal", next), Kind: PendingProposal, Workspace: "/normal", Proposal: next},
	}
	merged := mergePending(items, extra, allRows)
	if len(merged) != 2 {
		t.Fatalf("mergePending = %+v, want question + normal proposal only", merged)
	}
	if merged[1].Workspace != "/normal" || merged[1].Kind != PendingProposal {
		t.Errorf("merged[1] = %+v, want /normal proposal", merged[1])
	}
}
