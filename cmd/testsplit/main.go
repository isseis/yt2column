// Package main is the entry point of testsplit, the developer tool that
// splits the module's Go tests into a product side and a development side.
//
// It has two subcommands:
//
//	testsplit classify --base REV --result-file PATH --pkg-dirs PATH --deleted-pkg-dirs PATH
//	testsplit packages product|dev
//
// classify is CI-only: the check-changes job of .github/workflows/ci.yml runs
// it with "go run ./cmd/testsplit" from the repository root. It classifies the
// change from the merge-base of REV and HEAD, writes the HEAD and the deleted
// package directory lists and, last, the result file, and logs the
// classification on standard output. Every failure it can classify runs both
// Go test jobs with a declared reason and exits 0.
//
// packages is for the make targets, which build the tool into a temporary
// directory and run it from the repository root. It prints the job's
// packages that the host builds, one "./"-prefixed pattern per line, sorted.
//
// Contract: the exit code is 2 when the command line cannot be read (standard
// error then holds the usage) and 1 for any other failure (classify: an
// output file it cannot write or two output paths that name one file;
// packages: a go list failure or an empty list, with nothing on standard
// output; standard error then holds one line that starts with "testsplit: ").
// A crash also exits non-zero. classify removes
// an old result file before anything else it can fail at but reading the
// command line, so a caller that reads a result file only after exit 0 never
// reads an earlier run's.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/signalrun"
	"github.com/isseis/yt2column/internal/testsplit"
)

// Exit codes.
const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

const usage = "usage: testsplit classify --base REV --result-file PATH --pkg-dirs PATH --deleted-pkg-dirs PATH\n" +
	"       testsplit packages product|dev"

// repo is what the subcommands need from testsplit.Repo; tests inject a fake.
type repo interface {
	Classify(ctx context.Context, base string) testsplit.Result
	Packages(ctx context.Context, side testsplit.Side, goos string) ([]string, error)
}

func main() {
	// The children get the environment minus GIT_* (which could point git at
	// another repository, index, or configuration), with git's optional locks
	// and terminal prompts off; go additionally gets GOTOOLCHAIN, GOENV,
	// GOFLAGS, GOPROXY, GOWORK, GOOS, and GOARCH replaced
	// (testsplit.NewLister).
	environ := cmdrunner.GitEnv(os.Environ())
	open := func() (repo, error) {
		return testsplit.NewRepo(".", environ, testsplit.DeclaredRoots())
	}
	os.Exit(signalrun.Run(func(ctx context.Context) int {
		return run(ctx, os.Args[1:], open, os.Stdout, os.Stderr)
	}))
}

// run dispatches one subcommand.
func run(ctx context.Context, args []string, open func() (repo, error), stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, usage)
		return exitUsage
	}
	switch args[0] {
	case "classify":
		return runClassify(ctx, args[1:], open, stdout, stderr)
	case "packages":
		return runPackages(ctx, args[1:], open, stdout, stderr)
	default:
		_, _ = fmt.Fprintln(stderr, usage)
		return exitUsage
	}
}

// runClassify parses classify's flags, classifies, and writes the outputs.
func runClassify(ctx context.Context, args []string, open func() (repo, error), stdout, stderr io.Writer) int {
	base, files, ok := parseClassifyArgs(args)
	if !ok {
		_, _ = fmt.Fprintln(stderr, usage)
		return exitUsage
	}
	// The old result file goes first, so no later failure leaves it to be
	// read as this run's.
	if err := testsplit.RemoveResult(files.Result); err != nil {
		_, _ = fmt.Fprintln(stderr, "testsplit: the output files could not be written")
		return exitFailure
	}
	r, err := open()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "testsplit: the repository root could not be resolved")
		return exitFailure
	}
	res := r.Classify(ctx, base)
	if err := testsplit.WriteOutputs(files, res); err != nil {
		_, _ = fmt.Fprintln(stderr, "testsplit: the output files could not be written")
		return exitFailure
	}
	// The result file is complete before the log; a failed log write does
	// not change it, so it does not change the exit code either.
	_ = testsplit.WriteLog(stdout, res)
	return exitOK
}

// parseClassifyArgs reads classify's flags. A flag syntax error, an extra
// argument, a missing or empty value, and a --base that starts with "-" stop
// before anything runs.
func parseClassifyArgs(args []string) (string, testsplit.OutputFiles, bool) {
	flags := flag.NewFlagSet("testsplit classify", flag.ContinueOnError)
	// Discard flag's own error text, which quotes the values.
	flags.SetOutput(io.Discard)
	var base string
	var files testsplit.OutputFiles
	flags.StringVar(&base, "base", "", "revision the change is compared against")
	flags.StringVar(&files.Result, "result-file", "", "file the result is written to")
	flags.StringVar(&files.PkgDirs, "pkg-dirs", "", "file the HEAD package directories are written to")
	flags.StringVar(&files.DeletedPkgDirs, "deleted-pkg-dirs", "", "file the deleted package directories are written to")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		return "", testsplit.OutputFiles{}, false
	}
	if base == "" || strings.HasPrefix(base, "-") || files.Result == "" || files.PkgDirs == "" || files.DeletedPkgDirs == "" {
		return "", testsplit.OutputFiles{}, false
	}
	return base, files, true
}

// runPackages prints the job's packages that this host builds.
func runPackages(ctx context.Context, args []string, open func() (repo, error), stdout, stderr io.Writer) int {
	if len(args) != 1 {
		_, _ = fmt.Fprintln(stderr, usage)
		return exitUsage
	}
	var side testsplit.Side
	switch args[0] {
	case "product":
		side = testsplit.SideProduct
	case "dev":
		side = testsplit.SideDev
	default:
		_, _ = fmt.Fprintln(stderr, usage)
		return exitUsage
	}
	r, err := open()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "testsplit: the repository root could not be resolved")
		return exitFailure
	}
	patterns, err := r.Packages(ctx, side, runtime.GOOS)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, testsplit.PackagesFailureLine(err))
		return exitFailure
	}
	if _, err := fmt.Fprint(stdout, strings.Join(patterns, "\n")+"\n"); err != nil {
		_, _ = fmt.Fprintln(stderr, "testsplit: the package list could not be written")
		return exitFailure
	}
	return exitOK
}
