//go:build test

package ytdlpsource

import (
	"slices"
	"testing"

	"github.com/isseis/yt2column/internal/sentineltestutil"
)

// TestExportedSentinelErrorsUnchanged fixes the exported sentinel errors of the
// package at none. The yt-dlp path's sentinels live in internal/transcript
// (ADR-0019), so an exported sentinel here would widen the error contract
// callers branch on with errors.Is without that decision being revisited.
func TestExportedSentinelErrorsUnchanged(t *testing.T) {
	want := []string{}
	if got := sentineltestutil.ExportedErrNames(t, "."); !slices.Equal(got, want) {
		t.Errorf("exported sentinel errors = %v, want %v; the yt-dlp path's sentinels belong in internal/transcript (ADR-0019), so a sentinel added here must revisit the callers and this guard", got, want)
	}
}
