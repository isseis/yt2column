// Package relayinputs defines the shared types and wire formats exchanged
// between decide relay-inputs (writer) and fixprguard relay-prompt (reader).
// It depends on the standard library only.
package relayinputs

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// OutputVersion is the wire format version of decide relay-inputs output.
	OutputVersion = "v1"
	// OutputHeader is the first line of decide relay-inputs output.
	OutputHeader = "OK " + OutputVersion
	// UnknownValue is the wire token for an unmapped model's family and series.
	UnknownValue = "unknown"
	// MaxSeriesLen is the maximum length in bytes of a Series value.
	MaxSeriesLen = 32

	shortOIDLen = 12
	fullOIDLen  = 40

	asciiPrintableMin = 0x20
	asciiPrintableMax = 0x7E
)

var (
	// ErrInvalid reports a value that violates a type's grammar or invariant.
	ErrInvalid = errors.New("relayinputs: invalid value")
	// ErrMalformed reports a wire document that violates the line format or
	// required-line / uniqueness rules.
	ErrMalformed = errors.New("relayinputs: malformed document")
	// ErrUnknownVersion reports an OK header carrying a version other than OutputVersion.
	ErrUnknownVersion = errors.New("relayinputs: unknown output version")
)

// Family is a model's provider family, one of five fixed values.
type Family string

// Canonical Family values accepted by ParseFamily.
const (
	FamilyAnthropic Family = "Anthropic"
	FamilyGemini    Family = "Gemini"
	FamilyDeepSeek  Family = "DeepSeek"
	FamilyOpenAI    Family = "OpenAI"
	FamilyOther     Family = "Other"
)

// Families returns the five canonical Family values in order.
func Families() []Family {
	return []Family{
		FamilyAnthropic,
		FamilyGemini,
		FamilyDeepSeek,
		FamilyOpenAI,
		FamilyOther,
	}
}

// ParseFamily accepts only the five canonical Family values, byte for byte.
func ParseFamily(s string) (Family, error) {
	switch Family(s) {
	case FamilyAnthropic, FamilyGemini, FamilyDeepSeek, FamilyOpenAI, FamilyOther:
		return Family(s), nil
	default:
		return "", fmt.Errorf("%w: family", ErrInvalid)
	}
}

// Series is a model series name: 1-32 ASCII letters, digits, or '-', and never
// the wire sentinel UnknownValue ("unknown"). Only ParseSeries constructs a
// usable Series.
type Series struct {
	value string
}

// ParseSeries validates s as 1-32 bytes of [A-Za-z0-9-] excluding "unknown".
func ParseSeries(s string) (Series, error) {
	if len(s) == 0 || len(s) > MaxSeriesLen || s == UnknownValue {
		return Series{}, fmt.Errorf("%w: series", ErrInvalid)
	}
	for i := range len(s) {
		c := s[i]
		if !isASCIIAlnum(c) && c != '-' {
			return Series{}, fmt.Errorf("%w: series", ErrInvalid)
		}
	}
	return Series{value: s}, nil
}

// String returns the series name, or "" for the zero value.
func (s Series) String() string { return s.value }

// IsZero reports whether s is the zero (unset) Series.
func (s Series) IsZero() bool { return s.value == "" }

// PRKind is one classification of a PR's changed paths. The zero value is invalid.
type PRKind int

// PRKind values produced from a PR's changed paths.
const (
	PRKindInvalid PRKind = iota
	PRKindCode
	PRKindDocs
	PRKindInstructions
)

// ParsePRKind accepts "code", "docs", or "instructions", byte for byte.
func ParsePRKind(s string) (PRKind, error) {
	switch s {
	case "code":
		return PRKindCode, nil
	case "docs":
		return PRKindDocs, nil
	case "instructions":
		return PRKindInstructions, nil
	default:
		return PRKindInvalid, fmt.Errorf("%w: kind", ErrInvalid)
	}
}

// String returns the wire name of k, or "" when k is invalid.
func (k PRKind) String() string {
	switch k {
	case PRKindCode:
		return "code"
	case PRKindDocs:
		return "docs"
	case PRKindInstructions:
		return "instructions"
	default:
		return ""
	}
}

// Valid reports whether k is one of the three defined PRKind values.
func (k PRKind) Valid() bool {
	return k.String() != ""
}

// CommitRange is a full 40-hex commit range <Base>..<Head>.
type CommitRange struct {
	Base string
	Head string
}

// ShortRange is a 12-hex commit range <Start>..<End>.
type ShortRange struct {
	Start string
	End   string
}

// ModelRecord is one author or cross-check run model record.
// When Known is false, Family and Series must be zero and format as "unknown unknown".
type ModelRecord struct {
	Model  string
	Known  bool
	Family Family
	Series Series
	Range  ShortRange
}

// CrossCheckNotRun is one cross-check not-run record.
type CrossCheckNotRun struct {
	Reason string
	Range  ShortRange
}

// ScopeIn is one cross-check scope-in entry belonging to a run record.
type ScopeIn struct {
	Range    ShortRange
	Location string
}

// Inputs is the parsed output of decide relay-inputs.
type Inputs struct {
	Range            CommitRange
	Kinds            []PRKind
	Authors          []ModelRecord
	MissingAuthors   []string
	CrossCheckRuns   []ModelRecord
	CrossCheckNotRun []CrossCheckNotRun
	ScopeIns         []ScopeIn
	MustSee          []string
	Changed          []string
	Nearby           []string
	NearbyTruncated  int
}

// UnknownModelAnswer supplies the family and series for one model ID that
// decide relay-inputs reported as unknown.
type UnknownModelAnswer struct {
	Model  string
	Family Family
	Series Series
}

// MissingAuthorAnswer supplies the model, family, and series for one commit
// that decide relay-inputs reported as author missing.
type MissingAuthorAnswer struct {
	Commit string
	Model  string
	Family Family
	Series Series
}

// Answers is the parsed user-answers file written during the prompt phase.
type Answers struct {
	UnknownModels  []UnknownModelAnswer
	MissingAuthors []MissingAuthorAnswer
	ReviewerFamily Family
	ReviewerSeries Series
}

// EscapeValue keeps text on one line: a backslash is \\, a byte that is not
// UTF-8 or an ASCII control character is \xHH, and any other control or format
// character or a line or paragraph separator is \u+HHHH.
func EscapeValue(text []byte) string {
	var b bytes.Buffer
	for len(text) > 0 {
		r, size := utf8.DecodeRune(text)
		switch {
		case r == utf8.RuneError && size <= 1, r < utf8.RuneSelf && (r < 0x20 || r == 0x7f):
			fmt.Fprintf(&b, `\x%02x`, text[0])
		case r == '\\':
			b.WriteString(`\\`)
		case unicode.IsControl(r), unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp):
			fmt.Fprintf(&b, `\u+%04X`, r)
		default:
			b.Write(text[:size])
		}
		text = text[size:]
	}
	return b.String()
}

// FormatInputs serializes in into the decide relay-inputs v1 wire format.
// Every field is validated without silent repair; invalid inputs fail with ErrInvalid.
func FormatInputs(in Inputs) ([]byte, error) {
	if !isLowerHex(in.Range.Base, fullOIDLen) || !isLowerHex(in.Range.Head, fullOIDLen) {
		return nil, fmt.Errorf("%w: range", ErrInvalid)
	}
	var b strings.Builder
	b.WriteString(OutputHeader)
	b.WriteByte('\n')
	fmt.Fprintf(&b, "range %s..%s\n", in.Range.Base, in.Range.Head)

	if err := writeKinds(&b, in.Kinds); err != nil {
		return nil, err
	}
	if err := writeModelRecords(&b, "author record", in.Authors); err != nil {
		return nil, err
	}
	if err := writeUniqueCommits(&b, "author missing", in.MissingAuthors); err != nil {
		return nil, err
	}
	if err := writeModelRecords(&b, "cross-check run", in.CrossCheckRuns); err != nil {
		return nil, err
	}
	if err := writeCrossCheckNotRuns(&b, in.CrossCheckNotRun); err != nil {
		return nil, err
	}
	if err := writeScopeIns(&b, in.ScopeIns); err != nil {
		return nil, err
	}
	if err := writeUniqueCommits(&b, "must-see", in.MustSee); err != nil {
		return nil, err
	}
	if err := writeUniqueLines(&b, "changed", in.Changed); err != nil {
		return nil, err
	}
	if err := writeUniqueLines(&b, "nearby", in.Nearby); err != nil {
		return nil, err
	}
	if in.NearbyTruncated < 0 {
		return nil, fmt.Errorf("%w: nearby-truncated negative", ErrInvalid)
	}
	if in.NearbyTruncated > 0 {
		fmt.Fprintf(&b, "nearby-truncated %d\n", in.NearbyTruncated)
	}
	return []byte(b.String()), nil
}

func writeKinds(b *strings.Builder, kinds []PRKind) error {
	if len(kinds) == 0 {
		return fmt.Errorf("%w: kinds empty", ErrInvalid)
	}
	seen := map[PRKind]struct{}{}
	for _, k := range kinds {
		if !k.Valid() {
			return fmt.Errorf("%w: kind", ErrInvalid)
		}
		if _, dup := seen[k]; dup {
			return fmt.Errorf("%w: duplicate kind", ErrInvalid)
		}
		seen[k] = struct{}{}
		fmt.Fprintf(b, "kind %s\n", k.String())
	}
	return nil
}

func writeModelRecords(b *strings.Builder, prefix string, recs []ModelRecord) error {
	for _, rec := range recs {
		if err := writeModelRecord(b, prefix, rec); err != nil {
			return err
		}
	}
	return nil
}

func writeCrossCheckNotRuns(b *strings.Builder, recs []CrossCheckNotRun) error {
	for _, nr := range recs {
		if !isTokenASCII(nr.Reason) {
			return fmt.Errorf("%w: cross-check not-run reason", ErrInvalid)
		}
		if !validShortRange(nr.Range) {
			return fmt.Errorf("%w: cross-check not-run range", ErrInvalid)
		}
		fmt.Fprintf(b, "cross-check not-run %s %s..%s\n", nr.Reason, nr.Range.Start, nr.Range.End)
	}
	return nil
}

func writeScopeIns(b *strings.Builder, recs []ScopeIn) error {
	for _, sc := range recs {
		if !validShortRange(sc.Range) {
			return fmt.Errorf("%w: scope-in range", ErrInvalid)
		}
		if sc.Location == "" || !isSafeSingleLine(sc.Location) {
			return fmt.Errorf("%w: scope-in location", ErrInvalid)
		}
		fmt.Fprintf(b, "scope-in %s..%s %s\n", sc.Range.Start, sc.Range.End, sc.Location)
	}
	return nil
}

type inputsParser struct {
	out         Inputs
	hasRange    bool
	hasTrunc    bool
	seenKind    map[PRKind]struct{}
	seenMissing map[string]struct{}
	seenMustSee map[string]struct{}
	seenChanged map[string]struct{}
	seenNearby  map[string]struct{}
}

func newInputsParser() *inputsParser {
	return &inputsParser{
		seenKind:    map[PRKind]struct{}{},
		seenMissing: map[string]struct{}{},
		seenMustSee: map[string]struct{}{},
		seenChanged: map[string]struct{}{},
		seenNearby:  map[string]struct{}{},
	}
}

// ParseInputs parses the decide relay-inputs wire format strictly.
// An OK header naming another version returns ErrUnknownVersion; any other
// structural, encoding, missing-line, or duplicate-line violation returns ErrMalformed.
func ParseInputs(data []byte) (Inputs, error) {
	lines, err := splitStrictLines(data)
	if err != nil {
		return Inputs{}, err
	}
	if len(lines) == 0 {
		return Inputs{}, fmt.Errorf("%w: empty output", ErrMalformed)
	}
	if err := parseInputsHeader(lines[0]); err != nil {
		return Inputs{}, err
	}

	p := newInputsParser()
	for _, line := range lines[1:] {
		if err := p.parseLine(line); err != nil {
			return Inputs{}, err
		}
	}
	if !p.hasRange {
		return Inputs{}, fmt.Errorf("%w: missing range", ErrMalformed)
	}
	if len(p.out.Kinds) == 0 {
		return Inputs{}, fmt.Errorf("%w: missing kind", ErrMalformed)
	}
	return p.out, nil
}

func (p *inputsParser) parseLine(line string) error {
	switch {
	case strings.HasPrefix(line, "range "):
		return p.parseRangeLine(strings.TrimPrefix(line, "range "))
	case strings.HasPrefix(line, "kind "):
		return p.parseKindLine(strings.TrimPrefix(line, "kind "))
	case strings.HasPrefix(line, "author record "):
		rec, err := parseModelRecord(strings.TrimPrefix(line, "author record "))
		if err != nil {
			return err
		}
		p.out.Authors = append(p.out.Authors, rec)
		return nil
	case strings.HasPrefix(line, "author missing "):
		return addUniqueCommit(strings.TrimPrefix(line, "author missing "), p.seenMissing, &p.out.MissingAuthors)
	case strings.HasPrefix(line, "cross-check run "):
		rec, err := parseModelRecord(strings.TrimPrefix(line, "cross-check run "))
		if err != nil {
			return err
		}
		p.out.CrossCheckRuns = append(p.out.CrossCheckRuns, rec)
		return nil
	case strings.HasPrefix(line, "cross-check not-run "):
		nr, err := parseCrossCheckNotRun(strings.TrimPrefix(line, "cross-check not-run "))
		if err != nil {
			return err
		}
		p.out.CrossCheckNotRun = append(p.out.CrossCheckNotRun, nr)
		return nil
	case strings.HasPrefix(line, "scope-in "):
		sc, err := parseScopeIn(strings.TrimPrefix(line, "scope-in "))
		if err != nil {
			return err
		}
		p.out.ScopeIns = append(p.out.ScopeIns, sc)
		return nil
	case strings.HasPrefix(line, "must-see "):
		return addUniqueCommit(strings.TrimPrefix(line, "must-see "), p.seenMustSee, &p.out.MustSee)
	case strings.HasPrefix(line, "changed "):
		return addUniqueLine(strings.TrimPrefix(line, "changed "), p.seenChanged, &p.out.Changed)
	case strings.HasPrefix(line, "nearby "):
		return addUniqueLine(strings.TrimPrefix(line, "nearby "), p.seenNearby, &p.out.Nearby)
	case strings.HasPrefix(line, "nearby-truncated "):
		return p.parseTruncatedLine(strings.TrimPrefix(line, "nearby-truncated "))
	default:
		return fmt.Errorf("%w: unknown line", ErrMalformed)
	}
}

func (p *inputsParser) parseRangeLine(rest string) error {
	if p.hasRange {
		return fmt.Errorf("%w: duplicate range", ErrMalformed)
	}
	r, err := parseFullRange(rest)
	if err != nil {
		return err
	}
	p.out.Range = r
	p.hasRange = true
	return nil
}

func (p *inputsParser) parseKindLine(rest string) error {
	k, err := ParsePRKind(rest)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	if _, dup := p.seenKind[k]; dup {
		return fmt.Errorf("%w: duplicate kind", ErrMalformed)
	}
	p.seenKind[k] = struct{}{}
	p.out.Kinds = append(p.out.Kinds, k)
	return nil
}

func (p *inputsParser) parseTruncatedLine(rest string) error {
	if p.hasTrunc {
		return fmt.Errorf("%w: duplicate nearby-truncated", ErrMalformed)
	}
	n, err := parsePositiveInt(rest)
	if err != nil {
		return err
	}
	p.out.NearbyTruncated = n
	p.hasTrunc = true
	return nil
}

// FormatAnswers serializes a into the answers-file wire format. Model values
// are placed at the end of their lines and run to end-of-line so names with
// spaces round-trip without ambiguity.
func FormatAnswers(a Answers) ([]byte, error) {
	if _, err := ParseFamily(string(a.ReviewerFamily)); err != nil {
		return nil, fmt.Errorf("%w: reviewer family", ErrInvalid)
	}
	if !a.ReviewerSeries.IsZero() {
		if _, err := ParseSeries(a.ReviewerSeries.String()); err != nil {
			return nil, fmt.Errorf("%w: reviewer series", ErrInvalid)
		}
	}

	var b strings.Builder
	seenUnknown := map[string]struct{}{}
	for _, u := range a.UnknownModels {
		if !isTrimmedPrintableASCII(u.Model) {
			return nil, fmt.Errorf("%w: unknown model", ErrInvalid)
		}
		if _, err := ParseFamily(string(u.Family)); err != nil {
			return nil, fmt.Errorf("%w: unknown model family", ErrInvalid)
		}
		if _, err := ParseSeries(u.Series.String()); err != nil {
			return nil, fmt.Errorf("%w: unknown model series", ErrInvalid)
		}
		if _, dup := seenUnknown[u.Model]; dup {
			return nil, fmt.Errorf("%w: duplicate unknown model", ErrInvalid)
		}
		seenUnknown[u.Model] = struct{}{}
		fmt.Fprintf(&b, "unknown %s %s %s\n", u.Family, u.Series.String(), u.Model)
	}

	seenAuthor := map[string]struct{}{}
	for _, m := range a.MissingAuthors {
		if !isLowerHex(m.Commit, fullOIDLen) {
			return nil, fmt.Errorf("%w: missing author commit", ErrInvalid)
		}
		if !isTrimmedPrintableASCII(m.Model) {
			return nil, fmt.Errorf("%w: missing author model", ErrInvalid)
		}
		if _, err := ParseFamily(string(m.Family)); err != nil {
			return nil, fmt.Errorf("%w: missing author family", ErrInvalid)
		}
		if _, err := ParseSeries(m.Series.String()); err != nil {
			return nil, fmt.Errorf("%w: missing author series", ErrInvalid)
		}
		if _, dup := seenAuthor[m.Commit]; dup {
			return nil, fmt.Errorf("%w: duplicate missing author commit", ErrInvalid)
		}
		seenAuthor[m.Commit] = struct{}{}
		fmt.Fprintf(&b, "author %s %s %s %s\n", m.Commit, m.Family, m.Series.String(), m.Model)
	}

	fmt.Fprintf(&b, "reviewer-family %s\n", a.ReviewerFamily)
	if !a.ReviewerSeries.IsZero() {
		fmt.Fprintf(&b, "reviewer-series %s\n", a.ReviewerSeries.String())
	}
	return []byte(b.String()), nil
}

// ParseAnswers parses the user-answers file strictly. Model values occupy the
// tail of "unknown" and "author" lines through end-of-line.
func ParseAnswers(data []byte) (Answers, error) {
	lines, err := splitStrictLines(data)
	if err != nil {
		return Answers{}, err
	}
	if len(lines) == 0 {
		return Answers{}, fmt.Errorf("%w: empty answers", ErrMalformed)
	}

	var (
		out               Answers
		hasReviewerFamily bool
		hasReviewerSeries bool
		seenUnknown       = map[string]struct{}{}
		seenAuthor        = map[string]struct{}{}
	)

	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "unknown "):
			u, err := parseUnknownAnswer(strings.TrimPrefix(line, "unknown "))
			if err != nil {
				return Answers{}, err
			}
			if _, dup := seenUnknown[u.Model]; dup {
				return Answers{}, fmt.Errorf("%w: duplicate unknown model", ErrMalformed)
			}
			seenUnknown[u.Model] = struct{}{}
			out.UnknownModels = append(out.UnknownModels, u)
		case strings.HasPrefix(line, "author "):
			m, err := parseAuthorAnswer(strings.TrimPrefix(line, "author "))
			if err != nil {
				return Answers{}, err
			}
			if _, dup := seenAuthor[m.Commit]; dup {
				return Answers{}, fmt.Errorf("%w: duplicate missing author commit", ErrMalformed)
			}
			seenAuthor[m.Commit] = struct{}{}
			out.MissingAuthors = append(out.MissingAuthors, m)
		case strings.HasPrefix(line, "reviewer-family "):
			if hasReviewerFamily {
				return Answers{}, fmt.Errorf("%w: duplicate reviewer-family", ErrMalformed)
			}
			fam, err := ParseFamily(strings.TrimPrefix(line, "reviewer-family "))
			if err != nil {
				return Answers{}, fmt.Errorf("%w: %w", ErrMalformed, err)
			}
			out.ReviewerFamily = fam
			hasReviewerFamily = true
		case strings.HasPrefix(line, "reviewer-series "):
			if hasReviewerSeries {
				return Answers{}, fmt.Errorf("%w: duplicate reviewer-series", ErrMalformed)
			}
			ser, err := ParseSeries(strings.TrimPrefix(line, "reviewer-series "))
			if err != nil {
				return Answers{}, fmt.Errorf("%w: %w", ErrMalformed, err)
			}
			out.ReviewerSeries = ser
			hasReviewerSeries = true
		default:
			return Answers{}, fmt.Errorf("%w: unknown answer line", ErrMalformed)
		}
	}

	if !hasReviewerFamily {
		return Answers{}, fmt.Errorf("%w: missing reviewer-family", ErrMalformed)
	}
	return out, nil
}

func parseInputsHeader(line string) error {
	if line == OutputHeader {
		return nil
	}
	ver, ok := strings.CutPrefix(line, "OK ")
	if !ok || !isTokenASCII(ver) {
		return fmt.Errorf("%w: invalid header", ErrMalformed)
	}
	return fmt.Errorf("%w: %s", ErrUnknownVersion, ver)
}

func writeModelRecord(b *strings.Builder, prefix string, rec ModelRecord) error {
	if rec.Model == "" || strings.ContainsAny(rec.Model, " \t") || !isSafeSingleLine(rec.Model) {
		return fmt.Errorf("%w: %s model", ErrInvalid, prefix)
	}
	if !validShortRange(rec.Range) {
		return fmt.Errorf("%w: %s range", ErrInvalid, prefix)
	}
	famStr := UnknownValue
	serStr := UnknownValue
	if rec.Known {
		if _, err := ParseFamily(string(rec.Family)); err != nil {
			return fmt.Errorf("%w: %s family", ErrInvalid, prefix)
		}
		if _, err := ParseSeries(rec.Series.String()); err != nil {
			return fmt.Errorf("%w: %s series", ErrInvalid, prefix)
		}
		famStr = string(rec.Family)
		serStr = rec.Series.String()
	} else if rec.Family != "" || !rec.Series.IsZero() {
		return fmt.Errorf("%w: %s unknown record carries family or series", ErrInvalid, prefix)
	}
	fmt.Fprintf(b, "%s %s %s %s %s..%s\n", prefix, rec.Model, famStr, serStr, rec.Range.Start, rec.Range.End)
	return nil
}

func parseModelRecord(rest string) (ModelRecord, error) {
	model, tail, ok := strings.Cut(rest, " ")
	if !ok || model == "" || !isSafeSingleLine(model) {
		return ModelRecord{}, fmt.Errorf("%w: model record model", ErrMalformed)
	}
	famTok, tail, ok := strings.Cut(tail, " ")
	if !ok {
		return ModelRecord{}, fmt.Errorf("%w: model record family", ErrMalformed)
	}
	serTok, rangeTok, ok := strings.Cut(tail, " ")
	if !ok {
		return ModelRecord{}, fmt.Errorf("%w: model record series", ErrMalformed)
	}
	sr, err := parseShortRange(rangeTok)
	if err != nil {
		return ModelRecord{}, err
	}
	if famTok == UnknownValue || serTok == UnknownValue {
		if famTok != UnknownValue || serTok != UnknownValue {
			return ModelRecord{}, fmt.Errorf("%w: partial unknown family/series", ErrMalformed)
		}
		return ModelRecord{Model: model, Known: false, Range: sr}, nil
	}
	fam, err := ParseFamily(famTok)
	if err != nil {
		return ModelRecord{}, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	ser, err := ParseSeries(serTok)
	if err != nil {
		return ModelRecord{}, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	return ModelRecord{Model: model, Known: true, Family: fam, Series: ser, Range: sr}, nil
}

func parseCrossCheckNotRun(rest string) (CrossCheckNotRun, error) {
	reason, rangeTok, ok := strings.Cut(rest, " ")
	if !ok || !isTokenASCII(reason) {
		return CrossCheckNotRun{}, fmt.Errorf("%w: cross-check not-run", ErrMalformed)
	}
	sr, err := parseShortRange(rangeTok)
	if err != nil {
		return CrossCheckNotRun{}, err
	}
	return CrossCheckNotRun{Reason: reason, Range: sr}, nil
}

func parseScopeIn(rest string) (ScopeIn, error) {
	rangeTok, loc, ok := strings.Cut(rest, " ")
	if !ok || loc == "" || !isSafeSingleLine(loc) {
		return ScopeIn{}, fmt.Errorf("%w: scope-in", ErrMalformed)
	}
	sr, err := parseShortRange(rangeTok)
	if err != nil {
		return ScopeIn{}, err
	}
	return ScopeIn{Range: sr, Location: loc}, nil
}

func parseUnknownAnswer(rest string) (UnknownModelAnswer, error) {
	famTok, tail, ok := strings.Cut(rest, " ")
	if !ok {
		return UnknownModelAnswer{}, fmt.Errorf("%w: unknown answer", ErrMalformed)
	}
	serTok, model, ok := strings.Cut(tail, " ")
	if !ok {
		return UnknownModelAnswer{}, fmt.Errorf("%w: unknown answer", ErrMalformed)
	}
	fam, err := ParseFamily(famTok)
	if err != nil {
		return UnknownModelAnswer{}, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	ser, err := ParseSeries(serTok)
	if err != nil {
		return UnknownModelAnswer{}, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	if !isTrimmedPrintableASCII(model) {
		return UnknownModelAnswer{}, fmt.Errorf("%w: unknown answer model", ErrMalformed)
	}
	return UnknownModelAnswer{Model: model, Family: fam, Series: ser}, nil
}

func parseAuthorAnswer(rest string) (MissingAuthorAnswer, error) {
	commit, tail, ok := strings.Cut(rest, " ")
	if !ok || !isLowerHex(commit, fullOIDLen) {
		return MissingAuthorAnswer{}, fmt.Errorf("%w: author answer commit", ErrMalformed)
	}
	famTok, tail, ok := strings.Cut(tail, " ")
	if !ok {
		return MissingAuthorAnswer{}, fmt.Errorf("%w: author answer", ErrMalformed)
	}
	serTok, model, ok := strings.Cut(tail, " ")
	if !ok {
		return MissingAuthorAnswer{}, fmt.Errorf("%w: author answer", ErrMalformed)
	}
	fam, err := ParseFamily(famTok)
	if err != nil {
		return MissingAuthorAnswer{}, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	ser, err := ParseSeries(serTok)
	if err != nil {
		return MissingAuthorAnswer{}, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	if !isTrimmedPrintableASCII(model) {
		return MissingAuthorAnswer{}, fmt.Errorf("%w: author answer model", ErrMalformed)
	}
	return MissingAuthorAnswer{Commit: commit, Model: model, Family: fam, Series: ser}, nil
}

func writeUniqueCommits(b *strings.Builder, prefix string, commits []string) error {
	seen := map[string]struct{}{}
	for _, c := range commits {
		if !isLowerHex(c, fullOIDLen) {
			return fmt.Errorf("%w: %s commit", ErrInvalid, prefix)
		}
		if _, dup := seen[c]; dup {
			return fmt.Errorf("%w: duplicate %s commit", ErrInvalid, prefix)
		}
		seen[c] = struct{}{}
		fmt.Fprintf(b, "%s %s\n", prefix, c)
	}
	return nil
}

func writeUniqueLines(b *strings.Builder, prefix string, values []string) error {
	seen := map[string]struct{}{}
	for _, v := range values {
		if v == "" || !isSafeSingleLine(v) {
			return fmt.Errorf("%w: %s value", ErrInvalid, prefix)
		}
		if _, dup := seen[v]; dup {
			return fmt.Errorf("%w: duplicate %s value", ErrInvalid, prefix)
		}
		seen[v] = struct{}{}
		fmt.Fprintf(b, "%s %s\n", prefix, v)
	}
	return nil
}

func addUniqueCommit(oid string, seen map[string]struct{}, dst *[]string) error {
	if !isLowerHex(oid, fullOIDLen) {
		return fmt.Errorf("%w: commit OID", ErrMalformed)
	}
	if _, dup := seen[oid]; dup {
		return fmt.Errorf("%w: duplicate commit OID", ErrMalformed)
	}
	seen[oid] = struct{}{}
	*dst = append(*dst, oid)
	return nil
}

func addUniqueLine(val string, seen map[string]struct{}, dst *[]string) error {
	if val == "" || !isSafeSingleLine(val) {
		return fmt.Errorf("%w: line value", ErrMalformed)
	}
	if _, dup := seen[val]; dup {
		return fmt.Errorf("%w: duplicate line value", ErrMalformed)
	}
	seen[val] = struct{}{}
	*dst = append(*dst, val)
	return nil
}

// splitStrictLines requires valid UTF-8 with no NUL, CR, or empty lines.
func splitStrictLines(data []byte) ([]string, error) {
	if len(data) == 0 {
		return nil, nil
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("%w: invalid UTF-8", ErrMalformed)
	}
	if bytes.IndexByte(data, 0) >= 0 || bytes.IndexByte(data, '\r') >= 0 {
		return nil, fmt.Errorf("%w: forbidden byte", ErrMalformed)
	}
	s := string(data)
	s = strings.TrimSuffix(s, "\n")
	lines := strings.Split(s, "\n")
	if slices.Contains(lines, "") {
		return nil, fmt.Errorf("%w: blank line", ErrMalformed)
	}
	return lines, nil
}

func parseFullRange(s string) (CommitRange, error) {
	base, head, ok := strings.Cut(s, "..")
	if !ok || !isLowerHex(base, fullOIDLen) || !isLowerHex(head, fullOIDLen) {
		return CommitRange{}, fmt.Errorf("%w: commit range", ErrMalformed)
	}
	return CommitRange{Base: base, Head: head}, nil
}

func parseShortRange(s string) (ShortRange, error) {
	start, end, ok := strings.Cut(s, "..")
	if !ok || !isLowerHex(start, shortOIDLen) || !isLowerHex(end, shortOIDLen) {
		return ShortRange{}, fmt.Errorf("%w: short range", ErrMalformed)
	}
	return ShortRange{Start: start, End: end}, nil
}

func validShortRange(r ShortRange) bool {
	return isLowerHex(r.Start, shortOIDLen) && isLowerHex(r.End, shortOIDLen)
}

func parsePositiveInt(s string) (int, error) {
	if len(s) == 0 || s[0] < '1' || s[0] > '9' {
		return 0, fmt.Errorf("%w: positive integer", ErrMalformed)
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("%w: positive integer", ErrMalformed)
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%w: positive integer", ErrMalformed)
	}
	return n, nil
}

func isLowerHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func isASCIIAlnum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func isTokenASCII(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if c <= asciiPrintableMin || c > asciiPrintableMax {
			return false
		}
	}
	return true
}

func isTrimmedPrintableASCII(s string) bool {
	if len(s) == 0 || s[0] == ' ' || s[len(s)-1] == ' ' {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if c < asciiPrintableMin || c > asciiPrintableMax {
			return false
		}
	}
	return true
}

func isSafeSingleLine(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f || unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return false
		}
	}
	return true
}
