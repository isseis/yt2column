package iconpng

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

var (
	releaseGround = [3]uint8{0x1A, 0x5F, 0xC8}
	devGround     = [3]uint8{0xB4, 0x53, 0x09}
)

// call is one recorded Chrome launch.
type call struct {
	name     string
	args     []string
	deadline bool
}

// fakeRunner stands in for Chrome: it records each launch and lets the test
// decide what it writes at the --screenshot path.
type fakeRunner struct {
	opts  cmdrunner.Options
	calls []call
	// render returns the bytes to write at the screenshot path (nil writes
	// nothing) or an error for the launch; n counts launches from 0.
	render func(n int, j launch) ([]byte, error)
	// beforeFirst runs at the start of the first launch.
	beforeFirst func()
	// atCall runs during the launch with its directory listing source.
	atCall func(opts cmdrunner.Options)
}

// launch is what a test needs to know about the launch being served.
type launch struct {
	variant string
	size    int
	page    string
	args    []string
}

func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	n := len(f.calls)
	_, hasDeadline := ctx.Deadline()
	f.calls = append(f.calls, call{name: name, args: slices.Clone(args), deadline: hasDeadline})
	if n == 0 && f.beforeFirst != nil {
		f.beforeFirst()
	}
	if f.atCall != nil {
		f.atCall(f.opts)
	}
	l := parseLaunch(args)
	data, err := f.render(n, l)
	if err != nil {
		return nil, err
	}
	if data != nil {
		out := argValue(args, "--screenshot=")
		if werr := os.WriteFile(out, data, 0o600); werr != nil {
			return nil, werr
		}
	}
	return nil, nil
}

func argValue(args []string, prefix string) string {
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, prefix); ok {
			return v
		}
	}
	return ""
}

func parseLaunch(args []string) launch {
	u, _ := url.Parse(args[len(args)-1])
	base := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(u.Path), "page-"), ".html")
	variant, sizeText, _ := strings.Cut(base, "-")
	size := 0
	for _, r := range sizeText {
		size = size*10 + int(r-'0')
	}
	return launch{variant: variant, size: size, page: u.Path, args: args}
}

func groundFor(variant string) [3]uint8 {
	if variant == "dev" {
		return devGround
	}
	return releaseGround
}

// goodPNG draws a valid rendering: opaque ground everywhere except the four
// corner pixels and, for 128x128, the padding band.
func goodPNG(size int, ground [3]uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			corner := (x == 0 || x == size-1) && (y == 0 || y == size-1)
			band := size == 128 && (x < 16 || x >= 112 || y < 16 || y >= 112)
			if corner || band {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{ground[0], ground[1], ground[2], 255})
		}
	}
	return img
}

func encode(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func goodRender(t *testing.T) func(int, launch) ([]byte, error) {
	return func(_ int, l launch) ([]byte, error) {
		return encode(t, goodPNG(l.size, groundFor(l.variant))), nil
	}
}

// repo is a temporary repository root holding the two source SVGs.
type repo struct {
	t      *testing.T
	root   string
	chrome string
}

const (
	releaseSVG = "<svg id=\"release\" xmlns=\"http://www.w3.org/2000/svg\"/>\n"
	devSVG     = "<svg id=\"dev\" xmlns=\"http://www.w3.org/2000/svg\"/>\n"
)

func newRepo(t *testing.T) *repo {
	t.Helper()
	// Keep the tool's temporary directory inside the test's own tree so a
	// leftover is visible and nothing touches the real temporary directory.
	t.Setenv("TMPDIR", t.TempDir())
	r := &repo{t: t, root: t.TempDir(), chrome: filepath.Join(t.TempDir(), "chrome-headless-shell")}
	r.write("extension/icons/release.svg", releaseSVG)
	r.write("extension/icons/dev.svg", devSVG)
	return r
}

func (r *repo) write(rel, content string) {
	r.t.Helper()
	p := filepath.Join(r.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

// snapshot returns every file under the root with its content.
func (r *repo) snapshot() map[string]string {
	r.t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(r.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, rerr := os.ReadFile(p)
		rel, _ := filepath.Rel(r.root, p)
		out[filepath.ToSlash(rel)] = string(data)
		return rerr
	})
	if err != nil {
		r.t.Fatal(err)
	}
	return out
}

func (r *repo) run(ctx context.Context, f *fakeRunner, environ []string) error {
	return Run(ctx, Options{
		Root:      r.root,
		Chrome:    r.chrome,
		ParentEnv: environ,
		NewRunner: func(o cmdrunner.Options) cmdrunner.Runner {
			f.opts = o
			return f
		},
	})
}

// assertNoTemp fails when the tool left its temporary directory behind.
func assertNoTemp(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(os.Getenv("TMPDIR"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("temporary directory is not empty: %v", entries)
	}
}

func TestRunWritesPNGsAndRecord(t *testing.T) {
	r := newRepo(t)
	// Old files of the eight known names and an old record must be replaced.
	r.write("extension/static/icons/icon-16.png", "old")
	r.write("extension/icons/SHA256SUMS", "old\n")
	var pageSeen string
	f := &fakeRunner{render: goodRender(t)}
	f.beforeFirst = func() {
		// The developer saves the SVG again while the tool runs: the record and
		// the pages must still come from the one read at the start.
		r.write("extension/icons/release.svg", "<svg id=\"changed\"/>")
	}
	f.atCall = func(cmdrunner.Options) {
		if pageSeen == "" {
			if data, err := os.ReadFile(parseLaunch(f.calls[0].args).page); err == nil {
				pageSeen = string(data)
			}
		}
	}
	if err := r.run(t.Context(), f, nil); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 8 {
		t.Fatalf("Chrome launched %d times, want 8", len(f.calls))
	}
	if !strings.Contains(pageSeen, releaseSVG) {
		t.Errorf("first page does not embed the SVG as it was read at the start: %q", pageSeen)
	}
	snap := r.snapshot()
	record := snap["extension/icons/SHA256SUMS"]
	lines := strings.Split(strings.TrimSuffix(record, "\n"), "\n")
	wantPaths := []string{
		"icons/dev.svg",
		"icons/dev/icon-128.png", "icons/dev/icon-16.png", "icons/dev/icon-32.png", "icons/dev/icon-48.png",
		"icons/release.svg",
		"static/icons/icon-128.png", "static/icons/icon-16.png", "static/icons/icon-32.png", "static/icons/icon-48.png",
	}
	if len(lines) != len(wantPaths) || !strings.HasSuffix(record, "\n") {
		t.Fatalf("record has %d lines, want %d, ending in LF:\n%s", len(lines), len(wantPaths), record)
	}
	lineRE := regexp.MustCompile(`^([0-9a-f]{64})  (\S+)$`)
	for i, line := range lines {
		m := lineRE.FindStringSubmatch(line)
		if m == nil || m[2] != wantPaths[i] {
			t.Fatalf("record line %d = %q, want a hash and %q", i, line, wantPaths[i])
		}
		var content string
		if strings.HasSuffix(m[2], "release.svg") {
			content = releaseSVG // the bytes read at the start, not the later save
		} else {
			content = snap["extension/"+m[2]]
		}
		if m[1] != hashHex([]byte(content)) {
			t.Errorf("record hash of %s does not match the bytes that were read or written", m[2])
		}
	}
	assertNoTemp(t)
	for path := range snap {
		if strings.Contains(path, ".iconpng-") {
			t.Errorf("temporary file left behind: %s", path)
		}
	}
}

func TestRunUsage(t *testing.T) {
	good := func(cmdrunner.Options) cmdrunner.Runner { return &fakeRunner{} }
	abs := t.TempDir()
	for name, opts := range map[string]Options{
		"empty root":      {Root: "", Chrome: abs, NewRunner: good},
		"relative root":   {Root: "repo", Chrome: abs, NewRunner: good},
		"empty chrome":    {Root: abs, Chrome: "", NewRunner: good},
		"relative chrome": {Root: abs, Chrome: "chrome", NewRunner: good},
		"no runner":       {Root: abs, Chrome: abs},
	} {
		t.Run(name, func(t *testing.T) {
			if err := Run(t.Context(), opts); !errors.Is(err, ErrUsage) {
				t.Fatalf("err = %v, want ErrUsage", err)
			}
		})
	}
}

func TestRunMissingSVG(t *testing.T) {
	r := newRepo(t)
	if err := os.Remove(filepath.Join(r.root, "extension/icons/dev.svg")); err != nil {
		t.Fatal(err)
	}
	f := &fakeRunner{render: goodRender(t)}
	if err := r.run(t.Context(), f, nil); !errors.Is(err, ErrPrepare) {
		t.Fatalf("err = %v, want ErrPrepare", err)
	}
	if len(f.calls) != 0 {
		t.Errorf("Chrome was launched %d times", len(f.calls))
	}
}

func TestRunRunnerOptions(t *testing.T) {
	secrets := []string{"ANTHROPIC_API_KEY=sk-secret", "PATH=/usr/bin", "HOME=/home/dev", "TMPDIR=/var/tmp/dev"}
	for name, tc := range map[string]struct {
		environ []string
		want    []string
	}{
		"allowlisted only":     {environ: secrets, want: []string{"HOME=/home/dev", "TMPDIR=/var/tmp/dev"}},
		"none set stays empty": {environ: []string{"ANTHROPIC_API_KEY=sk-secret"}, want: []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			f := &fakeRunner{render: goodRender(t)}
			var dirExisted bool
			f.atCall = func(o cmdrunner.Options) {
				info, err := os.Stat(o.Dir)
				dirExisted = err == nil && info.IsDir()
			}
			if err := r.run(t.Context(), f, tc.environ); err != nil {
				t.Fatal(err)
			}
			o := f.opts
			if o.Env == nil || !slices.Equal(o.Env, tc.want) {
				t.Errorf("Env = %#v, want %#v and never nil", o.Env, tc.want)
			}
			if !o.ProcessGroup || o.GroupStopGrace <= 0 || o.WaitDelay <= 0 || o.MaxOutput <= 0 {
				t.Errorf("options do not bound the process group and output: %+v", o)
			}
			if !dirExisted {
				t.Errorf("Dir %q was not an existing directory during the launch", o.Dir)
			}
			for _, c := range f.calls {
				if c.name != r.chrome {
					t.Errorf("launched %q, want the given Chrome %q", c.name, r.chrome)
				}
				if !c.deadline {
					t.Error("a launch had no time limit")
				}
				for _, prefix := range []string{"--user-data-dir=", "--screenshot="} {
					if p := argValue(c.args, prefix); !strings.HasPrefix(p, o.Dir+string(filepath.Separator)) {
						t.Errorf("%s%s is outside the temporary directory %s", prefix, p, o.Dir)
					}
				}
			}
			outs := map[string]struct{}{}
			for _, c := range f.calls {
				outs[argValue(c.args, "--screenshot=")] = struct{}{}
			}
			if len(outs) != 8 {
				t.Errorf("%d distinct screenshot paths, want 8", len(outs))
			}
		})
	}
}

func TestChromeArgsProperties(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		args := chromeArgs(goos, "/tmp/work", 48, "/tmp/work/out.png", "/tmp/work/dir with #space/page-dev-48.html")
		for _, want := range []string{
			"--headless", "--force-device-scale-factor=1", "--window-size=48,48",
			"--default-background-color=00000000", "--hide-scrollbars", "--force-color-profile=srgb",
			"--no-first-run", "--no-default-browser-check", "--disable-extensions", "--disable-sync",
			"--disable-background-networking", "--disable-component-update", "--disable-crash-reporter",
			"--screenshot=/tmp/work/out.png", "--user-data-dir=/tmp/work/profile",
		} {
			if !slices.Contains(args, want) {
				t.Errorf("%s: no %s in %v", goos, want, args)
			}
		}
		if got := slices.Contains(args, "--use-mock-keychain"); got != (goos == "darwin") {
			t.Errorf("%s: mock keychain = %v", goos, got)
		}
		if got := slices.Contains(args, "--password-store=basic"); got != (goos == "linux") {
			t.Errorf("%s: basic password store = %v", goos, got)
		}
		last := args[len(args)-1]
		if last != "file:///tmp/work/dir%20with%20%23space/page-dev-48.html" {
			t.Errorf("%s: URL = %q, want the percent-encoded file URL", goos, last)
		}
	}
}

func TestPageHTML(t *testing.T) {
	svg := []byte("<svg id=\"x\"/>")
	for size, want := range map[int]string{
		16:  "left:0px;top:0px;width:16px;height:16px",
		128: "left:16px;top:16px;width:96px;height:96px",
	} {
		page := string(pageHTML(svg, size))
		if !strings.Contains(page, want) {
			t.Errorf("size %d: page lacks %q", size, want)
		}
		for _, want := range []string{"default-src 'none'", "base-uri 'none'", "form-action 'none'", string(svg)} {
			if !strings.Contains(page, want) {
				t.Errorf("size %d: page lacks %q: %s", size, want, page)
			}
		}
	}
}

// rgbPNG returns an opaque RGB-style PNG: the Go encoder writes a picture
// without transparency as color type 2 (no alpha channel).
func rgbPNG(t *testing.T, size int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	return encode(t, img)
}

func TestRunFailuresWriteNothing(t *testing.T) {
	mutated := func(t *testing.T, mutate func(*image.NRGBA, int)) func(int, launch) ([]byte, error) {
		return func(n int, l launch) ([]byte, error) {
			img := goodPNG(l.size, groundFor(l.variant))
			if n == 3 { // a late launch: earlier launches already passed
				mutate(img, l.size)
			}
			return encode(t, img), nil
		}
	}
	cases := []struct {
		name   string
		render func(*testing.T) func(int, launch) ([]byte, error)
		want   error
	}{
		{"chrome exits non-zero", func(*testing.T) func(int, launch) ([]byte, error) {
			return func(int, launch) ([]byte, error) { return nil, &cmdrunner.ExitError{Code: 1, Stderr: []byte("boom")} }
		}, ErrChrome},
		{"chrome cannot start", func(*testing.T) func(int, launch) ([]byte, error) {
			return func(int, launch) ([]byte, error) { return nil, fs.ErrNotExist }
		}, ErrChrome},
		{"chrome output too large", func(*testing.T) func(int, launch) ([]byte, error) {
			return func(int, launch) ([]byte, error) { return nil, cmdrunner.ErrOutputTooLarge }
		}, ErrChrome},
		{"chrome times out", func(*testing.T) func(int, launch) ([]byte, error) {
			return func(int, launch) ([]byte, error) { return nil, context.DeadlineExceeded }
		}, ErrChrome},
		{"no screenshot file", func(*testing.T) func(int, launch) ([]byte, error) {
			return func(int, launch) ([]byte, error) { return nil, nil }
		}, ErrRender},
		{"not a PNG", func(*testing.T) func(int, launch) ([]byte, error) {
			return func(int, launch) ([]byte, error) { return []byte("not a png"), nil }
		}, ErrRender},
		{"wrong dimensions", func(t *testing.T) func(int, launch) ([]byte, error) {
			return func(n int, l launch) ([]byte, error) {
				if n == 3 {
					return encode(t, goodPNG(l.size*2, groundFor(l.variant))), nil
				}
				return encode(t, goodPNG(l.size, groundFor(l.variant))), nil
			}
		}, ErrRender},
		{"no alpha channel", func(t *testing.T) func(int, launch) ([]byte, error) {
			return func(_ int, l launch) ([]byte, error) { return rgbPNG(t, l.size), nil }
		}, ErrRender},
		{"opaque corner", func(t *testing.T) func(int, launch) ([]byte, error) {
			return mutated(t, func(img *image.NRGBA, size int) { img.SetNRGBA(size-1, 0, color.NRGBA{1, 2, 3, 255}) })
		}, ErrRender},
		{"opaque padding", func(t *testing.T) func(int, launch) ([]byte, error) {
			return func(_ int, l launch) ([]byte, error) {
				img := goodPNG(l.size, groundFor(l.variant))
				if l.size == 128 {
					img.SetNRGBA(64, 5, color.NRGBA{1, 2, 3, 255})
				}
				return encode(t, img), nil
			}
		}, ErrRender},
		{"transparent ground sample", func(t *testing.T) func(int, launch) ([]byte, error) {
			return mutated(t, func(img *image.NRGBA, size int) {
				x, y := groundPixel(size)
				img.SetNRGBA(x, y, color.NRGBA{})
			})
		}, ErrRender},
		{"translucent ground sample of the right colour", func(t *testing.T) func(int, launch) ([]byte, error) {
			return func(_ int, l launch) ([]byte, error) {
				img := goodPNG(l.size, groundFor(l.variant))
				g := groundFor(l.variant)
				x, y := groundPixel(l.size)
				img.SetNRGBA(x, y, color.NRGBA{g[0], g[1], g[2], 254})
				return encode(t, img), nil
			}
		}, ErrRender},
		{"wrong ground colour", func(t *testing.T) func(int, launch) ([]byte, error) {
			return mutated(t, func(img *image.NRGBA, size int) {
				x, y := groundPixel(size)
				img.SetNRGBA(x, y, color.NRGBA{0x20, 0x20, 0x20, 255})
			})
		}, ErrRender},
		{"bytes after IEND", func(t *testing.T) func(int, launch) ([]byte, error) {
			return func(_ int, l launch) ([]byte, error) {
				return append(encode(t, goodPNG(l.size, groundFor(l.variant))), 0), nil
			}
		}, ErrRender},
		{"file over the size limit", func(t *testing.T) func(int, launch) ([]byte, error) {
			return func(_ int, l launch) ([]byte, error) {
				return append(encode(t, goodPNG(l.size, groundFor(l.variant))), make([]byte, l.size*l.size*4+2048)...), nil
			}
		}, ErrRender},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRepo(t)
			r.write("extension/static/icons/icon-16.png", "old release 16")
			r.write("extension/icons/SHA256SUMS", "old record\n")
			before := r.snapshot()
			f := &fakeRunner{render: tc.render(t)}
			err := r.run(t.Context(), f, nil)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if !maps.Equal(before, r.snapshot()) {
				t.Errorf("work tree changed by a failed run:\nbefore %v\nafter  %v", keys(before), keys(r.snapshot()))
			}
			assertNoTemp(t)
		})
	}
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func TestRunChromeErrorCarriesStderrTail(t *testing.T) {
	r := newRepo(t)
	long := strings.Repeat("noise\n", 1000) + "the real reason"
	f := &fakeRunner{render: func(int, launch) ([]byte, error) {
		return nil, &cmdrunner.ExitError{Code: 7, Stderr: []byte(long)}
	}}
	err := r.run(t.Context(), f, nil)
	if !errors.Is(err, ErrChrome) {
		t.Fatalf("err = %v", err)
	}
	// The wording here is the contract: the developer reads the reason and the
	// Chrome path from this message.
	msg := err.Error()
	for _, want := range []string{"the real reason", "code 7", r.chrome, "release 16x16"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message lacks %q:\n%s", want, msg)
		}
	}
	if len(msg) > 4000 {
		t.Errorf("message is %d bytes; the stderr tail was not cut", len(msg))
	}
}

func TestRunCancel(t *testing.T) {
	r := newRepo(t)
	before := r.snapshot()
	ctx, cancel := context.WithCancel(t.Context())
	f := &fakeRunner{render: func(n int, l launch) ([]byte, error) {
		if n == 2 {
			cancel()
			return nil, errors.Join(context.Canceled, &cmdrunner.ExitError{Code: -1})
		}
		return encode(t, goodPNG(l.size, groundFor(l.variant))), nil
	}}
	err := r.run(ctx, f, nil)
	if !errors.Is(err, ErrChrome) || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want ErrChrome and context.Canceled", err)
	}
	if len(f.calls) != 3 {
		t.Errorf("%d launches after the cancel, want to stop at 3", len(f.calls))
	}
	if !maps.Equal(before, r.snapshot()) {
		t.Error("work tree changed")
	}
	assertNoTemp(t)
}

func TestRunCancelBeforeWriting(t *testing.T) {
	r := newRepo(t)
	before := r.snapshot()
	ctx, cancel := context.WithCancel(t.Context())
	f := &fakeRunner{render: func(n int, l launch) ([]byte, error) {
		if n == 7 {
			cancel() // the last launch succeeds; the cancel comes after it
		}
		return encode(t, goodPNG(l.size, groundFor(l.variant))), nil
	}}
	if err := r.run(ctx, f, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if !maps.Equal(before, r.snapshot()) {
		t.Error("work tree changed")
	}
	assertNoTemp(t)
}

func TestRunStrayFilesStopBeforeChrome(t *testing.T) {
	for _, stray := range []string{
		"extension/static/icons/icon-64.png",
		"extension/static/icons/ICON-64.PNG", // the extension check ignores letter case
		"extension/icons/dev/old.png",
		"extension/icons/extra.svg",
		"extension/static/icons/.iconpng-12345.png", // the tool's own leftover
	} {
		t.Run(stray, func(t *testing.T) {
			r := newRepo(t)
			r.write(stray, "x")
			before := r.snapshot()
			f := &fakeRunner{render: goodRender(t)}
			err := r.run(t.Context(), f, nil)
			if !errors.Is(err, ErrPrepare) {
				t.Fatalf("err = %v, want ErrPrepare", err)
			}
			if len(f.calls) != 0 {
				t.Errorf("Chrome launched %d times", len(f.calls))
			}
			// The message names the file: the developer must remove it by hand.
			if !strings.Contains(err.Error(), strings.TrimPrefix(stray, "extension/")) {
				t.Errorf("message does not name %s: %v", stray, err)
			}
			if !maps.Equal(before, r.snapshot()) {
				t.Error("the tool changed or deleted a file")
			}
		})
	}
}

func TestRunRefusesLinkedIconDirectory(t *testing.T) {
	for _, dir := range []string{"extension", "extension/static", "extension/icons", "extension/static/icons", "extension/icons/dev"} {
		t.Run(dir, func(t *testing.T) {
			r := newRepo(t)
			outside := t.TempDir()
			link := filepath.Join(r.root, filepath.FromSlash(dir))
			if _, err := os.Lstat(link); err == nil {
				// A directory the repository already has moves outside and
				// is linked back, so the source SVGs stay readable.
				if err := os.Rename(link, filepath.Join(outside, "moved")); err != nil {
					t.Fatal(err)
				}
				outside = filepath.Join(outside, "moved")
			} else if err := os.MkdirAll(filepath.Dir(link), 0o750); err != nil {
				t.Fatal(err)
			}
			before, _ := os.ReadDir(outside)
			if err := os.Symlink(outside, link); err != nil {
				t.Skipf("symbolic links are not available: %v", err)
			}
			f := &fakeRunner{render: goodRender(t)}
			if err := r.run(t.Context(), f, nil); !errors.Is(err, ErrPrepare) {
				t.Fatalf("err = %v, want ErrPrepare", err)
			}
			if len(f.calls) != 0 {
				t.Errorf("Chrome launched %d times", len(f.calls))
			}
			if after, _ := os.ReadDir(outside); len(after) != len(before) {
				t.Errorf("the tool changed the linked directory: %d entries, was %d", len(after), len(before))
			}
		})
	}
}

func TestRunStagingFailureReplacesNothing(t *testing.T) {
	if os.Geteuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("directory permissions do not stop root")
	}
	r := newRepo(t)
	r.write("extension/icons/dev/placeholder.txt", "keep")
	dir := filepath.Join(r.root, "extension/static/icons")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // the test makes the directory unwritable on purpose
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o750) }) //nolint:gosec // restore so TempDir cleanup can remove it
	before := r.snapshot()
	f := &fakeRunner{render: goodRender(t)}
	err := r.run(t.Context(), f, nil)
	if !errors.Is(err, ErrWrite) {
		t.Fatalf("err = %v, want ErrWrite", err)
	}
	if !maps.Equal(before, r.snapshot()) {
		t.Errorf("a staged file was left or replaced:\n%v", keys(r.snapshot()))
	}
	assertNoTemp(t)
}

func TestRunRenameFailureReportsReplacedFiles(t *testing.T) {
	r := newRepo(t)
	// A directory where the record goes makes the last rename fail, after the
	// eight PNGs were replaced.
	if err := os.MkdirAll(filepath.Join(r.root, "extension/icons/SHA256SUMS/keep"), 0o750); err != nil {
		t.Fatal(err)
	}
	f := &fakeRunner{render: goodRender(t)}
	err := r.run(t.Context(), f, nil)
	if !errors.Is(err, ErrWrite) {
		t.Fatalf("err = %v, want ErrWrite", err)
	}
	// The report's wording is the contract: it tells the developer what to check.
	msg := err.Error()
	for _, want := range []string{"replaced: icons/dev/icon-128.png", "static/icons/icon-48.png", "not replaced: icons/SHA256SUMS"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message lacks %q:\n%s", want, msg)
		}
	}
	for path := range r.snapshot() {
		if strings.Contains(path, ".iconpng-") {
			t.Errorf("temporary file left behind: %s", path)
		}
	}
	assertNoTemp(t)
}

// The sample pixel is pinned by literal coordinates, not by groundPixel, so a
// wrong mapping cannot agree with itself: the viewBox point (76, 28) at each
// size, with the 128x128 icon drawn 96x96 at offset 16.
func TestGroundPixelCoordinates(t *testing.T) {
	for size, want := range map[int][2]int{16: {9, 3}, 32: {19, 7}, 48: {28, 10}, 128: {73, 37}} {
		x, y := groundPixel(size)
		if x != want[0] || y != want[1] {
			t.Errorf("size %d: pixel (%d,%d), want (%d,%d)", size, x, y, want[0], want[1])
		}
	}
}

// Only the pixel at the sample point decides: a picture right everywhere but
// there is refused, and a picture wrong only next to it is accepted. The
// colour tolerance is 3 per channel.
func TestVerifyRenderingSamplePixel(t *testing.T) {
	const size = 16
	px, py := groundPixel(size)
	paint := func(x, y int, c color.NRGBA) []byte {
		img := goodPNG(size, releaseGround)
		img.SetNRGBA(x, y, c)
		return encode(t, img)
	}
	off := func(d uint8) color.NRGBA {
		return color.NRGBA{releaseGround[0] + d, releaseGround[1], releaseGround[2], 255}
	}
	below := func(d uint8) color.NRGBA {
		return color.NRGBA{releaseGround[0] - d, releaseGround[1], releaseGround[2], 255}
	}
	for name, tc := range map[string]struct {
		data   []byte
		wantOK bool
	}{
		"wrong at the sample":        {paint(px, py, color.NRGBA{0, 0, 0, 255}), false},
		"wrong beside the sample":    {paint(px+1, py, color.NRGBA{0, 0, 0, 255}), true},
		"3 off is within tolerance":  {paint(px, py, off(3)), true},
		"4 off is outside tolerance": {paint(px, py, off(4)), false},
		"3 below is within":          {paint(px, py, below(3)), true},
		"4 below is outside":         {paint(px, py, below(4)), false},
	} {
		t.Run(name, func(t *testing.T) {
			err := verifyRendering(tc.data, size, releaseGround)
			if (err == nil) != tc.wantOK {
				t.Errorf("verifyRendering error = %v, want success %v", err, tc.wantOK)
			}
		})
	}
}

// A relative TMPDIR makes MkdirTemp return a relative path; Chrome would
// resolve it against its working directory, the same directory, again.
func TestRunUsesAbsoluteTemporaryPaths(t *testing.T) {
	r := newRepo(t)
	t.Chdir(t.TempDir())
	if err := os.Mkdir("rel", 0o750); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", "rel")
	f := &fakeRunner{render: goodRender(t)}
	if err := r.run(t.Context(), f, nil); err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(f.opts.Dir) {
		t.Errorf("Dir = %q, want an absolute path", f.opts.Dir)
	}
	for _, c := range f.calls {
		for _, prefix := range []string{"--user-data-dir=", "--screenshot="} {
			if p := argValue(c.args, prefix); !filepath.IsAbs(p) {
				t.Errorf("%s%s is not absolute", prefix, p)
			}
		}
		if u := c.args[len(c.args)-1]; !strings.HasPrefix(u, "file:///") {
			t.Errorf("page URL %q does not name a local path", u)
		}
	}
}

// A timeout and the output cap keep their sentinel, so they can be told from
// a Chrome that could not start.
func TestRunChromeFailureKeepsCause(t *testing.T) {
	for name, tc := range map[string]struct {
		cause error
		other error
	}{
		"timeout":    {context.DeadlineExceeded, cmdrunner.ErrOutputTooLarge},
		"output cap": {cmdrunner.ErrOutputTooLarge, context.DeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeRunner{render: func(int, launch) ([]byte, error) { return nil, tc.cause }}
			err := newRepo(t).run(t.Context(), f, nil)
			if !errors.Is(err, ErrChrome) || !errors.Is(err, tc.cause) || errors.Is(err, tc.other) {
				t.Errorf("err = %v, want ErrChrome carrying only %v", err, tc.cause)
			}
		})
	}
	f := &fakeRunner{render: func(int, launch) ([]byte, error) { return nil, fs.ErrNotExist }}
	err := newRepo(t).run(t.Context(), f, nil)
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, cmdrunner.ErrOutputTooLarge) {
		t.Errorf("a failed start is reported as a timeout or the output cap: %v", err)
	}
}

// readRendering refuses what is not a regular file at the path, so a link
// cannot make the tool read a file elsewhere.
func TestReadRenderingRefusesLink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.png")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.png")
	if err := os.WriteFile(out, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readRendering(out, 16); err != nil {
		t.Fatalf("a regular file is refused: %v", err)
	}
	if err := os.Remove(out); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, out); err != nil {
		t.Skipf("symbolic links are not available: %v", err)
	}
	if _, err := readRendering(out, 16); !errors.Is(err, errCheck) {
		t.Errorf("err = %v, want errCheck for a link", err)
	}
}
