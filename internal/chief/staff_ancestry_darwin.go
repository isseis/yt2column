//go:build darwin

package chief

// defaultParentReader returns the OS's parent table reader: on macOS, the
// fixed absolute ps run through cmds.
func defaultParentReader(cmds Commands) parentReader {
	return psParents(cmds)
}
