//go:build test

package cmdrunner

import (
	"slices"
	"testing"
)

func TestGitEnvDropsInheritedGitVariables(t *testing.T) {
	environ := []string{
		"HOME=/home/user",
		// Inherited, these would point git at another repository and config.
		"GIT_DIR=/elsewhere/.git",
		"GIT_CONFIG_PARAMETERS='core.fsmonitor'='true'",
		// Only the prefix is dropped, not a name that contains GIT_.
		"MY_GIT_DIR=/kept",
		"PATH=/usr/bin",
	}
	got := GitEnv(environ)
	want := []string{"HOME=/home/user", "MY_GIT_DIR=/kept", "PATH=/usr/bin", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0"}
	if !slices.Equal(got, want) {
		t.Errorf("GitEnv = %q, want %q", got, want)
	}
}

func TestGitHardeningReturnsFreshSlice(t *testing.T) {
	for _, tc := range []struct {
		name string
		get  func() []string
	}{
		{"GitHardening", GitHardening},
		{"GitHardeningFollowingReplace", GitHardeningFollowingReplace},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first := tc.get()
			want := slices.Clone(first)
			for i := range first {
				first[i] = "edited"
			}
			if got := tc.get(); !slices.Equal(got, want) {
				t.Errorf("%s after editing an earlier result = %q, want %q", tc.name, got, want)
			}
		})
	}
}

func TestGitHardeningAddsOnlyNoReplaceObjects(t *testing.T) {
	// GitHardening is the replace-following options plus --no-replace-objects
	// and nothing else, so a hardening option added to one reaches both.
	got := GitHardening()
	following := GitHardeningFollowingReplace()
	if i := slices.Index(got, "--no-replace-objects"); i < 0 {
		t.Fatalf("GitHardening = %q, want --no-replace-objects", got)
	} else if rest := slices.Delete(slices.Clone(got), i, i+1); !slices.Equal(rest, following) {
		t.Errorf("GitHardening without --no-replace-objects = %q, want %q", rest, following)
	}
	if slices.Contains(following, "--no-replace-objects") {
		t.Errorf("GitHardeningFollowingReplace = %q, want no --no-replace-objects", following)
	}
}
