//go:build test

package writer

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/llm"
	"github.com/isseis/yt2column/internal/llm/testutil"
	"github.com/isseis/yt2column/internal/transcript"
)

// requireStepError checks a step failure: it matches target, it is a *StepError
// for step, and its message names the step. The sentinel is judged with
// errors.Is or errors.AsType, never by the message text; the message is also
// checked, as a separate assertion, because a caller reads it.
func requireStepError(t *testing.T, err, target error, step Step, a Article) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Errorf("Write error = %v, want it to match %v", err, target)
	}
	stepErr, ok := errors.AsType[*StepError](err)
	if !ok {
		t.Fatalf("Write error = %v, want a *StepError", err)
	}
	if stepErr.Step != step {
		t.Errorf("StepError.Step = %v, want %v", stepErr.Step, step)
	}
	if want := step.String() + " step"; !strings.Contains(err.Error(), want) {
		t.Errorf("Write error = %v, want it to contain %q", err, want)
	}
	if a != (Article{}) {
		t.Errorf("Write article = %+v, want the zero value", a)
	}
}

func TestWriteStepOrder(t *testing.T) {
	t.Run("within the limit", func(t *testing.T) {
		gen := newStepClient(t, stepResult(llm.GenerateResponse{
			Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel, ModelVersion: markOutModelVersion,
		}))
		review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{Text: reviewResponse(), Model: markReviewModel}}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(context.Background(), validTranscript())
		if err != nil {
			t.Fatalf("Write error = %v, want nil", err)
		}
		// The generation client is called once and the shorten step is not
		// reached, so the extra step would have failed the sequence fake.
		if len(gen.Calls) != 1 {
			t.Errorf("generation client called %d times, want 1", len(gen.Calls))
		}
		if len(review.Calls) != 1 {
			t.Errorf("review client called %d times, want 1", len(review.Calls))
		}
		if a.Title != markGenTitle {
			t.Errorf("Title = %q, want the generation title %q", a.Title, markGenTitle)
		}
		if !strings.HasPrefix(a.Body, markGenBody) {
			t.Errorf("Body = %q, want it to start with the generation body %q", a.Body, markGenBody)
		}
		if a.Shorten != nil {
			t.Errorf("Shorten = %+v, want nil (the shorten step called no LLM)", a.Shorten)
		}
		if a.Review == nil {
			t.Fatal("Review = nil, want the review step's result")
		}
		if a.Review.Model.Model != markReviewModel {
			t.Errorf("Review.Model.Model = %q, want %q", a.Review.Model.Model, markReviewModel)
		}
		if len(a.Review.Revisions) != 0 {
			t.Errorf("Review.Revisions = %+v, want empty", a.Review.Revisions)
		}
	})

	t.Run("over the limit", func(t *testing.T) {
		gen := newStepClient(t,
			stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, overLimitBody()), Model: markOutModel}),
			stepResult(llm.GenerateResponse{Text: stepResponseText(markShortTitle, markShortBody), Model: markShortenModel, ModelVersion: markStepModelVersion}),
		)
		review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{Text: reviewResponse(), Model: markReviewModel}}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(context.Background(), validTranscript())
		if err != nil {
			t.Fatalf("Write error = %v, want nil", err)
		}
		// The generation and the shorten step share the generation client, in
		// that order.
		if len(gen.Calls) != 2 {
			t.Fatalf("generation client called %d times, want 2", len(gen.Calls))
		}
		if len(review.Calls) != 1 {
			t.Fatalf("review client called %d times, want 1", len(review.Calls))
		}
		// The shorten and review steps leave the output limit to the adapter,
		// which sends its own default for 0; TestWriteCallsGenerateOnce checks
		// the generation step.
		if got := gen.Calls[1].Request.MaxOutputTokens; got != 0 {
			t.Errorf("shorten MaxOutputTokens = %d, want 0", got)
		}
		if got := review.Calls[0].Request.MaxOutputTokens; got != 0 {
			t.Errorf("review MaxOutputTokens = %d, want 0", got)
		}
		if !strings.Contains(gen.Calls[1].Request.UserPrompt, markGenBody) {
			t.Errorf("shorten prompt = %q, want it to carry the generation body %q", gen.Calls[1].Request.UserPrompt, markGenBody)
		}
		reviewPrompt := review.Calls[0].Request.SystemPrompt + review.Calls[0].Request.UserPrompt
		if !strings.Contains(reviewPrompt, markShortBody) {
			t.Errorf("review prompt does not carry the shortened body %q", markShortBody)
		}
		if strings.Contains(reviewPrompt, markGenBody) {
			t.Errorf("review prompt carries the generation body %q, want the shortened body", markGenBody)
		}
		if a.Shorten == nil {
			t.Fatal("Shorten = nil, want the shorten step's model")
		}
		if a.Shorten.Model != markShortenModel || a.Shorten.ModelVersion != markStepModelVersion {
			t.Errorf("Shorten = %+v, want model %q version %q", a.Shorten, markShortenModel, markStepModelVersion)
		}
		if a.Title != markShortTitle {
			t.Errorf("Title = %q, want the shortened title %q", a.Title, markShortTitle)
		}
		if !strings.HasPrefix(a.Body, markShortBody) {
			t.Errorf("Body = %q, want it to start with the shortened body %q", a.Body, markShortBody)
		}
	})
}

func TestWriteBodyLength(t *testing.T) {
	// The title is long and the body carries a line feed, so only the body
	// part's code points minus line feeds can decide the branch.
	title := strings.Repeat("t", 500)
	cases := []struct {
		name        string
		over        int
		wantShorten bool
	}{
		{"at the limit", 0, false},
		{"one over the limit", 1, true},
	}
	for i, tier := range lengthTiers {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("tier %d/%s", i+1, tc.name), func(t *testing.T) {
				body := "x\n" + strings.Repeat("a", tier.maxBodyChars-1+tc.over)
				steps := []llmtestutil.FakeLLMSequenceStep{
					stepResult(llm.GenerateResponse{Text: stepResponseText(title, body), Model: markOutModel}),
				}
				if tc.wantShorten {
					steps = append(steps, stepResult(llm.GenerateResponse{Text: stepResponseText(title, markShortBody), Model: markShortenModel}))
				}
				gen := newStepClient(t, steps...)
				review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{Text: reviewResponse(), Model: markReviewModel}}
				w := mustNew(t, gen, withStepsEnabled(review))

				if _, err := w.Write(context.Background(), tierTranscript(tier)); err != nil {
					t.Fatalf("Write error = %v, want nil", err)
				}
				wantCalls := 1
				if tc.wantShorten {
					wantCalls = 2
				}
				if len(gen.Calls) != wantCalls {
					t.Errorf("generation client called %d times, want %d", len(gen.Calls), wantCalls)
				}
			})
		}
	}
}

func TestShortenPrompt(t *testing.T) {
	for i, tier := range lengthTiers {
		t.Run(fmt.Sprintf("tier %d", i+1), func(t *testing.T) {
			gen := newStepClient(t,
				stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, bodyOfLength(markGenBody, tier.maxBodyChars+1)), Model: markOutModel}),
				stepResult(llm.GenerateResponse{Text: stepResponseText(markShortTitle, markShortBody), Model: markShortenModel}),
			)
			review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{Text: reviewResponse(), Model: markReviewModel}}
			w := mustNew(t, gen, withStepsEnabled(review))

			if _, err := w.Write(context.Background(), markedTierTranscript(tier)); err != nil {
				t.Fatalf("Write error = %v, want nil", err)
			}
			prompt := gen.Calls[1].Request.SystemPrompt + gen.Calls[1].Request.UserPrompt
			for _, want := range []string{markGenTitle, markGenBody, strconv.Itoa(tier.targetBodyChars), strconv.Itoa(tier.maxBodyChars)} {
				if !strings.Contains(prompt, want) {
					t.Errorf("shorten prompt does not contain %q", want)
				}
			}
			// The shorten step must not see the material: no transcript, no video
			// title, no channel name, no description.
			for _, mark := range []string{markSegment, markTitle, markChannel, markDescription} {
				if strings.Contains(prompt, mark) {
					t.Errorf("shorten prompt contains the material value marked %q", mark)
				}
			}
		})
	}
}

func TestReviewPrompt(t *testing.T) {
	const (
		genOpen, genClose = "<gen>", "</gen>"
		revOpen, revClose = "<rev>", "</rev>"
	)
	genUser := genOpen + "{{.Transcript}}" + genClose + " {{.Title}}"
	reviewUser := revOpen + "{{.Transcript}}" + revClose + " {{.Title}} {{.ChannelName}} {{.Description}} {{.ArticleTitle}} {{.ArticleBody}}"

	gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel}))
	review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{Text: reviewResponse(), Model: markReviewModel}}
	w := mustNew(t, gen, Options{
		UserTemplatePath: writeOverrideFile(t, genUser),
		Review:           ReviewOptions{Enabled: true, Client: review, UserTemplatePath: writeOverrideFile(t, reviewUser)},
	})

	tr := validTranscript()
	if _, err := w.Write(context.Background(), tr); err != nil {
		t.Fatalf("Write error = %v, want nil", err)
	}
	genPrompt := gen.Calls[0].Request.UserPrompt
	reviewPrompt := review.Calls[0].Request.UserPrompt

	extract := func(t *testing.T, text, openTag, closeTag string) string {
		t.Helper()
		start := strings.Index(text, openTag)
		end := strings.Index(text, closeTag)
		if start < 0 || end < start {
			t.Fatalf("prompt %q does not contain %q ... %q", text, openTag, closeTag)
		}
		return text[start+len(openTag) : end]
	}
	genTranscript := extract(t, genPrompt, genOpen, genClose)
	reviewTranscript := extract(t, reviewPrompt, revOpen, revClose)
	if genTranscript != reviewTranscript {
		t.Errorf("review transcript = %q, want the generation transcript %q", reviewTranscript, genTranscript)
	}
	for _, want := range []string{markTitle, markChannel, markDescription, markGenTitle, markGenBody} {
		if !strings.Contains(reviewPrompt, want) {
			t.Errorf("review prompt does not contain the value marked %q", want)
		}
	}
}

func TestWriteStepMalformedOutput(t *testing.T) {
	t.Run("shorten output", func(t *testing.T) {
		cases := []struct{ name, text string }{
			{"first line is not a heading", "no heading\nbody"},
			{"body is empty", "# T\n \t "},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				gen := newStepClient(t,
					stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, overLimitBody()), Model: markOutModel}),
					stepResult(llm.GenerateResponse{Text: tc.text, Model: markOutModel}),
				)
				review := &llmtestutil.FakeLLMClient{}
				w := mustNew(t, gen, withStepsEnabled(review))

				a, err := w.Write(context.Background(), validTranscript())
				requireStepError(t, err, ErrMalformedOutput, StepShorten, a)
				if len(review.Calls) != 0 {
					t.Errorf("review client called %d times, want 0", len(review.Calls))
				}
			})
		}
	})

	t.Run("applied text", func(t *testing.T) {
		// Deleting the whole title leaves an empty title, which the
		// generated-text check rejects.
		gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel}))
		review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{
			Text:  reviewResponse(deleteItem(markGenTitle, "unsupported", markRevisionEvidence)),
			Model: markReviewModel,
		}}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(context.Background(), validTranscript())
		requireStepError(t, err, ErrMalformedOutput, StepReview, a)
	})
}

// articleBodyPart returns a's body without the source block the writer
// appends, so a test can count it as the final length check does.
func articleBodyPart(a Article) string {
	return strings.TrimSuffix(a.Body, bodySeparator+sourceBlock(testSourceURL))
}

// requireLengthWarning checks that a carries a warning for its own body and
// the limit, not for any other text.
func requireLengthWarning(t *testing.T, a Article, limit int) {
	t.Helper()
	w := a.LengthWarning
	if !w.Present() {
		t.Fatal("Article.LengthWarning is not present, want a warning")
	}
	if want := bodyChars(articleBodyPart(a)); w.BodyChars() != want {
		t.Errorf("LengthWarning.BodyChars = %d, want the article body's %d", w.BodyChars(), want)
	}
	if w.BodyChars() <= limit {
		t.Errorf("LengthWarning.BodyChars = %d, want more than %d", w.BodyChars(), limit)
	}
	if w.Limit() != limit {
		t.Errorf("LengthWarning.Limit = %d, want %d", w.Limit(), limit)
	}
}

func requireNoLengthWarning(t *testing.T, a Article) {
	t.Helper()
	if a.LengthWarning.Present() {
		t.Errorf("Article.LengthWarning = %+v, want none", a.LengthWarning)
	}
}

func TestWriteLengthWarning(t *testing.T) {
	longer := markShortBody + strings.Repeat("a", firstTier.maxBodyChars)

	t.Run("shorten result over the limit goes on to review", func(t *testing.T) {
		gen := newStepClient(t,
			stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, overLimitBody()), Model: markOutModel}),
			stepResult(llm.GenerateResponse{Text: stepResponseText(markShortTitle, overLimitShortenBody()), Model: markShortenModel}),
		)
		review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{Text: reviewResponse(), Model: markReviewModel}}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(context.Background(), validTranscript())
		if err != nil {
			t.Fatalf("Write error = %v, want nil", err)
		}
		requireLengthWarning(t, a, firstTier.maxBodyChars)
		if len(gen.Calls) != 2 {
			t.Errorf("generation client called %d times, want 2 (generation and one shorten)", len(gen.Calls))
		}
		if len(review.Calls) != 1 {
			t.Errorf("review client called %d times, want 1", len(review.Calls))
		}
	})

	t.Run("review lengthens the body past the limit", func(t *testing.T) {
		gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel}))
		review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{
			Text:  reviewResponse(replaceItem(markGenBody, longer, "meaning_change", markRevisionEvidence)),
			Model: markReviewModel,
		}}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(context.Background(), validTranscript())
		if err != nil {
			t.Fatalf("Write error = %v, want nil", err)
		}
		requireLengthWarning(t, a, firstTier.maxBodyChars)
	})

	t.Run("review lengthens the body with shorten disabled", func(t *testing.T) {
		gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel}))
		review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{
			Text:  reviewResponse(replaceItem(markGenBody, longer, "meaning_change", markRevisionEvidence)),
			Model: markReviewModel,
		}}
		w := mustNew(t, gen, Options{Review: ReviewOptions{Enabled: true, Client: review}})

		a, err := w.Write(context.Background(), validTranscript())
		if err != nil {
			t.Fatalf("Write error = %v, want nil", err)
		}
		requireLengthWarning(t, a, firstTier.maxBodyChars)
	})

	t.Run("no shorten and no review still checks", func(t *testing.T) {
		gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, overLimitBody()), Model: markOutModel}))
		w := mustNew(t, gen, Options{})

		a, err := w.Write(context.Background(), validTranscript())
		if err != nil {
			t.Fatalf("Write error = %v, want nil", err)
		}
		requireLengthWarning(t, a, firstTier.maxBodyChars)
		if len(gen.Calls) != 1 {
			t.Errorf("generation client called %d times, want 1 (no shorten)", len(gen.Calls))
		}
	})

	t.Run("over the limit midway and within it at the end", func(t *testing.T) {
		gen := newStepClient(t,
			stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, overLimitBody()), Model: markOutModel}),
			stepResult(llm.GenerateResponse{Text: stepResponseText(markShortTitle, overLimitShortenBody()), Model: markShortenModel}),
		)
		review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{
			Text:  reviewResponse(replaceItem(overLimitShortenBody(), markShortBody, "meaning_change", markRevisionEvidence)),
			Model: markReviewModel,
		}}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(context.Background(), validTranscript())
		if err != nil {
			t.Fatalf("Write error = %v, want nil", err)
		}
		requireNoLengthWarning(t, a)
	})

	t.Run("shorten result longer than the original is used", func(t *testing.T) {
		// The shorten response is longer than the 4,001-character original and
		// is still over the limit; review must receive it, not the original.
		lengthened := markShortBody + strings.Repeat("a", firstTier.maxBodyChars+500)
		gen := newStepClient(t,
			stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, overLimitBody()), Model: markOutModel}),
			stepResult(llm.GenerateResponse{Text: stepResponseText(markShortTitle, lengthened), Model: markShortenModel}),
		)
		review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{Text: reviewResponse(), Model: markReviewModel}}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(context.Background(), validTranscript())
		if err != nil {
			t.Fatalf("Write error = %v, want nil", err)
		}
		requireLengthWarning(t, a, firstTier.maxBodyChars)
		if len(review.Calls) != 1 || !strings.Contains(review.Calls[0].Request.UserPrompt, lengthened) {
			t.Errorf("review prompt does not hold the lengthened shorten body")
		}
		if !strings.HasPrefix(articleBodyPart(a), markShortBody) {
			t.Errorf("article body does not start with the shorten body marker")
		}
	})

	// The first tier is covered above. The longer tiers check their own limit
	// and target, with templates that reference none of the tier values.
	const overrideMark = "mark-override-template"
	const materialOnly = overrideMark + " {{.Title}} {{.ChannelName}} {{.Description}} {{.Transcript}}"
	for i, tier := range lengthTiers[1:] {
		for _, over := range []int{0, 1} {
			t.Run(fmt.Sprintf("tier %d/over by %d with shorten off", i+2, over), func(t *testing.T) {
				body := bodyOfLength(markGenBody, tier.maxBodyChars+over)
				gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, body), Model: markOutModel}))
				w := mustNew(t, gen, Options{})

				a, err := w.Write(context.Background(), tierTranscript(tier))
				if err != nil {
					t.Fatalf("Write error = %v, want nil", err)
				}
				if over == 0 {
					requireNoLengthWarning(t, a)
					return
				}
				requireLengthWarning(t, a, tier.maxBodyChars)
			})
		}
		t.Run(fmt.Sprintf("tier %d/material only overrides", i+2), func(t *testing.T) {
			over := bodyOfLength(markGenBody, tier.maxBodyChars+1)
			gen := newStepClient(t,
				stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, over), Model: markOutModel}),
				stepResult(llm.GenerateResponse{Text: stepResponseText(markShortTitle, over), Model: markShortenModel}),
			)
			w := mustNew(t, gen, Options{
				SystemTemplatePath: writeOverrideFile(t, materialOnly),
				UserTemplatePath:   writeOverrideFile(t, materialOnly),
				Shorten:            ShortenOptions{Enabled: true},
			})

			a, err := w.Write(context.Background(), tierTranscript(tier))
			if err != nil {
				t.Fatalf("Write error = %v, want nil", err)
			}
			requireLengthWarning(t, a, tier.maxBodyChars)
			if len(gen.Calls) != 2 {
				t.Fatalf("generation client called %d times, want 2", len(gen.Calls))
			}
			generation := gen.Calls[0].Request
			for side, prompt := range map[string]string{"system": generation.SystemPrompt, "user": generation.UserPrompt} {
				if !strings.Contains(prompt, overrideMark) {
					t.Errorf("%s prompt is not the override template", side)
				}
			}
			shorten := gen.Calls[1].Request.SystemPrompt + gen.Calls[1].Request.UserPrompt
			for _, want := range []string{strconv.Itoa(tier.targetBodyChars), strconv.Itoa(tier.maxBodyChars)} {
				if !strings.Contains(shorten, want) {
					t.Errorf("shorten prompt does not contain %q", want)
				}
			}
		})
	}

	t.Run("failure after an over-limit body is still a failure", func(t *testing.T) {
		gen := newStepClient(t,
			stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, overLimitBody()), Model: markOutModel}),
			stepResult(llm.GenerateResponse{Text: stepResponseText(markShortTitle, overLimitShortenBody()), Model: markShortenModel}),
		)
		reviewErr := errors.New("review call failed")
		review := &llmtestutil.FakeLLMClient{Err: reviewErr}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(context.Background(), validTranscript())
		if !errors.Is(err, reviewErr) {
			t.Fatalf("Write error = %v, want it to wrap %v", err, reviewErr)
		}
		if a != (Article{}) {
			t.Errorf("Write article = %+v, want the zero value", a)
		}
	})
}

func TestWriteReviewApplies(t *testing.T) {
	t.Run("applies a revision", func(t *testing.T) {
		edited := markGenTitle + "-edited"
		gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel}))
		review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{
			Text:  reviewResponse(replaceItem(markGenTitle, edited, "meaning_change", markRevisionEvidence)),
			Model: markReviewModel,
		}}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(context.Background(), validTranscript())
		if err != nil {
			t.Fatalf("Write error = %v, want nil", err)
		}
		if a.Title != edited {
			t.Errorf("Title = %q, want the revised title %q", a.Title, edited)
		}
		if !strings.HasPrefix(a.Body, markGenBody) {
			t.Errorf("Body = %q, want it to start with the unchanged body %q", a.Body, markGenBody)
		}
		if a.Review == nil {
			t.Fatal("Review = nil, want the review result")
		}
		want := []Revision{{Before: markGenTitle, Action: ActionReplace, After: edited, Reason: ReasonMeaningChange, Evidence: markRevisionEvidence}}
		if !slices.Equal(a.Review.Revisions, want) {
			t.Errorf("Review.Revisions = %+v, want %+v", a.Review.Revisions, want)
		}
		if a.Review.Model.Model != markReviewModel {
			t.Errorf("Review.Model.Model = %q, want %q", a.Review.Model.Model, markReviewModel)
		}
	})

	t.Run("applies a no-change revision", func(t *testing.T) {
		// The response holds one replacement whose before and after are the
		// same string, so the reviewed title is unchanged and Write still
		// succeeds with the revision kept in response order.
		gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel}))
		review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{
			Text:  reviewResponse(replaceItem(markGenTitle, markGenTitle, "meaning_change", markRevisionEvidence)),
			Model: markReviewModel,
		}}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(context.Background(), validTranscript())
		if err != nil {
			t.Fatalf("Write error = %v, want nil", err)
		}
		if a == (Article{}) {
			t.Fatal("Write article is the zero value, want the reviewed article")
		}
		if a.Title != markGenTitle {
			t.Errorf("Title = %q, want the unchanged title %q", a.Title, markGenTitle)
		}
		if want := markGenBody + bodySeparator + sourceBlock(testSourceURL); a.Body != want {
			t.Errorf("Body = %q, want %q", a.Body, want)
		}
		if a.Review == nil {
			t.Fatal("Review = nil, want the review result")
		}
		want := []Revision{{Before: markGenTitle, Action: ActionReplace, After: markGenTitle, Reason: ReasonMeaningChange, Evidence: markRevisionEvidence}}
		if !slices.Equal(a.Review.Revisions, want) {
			t.Errorf("Review.Revisions = %+v, want %+v", a.Review.Revisions, want)
		}
	})

	t.Run("applies a no-change and a changed revision", func(t *testing.T) {
		// The changed body revision comes first and the no-change title
		// revision second, so response order differs from document order: a
		// list sorted by position would fail the comparison below.
		edited := markGenBody + "-edited"
		gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel}))
		review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{
			Text: reviewResponse(
				replaceItem(markGenBody, edited, "meaning_change", markRevisionEvidence),
				replaceItem(markGenTitle, markGenTitle, "meaning_change", markRevisionEvidence),
			),
			Model: markReviewModel,
		}}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(context.Background(), validTranscript())
		if err != nil {
			t.Fatalf("Write error = %v, want nil", err)
		}
		if a == (Article{}) {
			t.Fatal("Write article is the zero value, want the reviewed article")
		}
		if a.Title != markGenTitle {
			t.Errorf("Title = %q, want the unchanged title %q", a.Title, markGenTitle)
		}
		if want := edited + bodySeparator + sourceBlock(testSourceURL); a.Body != want {
			t.Errorf("Body = %q, want %q", a.Body, want)
		}
		if a.Review == nil {
			t.Fatal("Review = nil, want the review result")
		}
		want := []Revision{
			{Before: markGenBody, Action: ActionReplace, After: edited, Reason: ReasonMeaningChange, Evidence: markRevisionEvidence},
			{Before: markGenTitle, Action: ActionReplace, After: markGenTitle, Reason: ReasonMeaningChange, Evidence: markRevisionEvidence},
		}
		if !slices.Equal(a.Review.Revisions, want) {
			t.Errorf("Review.Revisions = %+v, want %+v", a.Review.Revisions, want)
		}
	})

	t.Run("empty list leaves the text", func(t *testing.T) {
		gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel}))
		review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{Text: reviewResponse(), Model: markReviewModel}}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(context.Background(), validTranscript())
		if err != nil {
			t.Fatalf("Write error = %v, want nil", err)
		}
		if a.Title != markGenTitle {
			t.Errorf("Title = %q, want %q", a.Title, markGenTitle)
		}
		wantBody := markGenBody + bodySeparator + sourceBlock(testSourceURL)
		if a.Body != wantBody {
			t.Errorf("Body = %q, want %q", a.Body, wantBody)
		}
		if a.Review == nil {
			t.Fatal("Review = nil, want the (empty) review result, not an inference that the step did not run")
		}
		if len(a.Review.Revisions) != 0 {
			t.Errorf("Review.Revisions = %+v, want empty", a.Review.Revisions)
		}
	})
}

func TestWriteReviewRejects(t *testing.T) {
	cases := []struct {
		name     string
		response string
	}{
		{"not JSON", "not json"},
		{"missing revisions", `{}`},
		{"before not found", reviewResponse(replaceItem("zzz-not-in-the-text", "x", "unsupported", markRevisionEvidence))},
		{"before creates a heading", reviewResponse(replaceItem(markGenBody, "## heading", "unsupported", markRevisionEvidence))},
		{"before has a line feed", reviewResponse(replaceItem(markGenBody+"\n", markGenBody, "unsupported", markRevisionEvidence))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel}))
			review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{Text: tc.response, Model: markReviewModel}}
			w := mustNew(t, gen, withStepsEnabled(review))

			a, err := w.Write(context.Background(), validTranscript())
			requireStepError(t, err, ErrMalformedOutput, StepReview, a)
		})
	}
}

// TestWriteReviewModelString checks that the review step validates the model
// name and the model version of its response, not only its parsed list.
func TestWriteReviewModelString(t *testing.T) {
	cases := []struct {
		name    string
		model   string
		version string
	}{
		{"empty model", "", ""},
		{"whitespace model", " \t", ""},
		{"control character in model", "review\x1b[31m", ""},
		{"control character in model version", markReviewModel, "v\x00"},
		{"newline in model version", markReviewModel, "v\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel}))
			review := &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{Text: reviewResponse(), Model: tc.model, ModelVersion: tc.version}}
			w := mustNew(t, gen, withStepsEnabled(review))

			a, err := w.Write(context.Background(), validTranscript())
			requireStepError(t, err, ErrMalformedOutput, StepReview, a)
		})
	}
}

func TestWriteStepFailures(t *testing.T) {
	stepSentinel := errors.New("step-specific failure")
	targets := []struct {
		name   string
		target error
	}{
		{"truncated", llm.ErrTruncated},
		{"empty response", llm.ErrEmptyResponse},
		{"deadline", context.DeadlineExceeded},
		{"step sentinel", stepSentinel},
	}
	steps := []struct {
		name string
		step Step
	}{
		{"shorten", StepShorten},
		{"review", StepReview},
	}
	for _, st := range steps {
		for _, tc := range targets {
			t.Run(st.name+"/"+tc.name, func(t *testing.T) {
				failure := fmt.Errorf("fake: %w", tc.target)
				var gen *llmtestutil.FakeLLMSequence
				var review *llmtestutil.FakeLLMClient
				if st.step == StepShorten {
					gen = newStepClient(t,
						stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, overLimitBody()), Model: markOutModel}),
						llmtestutil.FakeLLMSequenceStep{Err: failure},
					)
					review = &llmtestutil.FakeLLMClient{}
				} else {
					gen = newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel}))
					review = &llmtestutil.FakeLLMClient{Err: failure}
				}
				w := mustNew(t, gen, withStepsEnabled(review))

				a, err := w.Write(context.Background(), validTranscript())
				requireStepError(t, err, tc.target, st.step, a)
				if len(review.Calls) != 0 && st.step == StepShorten {
					t.Errorf("review client called %d times, want 0", len(review.Calls))
				}
			})
		}
	}
}

func TestWriteStepContextDone(t *testing.T) {
	t.Run("shorten not run", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		gen := newStepClient(t, llmtestutil.FakeLLMSequenceStep{Respond: func(context.Context, llm.GenerateRequest) (llm.GenerateResponse, error) {
			cancel()
			return llm.GenerateResponse{Text: stepResponseText(markGenTitle, overLimitBody()), Model: markOutModel}, nil
		}})
		review := &llmtestutil.FakeLLMClient{}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(ctx, validTranscript())
		requireStepError(t, err, context.Canceled, StepShorten, a)
		if len(gen.Calls) != 1 {
			t.Errorf("generation client called %d times, want 1 (the shorten step must not run)", len(gen.Calls))
		}
		if len(review.Calls) != 0 {
			t.Errorf("review client called %d times, want 0", len(review.Calls))
		}
	})

	t.Run("review not run", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		gen := newStepClient(t, llmtestutil.FakeLLMSequenceStep{Respond: func(context.Context, llm.GenerateRequest) (llm.GenerateResponse, error) {
			cancel()
			return llm.GenerateResponse{Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel}, nil
		}})
		review := &llmtestutil.FakeLLMClient{}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(ctx, validTranscript())
		requireStepError(t, err, context.Canceled, StepReview, a)
		if len(review.Calls) != 0 {
			t.Errorf("review client called %d times, want 0", len(review.Calls))
		}
	})

	t.Run("review not run after the shorten step", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		gen := newStepClient(t,
			stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, overLimitBody()), Model: markOutModel}),
			llmtestutil.FakeLLMSequenceStep{Respond: func(context.Context, llm.GenerateRequest) (llm.GenerateResponse, error) {
				cancel()
				return llm.GenerateResponse{Text: stepResponseText(markShortTitle, markShortBody), Model: markShortenModel}, nil
			}},
		)
		review := &llmtestutil.FakeLLMClient{}
		w := mustNew(t, gen, withStepsEnabled(review))

		a, err := w.Write(ctx, validTranscript())
		requireStepError(t, err, context.Canceled, StepReview, a)
		if len(gen.Calls) != 2 {
			t.Errorf("generation client called %d times, want 2", len(gen.Calls))
		}
		if len(review.Calls) != 0 {
			t.Errorf("review client called %d times, want 0", len(review.Calls))
		}
	})
}

func TestWriteStepExpansionFailure(t *testing.T) {
	t.Run("shorten template", func(t *testing.T) {
		gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText("short", overLimitBody()), Model: markOutModel}))
		review := &llmtestutil.FakeLLMClient{}
		w := mustNew(t, gen, Options{
			Shorten: ShortenOptions{Enabled: true, UserTemplatePath: writeOverrideFile(t, "{{index .ArticleTitle 100}}")},
			Review:  ReviewOptions{Enabled: true, Client: review},
		})

		a, err := w.Write(context.Background(), validTranscript())
		requireStepError(t, err, ErrInvalidTemplate, StepShorten, a)
		if !strings.Contains(err.Error(), shortenUserTemplateName) {
			t.Errorf("Write error = %v, want it to name the %s template", err, shortenUserTemplateName)
		}
	})

	t.Run("review prompt too large", func(t *testing.T) {
		tr := validTranscript()
		tr.Segments = []transcript.Segment{{Text: strings.Repeat("a", maxPromptBytes+1)}}
		gen := newStepClient(t, stepResult(llm.GenerateResponse{Text: stepResponseText(markGenTitle, markGenBody), Model: markOutModel}))
		review := &llmtestutil.FakeLLMClient{}
		w := mustNew(t, gen, Options{
			// The generation prompt must not embed the transcript, so it
			// stays small and the review prompt is the first to overflow.
			UserTemplatePath: writeOverrideFile(t, "x"),
			Review:           ReviewOptions{Enabled: true, Client: review, UserTemplatePath: writeOverrideFile(t, "{{.Transcript}}")},
		})

		a, err := w.Write(context.Background(), tr)
		requireStepError(t, err, ErrInvalidTemplate, StepReview, a)
		if !strings.Contains(err.Error(), reviewUserTemplateName) {
			t.Errorf("Write error = %v, want it to name the %s template", err, reviewUserTemplateName)
		}
	})
}

// TestArticleCarriesChannelName checks that the article's channel name is the
// transcript's on every path that builds an article: a full run and a resume
// after each artifact stage.
func TestArticleCarriesChannelName(t *testing.T) {
	review := func() *llmtestutil.FakeLLMClient {
		return &llmtestutil.FakeLLMClient{Result: llm.GenerateResponse{Text: reviewResponse(), Model: markReviewModel}}
	}
	revisions := []Revision{{Before: markShortBody, Action: ActionReplace, After: markShortBody + "-reused", Reason: ReasonMeaningChange, Evidence: markRevisionEvidence}}
	cases := []struct {
		name string
		w    func(t *testing.T) ArticleWriter
	}{
		{"full run", func(t *testing.T) ArticleWriter {
			return mustNew(t, newFakeClient(), Options{})
		}},
		{"resume after generation", func(t *testing.T) ArticleWriter {
			store := &fakeArtifactStore{loadResult: resumeChainGeneration()}
			return mustNew(t, newStepClient(t), Options{
				Shorten:   ShortenOptions{Enabled: true},
				Review:    ReviewOptions{Enabled: true, Client: review()},
				Artifacts: ArtifactOptions{Store: store, Resume: StageGeneration},
			})
		}},
		{"resume after shorten", func(t *testing.T) ArticleWriter {
			store := &fakeArtifactStore{loadResult: resumeChainShorten()}
			return mustNew(t, nil, Options{
				Shorten:   ShortenOptions{Enabled: true},
				Review:    ReviewOptions{Enabled: true, Client: review()},
				Artifacts: ArtifactOptions{Store: store, Resume: StageShorten},
			})
		}},
		{"resume after review", func(t *testing.T) ArticleWriter {
			store := &fakeArtifactStore{loadResult: resumeChainReview(revisions)}
			return mustNew(t, nil, Options{
				Shorten:   ShortenOptions{Enabled: true},
				Review:    ReviewOptions{Enabled: true},
				Artifacts: ArtifactOptions{Store: store, Resume: StageReview},
			})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tr := validTranscript()
			a, err := tc.w(t).Write(context.Background(), tr)
			if err != nil {
				t.Fatalf("Write error = %v, want nil", err)
			}
			if tr.ChannelName == "" || a.ChannelName != tr.ChannelName {
				t.Errorf("Article.ChannelName = %q, want the transcript's %q", a.ChannelName, tr.ChannelName)
			}
		})
	}
}
