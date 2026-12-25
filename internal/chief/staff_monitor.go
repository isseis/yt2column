package chief

import (
	"context"
	"sync"
	"time"

	"github.com/isseis/yt2column/internal/fixprguard"
	"github.com/isseis/yt2column/internal/fixprroute"
	"github.com/isseis/yt2column/internal/ghci"
)

// This file reads the PR's state, its unresolved review threads, and its CI
// while staff waits, for the screen only. It gives the values to the display
// and to nothing else, so no decision of the workflow can depend on them.

// The interval between two reads of one item, and the limit of one read. A
// read that is still running delays the next one of the same item.
const (
	staffMonitorEvery = 30 * time.Second
	staffMonitorLimit = 30 * time.Second
)

// staffMonitor holds what the three reads share. Each read updates its own
// fields of status.
type staffMonitor struct {
	cmds  Commands
	dir   string
	pr    fixprguard.PRNumber
	prURL string
	sink  staffStatusSink

	mu     sync.Mutex
	status staffStatus
}

// statusRead reads one item and returns how it changes the status. A read that
// failed sets its item unknown, so no earlier value stays.
type statusRead func(ctx context.Context) (set func(*staffStatus))

// startStaffMonitor starts the reads of pr, whose URL is prURL, in the
// worktree dir, and returns the function that stops them. Contract: sink gets
// the status, all unknown, before the first read; stop waits for the reads to
// end, then removes the status, and no value read reaches sink after that.
// Calling stop again does nothing.
func startStaffMonitor(ctx context.Context, cmds Commands, dir string, pr fixprguard.PRNumber, prURL string, sink staffStatusSink) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	m := &staffMonitor{cmds: cmds, dir: dir, pr: pr, prURL: prURL, sink: sink}
	m.publish(func(*staffStatus) {})
	var wg sync.WaitGroup
	for _, read := range []statusRead{m.readPRState, m.readThreads, m.readCI} {
		wg.Go(func() { m.repeat(ctx, read) })
	}
	return sync.OnceFunc(func() {
		cancel()
		wg.Wait()
		sink.showStatus(nil)
	})
}

// repeat runs read now and every staffMonitorEvery until ctx ends.
func (m *staffMonitor) repeat(ctx context.Context, read statusRead) {
	ticker := time.NewTicker(staffMonitorEvery)
	defer ticker.Stop()
	for {
		callCtx, cancel := context.WithTimeout(ctx, staffMonitorLimit)
		set := read(callCtx)
		cancel()
		if ctx.Err() != nil {
			return
		}
		m.publish(set)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// publish applies set and gives the sink the whole status. The lock is held
// while the sink takes it, so the sink sees the changes in order.
func (m *staffMonitor) publish(set func(*staffStatus)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	set(&m.status)
	s := m.status
	m.sink.showStatus(&s)
}

func (m *staffMonitor) readPRState(ctx context.Context) func(*staffStatus) {
	state := PRStateUnknown
	if out, err := m.cmds.gh(ctx, m.dir, "pr", "view", m.pr.String(), "--json", staffPRFields); err == nil {
		if v, err := parseStaffPRView(out, prNumberInt(m.pr)); err == nil {
			state = v.State
		}
	}
	return func(s *staffStatus) { s.pr = state }
}

func (m *staffMonitor) readThreads(ctx context.Context) func(*staffStatus) {
	n, err := NewGitReader(m.cmds).readUnresolvedThreadsWithin(ctx, staffMonitorLimit, m.dir, m.pr)
	read := err == nil
	return func(s *staffStatus) { s.threads, s.threadsRead = n, read }
}

func (m *staffMonitor) readCI(ctx context.Context) func(*staffStatus) {
	ci := staffCIUnknown
	number := prNumberInt(m.pr)
	if owner, repo, ok := fixprroute.PRURLRepository(m.prURL, number); ok {
		res, err := ghci.ReadPR(ctx, m.cmds.ghRunner(m.dir), ghci.Request{Owner: owner, Repo: repo, PRNumber: number})
		if err == nil {
			ci = staffCIOf(res)
		}
	}
	return func(s *staffStatus) { s.ci = ci }
}

// staffCIOf maps a result of ghci to what the screen shows. A status or
// conclusion GitHub does not list makes the state unknown, whatever state ghci
// decided from it.
func staffCIOf(r ghci.Result) staffCIState {
	if r.UnknownValue {
		return staffCIUnknown
	}
	switch r.State {
	case ghci.StatePassed:
		return staffCIPassed
	case ghci.StateFailed:
		return staffCIFailed
	case ghci.StatePending:
		// ghci gives no check at all as pending with no suite.
		if r.Suites == 0 {
			return staffCINoChecks
		}
		return staffCIRunning
	default:
		return staffCIUnknown
	}
}
