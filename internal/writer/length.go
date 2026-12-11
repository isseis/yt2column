package writer

import (
	"strings"
	"unicode/utf8"
)

// maxBodyChars is the length limit of the body part, counted as bodyChars.
const maxBodyChars = 4000

// targetBodyChars is the length the shorten step aims for. It stays below
// maxBodyChars so the review step's paraphrasing can lengthen the body a
// little before the final length check.
const targetBodyChars = 3600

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
// the last checked text and returns a warning when it is over maxBodyChars,
// the zero value otherwise. It never fails: a body over the limit is
// published with the warning. It is the only place that creates a non-zero
// LengthWarning.
func finalLengthWarning(body string) LengthWarning {
	chars := bodyChars(body)
	if chars <= maxBodyChars {
		return LengthWarning{}
	}
	return LengthWarning{bodyChars: chars, limit: maxBodyChars}
}
