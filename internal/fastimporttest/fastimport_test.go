//go:build test

package fastimporttest

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func testGitEnv(t *testing.T) []string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatalf("create home: %v", err)
	}
	var env []string
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "GIT_") ||
			strings.HasPrefix(entry, "HOME=") ||
			strings.HasPrefix(entry, "XDG_CONFIG_HOME=") {
			continue
		}
		env = append(env, entry)
	}
	return append(env,
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"GIT_CONFIG_NOSYSTEM=1",
	)
}

func runGit(t *testing.T, dir string, env []string, stdin []byte, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...) //nolint:gosec // test helper runs git with fixed arguments
	cmd.Dir = dir
	cmd.Env = env
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSuffix(string(out), "\n")
}

func initTestRepo(t *testing.T, env []string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	runGit(t, dir, env, nil, "init", "-q", "--template=", "-b", "main")
	for _, kv := range [][2]string{
		{"user.name", "Author One"},
		{"user.email", "author@example.com"},
		{"commit.gpgSign", "false"},
		{"core.ignorecase", "false"},
		{"core.quotePath", "false"},
		{"gc.auto", "0"},
		{"maintenance.auto", "false"},
	} {
		runGit(t, dir, env, nil, "config", kv[0], kv[1])
	}
	return dir
}

func commitWithTime(t *testing.T, dir string, env []string, ts int64, msg string) string {
	t.Helper()
	date := fmt.Sprintf("%d +0000", ts)
	cenv := append(slices.Clone(env),
		"GIT_AUTHOR_NAME=Author One",
		"GIT_AUTHOR_EMAIL=author@example.com",
		"GIT_AUTHOR_DATE="+date,
		"GIT_COMMITTER_NAME=Committer Two",
		"GIT_COMMITTER_EMAIL=committer@example.com",
		"GIT_COMMITTER_DATE="+date,
	)
	runGit(t, dir, cenv, nil, "commit", "-q", "--no-verify", "--allow-empty", "--cleanup=verbatim", "-m", msg)
	return runGit(t, dir, env, nil, "rev-parse", "HEAD")
}

func writeFile(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

type commitSnapshot struct {
	tree      string
	parents   int
	author    string
	committer string
	message   string
}

func inspectCommit(t *testing.T, dir string, env []string, rev string) commitSnapshot {
	t.Helper()
	tree := runGit(t, dir, env, nil, "ls-tree", "-r", "-z", rev)
	raw := runGit(t, dir, env, nil, "cat-file", "commit", rev)
	header, body, ok := strings.Cut(raw, "\n\n")
	if !ok {
		t.Fatalf("commit %s has no header/body separator", rev)
	}
	var snap commitSnapshot
	snap.tree = tree
	snap.message = body
	for line := range strings.SplitSeq(header, "\n") {
		switch {
		case strings.HasPrefix(line, "parent "):
			snap.parents++
		case strings.HasPrefix(line, "author "):
			snap.author = line
		case strings.HasPrefix(line, "committer "):
			snap.committer = line
		}
	}
	return snap
}

// TestWriteMatchesGit compares commits built by Write + git fast-import against
// equivalent commits built by git add and git commit, covering regular files,
// symlinks, deletions, merges, existing-OID parents, a root commit written to
// a ref already written in the same stream, and paths requiring quoting.
func TestWriteMatchesGit(t *testing.T) {
	t.Parallel()

	env := testGitEnv(t)
	fiDir := initTestRepo(t, env)
	gitDir := initTestRepo(t, env)

	// Paths that exercise fast-import quoting: LF, double-quote, backslash,
	// leading space, and non-ASCII UTF-8 bytes.
	const (
		pathLF       = "dir/line\nbreak.txt"
		pathQuote    = `dir/with"quote.txt`
		pathSlash    = `dir/with\slash.txt`
		pathLeadSp   = " leading-space.txt"
		pathNonASCII = "\xe6\x97\xa5\xe6\x9c\xac\xe8\xaa\x9e.txt"
		author       = "Author One <author@example.com>"
		committer    = "Committer Two <committer@example.com>"
	)

	// Seed an existing commit in both repositories with git itself so the
	// stream can reference an existing commit by OID.
	var seedTS int64 = 1700000000
	writeFile(t, fiDir, "seed.txt", []byte("seed\n"))
	runGit(t, fiDir, env, nil, "add", "-A")
	fiSeed := commitWithTime(t, fiDir, env, seedTS, "seed\n")

	writeFile(t, gitDir, "seed.txt", []byte("seed\n"))
	runGit(t, gitDir, env, nil, "add", "-A")
	gitSeed := commitWithTime(t, gitDir, env, seedTS, "seed\n")
	if fiSeed != gitSeed {
		t.Fatalf("seed OIDs differ: fi=%s git=%s", fiSeed, gitSeed)
	}

	// Build commits in gitDir with regular git commands.
	// 1. Child of existing OID with regular files (including quoted paths) and a symlink.
	writeFile(t, gitDir, "plain.txt", []byte("hello\n"))
	writeFile(t, gitDir, pathLF, []byte("lf\n"))
	writeFile(t, gitDir, pathQuote, []byte("quote\n"))
	writeFile(t, gitDir, pathSlash, []byte("slash\n"))
	writeFile(t, gitDir, pathLeadSp, []byte("space\n"))
	writeFile(t, gitDir, pathNonASCII, []byte("utf8\n"))
	if err := os.Symlink("plain.txt", filepath.Join(gitDir, "link.txt")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	runGit(t, gitDir, env, nil, "add", "-A")
	gitC1 := commitWithTime(t, gitDir, env, seedTS+1, "add files and link\n")

	// 2. Side branch from c1 with a deletion and a new file.
	runGit(t, gitDir, env, nil, "checkout", "-q", "-b", "side")
	if err := os.Remove(filepath.Join(gitDir, "seed.txt")); err != nil {
		t.Fatalf("remove seed.txt: %v", err)
	}
	writeFile(t, gitDir, "side.txt", []byte("side\n"))
	runGit(t, gitDir, env, nil, "add", "-A")
	gitSide := commitWithTime(t, gitDir, env, seedTS+2, "side change\n")

	// 3. Main branch from c1, then merge side into main.
	runGit(t, gitDir, env, nil, "checkout", "-q", "main")
	writeFile(t, gitDir, "main.txt", []byte("main\n"))
	runGit(t, gitDir, env, nil, "add", "-A")
	gitMain := commitWithTime(t, gitDir, env, seedTS+3, "main change\n")

	mergeDate := fmt.Sprintf("%d +0000", seedTS+4)
	mergeEnv := append(slices.Clone(env),
		"GIT_AUTHOR_NAME=Author One",
		"GIT_AUTHOR_EMAIL=author@example.com",
		"GIT_AUTHOR_DATE="+mergeDate,
		"GIT_COMMITTER_NAME=Committer Two",
		"GIT_COMMITTER_EMAIL=committer@example.com",
		"GIT_COMMITTER_DATE="+mergeDate,
	)
	runGit(t, gitDir, mergeEnv, nil, "merge", "-q", "--no-ff", "-m", "merge side", "side")
	gitMerge := runGit(t, gitDir, env, nil, "rev-parse", "HEAD")

	// 4. Orphan root commit on a ref that already had a commit.
	runGit(t, gitDir, env, nil, "checkout", "-q", "--orphan", "orphan-tmp")
	runGit(t, gitDir, env, nil, "rm", "-q", "-rf", ".")
	writeFile(t, gitDir, "fresh.txt", []byte("fresh root\n"))
	runGit(t, gitDir, env, nil, "add", "-A")
	gitOrphan := commitWithTime(t, gitDir, env, seedTS+5, "orphan root\n")
	runGit(t, gitDir, env, nil, "update-ref", "refs/heads/side", gitOrphan)
	runGit(t, gitDir, env, nil, "update-ref", "refs/remotes/origin/main", gitMerge)

	// Build the identical history in fiDir with Write + WriteReset.
	var stream bytes.Buffer
	commits := []Commit{
		{
			Ref:       "refs/heads/main",
			Mark:      1,
			Parents:   []Parent{{OID: fiSeed}},
			Author:    author,
			Committer: committer,
			Message:   []byte("add files and link\n"),
			Time:      seedTS + 1,
			Entries: []Entry{
				{Path: "plain.txt", Kind: Regular, Content: []byte("hello\n")},
				{Path: pathLF, Kind: Regular, Content: []byte("lf\n")},
				{Path: pathQuote, Kind: Regular, Content: []byte("quote\n")},
				{Path: pathSlash, Kind: Regular, Content: []byte("slash\n")},
				{Path: pathLeadSp, Kind: Regular, Content: []byte("space\n")},
				{Path: pathNonASCII, Kind: Regular, Content: []byte("utf8\n")},
				{Path: "link.txt", Kind: Symlink, Content: []byte("plain.txt")},
			},
		},
		{
			Ref:       "refs/heads/side",
			Mark:      2,
			Parents:   []Parent{{Mark: 1}},
			Author:    author,
			Committer: committer,
			Message:   []byte("side change\n"),
			Time:      seedTS + 2,
			Entries: []Entry{
				{Path: "seed.txt", Kind: Delete},
				{Path: "side.txt", Kind: Regular, Content: []byte("side\n")},
			},
		},
		{
			Ref:       "refs/heads/main",
			Mark:      3,
			Parents:   []Parent{{Mark: 1}},
			Author:    author,
			Committer: committer,
			Message:   []byte("main change\n"),
			Time:      seedTS + 3,
			Entries: []Entry{
				{Path: "main.txt", Kind: Regular, Content: []byte("main\n")},
			},
		},
		{
			Ref:       "refs/heads/main",
			Mark:      4,
			Parents:   []Parent{{Mark: 3}, {Mark: 2}},
			Author:    author,
			Committer: committer,
			Message:   []byte("merge side\n"),
			Time:      seedTS + 4,
			Entries: []Entry{
				{Path: "seed.txt", Kind: Delete},
				{Path: "side.txt", Kind: Regular, Content: []byte("side\n")},
			},
		},
		{
			// Root commit written to refs/heads/side, which mark :2 already wrote.
			Ref:       "refs/heads/side",
			Mark:      5,
			Author:    author,
			Committer: committer,
			Message:   []byte("orphan root\n"),
			Time:      seedTS + 5,
			Entries: []Entry{
				{Path: "fresh.txt", Kind: Regular, Content: []byte("fresh root\n")},
			},
		},
	}
	for i, c := range commits {
		if err := Write(&stream, c); err != nil {
			t.Fatalf("Write commit %d: %v", i, err)
		}
	}
	if err := WriteReset(&stream, "refs/remotes/origin/main", Parent{Mark: 4}); err != nil {
		t.Fatalf("WriteReset: %v", err)
	}

	marksPath := filepath.Join(t.TempDir(), "marks")
	runGit(t, fiDir, env, stream.Bytes(), "fast-import", "--quiet", "--export-marks="+marksPath)
	marks, err := ReadMarks(marksPath)
	if err != nil {
		t.Fatalf("ReadMarks: %v", err)
	}
	if len(marks) != 5 {
		t.Fatalf("got %d marks, want 5: %v", len(marks), marks)
	}

	pairs := []struct {
		name string
		fi   string
		git  string
	}{
		{"c1_existing_oid_and_quoted_paths", marks[1], gitC1},
		{"c2_side_delete", marks[2], gitSide},
		{"c3_main", marks[3], gitMain},
		{"c4_merge", marks[4], gitMerge},
		{"c5_root_on_written_ref", marks[5], gitOrphan},
	}
	for _, p := range pairs {
		got := inspectCommit(t, fiDir, env, p.fi)
		want := inspectCommit(t, gitDir, env, p.git)
		if got != want {
			t.Errorf("%s mismatch:\ngot:  %+v\nwant: %+v", p.name, got, want)
		}
		if p.fi != p.git {
			t.Errorf("%s commit OID = %s, want %s", p.name, p.fi, p.git)
		}
	}

	gotRemote := runGit(t, fiDir, env, nil, "rev-parse", "refs/remotes/origin/main")
	if gotRemote != marks[4] {
		t.Errorf("refs/remotes/origin/main = %s, want %s", gotRemote, marks[4])
	}
}

func TestWriteRejectsInvalidInputs(t *testing.T) {
	t.Parallel()

	validCommit := func() Commit {
		return Commit{
			Ref:       "refs/heads/main",
			Mark:      1,
			Author:    "Test <test@example.com>",
			Committer: "Test <test@example.com>",
			Message:   []byte("msg\n"),
			Time:      1700000000,
			Entries: []Entry{
				{Path: "a.txt", Kind: Regular, Content: []byte("x")},
			},
		}
	}

	validOID := strings.Repeat("a", 40)
	cases := []struct {
		name   string
		mutate func(*Commit)
	}{
		{
			name: "zero_entry_kind",
			mutate: func(c *Commit) {
				c.Entries = []Entry{{Path: "a.txt"}}
			},
		},
		{
			name: "unknown_entry_kind",
			mutate: func(c *Commit) {
				c.Entries = []Entry{{Path: "a.txt", Kind: EntryKind(99)}}
			},
		},
		{
			name: "delete_with_content",
			mutate: func(c *Commit) {
				c.Entries = []Entry{{Path: "a.txt", Kind: Delete, Content: []byte("nonempty")}}
			},
		},
		{
			name: "parent_neither_set",
			mutate: func(c *Commit) {
				c.Parents = []Parent{{}}
			},
		},
		{
			name: "parent_both_set",
			mutate: func(c *Commit) {
				c.Parents = []Parent{{Mark: 1, OID: validOID}}
			},
		},
		{
			name: "parent_negative_mark",
			mutate: func(c *Commit) {
				c.Parents = []Parent{{Mark: -1}}
			},
		},
		{
			name: "parent_short_oid",
			mutate: func(c *Commit) {
				c.Parents = []Parent{{OID: "deadbeef"}}
			},
		},
		{
			name: "path_with_nul",
			mutate: func(c *Commit) {
				c.Entries = []Entry{{Path: "a\x00b.txt", Kind: Regular}}
			},
		},
		{
			name: "empty_path",
			mutate: func(c *Commit) {
				c.Entries = []Entry{{Path: "", Kind: Regular}}
			},
		},
		{
			name: "leading_slash_path",
			mutate: func(c *Commit) {
				c.Entries = []Entry{{Path: "/etc/passwd", Kind: Regular}}
			},
		},
		{
			name: "empty_ref",
			mutate: func(c *Commit) {
				c.Ref = ""
			},
		},
		{
			name: "ref_with_newline",
			mutate: func(c *Commit) {
				c.Ref = "refs/heads/a\nreset refs/heads/b"
			},
		},
		{
			name: "negative_mark",
			mutate: func(c *Commit) {
				c.Mark = -2
			},
		},
		{
			name: "negative_time",
			mutate: func(c *Commit) {
				c.Time = -1
			},
		},
		{
			name: "ref_with_cr",
			mutate: func(c *Commit) {
				c.Ref = "refs/heads/a\rb"
			},
		},
		{
			name: "ref_with_nul",
			mutate: func(c *Commit) {
				c.Ref = "refs/heads/a\x00b"
			},
		},
		{
			name: "empty_author",
			mutate: func(c *Commit) {
				c.Author = ""
			},
		},
		{
			name: "author_with_newline",
			mutate: func(c *Commit) {
				c.Author = "A\nB <a@b>"
			},
		},
		{
			name: "author_with_cr",
			mutate: func(c *Commit) {
				c.Author = "A\rB <a@b>"
			},
		},
		{
			name: "author_with_nul",
			mutate: func(c *Commit) {
				c.Author = "A\x00B <a@b>"
			},
		},
		{
			name: "empty_committer",
			mutate: func(c *Commit) {
				c.Committer = ""
			},
		},
		{
			name: "committer_with_newline",
			mutate: func(c *Commit) {
				c.Committer = "C\nD <c@d>"
			},
		},
		{
			name: "parent_uppercase_oid",
			mutate: func(c *Commit) {
				c.Parents = []Parent{{OID: strings.Repeat("A", 40)}}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := validCommit()
			tc.mutate(&c)
			var buf bytes.Buffer
			buf.WriteString("sentinel")
			if err := Write(&buf, c); !errors.Is(err, errInvalidInput) {
				t.Fatalf("Write error for %s = %v, want %v", tc.name, err, errInvalidInput)
			}
			if buf.String() != "sentinel" {
				t.Errorf("failed Write modified buffer: got %q", buf.String())
			}
		})
	}

	t.Run("nil_buffer", func(t *testing.T) {
		t.Parallel()
		if err := Write(nil, validCommit()); !errors.Is(err, errInvalidInput) {
			t.Fatalf("Write(nil, ...) error = %v, want %v", err, errInvalidInput)
		}
	})
}

func TestWriteResetRejectsInvalidInputs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		ref  string
		from Parent
	}{
		{"empty_ref", "", Parent{Mark: 1}},
		{"ref_with_newline", "refs/heads/a\nb", Parent{Mark: 1}},
		{"neither_parent", "refs/heads/main", Parent{}},
		{"both_parent", "refs/heads/main", Parent{Mark: 1, OID: strings.Repeat("b", 40)}},
		{"uppercase_oid", "refs/heads/main", Parent{OID: strings.Repeat("B", 40)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			buf := bytes.NewBufferString("existing\n")
			if err := WriteReset(buf, tc.ref, tc.from); !errors.Is(err, errInvalidInput) {
				t.Fatalf("WriteReset error for %s = %v, want %v", tc.name, err, errInvalidInput)
			}
			if buf.String() != "existing\n" {
				t.Errorf("WriteReset modified buffer on error for %s: %q", tc.name, buf.String())
			}
		})
	}
	t.Run("nil_buffer", func(t *testing.T) {
		t.Parallel()
		if err := WriteReset(nil, "refs/heads/main", Parent{Mark: 1}); !errors.Is(err, errInvalidInput) {
			t.Fatalf("WriteReset(nil, ...) error = %v, want %v", err, errInvalidInput)
		}
	})
}

func TestReadMarksRejectsMalformedInput(t *testing.T) {
	t.Parallel()

	oid := strings.Repeat("c", 40)
	cases := []struct {
		name    string
		content string
	}{
		{"missing_space", ":1\n"},
		{"missing_colon", "1 " + oid + "\n"},
		{"zero_mark", ":0 " + oid + "\n"},
		{"non_numeric_mark", ":abc " + oid + "\n"},
		{"short_oid", ":1 deadbeef\n"},
		{"uppercase_oid", ":1 " + strings.Repeat("A", 40) + "\n"},
		{"duplicate_mark", ":1 " + oid + "\n:1 " + oid + "\n"},
		{"embedded_blank_line", ":1 " + oid + "\n\n:2 " + oid + "\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "marks")
			if err := os.WriteFile(p, []byte(tc.content), 0o600); err != nil {
				t.Fatalf("write marks: %v", err)
			}
			if _, err := ReadMarks(p); !errors.Is(err, errInvalidMarks) {
				t.Fatalf("ReadMarks error for %s = %v, want %v", tc.name, err, errInvalidMarks)
			}
		})
	}

	t.Run("missing_file", func(t *testing.T) {
		t.Parallel()
		if _, err := ReadMarks(filepath.Join(t.TempDir(), "does-not-exist")); err == nil {
			t.Fatal("ReadMarks succeeded for missing file, want error")
		}
	})

	// Happy path check for mark numbering.
	t.Run("valid_marks", func(t *testing.T) {
		t.Parallel()
		p := filepath.Join(t.TempDir(), "marks")
		oid2 := strings.Repeat("d", 40)
		content := ":1 " + oid + "\n:12 " + oid2 + "\n"
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatalf("write marks: %v", err)
		}
		got, err := ReadMarks(p)
		if err != nil {
			t.Fatalf("ReadMarks: %v", err)
		}
		if got[1] != oid || got[12] != oid2 || len(got) != 2 {
			t.Errorf("ReadMarks = %v, want {1:%s, 12:%s}", got, oid, oid2)
		}
	})
}

// TestWriteMarkZeroOmitsMarkLine verifies that Write omits the mark line when
// Commit.Mark is zero and produces a stream git fast-import accepts.
func TestWriteMarkZeroOmitsMarkLine(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	err := Write(&buf, Commit{
		Ref:       "refs/heads/main",
		Author:    "Test <test@example.com>",
		Committer: "Test <test@example.com>",
		Message:   []byte("no mark\n"),
		Time:      1700000000,
	})
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if strings.Contains(buf.String(), "\nmark :") {
		t.Errorf("Write with Mark 0 emitted a mark line:\n%s", buf.String())
	}
	if !strings.Contains(buf.String(), "data 8\n") {
		t.Errorf("Write missing expected data header:\n%s", buf.String())
	}
	env := testGitEnv(t)
	repo := initTestRepo(t, env)
	runGit(t, repo, env, buf.Bytes(), "fast-import", "--quiet")
	if got := strings.TrimSpace(runGit(t, repo, env, nil, "log", "-1", "--format=%s", "refs/heads/main")); got != "no mark" {
		t.Errorf("imported subject = %q, want %q", got, "no mark")
	}
}
