//go:build test

package devguard

import (
	"os"
	"regexp"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
)

// The values and helpers below are copies of those cmd/yt2column's tests
// keep, except crossCheckReviewPath and localReviewStep7, which
// internal/devscripts copies too: the packages share them, and
// cmd/yt2column's test helpers import product packages this package must not
// import.

// repositoryRoot is where the Makefile lives, relative to this package.
const repositoryRoot = "../.."

// claudePath is CLAUDE.md, which these guards read.
const claudePath = repositoryRoot + "/CLAUDE.md"

// crossCheckReviewPath is the cross-check partial review's procedure, whose
// "Record lines" define the cross-check records the cross-check mode reads.
const crossCheckReviewPath = "../../.claude/commands/_lib/cross-check-review.md"

// localReviewStep7 returns step 7 of local-cli-review.md's procedure, whose
// table defines the local CLI review's record lines.
func localReviewStep7(t *testing.T) string {
	t.Helper()
	procedure := doctestutil.RequireSection(t, "local-cli-review.md", doctestutil.ReadDoc(t, localReviewPath), "## Procedure")
	return doctestutil.ProcedureStep(procedure, 7)
}

// makeDryRun returns what `make -n target` prints, run in the repository
// root; doctestutil.MakeDryRun holds the reading.
func makeDryRun(t *testing.T, target string) string {
	t.Helper()
	return doctestutil.MakeDryRun(t, repositoryRoot, target)
}

// codeSpanRE matches one Markdown code span and captures its content. These
// documents do not nest code spans.
var codeSpanRE = regexp.MustCompile("`([^`]*)`")

// readmeGuides are the developer guides split out of the README. TestReadmeLinks
// checks their links, anchors included, and their code-span paths, so
// instructionDocs leaves them out.
var readmeGuides = []string{generationGuide, cliGuide, developmentGuide}

// The developer guides' paths from the repository root.
const (
	generationGuide  = "docs/dev/guides/generation.md"
	cliGuide         = "docs/dev/guides/cli.md"
	developmentGuide = "docs/dev/guides/development.md"
)

// childEnvAllowlist names the parent variables a child process inherits: what
// a shell script needs to run, and the proxy variables. Everything else,
// including the developer's YT2COLUMN_* variables, secrets, and GODEBUG, is
// left out; a test adds what it needs.
var childEnvAllowlist = []string{
	"PATH", "HOME", "TMPDIR",
	"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy",
}

// allowlistedEnv returns the allowlisted parent variables that are set, as
// NAME=value entries in childEnvAllowlist's order. A child that is not this
// test binary takes this as its environment; a caller that needs a different
// value for one of the variables replaces that entry.
func allowlistedEnv() []string {
	var out []string
	for _, name := range childEnvAllowlist {
		if value, ok := os.LookupEnv(name); ok {
			out = append(out, name+"="+value)
		}
	}
	return out
}

// serialEnv is the environment variable requireSerial sets. Nothing reads it:
// setting it with t.Setenv is what makes the test refuse to run in parallel.
const serialEnv = "YT2COLUMN_CMD_TEST_SERIAL"

// requireSerial marks the calling test as one that must not run in parallel,
// for a reason Go cannot see (it starts an executable the test wrote, or takes
// the same lock twice). It sets an environment variable nothing reads with
// t.Setenv, which panics if the test or any ancestor has called t.Parallel,
// so a later t.Parallel() added by someone who has not read the test's
// Serial: comment fails the test instead of racing. Call it first in the test.
func requireSerial(t *testing.T) {
	t.Helper()
	t.Setenv(serialEnv, "1")
}
