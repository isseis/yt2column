//go:build test

package fixprroute

import (
	"fmt"
	"os"
	"testing"

	"github.com/isseis/yt2column/internal/snapshottest"
)

func TestMain(m *testing.M) {
	os.Exit(runWithSnapshotStore(m))
}

func runWithSnapshotStore(m *testing.M) int {
	root, err := os.MkdirTemp("", "yt2column-fixprroute-snapshots-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create snapshot store directory: %v\n", err)
		return 1
	}
	snapshotStore = snapshottest.NewStore(root)
	code := m.Run()
	if err := snapshotStore.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "close snapshot store: %v\n", err)
		code = 1
	}
	if err := os.RemoveAll(root); err != nil {
		fmt.Fprintf(os.Stderr, "remove %s: %v\n", root, err)
		code = 1
	}
	return code
}
