//go:build test

package testsplit

import (
	"slices"
	"strings"
	"testing"
)

func TestDeclarations(t *testing.T) {
	declared := map[string]func() []string{
		"ProductRoots":     ProductRoots,
		"ProductWasmRoots": ProductWasmRoots,
		"DevCommands":      DevCommands,
		"DevTestPackages":  DevTestPackages,
		"ClassifierDirs":   ClassifierDirs,
	}

	// DevTestPackages is empty until its packages exist, so this check has
	// nothing to edit for it until then.
	t.Run("each_call_returns_a_new_slice", func(t *testing.T) {
		for name, fn := range declared {
			first := fn()
			want := slices.Clone(first)
			for i := range first {
				first[i] = "changed"
			}
			if got := fn(); !slices.Equal(got, want) {
				t.Errorf("%s after editing an earlier result = %q, want %q", name, got, want)
			}
		}
	})

	t.Run("a_root_is_declared_once", func(t *testing.T) {
		roots := DeclaredRoots()
		seen := map[string]string{}
		for _, group := range []struct {
			name  string
			roots []string
		}{
			{"Product", roots.Product},
			{"ProductWasm", roots.ProductWasm},
			{"DevCommands", roots.DevCommands},
			{"DevTestPackages", roots.DevTestPackages},
		} {
			for _, root := range group.roots {
				if !strings.HasPrefix(root, "./") || strings.HasSuffix(root, "/") {
					t.Errorf("%s root %q is not a ./ package pattern", group.name, root)
				}
				if prev, dup := seen[root]; dup {
					t.Errorf("%q is declared in %s and %s", root, prev, group.name)
				}
				seen[root] = group.name
			}
		}
	})

	t.Run("classifier_dirs_are_list_lines", func(t *testing.T) {
		if _, err := newPackageDirs(ClassifierDirs(), nil); err != nil {
			t.Errorf("ClassifierDirs is not a valid directory list: %v", err)
		}
	})
}
