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
// failure returns an error and leaves no result file of this run, and two
// files that name the same file are refused before anything is written. The lists
// are empty unless res.Reason is ReasonNone, since a failed Classify keeps no
// package directories.
func WriteOutputs(files OutputFiles, res Result) error {
	// The files are compared before the old result is removed, so a list
	// path that is a link to, or another name of, that result still counts.
	same, err := samePaths(files)
	if err := RemoveResult(files.Result); err != nil {
		return err
	}
	if err != nil {
		return err
	}
	if same {
		return errSamePath
	}
	if res.Reason == ReasonUnspecified {
		return errNoReason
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

// RemoveResult removes the result file at path, if any, so a failure that
// follows can leave no result file of an earlier run to be read.
func RemoveResult(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("testsplit: remove the old result file: %w", err)
	}
	return nil
}

// resultContent is the three-line result file.
//
// Contract: a result that is not ReasonNone runs both jobs whatever its Jobs
// say, so a Result built by mistake can never run fewer jobs than its reason
// allows. WriteOutputs refuses a result with no reason before this runs.
func resultContent(res Result) []byte {
	jobs := effectiveJobs(res)
	return fmt.Appendf(nil, "product=%t\ndev=%t\nreason=%s\n", jobs.Product, jobs.Dev, res.Reason)
}

// effectiveJobs returns the jobs res runs: both for any reason other than
// ReasonNone, whatever its Jobs say. The result file and the log both use it,
// so they never disagree.
func effectiveJobs(res Result) Jobs {
	if res.Reason != ReasonNone {
		return Jobs{Product: true, Dev: true}
	}
	return res.Jobs
}

// errSamePath reports two of the three output files at one path.
var errSamePath = errors.New("testsplit: two output files name the same file")

// samePaths reports whether two of the three files are the same: one list
// would overwrite the other, and the run would still end well-formed.
//
// Contract: each path is made absolute and its directory resolved through
// symbolic links, so another spelling or a linked directory is caught; for
// files that exist, os.SameFile also catches a linked file and a hard link. A
// path whose directory cannot be resolved is an error.
func samePaths(files OutputFiles) (bool, error) {
	paths := []string{files.Result, files.PkgDirs, files.DeletedPkgDirs}
	names := make([]string, len(paths))
	infos := make([]os.FileInfo, len(paths))
	for i, p := range paths {
		name, err := canonicalPath(p)
		if err != nil {
			return false, err
		}
		names[i] = name
		if info, err := os.Stat(name); err == nil {
			infos[i] = info
		}
	}
	for i := range paths {
		for j := i + 1; j < len(paths); j++ {
			if names[i] == names[j] || (infos[i] != nil && infos[j] != nil && os.SameFile(infos[i], infos[j])) {
				return true, nil
			}
		}
	}
	return false, nil
}

// canonicalPath returns path made absolute, with the symbolic links of its
// directory resolved. A link in the last element is left to os.SameFile: a
// link to an existing file is caught there, and a rename over a dangling link
// replaces the link, not its target.
func canonicalPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("testsplit: output path: %w", err)
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", fmt.Errorf("testsplit: output path: %w", err)
	}
	return filepath.Join(dir, filepath.Base(abs)), nil
}

// errNoReason reports a Result that carries no reason, which Classify never
// returns.
var errNoReason = errors.New("testsplit: the result has no reason")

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
	jobs := effectiveJobs(res)
	lines := []string{
		fmt.Sprintf("testsplit: product=%t dev=%t reason=%s", jobs.Product, jobs.Dev, res.Reason),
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
