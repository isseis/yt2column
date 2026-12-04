//go:build test

package gitstate

import (
	"errors"
	"slices"
	"testing"
)

// TestParseIgnoredListing: only the listing shape is accepted; every other
// shape fails the whole listing, with nothing repaired or skipped.
func TestParseIgnoredListing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		out       string
		wantFiles []string
		wantDirs  []string
		wantErr   error
	}{
		{"empty", "", nil, nil, nil},
		{"files_and_directory", "a.go\x00build/x.go\x00build/nested/\x00", []string{"a.go", "build/x.go"}, []string{"build/nested"}, nil},
		{"any_bytes_in_a_name", "a\nb\x00\xff.go\x00", []string{"a\nb", "\xff.go"}, nil, nil},
		{"no_final_nul", "a.go\x00b.go", nil, nil, ErrIgnoredListing},
		// empty_item, only_nul, absolute, empty_element, two_trailing_slashes
		// and slash_only reach the one check for an empty element; each is a
		// shape the design lists. duplicate, dot_element and dot_dot_element
		// reach checks of their own.
		{"empty_item", "a.go\x00\x00", nil, nil, ErrIgnoredListing},
		{"only_nul", "\x00", nil, nil, ErrIgnoredListing},
		{"duplicate", "a.go\x00a.go\x00", nil, nil, ErrIgnoredListing},
		{"file_and_directory_of_one_path", "foo\x00foo/\x00", nil, nil, ErrIgnoredListing},
		{"absolute", "/a.go\x00", nil, nil, ErrIgnoredListing},
		{"empty_element", "a//b.go\x00", nil, nil, ErrIgnoredListing},
		{"dot_element", "a/./b.go\x00", nil, nil, ErrIgnoredListing},
		{"dot_dot_element", "a/../b.go\x00", nil, nil, ErrIgnoredListing},
		{"two_trailing_slashes", "build/nested//\x00", nil, nil, ErrIgnoredListing},
		{"slash_only", "/\x00", nil, nil, ErrIgnoredListing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files, dirs, err := ParseIgnoredListing([]byte(tt.out))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if !slices.Equal(files, tt.wantFiles) || !slices.Equal(dirs, tt.wantDirs) {
				t.Errorf("files, dirs = %q, %q; want %q, %q", files, dirs, tt.wantFiles, tt.wantDirs)
			}
		})
	}
}
