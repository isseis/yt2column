//go:build test

package gitstate

import (
	"testing"

	"github.com/isseis/yt2column/internal/godepstest"
)

// TestDependencies: the package depends on the standard library alone, so
// the decision tool's launcher extracts nothing else for it, and never on
// os/exec, so it cannot start git: fixprguard calls it before the only git
// it allows ahead of the configuration check. godepstest reads the sources
// of the packages it lists, so a change to them invalidates the cached
// result.
func TestDependencies(t *testing.T) {
	t.Parallel()
	self := godepstest.MustPackagePath(t, "./internal/gitstate")
	root, err := godepstest.Root()
	if err != nil {
		t.Fatal(err)
	}
	deps, err := godepstest.List(root, "./internal/gitstate")
	if err != nil {
		t.Fatal(err)
	}
	if err := deps.CheckNonStandardExact(self); err != nil {
		t.Error(err)
	}
	if err := deps.Require("os", "crypto/sha256", "unicode"); err != nil {
		t.Error(err)
	}
	if err := deps.Forbid("os/exec"); err != nil {
		t.Error(err)
	}
}
