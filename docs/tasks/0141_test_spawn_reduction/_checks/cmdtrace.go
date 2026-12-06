// Temporary script of task 0141: command wrapper and trace comparator for
// verifying that a tool commit keeps the sequence of write and network
// commands and the resulting git repository state unchanged (02_architecture.md
// section 3.4.4).
//
// Subcommands (invoked by cmdtrace.sh):
//
//	cmdtrace wrap -log <file> -real-git <path> -real-gh <path> -root <dir> -tmpdir <dir> -path <PATH> -tool <git|gh> -- [args...]
//	cmdtrace compare <base1.jsonl> <base2.jsonl> <after.jsonl>
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

var (
	hex40RE     = regexp.MustCompile(`\b[0-9a-f]{40}\b`)
	hex12RE     = regexp.MustCompile(`\b[0-9a-f]{12}\b`)
	stashHexRE  = regexp.MustCompile(`(?m)^((?:WIP|index) on [^:\n]+: )[0-9a-f]{7,40}\b`)
	oidTokenRE  = regexp.MustCompile(`\b[0-9a-f]{40}\b|\b[0-9a-f]{12}\b`)
	tmpDigitsRE = regexp.MustCompile(`([A-Za-z_-])[0-9]{6,}(/|$)`)
)

type traceRecord struct {
	Tool         string   `json:"tool"`
	Cwd          string   `json:"cwd"`
	Args         []string `json:"args"`
	ExitCode     int      `json:"exit_code"`
	StateHash    string   `json:"state_hash"`
	PushedCommit string   `json:"pushed_commit,omitempty"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "cmdtrace: FAIL: usage: cmdtrace wrap|compare ...")
		os.Exit(1)
	}
	switch os.Args[1] {
	case "wrap":
		os.Exit(runWrap(os.Args[2:]))
	case "compare":
		if err := runCompare(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "cmdtrace: FAIL:", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "cmdtrace: FAIL: unknown subcommand %q\n", os.Args[1])
		os.Exit(1)
	}
}

func runWrap(args []string) int {
	fs := flag.NewFlagSet("wrap", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	logPath := fs.String("log", "", "trace log path")
	realGit := fs.String("real-git", "", "real git binary path")
	realGH := fs.String("real-gh", "", "real gh binary path")
	repoRoot := fs.String("root", "", "checkout root directory")
	tmpDir := fs.String("tmpdir", "", "run TMPDIR directory")
	cleanPath := fs.String("path", "", "clean PATH for inspection git calls")
	tool := fs.String("tool", "", "wrapped tool name (git or gh)")
	if err := fs.Parse(args); err != nil {
		return 127
	}
	toolArgs := fs.Args()

	var realBin string
	switch *tool {
	case "git":
		realBin = *realGit
	case "gh":
		realBin = *realGH
	default:
		fmt.Fprintf(os.Stderr, "cmdtrace wrap: unsupported tool %q\n", *tool)
		return 127
	}
	if realBin == "" {
		fmt.Fprintf(os.Stderr, "cmdtrace wrap: missing real binary path for %s\n", *tool)
		return 127
	}

	cmd := exec.Command(realBin, toolArgs...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			exitCode = exitErr.ExitCode()
		} else {
			fmt.Fprintf(os.Stderr, "cmdtrace wrap: exec %s failed: %v\n", *tool, err)
			return 127
		}
	}

	if *tool == "git" && isReadOnlyGit(toolArgs) {
		return exitCode
	}

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "cmdtrace wrap: getwd failed: %v\n", err)
		return 127
	}
	effDir := effectiveDir(cwd, *tool, toolArgs)
	stateHash := ""
	pushedCommit := ""
	if *tool == "git" && *realGit != "" {
		var serr error
		stateHash, serr = captureRepoState(*realGit, *cleanPath, effDir)
		if serr != nil {
			fmt.Fprintf(os.Stderr, "cmdtrace wrap: capture state failed: %v\n", serr)
			return 127
		}
		sub, subArgs := parseGitSubcommand(toolArgs)
		if sub == "push" {
			pushedCommit = capturePushedCommit(*realGit, *cleanPath, effDir, subArgs)
		}
	}

	normCwd := normalizePath(effDir, *repoRoot, *tmpDir)
	normArgs := make([]string, len(toolArgs))
	for i, a := range toolArgs {
		normArgs[i] = normalizePath(a, *repoRoot, *tmpDir)
	}
	rec := traceRecord{
		Tool:         *tool,
		Cwd:          normCwd,
		Args:         normArgs,
		ExitCode:     exitCode,
		StateHash:    stateHash,
		PushedCommit: pushedCommit,
	}
	if err := appendRecord(*logPath, rec); err != nil {
		fmt.Fprintf(os.Stderr, "cmdtrace wrap: log write failed: %v\n", err)
		return 127
	}
	return exitCode
}

func appendRecord(logPath string, rec traceRecord) error {
	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	_, err = f.Write(line)
	return err
}

// parseGitSubcommand returns the git subcommand name and the arguments after it.
func parseGitSubcommand(args []string) (string, []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "-C", "-c", "--git-dir", "--work-tree", "--namespace", "--config-env", "--exec-path":
			i++
		default:
			if strings.HasPrefix(a, "-") {
				continue
			}
			return a, args[i+1:]
		}
	}
	return "", nil
}

// isReadOnlyGit matches the read-only git commands listed in 02_architecture.md
// section 3.4.4. Anything outside that list is treated as a write or network
// command and recorded.
func isReadOnlyGit(args []string) bool {
	sub, subArgs := parseGitSubcommand(args)
	switch sub {
	case "rev-parse", "cat-file", "ls-files", "ls-tree", "diff", "diff-tree",
		"merge-base", "rev-list", "for-each-ref", "show-ref",
		"check-attr", "check-ref-format", "status", "grep", "log":
		return true
	case "merge-file":
		return slices.Contains(subArgs, "-p") || slices.Contains(subArgs, "--stdout")
	case "config":
		for _, a := range subArgs {
			if a == "--get" || a == "--list" || a == "-l" {
				return true
			}
		}
		return false
	case "symbolic-ref":
		// Read form has no -d/--delete and at most 1 positional argument.
		posCount := 0
		afterDash := false
		for _, a := range subArgs {
			if !afterDash && a == "--" {
				afterDash = true
				continue
			}
			if !afterDash && strings.HasPrefix(a, "-") {
				if a == "-d" || a == "--delete" || a == "-m" {
					return false
				}
				continue
			}
			posCount++
		}
		return posCount == 1
	default:
		return false
	}
}

func effectiveDir(cwd, tool string, args []string) string {
	dir := cwd
	if tool == "git" {
		for i := 0; i < len(args); i++ {
			a := args[i]
			if a == "-C" && i+1 < len(args) {
				next := args[i+1]
				if filepath.IsAbs(next) {
					dir = next
				} else {
					dir = filepath.Join(dir, next)
				}
				i++
				continue
			}
			if a == "-c" || a == "--git-dir" || a == "--work-tree" || a == "--namespace" || a == "--config-env" {
				i++
				continue
			}
			if !strings.HasPrefix(a, "-") {
				break
			}
		}
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return resolved
	}
	return filepath.Clean(dir)
}

func normalizePath(s, repoRoot, tmpDir string) string {
	if tmpDir != "" {
		s = strings.ReplaceAll(s, tmpDir, "<TMP>")
		if raw := strings.TrimPrefix(tmpDir, "/private"); raw != tmpDir {
			s = strings.ReplaceAll(s, raw, "<TMP>")
		}
	}
	if repoRoot != "" {
		s = strings.ReplaceAll(s, repoRoot, "<ROOT>")
		if raw := strings.TrimPrefix(repoRoot, "/private"); raw != repoRoot {
			s = strings.ReplaceAll(s, raw, "<ROOT>")
		}
	}
	if idx := strings.Index(s, "<TMP>/"); idx >= 0 {
		prefix := s[:idx+len("<TMP>/")]
		rest := s[idx+len("<TMP>/"):]
		for {
			next := tmpDigitsRE.ReplaceAllString(rest, "${1}<N>${2}")
			if next == rest {
				break
			}
			rest = next
		}
		s = prefix + rest
	}
	return s
}

func cleanGitEnv(cleanPath string) []string {
	return []string{
		"PATH=" + cleanPath,
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_NO_LAZY_FETCH=1",
		"GIT_ALLOW_PROTOCOL=",
	}
}

func runRealGit(realGit, cleanPath, dir string, args ...string) ([]byte, error) {
	full := append([]string{"-C", dir, "--no-pager", "--no-replace-objects", "-c", "core.fsmonitor=false"}, args...)
	cmd := exec.Command(realGit, full...)
	cmd.Env = cleanGitEnv(cleanPath)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

func normalizeHexRuns(data []byte) []byte {
	data = stashHexRE.ReplaceAll(data, []byte("${1}<HEX>"))
	data = hex40RE.ReplaceAll(data, []byte("<HEX>"))
	data = hex12RE.ReplaceAll(data, []byte("<HEX>"))
	return data
}

func sha256Normalized(data []byte) string {
	sum := sha256.Sum256(normalizeHexRuns(data))
	return hex.EncodeToString(sum[:])
}

func gitlinkSummary(realGit, cleanPath, dir, relPath, oid string) string {
	subDir := filepath.Join(dir, filepath.FromSlash(relPath))
	if _, err := runRealGit(realGit, cleanPath, subDir, "rev-parse", "--git-dir"); err == nil {
		if cs, err := commitSummary(realGit, cleanPath, subDir, oid); err == nil && !strings.Contains(cs, "unreadable-commit") {
			return "gitlink:" + cs
		}
	}
	if cs, err := commitSummary(realGit, cleanPath, dir, oid); err == nil && !strings.Contains(cs, "unreadable-commit") {
		return "gitlink:" + cs
	}
	return "gitlink:missing"
}

func treeDigest(realGit, cleanPath, dir, treeish string) (string, error) {
	out, err := runRealGit(realGit, cleanPath, dir, "ls-tree", "-r", "-z", treeish)
	if err != nil {
		return "unreadable", nil
	}
	var buf bytes.Buffer
	for entry := range bytes.SplitSeq(out, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		meta, pathBytes, ok := bytes.Cut(entry, []byte{'\t'})
		if !ok {
			continue
		}
		fields := strings.Fields(string(meta))
		if len(fields) != 3 {
			continue
		}
		mode, objType, oid := fields[0], fields[1], fields[2]
		h := objType
		switch {
		case objType == "blob":
			blob, err := runRealGit(realGit, cleanPath, dir, "cat-file", "blob", oid)
			if err != nil {
				h = "unreadable"
			} else {
				h = sha256Normalized(blob)
			}
		case mode == "160000" || objType == "commit":
			h = gitlinkSummary(realGit, cleanPath, dir, string(pathBytes), oid)
		}
		fmt.Fprintf(&buf, "%s %s %s %s\n", mode, objType, string(pathBytes), h)
	}
	sum := sha256.Sum256(buf.Bytes())
	return hex.EncodeToString(sum[:]), nil
}

func commitSummary(realGit, cleanPath, dir, oid string) (string, error) {
	tHash, err := treeDigest(realGit, cleanPath, dir, oid)
	if err != nil {
		tHash = "unreadable"
	}
	raw, err := runRealGit(realGit, cleanPath, dir, "cat-file", "commit", oid)
	if err != nil {
		return fmt.Sprintf("tree=%s unreadable-commit", tHash), nil
	}
	header, msg, _ := bytes.Cut(raw, []byte("\n\n"))
	var parentTrees []string
	for line := range bytes.SplitSeq(header, []byte{'\n'}) {
		if rest, ok := bytes.CutPrefix(line, []byte("parent ")); ok {
			pOID := strings.TrimSpace(string(rest))
			pt, err := treeDigest(realGit, cleanPath, dir, pOID)
			if err != nil {
				pt = "unreadable"
			}
			parentTrees = append(parentTrees, pt)
		}
	}
	msgHash := sha256Normalized(msg)
	return fmt.Sprintf("tree=%s parents=%d[%s] msg=%s", tHash, len(parentTrees), strings.Join(parentTrees, ","), msgHash), nil
}

func tagSummary(realGit, cleanPath, dir, oid string) string {
	raw, err := runRealGit(realGit, cleanPath, dir, "cat-file", "tag", oid)
	if err != nil {
		return "unreadable-tag"
	}
	header, msg, _ := bytes.Cut(raw, []byte("\n\n"))
	var targetOID, targetType, tagName string
	for line := range bytes.SplitSeq(header, []byte{'\n'}) {
		if rest, ok := bytes.CutPrefix(line, []byte("object ")); ok {
			targetOID = strings.TrimSpace(string(rest))
		} else if rest, ok := bytes.CutPrefix(line, []byte("type ")); ok {
			targetType = strings.TrimSpace(string(rest))
		} else if rest, ok := bytes.CutPrefix(line, []byte("tag ")); ok {
			tagName = string(normalizeHexRuns(bytes.TrimSpace(rest)))
		}
	}
	targetSum := "unreadable"
	switch targetType {
	case "commit":
		if cs, err := commitSummary(realGit, cleanPath, dir, targetOID); err == nil {
			targetSum = cs
		}
	case "tree":
		if th, err := treeDigest(realGit, cleanPath, dir, targetOID); err == nil {
			targetSum = th
		}
	case "blob":
		if blob, err := runRealGit(realGit, cleanPath, dir, "cat-file", "blob", targetOID); err == nil {
			targetSum = sha256Normalized(blob)
		}
	}
	return fmt.Sprintf("type=%s tag=%s target=%s msg=%s", targetType, tagName, targetSum, sha256Normalized(msg))
}

func captureRepoState(realGit, cleanPath, dir string) (string, error) {
	if _, err := runRealGit(realGit, cleanPath, dir, "rev-parse", "--git-dir"); err != nil {
		return "not-a-repo", nil
	}
	var buf bytes.Buffer

	// Record HEAD target/commit.
	if sym, err := runRealGit(realGit, cleanPath, dir, "symbolic-ref", "--quiet", "HEAD"); err == nil {
		normSym := string(normalizeHexRuns([]byte(strings.TrimSpace(string(sym)))))
		fmt.Fprintf(&buf, "HEAD=sym:%s\n", normSym)
	} else if headOID, err := runRealGit(realGit, cleanPath, dir, "rev-parse", "--verify", "HEAD^{commit}"); err == nil {
		cs, err := commitSummary(realGit, cleanPath, dir, strings.TrimSpace(string(headOID)))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&buf, "HEAD=detached:%s\n", cs)
	} else {
		buf.WriteString("HEAD=unborn\n")
	}

	// Record all refs.
	refsOut, err := runRealGit(realGit, cleanPath, dir, "for-each-ref", "--format=%(refname)\t%(objecttype)\t%(objectname)")
	if err != nil {
		return "", err
	}
	var refLines []string
	for line := range strings.SplitSeq(strings.TrimRight(string(refsOut), "\n"), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 3 {
			continue
		}
		refName, objType, oid := parts[0], parts[1], parts[2]
		normRef := string(normalizeHexRuns([]byte(refName)))
		switch objType {
		case "commit":
			cs, err := commitSummary(realGit, cleanPath, dir, oid)
			if err != nil {
				return "", err
			}
			refLines = append(refLines, fmt.Sprintf("ref %s commit %s", normRef, cs))
		case "tree":
			th, err := treeDigest(realGit, cleanPath, dir, oid)
			if err != nil {
				return "", err
			}
			refLines = append(refLines, fmt.Sprintf("ref %s tree %s", normRef, th))
		case "tag":
			refLines = append(refLines, fmt.Sprintf("ref %s tag %s", normRef, tagSummary(realGit, cleanPath, dir, oid)))
		default:
			raw, err := runRealGit(realGit, cleanPath, dir, "cat-file", objType, oid)
			h := "unreadable"
			if err == nil {
				h = sha256Normalized(raw)
			}
			refLines = append(refLines, fmt.Sprintf("ref %s %s %s", normRef, objType, h))
		}
	}
	slices.Sort(refLines)
	for _, rl := range refLines {
		buf.WriteString(rl)
		buf.WriteByte('\n')
	}

	// Record index entries for non-bare repositories. A failed read is not an
	// empty index: report it so the comparison fails instead of treating an
	// unreadable repository as unchanged.
	bareOut, err := runRealGit(realGit, cleanPath, dir, "rev-parse", "--is-bare-repository")
	if err != nil {
		return "", fmt.Errorf("read bare-ness of %s: %w", dir, err)
	}
	if strings.TrimSpace(string(bareOut)) == "true" {
		buf.WriteString("index=bare\n")
	} else {
		idxOut, err := runRealGit(realGit, cleanPath, dir, "ls-files", "-s", "-z")
		if err != nil {
			return "", fmt.Errorf("read index of %s: %w", dir, err)
		}
		for entry := range bytes.SplitSeq(idxOut, []byte{0}) {
			if len(entry) == 0 {
				continue
			}
			meta, pathBytes, ok := bytes.Cut(entry, []byte{'\t'})
			if !ok {
				continue
			}
			fields := strings.Fields(string(meta))
			if len(fields) != 3 {
				continue
			}
			mode, oid, stage := fields[0], fields[1], fields[2]
			h := "missing"
			if mode == "160000" {
				h = gitlinkSummary(realGit, cleanPath, dir, string(pathBytes), oid)
			} else if blob, err := runRealGit(realGit, cleanPath, dir, "cat-file", "blob", oid); err == nil {
				h = sha256Normalized(blob)
			}
			fmt.Fprintf(&buf, "idx %s %s %s %s\n", mode, stage, string(pathBytes), h)
		}
	}

	sum := sha256.Sum256(buf.Bytes())
	return hex.EncodeToString(sum[:]), nil
}

// capturePushedCommit summarizes the commit a push sends: its tree, its
// parents' trees and its message. A commit that differs only in its author or
// committer time therefore compares equal, while a different message, tree or
// parent is detected even when the refspec names an OID that first appears in
// this push.
func capturePushedCommit(realGit, cleanPath, dir string, pushArgs []string) string {
	// Extract positional arguments after options (remote and optional refspecs).
	var posArgs []string
	afterDash := false
	for i := 0; i < len(pushArgs); i++ {
		a := pushArgs[i]
		if !afterDash && a == "--" {
			afterDash = true
			continue
		}
		if !afterDash && strings.HasPrefix(a, "-") {
			if a == "--repo" || a == "-o" || a == "--push-option" || a == "--receive-pack" || a == "--exec" {
				i++
			}
			continue
		}
		posArgs = append(posArgs, a)
	}
	target := "HEAD"
	if len(posArgs) >= 2 {
		spec := strings.TrimPrefix(posArgs[1], "+")
		if src, _, ok := strings.Cut(spec, ":"); ok && src != "" {
			target = src
		} else if !ok && spec != "" {
			target = spec
		}
	}
	oidBytes, err := runRealGit(realGit, cleanPath, dir, "rev-parse", "--verify", target+"^{commit}")
	if err != nil {
		return ""
	}
	cs, err := commitSummary(realGit, cleanPath, dir, strings.TrimSpace(string(oidBytes)))
	if err != nil {
		return ""
	}
	return cs
}

func readRecords(path string) ([]traceRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	var recs []traceRecord
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := sc.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			return nil, fmt.Errorf("%s:%d: empty line in trace log", path, lineNo)
		}
		var r traceRecord
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&r); err != nil {
			return nil, fmt.Errorf("%s:%d: unreadable trace record: %w", path, lineNo, err)
		}
		if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s:%d: trailing data in trace record", path, lineNo)
		}
		if r.Tool == "" || r.Cwd == "" {
			return nil, fmt.Errorf("%s:%d: missing tool or cwd", path, lineNo)
		}
		recs = append(recs, r)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return recs, nil
}

func groupByCwd(recs []traceRecord) map[string][]traceRecord {
	m := map[string][]traceRecord{}
	for _, r := range recs {
		m[r.Cwd] = append(m[r.Cwd], r)
	}
	return m
}

func formatOrderedGroup(recs []traceRecord) []string {
	oidMap := map[string]string{}
	nextOID := 1
	replaceOIDs := func(s string) string {
		return oidTokenRE.ReplaceAllStringFunc(s, func(tok string) string {
			if tag, ok := oidMap[tok]; ok {
				return tag
			}
			tag := fmt.Sprintf("<OID#%d>", nextOID)
			nextOID++
			oidMap[tok] = tag
			return tag
		})
	}
	lines := make([]string, len(recs))
	for i, r := range recs {
		normArgs := make([]string, len(r.Args))
		for j, a := range r.Args {
			normArgs[j] = replaceOIDs(a)
		}
		lines[i] = fmt.Sprintf("%s %q exit=%d state=%s pushed=%s", r.Tool, normArgs, r.ExitCode, r.StateHash, r.PushedCommit)
	}
	return lines
}

func formatMultisetGroup(recs []traceRecord) map[string]int {
	counts := map[string]int{}
	for _, r := range recs {
		normArgs := make([]string, len(r.Args))
		for j, a := range r.Args {
			normArgs[j] = oidTokenRE.ReplaceAllString(a, "<OID>")
		}
		k := fmt.Sprintf("%s %q exit=%d state=%s pushed=%s", r.Tool, normArgs, r.ExitCode, r.StateHash, r.PushedCommit)
		counts[k]++
	}
	return counts
}

func mapsEqual(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func runCompare(args []string) error {
	if len(args) != 3 {
		return errors.New("usage: cmdtrace compare <base1.jsonl> <base2.jsonl> <after.jsonl>")
	}
	b1, err := readRecords(args[0])
	if err != nil {
		return err
	}
	b2, err := readRecords(args[1])
	if err != nil {
		return err
	}
	af, err := readRecords(args[2])
	if err != nil {
		return err
	}
	if len(b1) == 0 {
		return errors.New("base1 recorded 0 compared commands")
	}
	if len(b2) == 0 {
		return errors.New("base2 recorded 0 compared commands")
	}
	if len(af) == 0 {
		return errors.New("after recorded 0 compared commands")
	}

	g1 := groupByCwd(b1)
	g2 := groupByCwd(b2)
	ga := groupByCwd(af)

	allGroups := map[string]struct{}{}
	for k := range g1 {
		allGroups[k] = struct{}{}
	}
	for k := range g2 {
		allGroups[k] = struct{}{}
	}
	for k := range ga {
		allGroups[k] = struct{}{}
	}
	sortedGroups := make([]string, 0, len(allGroups))
	for k := range allGroups {
		sortedGroups = append(sortedGroups, k)
	}
	slices.Sort(sortedGroups)

	var diffs []string
	var nondet []string
	for _, grp := range sortedGroups {
		r1, ok1 := g1[grp]
		r2, ok2 := g2[grp]
		ra, oka := ga[grp]
		if !ok1 || !ok2 || !oka {
			diffs = append(diffs, fmt.Sprintf("group %s presence mismatch: base1=%v base2=%v after=%v", grp, ok1, ok2, oka))
			continue
		}
		o1 := formatOrderedGroup(r1)
		o2 := formatOrderedGroup(r2)
		oa := formatOrderedGroup(ra)
		if slices.Equal(o1, o2) {
			if !slices.Equal(o1, oa) {
				diffs = append(diffs, fmt.Sprintf("deterministic group %s differs between BASE (%d cmds) and AFTER (%d cmds)", grp, len(o1), len(oa)))
			}
		} else {
			nondet = append(nondet, grp)
			m1 := formatMultisetGroup(r1)
			m2 := formatMultisetGroup(r2)
			ma := formatMultisetGroup(ra)
			if !mapsEqual(m1, m2) {
				diffs = append(diffs, fmt.Sprintf("non-deterministic group %s multiset differs between base1 and base2", grp))
			} else if !mapsEqual(m1, ma) {
				diffs = append(diffs, fmt.Sprintf("non-deterministic group %s multiset differs between BASE and AFTER", grp))
			}
		}
	}

	fmt.Printf("commands: base1=%d base2=%d after=%d groups=%d nondeterministic=%d\n", len(b1), len(b2), len(af), len(sortedGroups), len(nondet))
	for _, nd := range nondet {
		fmt.Printf("nondeterministic-group: %s\n", nd)
	}
	if len(diffs) > 0 {
		for _, d := range diffs {
			fmt.Fprintln(os.Stderr, "cmdtrace: DIFF:", d)
		}
		return fmt.Errorf("%d trace mismatch(es)", len(diffs))
	}
	fmt.Println("cmdtrace: PASS")
	return nil
}
