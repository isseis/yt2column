//go:build test && unix

package chief

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cachelock"
	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/privatefile"
)

func ownerA() Owner { return Owner{Pane: "wc:p1", Session: "00000000-0000-4000-8000-0000000000a1"} }
func ownerB() Owner { return Owner{Pane: "wd:p2", Session: "00000000-0000-4000-8000-0000000000b2"} }

// herdrWith returns the Herdr reader of a fake whose agents are agents.
func herdrWith(t *testing.T, agents ...fakeAgent) Herdr {
	t.Helper()
	rec := newRecorder(t)
	rec.reply("herdr agent list", agentListOutput(agents))
	return NewHerdr(rec.commands(nil))
}

func liveAgent(o Owner) fakeAgent {
	return fakeAgent{Pane: o.Pane, Workspace: strings.Split(o.Pane, ":")[0], Kind: "claude", Status: "idle", Session: o.Session, Dir: "/work", Seq: 1}
}

func newStore(t *testing.T) Store {
	t.Helper()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestStateBase(t *testing.T) {
	t.Parallel()
	cases := []struct {
		env     Env
		want    string
		wantErr bool
	}{
		{Env{XDGStateHome: "/xdg", Home: "/home/u"}, "/xdg", false},
		{Env{Home: "/home/u"}, "/home/u/.local/state", false},
		{Env{XDGStateHome: "relative/path", Home: "/home/u"}, "/home/u/.local/state", false},
		{Env{XDGStateHome: "relative"}, "", true},
	}
	for _, c := range cases {
		got, err := StateBase(c.env)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("StateBase(%+v) = %q, %v; want %q, error %v", c.env, got, err, c.want, c.wantErr)
		}
	}
}

func TestOpenStoreRefusesMissingBase(t *testing.T) {
	t.Parallel()
	_, err := OpenStore(filepath.Join(t.TempDir(), "absent"))
	if !errors.Is(err, ErrNoStateBase) {
		t.Fatalf("OpenStore = %v, want ErrNoStateBase", err)
	}
}

func TestStartTakesAndRefusesTheLock(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	t.Run("a free lock is taken and then the owner may start again", func(t *testing.T) {
		store := newStore(t)
		herdr := herdrWith(t, liveAgent(ownerA()))
		if res, err := store.Start(ctx, herdr, ownerA(), now); err != nil || res.TookOver {
			t.Fatalf("Start = %+v, %v", res, err)
		}
		if res, err := store.Start(ctx, herdr, ownerA(), now); err != nil || res.TookOver {
			t.Fatalf("second Start by the owner = %+v, %v", res, err)
		}
		if err := store.Require(ownerA()); err != nil {
			t.Errorf("Require(owner) = %v", err)
		}
	})
	t.Run("a live owner's lock refuses another chief", func(t *testing.T) {
		store := newStore(t)
		herdr := herdrWith(t, liveAgent(ownerA()), liveAgent(ownerB()))
		if _, err := store.Start(ctx, herdr, ownerA(), now); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Start(ctx, herdr, ownerB(), now); !errors.Is(err, ErrLockHeld) {
			t.Fatalf("Start by another chief = %v, want ErrLockHeld", err)
		}
		if err := store.Require(ownerB()); !errors.Is(err, ErrNotOwner) {
			t.Errorf("Require(not the owner) = %v, want ErrNotOwner", err)
		}
	})
	t.Run("a stale lock is taken over", func(t *testing.T) {
		for name, agents := range map[string][]fakeAgent{
			"the owner's pane is gone":             {liveAgent(ownerB())},
			"the pane has another session (clear)": {liveAgent(ownerB()), {Pane: ownerA().Pane, Workspace: "wc", Kind: "claude", Status: "idle", Session: "00000000-0000-4000-8000-0000000000ff", Dir: "/work", Seq: 1}},
		} {
			t.Run(name, func(t *testing.T) {
				store := newStore(t)
				if _, err := store.Start(ctx, herdrWith(t, liveAgent(ownerA())), ownerA(), now); err != nil {
					t.Fatal(err)
				}
				res, err := store.Start(ctx, herdrWith(t, agents...), ownerB(), now)
				if err != nil || !res.TookOver {
					t.Fatalf("Start = %+v, %v; want a takeover", res, err)
				}
				if err := store.Require(ownerB()); err != nil {
					t.Errorf("Require(new owner) = %v", err)
				}
				if err := store.Require(ownerA()); !errors.Is(err, ErrNotOwner) {
					t.Errorf("Require(old owner) = %v, want ErrNotOwner", err)
				}
			})
		}
	})
	t.Run("Herdr unreadable is no takeover", func(t *testing.T) {
		store := newStore(t)
		if _, err := store.Start(ctx, herdrWith(t, liveAgent(ownerA())), ownerA(), now); err != nil {
			t.Fatal(err)
		}
		rec := newRecorder(t)
		rec.fail("herdr agent list", errors.New("herdr is down"))
		if _, err := store.Start(ctx, NewHerdr(rec.commands(nil)), ownerB(), now); !errors.Is(err, ErrLockUnverifiable) {
			t.Fatalf("Start = %v, want ErrLockUnverifiable", err)
		}
	})
	t.Run("an unreadable lock is not taken over", func(t *testing.T) {
		store := newStore(t)
		// A well-formed record of mode 0600 that names no owner: only the
		// owner check can refuse it.
		if err := store.create(lockFile, lockRecord{Started: now}); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Start(ctx, herdrWith(t), ownerB(), now); !errors.Is(err, ErrLockUnverifiable) {
			t.Fatalf("Start = %v, want ErrLockUnverifiable", err)
		}
	})
}

// TestRequireBeforeStart checks that no subcommand but start works without
// the lock.
func TestRequireBeforeStart(t *testing.T) {
	t.Parallel()
	if err := newStore(t).Require(ownerA()); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("Require = %v, want ErrNotStarted", err)
	}
}

// TestTakeoverRechecksUnderTheExclusion places a live owner's lock after a
// takeover judged the old lock stale and before it took the exclusion: the
// takeover must read the lock again under the exclusion and refuse. The
// exclusion is held by the test meanwhile, so the takeover cannot proceed
// until the lock was replaced.
func TestTakeoverRechecksUnderTheExclusion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	store := newStore(t)
	// ownerA starts first and then goes away.
	if _, err := store.Start(ctx, herdrWith(t, liveAgent(ownerA())), ownerA(), now); err != nil {
		t.Fatal(err)
	}
	third := Owner{Pane: "we:p3", Session: "00000000-0000-4000-8000-0000000000c3"}
	// ownerB takes over; third replaces the stale lock with its own live one
	// inside the gap while the test holds the exclusion.
	store.betweenStaleReadAndLock = func() {
		excl, err := cachelock.Acquire(store.Dir())
		if err != nil {
			t.Error(err)
			return
		}
		if err := privatefile.Remove(filepath.Join(store.Dir(), lockFile)); err != nil {
			t.Error(err)
		}
		if err := store.create(lockFile, lockRecord{Owner: third, Started: now}); err != nil {
			t.Error(err)
		}
		_ = excl.Close()
	}
	herdr := herdrWith(t, liveAgent(ownerB()), liveAgent(third))
	if _, err := store.Start(ctx, herdr, ownerB(), now); !errors.Is(err, ErrLockHeld) {
		t.Fatalf("Start = %v, want ErrLockHeld: the stale judgment was not repeated under the exclusion", err)
	}
	if err := store.Require(third); err != nil {
		t.Errorf("the live owner lost the lock: %v", err)
	}
}

// TestStartCleansFinishedSessionNotices checks that start removes the notice,
// round, and observation records of other sessions and keeps the current
// session's, the automatic-send records, and every file of no record form.
func TestStartCleansFinishedSessionNotices(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	store := newStore(t)
	var kept, gone []string
	for _, session := range []string{"old-session", ownerA().Session} {
		if _, _, err := store.Observe(session, "item", now); err != nil {
			t.Fatal(err)
		}
		start, err := store.BeginRound(session, now)
		if err != nil {
			t.Fatal(err)
		}
		obs := Observation{Session: session, Round: start.Cur.ID, PR: 42, Worktree: "/w", Task: "0001", Branch: taskBranch}
		if err := store.RecordObservation(obs); err != nil {
			t.Fatal(err)
		}
		names := []string{noticeName(session, "item"), roundPrefix + hashName(session) + "-" + start.Cur.ID + recordSuffix, observeName(session, start.Cur.ID, "/w", 42)}
		if session == ownerA().Session {
			kept = append(kept, names...)
		} else {
			gone = append(gone, names...)
		}
	}
	if err := store.recordAutoSend(autoSendRecord{PR: 42, Worktree: "/w", Task: "0001", Command: "/mkarch 0001", At: now}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"notes.txt", "notice-backup.json", "round-backup.json"} {
		if err := os.WriteFile(filepath.Join(store.Dir(), name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	res, err := store.Start(ctx, herdrWith(t, liveAgent(ownerA())), ownerA(), now)
	if err != nil || res.Removed != len(gone) {
		t.Fatalf("Start = %+v, %v; want %d records removed", res, err, len(gone))
	}
	for _, name := range append(kept, autoSendName(42), "notes.txt", "notice-backup.json", "round-backup.json", lockFile) {
		if _, err := os.Lstat(filepath.Join(store.Dir(), name)); err != nil {
			t.Errorf("%s was removed: %v", name, err)
		}
	}
	for _, name := range gone {
		if _, err := os.Lstat(filepath.Join(store.Dir(), name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the finished session's %s is still there: %v", name, err)
		}
	}
}

// TestBeginRound checks that a round returns the session's newest round
// before it, never another session's, removes the records of the rounds
// before that one, and refuses a previous round it cannot read and a clock
// that did not move on.
func TestBeginRound(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	t0 := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	session := ownerA().Session
	var rounds []Round
	for i := range 3 {
		start, err := store.BeginRound(session, t0.Add(time.Duration(i)*time.Minute))
		if err != nil || start.PruneErr != nil {
			t.Fatalf("round %d: %+v, %v", i, start, err)
		}
		if i == 0 && start.Prev != nil {
			t.Fatalf("the first round has a previous round %+v", start.Prev)
		}
		if i > 0 && (start.Prev == nil || *start.Prev != rounds[i-1]) {
			t.Fatalf("round %d: previous %+v, want %+v", i, start.Prev, rounds[i-1])
		}
		if err := store.RecordObservation(Observation{Session: session, Round: start.Cur.ID, PR: 42, Worktree: "/w", Task: "0001", Branch: taskBranch}); err != nil {
			t.Fatal(err)
		}
		rounds = append(rounds, start.Cur)
		if _, err := store.BeginRound("other", t0.Add(time.Duration(i)*time.Minute+time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if obs, _ := store.Observations(session, rounds[0].ID); len(obs) != 0 {
		t.Errorf("the observations of the round before the previous one were kept: %+v", obs)
	}
	if obs, errs := store.Observations(session, rounds[1].ID); len(obs) != 1 || len(errs) != 0 {
		t.Errorf("the previous round's observations = %+v, %v; want one", obs, errs)
	}
	if _, err := store.BeginRound(session, rounds[2].At); !errors.Is(err, errRecord) {
		t.Errorf("a round at the previous round's time = %v; want errRecord", err)
	}
	name := filepath.Join(store.Dir(), roundPrefix+hashName(session)+"-"+rounds[2].ID+recordSuffix)
	if err := os.Chmod(name, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.BeginRound(session, rounds[2].At.Add(time.Minute)); err == nil {
		t.Error("a previous round that cannot be read was skipped")
	}
}

// TestObservationsSkipUnreadable checks that an observation record that
// cannot be read, or whose content names another PR than its file name, is
// reported and never returned.
func TestObservationsSkipUnreadable(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	good := Observation{Session: "s", Round: "00000000000000000001-0000000000000000", PR: 42, Worktree: "/w", Task: "0001", Branch: taskBranch}
	if err := store.RecordObservation(good); err != nil {
		t.Fatal(err)
	}
	moved := good
	moved.PR = 43
	if err := store.create(observeName("s", good.Round, "/w", 44), moved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Dir(), observeName("s", good.Round, "/w", 45)), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	obs, errs := store.Observations("s", good.Round)
	if len(obs) != 1 || obs[0].PR != 42 || len(errs) != 2 {
		t.Fatalf("Observations = %+v, %v; want only #42 and two errors", obs, errs)
	}
}

// TestAutoSentRecord checks the automatic-send record: absent is not sent,
// a written record is sent and cannot be written again, and a record that
// cannot be read counts as sent with its error.
func TestAutoSentRecord(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	if sent, err := store.AutoSent(42); sent || err != nil {
		t.Fatalf("AutoSent before the record = %v, %v", sent, err)
	}
	rec := autoSendRecord{PR: 42, Worktree: "/w", Task: "0001", Command: "/mkarch 0001", At: time.Now()}
	if err := store.recordAutoSend(rec); err != nil {
		t.Fatal(err)
	}
	if err := store.recordAutoSend(rec); !errors.Is(err, privatefile.ErrExist) {
		t.Errorf("a second record = %v; want ErrExist", err)
	}
	if sent, err := store.AutoSent(42); !sent || err != nil {
		t.Errorf("AutoSent after the record = %v, %v", sent, err)
	}
	if err := os.WriteFile(filepath.Join(store.Dir(), autoSendName(43)), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if sent, err := store.AutoSent(43); !sent || err == nil {
		t.Errorf("AutoSent of an unreadable record = %v, %v; want sent with an error", sent, err)
	}
}

// TestObserve checks that a record is created once and its time is kept, and
// that a record that cannot be created gives the time of the observation.
func TestObserve(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	t1 := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)
	first, isNew, err := store.Observe("s", "item", t1)
	if err != nil || !isNew || !first.Equal(t1) {
		t.Fatalf("first Observe = %v, %v, %v", first, isNew, err)
	}
	first, isNew, err = store.Observe("s", "item", t2)
	if err != nil || isNew || !first.Equal(t1) {
		t.Fatalf("second Observe = %v, %v, %v; want the first time and not new", first, isNew, err)
	}
	if _, isNew, _ := store.Observe("other", "item", t2); !isNew {
		t.Error("the same item in another session is not new")
	}
	t.Run("a record that cannot be created", func(t *testing.T) {
		broken := Store{dir: filepath.Join(t.TempDir(), "absent")}
		first, isNew, err := broken.Observe("s", "item", t2)
		if err == nil || !isNew || !first.Equal(t2) {
			t.Errorf("Observe = %v, %v, %v; want now, new, and an error", first, isNew, err)
		}
	})
}

// TestNoticeNumbers checks that each item of a session gets the next number
// when first seen and keeps it, that a number is not given again after its
// item stopped being seen, and that each session counts from 1.
func TestNoticeNumbers(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	now := time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)
	number := func(session string, item ItemID) int {
		t.Helper()
		if _, _, err := store.Observe(session, item, now); err != nil {
			t.Fatal(err)
		}
		n, err := store.NoticeNumber(session, item)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, step := range []struct {
		session string
		item    ItemID
		want    int
	}{
		{"s", "a", 1},
		{"s", "b", 2},
		{"s", "a", 1},
		// b is not seen again; a new item does not take its number.
		{"s", "c", 3},
		{"other", "a", 1},
		{"s", "d", 4},
	} {
		if got := number(step.session, step.item); got != step.want {
			t.Errorf("session %s item %s: number %d, want %d", step.session, step.item, got, step.want)
		}
	}
}

// TestCanonicalWorktreeResolvesLinks checks that the same worktree reached
// through a symbolic link has one records directory.
func TestCanonicalWorktreeResolvesLinks(t *testing.T) {
	t.Parallel()
	target, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	rec := newRecorder(t)
	rec.reply("git rev-parse --show-toplevel", []byte(link+"\n"))
	cmds := rec.commands(nil)
	canonical, err := CanonicalWorktree(context.Background(), cmds, target)
	if err != nil || canonical.String() != target {
		t.Fatalf("CanonicalWorktree = %q, %v; want %q", canonical, err, target)
	}
	store := newStore(t)
	direct, err := store.WorkspaceDir(canonical)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(direct); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("records directory = %v, %v; want mode 0700", info, err)
	}
}

// TestTakeoverNeedsTheExclusion holds the state directory's exclusion for the
// whole takeover while the lock is stale: the takeover must refuse and leave
// the lock as it was.
func TestTakeoverNeedsTheExclusion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	store := newStore(t)
	if _, err := store.Start(ctx, herdrWith(t, liveAgent(ownerA())), ownerA(), now); err != nil {
		t.Fatal(err)
	}
	excl, err := cachelock.Acquire(store.Dir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = excl.Close() }()
	if _, err := store.Start(ctx, herdrWith(t, liveAgent(ownerB())), ownerB(), now); !errors.Is(err, ErrLockHeld) {
		t.Fatalf("Start = %v, want ErrLockHeld while the exclusion is held", err)
	}
	if err := store.Require(ownerA()); err != nil {
		t.Errorf("the lock changed without the exclusion: %v", err)
	}
}

// TestObserveUnreadableRecord checks that a notice record that exists but
// cannot be read is not announced again on every snapshot.
func TestObserveUnreadableRecord(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	if _, err := privatefile.Create(filepath.Join(store.Dir(), noticeName("s", "item")), []byte("not json")); err != nil {
		t.Fatal(err)
	}
	if _, isNew, err := store.Observe("s", "item", now); err == nil || isNew {
		t.Errorf("Observe = new %v, error %v; want an error and not new", isNew, err)
	}
}

// TestObserveReportsANumberThatCannotBeGiven checks that a new item whose
// number cannot be found (another notice record of the session is
// unreadable) is still recorded as new, unnumbered, and the failure is
// returned so the round reports it.
func TestObserveReportsANumberThatCannotBeGiven(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	now := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	if _, err := privatefile.Create(filepath.Join(store.Dir(), noticeName("s", "broken")), []byte("not json")); err != nil {
		t.Fatal(err)
	}
	if _, isNew, err := store.Observe("s", "item", now); err == nil || !isNew {
		t.Errorf("Observe = new %v, error %v; want new and an error", isNew, err)
	}
	if n, err := store.NoticeNumber("s", "item"); err != nil || n != 0 {
		t.Errorf("NoticeNumber = %d, %v; want 0, the item unnumbered", n, err)
	}
}

// heldRecords returns the records of a worktree with its exclusion held.
func heldRecords(t *testing.T, store Store, path string) *HeldWorkspace {
	t.Helper()
	records, err := store.Records(Worktree{path: path})
	if err != nil {
		t.Fatal(err)
	}
	held, err := records.Lock()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	return held
}

// TestUnfinishedSendBecomesStop checks that a send whose end was never
// written stops its workspace: once its writer's exclusion is closed, the
// next holder's settle and start both turn it into a stop, and the start
// record is kept.
func TestUnfinishedSendBecomesStop(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	write := func(t *testing.T, store Store) {
		t.Helper()
		held := heldRecords(t, store, "/work/a")
		if _, err := held.BeginSend(SendRecord{Pane: "w1:p1"}, now); err != nil {
			t.Fatal(err)
		}
		if err := held.Close(); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("settle", func(t *testing.T) {
		store := newStore(t)
		write(t, store)
		held := heldRecords(t, store, "/work/a")
		if n, err := held.SettleUnfinished(now); err != nil || n != 1 {
			t.Fatalf("SettleUnfinished = %d, %v; want 1", n, err)
		}
		if stop, err := held.Stopped(); err != nil || stop == nil {
			t.Fatalf("Stopped = %v, %v; want a stop", stop, err)
		}
		if starts, _, err := held.sendFiles(); err != nil || len(starts) != 1 {
			t.Errorf("starts = %v, %v; want the start kept", starts, err)
		}
	})
	t.Run("start", func(t *testing.T) {
		store := newStore(t)
		write(t, store)
		res, err := store.Start(context.Background(), herdrWith(t, liveAgent(ownerA())), ownerA(), now)
		if err != nil || res.Stopped != 1 {
			t.Fatalf("Start = %+v, %v; want one send stopped", res, err)
		}
		records, err := store.Records(Worktree{path: "/work/a"})
		if err != nil {
			t.Fatal(err)
		}
		if stop, err := records.Stopped(); err != nil || stop == nil {
			t.Errorf("Stopped = %v, %v; want a stop", stop, err)
		}
	})
}

// TestStopSurvivesRestart checks that a stop is read again by a store opened
// anew on the same directory.
func TestStopSurvivesRestart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	held := heldRecords(t, store, "/work/a")
	if err := held.Stop("why", "screen", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	records, err := again.Records(Worktree{path: "/work/a"})
	if err != nil {
		t.Fatal(err)
	}
	stop, err := records.Stopped()
	if err != nil || stop == nil || stop.Reason != "why" || stop.Screen != "screen" {
		t.Errorf("Stopped = %+v, %v; want the stop kept", stop, err)
	}
}

// TestReleaseClearsStop checks that release removes the stop and gives
// every unfinished send an end, so the same start does not stop the
// workspace again.
func TestReleaseClearsStop(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	store := newStore(t)
	held := heldRecords(t, store, "/work/a")
	if _, err := held.BeginSend(SendRecord{Pane: "w1:p1"}, now); err != nil {
		t.Fatal(err)
	}
	if n, err := held.SettleUnfinished(now); err != nil || n != 1 {
		t.Fatalf("SettleUnfinished = %d, %v", n, err)
	}
	released, err := held.Release(now)
	if err != nil || !released {
		t.Fatalf("Release = %v, %v; want released", released, err)
	}
	if stop, err := held.Stopped(); err != nil || stop != nil {
		t.Errorf("Stopped after release = %v, %v; want none", stop, err)
	}
	if n, err := held.SettleUnfinished(now); err != nil || n != 0 {
		t.Errorf("SettleUnfinished after release = %d, %v; want 0", n, err)
	}
	if stop, _ := held.Stopped(); stop != nil {
		t.Errorf("the released start stopped the workspace again: %+v", stop)
	}
	if released, err := held.Release(now); err != nil || released {
		t.Errorf("a second Release = %v, %v; want nothing released", released, err)
	}
}

// TestWorkspaceBusy checks that a send to a workspace whose exclusion the
// test holds types nothing and says another send is under way, and that it
// read nothing of the workspace's row first: the row is read only under the
// exclusion, so no send acts on a row read before another sent.
func TestWorkspaceBusy(t *testing.T) {
	t.Parallel()
	sw := newSendWorld(t)
	tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch, Docs: &fakeDocs{Dir: taskDir, Req: reqApproved, Arch: archApproved, Plan: planSample(t, "marker-opus.md")}}, "claude")
	deps := sw.finish()
	heldRecords(t, deps.Store, tree)
	// The exclusion is held before the row could be read, so no item is
	// shown; one of the right form is refused only by the exclusion.
	req, err := ParseSendRequest(tree, "runplan", "", "", anyItem)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Send(context.Background(), deps, sw.owner(), req)
	if err != nil || len(out.Actions) != 1 || out.Actions[0].Outcome != OutcomeNotSent || out.Actions[0].Reason != NotSentBusy {
		t.Fatalf("Send = %+v, %v; want not sent, busy", out, err)
	}
	if got := sw.rec.prompts(); len(got) != 0 {
		t.Errorf("typed %v", got)
	}
	for _, c := range sw.rec.recorded() {
		if c.name == ghProgram || (c.name == gitProgram && c.dir == tree && slices.Contains(c.args, "--abbrev-ref")) {
			t.Errorf("the row was read before the exclusion: %s", c.line())
		}
	}
}

// TestStartCleansSendsAndDetails checks start's cleanup: the records of a
// send finished more than sendKeepAge ago and a detail older than the kept
// days are removed, while a send finished within sendKeepAge (which the
// automatic send still reads), an unfinished send's start, a recent detail,
// and a stop stay.
func TestStartCleansSendsAndDetails(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	store := newStore(t)
	held := heldRecords(t, store, "/work/a")
	var recent string
	for _, at := range []time.Time{now.Add(-sendKeepAge - time.Second), now.Add(-sendKeepAge + time.Second)} {
		done, err := held.BeginSend(SendRecord{Pane: "w1:p1"}, at)
		if err != nil {
			t.Fatal(err)
		}
		if err := held.EndSend(done, OutcomeSent.String(), "", StepCommand, at); err != nil {
			t.Fatal(err)
		}
		recent = done
	}
	open, err := held.BeginSend(SendRecord{Pane: "w1:p1"}, now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	head := strings.Repeat("a", 40)
	for pr, saved := range map[int]time.Time{1: now.Add(-detailMaxAge - time.Hour), 2: now.Add(-detailMaxAge + time.Hour)} {
		if err := held.store().create(detailName(pr, head), detailRecord{PR: pr, Head: head, Saved: saved, Source: ReportNone.String()}); err != nil {
			t.Fatal(err)
		}
		if err := held.store().create(reportName(pr, head), detailRecord{PR: pr, Head: head, Saved: saved, Source: ReportFromPane.String()}); err != nil {
			t.Fatal(err)
		}
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	res, err := store.Start(context.Background(), herdrWith(t, liveAgent(ownerA())), ownerA(), now)
	if err != nil || res.CleanupError != nil {
		t.Fatalf("Start = %+v, %v", res, err)
	}
	if res.RemovedSends != 4 || res.Stopped != 1 {
		t.Errorf("Start = %+v; want 4 records removed and 1 send stopped", res)
	}
	records, err := store.Records(Worktree{path: "/work/a"})
	if err != nil {
		t.Fatal(err)
	}
	starts, ends, err := records.sendFiles()
	if _, kept := ends[recent]; err != nil || !slices.Equal(starts, []string{recent, open}) || len(ends) != 1 || !kept {
		t.Errorf("send records = %v %v %v; want the recent finished send and the unfinished start", starts, ends, err)
	}
	if _, ok, _ := records.readDetail(1, head); ok {
		t.Error("the old detail was kept")
	}
	if _, ok, err := records.readDetail(2, head); !ok || err != nil {
		t.Errorf("the recent detail: %v, %v; want it kept", ok, err)
	}
	if _, err := os.Stat(filepath.Join(records.dir, reportName(1, head))); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the old report record: %v; want it removed", err)
	}
	if rec, ok, err := records.keptPaneReport(2, head); !ok || err != nil || rec.Source != ReportFromPane.String() {
		t.Errorf("the recent report record: %+v, %v, %v; want it kept", rec, ok, err)
	}
	if stop, _ := records.Stopped(); stop == nil {
		t.Error("the stop of the unfinished send is missing")
	}
}

// TestResolveOwnerChecksTheWorktree checks that HERDR_PANE_ID is trusted
// only when its pane's agent works in the caller's worktree: a pane of
// another workspace (an environment inherited from another pane) is
// ErrPaneMismatch, and a working directory that is not absolute (one that
// could not be read) is a failure, not a mismatch; a working
// directory below the worktree is accepted; a pane whose worktree cannot be
// read is a failure, not a mismatch.
func TestResolveOwnerChecksTheWorktree(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.add(fakeWorkspace{ID: "w1", Label: "other", Branch: taskBranch})
	deps := w.finish()
	w.rec.reply("herdr agent get w1:p1", agentGetOutput(w.agents[1]))
	ctx := context.Background()
	if got, err := ResolveOwner(ctx, deps.Cmds, deps.Env); err != nil || got != w.owner() {
		t.Fatalf("own pane = %+v, %v; want the owner", got, err)
	}
	inherited := deps.Env
	inherited.PaneID = "w1:p1"
	if _, err := ResolveOwner(ctx, deps.Cmds, inherited); !errors.Is(err, ErrPaneMismatch) {
		t.Errorf("a pane of another worktree = %v, want ErrPaneMismatch", err)
	}
	relative := deps.Env
	relative.WorkDir = "chief"
	if _, err := ResolveOwner(ctx, deps.Cmds, relative); !errors.Is(err, errWorkDir) || errors.Is(err, ErrPaneMismatch) {
		t.Errorf("a relative working directory = %v, want a failure that is not ErrPaneMismatch", err)
	}
	below := deps.Env
	below.WorkDir = filepath.Join(w.chiefTree, "internal")
	w.git(below.WorkDir, "rev-parse --show-toplevel", w.chiefTree)
	if got, err := ResolveOwner(ctx, deps.Cmds, below); err != nil || got != w.owner() {
		t.Errorf("a directory below the worktree = %+v, %v; want the owner", got, err)
	}
	unread := deps.Env
	unread.PaneID = "w2:p1"
	gone := w.agents[0]
	gone.Pane, gone.Dir = "w2:p1", filepath.Join(w.chiefTree, "..", "gone")
	w.rec.reply("herdr agent get w2:p1", agentGetOutput(gone))
	errNotRepo := errors.New("not a git repository")
	w.rec.failIn(gone.Dir, "git rev-parse --show-toplevel", errNotRepo)
	if _, err := ResolveOwner(ctx, deps.Cmds, unread); !errors.Is(err, errNotRepo) || errors.Is(err, ErrPaneMismatch) {
		t.Errorf("a pane whose worktree cannot be read = %v, want the read's failure, not ErrPaneMismatch", err)
	}
}

// TestKeptPaneReport checks the order the two records of a PR's head are
// read in: the report record before the detail record, neither giving false,
// and a report record naming another PR or head, or not from a pane, being a
// record error rather than read past.
func TestKeptPaneReport(t *testing.T) {
	t.Parallel()
	head := strings.Repeat("b", 40)
	other := strings.Repeat("c", 40)
	saved := time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)
	detail := detailRecord{PR: 7, Head: head, Saved: saved, Source: ReportFromDescription.String(), Text: "description"}
	report := detailRecord{PR: 7, Head: head, Saved: saved, Source: ReportFromPane.String(), Text: "report", Pane: "w1:p1", Seq: 3}
	cases := []struct {
		name    string
		detail  *detailRecord
		report  *detailRecord
		want    string
		ok      bool
		wantErr bool
	}{
		{"neither", nil, nil, "", false, false},
		{"the detail record alone", &detail, nil, "description", true, false},
		{"the report record alone", nil, &report, "report", true, false},
		{"both", &detail, &report, "report", true, false},
		{"a report record of another PR", &detail, &detailRecord{PR: 8, Head: head, Source: ReportFromPane.String()}, "", false, true},
		{"a report record of another head", &detail, &detailRecord{PR: 7, Head: other, Source: ReportFromPane.String()}, "", false, true},
		{"a report record from the description", &detail, &detailRecord{PR: 7, Head: head, Source: ReportFromDescription.String()}, "", false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			records, err := newStore(t).Records(Worktree{path: "/work/a"})
			if err != nil {
				t.Fatal(err)
			}
			if c.detail != nil {
				if err := records.store().create(detailName(7, head), *c.detail); err != nil {
					t.Fatal(err)
				}
			}
			if c.report != nil {
				if err := records.store().create(reportName(7, head), *c.report); err != nil {
					t.Fatal(err)
				}
			}
			rec, ok, err := records.keptPaneReport(7, head)
			if ok != c.ok || rec.Text != c.want || errors.Is(err, errRecord) != c.wantErr || (err != nil) != c.wantErr {
				t.Errorf("keptPaneReport = %+v, %v, %v; want text %q, ok %v, record error %v", rec, ok, err, c.want, c.ok, c.wantErr)
			}
		})
	}
}

// TestSendRecordWithoutCommandFields checks that a start record an older
// chief wrote, before the command's kind and argument were declared, is
// still read, with both empty.
func TestSendRecordWithoutCommandFields(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	held := heldRecords(t, store, "/work/a")
	const id = "01794646800000000000-0123456789abcdef"
	old := `{"id":"` + id + `","pane":"w1:p1","input":"command","command":"/runplan 0093","agent":"opencode","model":"m","prompts":["/new","/runplan 0093"],"started":"2026-11-14T09:00:00Z"}`
	if _, err := privatefile.Create(filepath.Join(held.dir, sendPrefix+id+startSuffix), []byte(old)); err != nil {
		t.Fatal(err)
	}
	rec, err := held.LastSend("w1:p1")
	if err != nil || rec == nil || rec.Command != "/runplan 0093" || rec.Kind != "" || rec.Arg != "" {
		t.Errorf("LastSend = %+v, %v; want the old record without a kind or an argument", rec, err)
	}
}

// TestSendEnded checks the read of a send's end: no end record is none, an
// end is read with its outcome, and an ID not of the send form or an end
// that names another send is an error, never read as no end.
func TestSendEnded(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	store := newStore(t)
	held := heldRecords(t, store, "/work/a")
	open, err := held.BeginSend(SendRecord{Pane: "w1:p1"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if end, err := held.sendEnded(open); err != nil || end != nil {
		t.Errorf("sendEnded of a send without an end = %+v, %v; want none", end, err)
	}
	for _, outcome := range []ActionOutcome{OutcomeSent, OutcomeNotSent, OutcomeSentThenFailed} {
		id, err := held.BeginSend(SendRecord{Pane: "w1:p1"}, now)
		if err != nil {
			t.Fatal(err)
		}
		if err := held.EndSend(id, outcome.String(), "", StepCommand, now); err != nil {
			t.Fatal(err)
		}
		if end, err := held.sendEnded(id); err != nil || end == nil || end.Outcome != outcome.String() {
			t.Errorf("sendEnded of a send ended %s = %+v, %v", outcome, end, err)
		}
	}
	other := "01794646800000000000-0123456789abcdef"
	if err := held.store().create(sendPrefix+other+endSuffix, sendEnd{ID: open, Outcome: OutcomeSent.String()}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{other, "../stop", "", open + "x"} {
		if end, err := held.sendEnded(id); !errors.Is(err, errRecord) {
			t.Errorf("sendEnded(%q) = %+v, %v; want errRecord", id, end, err)
		}
	}
}

// createdSpace returns the task space of issue 42 under a fresh home and the
// held records of its worktree.
func createdSpace(t *testing.T, store Store, home string) (TaskSpace, *HeldWorkspace) {
	t.Helper()
	space, err := NewTaskSpace(home, issueNumber(t, "42"))
	if err != nil {
		t.Fatal(err)
	}
	tree, err := space.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	return space, heldRecords(t, store, tree.String())
}

func TestCreatedRecordRoundTrip(t *testing.T) {
	t.Parallel()
	store, home := newStore(t), spaceHome(t)
	space, held := createdSpace(t, store, home)
	if rec, err := held.Created(home); rec != nil || err != nil {
		t.Fatalf("Created before any record = %+v, %v; want nil, nil", rec, err)
	}
	now := time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)
	if err := held.KeepCreated(space, now); err != nil {
		t.Fatalf("KeepCreated: %v", err)
	}
	rec, err := held.Created(home)
	if err != nil || rec == nil {
		t.Fatalf("Created = %+v, %v", rec, err)
	}
	tree, err := space.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if rec.Worktree != tree || rec.Issue.String() != "42" || !rec.Created.Equal(now) {
		t.Errorf("Created = %+v; want worktree %q, issue 42, time %v", rec, tree, now)
	}
	// A record is never replaced: a second one is refused.
	if err := held.KeepCreated(space, now.Add(time.Hour)); !errors.Is(err, privatefile.ErrExist) {
		t.Errorf("a second KeepCreated = %v, want privatefile.ErrExist", err)
	}
}

func TestKeepCreatedWritesOnlyIntoItsOwnWorktreeDirectory(t *testing.T) {
	t.Parallel()
	store, home := newStore(t), spaceHome(t)
	_, held := createdSpace(t, store, home)
	other, err := NewTaskSpace(home, issueNumber(t, "43"))
	if err != nil {
		t.Fatal(err)
	}
	if err := held.KeepCreated(other, time.Now()); !errors.Is(err, errRecord) {
		t.Fatalf("KeepCreated of another worktree's space = %v, want errRecord", err)
	}
	if _, err := os.Stat(filepath.Join(held.dir, createdFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a record was written for another worktree: %v", err)
	}
}

// TestCreatedRecordUnreadableForms keeps a valid record, then breaks it in
// one way at a time: each must read as an error, never as a record.
func TestCreatedRecordUnreadableForms(t *testing.T) {
	t.Parallel()
	home := spaceHome(t)
	valid := func(tree Worktree) createdJSON {
		return createdJSON{Worktree: tree.String(), Issue: "42", Created: time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)}
	}
	space42, err := NewTaskSpace(home, issueNumber(t, "42"))
	if err != nil {
		t.Fatal(err)
	}
	tree42, err := space42.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	space43, err := NewTaskSpace(home, issueNumber(t, "43"))
	if err != nil {
		t.Fatal(err)
	}
	tree43, err := space43.Worktree()
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		// dirOf is the worktree whose directory holds the record.
		dirOf Worktree
		raw   string
		mode  os.FileMode
		// want is the sentinel the error carries; nil for a record that
		// does not even decode.
		want error
	}{
		{"unknown member", tree42, `{"worktree":"` + tree42.String() + `","issue":"42","created":"2026-11-17T09:00:00Z","extra":1}`, 0o600, nil},
		{"a mode others can read", tree42, "", 0o644, privatefile.ErrUnsafe},
		{"an issue that is no number", tree42, `{"worktree":"` + tree42.String() + `","issue":"042","created":"2026-11-17T09:00:00Z"}`, 0o600, errRecord},
		{"no time", tree42, `{"worktree":"` + tree42.String() + `","issue":"42"}`, 0o600, errRecord},
		{"a worktree that is not the one of its directory", tree43, "", 0o600, errRecord},
		{"a worktree that is not where its issue's task is made", tree42, `{"worktree":"` + tree42.String() + `","issue":"43","created":"2026-11-17T09:00:00Z"}`, 0o600, errRecord},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			store := newStore(t)
			held := heldRecords(t, store, c.dirOf.String())
			raw := c.raw
			if raw == "" {
				data, err := json.Marshal(valid(tree42))
				if err != nil {
					t.Fatal(err)
				}
				raw = string(data)
			}
			path := filepath.Join(held.dir, createdFile)
			if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, c.mode); err != nil {
				t.Fatal(err)
			}
			rec, err := held.Created(home)
			if rec != nil || err == nil || (c.want != nil && !errors.Is(err, c.want)) {
				t.Fatalf("Created = %+v, %v; want an error that is %v and no record", rec, err, c.want)
			}
		})
	}
	// The same record in its own directory, owner and mode as KeepCreated
	// writes them, is read: the cases above fail for their own breakage.
	t.Run("the valid record is read", func(t *testing.T) {
		store := newStore(t)
		held := heldRecords(t, store, tree42.String())
		if err := held.KeepCreated(space42, time.Now()); err != nil {
			t.Fatal(err)
		}
		if rec, err := held.Created(home); err != nil || rec == nil {
			t.Fatalf("Created = %+v, %v", rec, err)
		}
	})
}

func TestClearRecordsKeepsOnlyTheExclusion(t *testing.T) {
	t.Parallel()
	store, home := newStore(t), spaceHome(t)
	space, held := createdSpace(t, store, home)
	now := time.Now()
	if err := held.KeepCreated(space, now); err != nil {
		t.Fatal(err)
	}
	if _, err := held.BeginSend(SendRecord{Pane: "w:p1", Input: "command", Command: "/mkreq 42"}, now); err != nil {
		t.Fatal(err)
	}
	if err := held.Stop("a stop", "screen", "id", now); err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("a", 40)
	// A history record of the record's form and a name of the prefix of no
	// form: the clear removes both, the second because every trace- name is
	// one the history reader reads.
	trace := traceEvent{Session: ownerA().Session, Round: traceRound(1), Worktree: Worktree{path: "/x"}, Kind: tracePRClosed, PR: 7}
	for _, name := range []string{"detail-7-" + sha + ".json", "report-7-" + sha + ".json", staffPaneFile, trace.name(), "trace-backup.json"} {
		if _, err := privatefile.Create(filepath.Join(held.dir, name), []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}
	if err := held.ClearRecords(); err != nil {
		t.Fatalf("ClearRecords: %v", err)
	}
	entries, err := os.ReadDir(held.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("the directory holds %d entries after the clear, want only the exclusion's file", len(entries))
	}
	// The exclusion is still held by this holder: another cannot take it.
	if _, err := held.Lock(); !errors.Is(err, ErrWorkspaceBusy) {
		t.Errorf("Lock after the clear = %v, want ErrWorkspaceBusy", err)
	}
	// A clear of an empty directory is no error.
	if err := held.ClearRecords(); err != nil {
		t.Errorf("a second ClearRecords = %v", err)
	}
}

// TestStartRemovesOtherSessionTraces checks start's cleanup of the history
// records: every start removes the records of other sessions and keeps the
// caller's session's; a name of no record's form, which the history reader
// counts as the caller's session's, is removed only by a start that takes
// over the lock of another session, never by a start that creates the lock,
// holds it already, or takes over the same session's lock from another pane.
func TestStartRemovesOtherSessionTraces(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	sameSessionElsewhere := Owner{Pane: "we:p3", Session: ownerA().Session}
	cases := []struct {
		name string
		// before is the owner whose start took the lock first, none when
		// the store has no lock.
		before *Owner
		caller Owner
		// live is the agent Herdr lists at the caller's start.
		live          Owner
		tookOver      bool
		malformedGone bool
	}{
		{"a lock created", nil, ownerA(), ownerA(), false, false},
		{"the lock held already", &[]Owner{ownerA()}[0], ownerA(), ownerA(), false, false},
		{"another session's lock taken over", &[]Owner{ownerB()}[0], ownerA(), ownerA(), true, true},
		{"the same session's lock taken over from another pane", &[]Owner{ownerA()}[0], sameSessionElsewhere, sameSessionElsewhere, true, false},
	}
	exists := func(path string) bool {
		_, err := os.Lstat(path)
		return err == nil
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			store := newStore(t)
			if c.before != nil {
				if _, err := store.Start(ctx, herdrWith(t, liveAgent(*c.before)), *c.before, now); err != nil {
					t.Fatal(err)
				}
			}
			mine := ev(1, tracePRClosed, 7, paneinput.TaskID{}, "")
			mine.Session = c.caller.Session
			theirs := mine
			theirs.Session = "00000000-0000-4000-8000-0000000000c3"
			put := func(name string) string { return putTrace(t, store, traceTree, name, []byte("{}")) }
			kept, other, malformed, unrelated := put(mine.name()), put(theirs.name()), put("trace-backup.json"), put("notes.json")
			res, err := store.Start(ctx, herdrWith(t, liveAgent(c.live)), c.caller, now.Add(time.Minute))
			want := 1
			if c.malformedGone {
				want = 2
			}
			if err != nil || res.CleanupError != nil || res.TookOver != c.tookOver || res.Removed != want {
				t.Fatalf("Start = %+v, %v; want took over %v and %d records removed", res, err, c.tookOver, want)
			}
			if exists(other) || !exists(kept) || !exists(unrelated) || exists(malformed) != !c.malformedGone {
				t.Errorf("other session's kept %v, own kept %v, unrelated kept %v, malformed kept %v; want false, true, true, %v",
					exists(other), exists(kept), exists(unrelated), exists(malformed), !c.malformedGone)
			}
		})
	}
}

// TestClearRecordsKeepsTheCreatedRecordWhenAnotherRemovalFails checks the
// order: a clear that stops on a record it cannot remove still names the
// worktree by its created record.
func TestClearRecordsKeepsTheCreatedRecordWhenAnotherRemovalFails(t *testing.T) {
	fixUmask(t)
	store, home := newStore(t), spaceHome(t)
	space, held := createdSpace(t, store, home)
	if err := held.KeepCreated(space, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := held.BeginSend(SendRecord{Pane: "w:p1", Input: "command", Command: "/mkreq 42"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	// A stop other users can read is not one privatefile removes.
	stop := filepath.Join(held.dir, stopFile)
	if err := os.WriteFile(stop, []byte("{}"), 0o644); err != nil { //nolint:gosec // the test needs a mode privatefile refuses
		t.Fatal(err)
	}
	if err := held.ClearRecords(); !errors.Is(err, privatefile.ErrUnsafe) {
		t.Fatalf("ClearRecords = %v, want privatefile.ErrUnsafe", err)
	}
	if _, err := os.Stat(filepath.Join(held.dir, createdFile)); err != nil {
		t.Errorf("the created record was removed before the failing one: %v", err)
	}
	if names := sendRecordNames(t, held); !slices.Equal(names, []string{stopFile}) {
		t.Errorf("records left = %v; the removable send record should be gone and the unremovable stop kept", names)
	}
}

// TestRecordsAreClearedOnlyUnderTheExclusion checks that the writes of the
// created record and the clear are methods of the held workspace only: the
// records a send path reads without the exclusion cannot make or remove them.
func TestRecordsAreClearedOnlyUnderTheExclusion(t *testing.T) {
	t.Parallel()
	plain := reflect.TypeFor[WorkspaceRecords]()
	held := reflect.TypeFor[*HeldWorkspace]()
	for _, name := range []string{"KeepCreated", "ClearRecords"} {
		if _, ok := plain.MethodByName(name); ok {
			t.Errorf("WorkspaceRecords has %s, which needs the exclusion", name)
		}
		if _, ok := held.MethodByName(name); !ok {
			t.Errorf("*HeldWorkspace has no %s", name)
		}
	}
}

// TestMergemainRecordsPersistAcrossCleanupAndClear checks that /mergemain
// send record pairs and unreadable send start records survive both Start's
// cleanup after sendKeepAge and ClearRecords, while other commands' records
// are removed as before. It also checks BeginSend's PR/Head invariants,
// SendRecord JSON encoding, and the distinction between EndSend(...,
// StepUnknown, ...) and Release's omitted step member.
func TestMergemainRecordsPersistAcrossCleanupAndClear(t *testing.T) {
	t.Parallel()
	head, err := ParseCommitID(strings.Repeat("a", 40))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	old := now.Add(-sendKeepAge - time.Hour)
	recent := now.Add(-time.Minute)

	store, home := newStore(t), spaceHome(t)
	space, held := createdSpace(t, store, home)
	tree, err := space.Worktree()
	if err != nil {
		t.Fatal(err)
	}

	// BeginSend enforces PR and Head presence for mergemain and absence for
	// every other command.
	for name, rec := range map[string]SendRecord{
		"mergemain without PR":   {Pane: "w1:p1", Input: InputCommand.String(), Kind: paneinput.CommandMergemain.Name(), Head: head},
		"mergemain without head": {Pane: "w1:p1", Input: InputCommand.String(), Kind: paneinput.CommandMergemain.Name(), PR: 42},
		"runplan with PR":        {Pane: "w1:p1", Input: InputCommand.String(), Kind: paneinput.CommandRunplan.Name(), PR: 42},
		"runplan with head":      {Pane: "w1:p1", Input: InputCommand.String(), Kind: paneinput.CommandRunplan.Name(), Head: head},
	} {
		if _, err := held.BeginSend(rec, now); !errors.Is(err, errRecord) {
			t.Errorf("BeginSend(%s) = %v, want errRecord", name, err)
		}
	}

	// CommitID text round-trip rejects invalid commit IDs.
	var bad CommitID
	if err := json.Unmarshal([]byte(`"not-a-commit"`), &bad); err == nil {
		t.Error("CommitID accepted invalid JSON text")
	}

	// 1. Old finished /mergemain send: must survive both cleanup and ClearRecords.
	mmID, err := held.BeginSend(SendRecord{
		Pane: "w1:p1", Input: InputCommand.String(), Command: "/mergemain 42",
		Agent: claudeCodeLabel, Model: "opus", Kind: paneinput.CommandMergemain.Name(), Arg: "42",
		PR: 42, Head: head,
	}, old)
	if err != nil {
		t.Fatal(err)
	}
	if err := held.EndSend(mmID, OutcomeSent.String(), "", StepCommand, old.Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	// Check JSON shape: /mergemain carries pr and head; another command omits both.
	mmRaw, err := os.ReadFile(filepath.Join(held.dir, sendPrefix+mmID+startSuffix))
	if err != nil {
		t.Fatal(err)
	}
	var mmJSON map[string]any
	if err := json.Unmarshal(mmRaw, &mmJSON); err != nil {
		t.Fatal(err)
	}
	if mmJSON["pr"] != float64(42) || mmJSON["head"] != head.String() {
		t.Errorf("mergemain start JSON = %s, want pr=42 and head=%s", mmRaw, head)
	}

	// 2. Old finished non-/mergemain send: must be removed by cleanup.
	oldOtherID, err := held.BeginSend(SendRecord{
		Pane: "w1:p1", Input: InputCommand.String(), Command: "/runplan 0001",
		Agent: claudeCodeLabel, Model: "opus", Kind: paneinput.CommandRunplan.Name(), Arg: "0001",
	}, old.Add(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if err := held.EndSend(oldOtherID, OutcomeNotSent.String(), "refused", StepUnknown, old.Add(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	otherRaw, err := os.ReadFile(filepath.Join(held.dir, sendPrefix+oldOtherID+startSuffix))
	if err != nil {
		t.Fatal(err)
	}
	var otherJSON map[string]any
	if err := json.Unmarshal(otherRaw, &otherJSON); err != nil {
		t.Fatal(err)
	}
	if _, hasPR := otherJSON["pr"]; hasPR {
		t.Errorf("non-mergemain start JSON has pr: %s", otherRaw)
	}
	if _, hasHead := otherJSON["head"]; hasHead {
		t.Errorf("non-mergemain start JSON has head: %s", otherRaw)
	}
	// EndSend with StepUnknown writes an explicit "none" step member.
	otherEndRaw, err := os.ReadFile(filepath.Join(held.dir, sendPrefix+oldOtherID+endSuffix))
	if err != nil {
		t.Fatal(err)
	}
	var otherEndJSON map[string]any
	if err := json.Unmarshal(otherEndRaw, &otherEndJSON); err != nil {
		t.Fatal(err)
	}
	if otherEndJSON["step"] != nameNone {
		t.Errorf("StepUnknown end JSON = %s, want step=%q", otherEndRaw, nameNone)
	}

	// 3. Old unreadable start record with its end: must survive both cleanup and ClearRecords.
	badID := fmt.Sprintf("%020d-0123456789abcdef", old.Add(4*time.Second).UnixNano())
	if _, err := privatefile.Create(filepath.Join(held.dir, sendPrefix+badID+startSuffix), []byte("{corrupt")); err != nil {
		t.Fatal(err)
	}
	if err := held.EndSend(badID, OutcomeSent.String(), "", StepCommand, old.Add(5*time.Second)); err != nil {
		t.Fatal(err)
	}

	// 4. Recent finished non-/mergemain send: survives cleanup, removed by ClearRecords.
	recentOtherID, err := held.BeginSend(SendRecord{
		Pane: "w1:p1", Input: InputCommand.String(), Command: "/mkplan 0001",
		Agent: claudeCodeLabel, Model: "opus", Kind: paneinput.CommandMkplan.Name(), Arg: "0001",
	}, recent)
	if err != nil {
		t.Fatal(err)
	}
	if err := held.EndSend(recentOtherID, OutcomeSent.String(), "", StepCommand, recent.Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	// 5. Unfinished /mergemain send: settled by Start, released with no step member.
	openMMID, err := held.BeginSend(SendRecord{
		Pane: "w1:p1", Input: InputCommand.String(), Command: "/mergemain 43",
		Agent: claudeCodeLabel, Model: "opus", Kind: paneinput.CommandMergemain.Name(), Arg: "43",
		PR: 43, Head: head,
	}, recent.Add(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}

	if err := held.KeepCreated(space, now); err != nil {
		t.Fatal(err)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}

	// Run Start (settle + cleanup).
	res, err := store.Start(context.Background(), herdrWith(t, liveAgent(ownerA())), ownerA(), now)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if res.CleanupError == nil {
		t.Error("Start.CleanupError = nil, want error for the unreadable start record")
	}
	if res.RemovedSends != 2 || res.Stopped != 1 {
		t.Errorf("Start = %+v, want RemovedSends=2 and Stopped=1", res)
	}

	records, err := store.Records(tree)
	if err != nil {
		t.Fatal(err)
	}
	starts, ends, err := records.sendFiles()
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(starts)
	wantAfterCleanup := []string{mmID, badID, recentOtherID, openMMID}
	slices.Sort(wantAfterCleanup)
	if !slices.Equal(starts, wantAfterCleanup) {
		t.Errorf("starts after cleanup = %v, want %v", starts, wantAfterCleanup)
	}
	if _, ok := ends[oldOtherID]; ok {
		t.Errorf("old non-mergemain end %s was not removed by cleanup", oldOtherID)
	}
	for _, id := range []string{mmID, badID, recentOtherID} {
		if _, ok := ends[id]; !ok {
			t.Errorf("end %s missing after cleanup", id)
		}
	}

	// Release writes an end record for openMMID WITHOUT a "step" JSON member.
	held, err = records.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	released, err := held.Release(now.Add(time.Minute))
	if err != nil || !released {
		t.Fatalf("Release = %v, %v; want true, nil", released, err)
	}
	relEndRaw, err := os.ReadFile(filepath.Join(held.dir, sendPrefix+openMMID+endSuffix))
	if err != nil {
		t.Fatal(err)
	}
	var relEndJSON map[string]any
	if err := json.Unmarshal(relEndRaw, &relEndJSON); err != nil {
		t.Fatal(err)
	}
	if _, hasStep := relEndJSON["step"]; hasStep {
		t.Errorf("Release end JSON has step member: %s", relEndRaw)
	}
	if relEnd, err := held.sendEnded(openMMID); err != nil || relEnd == nil || relEnd.Outcome != outcomeUnknown || relEnd.Step != nil {
		t.Errorf("sendEnded after Release = %+v, %v; want outcome=%q, Step=nil", relEnd, err, outcomeUnknown)
	}

	// Add an orphan end record and a detail record, then ClearRecords.
	orphanID := fmt.Sprintf("%020d-fedcba9876543210", recent.Add(3*time.Second).UnixNano())
	if err := held.EndSend(orphanID, OutcomeSent.String(), "", StepCommand, now); err != nil {
		t.Fatal(err)
	}
	if _, err := privatefile.Create(filepath.Join(held.dir, detailName(42, head.String())), []byte("{}")); err != nil {
		t.Fatal(err)
	}

	if err := held.ClearRecords(); err != nil {
		t.Fatalf("ClearRecords: %v", err)
	}
	starts, ends, err = held.sendFiles()
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(starts)
	wantAfterClear := []string{mmID, badID, openMMID}
	slices.Sort(wantAfterClear)
	if !slices.Equal(starts, wantAfterClear) {
		t.Errorf("starts after ClearRecords = %v, want %v", starts, wantAfterClear)
	}
	if len(ends) != len(wantAfterClear) {
		t.Errorf("ends after ClearRecords = %v, want only %v", ends, wantAfterClear)
	}
	for _, id := range wantAfterClear {
		if _, ok := ends[id]; !ok {
			t.Errorf("end %s missing after ClearRecords", id)
		}
	}
	if _, err := os.Stat(filepath.Join(held.dir, createdFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("created.json after ClearRecords: %v, want not exist", err)
	}
	if _, err := os.Stat(filepath.Join(held.dir, detailName(42, head.String()))); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("detail record after ClearRecords: %v, want not exist", err)
	}
}
