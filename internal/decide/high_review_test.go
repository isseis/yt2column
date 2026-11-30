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
		if code := Run(context.Background(), inv); code != exitOK || stdout.String() != "RUN\n" || stderr.Len() != 0 {
			t.Errorf("got code=%d stdout=%q stderr=%q, want exit 0 RUN", code, stdout.String(), stderr.String())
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
		if code := Run(context.Background(), inv); code != exitOK || stdout.String() != "RUN\n" || stderr.Len() != 0 {
			t.Errorf("got code=%d stdout=%q stderr=%q, want exit 0 RUN (graft must be ignored)", code, stdout.String(), stderr.String())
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

		inv, stdout, _ := f.inv(mb, "high-review", testPlanPath, "1", mb)
		if code := Run(context.Background(), inv); code != exitOK || stdout.String() != "RUN\n" {
			t.Errorf("got code=%d stdout=%q, want RUN", code, stdout.String())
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

		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
		if code := Run(context.Background(), inv); code != exitOK || stdout.String() != "NONE all-high\n" || stderr.Len() != 0 {
			t.Errorf("got code=%d stdout=%q stderr=%q, want NONE all-high", code, stdout.String(), stderr.String())
		}
	})
}

func TestHighReviewGitExit128IsContractFailure(t *testing.T) {
	t.Parallel()

	// Verify gitClient.isAncestor treats exit code 128 as errGit, never false.
	f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
	inv, _, _ := f.inv(mb)
	g := newGitClient(f.dir, gitEnv(inv), highReviewGitOverrides)

	ok, err := g.isAncestor(context.Background(), "0000000000000000000000000000000000000000", mb)
	if ok || !errors.Is(err, errGit) {
		t.Errorf("isAncestor(missing oid) = (%v, %v), want (false, errGit)", ok, err)
	}
}

func TestHighReviewPartialCloneNoLazyFetch(t *testing.T) {
	t.Parallel()

	// Create a bare remote repo, clone it with --filter=blob:none, then delete
	// the remote so any lazy fetch attempt must fail.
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

	// Remove the bare remote so any fetch fails, and ensure GIT_NO_LAZY_FETCH=1
	// stops before trying to reach it.
	if err := os.RemoveAll(bare); err != nil {
		t.Fatal(err)
	}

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
	if code != exitOK || stdout.String() != "RUN\n" || err == nil {
		t.Errorf("partial clone without blob: code=%d stdout=%q err=%v stderr=%q, want exit 0 RUN with error",
			code, stdout.String(), err, stderr.String())
	}
}
