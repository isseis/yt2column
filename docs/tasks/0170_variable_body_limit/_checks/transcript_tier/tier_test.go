//go:build test

// This file is compiled into package writer by run.sh through go test
// -overlay, so it can call the unexported tier functions.
package writer

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/ytdlpsource"
)

func TestTranscriptTier(t *testing.T) {
	want, err := strconv.Atoi(os.Getenv("TIER_EXPECT_LIMIT"))
	if err != nil {
		t.Fatalf("TIER_EXPECT_LIMIT: %v", err)
	}
	source, err := ytdlpsource.NewYtDlpSource(ytdlpsource.Options{
		CacheDir: os.Getenv("TIER_CACHE_DIR"),
		// A cache miss must fail here instead of fetching.
		YtDlpPath: "/nonexistent/yt-dlp",
		Timeout:   time.Minute,
	})
	if err != nil {
		t.Fatalf("cache_read: %v", err)
	}
	tr, err := source.Fetch(context.Background(), os.Getenv("TIER_VIDEO_URL"))
	if err != nil {
		t.Fatalf("cache_read: %v", err)
	}
	if _, err := validateTranscript(tr); err != nil {
		t.Fatalf("cache_read: %v", err)
	}
	text := newTemplateData(tr).Transcript
	limit := lengthTierFor(text).maxBodyChars
	t.Logf("transcript_tier: chars=%d limit=%d", transcriptChars(text), limit)
	if limit != want {
		t.Errorf("expected_tier: the body limit is %d, want %d", limit, want)
	}
}
