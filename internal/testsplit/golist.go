package testsplit

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

var (
	// ErrGoListFailed reports that a go list run failed, printed no
	// directory, or printed a line that is not an existing directory.
	ErrGoListFailed = errors.New("testsplit: go list failed")
	// ErrGoListOutside reports that go list printed a directory that is not
	// under the repository root.
	ErrGoListOutside = errors.New("testsplit: go list printed a directory outside the repository")
	// ErrGoListTooLarge reports that a go list output exceeds the size or
	// line limit.
	ErrGoListTooLarge = errors.New("testsplit: go list output exceeds the limit")
	// ErrTimeout reports that a command exceeded its time limit.
	ErrTimeout = errors.New("testsplit: command timed out")
)

// platform is the GOOS and GOARCH a go list run builds for.
type platform struct {
	GOOS   string
	GOARCH string
}

// String returns the platform as GOOS/GOARCH.
func (p platform) String() string { return p.GOOS + "/" + p.GOARCH }

// buildConfig is one build configuration: a platform and the build tags.
type buildConfig struct {
	platform platform
	tags     string
}

// hostConfigs returns the host build configurations: linux and darwin on
// this machine's architecture, each with and without the race tag. The
// -race flag is not used: it needs cgo, so the listing for the other OS would
// always fail. The race tag still selects the files a -race test build
// compiles.
func hostConfigs(tags string) []buildConfig {
	var configs []buildConfig
	for _, goos := range []string{"linux", "darwin"} {
		p := platform{GOOS: goos, GOARCH: runtime.GOARCH}
		configs = append(configs, buildConfig{platform: p, tags: tags}, buildConfig{platform: p, tags: tags + ",race"})
	}
	return configs
}

// wasmConfig is the js/wasm build configuration, without race: js/wasm cannot
// be built with the race detector.
var wasmConfig = buildConfig{platform: platform{GOOS: "js", GOARCH: "wasm"}, tags: testTag}

const (
	testTag        = "test"
	integrationTag = "integration"
	// raceTestTags are the tags of the host configuration with race.
	raceTestTags = testTag + ",race"
)

// dirFormat prints the directory of a package of the main module; go list
// prints no line for any other package, whose template output is empty.
const dirFormat = "{{if and .Module .Module.Main}}{{.Dir}}{{end}}"

// childGoEnv turns off the toolchain download and the user's go settings in
// the child go command, as make coverage-compare and internal/godepstest do,
// so a listing uses the local toolchain and this module only. It copies
// internal/godepstest's list, which a test-only package cannot share; change
// both together.
var childGoEnv = []string{"GOTOOLCHAIN=local", "GOENV=off", "GOFLAGS=", "GOPROXY=off", "GOWORK=off"}

// listLimits bounds each go list run. Tests replace them to reach a bound
// with a small input.
type listLimits struct {
	maxOutput      int
	maxLines       int
	commandTimeout time.Duration
}

const (
	defaultListMaxOutput      = 16 << 20
	defaultListMaxLines       = 10000
	defaultListCommandTimeout = 60 * time.Second
	listWaitDelay             = 5 * time.Second
)

// defaultListLimits returns the production bounds.
func defaultListLimits() listLimits {
	return listLimits{
		maxOutput:      defaultListMaxOutput,
		maxLines:       defaultListMaxLines,
		commandTimeout: defaultListCommandTimeout,
	}
}

// Lister runs go list in one repository. It is the only place this package
// starts go.
type Lister struct {
	root   string
	runner func(platform) cmdrunner.Runner
	limits listLimits
}

// NewLister returns a Lister for the repository at root. environ is the
// environment the child go commands start from; the caller reads it, so this
// package reads no environment of its own.
//
// Contract: root is resolved to an absolute path without symbolic links, and
// every directory go list prints is resolved the same way before it is
// compared with root, so a repository reached through a symbolic link (such
// as macOS's /var and /private/var) is still recognized.
func NewLister(root string, environ []string) (*Lister, error) {
	resolved, err := resolveRoot(root)
	if err != nil {
		return nil, err
	}
	limits := defaultListLimits()
	runner := func(p platform) cmdrunner.Runner {
		return cmdrunner.NewOS(cmdrunner.Options{
			MaxOutput:      limits.maxOutput,
			WaitDelay:      listWaitDelay,
			Dir:            resolved,
			Env:            childEnv(environ, p),
			ProcessGroup:   true,
			GroupStopGrace: listWaitDelay,
		})
	}
	return &Lister{root: resolved, runner: runner, limits: limits}, nil
}

// resolveRoot returns root as an absolute path without symbolic links.
func resolveRoot(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("testsplit: repository root: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("testsplit: repository root: %w", err)
	}
	return resolved, nil
}

// childEnv returns environ with the platform's GOOS and GOARCH and
// childGoEnv in place of any value environ already has for those names.
func childEnv(environ []string, p platform) []string {
	override := append(slices.Clone(childGoEnv), "GOOS="+p.GOOS, "GOARCH="+p.GOARCH)
	names := make(map[string]struct{}, len(override))
	for _, kv := range override {
		name, _, _ := strings.Cut(kv, "=")
		names[name] = struct{}{}
	}
	env := slices.DeleteFunc(slices.Clone(environ), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		_, overridden := names[name]
		return overridden
	})
	return append(env, override...)
}

// listDirs runs go list for cfg with flags before the -f flag and patterns
// after it, and returns the main module's package directories it printed,
// relative to the root, ending in "/", sorted and without repeats.
//
// Contract: go list runs without -e, so a broken package is a failure. A
// failure, a timeout, an output over the size or line limit, a line that is
// not an absolute existing directory, a directory not strictly under the root,
// and an output with no directory all return an error; nothing is skipped.
func (l *Lister) listDirs(ctx context.Context, cfg buildConfig, flags, patterns []string) ([]string, error) {
	args := []string{"list", "-tags", cfg.tags}
	args = append(args, flags...)
	args = append(args, "-f", dirFormat)
	args = append(args, patterns...)

	cmdCtx, cancel := context.WithTimeout(ctx, l.limits.commandTimeout)
	defer cancel()
	out, err := l.runner(cfg.platform).Run(cmdCtx, "go", args...)
	switch {
	case err != nil && cmdCtx.Err() != nil:
		return nil, fmt.Errorf("%w: go %s (%s): %w", ErrTimeout, strings.Join(args, " "), cfg.platform, err)
	case errors.Is(err, cmdrunner.ErrOutputTooLarge):
		return nil, fmt.Errorf("%w: go %s (%s)", ErrGoListTooLarge, strings.Join(args, " "), cfg.platform)
	case err != nil:
		return nil, fmt.Errorf("%w: go %s (%s): %w", ErrGoListFailed, strings.Join(args, " "), cfg.platform, err)
	case len(out) > l.limits.maxOutput:
		return nil, fmt.Errorf("%w: go %s (%s): %d bytes", ErrGoListTooLarge, strings.Join(args, " "), cfg.platform, len(out))
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) > l.limits.maxLines {
		return nil, fmt.Errorf("%w: go %s (%s): %d lines", ErrGoListTooLarge, strings.Join(args, " "), cfg.platform, len(lines))
	}
	dirs := make(map[string]struct{})
	for _, line := range lines {
		if line == "" {
			// go list prints no empty line today; one would carry no package.
			continue
		}
		dir, err := l.relDir(line)
		if err != nil {
			return nil, fmt.Errorf("go %s (%s): %w", strings.Join(args, " "), cfg.platform, err)
		}
		dirs[dir] = struct{}{}
	}
	if len(dirs) == 0 {
		return nil, fmt.Errorf("%w: go %s (%s) printed no directory", ErrGoListFailed, strings.Join(args, " "), cfg.platform)
	}
	return slices.Sorted(maps.Keys(dirs)), nil
}

// relDir turns one printed directory into a directory relative to the root,
// ending in "/".
func (l *Lister) relDir(line string) (string, error) {
	if !filepath.IsAbs(line) {
		return "", fmt.Errorf("%w: %q is not an absolute directory", ErrGoListFailed, line)
	}
	resolved, err := filepath.EvalSymlinks(line)
	if err != nil {
		return "", fmt.Errorf("%w: %q: %w", ErrGoListFailed, line, err)
	}
	if resolved == l.root {
		// A package at the root cannot be written as a directory line.
		return "", fmt.Errorf("%w: %q is a package at the repository root", ErrGoListFailed, line)
	}
	rel, ok := strings.CutPrefix(resolved, l.root+string(filepath.Separator))
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrGoListOutside, line)
	}
	dir := filepath.ToSlash(rel) + "/"
	if err := checkDir(dir); err != nil {
		return "", fmt.Errorf("%w: %w", ErrGoListFailed, err)
	}
	return dir, nil
}
