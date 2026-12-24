//go:build test

package fixprguard

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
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

// TestRelayTokenRoundTrip: a token is 38 characters of the fixed set, holds
// the prompt ID's random bytes and the digest, and parses back to them. The
// values hold both '-' and '_', which base64url alone writes.
func TestRelayTokenRoundTrip(t *testing.T) {
	t.Parallel()
	prompt, err := ParseRelayPromptID("relay-fbefbefffffffbef")
	if err != nil {
		t.Fatal(err)
	}
	const want = "rt2.----____--8.----____----____----_w"
	token := newRelayToken(prompt, "----____----____----_w")
	if got := token.String(); got != want || len(got) != 38 {
		t.Fatalf("String = %q, want %q", got, want)
	}
	parsed, err := ParseRelayToken(want)
	if err != nil {
		t.Fatalf("ParseRelayToken: %v", err)
	}
	if parsed != token || parsed.PromptID() != prompt {
		t.Errorf("round trip = %q of prompt %s", parsed.String(), parsed.PromptID())
	}
	if got := (RelayToken{}).String(); got != "" {
		t.Errorf("zero token String = %q, want empty", got)
	}
}

func TestRelayTokenMalformed(t *testing.T) {
	t.Parallel()
	const prompt, sum = "ASNFZ4mrze8", "AAAAAAAAAAAAAAAAAAAAAA"
	if _, err := ParseRelayToken("rt2." + prompt + "." + sum); err != nil {
		t.Fatalf("the token the rows change is refused: %v", err)
	}
	// The form before this version: the prompt ID, three digests, and the
	// whole baseline.
	digest, oid := strings.Repeat("a", 64), strings.Repeat("1", 40)
	old := strings.Join([]string{
		"rt1", "relay-0123456789abcdef", digest, digest, digest,
		"rb4", oid, digest, oid, digest, digest, digest, digest, digest, digest,
	}, ".")
	if len(old) != 762 {
		t.Fatalf("the earlier form is %d characters, want 762", len(old))
	}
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
		{"padding", "rt0." + prompt + "=." + sum, ErrInvalidInput},
		{"standard_alphabet", "rt0.+" + prompt[1:] + "." + sum, ErrInvalidInput},
		// The decoder skips a line break, so only the character check sees it.
		{"line_break", "rt2." + prompt + "\n." + sum, ErrInvalidInput},
		{"unknown_version_shape", "xx1." + prompt + "." + sum, ErrInvalidInput},
		{"earlier_form", old, ErrTokenStale},
		{"older_version_other_shape", "rt0.x", ErrTokenStale},
		{"newer_version", "rt3." + prompt + "." + sum, ErrTokenStale},
		{"field_missing", "rt2." + prompt, ErrInvalidInput},
		{"field_added", "rt2." + prompt + "." + sum + "." + sum, ErrInvalidInput},
		// Each decodes, to one byte fewer or more than the field holds.
		{"prompt_short", "rt2.AAAAAAAAAA." + sum, ErrInvalidInput},
		{"prompt_long", "rt2.AAAAAAAAAAAA." + sum, ErrInvalidInput},
		{"digest_short", "rt2." + prompt + "." + sum[:20], ErrInvalidInput},
		{"digest_long", "rt2." + prompt + "." + sum + "A", ErrInvalidInput},
		// The last characters below differ from the accepted ones in the bits
		// no byte uses.
		{"prompt_trailing_bits", "rt2.ASNFZ4mrze9." + sum, ErrInvalidInput},
		{"digest_trailing_bits", "rt2." + prompt + "." + sum[:21] + "B", ErrInvalidInput},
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
