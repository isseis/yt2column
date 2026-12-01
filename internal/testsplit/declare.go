// Package testsplit splits the module's Go tests into a product side and a
// development side, and classifies a change's files to decide which of the
// two CI test jobs it needs.
//
// The product and development sides are computed from declared roots (the
// commands and test packages below) through the build dependencies go list
// reports, never from a hand-kept list of packages. A changed path is matched
// against the rules R1 to R7 in order (PackageDirs.Rule), and a package
// directory runs every job whose test build depends on it (Triggers.Jobs).
// Whatever cannot be decided runs both jobs: the callers turn every error of
// this package into "run both".
package testsplit

// The declarations below are the only place the roots and the classifier's
// own directories are written. Each function returns a new slice, so a caller
// that edits the result cannot change what the next caller gets.

// ProductRoots returns the product commands built for the host, as package
// patterns relative to the module root.
func ProductRoots() []string {
	return []string{"./cmd/yt2column", "./cmd/yt2column-extjob"}
}

// ProductWasmRoots returns the product commands built for js/wasm.
func ProductWasmRoots() []string {
	return []string{"./cmd/yt2column-wasm", "./cmd/yt2column-wasm-dev"}
}

// DevTestPackages returns the development-process test packages, which are
// roots of the development side although they hold only test files.
func DevTestPackages() []string {
	return []string{}
}

// DevCommands returns the developer tool commands.
func DevCommands() []string {
	return []string{
		"./cmd/chief",
		"./cmd/ciskip",
		"./cmd/coveragecompare",
		"./cmd/decide",
		"./cmd/fixprguard",
		"./cmd/mergepr",
		"./cmd/numreserve",
		"./cmd/testsplit",
	}
}

// ClassifierDirs returns the package directories of the classifier tools
// (cmd/testsplit and cmd/ciskip) and of every module package their non-test
// code depends on, relative to the module root and ending in "/". A change
// under one of them runs both jobs (rule R1): the classifier runs from the
// pull request's own tree, so a change that breaks it must not be able to
// classify itself as touching nothing.
func ClassifierDirs() []string {
	return []string{
		"cmd/ciskip/",
		"cmd/testsplit/",
		"internal/ciskip/",
		"internal/cmdrunner/",
		"internal/signalrun/",
		"internal/strictjson/",
		"internal/testsplit/",
	}
}

// Roots is a set of declared roots. ComputeLists takes it as a value, so a
// test can run the computation against a repository of its own.
type Roots struct {
	Product         []string
	ProductWasm     []string
	DevCommands     []string
	DevTestPackages []string
}

// DeclaredRoots returns this module's declared roots.
func DeclaredRoots() Roots {
	return Roots{
		Product:         ProductRoots(),
		ProductWasm:     ProductWasmRoots(),
		DevCommands:     DevCommands(),
		DevTestPackages: DevTestPackages(),
	}
}

// dev returns the roots of the development side: the developer tool commands
// and the development-process test packages.
func (r Roots) dev() []string {
	out := make([]string, 0, len(r.DevCommands)+len(r.DevTestPackages))
	out = append(out, r.DevCommands...)
	return append(out, r.DevTestPackages...)
}
