//go:build test

package decide

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

// fakeStream answers a batch with fixed output and records what the batch
// wrote and how it was stopped.
type fakeStream struct {
	out     *bytes.Reader
	written bytes.Buffer
	closes  int
	kills   int
}

func newFakeStream(out string) *fakeStream { return &fakeStream{out: bytes.NewReader([]byte(out))} }

func (f *fakeStream) Write(p []byte) (int, error) { return f.written.Write(p) }
func (f *fakeStream) Read(p []byte) (int, error)  { return f.out.Read(p) }
func (f *fakeStream) Close() error                { f.closes++; return nil }
func (f *fakeStream) Kill() error                 { f.kills++; return nil }

const (
	batchTestID  = "0123456789abcdef0123456789abcdef01234567"
	batchOtherID = "89abcdef0123456789abcdef0123456789abcdef"
)

// TestCatFileBatchAnswers reads one answer of each accepted form and of
// each rejected form of the architecture's table through a fake process.
func TestCatFileBatchAnswers(t *testing.T) {
	t.Parallel()
	accepted := []struct {
		name, query, out string
		want             batchResult
	}{
		{"found", "HEAD", batchTestID + " blob 3\nabc\n", batchResult{kind: batchFound, id: batchTestID, objType: "blob", content: []byte("abc")}},
		{"found empty", "HEAD", batchTestID + " tree 0\n\n", batchResult{kind: batchFound, id: batchTestID, objType: "tree", content: []byte{}}},
		{"found by its ID", batchTestID, batchTestID + " commit 1\nx\n", batchResult{kind: batchFound, id: batchTestID, objType: objectCommit, content: []byte("x")}},
		{"found tag", "v1", batchTestID + " tag 1\nx\n", batchResult{kind: batchFound, id: batchTestID, objType: "tag", content: []byte("x")}},
		{"missing", "a b", "a b missing\n", batchResult{kind: batchMissing}},
		{"ambiguous", "0123", "0123 ambiguous\n", batchResult{kind: batchAmbiguous}},
	}
	for _, c := range accepted {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fs := newFakeStream(c.out)
			b := newCatFileBatch(context.Background(), fs)
			got, err := b.read(c.query)
			if err != nil || got.kind != c.want.kind || got.id != c.want.id || got.objType != c.want.objType || !bytes.Equal(got.content, c.want.content) {
				t.Fatalf("read = %+v, %v; want %+v", got, err, c.want)
			}
			if fs.written.String() != c.query+"\n" {
				t.Errorf("written = %q, want the query and LF", fs.written.String())
			}
			if err := b.close(); err != nil || fs.closes != 1 || fs.kills != 0 {
				t.Errorf("close = %v with %d closes, %d kills; want one Close", err, fs.closes, fs.kills)
			}
		})
	}

	long := strings.Repeat("x", len("HEAD")+batchHeaderSlack+1)
	rejected := []struct{ name, query, out string }{
		{"EOF before the answer", "HEAD", ""},
		{"line without LF", "HEAD", "HEAD missing"},
		{"found line without LF", "HEAD", batchTestID + " blob 0"},
		{"missing for another query", "HEAD", "HEAD~ missing\n"},
		{"ambiguous for another query", "HEAD", "HEA ambiguous\n"},
		{"other word", "HEAD", "HEAD gone\n"},
		{"two fields", "HEAD", batchTestID + " blob\n"},
		{"four fields", "HEAD", batchTestID + " blob 1 x\nx\n"},
		{"upper-case ID", "HEAD", strings.ToUpper(batchTestID) + " blob 1\nx\n"},
		{"short ID", "HEAD", batchTestID[:39] + " blob 1\nx\n"},
		{"unknown type", "HEAD", batchTestID + " note 1\nx\n"},
		{"size not decimal", "HEAD", batchTestID + " blob 0x1\nx\n"},
		{"size with a sign", "HEAD", batchTestID + " blob +1\nx\n"},
		{"size with a leading 0", "HEAD", batchTestID + " blob 01\nx\n"},
		{"size out of range", "HEAD", batchTestID + " blob 99999999999999999999\nx\n"},
		{"size max int truncated", "HEAD", batchTestID + " blob 9223372036854775807\n"},
		{"content cut short", "HEAD", batchTestID + " blob 4\nabc"},
		{"no LF after the content", "HEAD", batchTestID + " blob 3\nabcd\n"},
		{"content then EOF", "HEAD", batchTestID + " blob 3\nabc"},
		{"answer for another ID", batchTestID, batchOtherID + " commit 1\nx\n"},
		{"line past the cap", "HEAD", long + "\n"},
		{"double space", "HEAD", batchTestID + "  blob 1\nx\n"},
	}
	for _, c := range rejected {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			// A second, well-formed answer follows output that ends in LF, so
			// a read that went on after the rejection would find one; other
			// output ends the stream.
			out := c.out
			if strings.HasSuffix(out, "\n") {
				out += "HEAD missing\n"
			}
			fs := newFakeStream(out)
			b := newCatFileBatch(context.Background(), fs)
			if got, err := b.read(c.query); !errors.Is(err, errGit) {
				t.Fatalf("read = %+v, %v; want errGit", got, err)
			}
			written := fs.written.Len()
			if got, err := b.read("HEAD"); !errors.Is(err, errGit) || !errors.Is(err, errBatchBroken) {
				t.Errorf("read after the rejection = %+v, %v; want errGit of a broken batch", got, err)
			}
			if fs.written.Len() != written {
				t.Errorf("the read after the rejection wrote %q to the process", fs.written.Bytes()[written:])
			}
			if err := b.close(); err != nil || fs.kills != 1 || fs.closes != 0 {
				t.Errorf("close = %v with %d closes, %d kills; want one Kill", err, fs.closes, fs.kills)
			}
		})
	}
}

// TestCatFileBatchLineCap checks that the first line of an answer is read
// only up to its cap, so an endless line is not read whole.
func TestCatFileBatchLineCap(t *testing.T) {
	t.Parallel()
	const total = 1 << 20
	fs := newFakeStream(strings.Repeat("x", total) + "\n")
	b := newCatFileBatch(context.Background(), fs)
	if _, err := b.read("HEAD"); !errors.Is(err, errGit) {
		t.Fatalf("read = %v, want errGit", err)
	}
	// The batch's reader buffers ahead, so allow it one buffer past the cap.
	if read := total + 1 - fs.out.Len(); read > len("HEAD")+batchHeaderSlack+8192 {
		t.Errorf("read %d bytes of an endless line, want at most the cap and one buffer", read)
	}
}

// TestCatFileBatchQueriesNotSent checks that a query the batch must not
// take fails without reaching the process.
func TestCatFileBatchQueriesNotSent(t *testing.T) {
	t.Parallel()
	for _, q := range []string{"", "-x", "a\nb", "a\rb", "a\x00b", "a\r"} {
		fs := newFakeStream("HEAD missing\n")
		b := newCatFileBatch(context.Background(), fs)
		if _, err := b.read(q); !errors.Is(err, errGit) {
			t.Errorf("read(%q) = %v, want errGit", q, err)
		}
		if fs.written.Len() != 0 {
			t.Errorf("read(%q) wrote %q", q, fs.written.String())
		}
	}
}

// TestCatFileBatchContextDone checks that a read under a done context fails
// and breaks the batch, both before the exchange and when the context ends
// during it.
func TestCatFileBatchContextDone(t *testing.T) {
	t.Parallel()
	t.Run("before", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		fs := newFakeStream("HEAD missing\n")
		b := newCatFileBatch(ctx, fs)
		if _, err := b.read("HEAD"); !errors.Is(err, errGit) || !errors.Is(err, context.Canceled) {
			t.Errorf("read = %v, want errGit and context.Canceled", err)
		}
		if fs.written.Len() != 0 || !b.broken {
			t.Errorf("written %q, broken %v; want nothing written and a broken batch", fs.written.String(), b.broken)
		}
	})
	t.Run("during", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		fs := &cancelOnRead{fakeStream: newFakeStream("HEAD missing\n"), cancel: cancel}
		b := newCatFileBatch(ctx, fs)
		if _, err := b.read("HEAD"); !errors.Is(err, errGit) || !errors.Is(err, context.Canceled) {
			t.Errorf("read = %v, want errGit and context.Canceled: an answer read as the context ended is not used", err)
		}
		if !b.broken {
			t.Error("the batch is not broken")
		}
	})
}

// cancelOnRead ends a context at the first read of the answer.
type cancelOnRead struct {
	*fakeStream
	cancel context.CancelFunc
}

func (c *cancelOnRead) Read(p []byte) (int, error) {
	c.cancel()
	return c.fakeStream.Read(p)
}

// fakeBatch is an objectBatch whose close fails with closeErr.
type fakeBatch struct {
	closeErr error
	closes   int
}

func (f *fakeBatch) read(string) (batchResult, error) { return batchResult{kind: batchMissing}, nil }
func (f *fakeBatch) close() error                     { f.closes++; return f.closeErr }

// TestBatchSlotClose checks the order of failures at close: the
// evaluation's own failure comes first, and a failed close is reported as
// errGit only when there is no other failure; a closed slot reads no more.
func TestBatchSlotClose(t *testing.T) {
	t.Parallel()
	closeErr := errors.New("close failed")
	evalErr := errors.New("evaluation failed")
	newSlot := func(fb *fakeBatch) *batchSlot {
		slot := newBatchSlot(context.Background(), Invocation{startBatch: func(context.Context, string, []string, []string) (objectBatch, error) {
			return fb, nil
		}})
		newBatchedGitClient(slot, "", nil, nil)
		if _, err := slot.read("HEAD"); err != nil {
			t.Fatal(err)
		}
		return slot
	}
	t.Run("close fails alone", func(t *testing.T) {
		t.Parallel()
		fb := &fakeBatch{closeErr: closeErr}
		slot := newSlot(fb)
		var err error
		slot.closeInto(&err)
		if !errors.Is(err, errGit) || !errors.Is(err, closeErr) || fb.closes != 1 {
			t.Errorf("err = %v after %d closes, want errGit wrapping the close failure after one", err, fb.closes)
		}
		if _, readErr := slot.read("HEAD"); !errors.Is(readErr, errGit) {
			t.Errorf("read after close = %v, want errGit", readErr)
		}
		var again error
		slot.closeInto(&again)
		if again != nil || fb.closes != 1 {
			t.Errorf("second close = %v after %d closes, want nothing closed again", again, fb.closes)
		}
	})
	t.Run("evaluation failed first", func(t *testing.T) {
		t.Parallel()
		fb := &fakeBatch{closeErr: closeErr}
		slot := newSlot(fb)
		err := evalErr
		slot.closeInto(&err)
		if err != evalErr || fb.closes != 1 { //nolint:errorlint // the same error value must be kept
			t.Errorf("err = %v after %d closes, want the evaluation's failure unchanged after one", err, fb.closes)
		}
	})
	t.Run("not started", func(t *testing.T) {
		t.Parallel()
		started := false
		slot := newBatchSlot(context.Background(), Invocation{startBatch: func(context.Context, string, []string, []string) (objectBatch, error) {
			started = true
			return &fakeBatch{}, nil
		}})
		var err error
		slot.closeInto(&err)
		if err != nil || started {
			t.Errorf("close of an unused slot = %v, started %v; want nothing", err, started)
		}
	})
	t.Run("start fails", func(t *testing.T) {
		t.Parallel()
		startErr := errors.New("start failed")
		calls := 0
		slot := newBatchSlot(context.Background(), Invocation{startBatch: func(context.Context, string, []string, []string) (objectBatch, error) {
			calls++
			return nil, startErr
		}})
		g := newBatchedGitClient(slot, "", nil, nil)
		for range 2 {
			if _, err := g.batchRead("HEAD"); !errors.Is(err, startErr) {
				t.Errorf("read = %v, want the start failure", err)
			}
		}
		if calls != 1 {
			t.Errorf("start called %d times, want once", calls)
		}
	})
	t.Run("second client", func(t *testing.T) {
		t.Parallel()
		slot := newBatchSlot(context.Background(), Invocation{startBatch: func(context.Context, string, []string, []string) (objectBatch, error) {
			return &fakeBatch{}, nil
		}})
		newBatchedGitClient(slot, "", nil, nil)
		g := newBatchedGitClient(slot, "", nil, nil)
		if _, err := g.batchRead("HEAD"); !errors.Is(err, errGit) {
			t.Errorf("read through a slot bound twice = %v, want errGit", err)
		}
	})
	t.Run("client without a batch", func(t *testing.T) {
		t.Parallel()
		if _, err := newGitClient("", nil, nil).batchRead("HEAD"); !errors.Is(err, errGit) {
			t.Errorf("read = %v, want errGit", err)
		}
	})
}

// TestObjectBatchSameAnswers checks that each read through the batch
// returns what the command it replaces returns, run on the same
// repository, for each kind of answer and for a name starting with '-',
// which both refuse. A path with LF or CR, which the command reads, fails
// without reaching git and leaves the batch usable.
func TestObjectBatchSameAnswers(t *testing.T) {
	t.Parallel()
	f, root := newRepoOnRoot(t, collisionCommitA)
	other := f.writeObject("commit", collisionCommit(collisionCommitB))
	f.write("dir/file.txt", []byte("file\n"))
	f.write("a\nb.txt", []byte("lf\n"))
	f.write("a\rb.txt", []byte("cr\n"))
	f.write("-dash.txt", []byte("dash\n"))
	head := f.commit("second\n\nbody line\r\n")
	f.git("tag", "-a", "-m", "tag", "v1", head)
	f.git("update-ref", "refs/heads/-dash", head)
	tree := strings.TrimSpace(f.git("rev-parse", "HEAD^{tree}"))
	blob := strings.TrimSpace(f.git("rev-parse", "HEAD:dir/file.txt"))
	requirePrefixObjects(t, f, root[:12], root, other)
	inv, _, _ := f.inv(head)
	ctx := context.Background()
	g := batchedClient(t, inv, f.dir, nil)
	direct := newGitClient(f.dir, gitEnv(inv), nil)

	// The commands the batch replaces, as the reads ran them before.
	oldVerify := func(spec string) (string, bool) {
		out, err := direct.run(ctx, "rev-parse", "--verify", "--quiet", spec+"^{commit}")
		return strings.TrimSuffix(string(out), "\n"), err == nil
	}
	oldBytes := func(args ...string) ([]byte, bool) {
		out, err := direct.run(ctx, args...)
		return out, err == nil
	}

	for _, spec := range []string{head, head[:12], "HEAD", "v1", "refs/tags/v1", tree, blob, root[:12], "nothing", "HEAD~5", "-dash"} {
		want, wantOK := oldVerify(spec)
		got, err := g.verifyCommit(ctx, spec)
		if (err == nil) != wantOK || (wantOK && got != want) {
			t.Errorf("verifyCommit(%q) = %q, %v; the command gives %q, ok %v", spec, got, err, want, wantOK)
		}
		if spec == "-dash" {
			// resolveShortCommit is given only a record line's 12-hex ID.
			continue
		}
		id, ok, err := resolveShortCommit(g, spec)
		if err != nil || ok != wantOK || (wantOK && id != want) {
			t.Errorf("resolveShortCommit(%q) = %q, %v, %v; the command gives %q, ok %v", spec, id, ok, err, want, wantOK)
		}
	}
	for _, path := range []string{"dir/file.txt", "-dash.txt", "dir", "none.txt"} {
		want, wantOK := oldBytes("cat-file", "blob", head+":"+path)
		got, err := g.catFileBlob(ctx, head, path)
		if (err == nil) != wantOK || !bytes.Equal(got, want) {
			t.Errorf("catFileBlob(%q) = %q, %v; the command gives %q, ok %v", path, got, err, want, wantOK)
		}
	}
	for _, path := range []string{"a\nb.txt", "a\rb.txt"} {
		if _, ok := oldBytes("cat-file", "blob", head+":"+path); !ok {
			t.Fatalf("the command cannot read %q, so the case checks nothing", path)
		}
		if got, err := g.catFileBlob(ctx, head, path); !errors.Is(err, errGit) {
			t.Errorf("catFileBlob(%q) = %q, %v; want errGit", path, got, err)
		}
		if got, err := g.catFileBlob(ctx, head, "dir/file.txt"); err != nil || string(got) != "file\n" {
			t.Errorf("catFileBlob after %q = %q, %v; want the batch still usable", path, got, err)
		}
	}
	for _, id := range []string{head, root, tree, blob, strings.Repeat("1", 40), "-dash"} {
		want, wantOK := oldBytes("cat-file", objectCommit, id)
		got, err := g.commitObject(id)
		if (err == nil) != wantOK || !bytes.Equal(got, want) {
			t.Errorf("commitObject(%q) = %q, %v; the command gives %q, ok %v", id, got, err, want, wantOK)
		}
	}
	s := &rrState{g: g}
	for _, name := range []string{head, tree, blob, "v1", "HEAD", root[:12], "nothing", "-dash"} {
		out, wantOK := oldBytes("cat-file", "-t", name)
		want := strings.TrimSuffix(string(out), "\n")
		got, err := s.objectType(name)
		if (err == nil) != wantOK || got != want {
			t.Errorf("objectType(%q) = %q, %v; the command gives %q, ok %v", name, got, err, want, wantOK)
		}
	}
}

// TestBatchClosedOnEveryPath runs each function that owns a batch on a
// path that succeeds or fails late and on one that fails at the batch's
// first read, and checks that each run closed every batch it started
// before it returned.
func TestBatchClosedOnEveryPath(t *testing.T) {
	t.Parallel()
	f, mb := setupReviewRecordsRepo(t, readTestdata(t, "markers_high.md"))
	f.write("work.txt", []byte("step 1\n"))
	head := f.commit("step 1")
	noObject := strings.Repeat("1", 40)
	runs := []struct {
		name string
		args []string
	}{
		{"coverage", []string{"review-records", "coverage", "none", head}},
		{"unreviewed", []string{"review-records", "unreviewed", head}},
		{"cross-check", []string{"review-records", "cross-check", "launch", head, testPlanPath}},
		{"review-range", []string{"review-records", "review-range", head, testPlanPath, "heavy"}},
		{"cli-attempts", []string{"review-records", "cli-attempts", head}},
		{"cross-check-fixes", []string{"review-records", "cross-check-fixes", head}},
		{"merge-reference", []string{"review-records", "merge-reference", head, head}},
		{"merge-gate", []string{"review-records", "merge-gate", "none", head, testPlanPath, "heavy"}},
		{"relay-inputs", []string{"relay-inputs", head}},
		{"high-review", []string{"high-review", testPlanPath, "1", mb}},
		{"adr-candidates", []string{"adr-candidates"}},
	}
	for _, r := range runs {
		for _, om := range []string{mb, noObject} {
			t.Run(r.name+" origin/main "+om[:4], func(t *testing.T) {
				t.Parallel()
				inv, _, stderr := f.inv(om, r.args...)
				started, closed := 0, 0
				inv.startBatch = func(ctx context.Context, dir string, env, args []string) (objectBatch, error) {
					b, err := startCatFileBatch(ctx, dir, env, args)
					if err == nil {
						started++
						b = &countedBatch{objectBatch: b, onClose: func(bool) { closed++ }}
					}
					return b, err
				}
				_, err := runWithErr(context.Background(), inv)
				if om == noObject && err == nil {
					t.Fatalf("the run passed with origin/main naming no object, stderr %q", stderr.String())
				}
				if started != 1 || closed != 1 {
					t.Errorf("started %d batches and closed %d before returning (err %v); want one of each", started, closed, err)
				}
			})
		}
	}
}
