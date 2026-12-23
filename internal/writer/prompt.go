package writer

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/isseis/yt2column/internal/transcript"
)

// maxPromptBytes caps each expanded prompt (system and user separately).
const maxPromptBytes = 1048576 // 1 MiB

// templateData is the material of one video: the part of the generation data
// that the review template also receives. The template checks derive the
// allowed field names from the type each template is loaded with.
type templateData struct {
	Title       string
	ChannelName string
	Description string
	Transcript  string
}

// generationTemplateData is the only value passed to a generation template:
// the material and the length values of the chosen tier. The template checks
// derive the allowed field names from this type. A field named ...Text holds a
// number already formatted with a thousands separator. The three section
// slices have the same length and order.
type generationTemplateData struct {
	templateData // Title, ChannelName, Description, Transcript

	MinBodyCharsText    string
	MaxBodyCharsText    string
	MinSections         int
	MaxSections         int
	TooManySections     int   // MaxSections + 1; templates cannot add
	SectionCounts       []int // the allowed section counts, ascending
	SectionMinCharsText []string
	SectionMaxCharsText []string
	MaxAnswerChars      int
}

// newGenerationTemplateData is the only builder of generationTemplateData.
func newGenerationTemplateData(material templateData, tier lengthTier) generationTemplateData {
	data := generationTemplateData{
		templateData:        material,
		MinBodyCharsText:    withThousands(tier.minBodyChars),
		MaxBodyCharsText:    withThousands(tier.maxBodyChars),
		MinSections:         tier.sections[0].count,
		MaxSections:         tier.sections[len(tier.sections)-1].count,
		SectionCounts:       make([]int, len(tier.sections)),
		SectionMinCharsText: make([]string, len(tier.sections)),
		SectionMaxCharsText: make([]string, len(tier.sections)),
		MaxAnswerChars:      tier.maxAnswerChars,
	}
	data.TooManySections = data.MaxSections + 1
	for i, guide := range tier.sections {
		data.SectionCounts[i] = guide.count
		data.SectionMinCharsText[i] = withThousands(guide.minChars)
		data.SectionMaxCharsText[i] = withThousands(guide.maxChars)
	}
	return data
}

// withThousands formats a non-negative number with a comma between each group
// of three digits, such as 2,500.
func withThousands(n int) string {
	const group = 3
	s := strconv.Itoa(n)
	for i := len(s) - group; i > 0; i -= group {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// shortenTemplateData is the only value passed to a shorten template. It
// carries no transcript and no other material: the shorten step must not add
// new content, so it never sees the source.
type shortenTemplateData struct {
	ArticleTitle    string // the title of the text to shorten
	ArticleBody     string // its body part, without the source block
	BodyChars       int    // the body length counted as in bodyChars
	TargetBodyChars int    // the tier's length to aim for
	MaxBodyChars    int    // the tier's length limit; a body over it is published with a warning
}

// reviewTemplateData is the only value passed to a review template. The
// material is the templateData the generation data embeds, so the review prompt
// embeds the same transcript string as the generation prompt.
type reviewTemplateData struct {
	templateData        // Title, ChannelName, Description, Transcript
	ArticleTitle string // the title of the text to review
	ArticleBody  string // its body part, without the source block
}

// validateTranscript checks t in a fixed order and returns the normalized
// video URL, which is built from the validated VideoID, never taken from
// VideoURL. Errors wrap ErrInvalidTranscript and name the failed field only;
// the values come from untrusted input and are never included.
func validateTranscript(t transcript.Transcript) (string, error) {
	sourceURL, ok := transcript.NormalizedVideoURL(t.VideoID)
	if !ok {
		return "", fmt.Errorf("%w: VideoID is not 11 characters of [A-Za-z0-9_-]", ErrInvalidTranscript)
	}
	if t.VideoURL != sourceURL {
		return "", fmt.Errorf("%w: VideoURL is not the normalized URL of VideoID", ErrInvalidTranscript)
	}
	if len(t.Segments) == 0 {
		return "", fmt.Errorf("%w: Segments is empty", ErrInvalidTranscript)
	}
	for i, seg := range t.Segments {
		if strings.TrimSpace(seg.Text) == "" {
			return "", fmt.Errorf("%w: Segments[%d].Text is empty or whitespace only", ErrInvalidTranscript, i)
		}
	}
	if err := CheckChannelName(t.ChannelName); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidTranscript, err)
	}
	fields := []struct{ name, value string }{
		{"Title", t.Title},
		{"Description", t.Description},
	}
	for _, f := range fields {
		if !utf8.ValidString(f.value) {
			return "", fmt.Errorf("%w: %s is not valid UTF-8", ErrInvalidTranscript, f.name)
		}
	}
	for i, seg := range t.Segments {
		if !utf8.ValidString(seg.Text) {
			return "", fmt.Errorf("%w: Segments[%d].Text is not valid UTF-8", ErrInvalidTranscript, i)
		}
	}
	return sourceURL, nil
}

// newTemplateData builds the template data from a validated transcript. The
// transcript text is every Segment.Text, unmodified and in order, joined by
// one "\n"; StartMs is never included.
func newTemplateData(t transcript.Transcript) templateData {
	texts := make([]string, len(t.Segments))
	for i, seg := range t.Segments {
		texts[i] = seg.Text
	}
	return templateData{
		Title:       t.Title,
		ChannelName: t.ChannelName,
		Description: t.Description,
		Transcript:  strings.Join(texts, "\n"),
	}
}

// boundedWriter holds at most limit bytes. A write that would take the total
// past limit is refused whole with ErrPromptTooLarge and nothing of it is
// kept, so expansion stops before the prompt can grow beyond the limit.
type boundedWriter struct {
	buf   bytes.Buffer
	limit int
}

func (w *boundedWriter) Write(p []byte) (int, error) {
	if len(p) > w.limit-w.buf.Len() {
		return 0, ErrPromptTooLarge
	}
	return w.buf.Write(p)
}

// expand executes the template with data into a buffer capped at maxPromptBytes. An
// execution error, an oversized prompt, and a blank prompt all wrap
// ErrInvalidTemplate. The execution error text is quoted, so control
// characters in it cannot reach a terminal unescaped.
func (c checkedTemplate[T]) expand(data T) (string, error) {
	w := &boundedWriter{limit: maxPromptBytes}
	if err := c.tmpl.Execute(w, data); err != nil {
		if errors.Is(err, ErrPromptTooLarge) {
			return "", fmt.Errorf("%w: %s prompt: %w of %d bytes; the template or the values it embeds are too large",
				ErrInvalidTemplate, c.tmpl.Name(), ErrPromptTooLarge, maxPromptBytes)
		}
		return "", fmt.Errorf("%w: %s template failed to expand: %q", ErrInvalidTemplate, c.tmpl.Name(), err.Error())
	}
	prompt := w.buf.String()
	if strings.TrimSpace(prompt) == "" {
		return "", fmt.Errorf("%w: %s prompt is empty or whitespace only", ErrInvalidTemplate, c.tmpl.Name())
	}
	return prompt, nil
}
