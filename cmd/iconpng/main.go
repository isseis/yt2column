// Package main is the entry point of the icon rendering tool that
// `make icons` builds and runs: it renders the extension's icon PNGs from the
// source SVGs with a headless Chrome and rewrites the hash record.
//
// The command line is `iconpng --root <repository root> --chrome <path of
// chrome-headless-shell>`, both absolute. Exit codes: 0 success, 1 failure
// (including a cancellation by a signal), 2 a command line the tool does not
// accept.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/iconpng"
	"github.com/isseis/yt2column/internal/signalrun"
)

// Exit codes of the tool.
const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

// runFunc renders the icons; iconpng.Run in production. The tests give run
// another, so they never start Chrome.
type runFunc func(context.Context, iconpng.Options) error

func main() {
	os.Exit(signalrun.Run(func(ctx context.Context) int {
		return run(ctx, os.Args[1:], os.Environ(), os.Stdout, os.Stderr, iconpng.Run)
	}))
}

// run parses args, calls render with the process environment as the parent
// environment of Chrome, reports the result, and returns the exit code.
//
// Contract: standard output holds one line on success and nothing else;
// every failure is reported on standard error.
func run(ctx context.Context, args, environ []string, stdout, stderr io.Writer, render runFunc) int {
	fs := flag.NewFlagSet("iconpng", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("root", "", "absolute path of the repository root")
	chrome := fs.String("chrome", "", "absolute path of the chrome-headless-shell binary")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		_, _ = fmt.Fprintln(stderr, "iconpng: usage: iconpng --root <repository root> --chrome <chrome-headless-shell path>")
		return exitUsage
	}
	err := render(ctx, iconpng.Options{
		Root:      *root,
		Chrome:    *chrome,
		ParentEnv: environ,
		NewRunner: func(o cmdrunner.Options) cmdrunner.Runner { return cmdrunner.NewOS(o) },
	})
	switch {
	case err == nil:
		_, _ = fmt.Fprintln(stdout, "iconpng: wrote the icon PNGs and extension/icons/SHA256SUMS")
		return exitOK
	case errors.Is(err, iconpng.ErrUsage):
		_, _ = fmt.Fprintf(stderr, "iconpng: %v\n", err)
		return exitUsage
	default:
		_, _ = fmt.Fprintf(stderr, "iconpng: %v\n", err)
		return exitFailure
	}
}
