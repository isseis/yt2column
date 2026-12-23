package writer

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// lengthTier is one row of the tier table: every length value that depends on
// how long the transcript is.
type lengthTier struct {
	minTranscriptChars int // the smallest transcript that gets this tier
	minBodyChars       int // the length the generation prompt asks for at least
	maxBodyChars       int // the length limit of the body part, counted as bodyChars
	// targetBodyChars is the length the shorten step aims for. It stays below
	// maxBodyChars so the review step's paraphrasing can lengthen the body a
	// little before the final length check.
	targetBodyChars int
	sections        []sectionGuide // one per allowed section count, ascending
	maxAnswerChars  int            // one answer of an interview article
}

// sectionGuide is the length guide of each section for one section count.
type sectionGuide struct {
	count    int
	minChars int
	maxChars int
}

// lengthTiers is the only place that holds the length values. Rows ascend by
// minTranscriptChars and the first one starts at 0, so every transcript
// belongs to exactly one row. The table in prompts/README.md repeats it.
//
// When a value changes, check these as well:
//   - the default templates can write the section guides for three or four
//     section counts only;
//   - raising the largest limit means lengthening the long articles of
//     internal/llm/devfake, which must stay over every limit;
//   - whether the output token limits have to be measured again and the
//     article quality evaluated again.
var lengthTiers = []lengthTier{
	{
		minTranscriptChars: 0,
		minBodyChars:       2500, //nolint:mnd // a value of the tier table
		maxBodyChars:       4000, //nolint:mnd // a value of the tier table
		targetBodyChars:    3600, //nolint:mnd // a value of the tier table
		sections: []sectionGuide{
			{count: 3, minChars: 700, maxChars: 1100}, //nolint:mnd // a value of the tier table
			{count: 4, minChars: 550, maxChars: 850},  //nolint:mnd // a value of the tier table
			{count: 5, minChars: 450, maxChars: 700},  //nolint:mnd // a value of the tier table
		},
		maxAnswerChars: 300, //nolint:mnd // a value of the tier table
	},
	{
		minTranscriptChars: 14001, //nolint:mnd // a value of the tier table
		minBodyChars:       3700,  //nolint:mnd // a value of the tier table
		maxBodyChars:       6000,  //nolint:mnd // a value of the tier table
		targetBodyChars:    5400,  //nolint:mnd // a value of the tier table
		sections: []sectionGuide{
			{count: 4, minChars: 900, maxChars: 1400}, //nolint:mnd // a value of the tier table
			{count: 5, minChars: 700, maxChars: 1100}, //nolint:mnd // a value of the tier table
			{count: 6, minChars: 600, maxChars: 900},  //nolint:mnd // a value of the tier table
		},
		maxAnswerChars: 500, //nolint:mnd // a value of the tier table
	},
	{
		minTranscriptChars: 20001, //nolint:mnd // a value of the tier table
		minBodyChars:       5000,  //nolint:mnd // a value of the tier table
		maxBodyChars:       8000,  //nolint:mnd // a value of the tier table
		targetBodyChars:    7200,  //nolint:mnd // a value of the tier table
		sections: []sectionGuide{
			{count: 5, minChars: 950, maxChars: 1500}, //nolint:mnd // a value of the tier table
			{count: 6, minChars: 800, maxChars: 1250}, //nolint:mnd // a value of the tier table
			{count: 7, minChars: 700, maxChars: 1050}, //nolint:mnd // a value of the tier table
			{count: 8, minChars: 600, maxChars: 950},  //nolint:mnd // a value of the tier table
		},
		maxAnswerChars: 600, //nolint:mnd // a value of the tier table
	},
}

// transcriptChars returns the number of code points of transcriptText that are
// not white space (unicode.IsSpace, which covers the White_Space property), so
// the way the text is split into lines does not change it.
func transcriptChars(transcriptText string) int {
	n := 0
	for _, r := range transcriptText {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}

// lengthTierFor returns the tier of a transcript text. It reads only the
// number of characters that are not white space, never the content.
func lengthTierFor(transcriptText string) lengthTier {
	chars := transcriptChars(transcriptText)
	tier := lengthTiers[0]
	for _, row := range lengthTiers[1:] {
		if chars >= row.minTranscriptChars {
			tier = row
		}
	}
	return tier
}

// bodyChars returns the number of characters of the body part: its code points
// without the line feeds. Markdown markers and spaces count, matching the
// check_article.py count of the 0008 evaluation. The body part has no "\r"
// because normalizeBody rewrote every line ending.
func bodyChars(body string) int {
	return utf8.RuneCountInString(body) - strings.Count(body, "\n")
}

// LengthWarning reports that an article's body is over the length limit. The
// zero value means no warning. Only finalLengthWarning creates a non-zero
// value, and a non-zero value always has a body length greater than the limit.
type LengthWarning struct {
	bodyChars int
	limit     int
}

// Present reports whether the body is over the limit.
func (w LengthWarning) Present() bool { return w.bodyChars > 0 }

// BodyChars returns the body length counted as bodyChars; 0 when the warning
// is not present.
func (w LengthWarning) BodyChars() int { return w.bodyChars }

// Limit returns the length limit; 0 when the warning is not present.
func (w LengthWarning) Limit() int { return w.limit }

// finalLengthWarning is the final length check: it counts the body part of
// the last checked text and returns a warning when it is over limit, the zero
// value otherwise. It never fails: a body over the limit is published with the
// warning. It is the only place that creates a non-zero LengthWarning.
func finalLengthWarning(body string, limit int) LengthWarning {
	chars := bodyChars(body)
	if chars <= limit {
		return LengthWarning{}
	}
	return LengthWarning{bodyChars: chars, limit: limit}
}
