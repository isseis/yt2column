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

// testGCPercent keeps the test binary's heap small. The tests hold
// responses of the 16 MiB size cap and start many git and gh processes, so a
// larger heap makes every process start slower and, under -race, the race
// detector's shadow memory grows with the heap and is never given back:
// with the default 100 the -race binary peaked at about 1.5 GB, and with 10
// at about 1.06 GB, while running in less than half the time.
const testGCPercent = 10

func TestMain(m *testing.M) {
	// Set here, not through GOGC, so every way of running these tests gets
	// it; it changes when the garbage collector runs, never what a test checks.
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
