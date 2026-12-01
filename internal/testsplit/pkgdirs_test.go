//go:build test

package testsplit

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestPackageDirsRoundTrip(t *testing.T) {
	t.Run("parse_then_marshal_sorts", func(t *testing.T) {
		dirs, err := ParsePackageDirs([]byte("internal/writer/\ncmd/yt2column/\n"), []byte("internal/gone/\ninternal/b/\n"))
		if err != nil {
			t.Fatalf("ParsePackageDirs: %v", err)
		}
		if got, want := string(dirs.MarshalHead()), "cmd/yt2column/\ninternal/writer/\n"; got != want {
			t.Errorf("MarshalHead = %q, want %q", got, want)
		}
		if got, want := string(dirs.MarshalDeleted()), "internal/b/\ninternal/gone/\n"; got != want {
			t.Errorf("MarshalDeleted = %q, want %q", got, want)
		}
	})

	t.Run("compute_marshal_parse_keeps_rules", func(t *testing.T) {
		computed, err := ComputePackageDirs(
			[]string{"internal/writer/", "cmd/yt2column/"},
			[]string{"internal/gone/a.go", "internal/writer/b.go"},
		)
		if err != nil {
			t.Fatalf("ComputePackageDirs: %v", err)
		}
		if got := string(computed.MarshalDeleted()); got != "internal/gone/\n" {
			t.Fatalf("MarshalDeleted = %q, want %q", got, "internal/gone/\n")
		}
		parsed, err := ParsePackageDirs(computed.MarshalHead(), computed.MarshalDeleted())
		if err != nil {
			t.Fatalf("ParsePackageDirs of marshaled lists: %v", err)
		}
		for _, path := range []string{"internal/writer/a.md", "internal/gone/a.md", "cmd/yt2column/x.go", "README.md"} {
			if got, want := parsed.Rule(path), computed.Rule(path); got != want {
				t.Errorf("Rule(%q) after the round trip = %v, want %v", path, got, want)
			}
		}
	})

	t.Run("empty_deleted_list", func(t *testing.T) {
		dirs, err := ParsePackageDirs([]byte("internal/writer/\n"), nil)
		if err != nil {
			t.Fatalf("ParsePackageDirs: %v", err)
		}
		if got := dirs.MarshalDeleted(); len(got) != 0 {
			t.Errorf("MarshalDeleted = %q, want empty", got)
		}
	})
}

func TestParsePackageDirsRejects(t *testing.T) {
	// The limit is the length of "internal/a/\n", so that line is exactly at
	// the limit and "internal/ab/\n" is one byte over it.
	limits := pkgDirsLimits{maxBytes: len("internal/a/\n")}
	accepted := []struct {
		name          string
		head, deleted string
	}{
		{name: "head_at_limit", head: "internal/a/\n"},
		{name: "deleted_at_limit", head: "cmd/x/\n", deleted: "internal/a/\n"},
	}
	for _, tc := range accepted {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parsePackageDirs([]byte(tc.head), []byte(tc.deleted), limits); err != nil {
				t.Errorf("parsePackageDirs(%q, %q) = %v, want nil", tc.head, tc.deleted, err)
			}
		})
	}

	rejected := []struct {
		name          string
		head, deleted string
	}{
		{name: "head_over_limit", head: "internal/ab/\n"},
		{name: "deleted_over_limit", head: "cmd/x/\n", deleted: "internal/ab/\n"},
		{name: "head_empty", head: ""},
		{name: "nul", head: "a/\x00/\n"},
		{name: "cr", head: "a\r/\n"},
		{name: "no_final_newline", head: "a/"},
		{name: "empty_line", head: "a/\n\n"},
		{name: "no_trailing_slash", head: "a\n"},
		{name: "leading_slash", head: "/a/\n"},
		{name: "dot_element", head: "./a/\n"},
		{name: "dotdot_element", head: "a/../\n"},
		{name: "empty_element", head: "a//\n"},
		{name: "duplicate", head: "a/\na/\n"},
		{name: "deleted_malformed", head: "a/\n", deleted: "b\n"},
		{name: "deleted_duplicate", head: "a/\n", deleted: "b/\nb/\n"},
	}
	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parsePackageDirs([]byte(tc.head), []byte(tc.deleted), limits)
			if !errors.Is(err, ErrPackageDirs) {
				t.Errorf("parsePackageDirs(%q, %q) = %v, want ErrPackageDirs", tc.head, tc.deleted, err)
			}
		})
	}

	t.Run("production_limit", func(t *testing.T) {
		// 4,096 distinct 16-byte lines fill the file exactly to 64 KiB.
		var b strings.Builder
		for i := range defaultMaxPkgDirsBytes / 16 {
			fmt.Fprintf(&b, "%014d/\n", i)
		}
		atLimit := b.String()
		if len(atLimit) != defaultMaxPkgDirsBytes {
			t.Fatalf("fixture is %d bytes, want %d", len(atLimit), defaultMaxPkgDirsBytes)
		}
		if _, err := ParsePackageDirs([]byte(atLimit), nil); err != nil {
			t.Errorf("a %d-byte list: %v, want nil", len(atLimit), err)
		}
		if _, err := ParsePackageDirs([]byte(atLimit+"z/\n"), nil); !errors.Is(err, ErrPackageDirs) {
			t.Errorf("a list over %d bytes: %v, want ErrPackageDirs", defaultMaxPkgDirsBytes, err)
		}
	})
}

func TestComputePackageDirs(t *testing.T) {
	head := []string{"internal/writer/", "cmd/yt2column/"}
	t.Run("deleted_directories", func(t *testing.T) {
		dirs, err := ComputePackageDirs(head, []string{
			"internal/gone/a.go",          // deleted package
			"internal/gone/sub/b_test.go", // a test-only directory counts
			"internal/writer/x.go",        // still a HEAD package
			"internal/notes/README.md",    // no .go file
			"docs/tasks/0001/_checks/c.go",
			"internal/writer/testdata/fixture.go",
			".github/scripts/gen.go",
			"internal/a/.cache/x.go",
		})
		if err != nil {
			t.Fatalf("ComputePackageDirs: %v", err)
		}
		if got, want := string(dirs.MarshalDeleted()), "internal/gone/\ninternal/gone/sub/\n"; got != want {
			t.Errorf("MarshalDeleted = %q, want %q", got, want)
		}
		if got, want := string(dirs.MarshalHead()), "cmd/yt2column/\ninternal/writer/\n"; got != want {
			t.Errorf("MarshalHead = %q, want %q", got, want)
		}
	})

	rejected := []struct {
		name     string
		head     []string
		baseTree []string
	}{
		{name: "root_go_file", head: head, baseTree: []string{"main.go"}},
		{name: "newline_in_directory", head: head, baseTree: []string{"internal/a\nb/x.go"}},
		{name: "malformed_head", head: []string{"internal/writer"}},
		{name: "empty_head", head: nil, baseTree: []string{"internal/gone/a.go"}},
	}
	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ComputePackageDirs(tc.head, tc.baseTree); !errors.Is(err, ErrPackageDirs) {
				t.Errorf("ComputePackageDirs(%q, %q) = %v, want ErrPackageDirs", tc.head, tc.baseTree, err)
			}
		})
	}
}
