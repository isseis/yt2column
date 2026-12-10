package gitstate

import (
	"bytes"
	"fmt"
	"slices"
)

// ConfigListForm declares the shape of a git config --list -z output. The
// zero value is not a valid form.
type ConfigListForm int

const (
	// ConfigWithOrigin is git config --list --show-origin -z: each item is
	// <origin> NUL <name> NUL for a setting without a value, or
	// <origin> NUL <name> LF <value> NUL.
	ConfigWithOrigin ConfigListForm = iota + 1
	// ConfigValuesOnly is git config --list -z: each item is <name> NUL for a
	// setting without a value, or <name> LF <value> NUL.
	ConfigValuesOnly
)

// branchSection is the section of a branch setting. git lists section names
// in lowercase, so a byte comparison is enough.
const branchSection = "branch"

// ConfigItem is one item of a configuration listing: the item whole, with its
// delimiters, its name split at the first and last ".", and its value as
// listed.
type ConfigItem struct {
	raw      []byte
	name     configName
	value    []byte
	hasValue bool
}

// Raw returns the item with its delimiters, so a setting without a value
// differs from an empty one and item boundaries are unambiguous when items
// are written one after another. The origin is never interpreted; only
// LastValue reads the value.
func (it ConfigItem) Raw() []byte { return it.raw }

// BranchName returns the subsection of a branch setting
// (branch.<name>.<variable>, the name possibly holding "." or empty); ok is
// false for any other setting, a two-level branch setting included.
func (it ConfigItem) BranchName() (name []byte, ok bool) {
	if string(it.name.section) != branchSection || !it.name.hasSubsection {
		return nil, false
	}
	return it.name.subsection, true
}

// configName is a setting's name split at its first and last ".": the
// section is before the first, the subsection between the two (it may hold
// "." or be empty), and the variable after the last. hasSubsection is false
// for a name with a single ".".
type configName struct {
	section, subsection, variable []byte
	hasSubsection                 bool
}

// ConfigKey names one setting as git lists it: Section and Variable in
// lowercase, the form ParseConfigList accepts, and Subsection compared byte
// for byte. HasSubsection tells remote.pushdefault (false) from
// remote..pushdefault (true, with an empty Subsection). A key whose Section
// or Variable is not in the listed form names no item.
type ConfigKey struct {
	Section       string
	Subsection    string
	HasSubsection bool
	Variable      string
}

// LastValue returns what git config --get would for key, given a listing git
// made with the same arguments and environment: the value of the last item
// named key, as listed and never repaired. found is false when no item has
// the name; hasValue is false when the last such item was listed without a
// value. The value shares the listing's bytes and ends at its own length.
func LastValue(items []ConfigItem, key ConfigKey) (value []byte, hasValue, found bool) {
	for _, it := range slices.Backward(items) {
		if it.name.is(key) {
			return it.value, it.hasValue, true
		}
	}
	return nil, false, false
}

// is reports whether the name is key's, each part compared as bytes.
func (n configName) is(key ConfigKey) bool {
	return string(n.section) == key.Section && n.hasSubsection == key.HasSubsection &&
		string(n.subsection) == key.Subsection && string(n.variable) == key.Variable
}

// ParseConfigList splits a listing of the declared form into its items,
// rejecting any other shape with ErrConfigList: an empty listing, a missing
// delimiter, an empty origin or one holding LF (ConfigWithOrigin), or a name
// that is not <section>.<variable> or <section>.<subsection>.<variable> with
// a section of lowercase ASCII letters, digits, and "-", and a variable of
// the same that starts with a letter, as git lists them.
// A form it does not know is rejected too. The items share out's bytes, so
// the caller must not change out while it uses them; each slice an item
// returns ends at its own length, so appending to one never writes into
// another item or into out.
func ParseConfigList(out []byte, form ConfigListForm) ([]ConfigItem, error) {
	switch form {
	case ConfigWithOrigin, ConfigValuesOnly:
	default:
		return nil, fmt.Errorf("%w: unknown form", ErrConfigList)
	}
	if len(out) == 0 {
		return nil, ErrConfigList
	}
	var items []ConfigItem
	for rest := out; len(rest) > 0; {
		item, next, err := nextConfigItem(rest, form)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
		rest = next
	}
	return items, nil
}

// nextConfigItem splits the first item of a listing of form, which
// ParseConfigList checked, off out and returns it and the rest.
func nextConfigItem(out []byte, form ConfigListForm) (item ConfigItem, rest []byte, err error) {
	afterOrigin := out
	if form == ConfigWithOrigin {
		// Without a NUL after the origin nothing follows it, which the
		// name-end check below rejects.
		var origin []byte
		origin, afterOrigin, _ = bytes.Cut(out, []byte{0})
		if len(origin) == 0 || bytes.IndexByte(origin, '\n') >= 0 {
			return ConfigItem{}, nil, ErrConfigList
		}
	}
	end := indexNameEnd(afterOrigin)
	if end < 0 {
		return ConfigItem{}, nil, ErrConfigList
	}
	name, ok := splitConfigName(afterOrigin[:end])
	if !ok {
		return ConfigItem{}, nil, ErrConfigList
	}
	rest = afterOrigin[end+1:]
	var value []byte
	hasValue := afterOrigin[end] == '\n'
	if hasValue {
		v, after, ok := bytes.Cut(rest, []byte{0})
		if !ok {
			return ConfigItem{}, nil, ErrConfigList
		}
		value, rest = slices.Clip(v), after
	}
	n := len(out) - len(rest)
	return ConfigItem{raw: out[:n:n], name: name, value: value, hasValue: hasValue}, rest, nil
}

// validSection accepts a non-empty run of lowercase ASCII letters, digits,
// and "-": git lists a section name in lowercase.
func validSection(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if !isLowerAlnum(c) && c != '-' {
			return false
		}
	}
	return true
}

// validVariable accepts a section's form that starts with a letter, the
// form git requires of a variable name and lists in lowercase.
func validVariable(b []byte) bool {
	return validSection(b) && b[0] >= 'a' && b[0] <= 'z'
}

func isLowerAlnum(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' }

// indexNameEnd returns the index of the LF or NUL that ends a name, or -1.
func indexNameEnd(b []byte) int {
	for i, c := range b {
		if c == '\n' || c == 0 {
			return i
		}
	}
	return -1
}

// splitConfigName splits a name into a configName. ok is false for a name
// without "." or whose section or variable is not of git's listed form.
func splitConfigName(name []byte) (configName, bool) {
	first := bytes.IndexByte(name, '.')
	last := bytes.LastIndexByte(name, '.')
	switch {
	case first < 0: // no "." at all, an empty name included
		return configName{}, false
	case !validSection(name[:first]) || !validVariable(name[last+1:]):
		return configName{}, false
	}
	variable := name[last+1 : len(name) : len(name)]
	if first == last {
		return configName{section: name[:first:first], variable: variable}, true
	}
	return configName{section: name[:first:first], subsection: name[first+1 : last : last], variable: variable, hasSubsection: true}, true
}
