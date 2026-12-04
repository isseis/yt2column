package cmdrunner

import (
	"slices"
	"strings"
)

// GitHardening returns the global options that come before every git
// subcommand a developer tool runs: GitHardeningFollowingReplace's options
// and --no-replace-objects, so every tree a tool compares is the real one,
// read as stored and never through refs/replace.
//
// Each call returns a new slice, so a caller that appends to or edits the
// result cannot change what the next caller gets.
func GitHardening() []string {
	return slices.Insert(GitHardeningFollowingReplace(), 1, "--no-replace-objects")
}

// GitHardeningFollowingReplace returns the global options of GitHardening
// except --no-replace-objects, for a tool that must read objects as the
// user's own git does, through refs/replace. They turn off configuration that
// would launch a command during a read-only operation: the fsmonitor hook, a
// configured SSH command, the ext transport, and automatic gc and maintenance
// (which run hooks of their own). A pager and colors are off so output is
// parsed as git wrote it.
//
// git 2.12 or later is required: it is the first to read
// protocol.<name>.allow, without which protocol.ext.allow=never is silently
// ignored.
//
// Each call returns a new slice, so a caller that appends to or edits the
// result cannot change what the next caller gets.
func GitHardeningFollowingReplace() []string {
	return []string{
		"--no-pager",
		"-c", "core.fsmonitor=false",
		"-c", "core.sshCommand=ssh",
		"-c", "protocol.ext.allow=never",
		"-c", "gc.auto=0",
		"-c", "maintenance.auto=false",
		"-c", "color.ui=false",
	}
}

// GitEnv returns environ without any inherited GIT_* variable, which could
// point git at another repository, index or configuration, and with optional
// locks and terminal prompts turned off. A runner that starts git, or a
// command that starts git itself, runs with this environment.
func GitEnv(environ []string) []string {
	added := []string{"GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0"}
	env := make([]string, 0, len(environ)+len(added))
	for _, entry := range environ {
		if !strings.HasPrefix(entry, "GIT_") {
			env = append(env, entry)
		}
	}
	return append(env, added...)
}
