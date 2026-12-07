//go:build test && (darwin || linux)

package chief

import (
	"context"
	"os"
	"testing"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// TestDefaultParentReaderReadsThisProcess runs the OS's default reader for
// real and checks that the test's own parent chain reads up to PID 1 or 0:
// on macOS the real /bin/ps, on Linux the real /proc.
func TestDefaultParentReaderReadsThisProcess(t *testing.T) {
	t.Parallel()
	cmds := NewCommands(func(o cmdrunner.Options) cmdrunner.Runner { return cmdrunner.NewOS(o) }, nil)
	table, err := defaultParentReader(cmds)(context.Background())
	if err != nil {
		t.Fatalf("the default reader: %v", err)
	}
	chain, err := table.ancestorsOf(int64(os.Getpid()))
	if err != nil {
		t.Fatalf("the test's chain: %v", err)
	}
	if !inChain(chain, int64(os.Getpid())) || !inChain(chain, int64(os.Getppid())) && os.Getppid() > 1 {
		t.Errorf("chain %v lacks the test process or its parent", chain)
	}
}
