//go:build test

package testsplit

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

func TestPackagesCommand(t *testing.T) {
	m := newFakeModule(t)
	repo := testRepo(m.lister(), fakeRoots, nil, defaultRepoLimits())

	t.Run("host_packages_of_each_job", func(t *testing.T) {
		for _, tc := range []struct {
			side Side
			goos string
			want []string
		}{
			// The js/wasm-only cmd/w and internal/wo are never printed, and
			// the linux-only internal/lxh only for linux.
			{SideProduct, "darwin", []string{"./cmd/p", "./internal/hb", "./internal/hn", "./internal/hp", "./internal/hr", "./internal/po", "./internal/rdep", "./internal/s"}},
			{SideProduct, "linux", []string{"./cmd/p", "./internal/hb", "./internal/hn", "./internal/hp", "./internal/hr", "./internal/lxh", "./internal/po", "./internal/rdep", "./internal/s"}},
			{SideDev, "darwin", []string{"./cmd/d", "./internal/do", "./internal/dt", "./internal/hd"}},
			{SideDev, "linux", []string{"./cmd/d", "./internal/do", "./internal/dt", "./internal/hd", "./internal/lx", "./internal/lxdep"}},
		} {
			got, err := repo.Packages(t.Context(), tc.side, tc.goos)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("Packages(%v, %s) = %q, %v, want %q", tc.side, tc.goos, got, err, tc.want)
			}
		}
	})

	t.Run("patterns_sorted_after_the_slash_is_dropped", func(t *testing.T) {
		// "a-b/" sorts before "a/", but "./a" before "./a-b".
		lists := Lists{
			DevJob:       []string{"internal/a-b/", "internal/a/"},
			listedByGOOS: map[string]map[string]struct{}{"linux": {"internal/a-b/": {}, "internal/a/": {}}},
		}
		if got, want := lists.JobPatterns(SideDev, "linux"), []string{"./internal/a", "./internal/a-b"}; !slices.Equal(got, want) {
			t.Errorf("JobPatterns = %q, want %q", got, want)
		}
	})

	t.Run("empty_list", func(t *testing.T) {
		for _, tc := range []struct {
			side Side
			goos string
		}{{SideProduct, "windows"}, {SideUnset, "linux"}} {
			got, err := repo.Packages(t.Context(), tc.side, tc.goos)
			if !errors.Is(err, ErrEmptyPackageList) || got != nil {
				t.Errorf("Packages(%v, %s) = %q, %v, want ErrEmptyPackageList", tc.side, tc.goos, got, err)
			}
			// The wording is the standard-error contract of the make targets.
			if line := PackagesFailureLine(err); line != "testsplit: the job's package list is empty" {
				t.Errorf("failure line = %q", line)
			}
		}
	})

	t.Run("go_list_failed", func(t *testing.T) {
		stderr := "pkg: no Go files\n" + strings.Repeat("e", maxDetailBytes)
		failing := testRepo(failingLister(m, "", &cmdrunner.ExitError{Code: 1, Stderr: []byte(stderr)}), fakeRoots, nil, defaultRepoLimits())
		got, err := failing.Packages(t.Context(), SideProduct, "linux")
		if !errors.Is(err, ErrGoListFailed) || got != nil {
			t.Fatalf("Packages = %q, %v, want ErrGoListFailed", got, err)
		}
		if line, want := PackagesFailureLine(err), fmt.Sprintf("testsplit: go_list_failed: %q", stderr[:maxDetailBytes]); line != want {
			t.Errorf("failure line = %.80q..., want the reason and the quoted head of standard error", line)
		}
	})
}
