//go:build test

package decide

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/modelpattern"
)

// The review-records cases the tables of internal/devscripts/review_records_test.go
// do not reach: those tables run every mode through decide.Run, so these
// cases cover only what they hold no input for.

// setupReviewRecordsRepo commits the plan and _context.md on main, points
// refs/remotes/origin/main at it, and switches to the branch feature.
func setupReviewRecordsRepo(t *testing.T, plan []byte) (*repoFixture, string) {
	t.Helper()
	f := newRepoFixture(t)
	f.write(contextDocRepoPath, []byte(minimalValidContext))
	f.write(testPlanPath, plan)
	f.write("work.txt", []byte("base\n"))
	mb := f.commit("init")
	f.git("update-ref", "refs/remotes/origin/main", mb)
	f.git("switch", "-q", "-c", "feature")
	return f, mb
}

// seenLine is a seen-range line for start..end.
func seenLine(start, end string) string {
	return "Local CLI reviewed: " + start[:12] + ".." + end[:12] + " (coderabbit)"
}

func TestReviewRecordsOriginMainFixedWhenRefMoves(t *testing.T) {
	t.Parallel()

	// refs/remotes/origin/main is moved to HEAD, which would leave no commit
	// to judge (ALL) if the subcommand read the ref again; with OriginMain
	// fixed at the merge-base, the unseen commit is listed.
	f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
	f.write("work.txt", []byte("step 1\n"))
	c1 := f.commit("step 1")
	f.git("update-ref", "refs/remotes/origin/main", c1)

	inv, stdout, stderr := f.inv(mb, "review-records", "coverage", "none", c1)
	code, err := runWithErr(context.Background(), inv)
	if want := "PARTIAL 1\n" + c1[:12] + " step 1\n"; code != exitOK || err != nil || stdout.String() != want {
		t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want %q", code, err, stdout.String(), stderr.String(), want)
	}
}

// TestReviewRecordsCrossCheckReadsContextFromOriginMain checks that the
// cross-check mode reads _context.md from OriginMain: the ref is moved to a
// commit of main whose _context.md is removed, which would fail the mode if
// the ref were read again.
func TestReviewRecordsCrossCheckReadsContextFromOriginMain(t *testing.T) {
	t.Parallel()
	f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
	f.write("work.txt", []byte("step 1\n"))
	c1 := f.commit("step 1")
	f.git("switch", "-q", "--detach", mb)
	f.git("rm", "-q", contextDocRepoPath)
	broken := f.commit("drop _context.md")
	f.git("switch", "-q", "feature")
	f.git("update-ref", "refs/remotes/origin/main", broken)

	inv, stdout, stderr := f.inv(mb, "review-records", "cross-check", "launch", c1, testPlanPath)
	code, err := runWithErr(context.Background(), inv)
	if want := "MISSING " + mb + "\n"; code != exitOK || err != nil || stdout.String() != want {
		t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want %q", code, err, stdout.String(), stderr.String(), want)
	}
}

// TestReviewRecordsCoverageReadsContextFromOriginMain checks that coverage
// reads the cross-check patterns from OriginMain's _context.md: the ref is
// moved to a commit of main whose _context.md is removed, and the branch
// replaces _context.md with one that has no Harness model mapping table, so
// reading either would fail the mode instead of counting the run record.
func TestReviewRecordsCoverageReadsContextFromOriginMain(t *testing.T) {
	t.Parallel()
	f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
	f.write("work.txt", []byte("step 1\n"))
	f.write(contextDocRepoPath, []byte("no table\n"))
	c1 := f.commit("step 1")
	f.commit("record\n\nCross-check review: run " + mb[:12] + ".." + c1[:12] +
		" (model claude-fable-example; fixed 0, rejected 0, deferred 0, unclear 0, invalid 0; 1s, tokens 1)")
	head := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	f.git("switch", "-q", "--detach", mb)
	f.git("rm", "-q", contextDocRepoPath)
	broken := f.commit("drop _context.md")
	f.git("switch", "-q", "feature")
	f.git("update-ref", "refs/remotes/origin/main", broken)

	inv, stdout, stderr := f.inv(mb, "review-records", "coverage", "none", head)
	code, err := runWithErr(context.Background(), inv)
	if code != exitOK || err != nil || stdout.String() != "ALL\n" {
		t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want ALL", code, err, stdout.String(), stderr.String())
	}
}

func TestReviewRecordsRawBytes(t *testing.T) {
	t.Parallel()

	longLine := bytes.Repeat([]byte("x"), 70*1024)
	invalid := []byte("\xff\xfe")

	t.Run("seen line ending in CR does not count", func(t *testing.T) {
		t.Parallel()
		f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
		f.write("work.txt", []byte("step 1\n"))
		c1 := f.commit("step 1")
		f.commitBytes([]byte("record\n\n" + seenLine(mb, c1) + "\r\n"))
		head := strings.TrimSpace(f.git("rev-parse", "HEAD"))

		inv, stdout, stderr := f.inv(mb, "review-records", "coverage", "none", head)
		code, err := runWithErr(context.Background(), inv)
		if want := "PARTIAL 1\n" + c1[:12] + " step 1\n"; code != exitOK || err != nil || stdout.String() != want {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want %q", code, err, stdout.String(), stderr.String(), want)
		}
	})

	t.Run("seen line after invalid UTF-8 and over-64KiB lines counts", func(t *testing.T) {
		t.Parallel()
		f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
		f.write("work.txt", []byte("step 1\n"))
		c1 := f.commit("step 1")
		var msg bytes.Buffer
		msg.WriteString("record\n\n")
		msg.Write(longLine)
		msg.WriteByte('\n')
		msg.Write(invalid)
		msg.WriteString("\n" + seenLine(mb, c1) + "\n")
		f.commitBytes(msg.Bytes())
		if raw := f.git("cat-file", "commit", "HEAD"); !strings.Contains(raw, string(invalid)) {
			t.Fatal("the commit object did not keep the invalid UTF-8 bytes, so the case checks nothing")
		}
		head := strings.TrimSpace(f.git("rev-parse", "HEAD"))

		inv, stdout, stderr := f.inv(mb, "review-records", "coverage", "none", head)
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || err != nil || stdout.String() != "ALL\n" {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want ALL", code, err, stdout.String(), stderr.String())
		}
	})

	t.Run("checkbox commit in a plan with invalid UTF-8 and an over-64KiB line", func(t *testing.T) {
		t.Parallel()
		suffix := append(append(append([]byte("\n"), longLine...), '\n'), invalid...)
		suffix = append(suffix, '\n')
		before := append(readTestdata(t, "markers_high.md"), suffix...)
		after := append(readTestdata(t, "markers_high_created.md"), suffix...)
		f, mb := setupReviewRecordsRepo(t, before)
		f.write(testPlanPath, after)
		head := f.commit("mark the PR created")

		inv, stdout, stderr := f.inv(mb, "review-records", "coverage", "none", head, testPlanPath)
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || err != nil || stdout.String() != "ALL\n" {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want ALL", code, err, stdout.String(), stderr.String())
		}
	})
}

// TestReviewRecordsGitExit128IsContractFailure checks that a git step that
// fails while a record line is checked fails the mode instead of reading as
// a failed check. A seen line whose END is a commit with a missing parent
// makes git merge-base --is-ancestor exit 128, and decide fails closed instead
// of ignoring the line and listing the commit as unseen.
func TestReviewRecordsGitExit128IsContractFailure(t *testing.T) {
	t.Parallel()
	f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
	f.write("work.txt", []byte("step 1\n"))
	f.commit("step 1")
	tree := strings.TrimSpace(f.git("rev-parse", "HEAD^{tree}"))
	corrupt := filepath.Join(t.TempDir(), "corrupt")
	object := "tree " + tree + "\nparent " + strings.Repeat("1", hex40Len) +
		"\nauthor Octo User <octo@example.invalid> 0 +0000\ncommitter Octo User <octo@example.invalid> 0 +0000\n\ncorrupt\n"
	if err := os.WriteFile(corrupt, []byte(object), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := strings.TrimSpace(f.git("hash-object", "-t", "commit", "-w", "--literally", corrupt))
	f.commit("record\n\n" + seenLine(mb, bad))
	head := strings.TrimSpace(f.git("rev-parse", "HEAD"))

	inv, stdout, stderr := f.inv(mb, "review-records", "coverage", "none", head)
	code, err := runWithErr(context.Background(), inv)
	if code != exitFail || !errors.Is(err, errGit) || stdout.String() != "PARTIAL\n" || stderr.Len() == 0 {
		t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want exit 1, PARTIAL alone, errGit", code, err, stdout.String(), stderr.String())
	}
}

// TestReviewRecordsPartialCloneNoFetch checks that a blob a partial clone
// lacks is not fetched: the plan of a checkbox commit cannot be read, so the
// mode fails closed, while plain git fetches the blob from the reachable
// remote. GIT_NO_LAZY_FETCH=1 and the empty GIT_ALLOW_PROTOCOL= each block
// the fetch, so the test fails only when both are dropped.
func TestReviewRecordsPartialCloneNoFetch(t *testing.T) {
	t.Parallel()
	origin, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
	origin.write(testPlanPath, readTestdata(t, "markers_high_created.md"))
	head := origin.commit("mark the PR created")

	bare := filepath.Join(t.TempDir(), "origin.git")
	origin.git("clone", "-q", "--bare", origin.dir, bare)
	origin.git("-C", bare, "config", "uploadpack.allowFilter", "true")
	clone := filepath.Join(t.TempDir(), "clone")
	origin.git("clone", "-q", "--filter=blob:none", "--no-checkout", "-b", "feature", "file://"+bare, clone)
	// coverage reads _context.md before the plan, so plain git fetches that
	// blob first, leaving the plan's blob the one the clone lacks.
	origin.git("-C", clone, "cat-file", "blob", mb+":"+contextDocRepoPath)

	inv, stdout, stderr := origin.inv(mb, "review-records", "coverage", "none", head, testPlanPath)
	inv.Dir = clone
	code, err := runWithErr(context.Background(), inv)
	if code != exitFail || !errors.Is(err, errGit) || stdout.String() != "PARTIAL\n" || stderr.Len() == 0 {
		t.Errorf("partial clone without the plan blob: code=%d err=%v stdout=%q stderr=%q, want exit 1, PARTIAL alone, errGit",
			code, err, stdout.String(), stderr.String())
	}
	if got := origin.git("-C", clone, "cat-file", "blob", head+":"+testPlanPath); !strings.Contains(got, "pull/7") {
		t.Fatalf("plain git did not fetch the plan blob, so the case checks nothing: %q", got)
	}
}

// TestCountedAtZeroSide checks that countedAt counts nothing for a side
// other than heavy or light, whatever the record: the zero value fails
// secure.
func TestCountedAtZeroSide(t *testing.T) {
	t.Parallel()
	p := rrPatterns{
		heavy: []modelpattern.Pattern{modelpattern.New("claude-fable-*")},
		light: []modelpattern.Pattern{modelpattern.New("claude-opus-*")},
	}
	records := []crossCheckRecord{
		{kind: recordRun, model: "claude-opus-example"},
		{kind: recordNotRun, reason: crossCheckNotRunNoTarget},
	}
	for _, rec := range records {
		if !p.countedAt(rec, sideLight) {
			t.Fatalf("countedAt(%+v, light) = false, so the case checks nothing", rec)
		}
		var zero side
		if p.countedAt(rec, zero) {
			t.Errorf("countedAt(%+v, zero side) = true, want false", rec)
		}
	}
}
