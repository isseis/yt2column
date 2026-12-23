//go:build test

package devfake_test

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/isseis/yt2column/internal/llm"
	"github.com/isseis/yt2column/internal/llm/devfake"
	"github.com/isseis/yt2column/internal/transcript"
	"github.com/isseis/yt2column/internal/writer"
	writertestutil "github.com/isseis/yt2column/internal/writer/testutil"
)

// sampleTranscript is a transcript of chars characters that the writer
// accepts. The fake reads no prompt, so its content does not change the article.
func sampleTranscript(t *testing.T, chars int) transcript.Transcript {
	t.Helper()
	const videoID = "devfakeTest"
	url, ok := transcript.NormalizedVideoURL(videoID)
	if !ok {
		t.Fatalf("NormalizedVideoURL(%q) rejected the video ID", videoID)
	}
	return transcript.Transcript{
		VideoID:  videoID,
		VideoURL: url,
		Title:    "sample video",
		Segments: []transcript.Segment{{StartMs: 0, Text: strings.Repeat("a", chars)}},
	}
}

// headingCount counts the section headings ("## ") of body.
func headingCount(body string) int {
	n := 0
	for line := range strings.Lines(body) {
		if strings.HasPrefix(line, "## ") {
			n++
		}
	}
	return n
}

// TestArticlesPassWriter runs each fixed article through the real writer with
// the production options, with a transcript of each length tier. The writer
// publishes a body over its length limit with a warning instead of failing, so
// every article completes, and only the overlong one carries the warning.
func TestArticlesPassWriter(t *testing.T) {
	tiers := []struct {
		name            string
		transcriptChars int
		limit           int
	}{
		{"short", 100, 4000},
		{"tier 2", 14001, 6000},
		{"tier 3", 20001, 8000},
	}
	for _, tier := range tiers {
		t.Run(tier.name, func(t *testing.T) {
			articles := map[devfake.Article]writer.Article{}
			for _, kind := range devfake.Articles() {
				t.Run(kind.String(), func(t *testing.T) {
					s, err := devfake.NewScenario(kind, devfake.FailureNone, devfake.FailAtNone, 0)
					if err != nil {
						t.Fatal(err)
					}
					job := s.NewJob()
					w, err := writer.NewProgressWriter(job.Generation(), writertestutil.DefaultOptions(job.Review()))
					if err != nil {
						t.Fatalf("NewProgressWriter() error = %v", err)
					}
					article, err := w.Write(context.Background(), sampleTranscript(t, tier.transcriptChars))
					if err != nil {
						t.Fatalf("Write() error = %v", err)
					}
					if !strings.HasPrefix(article.Title, devfake.TitleMarker) {
						t.Errorf("Title does not start with %q", devfake.TitleMarker)
					}
					if article.Model != devfake.ModelName {
						t.Errorf("Model = %q, want %q", article.Model, devfake.ModelName)
					}
					if article.Review == nil {
						t.Error("the review step did not run")
					}
					shortened := article.Shorten != nil
					if want := kind == devfake.ArticleLong || kind == devfake.ArticleOverlong; shortened != want {
						t.Errorf("shorten step ran = %v, want %v", shortened, want)
					}
					if want := kind == devfake.ArticleOverlong; article.LengthWarning.Present() != want {
						t.Errorf("length warning present = %v, want %v", article.LengthWarning.Present(), want)
					}
					if kind == devfake.ArticleOverlong && article.LengthWarning.Limit() != tier.limit {
						t.Errorf("length warning limit = %d, want %d", article.LengthWarning.Limit(), tier.limit)
					}
					articles[kind] = article
				})
			}

			standard, ok1 := articles[devfake.ArticleStandard]
			long, ok2 := articles[devfake.ArticleLong]
			if !ok1 || !ok2 {
				t.Fatal("the standard or the long article did not complete")
			}
			if n := headingCount(standard.Body); n < 2 {
				t.Errorf("standard article has %d section headings, want at least 2", n)
			}
			if ns, nl := headingCount(standard.Body), headingCount(long.Body); nl <= ns {
				t.Errorf("long article has %d section headings, want more than the standard article's %d", nl, ns)
			}
		})
	}
}

// bodyCharCount counts the body part of a fixed article as the writer does:
// the code points after the title line, without the line feeds.
func bodyCharCount(text string) int {
	_, body, _ := strings.Cut(text, "\n")
	return utf8.RuneCountInString(body) - strings.Count(body, "\n")
}

// TestOverlongTexts checks that the shortened text the overlong article
// answers with is shorter than its draft. TestArticlesPassWriter checks
// through the writer that both are over the limit.
func TestOverlongTexts(t *testing.T) {
	s, err := devfake.NewScenario(devfake.ArticleOverlong, devfake.FailureNone, devfake.FailAtNone, 0)
	if err != nil {
		t.Fatal(err)
	}
	generation := s.NewJob().Generation()
	var counts [2]int
	for i := range counts {
		resp, err := generation.Generate(context.Background(), llm.GenerateRequest{})
		if err != nil {
			t.Fatalf("generation call %d error = %v", i+1, err)
		}
		counts[i] = bodyCharCount(resp.Text)
	}
	draft, shortened := counts[0], counts[1]
	if shortened >= draft {
		t.Errorf("shortened text has %d characters, want fewer than the draft's %d", shortened, draft)
	}
}
