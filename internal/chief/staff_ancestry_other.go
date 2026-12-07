//go:build !darwin && !linux

package chief

import (
	"context"
	"fmt"
)

// defaultParentReader returns the OS's parent table reader: on an OS with
// neither macOS's ps nor Linux's /proc, one that cannot read, so the
// ancestry check refuses as unverifiable.
func defaultParentReader(Commands) parentReader {
	return func(context.Context) (parentTable, error) {
		return nil, fmt.Errorf("%w: this OS has no supported process list", errProcessList)
	}
}
