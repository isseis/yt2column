//go:build test

package fixprguard

import (
	"os"
	"runtime/debug"
	"testing"

	"github.com/isseis/yt2column/internal/fixprguard/fixprguardtest"
)

// isolation is set once by TestMain before any test runs. The process's working
// directory is an empty directory outside every git repository, so a test reads
// the package directory (testdata, sources) through isolation.PackageDir.
// fixtureTemplate (declared in test_helpers_git.go) is built here once too.
var isolation fixprguardtest.Isolation

// testGCPercent keeps the test binary's heap small. Only the one test of the
// production response cap builds responses of its 16 MiB size (the boundary
// tests of the other reads set a 256 KiB cap), and under -race the binary's
// resident size was measured at several times its Go heap, which points at
// the race detector's shadow memory growing with the heap. A smaller heap
// lowered the -race binary's peak resident size by about a third and roughly
// halved its run time (task 0156 records the measurements, taken while many
// tests built 16 MiB responses).
const testGCPercent = 10

func TestMain(m *testing.M) {
	// Set here, not through GOGC, so every way of running these tests gets
	// it; it overrides any GOGC set for this binary. It changes when the
	// garbage collector runs, never what a test checks.
	debug.SetGCPercent(testGCPercent)
	os.Exit(fixprguardtest.Run(m, func(i fixprguardtest.Isolation) error {
		isolation = i
		tpl, err := fixprguardtest.BuildTemplate(i.TemplateRoot, buildTestRepoTemplate)
		if err != nil {
			return err
		}
		fixtureTemplate = tpl
		return nil
	}))
}
