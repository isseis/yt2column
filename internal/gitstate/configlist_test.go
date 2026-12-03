//go:build test

package gitstate

import (
	"bytes"
	"errors"
	"testing"
)

// TestParseConfigListWithOrigin: a listing splits into its items whole, so
// the items written one after another give back the listing, and each item's
// name is split at its first and last ".".
func TestParseConfigListWithOrigin(t *testing.T) {
	t.Parallel()
	items := []struct {
		raw      string
		branch   string
		isBranch bool
		why      string
	}{
		{raw: "file:.git/config\x00core.bare\nfalse\x00", why: "a section and a variable"},
		{raw: "file:.git/config\x00core.x\x00", why: "a setting without a value"},
		{raw: "file:.git/config\x00core.x\na\nb\x00", why: "a value with a line feed stays in its item"},
		{raw: "file:.git/config\x00branch.main.remote\norigin\x00", branch: "main", isBranch: true, why: "a branch setting"},
		{raw: "file:.git/config\x00branch.a.b.remote\norigin\x00", branch: "a.b", isBranch: true, why: "a branch name holding a dot"},
		{raw: "file:.git/config\x00branch..remote\norigin\x00", branch: "", isBranch: true, why: "an empty branch name"},
		{raw: "file:.git/config\x00branch.autosetupmerge\nalways\x00", why: "a two-level branch setting"},
		{raw: "command line:\x00branchx.a.b\nc\x00", why: "a section that only starts with branch"},
	}
	var out []byte
	for _, it := range items {
		out = append(out, it.raw...)
	}
	got, err := ParseConfigList(out, ConfigWithOrigin)
	if err != nil {
		t.Fatalf("ParseConfigList = %v", err)
	}
	if len(got) != len(items) {
		t.Fatalf("got %d items, want %d", len(got), len(items))
	}
	for i, it := range items {
		if !bytes.Equal(got[i].Raw(), []byte(it.raw)) {
			t.Errorf("item %d (%s): Raw = %q, want %q", i, it.why, got[i].Raw(), it.raw)
		}
		name, ok := got[i].BranchName()
		if ok != it.isBranch || string(name) != it.branch {
			t.Errorf("item %d (%s): BranchName = %q, %v; want %q, %v", i, it.why, name, ok, it.branch, it.isBranch)
		}
	}
}

// TestParseConfigListRejects: each row is one shape the design rejects; the
// whole listing fails with ErrConfigList and no item is returned.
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

func TestParseConfigListRejects(t *testing.T) {
	t.Parallel()
	valid := "file:x\x00core.bare\nfalse\x00"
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
