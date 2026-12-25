//go:build test

package chief

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/isseis/yt2column/internal/ghci"
)

const (
	monitorTestURL = "https://github.com/octo-org/yt2column/pull/41"
	monitorTestCI  = `{"data":{"repository":{"pullRequest":{"headRefOid":"0123456789abcdef0123456789abcdef01234567","commits":{"nodes":[{"commit":{"oid":"0123456789abcdef0123456789abcdef01234567","checkSuites":{"pageInfo":{"hasNextPage":false},"nodes":[]}}}]}}}}}`
	monitorTestPR  = `{"number":41,"url":"` + monitorTestURL + `","state":"OPEN","baseRefName":"main",` +
		`"headRefOid":"0123456789abcdef0123456789abcdef01234567","headRefName":"b","isCrossRepository":false,"mergeable":"MERGEABLE"}`
	monitorTestDir = "/repo"
)

// statusLog keeps every status a monitor gives, nil for a removal.
type statusLog struct {
	mu  sync.Mutex
	got []*staffStatus
}

func (l *statusLog) showStatus(s *staffStatus) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.got = append(l.got, s)
}

func (l *statusLog) all() []*staffStatus {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.got)
}

func (l *statusLog) last(t *testing.T) staffStatus {
	t.Helper()
	got := l.all()
	if len(got) == 0 || got[len(got)-1] == nil {
		t.Fatal("no status shown")
	}
	return *got[len(got)-1]
}

func monitorPRLine() string {
	return ghProgram + " pr view 41 --json " + staffPRFields
}

func monitorThreadsLine(t *testing.T) string {
	t.Helper()
	return ghProgram + " " + strings.Join(threadsArgs(prNumber(t, "41"), ""), " ")
}

func monitorCILine() string {
	return ghProgram + " " + strings.Join(ciReadArgs("octo-org", "yt2column", 41), " ")
}

// monitorRecorder answers every read: an open PR, one unresolved thread, and
// no check.
func monitorRecorder(t *testing.T) *recorder {
	t.Helper()
	r := newRecorder(t)
	r.reply(monitorPRLine(), []byte(monitorTestPR))
	r.reply(monitorThreadsLine(t), []byte(threadsAnswer(`[{"isResolved":false}]`, `{"hasNextPage":false,"endCursor":null}`)))
	r.reply(monitorCILine(), []byte(monitorTestCI))
	return r
}

func startTestMonitor(t *testing.T, r *recorder, log *statusLog) (stop func()) {
	t.Helper()
	return startStaffMonitor(t.Context(), r.commands(nil), monitorTestDir, prNumber(t, "41"), monitorTestURL, log)
}

func callsOf(r *recorder, line string) []recordedCall {
	var out []recordedCall
	for _, c := range r.recorded() {
		if c.line() == line {
			out = append(out, c)
		}
	}
	return out
}

// TestStaffMonitor reads three items at once, again every interval, with a
// limit, and shows each one or "unknown".
func TestStaffMonitor(t *testing.T) {
	t.Parallel()
	t.Run("reads and repeats", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			r, log := monitorRecorder(t), &statusLog{}
			stop := startTestMonitor(t, r, log)
			defer stop()
			synctest.Wait()
			if first := log.all()[0]; first == nil || *first != (staffStatus{}) {
				t.Errorf("before a read: %+v, want all unknown", first)
			}
			want := staffStatus{pr: PRStateOpen, threads: 1, threadsRead: true, ci: staffCINoChecks}
			if got := log.last(t); got != want {
				t.Errorf("status %+v, want %+v", got, want)
			}
			time.Sleep(staffMonitorEvery - time.Second)
			synctest.Wait()
			lines := []string{monitorPRLine(), monitorThreadsLine(t), monitorCILine()}
			for _, line := range lines {
				if n := len(callsOf(r, line)); n != 1 {
					t.Errorf("%d reads before the interval of %q", n, line)
				}
			}
			time.Sleep(time.Second)
			synctest.Wait()
			for _, line := range lines {
				calls := callsOf(r, line)
				if len(calls) != 2 {
					t.Fatalf("%d reads after the interval of %q", len(calls), line)
				}
				for _, c := range calls {
					if c.limit <= 0 || c.limit > staffMonitorLimit || c.dir != monitorTestDir {
						t.Errorf("limit %v, directory %q", c.limit, c.dir)
					}
				}
			}
		})
	})
	t.Run("one failure", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			r, log := monitorRecorder(t), &statusLog{}
			stop := startTestMonitor(t, r, log)
			defer stop()
			synctest.Wait()
			r.fail(monitorThreadsLine(t), errNoReply)
			time.Sleep(staffMonitorEvery)
			synctest.Wait()
			want := staffStatus{pr: PRStateOpen, ci: staffCINoChecks}
			if got := log.last(t); got != want {
				t.Errorf("status %+v, want only the threads unknown and no earlier count", got)
			}
		})
	})
	t.Run("another URL", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			r, log := monitorRecorder(t), &statusLog{}
			stop := startStaffMonitor(t.Context(), r.commands(nil), monitorTestDir, prNumber(t, "41"), monitorTestURL+"0", log)
			defer stop()
			synctest.Wait()
			if got := log.last(t); got.ci != staffCIUnknown {
				t.Errorf("CI %v of another PR's URL", got.ci)
			}
			if n := len(callsOf(r, monitorCILine())); n != 0 {
				t.Errorf("%d CI reads for a URL of another PR", n)
			}
		})
	})
	t.Run("a slow read is not overlapped", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			r, log := monitorRecorder(t), &statusLog{}
			release := make(chan struct{})
			r.replyFunc(monitorPRLine(), func() reply {
				<-release
				return reply{out: []byte(monitorTestPR)}
			})
			stop := startTestMonitor(t, r, log)
			synctest.Wait()
			time.Sleep(3 * staffMonitorEvery)
			synctest.Wait()
			if n := len(callsOf(r, monitorPRLine())); n != 1 {
				t.Errorf("%d reads while one runs", n)
			}
			// The others went on.
			if n := len(callsOf(r, monitorCILine())); n < 3 {
				t.Errorf("%d CI reads, want one each interval", n)
			}

			// Stop while the read runs: its result does not reach the sink.
			stopped := make(chan struct{})
			go func() { stop(); close(stopped) }()
			synctest.Wait()
			before := len(log.all())
			close(release)
			<-stopped
			after := log.all()[before:]
			if len(after) != 1 || after[0] != nil {
				t.Errorf("after stop the sink got %v, want only the removal", after)
			}
			time.Sleep(2 * staffMonitorEvery)
			stop()
			if n := len(log.all()); n != before+1 {
				t.Errorf("%d statuses after stop", n-before)
			}
		})
	})
}

// TestStaffCIOf shows each result of ghci as one of the five states.
func TestStaffCIOf(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		result ghci.Result
		want   staffCIState
	}{
		"passed":        {ghci.Result{State: ghci.StatePassed, Suites: 1}, staffCIPassed},
		"failed":        {ghci.Result{State: ghci.StateFailed, Suites: 1}, staffCIFailed},
		"running":       {ghci.Result{State: ghci.StatePending, Suites: 1}, staffCIRunning},
		"no checks":     {ghci.Result{State: ghci.StatePending}, staffCINoChecks},
		"unreadable":    {ghci.Result{State: ghci.StateUnreadable}, staffCIUnknown},
		"unknown value": {ghci.Result{State: ghci.StateFailed, Suites: 1, UnknownValue: true}, staffCIUnknown},
	} {
		if got := staffCIOf(tc.result); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}
