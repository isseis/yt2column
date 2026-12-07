//go:build test

package fixprguard

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRelayPromptID(t *testing.T) {
	t.Parallel()
	t.Run("drawn_id_parses_back", func(t *testing.T) {
		t.Parallel()
		id, err := newRelayPromptID(bytes.NewReader([]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef}))
		if err != nil {
			t.Fatalf("newRelayPromptID: %v", err)
		}
		if got := id.String(); got != "relay-0123456789abcdef" {
			t.Errorf("String = %q", got)
		}
		parsed, err := ParseRelayPromptID(id.String())
		if err != nil || parsed != id {
			t.Errorf("ParseRelayPromptID = %v, %v", parsed, err)
		}
	})
	t.Run("short_random_source", func(t *testing.T) {
		t.Parallel()
		if _, err := newRelayPromptID(bytes.NewReader([]byte{1, 2, 3})); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("newRelayPromptID = %v, want io.ErrUnexpectedEOF", err)
		}
	})
	for _, s := range []string{
		"",
		"relay-",
		"0123456789abcdef",
		"relay-0123456789abcde",
		"relay-0123456789abcdef0",
		"relay-0123456789ABCDEF",
		"Relay-0123456789abcdef",
		"relay_0123456789abcdef",
		"relay-0123456789abcdeg",
		" relay-0123456789abcdef",
	} {
		t.Run("rejects_"+s, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseRelayPromptID(s); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("ParseRelayPromptID(%q) = %v, want ErrInvalidInput", s, err)
			}
		})
	}
}

// mustRelayToken takes a relay baseline and the state outside it of r and
// returns a take token for them, with a fixed prompt ID and prompt digest.
func mustRelayToken(t *testing.T, r *testRepo) RelayToken {
	t.Helper()
	w, _ := newTestWorktree(t, r.Dir, r.Home)
	base, err := w.baselineOf(t.Context(), baselineRelay)
	if err != nil {
		t.Fatalf("baselineOf: %v", err)
	}
	extra, err := w.relayExtra(t.Context())
	if err != nil {
		t.Fatalf("relayExtra: %v", err)
	}
	prompt, err := ParseRelayPromptID("relay-0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	return newRelayToken(prompt, strings.Repeat("a", digestLength), extra, base)
}

func TestRelayTokenRoundTrip(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	token := mustRelayToken(t, r)
	parsed, err := ParseRelayToken(token.String())
	if err != nil {
		t.Fatalf("ParseRelayToken: %v", err)
	}
	if parsed != token {
		t.Errorf("round trip changed the token: %q", parsed.String())
	}
	if got := (RelayToken{}).String(); got != "" {
		t.Errorf("zero token String = %q, want empty", got)
	}
}

func TestRelayTokenMalformed(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	token := mustRelayToken(t, r).String()
	fields := strings.Split(token, ".")
	with := func(i int, v string) string {
		f := slices.Clone(fields)
		f[i] = v
		return strings.Join(f, ".")
	}
	// The baseline begin takes, in place of the relay baseline.
	roundBase := strings.Join(fields[relayTokenFields:], ".")
	roundBase = baselineVersion + strings.TrimPrefix(roundBase, relayBaselineVersion)
	for _, tc := range []struct {
		name  string
		token string
		want  error
	}{
		{"empty", "", ErrInvalidInput},
		// Each is an older version a later check would call stale, so only
		// the length or the character check rejects it as malformed.
		{"over_the_length_cap", "rt0." + strings.Repeat("a", maxRelayTokenLength), ErrInvalidInput},
		{"space", "rt0.relay 0123456789abcdef", ErrInvalidInput},
		{"underscore", "rt0.relay_0123456789abcdef", ErrInvalidInput},
		{"unknown_version_shape", with(0, "xx1"), ErrInvalidInput},
		{"older_version", with(0, "rt0"), ErrTokenStale},
		{"newer_version", with(0, "rt2"), ErrTokenStale},
		{"older_version_other_shape", "rt0.relay-0123456789abcdef", ErrTokenStale},
		{"older_baseline_version", with(relayTokenFields, "rb3"), ErrTokenStale},
		{"newer_baseline_version_shape", strings.Join(append(slices.Clone(fields[:relayTokenFields]), "rb5", "x"), "."), ErrTokenStale},
		{"begin_baseline", strings.Join(append(slices.Clone(fields[:relayTokenFields]), roundBase), "."), ErrInvalidInput},
		{"no_baseline", strings.Join(fields[:relayTokenFields], "."), ErrInvalidInput},
		{"prompt_id", with(1, "relay-0123"), ErrInvalidInput},
		{"prompt_digest_short", with(2, fields[2][1:]), ErrInvalidInput},
		{"replace_digest_upper_case", with(3, strings.ToUpper(fields[3])), ErrInvalidInput},
		{"ops_digest_not_hex", with(4, strings.Repeat("g", digestLength)), ErrInvalidInput},
		{"baseline_field_missing", strings.Join(fields[:len(fields)-1], "."), ErrInvalidInput},
		{"baseline_head_short", with(relayTokenFields+1, fields[relayTokenFields+1][1:]), ErrInvalidInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseRelayToken(tc.token)
			if !errors.Is(err, tc.want) {
				t.Fatalf("ParseRelayToken = %v, want %v", err, tc.want)
			}
			if tc.want == ErrTokenStale && errors.Is(err, ErrInvalidInput) {
				t.Errorf("a stale token is also invalid input: %v", err)
			}
		})
	}
}

// TestRelayExtraParts: each part outside the baseline is named alone when
// only it changes, and the operation files are read in the worktree's own git
// directory.
func TestRelayExtraParts(t *testing.T) {
	t.Parallel()
	replaceRef := func(r *testRepo) { r.Git("update-ref", "refs/replace/"+r.Head(), r.Head()) }
	for _, tc := range []struct {
		name   string
		linked bool
		change func(t *testing.T, r *testRepo, dir string)
		want   []string
	}{
		{"unchanged", false, func(*testing.T, *testRepo, string) {}, nil},
		{"replace_ref", false, func(_ *testing.T, r *testRepo, _ string) { replaceRef(r) }, []string{PartReplace}},
		{"merge_in_progress", false, func(t *testing.T, r *testRepo, _ string) {
			writeFile(t, filepath.Join(r.Dir, ".git", "MERGE_HEAD"), r.Head()+"\n")
		}, []string{PartOps}},
		{"rebase_directory", false, func(t *testing.T, r *testRepo, _ string) {
			mkdir(t, filepath.Join(r.Dir, ".git", "rebase-merge"))
		}, []string{PartOps}},
		{"both", false, func(t *testing.T, r *testRepo, _ string) {
			replaceRef(r)
			writeFile(t, filepath.Join(r.Dir, ".git", "CHERRY_PICK_HEAD"), r.Head()+"\n")
		}, []string{PartReplace, PartOps}},
		{"linked_own_git_dir", true, func(t *testing.T, r *testRepo, _ string) {
			writeFile(t, filepath.Join(r.Dir, ".git", "worktrees", "linked", "MERGE_HEAD"), r.Head()+"\n")
		}, []string{PartOps}},
		{"linked_other_worktree", true, func(t *testing.T, r *testRepo, _ string) {
			writeFile(t, filepath.Join(r.Dir, ".git", "MERGE_HEAD"), r.Head()+"\n")
		}, nil},
		{"linked_shared_replace_ref", true, func(_ *testing.T, r *testRepo, _ string) { replaceRef(r) }, []string{PartReplace}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t)
			dir := r.Dir
			if tc.linked {
				dir = filepath.Join(t.TempDir(), "linked")
				r.AddWorktree(dir, "linked-branch")
			}
			w, _ := newTestWorktree(t, dir, r.Home)
			want, err := w.relayExtra(t.Context())
			if err != nil {
				t.Fatalf("relayExtra: %v", err)
			}
			tc.change(t, r, dir)
			err = w.compareRelayExtra(t.Context(), want)
			if tc.want == nil {
				if err != nil {
					t.Fatalf("compareRelayExtra = %v, want nil", err)
				}
				return
			}
			wantStateParts(t, err, tc.want...)
		})
	}
}
