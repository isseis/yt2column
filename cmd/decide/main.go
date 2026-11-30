// Command decide runs deterministic review and migration decision subcommands.
// Command procedures invoke it exclusively through
// .claude/commands/_lib/decide-launcher.sh, which extracts the source tree from
// the resolved origin/main commit, builds this binary in an isolated
// environment, and passes that commit as the internal first argument.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/isseis/yt2column/internal/decide"
)

const (
	minInternalArgs = 3 // program, origin-main commit, subcommand
	exitStartupFail = 2 // startup failure before decide.Run; distinct from subcommand exit 1
)

func main() {
	if len(os.Args) < minInternalArgs {
		_, _ = fmt.Fprintln(os.Stderr, "decide: expected <origin-main-commit> <subcommand> [<argument>...]")
		os.Exit(exitStartupFail)
	}
	dir, err := os.Getwd()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "decide: cannot determine working directory: %v\n", err)
		os.Exit(exitStartupFail)
	}
	inv := decide.Invocation{
		OriginMain: os.Args[1],
		Args:       os.Args[2:],
		Dir:        dir,
		Path:       os.Getenv("PATH"),
		Home:       os.Getenv("HOME"),
		TmpDir:     os.Getenv("TMPDIR"),
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
	}
	os.Exit(decide.Run(context.Background(), inv))
}
