package testsplit

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

// OutputFiles names the three files classify writes.
type OutputFiles struct {
	Result         string
	PkgDirs        string
	DeletedPkgDirs string
}

// WriteOutputs writes res to the three files: the HEAD package directory
// list, the deleted one, and last the result.
//
// Contract: the result file is removed first and written last, each file
// through a temporary file in its own directory that is renamed into place,
// so a well-formed result file means both lists were written in full. Any
// failure returns an error and leaves no result file of this run. The lists
// are empty unless res.Reason is ReasonNone, since a failed Classify keeps no
// package directories.
func WriteOutputs(files OutputFiles, res Result) error {
	if err := os.Remove(files.Result); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("testsplit: remove the old result file: %w", err)
	}
	for _, f := range []struct {
		path string
		data []byte
	}{
		{files.PkgDirs, res.dirs.MarshalHead()},
		{files.DeletedPkgDirs, res.dirs.MarshalDeleted()},
		{files.Result, resultContent(res)},
	} {
		if err := writeFileAtomic(f.path, f.data); err != nil {
			return err
		}
	}
	return nil
}

// resultContent is the three-line result file.
func resultContent(res Result) []byte {
	return fmt.Appendf(nil, "product=%t\ndev=%t\nreason=%s\n", res.Jobs.Product, res.Jobs.Dev, res.Reason)
}

// writeFileAtomic writes data to a new temporary file in path's directory
// and renames it to path; on failure the temporary file is removed.
func writeFileAtomic(path string, data []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("testsplit: write %s: %w", filepath.Base(path), err)
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("testsplit: write %s: %w", filepath.Base(path), err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("testsplit: write %s: %w", filepath.Base(path), err)
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("testsplit: write %s: %w", filepath.Base(path), err)
	}
	return nil
}

// maxLogPaths bounds the per-path lines of the log.
const maxLogPaths = 1000

// WriteLog writes the classification log.
//
// Contract: line 1 is the result and its reason; lines 2 and 3 name, for the
// product and the development job in turn, the first path that set it (or
// why it is set or not); then, on a failure, one line with the quoted head
// of the failure's detail; then one line per path up to maxLogPaths, and one
// line with the count of the paths not shown. Every path and directory is
// written with %q, so a control byte cannot break a line and a path cannot
// start a line with "::" (a GitHub Actions workflow command).
func WriteLog(w io.Writer, res Result) error {
	lines := []string{
		fmt.Sprintf("testsplit: product=%t dev=%t reason=%s", res.Jobs.Product, res.Jobs.Dev, res.Reason),
		firstSetLine(res, "product", func(j Jobs) bool { return j.Product }),
		firstSetLine(res, "dev", func(j Jobs) bool { return j.Dev }),
	}
	if res.detail != "" {
		lines = append(lines, "testsplit: detail "+res.detail)
	}
	for i, d := range res.Decisions {
		if i == maxLogPaths {
			lines = append(lines, "testsplit: "+strconv.Itoa(len(res.Decisions)-maxLogPaths)+" more paths not shown")
			break
		}
		lines = append(lines, fmt.Sprintf("testsplit: path %q %s product=%t dev=%t", d.Path, ruleAndDir(d), d.Jobs.Product, d.Jobs.Dev))
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}

// firstSetLine says which path first set one job.
func firstSetLine(res Result, job string, set func(Jobs) bool) string {
	if res.Reason != ReasonNone {
		return fmt.Sprintf("testsplit: %s set by reason %s", job, res.Reason)
	}
	for _, d := range res.Decisions {
		if set(d.Jobs) {
			return fmt.Sprintf("testsplit: %s first set by %q %s", job, d.Path, ruleAndDir(d))
		}
	}
	return fmt.Sprintf("testsplit: %s set by no path", job)
}

// ruleAndDir writes a decision's rule and, for R3 and R4, its directory.
func ruleAndDir(d Decision) string {
	if d.Dir == "" {
		return "rule=" + d.Rule.String()
	}
	return fmt.Sprintf("rule=%s dir=%q", d.Rule, d.Dir)
}
