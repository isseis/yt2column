//go:build test

package fixprguard

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// baselineFile is the path of the prompt's baseline record.
func (k relayTake) baselineFile() string {
	return filepath.Join(k.r.Dir, ".git", relayBaselineName(k.prompt.PromptID))
}

// changeDigit replaces the hex digit at the start of a value with another
// one, so the value keeps its form.
func changeDigit(value string) string {
	if value[0] == '0' {
		return "1" + value[1:]
	}
	return "0" + value[1:]
}

// alterLastValue changes the last value of a record and keeps its form.
func alterLastValue(record string) string {
	i := strings.LastIndex(record, ".") + 1
	return record[:i] + changeDigit(record[i:])
}

// TestOpenRelayBaseline: each condition alone refuses the record as
// ErrRecordChanged, wrapping neither ErrGitFailed nor ErrInvalidInput, which
// would name another stop kind or exit 2.
func TestOpenRelayBaseline(t *testing.T) {
	t.Parallel()
	k := newRelayTake(t)
	good := readTestFile(t, k.baselineFile())
	fields := strings.SplitN(good, ".", 4)
	if record, err := k.w.openRelayBaseline(k.prompt.Token); err != nil || string(record.content()) != good || record.prompt() != k.prompt.PromptID {
		t.Fatalf("openRelayBaseline = %+v, %v", record, err)
	}
	// The other spellings of the last of 22 characters: 128 bits leave it
	// four bits that must be zero.
	sum := k.prompt.Token.recordSum
	last := "A"
	if strings.HasSuffix(sum, last) {
		last = "Q"
	}
	put := func(content string) func(t *testing.T, name string) {
		return func(t *testing.T, name string) { writeFile(t, name, content) }
	}
	// formOnly pairs content with the token that names it, so only the form
	// check can refuse it.
	type row struct {
		name  string
		token RelayToken
		// word is the diagnostic's last word, which the guide documents.
		word  string
		place func(t *testing.T, name string)
	}
	formOnly := func(name, content string) row {
		return row{"form_" + name, newRelayToken(k.prompt.PromptID, relayRecordSum([]byte(content))), recordMismatch, put(content)}
	}
	for _, tc := range []row{
		{"missing", k.prompt.Token, recordMissing, func(*testing.T, string) {}},
		{"link", k.prompt.Token, recordUnreadable, func(t *testing.T, name string) {
			target := filepath.Join(t.TempDir(), "copy")
			writeFile(t, target, good)
			symlink(t, target, name)
		}},
		{"directory", k.prompt.Token, recordUnreadable, mkdir},
		{"fifo", k.prompt.Token, recordUnreadable, mkfifo},
		{"no_permission", k.prompt.Token, recordUnreadable, func(t *testing.T, name string) {
			requireNonRoot(t)
			writeFile(t, name, good)
			chmodForTest(t, name, 0)
		}},
		{"over_the_cap", k.prompt.Token, recordUnreadable, put(good + strings.Repeat("x", maxRelayBaselineBytes))},
		// The form is kept, so only the digest can refuse these.
		{"first_value_altered", k.prompt.Token, recordMismatch, put(changeDigit(good))},
		{"last_value_altered", k.prompt.Token, recordMismatch, put(alterLastValue(good))},
		{"digest_last_character", newRelayToken(k.prompt.PromptID, sum[:len(sum)-1]+last), recordMismatch, put(good)},
		formOnly("empty", ""),
		formOnly("no_line_end", strings.TrimSuffix(good, "\n")),
		formOnly("two_line_ends", good+"\n"),
		formOnly("value_missing", strings.Join(fields[1:], ".")),
		formOnly("digest_upper_case", "A"+good[1:]),
		formOnly("ops_digest_short", strings.Join([]string{fields[0], fields[1], fields[2][1:], fields[3]}, ".")),
		formOnly("begin_baseline", strings.Replace(good, "."+relayBaselineVersion+".", "."+baselineVersion+".", 1)),
		formOnly("baseline_value_short", strings.TrimSuffix(good, good[len(good)-2:])+"\n"),
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := k.baselineFile()
			if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatal(err)
			}
			tc.place(t, name)
			_, err := k.w.openRelayBaseline(tc.token)
			if !errors.Is(err, ErrRecordChanged) || errors.Is(err, ErrGitFailed) || errors.Is(err, ErrInvalidInput) {
				t.Errorf("openRelayBaseline = %v, want ErrRecordChanged alone", err)
			}
			if err != nil && !strings.HasSuffix(err.Error(), ": "+tc.word) {
				t.Errorf("openRelayBaseline = %v, want the word %q", err, tc.word)
			}
		})
	}
}

// relaySubcommand is one take-phase subcommand called with arguments that
// pass every check before the baseline record. The one output file, take's
// findings file, goes in the repository, where treeState sees it. textFile,
// when set, calls it with a text file it refuses instead.
type relaySubcommand struct {
	name string
	run  func(t *testing.T, f relayFix, w *Worktree, gh *GitHub) error
	// textFile is nil for a subcommand that takes no text file.
	textFile func(t *testing.T, f relayFix, w *Worktree, gh *GitHub) error
}

// relaySubcommands lists the six subcommands that take a token.
func relaySubcommands() []relaySubcommand {
	judged := JudgedSetID(strings.Repeat("a", 64))
	commit := strings.Repeat("1", 40)
	finish := func(body string) func(t *testing.T, f relayFix, w *Worktree, _ *GitHub) error {
		return func(t *testing.T, f relayFix, w *Worktree, _ *GitHub) error {
			_, err := w.RelayFinish(t.Context(), f.request(t, judged, "", body))
			return err
		}
	}
	section := func(text string) func(t *testing.T, f relayFix, w *Worktree, gh *GitHub) error {
		return func(t *testing.T, f relayFix, w *Worktree, gh *GitHub) error {
			_, err := w.RelaySection(t.Context(), gh, f.sectionRequest(t, text, commit, false))
			return err
		}
	}
	return []relaySubcommand{
		{"take", func(t *testing.T, f relayFix, w *Worktree, gh *GitHub) error {
			_, err := w.RelayTake(t.Context(), gh, RelayTakeRequest{PR: relayArg(t), Token: f.prompt.Token, FindingsOut: filepath.Join(f.r.Dir, "findings.md")})
			return err
		}, nil},
		{"changes", func(t *testing.T, f relayFix, w *Worktree, _ *GitHub) error {
			_, err := w.RelayChanges(t.Context(), RelayChangesRequest{PR: mustPR(t), Token: f.prompt.Token, ResultDigest: f.digest, Fix: []int{1}})
			return err
		}, nil},
		{"finish", finish(relayFixBody), finish("F1: closes #1\n")},
		{"record", func(t *testing.T, f relayFix, w *Worktree, _ *GitHub) error {
			_, err := w.RelayRecord(t.Context(), RelayRecordRequest{PR: mustPR(t), Token: f.prompt.Token, ResultDigest: f.digest, Counts: oneNecessary, Fixed: []int{1}})
			return err
		}, nil},
		{"push", func(t *testing.T, f relayFix, w *Worktree, gh *GitHub) error {
			_, err := w.RelayPush(t.Context(), gh, RelayPushRequest{PR: relayArg(t), Token: f.prompt.Token, ResultDigest: f.digest, Commit: commit})
			return err
		}, nil},
		{"section", section(sectionText), section("# heading\n")},
	}
}

// treeState maps every path under dir, the git directory included, to its
// mode, modification time, and content.
func treeState(t *testing.T, dir string) map[string]string {
	t.Helper()
	state := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		content := ""
		if info.Mode().IsRegular() {
			content = readTestFile(t, path)
		}
		state[path] = info.Mode().String() + " " + info.ModTime().String() + "\n" + content
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// TestRelayRecordChangedStops: every subcommand that takes a token stops on
// an altered, removed, or swapped baseline record before it starts git or gh
// and with no file changed.
func TestRelayRecordChangedStops(t *testing.T) {
	t.Parallel()
	for _, change := range []struct {
		name string
		make func(t *testing.T, f relayFix)
	}{
		{"altered", func(t *testing.T, f relayFix) {
			writeFile(t, f.baselineFile(), alterLastValue(readTestFile(t, f.baselineFile())))
		}},
		{"removed", func(t *testing.T, f relayFix) {
			if err := os.Remove(f.baselineFile()); err != nil {
				t.Fatal(err)
			}
		}},
		{"swapped", func(t *testing.T, f relayFix) {
			// Another prompt of the same state: only the prompt file's digest
			// differs.
			if err := os.Remove(filepath.Join(f.r.Dir, ".git", relayRecords(f.prompt.PromptID).begin)); err != nil {
				t.Fatal(err)
			}
			other := newRelayTakeIn(t, f.r)
			writeFile(t, f.baselineFile(), readTestFile(t, other.baselineFile()))
		}},
	} {
		t.Run(change.name, func(t *testing.T) {
			t.Parallel()
			f := newRelayFix(t)
			change.make(t, f)
			before := treeState(t, f.r.Dir)
			for _, sub := range relaySubcommands() {
				w, router := newTestWorktree(t, f.r.Dir, f.r.Home)
				// The fake gh has no step, so a call to it fails the test.
				gh, _ := relayGH(t)
				err := sub.run(t, f, w, gh)
				if !errors.Is(err, ErrRecordChanged) {
					t.Errorf("%s = %v, want ErrRecordChanged", sub.name, err)
				}
				if _, ok := errors.AsType[*RelayBaselineError](err); ok {
					t.Errorf("%s: the error carries a baseline that was not checked", sub.name)
				}
				if len(router.Calls) != 0 {
					t.Errorf("%s started %v", sub.name, router.Calls)
				}
			}
			after := treeState(t, f.r.Dir)
			for path, state := range after {
				if before[path] != state {
					t.Errorf("%s was written", path)
				}
			}
			if len(after) != len(before) {
				t.Errorf("%d paths, want %d", len(after), len(before))
			}
		})
	}
}

// TestRelayRecordCheckOrder: the baseline record is checked after the text
// files the caller passes and before the prompt file.
func TestRelayRecordCheckOrder(t *testing.T) {
	t.Parallel()
	f := newRelayFix(t)
	appendFile(t, filepath.Join(f.r.Dir, f.prompt.PromptFile), "more\n")
	writeFile(t, f.baselineFile(), alterLastValue(readTestFile(t, f.baselineFile())))
	for _, sub := range relaySubcommands() {
		w, _ := newTestWorktree(t, f.r.Dir, f.r.Home)
		gh, _ := relayGH(t)
		if err := sub.run(t, f, w, gh); !errors.Is(err, ErrRecordChanged) || errors.Is(err, ErrPromptChanged) {
			t.Errorf("%s with a changed prompt file = %v, want ErrRecordChanged", sub.name, err)
		}
		if sub.textFile == nil {
			continue
		}
		if err := sub.textFile(t, f, w, gh); !errors.Is(err, ErrInvalidInput) || errors.Is(err, ErrRecordChanged) {
			t.Errorf("%s with a refused text file = %v, want ErrInvalidInput", sub.name, err)
		}
	}
}

// TestRelayGitDirMoved: .git pointed at a copy of the git directory, records
// included, passes the record's check and stops at the comparison, whose
// error carries the baseline; pointed at a git directory without the record,
// it stops at the record; and .git of no known form stops with no baseline.
func TestRelayGitDirMoved(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		// gitFile is the content of .git once the git directory is at moved.
		gitFile func(moved string) string
		// without removes the baseline record from the moved directory.
		without bool
		want    error
		checked bool
	}{
		{"copy_with_record", func(moved string) string { return "gitdir: " + moved + "\n" }, false, ErrGitStateChanged, true},
		{"copy_without_record", func(moved string) string { return "gitdir: " + moved + "\n" }, true, ErrRecordChanged, false},
		// The place .git names does not exist.
		{"nowhere", func(moved string) string { return "gitdir: " + moved + "-none\n" }, false, ErrRecordChanged, false},
		{"not_locatable", func(string) string { return "not a git file\n" }, false, ErrGitStateChanged, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newRelayFix(t)
			moved := filepath.Join(t.TempDir(), "moved")
			gitDir := filepath.Join(f.r.Dir, ".git")
			if err := os.Rename(gitDir, moved); err != nil {
				t.Fatal(err)
			}
			writeFile(t, gitDir, tc.gitFile(moved))
			if tc.without {
				if err := os.Remove(filepath.Join(moved, relayBaselineName(f.prompt.PromptID))); err != nil {
					t.Fatal(err)
				}
			}
			_, _, err := f.run(t)
			if !errors.Is(err, tc.want) {
				t.Fatalf("RelayTake = %v, want %v", err, tc.want)
			}
			if tc.want == ErrGitStateChanged {
				wantStateParts(t, err, PartConfig)
			}
			if _, ok := errors.AsType[*RelayBaselineError](err); ok != tc.checked {
				t.Errorf("the error carries a baseline: %t, want %t", ok, tc.checked)
			}
		})
	}
}

// TestRelayBaselineAfterCommit: a stop after relay-finish's or relay-record's
// commit carries the checked baseline as well. The stops themselves are the
// after-commit tests' of the two subcommands; new here are the baseline and
// that the stop came after the commit.
func TestRelayBaselineAfterCommit(t *testing.T) {
	t.Parallel()
	wantBaseline := func(t *testing.T, f relayFix, err error) {
		t.Helper()
		wantStateParts(t, err, PartBranch)
		baselineErr, ok := errors.AsType[*RelayBaselineError](err)
		if !ok || !strings.HasSuffix(readTestFile(t, f.baselineFile()), "."+baselineErr.Baseline().String()+"\n") {
			t.Errorf("err = %v, want one with the record's baseline", err)
		}
	}
	t.Run("finish", func(t *testing.T) {
		t.Parallel()
		r := newRelayRepo(t)
		r.WriteHook("post-commit", "git switch -q -c moved\n")
		f := newRelayFixIn(t, r)
		fixTestFile(f.r.testRepo)
		changes := f.mustChanges(t)
		_, router, err := f.finish(t, f.request(t, changes.JudgedSet, "", relayFixBody), buildCheckSteps()...)
		wantBaseline(t, f, err)
		if !slices.Contains(router.Calls, gitCommand+" commit") {
			t.Error("relay-finish stopped before its commit")
		}
	})
	t.Run("record", func(t *testing.T) {
		t.Parallel()
		r := newRelayRepo(t)
		r.WriteHook("post-commit", "git log -1 --format=%s | grep -q '^chore: record' || exit 0\ngit switch -q -c moved\n")
		f := newRelayFixedIn(t, r)
		_, err := f.record(t, oneNecessary, 1)
		wantBaseline(t, f.relayFix, err)
		if f.r.Head() == f.fix {
			t.Error("relay-record stopped before its commit")
		}
	})
}
