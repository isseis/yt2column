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

	"github.com/isseis/yt2column/internal/cmdrunner"
)

const testPlanPath = "docs/tasks/0001_sample/03_implementation_plan.md"

func setupHighReviewRepo(t *testing.T, planBytes []byte) (*repoFixture, string) {
	t.Helper()
	f := newRepoFixture(t)
	f.write(contextDocRepoPath, []byte(minimalValidContext))
	f.write(testPlanPath, planBytes)
	f.write("work.txt", []byte("base\n"))
	mb := f.commit("init")
	f.git("update-ref", "refs/remotes/origin/main", mb)
	f.git("switch", "-q", "-c", "feature")
	return f, mb
}

func TestHighReviewOriginMainFixedWhenRefMoves(t *testing.T) {
	t.Parallel()

	// OriginMain holds high while refs/remotes/origin/main is moved to a commit
	// holding low. The tool must use Invocation.OriginMain and never re-read
	// refs/remotes/origin/main.
	f, highCommit := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
	f.write("work.txt", []byte("step 1\n"))
	f.write(testPlanPath, readTestdata(t, "markers_low.md"))
	lowCommit := f.commit("downgrade on branch with work")
	// Move refs/remotes/origin/main to lowCommit.
	f.git("update-ref", "refs/remotes/origin/main", lowCommit)

	inv, stdout, stderr := f.inv(highCommit, "high-review", testPlanPath, "1", highCommit)
	code, err := runWithErr(context.Background(), inv)
	if code != exitOK || err != nil {
		t.Fatalf("got code=%d err=%v stderr=%q", code, err, stderr.String())
	}
	if stdout.String() != "RUN\n" {
		t.Errorf("stdout = %q, want RUN\\n (must read OriginMain, not moved ref)", stdout.String())
	}
}

func TestHighReviewIgnoresReplaceRefAndGraft(t *testing.T) {
	t.Parallel()

	t.Run("ignores refs/replace", func(t *testing.T) {
		t.Parallel()
		f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
		f.write("work.txt", []byte("step1\n"))
		f.commit("step 1")

		lowFile := filepath.Join(t.TempDir(), "low.md")
		if err := os.WriteFile(lowFile, readTestdata(t, "markers_low.md"), 0o600); err != nil {
			t.Fatal(err)
		}
		lowBlob := strings.TrimSpace(f.git("hash-object", "-w", lowFile))
		planBlob := strings.TrimSpace(f.git("rev-parse", "HEAD:"+testPlanPath))
		f.git("update-ref", "refs/replace/"+planBlob, lowBlob)
		if !strings.Contains(f.git("cat-file", "blob", "HEAD:"+testPlanPath), ": low") {
			t.Fatal("plain git did not apply refs/replace")
		}

		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || err != nil || stdout.String() != "RUN\n" || stderr.Len() != 0 {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want exit 0 nil-err RUN", code, err, stdout.String(), stderr.String())
		}
	})

	t.Run("ignores info/grafts", func(t *testing.T) {
		t.Parallel()
		// x1 is covered, x2 is uncovered; graft rec directly onto x1 so plain
		// git skips x2 from mb..HEAD.
		f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
		f.write("work.txt", []byte("step1\n"))
		x1 := f.commit("step 1")
		f.write("work.txt", []byte("step2\n"))
		x2 := f.commit("step 2")
		rec := f.commit("record\n\nImplementation model: " + mb[:12] + ".." + x1[:12] + " claude-opus-4-7")
		graftPath := filepath.Join(f.dir, ".git", "info", "grafts")
		if err := os.WriteFile(graftPath, []byte(rec+" "+x1+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(f.git("rev-list", mb+"..HEAD"), x2) {
			t.Fatal("plain git did not apply info/grafts")
		}

		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || err != nil || stdout.String() != "RUN\n" || stderr.Len() != 0 {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want exit 0 nil-err RUN (graft must be ignored)", code, err, stdout.String(), stderr.String())
		}
	})
}

func TestHighReviewRawBytesCRInvalidUTF8AndLongLine(t *testing.T) {
	t.Parallel()

	t.Run("CR on record line does not match", func(t *testing.T) {
		t.Parallel()
		f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
		f.write("work.txt", []byte("step1\n"))
		c1 := f.commit("step 1")
		// Record line ending with \r must not match raw-byte record grammar.
		f.commitBytes([]byte("record\n\nImplementation model: " + mb[:12] + ".." + c1[:12] + " claude-opus-4-7\r\n"))

		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || err != nil || stdout.String() != "RUN\n" || stderr.Len() != 0 {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want exit 0 nil-err RUN", code, err, stdout.String(), stderr.String())
		}
	})

	t.Run("invalid UTF-8 and over-64KiB lines in commit message and plan", func(t *testing.T) {
		t.Parallel()
		longPad := bytes.Repeat([]byte("x"), 70*1024)
		plan := append(bytes.Clone(readTestdata(t, "markers_high.md")), '\n')
		plan = append(plan, longPad...)
		plan = append(plan, []byte("\ninvalid-\xff-\xfe\n")...)

		f, mb := setupHighReviewRepo(t, plan)
		f.write("work.txt", []byte("step1\n"))
		c1 := f.commit("step 1")
		var msg bytes.Buffer
		msg.WriteString("record\n\n")
		msg.Write(longPad)
		msg.Write([]byte("\n\xff\xfe\n"))
		msg.WriteString("Implementation model: " + mb[:12] + ".." + c1[:12] + " claude-opus-4-7\n")
		f.commitBytes(msg.Bytes())
		// Confirm git preserved raw invalid UTF-8 bytes in the commit object.
		if raw := f.git("cat-file", "commit", "HEAD"); !strings.Contains(raw, "\xff\xfe") {
			t.Fatal("commit object did not preserve raw invalid UTF-8 bytes")
		}

		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || err != nil || stdout.String() != "NONE all-high\n" || stderr.Len() != 0 {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want NONE all-high", code, err, stdout.String(), stderr.String())
		}
	})
}

func TestHighReviewGitExit128IsContractFailure(t *testing.T) {
	t.Parallel()

	t.Run("isAncestor distinguishes exit 0, exit 1, and exit 128", func(t *testing.T) {
		t.Parallel()
		f := newRepoFixture(t)
		f.write("a.txt", []byte("a\n"))
		c1 := f.commit("c1")
		f.write("a.txt", []byte("b\n"))
		c2 := f.commit("c2")
		inv, _, _ := f.inv(c1)
		g := newGitClient(f.dir, gitEnv(inv), highReviewGitOverrides)

		if ok, err := g.isAncestor(context.Background(), c1, c2); !ok || err != nil {
			t.Errorf("isAncestor(c1, c2) = (%v, %v), want (true, nil)", ok, err)
		}
		if ok, err := g.isAncestor(context.Background(), c2, c1); ok || err != nil {
			t.Errorf("isAncestor(c2, c1) = (%v, %v), want (false, nil)", ok, err)
		}
		ok, err := g.isAncestor(context.Background(), "0000000000000000000000000000000000000000", c2)
		exitErr, hasExit := errors.AsType[*cmdrunner.ExitError](err)
		if ok || !errors.Is(err, errGit) || !hasExit || exitErr.Code != 128 {
			t.Errorf("isAncestor(missing oid) = (%v, %v), want (false, errGit wrapping exit 128)", ok, err)
		}
	})

	t.Run("resolveShortCommit resolves known, unknown, 12-hex branch ref, and git exit 128", func(t *testing.T) {
		t.Parallel()
		f := newRepoFixture(t)
		f.write("a.txt", []byte("a\n"))
		c1 := f.commit("c1")
		// A local branch named with 12 hex digits resolves to the commit it
		// points to, as rev-parse --verify <id>^{commit} resolves it.
		const fakeRefName = "deadbeefcafe"
		f.git("branch", fakeRefName, c1)
		inv, _, _ := f.inv(c1)
		g := newGitClient(f.dir, gitEnv(inv), highReviewGitOverrides)

		if id, ok, err := resolveShortCommit(context.Background(), g, c1[:12]); id != c1 || !ok || err != nil {
			t.Errorf("resolveShortCommit(known) = (%q, %v, %v), want (%q, true, nil)", id, ok, err, c1)
		}
		if id, ok, err := resolveShortCommit(context.Background(), g, "000000000000"); id != "" || ok || err != nil {
			t.Errorf("resolveShortCommit(unknown) = (%q, %v, %v), want (\"\", false, nil)", id, ok, err)
		}
		if id, ok, err := resolveShortCommit(context.Background(), g, fakeRefName); id != c1 || !ok || err != nil {
			t.Errorf("resolveShortCommit(12-hex branch ref) = (%q, %v, %v), want (%q, true, nil)", id, ok, err, c1)
		}
		// Running rev-parse inside a non-git directory exits 128.
		gNonGit := newGitClient(t.TempDir(), gitEnv(inv), highReviewGitOverrides)
		id, ok, err := resolveShortCommit(context.Background(), gNonGit, c1[:12])
		exitErr, hasExit := errors.AsType[*cmdrunner.ExitError](err)
		if id != "" || ok || !errors.Is(err, errGit) || !hasExit || exitErr.Code != 128 {
			t.Errorf("resolveShortCommit(non-git) = (%q, %v, %v), want (\"\", false, errGit wrapping exit 128)", id, ok, err)
		}
	})

	t.Run("high-review fails closed with errGit outside a git repo (git exit 128)", func(t *testing.T) {
		t.Parallel()
		var stdout, stderr bytes.Buffer
		inv := Invocation{
			OriginMain: "0000000000000000000000000000000000000000",
			Args:       []string{"high-review", testPlanPath, "1", "0000000000000000000000000000000000000000"},
			Dir:        t.TempDir(),
			Path:       os.Getenv("PATH"),
			Home:       t.TempDir(),
			TmpDir:     t.TempDir(),
			Stdout:     &stdout,
			Stderr:     &stderr,
		}
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || stdout.String() != "RUN\n" || !errors.Is(err, errGit) || stderr.Len() == 0 {
			t.Errorf("non-git dir (git exit 128): code=%d stdout=%q err=%v stderr=%q, want exit 0 RUN with errGit",
				code, stdout.String(), err, stderr.String())
		}
	})
}

func TestHighReviewPartialCloneNoLazyFetch(t *testing.T) {
	t.Parallel()

	// Create a bare remote repo and clone it with --filter=blob:none while
	// keeping the bare remote intact. Without GIT_NO_LAZY_FETCH=1, git would
	// fetch the missing blobs and high-review would return NONE value-low.
	origin := newRepoFixture(t)
	origin.write(contextDocRepoPath, []byte(minimalValidContext))
	origin.write(testPlanPath, readTestdata(t, "markers_low.md"))
	origin.write("work.txt", []byte("base\n"))
	mb := origin.commit("init")

	bare := filepath.Join(t.TempDir(), "origin.git")
	origin.git("clone", "-q", "--bare", origin.dir, bare)
	origin.git("-C", bare, "config", "uploadpack.allowFilter", "true")

	cloneParent := t.TempDir()
	cloneDir := filepath.Join(cloneParent, "clone")
	// Use origin's helper to run git clone --filter=blob:none --no-checkout.
	origin.git("clone", "-q", "--filter=blob:none", "--no-checkout", "file://"+bare, cloneDir)

	var stdout, stderr bytes.Buffer
	inv := Invocation{
		OriginMain: mb,
		Args:       []string{"high-review", testPlanPath, "1", mb},
		Dir:        cloneDir,
		Path:       os.Getenv("PATH"),
		Home:       origin.home,
		TmpDir:     origin.tmp,
		Stdout:     &stdout,
		Stderr:     &stderr,
	}
	code, err := runWithErr(context.Background(), inv)
	if code != exitOK || stdout.String() != "RUN\n" || !errors.Is(err, errContextDoc) || stderr.Len() == 0 {
		t.Errorf("partial clone without blob: code=%d stdout=%q err=%v stderr=%q, want exit 0 RUN with errContextDoc",
			code, stdout.String(), err, stderr.String())
	}

	// Confirm the bare remote was reachable: without GIT_NO_LAZY_FETCH=1,
	// plain git succeeds in lazy-fetching the blob.
	if got := origin.git("-C", cloneDir, "cat-file", "blob", mb+":"+testPlanPath); !strings.Contains(got, ": low") {
		t.Fatalf("plain git cat-file without GIT_NO_LAZY_FETCH did not lazy-fetch blob: %q", got)
	}
}

func TestHighReviewOverlappingPlanPathRejected(t *testing.T) {
	t.Parallel()

	// "docs/tasks/03_implementation_plan.md" overlaps planPathPrefix and
	// planPathSuffix on '/'; it must be rejected cleanly without panicking.
	var stdout, stderr bytes.Buffer
	inv := Invocation{
		Args:   []string{"high-review", "docs/tasks/03_implementation_plan.md", "1", "0000000000000000000000000000000000000000"},
		Stdout: &stdout,
		Stderr: &stderr,
	}
	code, err := runWithErr(context.Background(), inv)
	if code != exitOK || stdout.String() != "RUN\n" || !errors.Is(err, errUsage) || stderr.Len() == 0 {
		t.Errorf("overlapping plan path: code=%d stdout=%q err=%v stderr=%q, want exit 0 RUN with errUsage",
			code, stdout.String(), err, stderr.String())
	}
}

// TestHighReviewIgnoresRelayReviewLines checks that an empty commit carrying a
// "Relay review: run ..." record line neither satisfies high-review coverage
// nor invalidates existing all-high or SKIP decisions.
func TestHighReviewIgnoresRelayReviewLines(t *testing.T) {
	t.Parallel()

	relayLine := func(start, end string) string {
		return "Relay review: run " + start[:12] + ".." + end[:12] +
			" (prompt relay-0123456789abcdef; kind code; reviewer Gemini; author different; cross-check none; necessary 1, optional 0, rejected 0, unverified 0, malformed 0; fixed F1)"
	}

	t.Run("uncovered branch stays RUN", func(t *testing.T) {
		t.Parallel()
		f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
		f.write("work.txt", []byte("step 1\n"))
		c1 := f.commit("step 1")
		f.commit("chore: record relay review\n\n" + relayLine(mb, c1))

		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || err != nil || stdout.String() != "RUN\n" || stderr.Len() != 0 {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want RUN", code, err, stdout.String(), stderr.String())
		}
	})

	t.Run("all-high branch stays NONE all-high", func(t *testing.T) {
		t.Parallel()
		f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
		f.write("work.txt", []byte("step 1\n"))
		c1 := f.commit("step 1")
		f.commit("chore: impl\n\nImplementation model: " + mb[:12] + ".." + c1[:12] + " claude-opus-4-7")
		f.commit("chore: record relay review\n\n" + relayLine(mb, c1))

		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || err != nil || stdout.String() != "NONE all-high\n" || stderr.Len() != 0 {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want NONE all-high", code, err, stdout.String(), stderr.String())
		}
	})

	t.Run("SKIP branch stays SKIP", func(t *testing.T) {
		t.Parallel()
		f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
		f.write("work.txt", []byte("step 1\n"))
		c1 := f.commit("step 1")
		doneLine := "High review: done " + mb[:12] + ".." + c1[:12] + " (critical 0, major 0, minor 0)"
		f.commit("chore: high review done\n\n" + doneLine)
		f.commit("chore: record relay review\n\n" + relayLine(mb, c1))

		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || err != nil || !strings.HasPrefix(stdout.String(), "SKIP "+doneLine+"\n") || stderr.Len() != 0 {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want SKIP %s", code, err, stdout.String(), stderr.String(), doneLine)
		}
	})

	t.Run("relay fix commit reopens high-review to RUN", func(t *testing.T) {
		t.Parallel()
		f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
		f.write("work.txt", []byte("step 1\n"))
		c1 := f.commit("step 1")
		f.commit("chore: impl\n\nImplementation model: " + mb[:12] + ".." + c1[:12] + " claude-opus-4-7")
		f.write("work.txt", []byte("step 1 fixed\n"))
		f.commit("fix: address relay review relay-0123456789abcdef on PR #7\n\nF1: fix edge case")
		f.commit("chore: record relay review\n\n" + relayLine(mb, c1))

		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || err != nil || stdout.String() != "RUN\n" || stderr.Len() != 0 {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want RUN", code, err, stdout.String(), stderr.String())
		}
	})
}
