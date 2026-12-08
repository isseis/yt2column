package decide

// Temporary comparison of plan step 3-5: each batched read also runs the
// command it replaced and stops the run when the two answers differ. The
// next commit reverts this file and the renames that call it.

import (
	"bytes"
	"context"
	"fmt"
	"strings"
)

// compareBatch panics when the batched answer and the command's answer
// differ while the context is live.
func compareBatch(ctx context.Context, what string, newOK, oldOK bool, newVal, oldVal []byte) {
	if ctx.Err() != nil {
		return
	}
	if newOK != oldOK || (newOK && !bytes.Equal(newVal, oldVal)) {
		panic(fmt.Sprintf("batch comparison: %s: batch ok=%v %q, command ok=%v %q", what, newOK, newVal, oldOK, oldVal))
	}
}

// batchContext is the context of the client's batch, under which the
// reads without a context run.
func (g gitClient) batchContext() context.Context {
	if g.batch == nil {
		return context.Background()
	}
	return g.batch.ctx
}

func (g gitClient) verifyCommit(ctx context.Context, spec string) (string, error) {
	id, err := g.verifyCommitBatched(ctx, spec)
	out, oldErr := g.run(ctx, "rev-parse", "--verify", "--quiet", spec+"^{commit}")
	old := strings.TrimSuffix(string(out), "\n")
	compareBatch(ctx, "verifyCommit "+spec, err == nil, oldErr == nil && isHex40(old), []byte(id), []byte(old))
	return id, err
}

func (g gitClient) catFileBlob(ctx context.Context, rev, path string) ([]byte, error) {
	b, err := g.catFileBlobBatched(ctx, rev, path)
	old, oldErr := g.run(ctx, "cat-file", objectBlob, rev+":"+path)
	compareBatch(ctx, "catFileBlob "+rev+":"+path, err == nil, oldErr == nil, b, old)
	return b, err
}

func (g gitClient) commitObject(id string) ([]byte, error) {
	ctx := g.batchContext()
	b, err := g.commitObjectBatched(id)
	old, oldErr := g.run(ctx, "cat-file", objectCommit, id)
	compareBatch(ctx, "commitObject "+id, err == nil, oldErr == nil, b, old)
	return b, err
}

func (s *rrState) objectType(name string) (string, error) {
	ctx := s.g.batchContext()
	t, err := s.objectTypeBatched(name)
	out, oldErr := s.g.run(ctx, "cat-file", "-t", name)
	compareBatch(ctx, "objectType "+name, err == nil, oldErr == nil, []byte(t), bytes.TrimSuffix(out, []byte("\n")))
	return t, err
}

func resolveShortCommit(g gitClient, prefix string) (string, bool, error) {
	ctx := g.batchContext()
	id, ok, err := resolveShortCommitBatched(g, prefix)
	out, oldErr := g.run(ctx, "rev-parse", "--verify", "--quiet", prefix+"^{commit}")
	old := strings.TrimSuffix(string(out), "\n")
	oldOK := oldErr == nil && isHex40(old)
	// A failure other than not found is errGit on both sides; compare the
	// found answers and whether each found one.
	if err == nil {
		compareBatch(ctx, "resolveShortCommit "+prefix, ok, oldOK, []byte(id), []byte(old))
	}
	return id, ok, err
}
