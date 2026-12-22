//go:build test

package decide

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	highModel    = "claude-opus-example"
	replySkipAll = `{"decision":"skip","criteria":[],"reason":""}`
	replyReview  = `{"decision":"request","criteria":[2],"reason":"r"}`
)

// replyFile writes a worker's reply to a new file and returns its path.
func replyFile(t *testing.T, reply string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "reply.json")
	if err := os.WriteFile(path, []byte(reply), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// requestCase is one run of request-decision against a branch.
type requestCase struct {
	originMain, head string
	model            string // highModel when empty
	plan             string
	side             string // light when empty
}

// decideRequest runs request-decision on reply and returns the two output
// lines and whether it wrote a diagnostic; the run must succeed.
func decideRequest(t *testing.T, f *repoFixture, c requestCase, reply string) (result, record string, diagnosed bool) {
	t.Helper()
	if c.model == "" {
		c.model = highModel
	}
	if c.side == "" {
		c.side = "light"
	}
	inv, stdout, stderr := f.inv(c.originMain, "review-records", "request-decision", "ran", replyFile(t, reply), c.model, c.head, c.plan, c.side)
	code, err := runWithErr(context.Background(), inv)
	if code != exitOK || err != nil {
		t.Fatalf("code=%d err=%v stderr=%q", code, err, stderr)
	}
	result, rest, _ := strings.Cut(stdout.String(), "\n")
	record, tail, ok := strings.Cut(rest, "\n")
	if !ok || tail != "" {
		t.Fatalf("stdout = %q, want two lines", stdout)
	}
	return result, record, stderr.Len() > 0
}

// wantRequestFailure runs request-decision with args, which must exit 1 with
// want, nothing on standard output, and a diagnostic.
func wantRequestFailure(t *testing.T, f *repoFixture, originMain string, args []string, want error) {
	t.Helper()
	inv, stdout, stderr := f.inv(originMain, append([]string{"review-records", "request-decision"}, args...)...)
	code, err := runWithErr(context.Background(), inv)
	if code != exitFail || !errors.Is(err, want) || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), reviewRecordsStderrPrefix) {
		t.Errorf("args %q: code=%d err=%v stdout=%q stderr=%q, want exit 1 with %v and no output", args, code, err, stdout, stderr, want)
	}
}

// unseenBranch returns a branch whose one commit no record covers.
func unseenBranch(t *testing.T) (f *repoFixture, mb, head string) {
	t.Helper()
	f, mb = setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
	f.write("work.txt", []byte("step 1\n"))
	return f, mb, f.commit("step 1")
}

// seenBranch returns a branch that holds only a commit without a change,
// which coverage counts as seen whatever PLAN and SIDE are.
func seenBranch(t *testing.T) (f *repoFixture, mb, head string) {
	t.Helper()
	f, mb = setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
	return f, mb, f.commit("nothing changed")
}

// uncountableBranch returns a branch whose seen commits cannot be counted: a
// seen-range line ends at a commit whose parent does not exist.
func uncountableBranch(t *testing.T) (f *repoFixture, mb, head string) {
	t.Helper()
	f, mb, _ = unseenBranch(t)
	tree := strings.TrimSpace(f.git("rev-parse", "HEAD^{tree}"))
	bad := f.writeObject("commit", []byte("tree "+tree+"\nparent "+strings.Repeat("1", hex40Len)+
		"\nauthor Octo User <octo@example.invalid> 0 +0000\ncommitter Octo User <octo@example.invalid> 0 +0000\n\ncorrupt\n"))
	return f, mb, f.commit("record\n\n" + seenLine(mb, bad))
}

// TestRequestDecisionTable checks both output lines for each row of the
// mapping table, and that an upper row wins where two could hold. The
// uncountable branch makes a count that ran write a diagnostic, so the rows on
// it also show that only a request without criterion 4 counts the commits.
func TestRequestDecisionTable(t *testing.T) {
	t.Parallel()
	unseen, unseenMB, unseenHead := unseenBranch(t)
	seen, seenMB, seenHead := seenBranch(t)
	bad, badMB, badHead := uncountableBranch(t)
	onUnseen := requestCase{originMain: unseenMB, head: unseenHead}
	onSeen := requestCase{originMain: seenMB, head: seenHead}
	onBad := requestCase{originMain: badMB, head: badHead}
	withModel := func(c requestCase, model string) requestCase {
		c.model = model
		return c
	}
	heavy := func(c requestCase) requestCase {
		c.side = "heavy"
		return c
	}
	for _, tt := range []struct {
		name   string
		f      *repoFixture
		c      requestCase
		reply  string
		result string
		// fields are the record line's parenthesized fields.
		fields string
		// diagnosed is whether a line on standard error is expected.
		diagnosed bool
	}{
		{"malformed", unseen, onUnseen, "request", "B malformed", "criteria: none; cause: malformed; model: claude-opus-example", false},
		{"request without criteria", unseen, onUnseen, `{"decision":"request","criteria":[],"reason":"r"}`, "B inconsistent", "criteria: none; cause: inconsistent; model: claude-opus-example", false},
		{"skip with a criterion", unseen, onUnseen, `{"decision":"skip","criteria":[2],"reason":"r"}`, "B inconsistent", "criteria: 2; cause: inconsistent; model: claude-opus-example", false},
		{"ask", unseen, onUnseen, `{"decision":"ask","criteria":[],"reason":"r"}`, "B ask", "criteria: none; cause: ask; model: claude-opus-example", false},
		{"criterion 4 on a seen branch", seen, onSeen, `{"decision":"request","criteria":[4,2],"reason":"r"}`, "A criterion-4", "criteria: 2,4; cause: criterion-4; model: claude-opus-example", false},
		{"repeated criterion 4", seen, onSeen, `{"decision":"request","criteria":[4,4],"reason":"r"}`, "A criterion-4", "criteria: 4,4; cause: criterion-4; model: claude-opus-example", false},
		{"request, seen", seen, onSeen, replyReview, "C seen", "criteria: 2; cause: seen; model: claude-opus-example", false},
		// The side of the PR alone never requests a review.
		{"request, seen, heavy side", seen, heavy(onSeen), replyReview, "C seen", "criteria: 2; cause: seen; model: claude-opus-example", false},
		{"skip, heavy side", unseen, heavy(onUnseen), replySkipAll, "C skip", "criteria: none; cause: skip; model: claude-opus-example", false},
		{"request, unseen, unsorted criteria", unseen, onUnseen, `{"decision":"request","criteria":[3,1],"reason":"r"}`, "A unseen", "criteria: 1,3; cause: unseen; model: claude-opus-example", false},
		{"request, the count fails", bad, onBad, replyReview, "A unseen", "criteria: 2; cause: unseen; model: claude-opus-example", true},

		{"a model of no role, and a malformed reply", unseen, withModel(onUnseen, "octo-model-1"), "request", "B not-run", "criteria: none; cause: not-run; model: none", true},
		{"a model of the cross-check role only", unseen, withModel(onUnseen, "claude-fable-example"), `{"decision":"request","criteria":[4],"reason":"r"}`, "B not-run", "criteria: none; cause: not-run; model: none", true},
		{"criterion 4 does not count", bad, onBad, `{"decision":"request","criteria":[4],"reason":"r"}`, "A criterion-4", "criteria: 4; cause: criterion-4; model: claude-opus-example", false},
		{"skip, which does not count", bad, onBad, replySkipAll, "C skip", "criteria: none; cause: skip; model: claude-opus-example", false},
		{"ask with a criterion does not count", bad, onBad, `{"decision":"ask","criteria":[2],"reason":"r"}`, "B ask", "criteria: 2; cause: ask; model: claude-opus-example", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result, record, diagnosed := decideRequest(t, tt.f, tt.c, tt.reply)
			want := ManualReviewDecisionPrefix + tt.result[:1] + " " + tt.c.originMain[:12] + ".." + tt.c.head[:12] + " (" + tt.fields + ")"
			if result != tt.result || record != want {
				t.Errorf("got %q and %q, want %q and %q", result, record, tt.result, want)
			}
			if diagnosed != tt.diagnosed {
				t.Errorf("diagnostic written: %v, want %v", diagnosed, tt.diagnosed)
			}
		})
	}

	t.Run("the worker did not run", func(t *testing.T) {
		t.Parallel()
		inv, stdout, stderr := unseen.inv(unseenMB, "review-records", "request-decision", "not-run", "", "none", unseenHead, "", "heavy")
		code, err := runWithErr(context.Background(), inv)
		want := "B not-run\n" + ManualReviewDecisionPrefix + "B " + unseenMB[:12] + ".." + unseenHead[:12] + " (criteria: none; cause: not-run; model: none)\n"
		if code != exitOK || err != nil || stdout.String() != want {
			t.Errorf("code=%d err=%v stdout=%q stderr=%q, want %q", code, err, stdout, stderr, want)
		}
	})
}

// TestRequestDecisionCountsBySideAndPlan checks that SIDE and PLAN reach the
// count: an Opus cross-check record covers a commit on the light side only,
// and a checkbox-only commit is seen only with the plan.
func TestRequestDecisionCountsBySideAndPlan(t *testing.T) {
	t.Parallel()
	recorded, recordedMB, c1 := unseenBranch(t)
	recordedHead := recorded.commit("record\n\nCross-check review: run " + recordedMB[:12] + ".." + c1[:12] +
		" (model claude-opus-example; fixed 0, rejected 0, deferred 0, unclear 0, invalid 0; 1s, tokens 1)")
	checked, checkedMB := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
	checked.write(testPlanPath, readTestdata(t, "markers_high_created.md"))
	checkedHead := checked.commit("mark the PR created")
	for _, tt := range []struct {
		name string
		f    *repoFixture
		c    requestCase
		want string
	}{
		{"no record", recorded, requestCase{originMain: recordedMB, head: c1}, "A unseen"},
		{"light", recorded, requestCase{originMain: recordedMB, head: recordedHead}, "C seen"},
		{"heavy", recorded, requestCase{originMain: recordedMB, head: recordedHead, side: "heavy"}, "A unseen"},
		{"with the plan", checked, requestCase{originMain: checkedMB, head: checkedHead, plan: testPlanPath}, "C seen"},
		{"without the plan", checked, requestCase{originMain: checkedMB, head: checkedHead}, "A unseen"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if result, _, _ := decideRequest(t, tt.f, tt.c, replyReview); result != tt.want {
				t.Errorf("got %q, want %q", result, tt.want)
			}
		})
	}
}

// TestRequestDecisionRecordStartsAtMergeBase checks that the record line's
// START is the merge-base, not origin/main, which here is a child of it.
func TestRequestDecisionRecordStartsAtMergeBase(t *testing.T) {
	t.Parallel()
	f, mb, head := unseenBranch(t)
	f.git("switch", "-q", "--detach", mb)
	f.write("main.txt", []byte("main\n"))
	originMain := f.commit("main moves on")
	_, record, _ := decideRequest(t, f, requestCase{originMain: originMain, head: head}, replySkipAll)
	if want := ManualReviewDecisionPrefix + "C " + mb[:12] + ".." + head[:12] + " "; !strings.HasPrefix(record, want) {
		t.Errorf("record line %q, want prefix %q", record, want)
	}
}

// TestParseWorkerReply checks the accepted form. Each malformed reply breaks
// one rule only.
func TestParseWorkerReply(t *testing.T) {
	t.Parallel()
	for _, reply := range []string{
		replySkipAll,
		" {\"reason\": \"\\u3042\", \"criteria\": [5, 1, 5], \"decision\": \"request\"}\n",
	} {
		if _, err := parseWorkerReply([]byte(reply)); err != nil {
			t.Errorf("parseWorkerReply(%q) = %v, want accepted", reply, err)
		}
	}
	for name, reply := range map[string]string{
		"no decision":               `{"criteria":[],"reason":""}`,
		"no criteria":               `{"decision":"ask","reason":""}`,
		"no reason":                 `{"decision":"ask","criteria":[]}`,
		"an unknown decision":       `{"decision":"Skip","criteria":[],"reason":""}`,
		"criteria not an array":     `{"decision":"request","criteria":4,"reason":""}`,
		"null criteria":             `{"decision":"skip","criteria":null,"reason":""}`,
		"criterion 0":               `{"decision":"request","criteria":[0],"reason":""}`,
		"criterion 6":               `{"decision":"request","criteria":[6],"reason":""}`,
		"a string criterion":        `{"decision":"request","criteria":["4"],"reason":""}`,
		"a fractional criterion":    `{"decision":"request","criteria":[4.0],"reason":""}`,
		"reason not a string":       `{"decision":"ask","criteria":[],"reason":1}`,
		"null reason":               `{"decision":"ask","criteria":[],"reason":null}`,
		"another member":            `{"decision":"ask","criteria":[],"reason":"","model":"x"}`,
		"a repeated member":         `{"decision":"skip","decision":"ask","criteria":[],"reason":""}`,
		"text after the object":     replySkipAll + " done",
		"a fence around the object": "```json\n" + replySkipAll + "\n```",
	} {
		if _, err := parseWorkerReply([]byte(reply)); !errors.Is(err, errReplyForm) {
			t.Errorf("%s: parseWorkerReply = %v, want errReplyForm", name, err)
		}
	}
}

// TestRequestDecisionReplySize checks the size limit: a reply of the limit's
// size is read, and one byte more is malformed.
func TestRequestDecisionReplySize(t *testing.T) {
	t.Parallel()
	f, mb, head := unseenBranch(t)
	fits := replySkipAll + strings.Repeat(" ", requestReplyMax-len(replySkipAll))
	for reply, want := range map[string]string{fits: "C skip", fits + " ": "B malformed"} {
		if result, _, _ := decideRequest(t, f, requestCase{originMain: mb, head: head}, reply); result != want {
			t.Errorf("%d bytes: got %q, want %q", len(reply), result, want)
		}
	}
}

// TestRequestDecisionRelativeReply checks that a relative REPLY is read from
// the caller's working directory.
func TestRequestDecisionRelativeReply(t *testing.T) {
	t.Parallel()
	f, mb, head := unseenBranch(t)
	f.write("reply.json", []byte(replySkipAll))
	inv, stdout, stderr := f.inv(mb, "review-records", "request-decision", "ran", "reply.json", highModel, head, "", "light")
	code, err := runWithErr(context.Background(), inv)
	if code != exitOK || err != nil || !strings.HasPrefix(stdout.String(), "C skip\n") {
		t.Errorf("code=%d err=%v stdout=%q stderr=%q, want C skip", code, err, stdout, stderr)
	}
}

// TestRequestDecisionRemovesMergeState checks that nothing is left in TMPDIR
// after the count computed a merge again.
func TestRequestDecisionRemovesMergeState(t *testing.T) {
	t.Parallel()
	f, mb, _ := unseenBranch(t)
	f.git("switch", "-q", "--detach", mb)
	f.write("main.txt", []byte("main\n"))
	originMain := f.commit("main moves on")
	f.git("switch", "-q", "feature")
	f.git("merge", "-q", "--no-ff", "-m", "take in main", originMain)
	head := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	if result, _, _ := decideRequest(t, f, requestCase{originMain: originMain, head: head}, replyReview); result != "A unseen" {
		t.Errorf("got %q, want A unseen", result)
	}
	left, err := os.ReadDir(f.tmp)
	if err != nil || len(left) != 0 {
		t.Errorf("TMPDIR holds %v (%v), want nothing", left, err)
	}
}

// TestRequestDecisionFailures checks that a failure before the count prints
// nothing, whether the reply would count the commits or the worker did not
// run.
func TestRequestDecisionFailures(t *testing.T) {
	t.Parallel()
	f, mb, head := unseenBranch(t)
	unrelated := f.writeObject("commit", collisionCommit(1))
	f.git("switch", "-q", "--detach", mb)
	f.git("rm", "-q", contextDocRepoPath)
	noContext := f.commit("drop _context.md")
	reply := replyFile(t, replyReview)
	for _, worker := range [][]string{{"ran", reply, highModel}, {"not-run", "", "none"}} {
		for _, tt := range []struct {
			name             string
			originMain       string
			head, plan, side string
			want             error
		}{
			{"empty SIDE", mb, head, "", "", errUsage},
			{"SIDE medium", mb, head, "", "medium", errUsage},
			{"abbreviated HEAD", mb, head[:12], "", "light", errUsage},
			{"PLAN not a plan's path", mb, head, "work.txt", "light", errUsage},
			{"no merge-base", mb, unrelated, "", "light", errGit},
			{"no _context.md", noContext, head, "", "light", errContextDoc},
		} {
			t.Run(worker[0]+"/"+tt.name, func(t *testing.T) {
				t.Parallel()
				wantRequestFailure(t, f, tt.originMain, append(append([]string{}, worker...), tt.head, tt.plan, tt.side), tt.want)
			})
		}
	}
}

// TestRequestDecisionArguments checks the combinations of WORKER, REPLY, and
// MODEL, and a REPLY that cannot be read.
func TestRequestDecisionArguments(t *testing.T) {
	t.Parallel()
	f, mb, head := unseenBranch(t)
	reply := replyFile(t, replySkipAll)
	fifo := filepath.Join(t.TempDir(), "fifo")
	mkfifo(t, fifo)
	for _, tt := range []struct {
		worker, reply, model string
		want                 error
	}{
		{"", reply, highModel, errUsage},
		{"Ran", reply, highModel, errUsage},
		{"ran", "", highModel, errUsage},
		{"ran", reply, "none", errUsage},
		{"ran", reply, "", errUsage},
		{"not-run", reply, "none", errUsage},
		{"not-run", "", highModel, errUsage},
		{"not-run", "", "", errUsage},
		{"ran", reply, "claude opus", errUsage},
		{"ran", reply, "claude-opus-x;", errUsage},
		{"ran", reply, "claude-opus-x)", errUsage},
		{"ran", reply, "claude-opus-x(", errUsage},
		{"ran", reply, "claude-opus-x,", errUsage},
		{"ran", reply, "claude-opus-x\x7f", errUsage},
		{"ran", reply, "claude-opus-x\nB", errUsage},
		{"ran", reply, "claude-opus-\u00e9", errUsage},
		{"ran", filepath.Join(t.TempDir(), "absent.json"), highModel, errRequestReply},
		{"ran", t.TempDir(), highModel, errRequestReply},
		{"ran", fifo, highModel, errRequestReply},
	} {
		wantRequestFailure(t, f, mb, []string{tt.worker, tt.reply, tt.model, head, "", "light"}, tt.want)
	}
	wantRequestFailure(t, f, mb, []string{"ran", reply, highModel, head, ""}, errUsage)
}

// closeFailingBatch is an object batch whose close always fails.
type closeFailingBatch struct{ objectBatch }

func (b closeFailingBatch) close() error {
	_ = b.objectBatch.close()
	return errClosed
}

// TestRequestDecisionCloseFailure checks that a failure to close the object
// batch fails the mode, whether or not the commits were counted, but after a
// failed count, which has already decided the result, only adds a diagnostic.
func TestRequestDecisionCloseFailure(t *testing.T) {
	t.Parallel()
	seen, seenMB, seenHead := seenBranch(t)
	bad, badMB, badHead := uncountableBranch(t)
	for _, tt := range []struct {
		name     string
		f        *repoFixture
		mb, head string
		reply    string
		code     int
		result   string
		// diagnostics is how many the run writes on standard error; one may
		// hold several lines of git output.
		diagnostics int
	}{
		{"the count worked", seen, seenMB, seenHead, replyReview, exitFail, "", 1},
		{"nothing was counted", seen, seenMB, seenHead, replySkipAll, exitFail, "", 1},
		{"the count failed", bad, badMB, badHead, replyReview, exitOK, "A unseen", 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			inv, stdout, stderr := tt.f.inv(tt.mb, "review-records", "request-decision", "ran", replyFile(t, tt.reply), highModel, tt.head, "", "light")
			start := inv.startBatch
			inv.startBatch = func(ctx context.Context, dir string, env, args []string) (objectBatch, error) {
				b, err := start(ctx, dir, env, args)
				if err != nil {
					return nil, err
				}
				return closeFailingBatch{b}, nil
			}
			code, err := runWithErr(context.Background(), inv)
			result, _, _ := strings.Cut(stdout.String(), "\n")
			if code != tt.code || errors.Is(err, errClosed) != (tt.code == exitFail) || result != tt.result || strings.Count(stderr.String(), reviewRecordsStderrPrefix) != tt.diagnostics {
				t.Errorf("code=%d err=%v stdout=%q stderr=%q, want code %d, result %q, and %d diagnostics", code, err, stdout, stderr, tt.code, tt.result, tt.diagnostics)
			}
		})
	}
}
