//go:build test

package relayinputs

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	testBase40 = "0123456789abcdef0123456789abcdef01234567"
	testHead40 = "fedcba9876543210fedcba9876543210fedcba98"
	testMid40  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	testStart  = "0123456789ab"
	testEnd    = "fedcba987654"
)

func mustSeries(t *testing.T, s string) Series {
	t.Helper()
	got, err := ParseSeries(s)
	if err != nil {
		t.Fatalf("ParseSeries(%q) = %v", s, err)
	}
	return got
}

func TestParseFamily(t *testing.T) {
	t.Parallel()

	wantFamilies := []Family{FamilyAnthropic, FamilyGemini, FamilyDeepSeek, FamilyOpenAI, FamilyOther}
	if !slices.Equal(Families(), wantFamilies) {
		t.Fatalf("Families() = %v, want %v", Families(), wantFamilies)
	}
	for _, want := range wantFamilies {
		got, err := ParseFamily(string(want))
		if err != nil || got != want {
			t.Errorf("ParseFamily(%q) = %q, %v; want %q, nil", want, got, err, want)
		}
	}

	invalid := []string{"", "anthropic", "ANTHROPIC", "Anthropic ", " Anthropic", "unknown", "Claude", "Google"}
	for _, s := range invalid {
		if _, err := ParseFamily(s); !errors.Is(err, ErrInvalid) {
			t.Errorf("ParseFamily(%q) error = %v, want ErrInvalid", s, err)
		}
	}
}

func TestParseSeries(t *testing.T) {
	t.Parallel()

	valid := []string{"Opus", "Fable", "Neon", "V4-1", "a", strings.Repeat("a", MaxSeriesLen), "0-9-AZ-az"}
	for _, s := range valid {
		got, err := ParseSeries(s)
		if err != nil || got.String() != s || got.IsZero() {
			t.Errorf("ParseSeries(%q) = %q (zero=%v), %v; want %q, nil", s, got.String(), got.IsZero(), err, s)
		}
	}
	if !(Series{}).IsZero() || (Series{}).String() != "" {
		t.Errorf("zero Series should report IsZero()=true and String()=%q", "")
	}

	invalid := []string{
		"",
		strings.Repeat("a", MaxSeriesLen+1),
		UnknownValue,
		"Opus 4",
		"Opus_4",
		"Opus.4",
		"Opus/4",
		"Opus\n",
		"\u9ad8",
	}
	for _, s := range invalid {
		if _, err := ParseSeries(s); !errors.Is(err, ErrInvalid) {
			t.Errorf("ParseSeries(%q) error = %v, want ErrInvalid", s, err)
		}
	}
}

func TestParsePRKind(t *testing.T) {
	t.Parallel()

	cases := []struct {
		text string
		want PRKind
	}{
		{"code", PRKindCode},
		{"docs", PRKindDocs},
		{"instructions", PRKindInstructions},
	}
	for _, tc := range cases {
		got, err := ParsePRKind(tc.text)
		if err != nil || got != tc.want || got.String() != tc.text || !got.Valid() {
			t.Errorf("ParsePRKind(%q) = %v (%q, valid=%v), %v", tc.text, got, got.String(), got.Valid(), err)
		}
	}
	if PRKindInvalid.Valid() || PRKindInvalid.String() != "" {
		t.Errorf("PRKindInvalid should be invalid with empty string")
	}
	for _, bad := range []string{"", "Code", "doc", "code ", "other"} {
		if _, err := ParsePRKind(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("ParsePRKind(%q) error = %v, want ErrInvalid", bad, err)
		}
	}
}

func TestEscapeValue(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"plain", []byte("internal/decide/relay_inputs.go"), "internal/decide/relay_inputs.go"},
		{"backslash", []byte(`a\b`), `a\\b`},
		{"ascii control", []byte("a\nb\tc\x00\x7f"), `a\x0ab\x09c\x00\x7f`},
		{"c1 control", []byte("a\u0085b"), `a\u+0085b`},
		{"invalid utf8", []byte{0xff, 'x'}, `\xffx`},
		{"bidi format and line sep", []byte("a\u202eb\u2028c\u2029d"), `a\u+202Eb\u+2028c\u+2029d`},
		{"valid utf8 kept", []byte("\u9ad8/file.md"), "\u9ad8/file.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := EscapeValue(tc.in); got != tc.want {
				t.Errorf("EscapeValue(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestInputsRoundTrip(t *testing.T) {
	t.Parallel()

	want := Inputs{
		Range: CommitRange{Base: testBase40, Head: testHead40},
		Kinds: []PRKind{PRKindCode, PRKindDocs, PRKindInstructions},
		Authors: []ModelRecord{
			{
				Model:  "claude-opus-4-6",
				Known:  true,
				Family: FamilyAnthropic,
				Series: mustSeries(t, "Opus"),
				Range:  ShortRange{Start: testStart, End: testEnd},
			},
			{
				Model: "mystery-model-1",
				Known: false,
				Range: ShortRange{Start: testStart, End: testEnd},
			},
		},
		MissingAuthors: []string{testMid40},
		CrossCheckRuns: []ModelRecord{
			{
				Model:  "claude-fable-1",
				Known:  true,
				Family: FamilyAnthropic,
				Series: mustSeries(t, "Fable"),
				Range:  ShortRange{Start: testStart, End: testEnd},
			},
		},
		CrossCheckNotRun: []CrossCheckNotRun{
			{Reason: "no-target", Range: ShortRange{Start: testStart, End: testEnd}},
		},
		ScopeIns: []ScopeIn{
			{Range: ShortRange{Start: testStart, End: testEnd}, Location: "internal/decide/decide.go:10-20"},
			{Range: ShortRange{Start: testStart, End: testEnd}, Location: "docs/a.md section 1"},
		},
		MustSee:         []string{testHead40},
		Changed:         []string{"internal/decide/decide.go", "docs/a b.md"},
		Nearby:          []string{"internal/decide/high_review.go"},
		NearbyTruncated: 7,
	}

	raw, err := FormatInputs(want)
	if err != nil {
		t.Fatalf("FormatInputs() error = %v", err)
	}
	if !strings.HasPrefix(string(raw), OutputHeader+"\n") {
		t.Fatalf("FormatInputs() missing header %q:\n%s", OutputHeader, raw)
	}
	got, err := ParseInputs(raw)
	if err != nil {
		t.Fatalf("ParseInputs() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round-trip mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}
}

func TestParseInputsRejects(t *testing.T) {
	t.Parallel()

	baseValid := OutputHeader + "\n" +
		"range " + testBase40 + ".." + testHead40 + "\n" +
		"kind code\n"

	cases := []struct {
		name    string
		input   []byte
		wantErr error
	}{
		{"empty", nil, ErrMalformed},
		{"unknown version", []byte("OK v2\nrange " + testBase40 + ".." + testHead40 + "\nkind code\n"), ErrUnknownVersion},
		{"header extra token", []byte("OK v1 extra\nrange " + testBase40 + ".." + testHead40 + "\nkind code\n"), ErrMalformed},
		{"not OK header", []byte("FAIL\n"), ErrMalformed},
		{"missing range", []byte(OutputHeader + "\nkind code\n"), ErrMalformed},
		{"duplicate range", []byte(baseValid + "range " + testBase40 + ".." + testHead40 + "\n"), ErrMalformed},
		{"missing kind", []byte(OutputHeader + "\nrange " + testBase40 + ".." + testHead40 + "\n"), ErrMalformed},
		{"duplicate kind", []byte(baseValid + "kind code\n"), ErrMalformed},
		{"unknown kind", []byte(OutputHeader + "\nrange " + testBase40 + ".." + testHead40 + "\nkind other\n"), ErrMalformed},
		{"unknown line prefix", []byte(baseValid + "extra foo\n"), ErrMalformed},
		{"blank line", []byte(baseValid + "\n"), ErrMalformed},
		{"cr byte", []byte(strings.ReplaceAll(baseValid, "\n", "\r\n")), ErrMalformed},
		{"nul byte", []byte(baseValid + "changed a\x00b\n"), ErrMalformed},
		{"invalid utf8", append([]byte(baseValid+"changed "), 0xff, '\n'), ErrMalformed},
		{"bidi control in path", []byte(baseValid + "changed a\u202eb\n"), ErrMalformed},
		{"bad range hex", []byte(OutputHeader + "\nrange " + testStart + ".." + testEnd + "\nkind code\n"), ErrMalformed},
		{"partial unknown family", []byte(baseValid + "author record m unknown Opus " + testStart + ".." + testEnd + "\n"), ErrMalformed},
		{"partial unknown series", []byte(baseValid + "author record m Anthropic unknown " + testStart + ".." + testEnd + "\n"), ErrMalformed},
		{"author record extra token", []byte(baseValid + "author record m Anthropic Opus " + testStart + ".." + testEnd + " extra\n"), ErrMalformed},
		{"duplicate author missing", []byte(baseValid + "author missing " + testMid40 + "\nauthor missing " + testMid40 + "\n"), ErrMalformed},
		{"duplicate must-see", []byte(baseValid + "must-see " + testMid40 + "\nmust-see " + testMid40 + "\n"), ErrMalformed},
		{"duplicate changed", []byte(baseValid + "changed a.go\nchanged a.go\n"), ErrMalformed},
		{"duplicate nearby", []byte(baseValid + "nearby b.go\nnearby b.go\n"), ErrMalformed},
		{"nearby-truncated zero", []byte(baseValid + "nearby-truncated 0\n"), ErrMalformed},
		{"nearby-truncated leading zero", []byte(baseValid + "nearby-truncated 01\n"), ErrMalformed},
		{"nearby-truncated duplicate", []byte(baseValid + "nearby-truncated 1\nnearby-truncated 2\n"), ErrMalformed},
		{"cross-check not-run bad range", []byte(baseValid + "cross-check not-run timeout bad..range\n"), ErrMalformed},
		{"scope-in empty location", []byte(baseValid + "scope-in " + testStart + ".." + testEnd + " \n"), ErrMalformed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseInputs(tc.input); !errors.Is(err, tc.wantErr) {
				t.Errorf("ParseInputs() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestFormatInputsRejectsInvalid(t *testing.T) {
	t.Parallel()

	base := func() Inputs {
		return Inputs{
			Range: CommitRange{Base: testBase40, Head: testHead40},
			Kinds: []PRKind{PRKindCode},
		}
	}

	cases := []struct {
		name   string
		mutate func(*Inputs)
	}{
		{"bad range", func(in *Inputs) { in.Range.Base = "short" }},
		{"empty kinds", func(in *Inputs) { in.Kinds = nil }},
		{"invalid kind", func(in *Inputs) { in.Kinds = []PRKind{PRKindInvalid} }},
		{"duplicate kind", func(in *Inputs) { in.Kinds = []PRKind{PRKindCode, PRKindCode} }},
		{"model with space", func(in *Inputs) {
			in.Authors = []ModelRecord{{Model: "a b", Range: ShortRange{Start: testStart, End: testEnd}}}
		}},
		{"unknown record with family", func(in *Inputs) {
			in.Authors = []ModelRecord{{Model: "m", Known: false, Family: FamilyAnthropic, Range: ShortRange{Start: testStart, End: testEnd}}}
		}},
		{"known record with zero series", func(in *Inputs) {
			in.Authors = []ModelRecord{{Model: "m", Known: true, Family: FamilyAnthropic, Range: ShortRange{Start: testStart, End: testEnd}}}
		}},
		{"negative nearby-truncated", func(in *Inputs) { in.NearbyTruncated = -1 }},
		{"control char in changed", func(in *Inputs) { in.Changed = []string{"a\nb"} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := base()
			tc.mutate(&in)
			if _, err := FormatInputs(in); !errors.Is(err, ErrInvalid) {
				t.Errorf("FormatInputs() error = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestAnswersRoundTrip(t *testing.T) {
	t.Parallel()

	want := Answers{
		UnknownModels: []UnknownModelAnswer{
			{Model: "custom-model-1", Family: FamilyOther, Series: mustSeries(t, "Custom")},
		},
		MissingAuthors: []MissingAuthorAnswer{
			{
				Commit: testMid40,
				Model:  "DeepSeek V4.1 Flash 1017 OpenCode Go",
				Family: FamilyDeepSeek,
				Series: mustSeries(t, "V4-1"),
			},
		},
		ReviewerFamily: FamilyGemini,
		ReviewerSeries: mustSeries(t, "Neon"),
	}

	raw, err := FormatAnswers(want)
	if err != nil {
		t.Fatalf("FormatAnswers() error = %v", err)
	}
	got, err := ParseAnswers(raw)
	if err != nil {
		t.Fatalf("ParseAnswers() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round-trip mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}

	// Reviewer series is optional (omitted when different family).
	minimal := Answers{ReviewerFamily: FamilyGemini}
	rawMin, err := FormatAnswers(minimal)
	if err != nil {
		t.Fatalf("FormatAnswers(minimal) error = %v", err)
	}
	gotMin, err := ParseAnswers(rawMin)
	if err != nil {
		t.Fatalf("ParseAnswers(minimal) error = %v", err)
	}
	if !reflect.DeepEqual(gotMin, minimal) {
		t.Errorf("minimal round-trip mismatch:\ngot:  %+v\nwant: %+v", gotMin, minimal)
	}
}

func TestParseAnswersRejects(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input []byte
	}{
		{"empty", nil},
		{"missing reviewer-family", []byte("reviewer-series Neon\n")},
		{"duplicate reviewer-family", []byte("reviewer-family Gemini\nreviewer-family Anthropic\n")},
		{"duplicate reviewer-series", []byte("reviewer-family Gemini\nreviewer-series Neon\nreviewer-series Opus\n")},
		{"unknown line", []byte("reviewer-family Gemini\nfoo bar\n")},
		{"duplicate unknown model", []byte("unknown Other Custom m1\nunknown Other Custom m1\nreviewer-family Gemini\n")},
		{"duplicate author commit", []byte("author " + testMid40 + " Gemini Neon M1\nauthor " + testMid40 + " Gemini Neon M2\nreviewer-family Gemini\n")},
		{"leading space in model", []byte("author " + testMid40 + " Gemini Neon  M1\nreviewer-family Gemini\n")},
		{"trailing space in model", []byte("author " + testMid40 + " Gemini Neon M1 \nreviewer-family Gemini\n")},
		{"non-ascii in model", []byte("author " + testMid40 + " Gemini Neon \u9ad8\nreviewer-family Gemini\n")},
		{"bad family", []byte("reviewer-family Unknown\n")},
		{"bad series", []byte("reviewer-family Gemini\nreviewer-series unknown\n")},
		{"bad commit oid", []byte("author short Gemini Neon M1\nreviewer-family Gemini\n")},
		{"blank line", []byte("reviewer-family Gemini\n\n")},
		{"cr byte", []byte("reviewer-family Gemini\r\n")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseAnswers(tc.input); !errors.Is(err, ErrMalformed) {
				t.Errorf("ParseAnswers() error = %v, want ErrMalformed", err)
			}
		})
	}
}

func TestFormatAnswersRejectsInvalid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		ans  Answers
	}{
		{"missing reviewer family", Answers{}},
		{"bad unknown model space", Answers{
			ReviewerFamily: FamilyGemini,
			UnknownModels:  []UnknownModelAnswer{{Model: " leading", Family: FamilyOther, Series: mustSeries(t, "X")}},
		}},
		{"duplicate unknown model", Answers{
			ReviewerFamily: FamilyGemini,
			UnknownModels: []UnknownModelAnswer{
				{Model: "m1", Family: FamilyOther, Series: mustSeries(t, "X")},
				{Model: "m1", Family: FamilyOther, Series: mustSeries(t, "X")},
			},
		}},
		{"bad author commit", Answers{
			ReviewerFamily: FamilyGemini,
			MissingAuthors: []MissingAuthorAnswer{{Commit: "bad", Model: "M", Family: FamilyOther, Series: mustSeries(t, "X")}},
		}},
		{"duplicate author commit", Answers{
			ReviewerFamily: FamilyGemini,
			MissingAuthors: []MissingAuthorAnswer{
				{Commit: testMid40, Model: "M1", Family: FamilyOther, Series: mustSeries(t, "X")},
				{Commit: testMid40, Model: "M2", Family: FamilyOther, Series: mustSeries(t, "X")},
			},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := FormatAnswers(tc.ans); !errors.Is(err, ErrInvalid) {
				t.Errorf("FormatAnswers() error = %v, want ErrInvalid", err)
			}
		})
	}
}
