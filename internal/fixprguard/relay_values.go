package fixprguard

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/relayinputs"
)

// relayCreatedLayout is the form of the time the prompt was made: UTC, to
// the second.
const relayCreatedLayout = "2006-01-02T15:04:05Z"

// relayValuesEnd is the line that ends the value section.
const relayValuesEnd = "values-end"

// The values of the perspective line.
const (
	relayPerspectiveChanged   = "changed"
	relayPerspectiveUnchanged = "unchanged"
)

// relayModelFields is the number of space-separated fields of an author or
// cross-check line: the source, the family, the series, and the model.
const relayModelFields = 4

// The keys of the value section, in the order they appear.
const (
	relayKeyPromptID          = "prompt-id"
	relayKeyCreated           = "created"
	relayKeyPR                = "pr"
	relayKeyRange             = "range"
	relayKeyKinds             = "kinds"
	relayKeyAuthor            = "author"
	relayKeyCrossCheck        = "cross-check"
	relayKeyReviewerFamily    = "reviewer-family"
	relayKeyReviewerSeries    = "reviewer-series"
	relayKeyPerspective       = "perspective"
	relayKeyPerspectiveReason = "perspective-reason"
)

// relayKeyCount says how many lines of a key the value section holds.
type relayKeyCount int

const (
	// relayKeyOne: exactly one line.
	relayKeyOne relayKeyCount = iota + 1
	// relayKeyMany: zero or more lines, one after another.
	relayKeyMany
	// relayKeyOptional: zero or one line; whether it must be there depends
	// on the perspective line.
	relayKeyOptional
)

// relayValueKey is one key of the value section and how many lines of it
// there are.
type relayValueKey struct {
	name  string
	count relayKeyCount
}

// relayValueKeys is the one definition of the value section's keys and their
// order: formatRelayValues writes from it and parseRelayValues reads with it.
func relayValueKeys() []relayValueKey {
	return []relayValueKey{
		{relayKeyPromptID, relayKeyOne},
		{relayKeyCreated, relayKeyOne},
		{relayKeyPR, relayKeyOne},
		{relayKeyRange, relayKeyOne},
		{relayKeyKinds, relayKeyOne},
		{relayKeyAuthor, relayKeyMany},
		{relayKeyCrossCheck, relayKeyMany},
		{relayKeyReviewerFamily, relayKeyOne},
		{relayKeyReviewerSeries, relayKeyOptional},
		{relayKeyPerspective, relayKeyOne},
		{relayKeyPerspectiveReason, relayKeyOptional},
	}
}

// relaySource says where a model's family and series came from.
type relaySource int

const (
	relaySourceInvalid relaySource = iota
	// relaySourceRecord: from a record line of the branch and the Model
	// families table.
	relaySourceRecord
	// relaySourceAnswer: from the user's answer.
	relaySourceAnswer
)

func (s relaySource) String() string {
	switch s {
	case relaySourceRecord:
		return "record"
	case relaySourceAnswer:
		return "answer"
	default:
		return ""
	}
}

func parseRelaySource(s string) (relaySource, bool) {
	for _, v := range []relaySource{relaySourceRecord, relaySourceAnswer} {
		if s == v.String() {
			return v, true
		}
	}
	return relaySourceInvalid, false
}

// relayModel is one author or cross-check model with its family and series.
type relayModel struct {
	source relaySource
	family relayinputs.Family
	series relayinputs.Series
	model  string
}

// relayReason is a side the reviewer's family is the same as.
type relayReason int

const (
	relayReasonInvalid relayReason = iota
	relayReasonAuthor
	relayReasonCrossCheck
)

func (r relayReason) String() string {
	switch r {
	case relayReasonAuthor:
		return relayKeyAuthor
	case relayReasonCrossCheck:
		return relayKeyCrossCheck
	default:
		return ""
	}
}

// relayValues is the value section: everything the take phase reads from
// the prompt file. It reads nothing after the section.
type relayValues struct {
	prompt         RelayPromptID
	created        time.Time
	prURL          string
	rng            relayinputs.CommitRange
	kinds          []relayinputs.PRKind
	authors        []relayModel
	crossChecks    []relayModel
	reviewerFamily relayinputs.Family
	// reviewerSeries is set only when the perspective changed.
	reviewerSeries relayinputs.Series
	// reasons is empty when the perspective did not change.
	reasons []relayReason
}

// perspectiveChanged reports whether the reviewer's family is the same as an
// author's or a cross-check's, so the prompt's perspective changed.
func (v relayValues) perspectiveChanged() bool { return len(v.reasons) != 0 }

// sameFamily reports whether two families are the same for a relay review's
// comparison: equal, and neither is Other, which may stand for two different
// providers.
func sameFamily(a, b relayinputs.Family) bool {
	return a == b && a != relayinputs.FamilyOther
}

// relayReasons lists the sides whose family is the same as the reviewer's.
func relayReasons(reviewer relayinputs.Family, authors, crossChecks []relayModel) []relayReason {
	var reasons []relayReason
	for _, side := range []struct {
		models []relayModel
		reason relayReason
	}{{authors, relayReasonAuthor}, {crossChecks, relayReasonCrossCheck}} {
		if slices.ContainsFunc(side.models, func(m relayModel) bool { return sameFamily(reviewer, m.family) }) {
			reasons = append(reasons, side.reason)
		}
	}
	return reasons
}

// errRelayValues is a value section that does not read back: the prompt file
// is not one this tool wrote in this form.
var errRelayValues = fmt.Errorf("%w: value section", ErrPromptChanged)

// formatRelayValues writes the value section from relayValueKeys, ending
// with relayValuesEnd. A model value goes last on its line and runs to the
// end of the line, so a name with spaces reads back whole.
func formatRelayValues(v relayValues) []byte {
	var b bytes.Buffer
	line := func(key, value string) { fmt.Fprintf(&b, "%s: %s\n", key, value) }
	for _, key := range relayValueKeys() {
		switch key.name {
		case relayKeyPromptID:
			line(key.name, v.prompt.String())
		case relayKeyCreated:
			line(key.name, v.created.UTC().Format(relayCreatedLayout))
		case relayKeyPR:
			line(key.name, v.prURL)
		case relayKeyRange:
			line(key.name, v.rng.Base+".."+v.rng.Head)
		case relayKeyKinds:
			names := make([]string, 0, len(v.kinds))
			for _, k := range v.kinds {
				names = append(names, k.String())
			}
			line(key.name, strings.Join(names, " "))
		case relayKeyAuthor, relayKeyCrossCheck:
			models := v.authors
			if key.name == relayKeyCrossCheck {
				models = v.crossChecks
			}
			for _, m := range models {
				line(key.name, strings.Join([]string{m.source.String(), string(m.family), m.series.String(), m.model}, " "))
			}
		case relayKeyReviewerFamily:
			line(key.name, string(v.reviewerFamily))
		case relayKeyReviewerSeries:
			if v.perspectiveChanged() {
				line(key.name, v.reviewerSeries.String())
			}
		case relayKeyPerspective:
			line(key.name, map[bool]string{true: relayPerspectiveChanged, false: relayPerspectiveUnchanged}[v.perspectiveChanged()])
		case relayKeyPerspectiveReason:
			if v.perspectiveChanged() {
				names := make([]string, 0, len(v.reasons))
				for _, r := range v.reasons {
					names = append(names, r.String())
				}
				line(key.name, strings.Join(names, " "))
			}
		}
	}
	b.WriteString(relayValuesEnd + "\n")
	return b.Bytes()
}

// parseRelayValues reads the value section from the start of a prompt file
// back, with the same key definitions it was written from: the keys in their
// order, the counts, and each value's form. An unknown key, a key out of
// order or repeated where it may not be, a missing key, a value of another
// form, or a missing end line is errRelayValues. Nothing after the end line
// is read.
func parseRelayValues(data []byte) (relayValues, error) {
	keys := relayValueKeys()
	lines := map[string][]string{}
	pos := 0
	rest := data
	for {
		lineBytes, after, ok := bytes.Cut(rest, []byte("\n"))
		if !ok {
			return relayValues{}, errRelayValues
		}
		rest = after
		text := string(lineBytes)
		if text == relayValuesEnd {
			break
		}
		name, value, ok := strings.Cut(text, ": ")
		if !ok {
			return relayValues{}, errRelayValues
		}
		i := slices.IndexFunc(keys, func(k relayValueKey) bool { return k.name == name })
		switch {
		case i < 0, i < pos:
			return relayValues{}, errRelayValues
		case i == pos && len(lines[name]) > 0 && keys[i].count != relayKeyMany:
			return relayValues{}, errRelayValues
		}
		pos = i
		lines[name] = append(lines[name], value)
	}
	for _, k := range keys {
		if k.count == relayKeyOne && len(lines[k.name]) != 1 {
			return relayValues{}, errRelayValues
		}
	}
	return relayValuesFrom(lines)
}

// one returns the only line of key; parseRelayValues has checked the count.
func one(lines map[string][]string, key string) string { return lines[key][0] }

// relayValuesFrom checks each value's form.
func relayValuesFrom(lines map[string][]string) (relayValues, error) {
	var v relayValues
	var err error
	if v.prompt, err = ParseRelayPromptID(one(lines, relayKeyPromptID)); err != nil {
		return relayValues{}, errRelayValues
	}
	created := one(lines, relayKeyCreated)
	if v.created, err = time.Parse(relayCreatedLayout, created); err != nil || v.created.Format(relayCreatedLayout) != created {
		return relayValues{}, errRelayValues
	}
	v.prURL = one(lines, relayKeyPR)
	if arg, err := ParseRelayPRArg(v.prURL); err != nil || arg.owner == "" {
		return relayValues{}, errRelayValues
	}
	base, head, ok := strings.Cut(one(lines, relayKeyRange), "..")
	if !ok || !validHex(base, sha1OIDLength) || !validHex(head, sha1OIDLength) {
		return relayValues{}, errRelayValues
	}
	v.rng = relayinputs.CommitRange{Base: base, Head: head}
	for name := range strings.SplitSeq(one(lines, relayKeyKinds), " ") {
		kind, err := relayinputs.ParsePRKind(name)
		if err != nil || slices.Contains(v.kinds, kind) {
			return relayValues{}, errRelayValues
		}
		v.kinds = append(v.kinds, kind)
	}
	for _, side := range []struct {
		key string
		dst *[]relayModel
	}{{relayKeyAuthor, &v.authors}, {relayKeyCrossCheck, &v.crossChecks}} {
		for _, text := range lines[side.key] {
			m, err := parseRelayModelLine(text)
			if err != nil {
				return relayValues{}, err
			}
			*side.dst = append(*side.dst, m)
		}
	}
	if v.reviewerFamily, err = relayinputs.ParseFamily(one(lines, relayKeyReviewerFamily)); err != nil {
		return relayValues{}, errRelayValues
	}
	return relayPerspectiveFrom(v, lines)
}

// relayPerspectiveFrom reads the perspective lines and checks that they agree
// with the families: the reasons the file names must be the ones the
// families give, and the series and reason lines are there exactly when the
// perspective changed.
func relayPerspectiveFrom(v relayValues, lines map[string][]string) (relayValues, error) {
	changed := one(lines, relayKeyPerspective)
	if changed != relayPerspectiveChanged && changed != relayPerspectiveUnchanged {
		return relayValues{}, errRelayValues
	}
	want := relayReasons(v.reviewerFamily, v.authors, v.crossChecks)
	if (changed == relayPerspectiveChanged) != (len(want) != 0) {
		return relayValues{}, errRelayValues
	}
	series, reasons := lines[relayKeyReviewerSeries], lines[relayKeyPerspectiveReason]
	if len(want) == 0 {
		if len(series) != 0 || len(reasons) != 0 {
			return relayValues{}, errRelayValues
		}
		return v, nil
	}
	if len(series) != 1 || len(reasons) != 1 {
		return relayValues{}, errRelayValues
	}
	var err error
	if v.reviewerSeries, err = relayinputs.ParseSeries(series[0]); err != nil {
		return relayValues{}, errRelayValues
	}
	names := make([]string, 0, len(want))
	for _, r := range want {
		names = append(names, r.String())
	}
	if reasons[0] != strings.Join(names, " ") {
		return relayValues{}, errRelayValues
	}
	v.reasons = want
	return v, nil
}

// parseRelayModelLine reads "<source> <family> <series> <model>", the model
// running to the end of the line.
func parseRelayModelLine(text string) (relayModel, error) {
	fields := strings.SplitN(text, " ", relayModelFields)
	if len(fields) != relayModelFields {
		return relayModel{}, errRelayValues
	}
	source, ok := parseRelaySource(fields[0])
	if !ok {
		return relayModel{}, errRelayValues
	}
	family, err := relayinputs.ParseFamily(fields[1])
	if err != nil {
		return relayModel{}, errRelayValues
	}
	series, err := relayinputs.ParseSeries(fields[2])
	if err != nil || !validRelayModel(fields[3]) {
		return relayModel{}, errRelayValues
	}
	return relayModel{source: source, family: family, series: series, model: fields[3]}, nil
}
