package iconpng

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// stderrTail is how much of Chrome's standard error an error message keeps:
// Chrome logs a lot, and the reason must not be buried in it.
const stderrTail = 2048

// framePad is the transparent padding of the 128x128 icon on each side: the
// Chrome Web Store wants the picture at 96x96 with 16 pixels of padding.
const (
	paddedSize = 128
	framePad   = 16
	padSides   = 2

	// rawBytesPerPixel and sizeMargin give the screenshot size limit: the
	// raw RGBA data of the picture plus a margin.
	rawBytesPerPixel = 4
	sizeMargin       = 1024
)

// renderOne starts Chrome once to draw one SVG at one size and returns the
// PNG it wrote, after checking it.
//
// Contract: every launch gets its own new page and screenshot path inside
// tmp, runs under chromeTimeout, and is stopped (with its process group) when
// ctx is done.
func renderOne(ctx context.Context, runner cmdrunner.Runner, chrome, tmp string, j job, svg []byte) ([]byte, error) {
	tag := fmt.Sprintf("%s-%d", j.v.name, j.size)
	page := filepath.Join(tmp, "page-"+tag+".html")
	out := filepath.Join(tmp, "out-"+tag+".png")
	if err := os.WriteFile(page, pageHTML(svg, j.size), 0o600); err != nil {
		return nil, fmt.Errorf("%w: %s: writing the page: %w", ErrPrepare, j, err)
	}
	launchCtx, cancel := context.WithTimeout(ctx, chromeTimeout)
	defer cancel()
	_, err := runner.Run(launchCtx, chrome, chromeArgs(runtime.GOOS, tmp, j.size, out, page)...)
	if err != nil {
		return nil, chromeFailure(ctx, chrome, j, err)
	}
	data, err := readRendering(out, j.size)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrRender, j, err)
	}
	if err := verifyRendering(data, j.size, j.v.ground); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrRender, j, err)
	}
	return data, nil
}

// chromeFailure turns a failed launch into an ErrChrome with the reason on
// the first line and the tail of Chrome's standard error after it.
func chromeFailure(ctx context.Context, chrome string, j job, err error) error {
	var reason string
	// cause is the sentinel behind the reason, kept so a caller can tell a
	// timeout and the output cap from a failed start. The error itself is not
	// joined: for an exit it repeats the whole standard error.
	var cause error
	switch {
	case ctx.Err() != nil:
		reason = "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		reason = fmt.Sprintf("timed out after %s", chromeTimeout)
		cause = context.DeadlineExceeded
	case errors.Is(err, cmdrunner.ErrOutputTooLarge):
		reason = "output exceeded the cap"
		cause = cmdrunner.ErrOutputTooLarge
	default:
		reason = "could not run"
		if exitErr, ok := errors.AsType[*cmdrunner.ExitError](err); ok {
			reason = fmt.Sprintf("exited with code %d", exitErr.Code)
		}
	}
	msg := fmt.Errorf("%w: %s: %s (chrome %q; point CHROME at a chrome-headless-shell binary: make icons CHROME=<absolute path>)",
		ErrChrome, j, reason, chrome)
	if exitErr, ok := errors.AsType[*cmdrunner.ExitError](err); ok {
		if tail := tailOf(exitErr.Stderr); tail != "" {
			msg = fmt.Errorf("%w\nchrome stderr (tail):\n%s", msg, tail)
		}
	}
	if ctx.Err() != nil {
		return errors.Join(msg, ctx.Err())
	}
	return errors.Join(msg, cause)
}

// tailOf returns the last stderrTail bytes of b, trimmed.
func tailOf(b []byte) string {
	if len(b) > stderrTail {
		b = b[len(b)-stderrTail:]
	}
	return string(bytes.TrimSpace(b))
}

// readRendering reads Chrome's output file, refusing a file that does not
// exist or is larger than the raw RGBA data of the picture plus a margin.
func readRendering(path string, size int) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("chrome wrote no screenshot: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: the screenshot is not a regular file", errCheck)
	}
	limit := int64(size)*int64(size)*rawBytesPerPixel + sizeMargin
	if info.Size() > limit {
		return nil, fmt.Errorf("%w: screenshot is %d bytes, over the limit %d", errCheck, info.Size(), limit)
	}
	f, err := os.Open(path) //nolint:gosec // a path the tool itself chose inside its temporary directory
	if err != nil {
		return nil, fmt.Errorf("reading the screenshot: %w", err)
	}
	defer f.Close() //nolint:errcheck // read-only file
	// Read one byte past the limit, so a file that grew after the check is
	// refused instead of read whole.
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fmt.Errorf("reading the screenshot: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: screenshot is over the limit %d", errCheck, limit)
	}
	return data, nil
}

// layout returns the side of the square the SVG is drawn in and its offset
// from the top and left edges: the 128x128 icon is drawn 96x96 inside its
// padding, every other size fills the whole picture.
func layout(size int) (drawn, offset int) {
	if size == paddedSize {
		return paddedSize - padSides*framePad, framePad
	}
	return size, 0
}

// pageHTML builds the page Chrome draws: the SVG inline, on a transparent
// background, under a policy that allows neither scripts nor external loads
// (only the page's own inline style). The 128x128 icon is drawn 96x96 at an
// offset of framePad; every other size fills the whole picture.
func pageHTML(svg []byte, size int) []byte {
	drawn, offset := layout(size)
	var b bytes.Buffer
	fmt.Fprintf(&b, `<!doctype html><html><head><meta charset="utf-8">`+
		`<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">`+
		`<style>html,body{margin:0;padding:0;background:transparent;overflow:hidden}`+
		`svg{position:absolute;left:%dpx;top:%dpx;width:%dpx;height:%dpx}</style></head><body>`,
		offset, offset, drawn, drawn)
	b.Write(svg)
	b.WriteString("</body></html>\n")
	return b.Bytes()
}

// chromeArgs builds the command line of one launch. The properties it
// carries: headless at device scale 1 with the window the size of the
// picture; a transparent background without scrollbars; the sRGB colour
// profile; a throwaway profile with no first-run screens, default-browser
// check, extensions, or sync; no background networking, component updates, or
// crash reporting; and no use of the OS credential store. chrome-headless-shell
// links only part of the browser layer, so it may ignore some of these
// switches (the browser-layer ones); they are harmless there, and the absence
// of an updater is a property of the binary, not of the switches.
func chromeArgs(goos, tmp string, size int, out, page string) []string {
	args := []string{
		"--headless",
		"--force-device-scale-factor=1",
		fmt.Sprintf("--window-size=%d,%d", size, size),
		"--screenshot=" + out,
		"--default-background-color=00000000",
		"--hide-scrollbars",
		"--force-color-profile=srgb",
		"--user-data-dir=" + filepath.Join(tmp, "profile"),
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
		"--disable-sync",
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-crash-reporter",
	}
	args = append(args, credentialStoreArgs(goos)...)
	u := url.URL{Scheme: "file", Path: page}
	return append(args, u.String())
}

// credentialStoreArgs keeps Chrome from touching the OS secret store: the
// mock keychain on macOS and the basic password store on Linux.
func credentialStoreArgs(goos string) []string {
	switch goos {
	case "darwin":
		return []string{"--use-mock-keychain"}
	case "linux":
		return []string{"--password-store=basic"}
	default:
		return nil
	}
}
