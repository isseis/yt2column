//go:build test

package writer

import (
	"errors"
	"strings"
	"testing"
)

// validPublishableArticle is an article every rule accepts.
func validPublishableArticle() Article {
	return Article{
		Title:        "A title",
		Body:         "\nline one\n\tindented\n",
		SourceURL:    testSourceURL,
		Model:        "model-x",
		ModelVersion: "2026-01-01",
	}
}

func TestArticleCheckPublishable(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(a *Article)
		wantErr bool
	}{
		{"valid", func(*Article) {}, false},
		{"model version empty", func(a *Article) { a.ModelVersion = "" }, false},
		{"body with newline and tab", func(a *Article) { a.Body = "a\n\tb\n" }, false},
		{"title empty", func(a *Article) { a.Title = "" }, true},
		{"title whitespace only", func(a *Article) { a.Title = " 　 " }, true},
		{"title newline", func(a *Article) { a.Title = "a\nb" }, true},
		{"title tab", func(a *Article) { a.Title = "a\tb" }, true},
		{"title carriage return", func(a *Article) { a.Title = "a\rb" }, true},
		{"title escape", func(a *Article) { a.Title = "a\x1bb" }, true},
		{"model empty", func(a *Article) { a.Model = "" }, true},
		{"model whitespace only", func(a *Article) { a.Model = "  " }, true},
		{"model control", func(a *Article) { a.Model = "m\rx" }, true},
		{"model version whitespace only", func(a *Article) { a.ModelVersion = " " }, true},
		{"model version control", func(a *Article) { a.ModelVersion = "v\x00" }, true},
		{"body empty", func(a *Article) { a.Body = "" }, true},
		{"body whitespace only", func(a *Article) { a.Body = "\n\t \n" }, true},
		{"body escape", func(a *Article) { a.Body = "text\x1b[2J" }, true},
		{"body carriage return", func(a *Article) { a.Body = "a\rb" }, true},
		{"body delete", func(a *Article) { a.Body = "a\x7fb" }, true},
		{"body invalid UTF-8", func(a *Article) { a.Body = "\xff\xfe" }, true},
		{"body invalid UTF-8 after text", func(a *Article) { a.Body = "text\xff" }, true},
		{"source URL empty", func(a *Article) { a.SourceURL = "" }, true},
		{"source URL invalid UTF-8", func(a *Article) { a.SourceURL += "\xff" }, true},
		{"title invalid UTF-8", func(a *Article) { a.Title += "\xff" }, true},
		{"model invalid UTF-8", func(a *Article) { a.Model += "\xff" }, true},
		{"model version invalid UTF-8", func(a *Article) { a.ModelVersion += "\xff" }, true},
		{"channel name empty", func(a *Article) { a.ChannelName = "" }, false},
		{"channel name valid", func(a *Article) { a.ChannelName = "Some Channel" }, false},
		{"channel name whitespace only", func(a *Article) { a.ChannelName = " " }, true},
		{"channel name control character", func(a *Article) { a.ChannelName = "a\nb" }, true},
		{"channel name invalid UTF-8", func(a *Article) { a.ChannelName = "a\xff" }, true},
		{"channel name bidirectional control", func(a *Article) { a.ChannelName = "a\u202eb" }, true},
		{"channel name over the limit", func(a *Article) { a.ChannelName = strings.Repeat("a", maxDisplayNameRunes+1) }, true},
		{"video title empty", func(a *Article) { a.VideoTitle = "" }, false},
		{"video title valid", func(a *Article) { a.VideoTitle = "Some Video" }, false},
		{"video title whitespace only", func(a *Article) { a.VideoTitle = " " }, true},
		{"video title control character", func(a *Article) { a.VideoTitle = "a\nb" }, true},
		{"video title invalid UTF-8", func(a *Article) { a.VideoTitle = "a\xff" }, true},
		{"video title bidirectional control", func(a *Article) { a.VideoTitle = "a\u202eb" }, true},
		{"video title over the limit", func(a *Article) { a.VideoTitle = strings.Repeat("a", maxDisplayNameRunes+1) }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := validPublishableArticle()
			tc.mutate(&a)
			err := a.CheckPublishable()
			if !tc.wantErr {
				if err != nil {
					t.Fatalf("CheckPublishable() = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, ErrInvalidArticle) {
				t.Fatalf("CheckPublishable() = %v, want ErrInvalidArticle", err)
			}
			if errors.Is(err, ErrMalformedOutput) {
				t.Errorf("CheckPublishable() error wraps ErrMalformedOutput: %v", err)
			}
		})
	}
}

func TestArticleCheckPublishableSteps(t *testing.T) {
	withSteps := func() Article {
		a := validPublishableArticle()
		a.Shorten = &StepModel{Model: "shorten-model"}
		a.Review = &ReviewResult{Model: StepModel{Model: "review-model", ModelVersion: "v1"}}
		return a
	}

	accepted := []struct {
		name   string
		mutate func(a *Article)
	}{
		{"no steps", func(*Article) {}},
		{"both steps", func(a *Article) { *a = withSteps() }},
		{"review with no revisions", func(a *Article) {
			*a = withSteps()
			a.Review.Revisions = nil
		}},
		{"step model versions empty", func(a *Article) {
			*a = withSteps()
			a.Shorten.ModelVersion = ""
			a.Review.Model.ModelVersion = ""
		}},
	}
	for _, tc := range accepted {
		t.Run("accepts/"+tc.name, func(t *testing.T) {
			a := validPublishableArticle()
			tc.mutate(&a)
			if err := a.CheckPublishable(); err != nil {
				t.Errorf("CheckPublishable() = %v, want nil", err)
			}
		})
	}

	rejected := []struct {
		name       string
		mutate     func(a *Article)
		wantReview bool
	}{
		{"shorten model control character", func(a *Article) {
			*a = withSteps()
			a.Shorten.Model = "shorten\rx"
		}, false},
		{"shorten model version control character", func(a *Article) {
			*a = withSteps()
			a.Shorten.ModelVersion = "v\x00"
		}, false},
		{"review model control character", func(a *Article) {
			*a = withSteps()
			a.Review.Model.Model = "review\x1b[31m"
		}, false},
		{"review model version control character", func(a *Article) {
			*a = withSteps()
			a.Review.Model.ModelVersion = "v\n"
		}, false},
		{"review result check fails", func(a *Article) {
			*a = withSteps()
			a.Review.Revisions = []Revision{{Before: "b", Action: ActionUnknown, Reason: ReasonMeaningChange, Evidence: "e"}}
		}, true},
	}
	for _, tc := range rejected {
		t.Run("rejects/"+tc.name, func(t *testing.T) {
			a := validPublishableArticle()
			tc.mutate(&a)
			err := a.CheckPublishable()
			if !errors.Is(err, ErrInvalidArticle) {
				t.Fatalf("CheckPublishable() = %v, want ErrInvalidArticle", err)
			}
			if got := errors.Is(err, ErrInvalidReview); got != tc.wantReview {
				t.Errorf("CheckPublishable() matches ErrInvalidReview = %v, want %v", got, tc.wantReview)
			}
		})
	}
}

// TestArticleCheckPublishableChannelName checks that a rejected channel name is
// reported with both ErrInvalidArticle and ErrInvalidChannelName.
func TestArticleCheckPublishableChannelName(t *testing.T) {
	a := validPublishableArticle()
	a.ChannelName = "a\u202eb"
	err := a.CheckPublishable()
	if !errors.Is(err, ErrInvalidArticle) || !errors.Is(err, ErrInvalidChannelName) {
		t.Fatalf("CheckPublishable() = %v, want ErrInvalidArticle and ErrInvalidChannelName", err)
	}
}

// TestArticleCheckPublishableVideoTitle checks that a rejected video title is
// reported with both ErrInvalidArticle and ErrInvalidVideoTitle. It is the
// package-local counterpart to TestArticleCheckPublishableChannelName; the
// extjob agreement test also checks both sentinels across both fields.
func TestArticleCheckPublishableVideoTitle(t *testing.T) {
	a := validPublishableArticle()
	a.VideoTitle = "a\u202eb"
	err := a.CheckPublishable()
	if !errors.Is(err, ErrInvalidArticle) || !errors.Is(err, ErrInvalidVideoTitle) {
		t.Fatalf("CheckPublishable() = %v, want ErrInvalidArticle and ErrInvalidVideoTitle", err)
	}
}

func TestArticleCheckPublishableOmitsValues(t *testing.T) {
	const mark = "mark-secret-Q4wd"
	cases := []struct {
		name   string
		label  string
		mutate func(a *Article)
	}{
		{"title", "title", func(a *Article) { a.Title = mark + "\n" }},
		{"model", "model", func(a *Article) { a.Model = mark + "\n" }},
		{"model version", "model version", func(a *Article) { a.ModelVersion = mark + "\n" }},
		{"body", "body", func(a *Article) { a.Body = mark + "\x1b" }},
		{"channel name", "channel name", func(a *Article) { a.ChannelName = mark + "\n" }},
		{"video title", "video title", func(a *Article) { a.VideoTitle = mark + "\n" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := validPublishableArticle()
			tc.mutate(&a)
			err := a.CheckPublishable()
			if !errors.Is(err, ErrInvalidArticle) {
				t.Fatalf("CheckPublishable() = %v, want ErrInvalidArticle", err)
			}
			// The rejection contract names the checked field and the broken
			// rule and omits the value itself, so the error text is observable
			// rejection behavior; errors.Is above checks the type.
			if strings.Contains(err.Error(), mark) {
				t.Errorf("error %q contains the field value", err)
			}
			if !strings.Contains(err.Error(), tc.label+" contains a control character") {
				t.Errorf("error %q does not name the %s and the broken rule", err, tc.label)
			}
		})
	}
}

func TestArticleCheckPublishableSourceURLOmitsValue(t *testing.T) {
	const mark = "mark-secret-R8ze"
	a := validPublishableArticle()
	a.SourceURL = mark + "\xff"
	err := a.CheckPublishable()
	if !errors.Is(err, ErrInvalidArticle) {
		t.Fatalf("CheckPublishable() = %v, want ErrInvalidArticle", err)
	}
	if strings.Contains(err.Error(), mark) {
		t.Errorf("error %q contains the source URL", err)
	}
}

// TestArticleCheckPublishableBodyUTF8 checks that a body with invalid UTF-8 is
// rejected as an invalid article, before the control-character rule that would
// read an invalid byte as U+FFFD, and that the error carries neither the byte
// nor the text before it.
func TestArticleCheckPublishableBodyUTF8(t *testing.T) {
	const mark = "mark-secret-V2pc"
	for _, body := range []string{"\xff\xfe", mark + "\xff"} {
		a := validPublishableArticle()
		a.Body = body
		err := a.CheckPublishable()
		if !errors.Is(err, ErrInvalidArticle) {
			t.Fatalf("body %q: CheckPublishable() = %v, want ErrInvalidArticle", body, err)
		}
		if strings.Contains(err.Error(), "\xff") || strings.Contains(err.Error(), mark) {
			t.Errorf("body %q: error %q contains the body's bytes", body, err)
		}
	}
}
