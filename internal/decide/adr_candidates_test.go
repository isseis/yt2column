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
	"time"
)

const (
	testADRAlpha = "docs/dev/adr/0001-alpha.md"
	testADRBeta  = "docs/dev/adr/0002-beta.md"
	testADROwn   = "docs/dev/adr/0009-own.md"
)

func setupADRRepo(t *testing.T) (*repoFixture, string) {
	t.Helper()
	f := newRepoFixture(t)
	f.write(testADRAlpha, []byte("main "+testADRAlpha+"\n"))
	f.write(testADRBeta, []byte("main "+testADRBeta+"\n"))
	om := f.commit("main")
	f.git("update-ref", "refs/remotes/origin/main", om)
	f.git("switch", "-q", "-c", "feature")
	return f, om
}

func TestADRCandidatesOriginMainFixedWhenRefMoves(t *testing.T) {
	t.Parallel()

	f, om := setupADRRepo(t)
	f.write(testADROwn, []byte("own\n"))
	moved := f.commit("add branch ADR")
	f.write(testADROwn, []byte("own changed\n"))
	// Move refs/remotes/origin/main to include testADROwn; Invocation.OriginMain
	// stays om, so testADROwn must NOT be listed.
	f.git("update-ref", "refs/remotes/origin/main", moved)

	argFile := filepath.Join(t.TempDir(), "p.txt")
	if err := os.WriteFile(argFile, []byte(testADROwn), 0o600); err != nil {
		t.Fatal(err)
	}
	inv, stdout, stderr := f.inv(om, "adr-candidates", argFile)
	code, err := runWithErr(context.Background(), inv)
	if code != exitOK || err != nil {
		t.Fatalf("got code=%d err=%v stderr=%q", code, err, stderr.String())
	}
	want := "origin-main " + om + "\nno-match\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}

func TestADRCandidatesIgnoresReplaceRefAndAttributes(t *testing.T) {
	t.Parallel()

	t.Run("ignores refs/replace on origin/main tree", func(t *testing.T) {
		t.Parallel()
		f, om := setupADRRepo(t)
		f.write(testADROwn, []byte("own\n"))
		withOwn := f.commit("add own ADR")
		// Replace om with withOwn via refs/replace.
		f.git("update-ref", "refs/replace/"+om, withOwn)
		if !strings.Contains(f.git("ls-tree", "--name-only", om, "--", "docs/dev/adr/"), testADROwn) {
			t.Fatal("plain git did not apply refs/replace")
		}
		f.write(testADROwn, []byte("own changed\n"))

		inv, stdout, stderr := f.inv(om, "adr-candidates")
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || err != nil || stdout.String() != "" || stderr.Len() != 0 {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want empty list", code, err, stdout.String(), stderr.String())
		}
	})

	t.Run("ignores worktree .gitattributes and rejects non-empty info/attributes", func(t *testing.T) {
		t.Parallel()
		f, om := setupADRRepo(t)
		f.write("docs/dev/adr/.gitattributes", []byte("*.md working-tree-encoding=UTF-16LE\n"))
		later := time.Now().Add(time.Minute)
		if err := os.Chtimes(filepath.Join(f.dir, filepath.FromSlash(testADRAlpha)), later, later); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(f.git("diff", "--name-only", "HEAD"), testADRAlpha) {
			t.Fatal("worktree .gitattributes did not affect plain git diff")
		}
		inv, stdout, stderr := f.inv(om, "adr-candidates")
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || err != nil || stdout.String() != "" || stderr.Len() != 0 {
			t.Errorf("with .gitattributes: code=%d err=%v stdout=%q stderr=%q, want empty", code, err, stdout.String(), stderr.String())
		}

		// Now add non-empty info/attributes -> must fail closed as errGit.
		// The stderr prefix adrCandidatesStderr is part of the observable CLI contract.
		f.write(".git/info/attributes", []byte("*.md working-tree-encoding=UTF-16LE\n"))
		f.write(testADRAlpha, []byte("changed\n"))
		inv2, stdout2, stderr2 := f.inv(om, "adr-candidates")
		code2, err2 := runWithErr(context.Background(), inv2)
		if code2 != exitFail || !errors.Is(err2, errGit) || stdout2.Len() != 0 || !strings.HasPrefix(stderr2.String(), adrCandidatesStderr) {
			t.Errorf("with info/attributes: code=%d err=%v stdout=%q stderr=%q", code2, err2, stdout2.String(), stderr2.String())
		}
	})
}

func TestADRCandidatesGitExit128IsContractFailure(t *testing.T) {
	t.Parallel()

	f, om := setupADRRepo(t)
	// Point HEAD to an unborn branch so verifyCommit(om) succeeds and
	// "git diff ... HEAD" fails with git exit code 128.
	f.git("symbolic-ref", "HEAD", "refs/heads/no-such-branch")

	inv, stdout, stderr := f.inv(om, "adr-candidates")
	code, err := runWithErr(context.Background(), inv)
	// The stderr prefix adrCandidatesStderr is part of the observable CLI contract.
	if code != exitFail || !errors.Is(err, errGit) || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), adrCandidatesStderr) {
		t.Errorf("unborn HEAD (git diff exit 128): code=%d err=%v stdout=%q stderr=%q, want exitFail with errGit",
			code, err, stdout.String(), stderr.String())
	}
}

func TestADRCandidatesByteExactComparisonAndLongFile(t *testing.T) {
	t.Parallel()

	f, om := setupADRRepo(t)
	// Change alpha with >64KiB content and invalid UTF-8 bytes.
	content := append(bytes.Repeat([]byte("a"), 70*1024), []byte("\xff\xfe\r\n")...)
	f.write(testADRAlpha, content)

	tmp := t.TempDir()
	exact := filepath.Join(tmp, "exact")
	withCR := filepath.Join(tmp, "cr")
	badUTF8 := filepath.Join(tmp, "badutf8")
	longArg := filepath.Join(tmp, "long")
	for p, b := range map[string][]byte{
		exact:   []byte(testADRAlpha),
		withCR:  []byte(testADRAlpha + "\r"),
		badUTF8: []byte("docs/dev/adr/0001-\xff.md"),
		longArg: bytes.Repeat([]byte("x"), 70*1024),
	} {
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	inv, stdout, stderr := f.inv(om, "adr-candidates", exact, withCR, badUTF8, longArg)
	if code := Run(context.Background(), inv); code != exitOK || stderr.Len() != 0 {
		t.Fatalf("got code=%d stderr=%q", code, stderr.String())
	}
	want := "origin-main " + om + "\nmatch " + testADRAlpha + "\nno-match\nno-match\nno-match\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}
