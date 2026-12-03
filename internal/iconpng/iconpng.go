// Package iconpng renders the extension's icon PNGs from their source SVGs
// with a headless Chrome and rewrites the hash record.
//
// The tool starts Chrome for Testing's chrome-headless-shell, which has no
// updater, on a temporary profile with a minimal environment. It checks every
// rendering before it writes anything: the PNGs and the record are replaced
// only when all eight renderings passed, so a failed run leaves the work tree
// as it was.
package iconpng

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

var (
	// ErrUsage reports a missing, empty, or relative --root or --chrome.
	ErrUsage = errors.New("usage")
	// ErrPrepare reports that reading a source SVG or making the temporary
	// directory failed, that the icon directories hold an .svg or .png file
	// other than the eight PNGs the tool writes and the two source SVGs, or
	// that the extension directory, its static directory, or an icon
	// directory is a link or a file instead of a real directory.
	ErrPrepare = errors.New("prepare failed")
	// ErrChrome reports that Chrome could not start, exited unsuccessfully,
	// or timed out.
	ErrChrome = errors.New("chrome failed")
	// ErrRender reports that Chrome wrote no file, or not a PNG of the
	// expected size, transparency, and ground colour.
	ErrRender = errors.New("unexpected rendering")
	// ErrWrite reports that writing a PNG or the record failed.
	ErrWrite = errors.New("write failed")
)

// Options is what one run needs: the repository root and the Chrome binary,
// both absolute paths, the environment the run starts from (ParentEnv), and the factory
// that makes the runner Chrome is started with. Run builds the runner's
// options itself (the environment allowlist, the process group, the output
// cap, and the working directory), so a test can inspect them through the
// factory.
type Options struct {
	Root      string
	Chrome    string
	ParentEnv []string
	NewRunner func(cmdrunner.Options) cmdrunner.Runner
}

// sizes are the icon sizes in pixels, the sizes the manifest declares.
var sizes = []int{16, 32, 48, 128}

// variant is one source SVG and where its four PNGs are written. All paths
// are slash-separated and relative to the extension directory.
type variant struct {
	name string
	// svg is the source SVG.
	svg string
	// pngDir is the directory of the PNGs, named icon-<size>.png.
	pngDir string
	// ground is the colour of the icon's outline fill (the element whose
	// fill the rendering check samples).
	ground [3]uint8
}

// variants lists the release icons and the development icons.
var variants = []variant{
	{name: "release", svg: "icons/release.svg", pngDir: "static/icons", ground: [3]uint8{0x1A, 0x5F, 0xC8}},
	{name: "dev", svg: "icons/dev.svg", pngDir: "icons/dev", ground: [3]uint8{0xB4, 0x53, 0x09}},
}

// scanDirs are the directories (relative to the extension directory) in which
// every .svg and .png file must be one the tool knows.
var scanDirs = []string{"icons", "static/icons"}

const (
	extensionDir = "extension"
	recordFile   = "icons/SHA256SUMS"
	// chromeTimeout bounds one Chrome launch.
	chromeTimeout = 60 * time.Second
	// groupStopGrace is how long Chrome's process group may take to end after
	// SIGTERM before it is killed; waitDelay bounds the wait for its output
	// pipes after the group is killed.
	groupStopGrace = 3 * time.Second
	waitDelay      = 3 * time.Second
	// maxChromeOutput caps each of Chrome's captured standard output and
	// standard error, far above what a screenshot run writes.
	maxChromeOutput = 4 << 20
)

// pngPath returns the slash-separated path, relative to the extension
// directory, of the PNG of variant v at the given size.
func (v variant) pngPath(size int) string {
	return fmt.Sprintf("%s/icon-%d.png", v.pngDir, size)
}

// job is one rendering: a variant at a size.
type job struct {
	v    variant
	size int
}

func (j job) String() string { return fmt.Sprintf("%s %dx%d", j.v.name, j.size, j.size) }

// Run renders every icon, checks each rendering, and only then writes the
// PNGs and the hash record. It stops Chrome and removes its temporary files
// when ctx is canceled.
//
// Contract: nothing in the work tree changes unless all eight renderings
// passed; the temporary directory and every temporary file are removed
// whatever the ending; the source SVGs are read once, and the page Chrome
// draws and the hash in the record come from those same bytes. A cancellation
// is honored until the writing starts; once the nine files are staged, the
// renames finish so the tree holds a consistent set.
func Run(ctx context.Context, opts Options) error {
	if err := validate(opts); err != nil {
		return err
	}
	extDir := filepath.Join(opts.Root, extensionDir)
	svgs := make(map[string][]byte, len(variants))
	for _, v := range variants {
		data, err := os.ReadFile(filepath.Join(extDir, filepath.FromSlash(v.svg))) //nolint:gosec // path built from the validated root and a fixed name
		if err != nil {
			return fmt.Errorf("%w: reading %s: %w", ErrPrepare, v.svg, err)
		}
		svgs[v.name] = data
	}
	if err := checkPlacement(extDir); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "iconpng-")
	if err != nil {
		return fmt.Errorf("%w: making the temporary directory: %w", ErrPrepare, err)
	}
	defer os.RemoveAll(tmp) //nolint:errcheck // best-effort cleanup of the tool's own directory
	// A relative TMPDIR gives a relative path, which Chrome would resolve
	// against its working directory (the same directory) a second time.
	if tmp, err = filepath.Abs(tmp); err != nil {
		return fmt.Errorf("%w: making the temporary directory absolute: %w", ErrPrepare, err)
	}

	runner := opts.NewRunner(cmdrunner.Options{
		MaxOutput:      maxChromeOutput,
		WaitDelay:      waitDelay,
		Dir:            tmp,
		Env:            allowlistEnv(opts.ParentEnv),
		ProcessGroup:   true,
		GroupStopGrace: groupStopGrace,
	})
	rendered := make(map[string][]byte)
	for _, v := range variants {
		for _, size := range sizes {
			j := job{v: v, size: size}
			data, err := renderOne(ctx, runner, opts.Chrome, tmp, j, svgs[v.name])
			if err != nil {
				return err
			}
			rendered[v.pngPath(size)] = data
		}
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("canceled before writing: %w", err)
	}
	return writeAll(extDir, svgs, rendered)
}

// validate checks the arguments: both paths must be absolute, and the
// runner factory must be set.
func validate(opts Options) error {
	switch {
	case opts.Root == "" || !filepath.IsAbs(opts.Root):
		return fmt.Errorf("%w: --root must be an absolute path, got %q", ErrUsage, opts.Root)
	case opts.Chrome == "" || !filepath.IsAbs(opts.Chrome):
		return fmt.Errorf("%w: --chrome must be an absolute path, got %q", ErrUsage, opts.Chrome)
	case opts.NewRunner == nil:
		return fmt.Errorf("%w: no runner factory", ErrUsage)
	}
	return nil
}

// checkPlacement lists the .svg and .png files under the scan directories and
// refuses to run when any is not one of the two source SVGs or eight PNGs.
//
// Contract: it never deletes a stray file. A name alone cannot tell the
// tool's leftover temporary file from a file the developer put there.
func checkPlacement(extDir string) error {
	known := make(map[string]struct{})
	for _, v := range variants {
		known[v.svg] = struct{}{}
		for _, size := range sizes {
			known[v.pngPath(size)] = struct{}{}
		}
	}
	// The directories the tool scans and writes must be real directories: a
	// symbolic link would let the writes land outside the repository.
	// Every directory on the way counts too: Lstat follows a link in a parent
	// component, so a linked "static" would hide the real target of "static/icons".
	for _, dir := range append(slices.Clone(scanDirs), "icons/dev", ".", "static") {
		info, err := os.Lstat(filepath.Join(extDir, filepath.FromSlash(dir)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%w: checking %s: %w", ErrPrepare, dir, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("%w: %s must be a real directory, not a link or a file", ErrPrepare, dir)
		}
	}
	var stray []string
	for _, dir := range scanDirs {
		root := filepath.Join(extDir, filepath.FromSlash(dir))
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if path == root && errors.Is(err, fs.ErrNotExist) {
					return fs.SkipDir
				}
				return err
			}
			if d.IsDir() {
				return nil
			}
			if ext := strings.ToLower(filepath.Ext(path)); ext != ".svg" && ext != ".png" {
				return nil
			}
			rel, relErr := filepath.Rel(extDir, path)
			if relErr != nil {
				return relErr
			}
			if _, ok := known[filepath.ToSlash(rel)]; !ok {
				stray = append(stray, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("%w: listing %s: %w", ErrPrepare, dir, err)
		}
	}
	if len(stray) > 0 {
		slices.Sort(stray)
		return fmt.Errorf("%w: unexpected files under extension/icons or extension/static/icons (remove them and run again): %s",
			ErrPrepare, strings.Join(stray, ", "))
	}
	return nil
}

// allowlistEnv returns the variables of parent that Chrome may see, in a
// fixed order. The result is never nil: a nil Env would mean the whole
// parent environment.
func allowlistEnv(parent []string) []string {
	values := make(map[string]string, len(parent))
	for _, entry := range parent {
		if name, value, ok := strings.Cut(entry, "="); ok {
			values[name] = value
		}
	}
	env := make([]string, 0, len(allowedEnvVars))
	for _, name := range allowedEnvVars {
		if value, ok := values[name]; ok {
			env = append(env, name+"="+value)
		}
	}
	return env
}

// allowedEnvVars are the only variables Chrome receives: HOME so it resolves
// the user directory, TMPDIR for its temporary files.
var allowedEnvVars = []string{"HOME", "TMPDIR"}

// hashHex returns the lowercase hexadecimal SHA-256 of data.
func hashHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
