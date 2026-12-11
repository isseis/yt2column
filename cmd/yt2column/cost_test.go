//go:build test

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/llm"
	"github.com/isseis/yt2column/internal/pricing"
	"github.com/isseis/yt2column/internal/writer"
)

// Distinct models and token usages for the three stages, so a test can tell
// which stage produced a value and hand-check its cost against the rate table.
// The generation and shorten models are flat and the review model is
// prompt-tier at or below its threshold.
var (
	costGenTokens    = llm.KnownUsage(llm.TokenCounts{Input: 100, Output: 10})
	costShortTokens  = llm.KnownUsage(llm.TokenCounts{Input: 100, Output: 10})
	costReviewTokens = llm.KnownUsage(llm.TokenCounts{Input: 1000, Output: 200})
)

const (
	costGenModel    = "claude-opus-5-5"
	costShortModel  = "claude-sonnet-5-5"
	costReviewModel = "claude-haiku-5-5"
)

// The fixed call times, one per Generate call. costPeakTime is Monday 01:00
// UTC, inside deepseek-flash's peak window; costOffPeakTime is Monday 04:30
// UTC, outside both of its ranges.
var (
	costGenTime     = time.Date(2026, time.October, 16, 1, 0, 0, 0, time.UTC)
	costShortTime   = time.Date(2026, time.October, 16, 4, 2, 41, 0, time.UTC)
	costReviewTime  = time.Date(2026, time.October, 16, 4, 3, 15, 0, time.UTC)
	costPeakTime    = time.Date(2026, time.October, 19, 1, 0, 0, 0, time.UTC)
	costOffPeakTime = time.Date(2026, time.October, 19, 4, 30, 0, 0, time.UTC)
)

// Hand-checked cost lines, fixed by the rate table and the times above. The
// amount is tokens * rate where rate is microUSD per million tokens, which is
// picoUSD per token: generation 100*4000000 + 10*20000000 = 600,000,000
// picoUSD = 0.000600 USD; shorten 100*2000000 + 10*10000000 = 0.000300;
// review (at or below the 100,000-token threshold) 1000*100000 + 200*500000 =
// 0.000200. The total is 0.001100.
const (
	costGenLine    = "yt2column: cost: generation run known usd=0.000600 flat at=2026-10-16T01:00:00Z"
	costShortLine  = "yt2column: cost: shorten run known usd=0.000300 flat at=2026-10-16T04:02:41Z"
	costReviewLine = "yt2column: cost: review run known usd=0.000200 short-prompt at=2026-10-16T04:03:15Z"
	costRunTotal   = "yt2column: cost-total: run known usd=0.001100"
	costArtTotal   = "yt2column: cost-total: article known usd=0.001100"
)

// useFixedClock wraps the run's writer constructor so the ArticleWriter reads
// the given times in order; the last repeats once the list runs out. It makes
// each stage's call time and the cost line's at= deterministic.
func useFixedClock(e *runEnv, times ...time.Time) {
	index := 0
	inner := e.d.newWriter
	e.d.newWriter = func(client llm.LLMClient, opts writer.Options) (writer.ArticleWriter, error) {
		opts.Clock = func() time.Time {
			now := times[min(index, len(times)-1)]
			index++
			return now
		}
		return inner(client, opts)
	}
}

// costStageLines returns the per-stage cost lines of stderr, in order.
func costStageLines(stderr string) []string {
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSuffix(stderr, "\n"), "\n") {
		if strings.HasPrefix(line, costPrefix) {
			lines = append(lines, line)
		}
	}
	return lines
}

// costTotalLines returns the total lines of stderr, in order.
func costTotalLines(stderr string) []string {
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSuffix(stderr, "\n"), "\n") {
		if strings.HasPrefix(line, costTotalPrefix) {
			lines = append(lines, line)
		}
	}
	return lines
}

// costLines returns every cost line of stderr, stage and total, in the order
// they were written, so a test can tell that the totals follow the stages.
func costLines(stderr string) []string {
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSuffix(stderr, "\n"), "\n") {
		if strings.HasPrefix(line, costPrefix) || strings.HasPrefix(line, costTotalPrefix) {
			lines = append(lines, line)
		}
	}
	return lines
}

// requireCostLines asserts the cost lines of e.stderr equal want, in order.
func requireCostLines(t *testing.T, e *runEnv, want []string) {
	t.Helper()
	if got := costLines(e.stderr.String()); !slices.Equal(got, want) {
		t.Errorf("cost lines = %q, want %q\nstderr:\n%s", got, want, e.stderr.String())
	}
}

// requireNoCostLines asserts no cost line was written.
func requireNoCostLines(t *testing.T, e *runEnv) {
	t.Helper()
	if got := costLines(e.stderr.String()); len(got) != 0 {
		t.Errorf("cost lines = %q, want none", got)
	}
}

// useAllStagesCost sets the clients for a run whose three stages each report a
// distinct priced model and known usage.
func useAllStagesCost(e *runEnv) {
	e.client = usageSequence(
		usageResponse(longGeneratedText(), costGenModel, costGenTokens),
		usageResponse(shortGeneratedText(), costShortModel, costShortTokens),
	)
	e.useReviewClient(usageLLM(usageResponse(reviewJSON("A short body.", "A shorter body."), costReviewModel, costReviewTokens)))
}

func TestRunCostLinesAllStages(t *testing.T) {
	t.Parallel()
	e := newRunEnv(t)
	e.withSteps = true
	useFixedClock(e, costGenTime, costShortTime, costReviewTime)
	useAllStagesCost(e)

	if code := e.run(); code != exitOK {
		t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
	}
	requireCostLines(t, e, []string{
		costGenLine,
		costShortLine,
		costReviewLine,
		costRunTotal,
		costArtTotal,
	})
	// The cost lines come after the token lines, which come after the summary.
	if first, lastToken := strings.Index(e.stderr.String(), costPrefix), strings.LastIndex(e.stderr.String(), tokensPrefix); first < lastToken {
		t.Errorf("cost lines appear before the token lines:\n%s", e.stderr.String())
	}
	// The --out file's front matter holds the article cost rounded to four decimals.
	data, err := os.ReadFile(e.outPath)
	if err != nil {
		t.Fatalf("read --out: %v", err)
	}
	if want := "estimated_cost_usd: \"0.0011\"\n"; !strings.Contains(string(data), want) {
		t.Errorf("--out has no line %q:\n%s", want, data)
	}
	requireSafeOutput(t, e.stdout.String(), e.stderr.String(), e.outPath)

	// A stage whose counts are known but whose pricing condition is not
	// reports an unknown cost without losing its token counts.
	t.Run("counts known, cost unknown", func(t *testing.T) {
		e := newRunEnv(t)
		e.withSteps = true
		useFixedClock(e, costGenTime, costShortTime, costReviewTime)
		e.client = usageSequence(
			usageResponse(longGeneratedText(), costGenModel, costGenTokens),
			usageResponse(shortGeneratedText(), costShortModel, costShortTokens),
		)
		reviewUsage := llm.KnownUsage(llm.TokenCounts{Input: 1000, Output: 200})
		e.useReviewClient(usageLLM(usageResponse(reviewJSON("A short body.", "A shorter body."), "gpt-6-astra", reviewUsage)))

		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		requireCostLines(t, e, []string{
			costGenLine,
			costShortLine,
			"yt2column: cost: review run unknown reason=" + costReasonPricingContextUnknown + " at=2026-10-16T04:03:15Z",
			"yt2column: cost-total: run unknown",
			"yt2column: cost-total: article unknown",
		})
		if want := knownLine("review", tokensRun, "gpt-6-astra", reviewUsage); !slices.Contains(tokenLines(e.stderr.String()), want) {
			t.Errorf("the review token line is missing %q:\n%s", want, e.stderr.String())
		}
		data, err := os.ReadFile(e.outPath) //nolint:gosec // a path inside the test's temporary directory
		if err != nil {
			t.Fatalf("read --out: %v", err)
		}
		if want := "estimated_cost_usd: \"unknown\"\n"; !strings.Contains(string(data), want) {
			t.Errorf("--out has no line %q:\n%s", want, data)
		}
	})
}

func TestRunCostLinesRateBasis(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		model    string
		usage    llm.Usage
		at       time.Time
		wantLine string
	}{
		{
			"deepseek peak",
			"deepseek-flash",
			llm.KnownUsage(llm.TokenCounts{Input: 100, Output: 10}),
			costPeakTime,
			"yt2column: cost: generation run known usd=0.000042 peak at=2026-10-19T01:00:00Z",
		},
		{
			"deepseek off-peak",
			"deepseek-flash",
			llm.KnownUsage(llm.TokenCounts{Input: 100, Output: 10}),
			costOffPeakTime,
			"yt2column: cost: generation run known usd=0.000021 off-peak at=2026-10-19T04:30:00Z",
		},
		{
			"claude flat",
			costGenModel,
			costGenTokens,
			costGenTime,
			costGenLine,
		},
		{
			"claude short-prompt",
			costReviewModel,
			costReviewTokens,
			costGenTime,
			"yt2column: cost: generation run known usd=0.000200 short-prompt at=2026-10-16T01:00:00Z",
		},
		{
			"claude long-prompt",
			costReviewModel,
			llm.KnownUsage(llm.TokenCounts{Input: 100001}),
			costGenTime,
			"yt2column: cost: generation run known usd=0.050001 long-prompt at=2026-10-16T01:00:00Z",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newRunEnv(t)
			e.withSteps = true
			e.args = []string{"--no-shorten", "--no-review", "--out", e.outPath, runVideoURL}
			useFixedClock(e, tc.at)
			e.client = usageLLM(usageResponse(shortGeneratedText(), tc.model, tc.usage))

			if code := e.run(); code != exitOK {
				t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
			}
			if got := costStageLines(e.stderr.String()); !slices.Equal(got, []string{tc.wantLine}) {
				t.Errorf("stage cost lines = %q, want %q", got, tc.wantLine)
			}
		})
	}
}

func TestRunCostLinesUnknown(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		client     llm.LLMClient
		wantReason string
		wantExit   int
	}{
		{
			"unknown usage",
			usageLLM(usageResponse(shortGeneratedText(), costGenModel, llm.UnknownUsage(llm.RuleNotNonNegativeInteger, "completion_tokens"))),
			costReasonUsageUnknown,
			exitOK,
		},
		{
			"no model",
			funcLLM(func(context.Context, llm.GenerateRequest) (llm.GenerateResponse, error) {
				return llm.GenerateResponse{Usage: costGenTokens}, fmt.Errorf("stub: %w", llm.ErrTruncated)
			}),
			costReasonNoModel,
			exitFailure,
		},
		{
			"unpriced model",
			usageLLM(usageResponse(shortGeneratedText(), "gpt-5", costGenTokens)),
			costReasonUnpricedModel,
			exitOK,
		},
		{
			// The counts are known; only the condition the OpenAI rates
			// require is not.
			"pricing context unknown",
			usageLLM(usageResponse(shortGeneratedText(), "gpt-6-astra", llm.KnownUsage(llm.TokenCounts{Input: 100, Output: 10}))),
			costReasonPricingContextUnknown,
			exitOK,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newRunEnv(t)
			e.withSteps = true
			e.args = []string{"--no-shorten", "--no-review", "--out", e.outPath, runVideoURL}
			useFixedClock(e, costGenTime)
			e.client = tc.client

			if code := e.run(); code != tc.wantExit {
				t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, tc.wantExit, e.stderr.String())
			}
			requireCostLines(t, e, []string{
				"yt2column: cost: generation run unknown reason=" + tc.wantReason + " at=2026-10-16T01:00:00Z",
				"yt2column: cost-total: run unknown",
				"yt2column: cost-total: article unknown",
			})
			for _, line := range costStageLines(e.stderr.String()) {
				if strings.Contains(line, costUSD) {
					t.Errorf("an unknown cost line carries a number: %q", line)
				}
			}
			if tc.wantExit == exitOK {
				requirePublished(t, e.outPath)
			} else {
				requireNoFile(t, e.outPath)
			}
		})
	}
}

func TestRunCostLinesSkippedStages(t *testing.T) {
	t.Parallel()
	t.Run("shorten not called", func(t *testing.T) {
		e := newRunEnv(t)
		e.withSteps = true
		useFixedClock(e, costGenTime, costReviewTime)
		e.client = usageLLM(usageResponse(shortGeneratedText(), costGenModel, costGenTokens))
		e.useReviewClient(usageLLM(usageResponse(emptyReviewJSON, costReviewModel, costReviewTokens)))

		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		requireCostLines(t, e, []string{
			costGenLine,
			"yt2column: cost: review run known usd=0.000200 short-prompt at=2026-10-16T04:03:15Z",
			"yt2column: cost-total: run known usd=0.000800",
			"yt2column: cost-total: article known usd=0.000800",
		})
	})

	t.Run("review disabled", func(t *testing.T) {
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--no-review", "--out", e.outPath, runVideoURL}
		useFixedClock(e, costGenTime, costShortTime)
		e.client = usageSequence(
			usageResponse(longGeneratedText(), costGenModel, costGenTokens),
			usageResponse(shortGeneratedText(), costShortModel, costShortTokens),
		)

		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		requireCostLines(t, e, []string{
			costGenLine,
			costShortLine,
			"yt2column: cost-total: run known usd=0.000900",
			"yt2column: cost-total: article known usd=0.000900",
		})
	})
}

// TestRunCostLinesGoldenFormat pins the literal spellings of the known and the
// unknown line, so a change to a prefix, a word, usd=, reason=, or at= is
// caught even though the other tests build the expected lines from constants.
func TestRunCostLinesGoldenFormat(t *testing.T) {
	t.Parallel()
	t.Run("known", func(t *testing.T) {
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--no-shorten", "--no-review", "--out", e.outPath, runVideoURL}
		useFixedClock(e, costGenTime)
		e.client = usageLLM(usageResponse(shortGeneratedText(), costGenModel, costGenTokens))
		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		requireCostLines(t, e, []string{
			"yt2column: cost: generation run known usd=0.000600 flat at=2026-10-16T01:00:00Z",
			"yt2column: cost-total: run known usd=0.000600",
			"yt2column: cost-total: article known usd=0.000600",
		})
	})

	t.Run("unknown", func(t *testing.T) {
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--no-shorten", "--no-review", "--out", e.outPath, runVideoURL}
		useFixedClock(e, costGenTime)
		e.client = usageLLM(usageResponse(shortGeneratedText(), "gpt-5", costGenTokens))
		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		requireCostLines(t, e, []string{
			"yt2column: cost: generation run unknown reason=unpriced-model at=2026-10-16T01:00:00Z",
			"yt2column: cost-total: run unknown",
			"yt2column: cost-total: article unknown",
		})
	})
}

func TestCostTimeWord(t *testing.T) {
	t.Parallel()
	if got := costTimeWord(time.Time{}); got != costNoTime {
		t.Errorf("costTimeWord(zero) = %q, want %q", got, costNoTime)
	}
	if got := costTimeWord(costGenTime); got != "2026-10-16T01:00:00Z" {
		t.Errorf("costTimeWord = %q, want the CallTimeLayout form", got)
	}
}

// TestCostWords checks that the enum-to-word functions map every known value
// and fall back to "invalid" for the zero value and a value outside the
// enumeration.
func TestCostWords(t *testing.T) {
	t.Parallel()
	basis := []struct {
		value pricing.RateBasis
		want  string
	}{
		{pricing.BasisFlat, costBasisFlat},
		{pricing.BasisOffPeak, costBasisOffPeak},
		{pricing.BasisPeak, costBasisPeak},
		{pricing.BasisShortPrompt, costBasisShortPrompt},
		{pricing.BasisLongPrompt, costBasisLongPrompt},
		{pricing.BasisUnset, costInvalid},
		{pricing.RateBasis(99), costInvalid},
	}
	for _, tc := range basis {
		if got := costBasisWord(tc.value); got != tc.want {
			t.Errorf("costBasisWord(%d) = %q, want %q", tc.value, got, tc.want)
		}
	}
	reasons := []struct {
		value pricing.UnknownReason
		want  string
	}{
		{pricing.ReasonUsageUnknown, costReasonUsageUnknown},
		{pricing.ReasonNoModel, costReasonNoModel},
		{pricing.ReasonUnpricedModel, costReasonUnpricedModel},
		{pricing.ReasonPricingContextUnknown, costReasonPricingContextUnknown},
		{pricing.ReasonUnset, costInvalid},
		{pricing.ReasonInvalid, costInvalid},
		{pricing.UnknownReason(99), costInvalid},
	}
	for _, tc := range reasons {
		if got := costReasonWord(tc.value); got != tc.want {
			t.Errorf("costReasonWord(%d) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestRunCostLinesOmitModel(t *testing.T) {
	t.Parallel()
	t.Run("unpriced model name stays out of the cost lines", func(t *testing.T) {
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--no-shorten", "--no-review", "--out", e.outPath, runVideoURL}
		useFixedClock(e, costGenTime)
		e.client = usageLLM(usageResponse(shortGeneratedText(), "mystery-model", costGenTokens))

		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		if !strings.Contains(e.stderr.String(), tokensModel+"mystery-model") {
			t.Errorf("the token line does not name the model:\n%s", e.stderr.String())
		}
		for _, line := range costStageLines(e.stderr.String()) {
			if strings.Contains(line, "mystery-model") {
				t.Errorf("a cost line names the model: %q", line)
			}
		}
		requireSafeOutput(t, e.stdout.String(), e.stderr.String(), e.outPath)
	})

	t.Run("a secret in the model name is masked on stderr", func(t *testing.T) {
		// The mystery-model subtest above pins that the cost lines omit the
		// model. Here redact.Line masks the secret from the CLI's own lines, so
		// the check pins that masking still holds. The published article header
		// (the --out file) writes the raw model name, a pre-existing behavior
		// this task does not change, so this subtest deliberately does not
		// claim the published output is secret-free.
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--no-shorten", "--no-review", "--out", e.outPath, runVideoURL}
		useFixedClock(e, costGenTime)
		e.client = usageLLM(usageResponse(shortGeneratedText(), testAPIKey, costGenTokens))

		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		for _, s := range secretStrings() {
			if strings.Contains(e.stderr.String(), s) {
				t.Errorf("stderr holds a secret or its tail")
			}
		}
	})
}

// Serial: the transcript failure row makes the CLI start the yt-dlp tripwire script that newRunEnv wrote.
func TestRunCostLinesBeforeLLM(t *testing.T) {
	requireSerial(t)
	cases := []struct {
		name    string
		prepare func(t *testing.T, e *runEnv)
	}{
		{"usage error", func(_ *testing.T, e *runEnv) { e.args = []string{runVideoURL} }},
		{"configuration error", func(_ *testing.T, e *runEnv) { delete(e.env, "DEEPSEEK_API_KEY") }},
		{"--after rejection", func(_ *testing.T, e *runEnv) {
			e.args = []string{"--after", "generation", "--out", e.outPath, runVideoURL}
		}},
		{"transcript failure", func(t *testing.T, e *runEnv) { removeVideoCache(t, e.cacheDir) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newRunEnv(t)
			useFixedClock(e, costGenTime)
			tc.prepare(t, e)
			if code := e.run(); code == exitOK {
				t.Fatalf("exit code = %d, want a failure\nstderr:\n%s", code, e.stderr.String())
			}
			requireNoCostLines(t, e)
		})
	}
}

func TestRunCostLinesFailure(t *testing.T) {
	t.Parallel()
	// Each rejected-response sentinel that carries a usage and a model still
	// records the generation stage's known cost before the failure line.
	for _, sentinel := range []error{llm.ErrTruncated, llm.ErrUnexpectedFinishReason, llm.ErrEmptyResponse} {
		t.Run("rejected response: "+sentinel.Error(), func(t *testing.T) {
			e := newRunEnv(t)
			e.withSteps = true
			e.args = []string{"--no-shorten", "--no-review", "--out", e.outPath, runVideoURL}
			useFixedClock(e, costGenTime)
			e.client = funcLLM(func(context.Context, llm.GenerateRequest) (llm.GenerateResponse, error) {
				return usageResponse("", costGenModel, costGenTokens), fmt.Errorf("stub: %w", sentinel)
			})

			if code := e.run(); code == exitOK {
				t.Fatalf("exit code = %d, want a failure (the response was rejected)", code)
			}
			requireCostLines(t, e, []string{
				costGenLine,
				"yt2column: cost-total: run known usd=0.000600",
				"yt2column: cost-total: article known usd=0.000600",
			})
			if last, failure := strings.LastIndex(e.stderr.String(), costTotalPrefix), strings.Index(e.stderr.String(), "the write stage failed"); failure < last {
				t.Errorf("the failure line appears before the cost lines:\n%s", e.stderr.String())
			}
		})
	}

	t.Run("generation failure with no usage", func(t *testing.T) {
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--no-shorten", "--no-review", "--out", e.outPath, runVideoURL}
		useFixedClock(e, costGenTime)
		e.client = funcLLM(func(context.Context, llm.GenerateRequest) (llm.GenerateResponse, error) {
			return llm.GenerateResponse{}, context.DeadlineExceeded
		})

		if code := e.run(); code == exitOK {
			t.Fatalf("exit code = %d, want a failure (the call had no usage)", code)
		}
		requireCostLines(t, e, []string{
			"yt2column: cost: generation run unknown reason=usage-unknown at=2026-10-16T01:00:00Z",
			"yt2column: cost-total: run unknown",
			"yt2column: cost-total: article unknown",
		})
	})

	t.Run("a rejected response with an unconfirmed condition", func(t *testing.T) {
		// The rejected response's counts are known, but the OpenAI rate's
		// condition is not, so the failure's cost line is unknown while the
		// token line keeps the counts, and no article is published.
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--no-shorten", "--no-review", "--out", e.outPath, runVideoURL}
		useFixedClock(e, costGenTime)
		rejectedUsage := llm.KnownUsage(llm.TokenCounts{Input: 1000, Output: 200})
		e.client = funcLLM(func(context.Context, llm.GenerateRequest) (llm.GenerateResponse, error) {
			return usageResponse("", "gpt-6-astra", rejectedUsage),
				fmt.Errorf("stub: %w", llm.ErrTruncated)
		})

		if code := e.run(); code == exitOK {
			t.Fatalf("exit code = %d, want a failure (the response was rejected)", code)
		}
		requireTokenLines(t, e, []string{knownLine("generation", tokensRun, "gpt-6-astra", rejectedUsage)})
		requireCostLines(t, e, []string{
			"yt2column: cost: generation run unknown reason=" + costReasonPricingContextUnknown + " at=2026-10-16T01:00:00Z",
			"yt2column: cost-total: run unknown",
			"yt2column: cost-total: article unknown",
		})
		requireNoFile(t, e.outPath)
	})

	t.Run("review call fails", func(t *testing.T) {
		e := newRunEnv(t)
		e.withSteps = true
		useFixedClock(e, costGenTime, costShortTime, costReviewTime)
		e.client = usageSequence(
			usageResponse(longGeneratedText(), costGenModel, costGenTokens),
			usageResponse(shortGeneratedText(), costShortModel, costShortTokens),
		)
		e.useReviewClient(funcLLM(func(context.Context, llm.GenerateRequest) (llm.GenerateResponse, error) {
			return llm.GenerateResponse{}, errStubLLM
		}))

		if code := e.run(); code == exitOK {
			t.Fatalf("exit code = %d, want a failure (the review call must fail)", code)
		}
		requireCostLines(t, e, []string{
			costGenLine,
			costShortLine,
			"yt2column: cost: review run unknown reason=usage-unknown at=2026-10-16T04:03:15Z",
			"yt2column: cost-total: run unknown",
			"yt2column: cost-total: article unknown",
		})
	})

	t.Run("length warning after review keeps both stages' lines", func(t *testing.T) {
		e := newRunEnv(t)
		e.withSteps = true
		tooLong := "A short body." + strings.Repeat("a", 10000)
		useFixedClock(e, costGenTime, costReviewTime)
		e.client = usageLLM(usageResponse(shortGeneratedText(), costGenModel, costGenTokens))
		e.useReviewClient(usageLLM(usageResponse(reviewJSON("A short body.", tooLong), costReviewModel, costReviewTokens)))

		// The final length check only warns, so the run succeeds and reports
		// the generation and review cost together with the warning.
		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		requireWarningLine(t, e.stderr.String(), "yt2column: warning: the article body is 10013 characters, over the 4000-character limit")
		requireCostLines(t, e, []string{
			costGenLine,
			costReviewLine,
			"yt2column: cost-total: run known usd=0.000800",
			"yt2column: cost-total: article known usd=0.000800",
		})
	})

	t.Run("file publish failure after every stage", func(t *testing.T) {
		e := newRunEnv(t)
		e.withSteps = true
		useFixedClock(e, costGenTime, costShortTime, costReviewTime)
		useAllStagesCost(e)
		e.afterFilePublish(func() error { return errInjectedPublish })

		if code := e.run(); code == exitOK {
			t.Fatalf("exit code = %d, want a failure (the publish must fail)", code)
		}
		if !strings.Contains(e.stderr.String(), "the publish stage failed") {
			t.Fatalf("stderr does not report the publish stage:\n%s", e.stderr.String())
		}
		requireCostLines(t, e, []string{costGenLine, costShortLine, costReviewLine, costRunTotal, costArtTotal})
	})

	t.Run("--after accepts the input then fails", func(t *testing.T) {
		dir := saveCostArtifacts(t, func(e *runEnv) {
			useFixedClock(e, costGenTime, costShortTime, costReviewTime)
			useAllStagesCost(e)
		})
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--artifacts", dir, "--after", "generation", "--out", e.outPath, runVideoURL}
		useFixedClock(e, costShortTime, costReviewTime)
		e.client = funcLLM(func(context.Context, llm.GenerateRequest) (llm.GenerateResponse, error) {
			return llm.GenerateResponse{}, errStubLLM
		})
		e.useReviewClient(usageLLM(usageResponse(emptyReviewJSON, costReviewModel, costReviewTokens)))

		if code := e.run(); code == exitOK {
			t.Fatalf("exit code = %d, want a failure (the shorten call must fail)", code)
		}
		requireCostLines(t, e, []string{
			"yt2column: cost: generation reused known usd=0.000600 flat at=2026-10-16T01:00:00Z",
			"yt2column: cost: shorten run unknown reason=usage-unknown at=2026-10-16T04:02:41Z",
			"yt2column: cost-total: run unknown",
			"yt2column: cost-total: article unknown",
		})
	})
}

func TestRunCostLinesFileReviewLogFailure(t *testing.T) {
	t.Parallel()
	e := newRunEnv(t)
	e.withSteps = true
	logPath := filepath.Join(e.base, "review.md")
	e.args = []string{"--review-log", logPath, "--out", e.outPath, runVideoURL}
	useFixedClock(e, costGenTime, costReviewTime)
	e.client = usageLLM(usageResponse(shortGeneratedText(), costGenModel, costGenTokens))
	e.useReviewClient(usageLLM(usageResponse(emptyReviewJSON, costReviewModel, costReviewTokens)))
	// Write the log path once the article is written, so the review log's own
	// create finds it and fails after the article is published.
	e.afterFilePublish(func() error { return os.WriteFile(logPath, []byte("raced"), 0o600) })

	if code := e.run(); code != exitFailure {
		t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitFailure, e.stderr.String())
	}
	if !strings.Contains(e.stderr.String(), "writing the review log to") {
		t.Fatalf("stderr does not report the review-log failure:\n%s", e.stderr.String())
	}
	// The cost lines appear once, not again in the review-log failure report.
	if got := len(costStageLines(e.stderr.String())); got != 2 {
		t.Errorf("stage cost lines = %d, want 2:\n%s", got, e.stderr.String())
	}
	if got := len(costTotalLines(e.stderr.String())); got != 2 {
		t.Errorf("total cost lines = %d, want 2:\n%s", got, e.stderr.String())
	}
}

// saveCostArtifacts saves a run with --artifacts and --keep-cache, set up by
// setup, and returns the artifacts directory. It mirrors saveArtifactsOnce but
// leaves the review client to setup, so a cost test can give the review stage a
// priced model and a known usage.
func saveCostArtifacts(t *testing.T, setup func(*runEnv)) string {
	t.Helper()
	e := newRunEnv(t)
	e.withSteps = true
	dir := artifactsPath(t, e.base)
	e.args = []string{"--artifacts", dir, "--keep-cache", "--out", e.outPath, runVideoURL}
	setup(e)
	if code := e.run(); code != exitOK {
		t.Fatalf("the artifacts run failed: exit code = %d\nstderr:\n%s", code, e.stderr.String())
	}
	return dir
}

func TestRunCostLinesResume(t *testing.T) {
	t.Parallel()
	// Each subtest saves its own artifacts, so a resume never reads a record a
	// sibling subtest wrote.
	save := func(t *testing.T) string {
		t.Helper()
		return saveCostArtifacts(t, func(e *runEnv) {
			useFixedClock(e, costGenTime, costShortTime, costReviewTime)
			useAllStagesCost(e)
		})
	}

	t.Run("after review reuses every stage", func(t *testing.T) {
		dir := save(t)
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--artifacts", dir, "--after", "review", "--out", e.outPath, runVideoURL}

		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		requireCostLines(t, e, []string{
			"yt2column: cost: generation reused known usd=0.000600 flat at=2026-10-16T01:00:00Z",
			"yt2column: cost: shorten reused known usd=0.000300 flat at=2026-10-16T04:02:41Z",
			"yt2column: cost: review reused known usd=0.000200 short-prompt at=2026-10-16T04:03:15Z",
			"yt2column: cost-total: run known usd=0.000000",
			costArtTotal,
		})
	})

	t.Run("after shorten runs review", func(t *testing.T) {
		dir := save(t)
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--artifacts", dir, "--after", "shorten", "--out", e.outPath, runVideoURL}
		useFixedClock(e, costReviewTime)
		e.useReviewClient(usageLLM(usageResponse(emptyReviewJSON, costReviewModel, costReviewTokens)))

		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		requireCostLines(t, e, []string{
			"yt2column: cost: generation reused known usd=0.000600 flat at=2026-10-16T01:00:00Z",
			"yt2column: cost: shorten reused known usd=0.000300 flat at=2026-10-16T04:02:41Z",
			costReviewLine,
			"yt2column: cost-total: run known usd=0.000200",
			costArtTotal,
		})
	})

	t.Run("after generation runs shorten and review", func(t *testing.T) {
		dir := save(t)
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--artifacts", dir, "--after", "generation", "--out", e.outPath, runVideoURL}
		useFixedClock(e, costShortTime, costReviewTime)
		e.client = usageSequence(usageResponse(shortGeneratedText(), costShortModel, costShortTokens))
		e.useReviewClient(usageLLM(usageResponse(emptyReviewJSON, costReviewModel, costReviewTokens)))

		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		requireCostLines(t, e, []string{
			"yt2column: cost: generation reused known usd=0.000600 flat at=2026-10-16T01:00:00Z",
			costShortLine,
			costReviewLine,
			"yt2column: cost-total: run known usd=0.000500",
			costArtTotal,
		})
	})

	t.Run("a reused stage keeps an unknown cost", func(t *testing.T) {
		// Save an OpenAI review whose counts are known but whose pricing
		// condition is not, so the reused stage stays unknown after the
		// resume.
		dir := saveCostArtifacts(t, func(e *runEnv) {
			useFixedClock(e, costGenTime, costShortTime, costReviewTime)
			e.client = usageSequence(
				usageResponse(longGeneratedText(), costGenModel, costGenTokens),
				usageResponse(shortGeneratedText(), costShortModel, costShortTokens),
			)
			e.useReviewClient(usageLLM(usageResponse(emptyReviewJSON, "gpt-6-astra",
				llm.KnownUsage(llm.TokenCounts{Input: 1000, Output: 200}))))
		})
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--artifacts", dir, "--after", "review", "--out", e.outPath, runVideoURL}

		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		requireCostLines(t, e, []string{
			"yt2column: cost: generation reused known usd=0.000600 flat at=2026-10-16T01:00:00Z",
			"yt2column: cost: shorten reused known usd=0.000300 flat at=2026-10-16T04:02:41Z",
			"yt2column: cost: review reused unknown reason=" + costReasonPricingContextUnknown + " at=2026-10-16T04:03:15Z",
			"yt2column: cost-total: run known usd=0.000000",
			"yt2column: cost-total: article unknown",
		})
	})
}

func TestRunCostLinesResumeUnknownStage(t *testing.T) {
	t.Parallel()
	// Save a run whose generation usage is unknown, so the reused generation
	// makes the article total unknown while the run's own stages stay known.
	dir := saveCostArtifacts(t, func(e *runEnv) {
		useFixedClock(e, costGenTime, costShortTime, costReviewTime)
		e.client = usageSequence(
			usageResponse(longGeneratedText(), costGenModel, llm.UnknownUsage(llm.RuleNotNonNegativeInteger, "completion_tokens")),
			usageResponse(shortGeneratedText(), costShortModel, costShortTokens),
		)
		e.useReviewClient(usageLLM(usageResponse(emptyReviewJSON, costReviewModel, costReviewTokens)))
	})

	e := newRunEnv(t)
	e.withSteps = true
	e.args = []string{"--artifacts", dir, "--after", "generation", "--out", e.outPath, runVideoURL}
	useFixedClock(e, costShortTime, costReviewTime)
	e.client = usageSequence(usageResponse(shortGeneratedText(), costShortModel, costShortTokens))
	e.useReviewClient(usageLLM(usageResponse(emptyReviewJSON, costReviewModel, costReviewTokens)))

	if code := e.run(); code != exitOK {
		t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
	}
	if got := costTotalLines(e.stderr.String()); !slices.Equal(got, []string{
		"yt2column: cost-total: run known usd=0.000500",
		"yt2column: cost-total: article unknown",
	}) {
		t.Errorf("total cost lines = %q", got)
	}
}

func TestRunCostLinesResumeUsesSavedTime(t *testing.T) {
	t.Parallel()
	dsTokens := llm.KnownUsage(llm.TokenCounts{Input: 100, Output: 10})

	t.Run("a peak save is peak on an off-peak resume", func(t *testing.T) {
		dir := saveCostArtifacts(t, func(e *runEnv) {
			useFixedClock(e, costPeakTime, costReviewTime)
			e.client = usageSequence(usageResponse(shortGeneratedText(), "deepseek-flash", dsTokens))
			e.useReviewClient(usageLLM(usageResponse(emptyReviewJSON, costReviewModel, costReviewTokens)))
		})
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--artifacts", dir, "--after", "review", "--out", e.outPath, runVideoURL}
		// The resume clock is the other window; the reused stage must ignore it.
		useFixedClock(e, costOffPeakTime)

		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		first := costStageLines(e.stderr.String())
		if len(first) != 2 || first[0] != "yt2column: cost: generation reused known usd=0.000042 peak at=2026-10-19T01:00:00Z" {
			t.Errorf("reused generation line = %q, want the saved peak basis and time", first)
		}
	})

	t.Run("an off-peak save is off-peak on a peak resume", func(t *testing.T) {
		dir := saveCostArtifacts(t, func(e *runEnv) {
			useFixedClock(e, costOffPeakTime, costReviewTime)
			e.client = usageSequence(usageResponse(shortGeneratedText(), "deepseek-flash", dsTokens))
			e.useReviewClient(usageLLM(usageResponse(emptyReviewJSON, costReviewModel, costReviewTokens)))
		})
		e := newRunEnv(t)
		e.withSteps = true
		e.args = []string{"--artifacts", dir, "--after", "review", "--out", e.outPath, runVideoURL}
		// The resume clock is the other window; the reused stage must ignore it.
		useFixedClock(e, costPeakTime)

		if code := e.run(); code != exitOK {
			t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, e.stderr.String())
		}
		first := costStageLines(e.stderr.String())
		if len(first) != 2 || first[0] != "yt2column: cost: generation reused known usd=0.000021 off-peak at=2026-10-19T04:30:00Z" {
			t.Errorf("reused generation line = %q, want the saved off-peak basis and time", first)
		}
	})
}

// TestRunOpenAIUsageRecords checks an OpenAI run end to end: each stage's four
// token categories and model reach the token lines, the cost lines are the
// hand-checked Standard 30-minute-cache amounts, the article records the cost,
// the artifact files store the four categories, the model, and the pricing
// condition, and a resume reuses those records without changing their bytes.
func TestRunOpenAIUsageRecords(t *testing.T) {
	t.Parallel()
	const (
		openAIGenModel    = "gpt-6-astra"
		openAIShortModel  = "gpt-6.1-sol"
		openAIReviewModel = "gpt-6-astra"
	)
	genUsage := openAIStandardUsage(t, llm.TokenCounts{Input: 1000, CacheRead: 2000, CacheWrite: 3000, Output: 4000})
	shortUsage := openAIStandardUsage(t, llm.TokenCounts{Input: 10, CacheRead: 20, CacheWrite: 30, Output: 40})
	reviewUsage := openAIStandardUsage(t, llm.TokenCounts{Input: 272001, Output: 1000})

	first := newRunEnv(t)
	first.withSteps = true
	dir := artifactsPath(t, first.base)
	first.args = []string{"--artifacts", dir, "--keep-cache", "--out", first.outPath, runVideoURL}
	useFixedClock(first, costGenTime, costShortTime, costReviewTime)
	first.client = usageSequence(
		usageResponse(longGeneratedText(), openAIGenModel, genUsage),
		usageResponse(shortGeneratedText(), openAIShortModel, shortUsage),
	)
	first.useReviewClient(usageLLM(usageResponse(reviewJSON("A short body.", "A shorter body."), openAIReviewModel, reviewUsage)))
	if code := first.run(); code != exitOK {
		t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, first.stderr.String())
	}

	// The token lines carry each stage's four categories and its model.
	requireTokenLines(t, first, []string{
		knownLine("generation", tokensRun, openAIGenModel, genUsage),
		knownLine("shorten", tokensRun, openAIShortModel, shortUsage),
		knownLine("review", tokensRun, openAIReviewModel, reviewUsage),
	})
	// The amounts are hand-calculated from the published Standard rates:
	// generation 1000*10 + 2000*1 + 3000*12.5 + 4000*50 = 249,500 microUSD;
	// shorten 10*2 + 20*0.10 + 30*2.50 + 40*10 = 497 microUSD; review, above
	// the 272,000-token threshold, 272001*20 + 1000*75 = 5,515,020 microUSD.
	requireCostLines(t, first, []string{
		"yt2column: cost: generation run known usd=0.249500 short-prompt at=2026-10-16T01:00:00Z",
		"yt2column: cost: shorten run known usd=0.000497 short-prompt at=2026-10-16T04:02:41Z",
		"yt2column: cost: review run known usd=5.515020 long-prompt at=2026-10-16T04:03:15Z",
		"yt2column: cost-total: run known usd=5.765017",
		"yt2column: cost-total: article known usd=5.765017",
	})

	data, err := os.ReadFile(first.outPath) //nolint:gosec // a path inside the test's temporary directory
	if err != nil {
		t.Fatalf("read --out: %v", err)
	}
	for _, want := range []string{
		"\nmodel: \"" + openAIGenModel + "\"\n",
		"\nshorten_model: \"" + openAIShortModel + "\"\n",
		"\nreview_model: \"" + openAIReviewModel + "\"\n",
		"\nestimated_cost_usd: \"5.7650\"\n",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("--out does not contain %q:\n%s", want, data)
		}
	}

	// The artifacts store the four categories, the model, and the confirmed
	// condition, so a resume can price the reused stages.
	artifactWants := map[string][]string{
		"generation": {
			`"model":"` + openAIGenModel + `"`,
			`"input":1000`, `"cache_read":2000`, `"cache_write":3000`, `"output":4000`,
			`"pricing_context":"standard-30m"`,
		},
		"shorten": {
			`"model":"` + openAIShortModel + `"`,
			`"input":10`, `"cache_read":20`, `"cache_write":30`, `"output":40`,
			`"pricing_context":"standard-30m"`,
		},
		"review": {
			`"model":"` + openAIReviewModel + `"`,
			`"input":272001`, `"output":1000`,
			`"pricing_context":"standard-30m"`,
		},
	}
	before := make(map[string][]byte, len(artifactWants))
	for stage, wants := range artifactWants {
		path := artifactFile(dir, runVideoID, stage)
		content, err := os.ReadFile(path) //nolint:gosec // a path inside the test's temporary directory
		if err != nil {
			t.Fatalf("read the %s artifact: %v", stage, err)
		}
		for _, want := range wants {
			if !strings.Contains(string(content), want) {
				t.Errorf("the %s artifact does not contain %q:\n%s", stage, want, content)
			}
		}
		before[stage] = content
	}

	// A resume reuses every stage: the records keep their categories, model,
	// and condition, the cost stays known, and no artifact's bytes change.
	second := newRunEnv(t)
	second.withSteps = true
	second.args = []string{"--artifacts", dir, "--after", "review", "--out", second.outPath, runVideoURL}
	if code := second.run(); code != exitOK {
		t.Fatalf("exit code = %d, want %d\nstderr:\n%s", code, exitOK, second.stderr.String())
	}
	requireTokenLines(t, second, []string{
		knownLine("generation", tokensReused, openAIGenModel, genUsage),
		knownLine("shorten", tokensReused, openAIShortModel, shortUsage),
		knownLine("review", tokensReused, openAIReviewModel, reviewUsage),
	})
	requireCostLines(t, second, []string{
		"yt2column: cost: generation reused known usd=0.249500 short-prompt at=2026-10-16T01:00:00Z",
		"yt2column: cost: shorten reused known usd=0.000497 short-prompt at=2026-10-16T04:02:41Z",
		"yt2column: cost: review reused known usd=5.515020 long-prompt at=2026-10-16T04:03:15Z",
		"yt2column: cost-total: run known usd=0.000000",
		"yt2column: cost-total: article known usd=5.765017",
	})
	for stage, want := range before {
		got, err := os.ReadFile(artifactFile(dir, runVideoID, stage)) //nolint:gosec // a path inside the test's temporary directory
		if err != nil {
			t.Fatalf("read the %s artifact after the resume: %v", stage, err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("the resume changed the bytes of the %s artifact", stage)
		}
	}
}
