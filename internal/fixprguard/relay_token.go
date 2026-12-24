package fixprguard

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"strings"

	"github.com/isseis/yt2column/internal/gitstate"
)

const (
	// relayTokenVersion prefixes a take token, so a token of another shape
	// or of another version of the tool is told apart rather than misread.
	// It changes when the token's fields change, and also when the form of the
	// baseline record or the version of the baseline the record holds
	// (relayBaselineVersion) changes: the token carries neither, so only this
	// version tells a token made before such a change as stale.
	relayTokenVersion = "rt2"
	// relayTokenVersionPrefix starts every take token version, this one's and
	// the ones before and after it, so a token of another version is stale,
	// not malformed.
	relayTokenVersionPrefix = "rt"
	// maxRelayTokenLength bounds a take token. The token is an argument the
	// user copies, so it stays well under any shell's limit. It is far above
	// this version's length, so a longer token of an earlier version is still
	// read as far as its version and reported as stale, not malformed.
	maxRelayTokenLength = 1024
	// relayTokenFields is the number of "."-separated fields of a take token:
	// the version, the random bytes of the prompt ID, and the digest of the
	// prompt's baseline record.
	relayTokenFields = 3
	// relayRecordSumBytes is the length of the digest of a baseline record a
	// take token holds: 128 bits of its SHA-256, so finding another record
	// that matches takes about 2^128 tries.
	relayRecordSumBytes = 16

	// relayPromptIDPrefix starts every prompt ID.
	relayPromptIDPrefix = "relay-"
	// relayPromptIDRandBytes is the randomness of a prompt ID: 64 bits.
	relayPromptIDRandBytes = 8
	// relayPromptIDHexLength is the number of lowercase hex digits after the
	// prefix, two for each random byte.
	relayPromptIDHexLength = 2 * relayPromptIDRandBytes
)

// The parts of the git state a relay review compares beyond the baseline, as
// a git-state-changed stop names them. The info files are not among them:
// the baseline already holds every info file git reads (gitstate.InfoDigest),
// and a change to one is named info.
const (
	// PartReplace names the replace refs (refs/replace).
	PartReplace = "replace"
	// PartOps names the files of an operation in progress in the git
	// directory (a merge, a cherry-pick, a revert, a bisect, a rebase).
	PartOps = "ops"
)

// RelayPromptID names one prompt of a relay review: relayPromptIDPrefix
// followed by relayPromptIDHexLength lowercase hex digits drawn from a
// cryptographic random source. The zero value is not usable; only
// ParseRelayPromptID and relayPromptIDOf build one.
type RelayPromptID struct {
	promptIDValue string
}

// ParseRelayPromptID accepts the exact form newRelayPromptID makes and
// rejects anything else with ErrInvalidInput, never repairing it.
func ParseRelayPromptID(s string) (RelayPromptID, error) {
	rest, ok := strings.CutPrefix(s, relayPromptIDPrefix)
	if !ok || !validHex(rest, relayPromptIDHexLength) {
		return RelayPromptID{}, fmt.Errorf("%w: prompt ID", ErrInvalidInput)
	}
	return RelayPromptID{promptIDValue: s}, nil
}

// newRelayPromptID draws a prompt ID from rand, a cryptographic random
// source (crypto/rand in production).
func newRelayPromptID(rand io.Reader) (RelayPromptID, error) {
	buf := make([]byte, relayPromptIDRandBytes)
	if _, err := io.ReadFull(rand, buf); err != nil {
		return RelayPromptID{}, fmt.Errorf("read prompt ID: %w", err)
	}
	return relayPromptIDOf(buf), nil
}

// relayPromptIDOf is the prompt ID of random, relayPromptIDRandBytes bytes a
// caller drew or read from a take token.
func relayPromptIDOf(random []byte) RelayPromptID {
	return RelayPromptID{promptIDValue: relayPromptIDPrefix + hex.EncodeToString(random)}
}

// String returns the prompt ID; it is empty for the zero value.
func (p RelayPromptID) String() string { return p.promptIDValue }

func (p RelayPromptID) usable() bool { return p.promptIDValue != "" }

// relayExtraState holds the digests of the git state a relay review compares
// beyond the baseline (PartReplace and PartOps). Each part has its own digest,
// so a difference names the part that changed.
type relayExtraState struct {
	replace string
	ops     string
}

// RelayToken is the take identifier the prompt phase prints and the take
// phase receives as an argument: a prompt ID and the truncated SHA-256 of the
// prompt's baseline record. It holds no baseline, so a git state cannot be
// compared with a token alone: the record it names must be opened and checked
// first (openRelayBaseline). Callers treat it as opaque: only ParseRelayToken
// reads it, and only newRelayToken builds one. The zero value is not usable.
type RelayToken struct {
	relayPrompt RelayPromptID
	recordSum   string
}

// newRelayToken is the only constructor; ParseRelayToken and the prompt
// phase use it. recordSum is relayRecordSum's result, or a value of its form.
func newRelayToken(prompt RelayPromptID, recordSum string) RelayToken {
	return RelayToken{relayPrompt: prompt, recordSum: recordSum}
}

// ParseRelayToken parses a take token. A token that is too long, holds a
// character other than ASCII letters, digits, '.', '-' and '_', or is not in
// the shape of this version is ErrInvalidInput, rejected before any git or gh
// runs. The version is read before the other fields: a token of another take
// token version is ErrTokenStale whatever its shape, as it was made by
// another build of the tool.
func ParseRelayToken(s string) (RelayToken, error) {
	if s == "" || len(s) > maxRelayTokenLength || !relayTokenChars(s) {
		return RelayToken{}, fmt.Errorf("%w: take token characters", ErrInvalidInput)
	}
	fields := strings.Split(s, ".")
	switch {
	case fields[0] == relayTokenVersion:
	case versionLike(fields[0], relayTokenVersionPrefix):
		return RelayToken{}, fmt.Errorf("%w: take token version", ErrTokenStale)
	default:
		return RelayToken{}, fmt.Errorf("%w: take token shape", ErrInvalidInput)
	}
	if len(fields) != relayTokenFields {
		return RelayToken{}, fmt.Errorf("%w: take token shape", ErrInvalidInput)
	}
	random, ok := decodeRelayField(fields[1], relayPromptIDRandBytes)
	if !ok {
		return RelayToken{}, fmt.Errorf("%w: take token prompt", ErrInvalidInput)
	}
	if _, ok := decodeRelayField(fields[2], relayRecordSumBytes); !ok {
		return RelayToken{}, fmt.Errorf("%w: take token digest", ErrInvalidInput)
	}
	return newRelayToken(relayPromptIDOf(random), fields[2]), nil
}

// decodeRelayField decodes a token field that holds exactly n bytes in
// base64url without padding. The decoding is strict, so nonzero trailing bits
// are refused and n bytes have one spelling only: two fields can be compared
// as text. The caller has refused the line breaks the decoder would skip.
func decodeRelayField(s string, n int) ([]byte, bool) {
	b, err := base64.RawURLEncoding.Strict().DecodeString(s)
	return b, err == nil && len(b) == n
}

// String returns the token form; it is empty for the zero value.
func (t RelayToken) String() string {
	if !t.usable() {
		return ""
	}
	// A usable prompt ID always holds hex digits after its prefix.
	random, err := hex.DecodeString(strings.TrimPrefix(t.relayPrompt.String(), relayPromptIDPrefix))
	if err != nil {
		return ""
	}
	return strings.Join([]string{relayTokenVersion, base64.RawURLEncoding.EncodeToString(random), t.recordSum}, ".")
}

func (t RelayToken) usable() bool { return t.relayPrompt.usable() && t.recordSum != "" }

// PromptID returns the token's prompt ID.
func (t RelayToken) PromptID() RelayPromptID { return t.relayPrompt }

// relayTokenChars reports whether s holds only ASCII letters, digits, '.',
// '-' and '_', the characters a shell passes unquoted.
func relayTokenChars(s string) bool {
	for i := range len(s) {
		if c := s[i]; !isASCIIAlnum(c) && c != '.' && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

// versionLike reports whether s is prefix followed by one or more ASCII
// digits: the shape every version of a token field takes.
func versionLike(s, prefix string) bool {
	rest, ok := strings.CutPrefix(s, prefix)
	if !ok || rest == "" {
		return false
	}
	for i := range len(rest) {
		if rest[i] < '0' || rest[i] > '9' {
			return false
		}
	}
	return true
}

// replaceRefsRule names git for-each-ref of the replace refs in a failure.
const replaceRefsRule = "for-each-ref refs/replace"

// relayExtra reads the git state a relay review compares beyond the
// baseline: the replace refs, listed by git for-each-ref (which runs no hook
// and reads no replace object), and the files of an operation in progress,
// read from the files alone (gitstate.OpsDigest). A failure names the rule
// only, never a path.
func (w *Worktree) relayExtra(ctx context.Context) (relayExtraState, error) {
	out, err := w.git(ctx, replaceRefsRule, "for-each-ref", "--format=%(refname) %(objectname)", "refs/replace")
	if err != nil {
		return relayExtraState{}, err
	}
	dirs, err := locateGitDirs(w.dir)
	if err != nil {
		return relayExtraState{}, err
	}
	ops, err := gitstate.OpsDigest(dirs)
	if err != nil {
		return relayExtraState{}, fmt.Errorf("%w: read operation files", ErrGitFailed)
	}
	return relayExtraState{replace: digestString(string(out)), ops: ops}, nil
}

// compareRelayExtra compares the git state outside the baseline with want.
// A difference is a GitStateError naming every part that differs.
func (w *Worktree) compareRelayExtra(ctx context.Context, want relayExtraState) error {
	got, err := w.relayExtra(ctx)
	if err != nil {
		return err
	}
	var parts []string
	if got.replace != want.replace {
		parts = append(parts, PartReplace)
	}
	if got.ops != want.ops {
		parts = append(parts, PartOps)
	}
	if parts != nil {
		return &GitStateError{Parts: parts}
	}
	return nil
}
