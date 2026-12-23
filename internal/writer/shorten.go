package writer

import (
	"context"

	"github.com/isseis/yt2column/internal/llm"
)

// runShorten runs the shorten step: it expands the shorten templates with the
// text's title, body, and the tier's length values, calls the generation LLM
// client once, and checks the response with the generation rules. A body still
// over the limit is returned as it is: the final length check, not this step,
// reports an overrun. Every failure is a *StepError. The returned StageUsage
// is the stage's usage when Generate ran, or OriginNone when a failure
// happened before it.
func (w *templateWriter) runShorten(ctx context.Context, title, body string, tier lengthTier) (string, string, *StepModel, StageUsage, error) {
	data := shortenTemplateData{
		ArticleTitle:    title,
		ArticleBody:     body,
		BodyChars:       bodyChars(body),
		TargetBodyChars: tier.targetBodyChars,
		MaxBodyChars:    tier.maxBodyChars,
	}
	system, user, err := w.shorten.expand(data)
	if err != nil {
		return "", "", nil, StageUsage{}, stepError(StepShorten, err)
	}
	resp, err := w.client.Generate(ctx, llm.GenerateRequest{SystemPrompt: system, UserPrompt: user, MaxOutputTokens: 0})
	usage := stageUsage(resp, w.clock())
	if err != nil {
		return "", "", nil, usage, stepError(StepShorten, err)
	}
	title, body, err = checkResponse(resp)
	if err != nil {
		return "", "", nil, usage, stepError(StepShorten, err)
	}
	return title, body, &StepModel{Model: resp.Model, ModelVersion: resp.ModelVersion}, usage, nil
}
