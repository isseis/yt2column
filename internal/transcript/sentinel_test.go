//go:build test

package transcript

import (
	"slices"
	"testing"

	"github.com/isseis/yt2column/internal/sentineltestutil"
)

// TestExportedSentinelErrorsUnchanged fixes the exported sentinel errors of the
// package. A new sentinel changes the error contract that callers branch on
// with errors.Is, so adding one must revisit the callers and this guard.
func TestExportedSentinelErrorsUnchanged(t *testing.T) {
	want := []string{
		"ErrCopiedTranscriptFormat",
		"ErrInvalidVideoURL",
		"ErrNoSubtitles",
		"ErrParseInfo",
		"ErrParseSubtitles",
		"ErrYtDlpExec",
	}
	if got := sentineltestutil.ExportedErrNames(t, "."); !slices.Equal(got, want) {
		t.Errorf("exported sentinel errors = %v, want %v; a new sentinel changes the error contract callers branch on, so revisit the callers and this guard", got, want)
	}
}
