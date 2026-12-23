//go:build test

package writer

import (
	"strings"
	"testing"
)

// TestBodyCharLimits pins the properties of the tier table the code and the
// default templates rely on. The values cannot be changed by a user, so there
// is no run-time check.
func TestBodyCharLimits(t *testing.T) {
	// The longest lead the default system template allows.
	const maxLeadChars = 400
	if len(lengthTiers) == 0 || lengthTiers[0].minTranscriptChars != 0 {
		t.Fatalf("lengthTiers must start at 0 transcript characters: %+v", lengthTiers)
	}
	for i, tier := range lengthTiers {
		if i > 0 && tier.minTranscriptChars <= lengthTiers[i-1].minTranscriptChars {
			t.Errorf("tier %d: minTranscriptChars = %d does not ascend", i+1, tier.minTranscriptChars)
		}
		if tier.targetBodyChars >= tier.maxBodyChars {
			t.Errorf("tier %d: target = %d, want less than the limit %d", i+1, tier.targetBodyChars, tier.maxBodyChars)
		}
		if tier.minBodyChars >= tier.maxBodyChars {
			t.Errorf("tier %d: minimum = %d, want less than the limit %d", i+1, tier.minBodyChars, tier.maxBodyChars)
		}
		// The default templates write the guides of three or four counts only.
		if n := len(tier.sections); n != 3 && n != 4 {
			t.Fatalf("tier %d has %d section guides, want 3 or 4", i+1, n)
		}
		if tier.maxAnswerChars <= 0 {
			t.Errorf("tier %d: maxAnswerChars = %d, want positive", i+1, tier.maxAnswerChars)
		}
		for j, guide := range tier.sections {
			if guide.minChars >= guide.maxChars {
				t.Errorf("tier %d, %d sections: guide %d to %d does not ascend", i+1, guide.count, guide.minChars, guide.maxChars)
			}
			if j > 0 && guide.count != tier.sections[j-1].count+1 {
				t.Errorf("tier %d: section counts do not rise by one at %d", i+1, guide.count)
			}
			if total := maxLeadChars + guide.count*guide.maxChars; total > tier.maxBodyChars {
				t.Errorf("tier %d, %d sections: the lead and the sections add up to %d, over the limit %d",
					i+1, guide.count, total, tier.maxBodyChars)
			}
		}
	}
}

func TestTranscriptChars(t *testing.T) {
	const base = "\u672c\u6587abc"
	const baseChars = 5
	cases := []struct {
		name string
		text string
		want int
	}{
		{"empty", "", 0},
		{"no white space", base, baseChars},
		{"spaces", " " + base + " ", baseChars},
		{"line breaks and tabs", "\u672c\n\u6587\r\n\tabc\n", baseChars},
		{"ideographic and no-break spaces", "\u672c\u3000\u6587\u00a0abc", baseChars},
		{"surrogate pair counts as one character", "\U0001F600 \U0001F600", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := transcriptChars(tc.text); got != tc.want {
				t.Errorf("transcriptChars(%q) = %d, want %d", tc.text, got, tc.want)
			}
		})
	}
}

// TestLengthTierFor checks the tier chosen at each boundary, and that only the
// number of characters that are not white space decides it.
func TestLengthTierFor(t *testing.T) {
	text := func(n int) string { return strings.Repeat("a", n) }
	// Text that looks like template syntax and like tier values.
	const lookalike = "{{.MaxBodyCharsText}} 8,000 "
	cases := []struct {
		name string
		text string
		tier int // 1-based
	}{
		{"empty", "", 1},
		{"last of tier 1", text(14000), 1},
		{"first of tier 2", text(14001), 2},
		{"last of tier 2", text(20000), 2},
		{"first of tier 3", text(20001), 3},
		{"far over the last boundary", text(500000), 3},
		{"white space does not raise tier 1", strings.Repeat("a \n\u3000", 14000), 1},
		{"white space does not raise tier 2", strings.Repeat("a \n\u3000", 20000), 2},
		{"short text that looks like syntax and values", lookalike, 1},
		{"long text that looks like syntax and values", lookalike + text(14001), 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := lengthTierFor(tc.text)
			if want := lengthTiers[tc.tier-1].minTranscriptChars; got.minTranscriptChars != want {
				t.Errorf("lengthTierFor chose the tier from %d characters, want tier %d (from %d)",
					got.minTranscriptChars, tc.tier, want)
			}
		})
	}
}

func TestBodyChars(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int
	}{
		{"empty", "", 0},
		{"at the limit", strings.Repeat("a", firstTier.maxBodyChars), firstTier.maxBodyChars},
		{"one over the limit", strings.Repeat("a", firstTier.maxBodyChars+1), firstTier.maxBodyChars + 1},
		// Counting the line feed would make the body 4,001 characters; the
		// body length rule does not count line feeds, so it is exactly at the
		// limit.
		{"line feed not counted", strings.Repeat("a", firstTier.maxBodyChars) + "\n", firstTier.maxBodyChars},
		{"many line feeds not counted", strings.Repeat("a", firstTier.maxBodyChars) + strings.Repeat("\n", 12), firstTier.maxBodyChars},
		{"markdown markers and spaces count", "## x\n** y **", 11},
		{"multi-byte characters count as one each", "\u672c\u6587", 2},
		{"surrogate pair counts as one character", "\U0001F600", 1},
		{"surrogate pair with a line feed", "\U0001F600\n\U0001F600", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := bodyChars(tc.body); got != tc.want {
				t.Errorf("bodyChars(%q) = %d, want %d", tc.body, got, tc.want)
			}
		})
	}
}

func TestLengthWarningZeroValue(t *testing.T) {
	var w LengthWarning
	if w.Present() || w.BodyChars() != 0 || w.Limit() != 0 {
		t.Errorf("zero LengthWarning = present %v, bodyChars %d, limit %d; want not present, 0, 0", w.Present(), w.BodyChars(), w.Limit())
	}
}

func TestFinalLengthWarning(t *testing.T) {
	t.Run("at the limit", func(t *testing.T) {
		if w := finalLengthWarning(strings.Repeat("a", firstTier.maxBodyChars), firstTier.maxBodyChars); w != (LengthWarning{}) {
			t.Errorf("finalLengthWarning at the limit = %+v, want the zero value", w)
		}
	})
	t.Run("one over the limit", func(t *testing.T) {
		w := finalLengthWarning(strings.Repeat("a", firstTier.maxBodyChars+1), firstTier.maxBodyChars)
		if !w.Present() || w.BodyChars() != firstTier.maxBodyChars+1 || w.Limit() != firstTier.maxBodyChars {
			t.Errorf("finalLengthWarning one over = present %v, bodyChars %d, limit %d; want present, %d, %d",
				w.Present(), w.BodyChars(), w.Limit(), firstTier.maxBodyChars+1, firstTier.maxBodyChars)
		}
	})
	t.Run("line feeds are not counted", func(t *testing.T) {
		if w := finalLengthWarning(strings.Repeat("a", firstTier.maxBodyChars)+"\n", firstTier.maxBodyChars); w.Present() {
			t.Errorf("finalLengthWarning = %+v, want none: a line feed does not count", w)
		}
	})
}
