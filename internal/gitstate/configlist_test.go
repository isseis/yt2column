//go:build test

package gitstate

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseConfigList: in either form, a listing splits into its items
// whole, so the items written one after another give back the listing, and
// each item's name is split at its first and last ".".
func TestParseConfigList(t *testing.T) {
	t.Parallel()
	items := []struct {
		item     string // the item without its origin
		branch   string
		isBranch bool
		why      string
	}{
		{item: "core.bare\nfalse\x00", why: "a section and a variable"},
		{item: "core.x\x00", why: "a setting without a value"},
		{item: "core.x\na\nb\x00", why: "a value with a line feed stays in its item"},
		{item: "branch.main.remote\norigin\x00", branch: "main", isBranch: true, why: "a branch setting"},
		{item: "branch.a.b.remote\norigin\x00", branch: "a.b", isBranch: true, why: "a branch name holding a dot"},
		{item: "branch..remote\norigin\x00", branch: "", isBranch: true, why: "an empty branch name"},
		{item: "branch.autosetupmerge\nalways\x00", why: "a two-level branch setting"},
		{item: "branchx.a.b\nc\x00", why: "a section that only starts with branch"},
		{item: "includeif.gitdir/i:~/A B/.path\nx\x00", why: "a subsection of any bytes but NUL and LF"},
		{item: "my-sec2.v-1\x00", why: "digits and - in a section and a variable"},
	}
	for _, tc := range []struct {
		name   string
		form   ConfigListForm
		origin string
	}{
		{"with_origin", ConfigWithOrigin, "file:.git/config\x00"},
		{"values_only", ConfigValuesOnly, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out []byte
			for _, it := range items {
				out = append(out, tc.origin+it.item...)
			}
			got, err := ParseConfigList(out, tc.form)
			if err != nil {
				t.Fatalf("ParseConfigList = %v", err)
			}
			if len(got) != len(items) {
				t.Fatalf("got %d items, want %d", len(got), len(items))
			}
			for i, it := range items {
				if want := tc.origin + it.item; !bytes.Equal(got[i].Raw(), []byte(want)) {
					t.Errorf("item %d (%s): Raw = %q, want %q", i, it.why, got[i].Raw(), want)
				}
				name, ok := got[i].BranchName()
				if ok != it.isBranch || string(name) != it.branch {
					t.Errorf("item %d (%s): BranchName = %q, %v; want %q, %v", i, it.why, name, ok, it.branch, it.isBranch)
				}
			}
		})
	}
}

// TestConfigItemSlicesEndAtTheirLength: appending to a slice an item returns
// leaves the next item as it was.
func TestConfigItemSlicesEndAtTheirLength(t *testing.T) {
	t.Parallel()
	const second = "file:b\x00branch.main.remote\norigin\x00"
	items, err := ParseConfigList([]byte("file:a\x00core.bare\nfalse\x00"+second+"file:c\x00core.x\x00"), ConfigWithOrigin)
	if err != nil {
		t.Fatalf("ParseConfigList = %v", err)
	}
	_ = append(items[0].Raw(), 'X')
	name, ok := items[1].BranchName()
	if !ok {
		t.Fatal("BranchName ok = false, want true")
	}
	_ = append(name, 'Z')
	if got := string(items[1].Raw()); got != second {
		t.Errorf("second item = %q, want %q", got, second)
	}
	if got, _ := items[1].BranchName(); string(got) != "main" {
		t.Errorf("BranchName = %q, want %q", got, "main")
	}
}

// TestParseConfigListRejects: each row is one shape the design rejects; the
// whole listing fails with ErrConfigList and no item is returned.
func TestParseConfigListRejects(t *testing.T) {
	t.Parallel()
	valid := "file:.git/config\x00core.bare\nfalse\x00"
	for _, tc := range []struct {
		name string
		out  string
		form ConfigListForm
	}{
		{"empty_listing", "", ConfigWithOrigin},
		{"value_without_final_nul", valid + "file:x\x00core.bare\nfalse", ConfigWithOrigin},
		{"empty_name", "file:x\x00\nv\x00", ConfigWithOrigin},
		{"zero_form", valid, ConfigListForm(0)},
		{"empty_origin", "\x00core.bare\nfalse\x00", ConfigWithOrigin},
		{"no_nul_after_origin", "file:x", ConfigWithOrigin},
		{"name_without_dot", "file:x\x00core\nv\x00", ConfigWithOrigin},
		{"empty_section", "file:x\x00.bare\nv\x00", ConfigWithOrigin},
		{"empty_variable", "file:x\x00core.\nv\x00", ConfigWithOrigin},
		{"values_only_value_without_final_nul", "core.bare\nfalse\x00core.x\nv", ConfigValuesOnly},
		{"values_only_empty_name", "\nv\x00", ConfigValuesOnly},
		{"values_only_name_without_final_nul", "core.bare\nfalse\x00core.x", ConfigValuesOnly},
		// A listing with origins read as values only: the origin, which
		// holds a "." as a real one does, is no name.
		{"values_only_given_origins", valid, ConfigValuesOnly},
		// A listing without origins read with origins: the first item would
		// be the second's origin, and an origin holds no LF.
		{"origins_given_values_only", "core.bare\nfalse\x00core.filemode\ntrue\x00", ConfigWithOrigin},
		{"uppercase_section", "file:x\x00Core.bare\nfalse\x00", ConfigWithOrigin},
		{"section_with_a_colon", "file:x\x00a:b.c\nv\x00", ConfigWithOrigin},
		{"uppercase_variable", "file:x\x00core.Bare\nfalse\x00", ConfigWithOrigin},
		{"variable_starting_with_a_digit", "file:x\x00core.1x\nv\x00", ConfigWithOrigin},
		{"variable_with_a_slash", "file:x\x00a.b/c\nv\x00", ConfigWithOrigin},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseConfigList([]byte(tc.out), tc.form)
			if !errors.Is(err, ErrConfigList) {
				t.Fatalf("ParseConfigList = %v, want ErrConfigList", err)
			}
			if got != nil {
				t.Errorf("got %d items, want none on rejection", len(got))
			}
		})
	}
}

// gitConfigGet runs git config --get key in dir: the value git prints without
// its final LF, and found false when git exits 1 (no such setting).
func gitConfigGet(t *testing.T, dir, home, key string) (value string, found bool) {
	t.Helper()
	cmd := gitCmd(dir, home, "config", "--get", key)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && exitErr.ExitCode() == 1 && len(out) == 0 {
		return "", false
	}
	if err != nil {
		t.Fatalf("git config --get %s: %v\n%s", key, err, stderr.String())
	}
	return strings.TrimSuffix(string(out), "\n"), true
}

// TestLastValueMatchesGitConfigGet: for the names a configuration can spell
// in more than one way, LastValue on git config --list --show-origin -z
// finds what git config --get prints, and each row's wanted answer pins that
// the case reaches the reading it names. A setting without a value is
// printed by git as an empty line; LastValue reports it with hasValue false.
func TestLastValueMatchesGitConfigGet(t *testing.T) {
	t.Parallel()
	type lookup struct {
		gitKey    string // the name as written to git config --get
		key       ConfigKey
		want      string
		wantFound bool
		noValue   bool
	}
	branchKey := func(branch, variable string) ConfigKey {
		return ConfigKey{Section: "branch", Subsection: branch, HasSubsection: true, Variable: variable}
	}
	pushDefault := ConfigKey{Section: "remote", Variable: "pushdefault"}
	for _, tc := range []struct {
		name     string
		config   string            // appended to the repository's config
		includes map[string]string // files under home, by name
		lookups  []lookup
	}{
		{
			name:    "repeated_name",
			config:  "[remote]\n\tpushDefault = a\n[remote]\n\tpushDefault = b\n[other]\n\tpushDefault = z\n",
			lookups: []lookup{{gitKey: "remote.pushDefault", key: pushDefault, want: "b", wantFound: true}},
		},
		{
			name:   "letter_case",
			config: "[Remote]\n\tPUSHDEFAULT = a\n[branch \"Feature\"]\n\tpushRemote = up\n",
			lookups: []lookup{
				{gitKey: "remote.pushdefault", key: pushDefault, want: "a", wantFound: true},
				{gitKey: "branch.Feature.pushRemote", key: branchKey("Feature", "pushremote"), want: "up", wantFound: true},
				{gitKey: "branch.feature.pushRemote", key: branchKey("feature", "pushremote")},
			},
		},
		{
			name:   "no_value_and_empty_value",
			config: "[branch \"feature\"]\n\tpushRemote\n\tremote =\n",
			lookups: []lookup{
				{gitKey: "branch.feature.pushRemote", key: branchKey("feature", "pushremote"), wantFound: true, noValue: true},
				{gitKey: "branch.feature.remote", key: branchKey("feature", "remote"), wantFound: true},
			},
		},
		{
			name: "include_and_onbranch",
			config: "[remote]\n\tpushDefault = a\n[include]\n\tpath = ../../included\n" +
				"[includeIf \"onbranch:feature\"]\n\tpath = ../../on-feature\n[includeIf \"onbranch:other\"]\n\tpath = ../../on-other\n",
			includes: map[string]string{
				"included":   "[remote]\n\tpushDefault = b\n",
				"on-feature": "[branch \"feature\"]\n\tremote = c\n",
				"on-other":   "[branch \"feature\"]\n\tremote = d\n",
			},
			lookups: []lookup{
				{gitKey: "remote.pushDefault", key: pushDefault, want: "b", wantFound: true},
				{gitKey: "branch.feature.remote", key: branchKey("feature", "remote"), want: "c", wantFound: true},
			},
		},
		{
			name:   "empty_subsection",
			config: "[remote \"\"]\n\tpushDefault = x\n",
			lookups: []lookup{
				{gitKey: "remote.pushDefault", key: pushDefault},
				{gitKey: "remote..pushDefault", key: ConfigKey{Section: "remote", HasSubsection: true, Variable: "pushdefault"}, want: "x", wantFound: true},
			},
		},
		{
			name:   "old_subsection_syntax",
			config: "[branch.Foo]\n\tremote = x\n",
			lookups: []lookup{
				{gitKey: "branch.foo.remote", key: branchKey("foo", "remote"), want: "x", wantFound: true},
				{gitKey: "branch.Foo.remote", key: branchKey("Foo", "remote")},
			},
		},
		{
			name:   "branch_name_with_dot",
			config: "[branch \"a.b\"]\n\tremote = x\n[branch \"a\"]\n\tremote = y\n",
			lookups: []lookup{
				{gitKey: "branch.a.b.remote", key: branchKey("a.b", "remote"), want: "x", wantFound: true},
				{gitKey: "branch.a.remote", key: branchKey("a", "remote"), want: "y", wantFound: true},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			home := filepath.Join(root, "home")
			mkdir(t, home)
			work := filepath.Join(root, "work")
			runGit(t, root, home, "init", "-q", "--template=", "-b", "feature", work)
			for name, text := range tc.includes {
				writeFile(t, filepath.Join(root, name), text)
			}
			f, err := os.OpenFile(filepath.Join(work, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0o600) //nolint:gosec // the test's temporary repository
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.WriteString(tc.config); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			out, err := gitCmd(work, home, "config", "--list", "--show-origin", "-z").Output()
			if err != nil {
				t.Fatalf("git config --list: %v", err)
			}
			items, err := ParseConfigList(out, ConfigWithOrigin)
			if err != nil {
				t.Fatalf("ParseConfigList = %v", err)
			}
			for _, l := range tc.lookups {
				gitValue, gitFound := gitConfigGet(t, work, home, l.gitKey)
				value, hasValue, found := LastValue(items, l.key)
				if found != gitFound || string(value) != gitValue {
					t.Errorf("%s: LastValue = %q, %v, %v; git config --get = %q, %v", l.gitKey, value, hasValue, found, gitValue, gitFound)
				}
				if found != l.wantFound || string(value) != l.want || hasValue != (found && !l.noValue) {
					t.Errorf("%s: LastValue = %q, %v, %v; want %q, found %v, no value %v", l.gitKey, value, hasValue, found, l.want, l.wantFound, l.noValue)
				}
			}
		})
	}
}

// TestLastValueSliceEndsAtItsLength: appending to a value LastValue returns
// leaves the item, and the listing, as they were.
func TestLastValueSliceEndsAtItsLength(t *testing.T) {
	t.Parallel()
	const first = "file:a\x00remote.pushdefault\nup\x00"
	items, err := ParseConfigList([]byte(first+"file:b\x00core.x\ny\x00"), ConfigWithOrigin)
	if err != nil {
		t.Fatalf("ParseConfigList = %v", err)
	}
	value, _, _ := LastValue(items, ConfigKey{Section: "remote", Variable: "pushdefault"})
	_ = append(value, 'X')
	if got := string(items[0].Raw()); got != first {
		t.Errorf("first item = %q, want %q", got, first)
	}
}
