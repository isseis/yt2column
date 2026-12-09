//go:build test

package decide

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The guards of decide's object reads (git cat-file and rev-parse
// --verify) that no other test reaches: a commit git cannot read, an
// abbreviated ID that names more than one object, a blob read of a tree, and
// a run stopped while a git runs.

// Objects whose IDs share their first 12 hexadecimal digits. Each commit is
// collisionCommit(n), a root commit on the empty tree; each blob is
// collisionBlob(n). The nonces were found once by a birthday search over
// 2^26 commits and 2^26 blobs of these forms; the tests check the shared
// prefixes before they rely on them.
const (
	// collisionCommitA and collisionCommitB are two commits whose IDs start
	// with 7971ff0c4849.
	collisionCommitA = 8432057
	collisionCommitB = 22240283
	// collisionCommitC is a commit and collisionBlobC a blob whose IDs start
	// with 98ad7864f74f.
	collisionCommitC = 873753
	collisionBlobC   = 54071504
)

// emptyTreeID is the ID of the tree with no entries.
const emptyTreeID = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

func collisionCommit(n int) []byte {
	return []byte("tree " + emptyTreeID + "\nauthor A <a@example.invalid> 1 +0000\ncommitter A <a@example.invalid> 1 +0000\n\nnonce " + strconv.Itoa(n) + "\n")
}

func collisionBlob(n int) []byte {
	return []byte("nonce " + strconv.Itoa(n) + "\n")
}

// writeObject writes data to the fixture's object database as an object of
// kind and returns its ID.
func (f *repoFixture) writeObject(kind string, data []byte) string {
	f.t.Helper()
	file := filepath.Join(f.t.TempDir(), "object")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		f.t.Fatal(err)
	}
	return strings.TrimSpace(f.git("hash-object", "-t", kind, "-w", file))
}

// newRepoOnRoot returns a fixture whose branch main starts at the root
// commit collisionCommit(rootNonce), with the work tree and index empty.
func newRepoOnRoot(t *testing.T, rootNonce int) (*repoFixture, string) {
	t.Helper()
	f := newRepoFixture(t)
	if tree := f.writeObject("tree", nil); tree != emptyTreeID {
		t.Fatalf("empty tree = %s, want %s", tree, emptyTreeID)
	}
	root := f.writeObject("commit", collisionCommit(rootNonce))
	f.git("update-ref", "refs/heads/main", root)
	return f, root
}

// requirePrefixObjects fails t unless git lists exactly want as the objects
// whose IDs start with prefix.
func requirePrefixObjects(t *testing.T, f *repoFixture, prefix string, want ...string) {
	t.Helper()
	got := strings.Fields(f.git("rev-parse", "--disambiguate="+prefix))
	if len(got) != len(want) {
		t.Fatalf("objects starting with %s = %v, want %v, so the case checks nothing", prefix, got, want)
	}
	for _, w := range want {
		if !strings.Contains(" "+strings.Join(got, " ")+" ", " "+w+" ") {
			t.Fatalf("objects starting with %s = %v, want %v, so the case checks nothing", prefix, got, want)
		}
	}
}

// TestObjectReadUnreadableCommit checks that a branch commit whose object
// git cannot read fails the run. The commit-graph lets git rev-list and git
// merge-base walk past the commit whose loose object is removed, so only the
// read of the commit object itself meets the missing object.
func TestObjectReadUnreadableCommit(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) (*repoFixture, string, string) {
		t.Helper()
		f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
		f.write("work.txt", []byte("step 1\n"))
		c1 := f.commit("step 1")
		f.write("work.txt", []byte("step 2\n"))
		head := f.commit("step 2")
		f.git("commit-graph", "write", "--reachable")
		if err := os.Remove(filepath.Join(f.dir, ".git", "objects", c1[:2], c1[2:])); err != nil {
			t.Fatal(err)
		}
		if got := strings.Fields(f.git("rev-list", mb+".."+head)); len(got) != 2 {
			t.Fatalf("git rev-list without c1's object = %v, want two commits, so the case checks nothing", got)
		}
		probe := exec.Command("git", "cat-file", "-e", c1) //nolint:gosec // git with test fixture arguments
		probe.Dir, probe.Env = f.dir, f.env()
		if probe.Run() == nil {
			t.Fatal("git still reads c1's object, so the case checks nothing")
		}
		return f, mb, head
	}
	t.Run("review-records", func(t *testing.T) {
		t.Parallel()
		f, mb, head := setup(t)
		inv, stdout, stderr := f.inv(mb, "review-records", "cli-attempts", head)
		code, err := runWithErr(context.Background(), inv)
		if code != exitFail || !errors.Is(err, errGit) || stdout.String() != "FAIL\n" || stderr.Len() == 0 {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want exit 1, FAIL alone, errGit", code, err, stdout.String(), stderr.String())
		}
	})
	t.Run("high-review", func(t *testing.T) {
		t.Parallel()
		f, mb, _ := setup(t)
		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK || !errors.Is(err, errGit) || stdout.String() != "RUN\n" || stderr.Len() == 0 {
			t.Errorf("got code=%d err=%v stdout=%q stderr=%q, want exit 0, RUN alone, errGit", code, err, stdout.String(), stderr.String())
		}
	})
}

// TestObjectReadAmbiguousPrefix checks how a record line's 12-digit ID that
// names more than one object reads. Each case has a control without the
// object that makes the ID ambiguous, so the record is known to count
// otherwise.
func TestObjectReadAmbiguousPrefix(t *testing.T) {
	t.Parallel()

	// An implementation record whose START names two commits is ignored,
	// so the commit it would cover leaves the review to run; a failure of
	// the run would be RUN too, so the error is checked.
	highReview := func(t *testing.T, ambiguous bool) (string, error) {
		t.Helper()
		f, root := newRepoOnRoot(t, collisionCommitA)
		f.write(contextDocRepoPath, []byte(minimalValidContext))
		f.write(testPlanPath, readTestdata(t, "markers_high.md"))
		mb := f.commit("init")
		f.git("update-ref", "refs/remotes/origin/main", mb)
		f.git("switch", "-q", "-c", "feature")
		f.write("work.txt", []byte("step 1\n"))
		x1 := f.commit("step 1")
		f.commit("record\n\nImplementation model: " + root[:12] + ".." + x1[:12] + " claude-opus-4-7")
		want := []string{root}
		if ambiguous {
			want = append(want, f.writeObject("commit", collisionCommit(collisionCommitB)))
		}
		requirePrefixObjects(t, f, root[:12], want...)
		inv, stdout, stderr := f.inv(mb, "high-review", testPlanPath, "1", mb)
		code, err := runWithErr(context.Background(), inv)
		if code != exitOK {
			t.Fatalf("code = %d, stderr %q", code, stderr.String())
		}
		return stdout.String(), err
	}
	t.Run("high-review control", func(t *testing.T) {
		t.Parallel()
		if out, err := highReview(t, false); out != "NONE all-high\n" || err != nil {
			t.Errorf("got %q, %v; want NONE all-high", out, err)
		}
	})
	t.Run("high-review START names two commits", func(t *testing.T) {
		t.Parallel()
		if out, err := highReview(t, true); out != "RUN\n" || err != nil {
			t.Errorf("got %q, %v; want RUN with no error", out, err)
		}
	})

	// A Cross-check fixes line whose START is the merge-base. cross-check-
	// fixes fails when the line's range does not pass, so a START that names
	// two commits fails the run, and a START whose ID a blob shares still
	// names its one commit.
	fixes := func(t *testing.T, rootNonce int, extra func(f *repoFixture) string) (int, string, error) {
		t.Helper()
		f, root := newRepoOnRoot(t, rootNonce)
		f.git("switch", "-q", "-c", "feature")
		f.write("work.txt", []byte("step 1\n"))
		f.commit("step 1")
		f.write("work.txt", []byte("step 2\n"))
		c2 := f.commit("step 2")
		head := f.commit("fixes\n\nCross-check fixes: " + root[:12] + ".." + c2[:12])
		want := []string{root}
		if extra != nil {
			want = append(want, extra(f))
		}
		requirePrefixObjects(t, f, root[:12], want...)
		inv, stdout, _ := f.inv(root, "review-records", "cross-check-fixes", head)
		code, err := runWithErr(context.Background(), inv)
		return code, stdout.String(), err
	}
	listed := func(t *testing.T, code int, out string, err error) {
		t.Helper()
		if code != exitOK || err != nil || !strings.HasPrefix(out, "LIST 2\n") {
			t.Errorf("got code=%d err=%v stdout=%q, want exit 0 and LIST 2", code, err, out)
		}
	}
	t.Run("review-records control", func(t *testing.T) {
		t.Parallel()
		code, out, err := fixes(t, collisionCommitA, nil)
		listed(t, code, out, err)
	})
	// Each of the two commits is the root once, so a read that took either
	// one of the two names would pass the range in one of the cases.
	for _, pair := range [][2]int{{collisionCommitA, collisionCommitB}, {collisionCommitB, collisionCommitA}} {
		t.Run("review-records START names two commits, root "+strconv.Itoa(pair[0]), func(t *testing.T) {
			t.Parallel()
			code, out, err := fixes(t, pair[0], func(f *repoFixture) string {
				return f.writeObject("commit", collisionCommit(pair[1]))
			})
			if code != exitFail || !errors.Is(err, errUsage) || out != "FAIL\n" {
				t.Errorf("got code=%d err=%v stdout=%q, want exit 1, FAIL alone, errUsage", code, err, out)
			}
		})
	}
	t.Run("review-records START names a commit and a blob", func(t *testing.T) {
		t.Parallel()
		code, out, err := fixes(t, collisionCommitC, func(f *repoFixture) string {
			return f.writeObject("blob", collisionBlob(collisionBlobC))
		})
		listed(t, code, out, err)
	})
}

// TestObjectReadBlobOfTree checks that a blob read of a path that names a
// tree fails. Every caller checks first that the path is a regular file (git
// ls-tree or git diff-tree), so no subcommand reaches this read with a tree;
// the read is checked on its own.
func TestObjectReadBlobOfTree(t *testing.T) {
	t.Parallel()
	f := newRepoFixture(t)
	f.write("dir/file.txt", []byte("x\n"))
	head := f.commit("init")
	inv, _, _ := f.inv(head)
	g := batchedClient(t, inv, f.dir, nil)
	if out, err := g.catFileBlob(context.Background(), head, "dir"); !errors.Is(err, errGit) {
		t.Errorf("catFileBlob of a tree = %q, %v; want errGit", out, err)
	}
	if out, err := g.catFileBlob(context.Background(), head, "dir/file.txt"); err != nil || string(out) != "x\n" {
		t.Errorf("catFileBlob of a blob = %q, %v; want its content", out, err)
	}
}

// TestObjectReadStoppedRun checks that a run whose context is cancelled
// while one of its git commands runs fails, at each git command in turn:
// a cancelled read never reads as an answer, such as "not found" or "not an
// ancestor". Every git command after the cancelled one fails as well, so a
// cancelled read misread as an answer fails this test only when no git
// command follows it; each case ends with a read whose answer decides the
// output. A fake git first on PATH counts its calls, and the request lines
// a git cat-file --batch call is sent, and, at the chosen one, marks itself
// started and waits; the test then cancels the run. It sets
// PATH, so it does not run in parallel.
func TestObjectReadStoppedRun(t *testing.T) {
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	count, stopAt, started := filepath.Join(bin, "count"), filepath.Join(bin, "stop-at"), filepath.Join(bin, "started")
	// step counts one call or request and, at the chosen one, marks the
	// fake started and waits.
	step := "n=$(( $(cat '" + count + "') + 1 ))\necho $n > '" + count + "'\n" +
		"if [ \"$n\" -eq \"$(cat '" + stopAt + "')\" ]; then : > '" + started + "'; exec /bin/sleep 60; fi\n"
	script := "#!/bin/sh\n" + step +
		// A git cat-file --batch call also counts each request line it is
		// sent, and waits at the chosen one before passing it on.
		"case \" $* \" in *\" --batch \"*)\n" +
		"while IFS= read -r q; do\n" + step + "printf '%s\\n' \"$q\"\ndone | '" + realGit + "' \"$@\"\nexit\n;;\nesac\n" +
		"exec '" + realGit + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil { //nolint:gosec // an executable test script
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		failOut string
		setup   func(t *testing.T) Invocation
	}{
		{
			// A done record whose range resolves and whose later commit is
			// excludable: SKIP, after rev-parse --verify of both IDs.
			name:    "high-review",
			failOut: "RUN\n",
			setup: func(t *testing.T) Invocation {
				t.Helper()
				f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
				f.write("work.txt", []byte("step 1\n"))
				x1 := f.commit("step 1")
				done := "High review: done " + mb[:12] + ".." + x1[:12] + " (critical 0, major 0, minor 0)"
				f.commit("record\n\n" + done)
				inv, _, _ := f.inv(mb, "high-review", testPlanPath, "1", mb)
				return inv
			},
		},
		{
			// The attempt record is in the oldest commit, so cli-attempts
			// reads every branch commit and its last git command is the
			// read of that commit: SOME.
			name:    "review-records",
			failOut: "FAIL\n",
			setup: func(t *testing.T) Invocation {
				t.Helper()
				f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
				f.commit("attempt\n\nLocal CLI review: attempt started")
				f.write("work.txt", []byte("step 1\n"))
				head := f.commit("step 1")
				inv, _, _ := f.inv(mb, "review-records", "cli-attempts", head)
				return inv
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inv := c.setup(t)
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			inv.Path = os.Getenv("PATH")
			run := func(at int) (string, error) {
				t.Helper()
				for name, data := range map[string]string{count: "0", stopAt: strconv.Itoa(at)} {
					if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				_ = os.Remove(started)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				go func() {
					for ctx.Err() == nil {
						if _, err := os.Stat(started); err == nil {
							cancel()
							return
						}
						time.Sleep(5 * time.Millisecond)
					}
				}()
				var stdout, stderr strings.Builder
				inv.Stdout, inv.Stderr = &stdout, &stderr
				_, err := runWithErr(ctx, inv)
				return stdout.String(), err
			}
			whole, err := run(0)
			if err != nil || whole == c.failOut {
				t.Fatalf("the run without a stop = %q, %v, so the case checks nothing", whole, err)
			}
			data, err := os.ReadFile(count) //nolint:gosec // the fake git's counter under t.TempDir
			if err != nil {
				t.Fatal(err)
			}
			calls, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil || calls < 2 {
				t.Fatalf("git calls = %q, %v", data, err)
			}
			for at := 1; at <= calls; at++ {
				if out, err := run(at); err == nil || out != c.failOut {
					t.Errorf("stopped at git call %d of %d: got %q, %v; want %q and an error", at, calls, out, err, c.failOut)
				}
			}
		})
	}
}

// TestObjectReadNameWithLF checks that a name holding LF, which git reads
// as a revision (here <id>^{/<text>}, the commit reachable from <id> whose
// message matches <text>), is not resolved: the batch does not take it, so
// high-review fails on the safe side with RUN, though git resolves the name
// and the run with the commit's ID prints SKIP. The name is BASE of
// high-review, the one name decide reads as a revision without requiring
// 40 hexadecimal characters.
func TestObjectReadNameWithLF(t *testing.T) {
	t.Parallel()
	f, mb := setupHighReviewRepo(t, readTestdata(t, "markers_high.md"))
	f.write("work.txt", []byte("step 1\n"))
	x1 := f.commit("step 1")
	f.commit("record\n\nHigh review: done " + mb[:12] + ".." + x1[:12] + " (critical 0, major 0, minor 0)")
	// lfName names mb by a message search ending in the LF after "init".
	lfName := mb + "^{/init\n}"
	if got := strings.TrimSpace(f.git("rev-parse", "--verify", "--quiet", lfName+"^{commit}")); got != mb {
		t.Fatalf("git resolves %q to %q, want %s, so the case checks nothing", lfName, got, mb)
	}
	run := func(base string) (string, error) {
		inv, stdout, _ := f.inv(mb, "high-review", testPlanPath, "1", base)
		_, err := runWithErr(context.Background(), inv)
		return stdout.String(), err
	}
	if got, err := run(mb); err != nil || !strings.HasPrefix(got, "SKIP ") {
		t.Fatalf("the run with BASE as an ID = %q, %v; want SKIP, so the case checks nothing", got, err)
	}
	if got, err := run(lfName); got != highReviewRunOut || !errors.Is(err, errGit) {
		t.Errorf("got stdout=%q err=%v, want %q and errGit", got, err, highReviewRunOut)
	}
}

// TestObjectReadOutsideRepository checks that an object read git fails
// is errGit: the client runs in a directory that is not a repository, where
// git cat-file --batch exits 128. Each read has its own client, so each
// reaches git rather than a batch an earlier failure broke.
func TestObjectReadOutsideRepository(t *testing.T) {
	t.Parallel()
	f := newRepoFixture(t)
	inv, _, _ := f.inv(emptyTreeID)
	dir := t.TempDir()
	ctx := context.Background()
	if out, err := batchedClient(t, inv, dir, nil).catFileBlob(ctx, "HEAD", "a.txt"); !errors.Is(err, errGit) {
		t.Errorf("catFileBlob = %q, %v; want errGit", out, err)
	}
	s := &rrState{g: batchedClient(t, inv, dir, nil)}
	if typ, err := s.objectType(emptyTreeID); !errors.Is(err, errGit) {
		t.Errorf("objectType = %q, %v; want errGit", typ, err)
	}
}
