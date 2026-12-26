//go:build test

package chief

import (
	"fmt"
	"os"
	"testing"

	"github.com/isseis/yt2column/internal/terminal/testutil"
)

// TestMain isolates PATH before any test runs (isolateTestPath) and removes
// what the tests left to share after them (the staff template). A copy of the
// test binary that a pseudo-terminal test started runs its program instead.
func TestMain(m *testing.M) {
	terminaltestutil.RunChild(staffStandIns())
	dirs, err := isolateTestPath()
	code := 1
	if err != nil {
		fmt.Fprintf(os.Stderr, "chief tests: %v\n", err)
	} else {
		code = m.Run()
	}
	for _, dir := range dirs {
		_ = os.RemoveAll(dir)
	}
	removeStaffTemplate()
	os.Exit(code)
}
