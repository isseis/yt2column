package fixprguard

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	// relayBaselineSuffix ends the name of a prompt's baseline record. It
	// differs from relayBeginSuffix, so a baseline record left behind never
	// counts as an open prompt (checkOpenPrompts).
	relayBaselineSuffix = "-baseline"
	// maxRelayBaselineBytes caps the baseline record read back. The record is
	// 736 bytes with SHA-1 commit IDs and 784 with SHA-256 ones, so a larger
	// file was not written by relay-prompt.
	maxRelayBaselineBytes = 1024
	// relayBaselineFields is the number of "."-separated values of a record:
	// the prompt file's digest, the two digests of the git state outside the
	// baseline, and the baseline, which holds separators itself.
	relayBaselineFields = 4
)

// The words that tell in the diagnostic why a baseline record was refused.
// Anyone who can write to the git directory can cause each of them, so none is
// evidence of a cause.
const (
	// recordMissing: no file is at the record's name.
	recordMissing = "missing"
	// recordUnreadable: the record cannot be opened or read, is not a regular
	// file, or is over the cap.
	recordUnreadable = "unreadable"
	// recordMismatch: the record's digest is not the token's, or the record is
	// not in the form relay-prompt writes.
	recordMismatch = "mismatch"
)

// errWriteRelayBaseline marks a failure to write a baseline record, a git
// failure to a caller.
var errWriteRelayBaseline = fmt.Errorf("%w: write the baseline record", ErrGitFailed)

// relayBaselineName names a prompt's baseline record in the per-worktree git
// directory.
func relayBaselineName(id RelayPromptID) string {
	return relayRecordPrefix + id.String() + relayBaselineSuffix
}

// relayBaselineRecord is a baseline record's values with the prompt it
// belongs to: the SHA-256 of the prompt file, the digests of the git state
// outside the baseline, and the baseline. The take phase gets one only from
// openRelayBaseline, which checked it against the token, so holding one means
// its values are as trustworthy as the argument the user passed. Only
// newRelayBaselineRecord builds one; the prompt phase calls it with the state
// it read, and parseRelayBaseline with content openRelayBaseline checked. The
// zero value is not usable.
type relayBaselineRecord struct {
	recordPrompt RelayPromptID
	promptDigest string
	extraState   relayExtraState
	relayBase    Baseline
}

// newRelayBaselineRecord is the only constructor.
func newRelayBaselineRecord(prompt RelayPromptID, promptDigest string, extra relayExtraState, base Baseline) relayBaselineRecord {
	return relayBaselineRecord{recordPrompt: prompt, promptDigest: promptDigest, extraState: extra, relayBase: base}
}

// prompt returns the ID of the prompt the record belongs to.
func (r relayBaselineRecord) prompt() RelayPromptID { return r.recordPrompt }

// digest returns the SHA-256 of the prompt file, hex-encoded.
func (r relayBaselineRecord) digest() string { return r.promptDigest }

// extra returns the git state outside the baseline.
func (r relayBaselineRecord) extra() relayExtraState { return r.extraState }

// baseline returns the baseline of the git state.
func (r relayBaselineRecord) baseline() Baseline { return r.relayBase }

// content is the record file's bytes: one line of the values joined by ".",
// ending in one LF. It leaves the prompt ID out: the prompt file's digest
// differs for each prompt, so another prompt's record has another digest.
func (r relayBaselineRecord) content() []byte {
	return []byte(strings.Join([]string{r.promptDigest, r.extraState.replace, r.extraState.ops, r.relayBase.String()}, ".") + "\n")
}

// relayRecordSum is the digest of a baseline record a take token holds: the
// first relayRecordSumBytes bytes of its SHA-256, in base64url without
// padding. The prompt phase and the check both use it, so the two cannot
// truncate or encode differently.
func relayRecordSum(content []byte) string {
	sum := sha256.Sum256(content)
	return base64.RawURLEncoding.EncodeToString(sum[:relayRecordSumBytes])
}

// writeRelayBaseline writes record under its prompt's name and returns the
// token that names it. Contract: the token's digest is of the bytes written,
// taken in memory and never read back, so a record swapped in after the write
// is not vouched for. Any failure is ErrGitFailed naming the rule only, and
// then nothing was written at the record's name.
func (w *Worktree) writeRelayBaseline(record relayBaselineRecord) (RelayToken, error) {
	content := record.content()
	dirs, err := locateGitDirs(w.dir)
	if err != nil {
		return RelayToken{}, fmt.Errorf("%w: locate the git directories", ErrGitFailed)
	}
	if err := writeRecordFile(dirs.GitDir(), relayBaselineName(record.prompt()), content); err != nil {
		return RelayToken{}, errWriteRelayBaseline
	}
	return newRelayToken(record.prompt(), relayRecordSum(content)), nil
}

// removeRelayBaseline removes a baseline record this run wrote, when the
// prompt phase stops after it. A failure is ignored: a record left behind is
// harmless.
func (w *Worktree) removeRelayBaseline(id RelayPromptID) {
	if dirs, err := locateGitDirs(w.dir); err == nil {
		_ = os.Remove(filepath.Join(dirs.GitDir(), relayBaselineName(id)))
	}
}

// openRelayBaseline reads the baseline record token names and checks it,
// starting no command. Contract: the record is a regular file of at most
// maxRelayBaselineBytes whose digest is the token's and whose bytes are
// exactly what relay-prompt writes for the values read from them; it is read
// once, and the digest and the values come from the same bytes. Anything else
// is ErrRecordChanged with one of the fixed words above, and never wraps the
// failure under it: an OS error holds a path, and ErrGitFailed or
// ErrInvalidInput would turn the stop into another kind or a usage error. When
// the git directories cannot be found, the state differs from any baseline: a
// GitStateError on config, as CheckState reports it.
func (w *Worktree) openRelayBaseline(token RelayToken) (relayBaselineRecord, error) {
	dirs, err := locateGitDirs(w.dir)
	if err != nil {
		return relayBaselineRecord{}, &GitStateError{Parts: []string{PartConfig}}
	}
	f, err := openRegular(filepath.Join(dirs.GitDir(), relayBaselineName(token.PromptID())), false)
	if errors.Is(err, fs.ErrNotExist) {
		return relayBaselineRecord{}, recordChanged(recordMissing)
	}
	if err != nil {
		return relayBaselineRecord{}, recordChanged(recordUnreadable)
	}
	defer func() { _ = f.Close() }()
	content, err := io.ReadAll(io.LimitReader(f, maxRelayBaselineBytes+1))
	if err != nil || len(content) > maxRelayBaselineBytes {
		return relayBaselineRecord{}, recordChanged(recordUnreadable)
	}
	if relayRecordSum(content) != token.recordSum {
		return relayBaselineRecord{}, recordChanged(recordMismatch)
	}
	record, ok := parseRelayBaseline(token.PromptID(), content)
	if !ok {
		return relayBaselineRecord{}, recordChanged(recordMismatch)
	}
	return record, nil
}

// parseRelayBaseline reads a record's values back, reporting false for bytes
// that are not what content writes for them. It does not check the digest:
// only openRelayBaseline calls it, after the digest matched the token's.
func parseRelayBaseline(prompt RelayPromptID, content []byte) (relayBaselineRecord, bool) {
	line := strings.TrimSuffix(string(content), "\n")
	fields := strings.SplitN(line, ".", relayBaselineFields)
	if len(fields) != relayBaselineFields {
		return relayBaselineRecord{}, false
	}
	for _, d := range fields[:relayBaselineFields-1] {
		if !validHex(d, digestLength) {
			return relayBaselineRecord{}, false
		}
	}
	base, err := parseBaseline(fields[relayBaselineFields-1], baselineRelay)
	if err != nil {
		return relayBaselineRecord{}, false
	}
	record := newRelayBaselineRecord(prompt, fields[0], relayExtraState{replace: fields[1], ops: fields[2]}, base)
	return record, string(record.content()) == string(content)
}

func recordChanged(word string) error { return fmt.Errorf("%w: %s", ErrRecordChanged, word) }

// withRelayBaseline opens the record token names, runs the rest of a relay
// subcommand with it, and wraps an error of run in a RelayBaselineError. An
// error of opening the record is returned as it is: no baseline was checked.
// Every subcommand that takes a token goes through it, so no stop after the
// check can lose the baseline.
func withRelayBaseline[T any](w *Worktree, token RelayToken, run func(relayBaselineRecord) (T, error)) (T, error) {
	var zero T
	record, err := w.openRelayBaseline(token)
	if err != nil {
		return zero, err
	}
	result, err := run(record)
	if err != nil {
		return zero, &RelayBaselineError{err: err, base: record.baseline()}
	}
	return result, nil
}

// RelayBaselineError carries the checked baseline with the error of a relay
// subcommand, for the output of a git-state-changed stop.
type RelayBaselineError struct {
	err  error
	base Baseline
}

func (e *RelayBaselineError) Error() string { return e.err.Error() }

// Unwrap returns the subcommand's error, so the stop kind is its own.
func (e *RelayBaselineError) Unwrap() error { return e.err }

// Baseline returns the baseline the git state was compared with.
func (e *RelayBaselineError) Baseline() Baseline { return e.base }
