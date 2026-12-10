//go:build test

package decide

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// watchedRunner counts the git commands whose arguments hold match and
// fails the next failNext of them without running them.
type watchedRunner struct {
	inner    cmdrunner.InputRunner
	match    []string
	calls    int
	failNext int
}

var errInjected = errors.New("injected failure")

func (w *watchedRunner) watch(args []string) error {
	if !hasArgs(args, w.match) {
		return nil
	}
	w.calls++
	if w.failNext > 0 {
		w.failNext--
		return errInjected
	}
	return nil
}

func (w *watchedRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if err := w.watch(args); err != nil {
		return nil, err
	}
	return w.inner.Run(ctx, name, args...)
}

func (w *watchedRunner) RunInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	if err := w.watch(args); err != nil {
		return nil, err
	}
	return w.inner.RunInput(ctx, stdin, name, args...)
}

// memoState returns a state on a repository with commits c1 and c2 = c1's
// child and an orphan commit x, whose git commands matching match go
// through the returned runner.
func memoState(t *testing.T, match ...string) (s *rrState, w *watchedRunner, c1, c2, x string) {
	t.Helper()
	f := newRepoFixture(t)
	f.write("a.txt", []byte("1\n"))
	c1 = f.commit("c1")
	f.write("a.txt", []byte("2\n"))
	c2 = f.commit("c2")
	f.git("switch", "-q", "--orphan", "other")
	f.write("b.txt", []byte("x\n"))
	x = f.commit("x")
	inv, _, _ := f.inv(c1)
	g := batchedClient(t, inv, f.dir, reviewRecordsGitOverrides)
	w = &watchedRunner{inner: g.runner, match: match}
	g.runner = w
	return &rrState{g: g, refs: map[string]struct{}{}}, w, c1, c2, x
}

// TestRRStateIsAncestorKept checks that isAncestor runs git once per
// question, keyed by both commits, and keeps no failure.
func TestRRStateIsAncestorKept(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	t.Run("answers", func(t *testing.T) {
		t.Parallel()
		s, w, c1, c2, x := memoState(t, "merge-base", "--is-ancestor")
		// Each pair shares one commit with an earlier pair in the same
		// place, so a key of either commit alone returns a wrong answer.
		questions := []struct {
			ancestor, descendant string
			want                 bool
		}{{c1, c2, true}, {c1, x, false}, {x, c2, false}, {c2, c1, false}}
		for round := range 2 {
			for _, q := range questions {
				if got, err := s.isAncestor(ctx, q.ancestor, q.descendant); err != nil || got != q.want {
					t.Errorf("round %d: isAncestor(%.7s, %.7s) = %v, %v; want %v", round, q.ancestor, q.descendant, got, err, q.want)
				}
			}
		}
		if w.calls != len(questions) {
			t.Errorf("git ran %d times for %d questions asked twice, want once each", w.calls, len(questions))
		}
	})
	t.Run("failure", func(t *testing.T) {
		t.Parallel()
		s, w, c1, c2, _ := memoState(t, "merge-base", "--is-ancestor")
		w.failNext = 1
		if _, err := s.isAncestor(ctx, c1, c2); !errors.Is(err, errGit) {
			t.Fatalf("first isAncestor = %v, want errGit", err)
		}
		if got, err := s.isAncestor(ctx, c1, c2); err != nil || !got {
			t.Errorf("isAncestor after a failure = %v, %v; want the answer git gives", got, err)
		}
		if w.calls != 2 {
			t.Errorf("git ran %d times, want twice: a failure is not kept", w.calls)
		}
	})
}

// TestRRStateResolve12Kept checks that resolve12 asks git once per prefix,
// keyed by the whole prefix, and keeps no failure.
func TestRRStateResolve12Kept(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	t.Run("answers", func(t *testing.T) {
		t.Parallel()
		s, w, c1, c2, _ := memoState(t, "rev-parse")
		// Prefixes of two commits and of no object, each asked twice: a
		// key that does not tell the prefixes apart returns another
		// prefix's answer.
		none := strings.Repeat("f", 12)
		if strings.HasPrefix(c1, none) || strings.HasPrefix(c2, none) {
			t.Fatal("a commit starts with the prefix of no object, so the case checks nothing")
		}
		want := map[string]resolvedPrefix{c1[:12]: {c1, true}, c2[:12]: {c2, true}, none: {"", false}}
		for round := range 2 {
			for _, p := range []string{c1[:12], c2[:12], none} {
				id, ok, err := s.resolve12(ctx, p)
				if err != nil || id != want[p].id || ok != want[p].ok {
					t.Errorf("round %d: resolve12(%s) = %q, %v, %v; want %+v", round, p, id, ok, err, want[p])
				}
			}
		}
		if w.calls != len(want) {
			t.Errorf("git rev-parse ran %d times for %d prefixes asked twice, want once each", w.calls, len(want))
		}
	})
	t.Run("failure", func(t *testing.T) {
		t.Parallel()
		s, w, c1, _, _ := memoState(t, "rev-parse")
		w.failNext = 1
		if _, _, err := s.resolve12(ctx, c1[:12]); !errors.Is(err, errGit) {
			t.Fatalf("first resolve12 = %v, want errGit", err)
		}
		if id, ok, err := s.resolve12(ctx, c1[:12]); err != nil || !ok || id != c1 {
			t.Errorf("resolve12 after a failure = %q, %v, %v; want %s", id, ok, err, c1)
		}
		if w.calls != 2 {
			t.Errorf("git rev-parse ran %d times, want twice: a failure is not kept", w.calls)
		}
	})
}
