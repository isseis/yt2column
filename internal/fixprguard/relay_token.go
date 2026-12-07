package fixprguard

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"strings"

	"github.com/isseis/yt2column/internal/gitstate"
)

const (
	// relayTokenVersion prefixes a take token, so a token of another shape
	// or of another version of the tool is told apart rather than misread.
	// When the token's fields change, it changes.
	relayTokenVersion = "rt1"
	// relayTokenVersionPrefix starts every take token version, this one's and
	// the ones before and after it, so a token of another version is stale,
	// not malformed.
	relayTokenVersionPrefix = "rt"
	// maxRelayTokenLength bounds a take token. The token is an argument the
	// user copies, so it stays well under any shell's limit.
	maxRelayTokenLength = 1024
	// relayTokenFields is the number of "."-separated fields of a take token
	// before its baseline: the version, the prompt ID, the prompt file's
	// digest, and the two digests of the git state outside the baseline.
	relayTokenFields = 5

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
// ParseRelayPromptID and newRelayPromptID build one.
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
	return RelayPromptID{promptIDValue: relayPromptIDPrefix + hex.EncodeToString(buf)}, nil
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
// phase receives as an argument: the prompt ID, the SHA-256 of the prompt
// file, the baseline of the git state, and the digests of the git state
// outside the baseline. Callers treat it as opaque: only ParseRelayToken
// reads it, and only newRelayToken builds one. The zero value is not usable.
type RelayToken struct {
	relayPrompt  RelayPromptID
	promptDigest string
	extraState   relayExtraState
	relayBase    Baseline
}

// newRelayToken is the only constructor; ParseRelayToken and the prompt
// phase use it.
func newRelayToken(prompt RelayPromptID, promptDigest string, extra relayExtraState, base Baseline) RelayToken {
	return RelayToken{relayPrompt: prompt, promptDigest: promptDigest, extraState: extra, relayBase: base}
}

// ParseRelayToken parses a take token. A token that is too long, holds a
// character other than ASCII letters, digits, '.' and '-', or is not in the
// shape of this version is ErrInvalidInput, rejected before any git or gh
// runs. A token of another take token version, or whose baseline is of
// another version than this tool's, is ErrTokenStale: it was made by another
// build of the tool and cannot be compared.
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
	if len(fields) <= relayTokenFields {
		return RelayToken{}, fmt.Errorf("%w: take token shape", ErrInvalidInput)
	}
	if v := fields[relayTokenFields]; v != relayBaselineVersion {
		if versionLike(v, relayBaselineVersionPrefix) {
			return RelayToken{}, fmt.Errorf("%w: baseline version", ErrTokenStale)
		}
		return RelayToken{}, fmt.Errorf("%w: take token shape", ErrInvalidInput)
	}
	prompt, err := ParseRelayPromptID(fields[1])
	if err != nil {
		return RelayToken{}, err
	}
	for _, d := range fields[2:relayTokenFields] {
		if !validHex(d, digestLength) {
			return RelayToken{}, fmt.Errorf("%w: take token digest", ErrInvalidInput)
		}
	}
	base, err := parseBaseline(strings.Join(fields[relayTokenFields:], "."), baselineRelay)
	if err != nil {
		return RelayToken{}, err
	}
	return newRelayToken(prompt, fields[2], relayExtraState{replace: fields[3], ops: fields[4]}, base), nil
}

// String returns the token form; it is empty for the zero value.
func (t RelayToken) String() string {
	if !t.usable() {
		return ""
	}
	return strings.Join([]string{
		relayTokenVersion, t.relayPrompt.String(), t.promptDigest, t.extraState.replace, t.extraState.ops, t.relayBase.String(),
	}, ".")
}

func (t RelayToken) usable() bool {
	return t.relayPrompt.usable() && t.relayBase.usable() && t.promptDigest != ""
}

// PromptID returns the token's prompt ID.
func (t RelayToken) PromptID() RelayPromptID { return t.relayPrompt }

// PromptDigest returns the SHA-256 of the prompt file, hex-encoded.
func (t RelayToken) PromptDigest() string { return t.promptDigest }

// extra returns the git state outside the baseline the token holds.
func (t RelayToken) extra() relayExtraState { return t.extraState }

// Baseline returns the baseline of the git state the token holds. A stop on
// a target file difference prints it, so the user can compare the records as
// for begin's baseline.
func (t RelayToken) Baseline() Baseline { return t.relayBase }

// relayTokenChars reports whether s holds only ASCII letters, digits, '.' and
// '-', the characters a shell passes unquoted.
func relayTokenChars(s string) bool {
	for i := range len(s) {
		if c := s[i]; !isASCIIAlnum(c) && c != '.' && c != '-' {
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
