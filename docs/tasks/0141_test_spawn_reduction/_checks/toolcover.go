// Temporary script of task 0141: compare per-function statement coverage
// between BASE and AFTER across the Go test suite, using temporary --shared
// clones outside the work tree.
//
// Usage:
//
//	go run docs/tasks/0141_test_spawn_reduction/_checks/toolcover.go [-pkgs <pkg,...>] <base> <after>
//
// Rules (from 02_architecture.md section 3.4.3):
//   - Changed product functions (present in both BASE and AFTER with differing
//     source): uncovered statement count must not increase.
//   - New product functions (present only in AFTER): at least one statement
//     must be executed.
//   - Unchanged product functions: statement coverage must not decrease, and
//     every unchanged BASE product function must still exist in AFTER.
//   - Deleted functions in changed files are listed, not failed.
//
// Any failure exits non-zero.
package main

import (
	"bytes"
	"cmp"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/build"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

var profileLineRE = regexp.MustCompile(`^(.+):([0-9]+)\.([0-9]+),([0-9]+)\.([0-9]+) ([0-9]+) ([0-9]+)$`)

type pos struct {
	line int
	col  int
}

func (p pos) before(q pos) bool {
	return p.line < q.line || (p.line == q.line && p.col < q.col)
}

type funcDecl struct {
	file  string
	base  string
	pkg   string
	key   string
	start pos
	end   pos
	body  string
}

type funcCov struct {
	total     int
	covered   int
	uncovered int
}

type profileBlock struct {
	file      string
	startLine int
	startCol  int
	endLine   int
	endCol    int
	stmts     int
	count     int
}

type blockPos struct {
	file      string
	startLine int
	startCol  int
	endLine   int
	endCol    int
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "toolcover: FAIL:", err)
		os.Exit(1)
	}
}

func run() error {
	pkgsFlag := flag.String("pkgs", "./...", "comma-separated package patterns to test")
	flag.Parse()
	if flag.NArg() != 2 {
		return errors.New("usage: toolcover [-pkgs <pkg,...>] <base> <after>")
	}
	baseRef := flag.Arg(0)
	afterRef := flag.Arg(1)
	pkgs := splitNonEmpty(*pkgsFlag)
	if len(pkgs) == 0 {
		return errors.New("empty -pkgs")
	}

	rootOut, err := runGit("", "rev-parse", "--show-toplevel")
	if err != nil {
		return fmt.Errorf("not in a git work tree: %w", err)
	}
	root, err := filepath.EvalSymlinks(strings.TrimSpace(rootOut))
	if err != nil {
		return fmt.Errorf("resolve work tree root: %w", err)
	}

	snapBefore, err := worktreeSnapshot(root)
	if err != nil {
		return err
	}

	baseOID, err := resolveCommit(root, baseRef)
	if err != nil {
		return fmt.Errorf("resolve base %q: %w", baseRef, err)
	}
	afterOID, err := resolveCommit(root, afterRef)
	if err != nil {
		return fmt.Errorf("resolve after %q: %w", afterRef, err)
	}

	changedGo, err := changedGoFiles(root, baseOID, afterOID)
	if err != nil {
		return err
	}

	tmp, err := os.MkdirTemp("", "toolcover-0141-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	baseDir := filepath.Join(tmp, "base")
	afterDir := filepath.Join(tmp, "after")
	if err := makeCheckout(root, baseDir, baseOID); err != nil {
		return err
	}
	if err := makeCheckout(root, afterDir, afterOID); err != nil {
		return err
	}

	baseProfPath := filepath.Join(tmp, "base.cover")
	afterProfPath := filepath.Join(tmp, "after.cover")
	if err := runGoCover(baseDir, baseProfPath, pkgs); err != nil {
		return fmt.Errorf("BASE (%s) go test failed: %w", baseOID, err)
	}
	if err := runGoCover(afterDir, afterProfPath, pkgs); err != nil {
		return fmt.Errorf("AFTER (%s) go test failed: %w", afterOID, err)
	}

	baseFuncs, baseCov, _, err := collectCoverage(baseDir, baseProfPath)
	if err != nil {
		return fmt.Errorf("BASE coverage: %w", err)
	}
	afterFuncs, afterCov, afterDeclared, err := collectCoverage(afterDir, afterProfPath)
	if err != nil {
		return fmt.Errorf("AFTER coverage: %w", err)
	}

	var failures []string
	var deleted []string
	changedCount := 0
	newCount := 0
	unchangedCount := 0

	allKeys := make(map[string]struct{}, len(baseFuncs)+len(afterFuncs))
	for k := range baseFuncs {
		allKeys[k] = struct{}{}
	}
	for k := range afterFuncs {
		allKeys[k] = struct{}{}
	}
	sortedKeys := make([]string, 0, len(allKeys))
	for k := range allKeys {
		sortedKeys = append(sortedKeys, k)
	}
	slices.Sort(sortedKeys)

	// A declaration that is gone from the coverage profile but still present in
	// the same AFTER file lost its statements rather than being deleted; report
	// that instead of listing it as deleted. A name Go allows to repeat is
	// compared by how many declarations of it the file keeps, so deleting one
	// of several is not mistaken for a declaration that lost its coverage.
	fileDeclCounts := map[string]map[string]int{}
	countDeclsInFile := func(dir, label, rel string) (map[string]int, error) {
		cacheKey := dir + "\x00" + rel
		if m, ok := fileDeclCounts[cacheKey]; ok {
			return m, nil
		}
		m := map[string]int{}
		src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				fileDeclCounts[cacheKey] = m
				return m, nil
			}
			return nil, fmt.Errorf("read %s %s: %w", label, rel, err)
		}
		prod, err := isGoProduct(rel, src)
		if err != nil {
			return nil, fmt.Errorf("build constraint in %s %s: %w", label, rel, err)
		}
		if prod {
			decls, err := parseGoFuncs(rel, src)
			if err != nil {
				return nil, fmt.Errorf("parse %s %s: %w", label, rel, err)
			}
			for _, d := range decls {
				m[d.base]++
			}
		}
		fileDeclCounts[cacheKey] = m
		return m, nil
	}
	declaredInAfterFile := func(rel, base string) (bool, error) {
		after, err := countDeclsInFile(afterDir, "AFTER", rel)
		if err != nil {
			return false, err
		}
		before, err := countDeclsInFile(baseDir, "BASE", rel)
		if err != nil {
			return false, err
		}
		return after[base] >= before[base], nil
	}

	for _, key := range sortedKeys {
		bf, inBase := baseFuncs[key]
		af, inAfter := afterFuncs[key]
		switch {
		case inBase && !inAfter:
			if _, stillDeclared := afterDeclared[key]; stillDeclared {
				failures = append(failures, fmt.Sprintf("function still declared in AFTER but missing coverage blocks: %s", key))
				continue
			}
			stillDeclared, err := declaredInAfterFile(bf.file, bf.base)
			if err != nil {
				return err
			}
			if stillDeclared {
				failures = append(failures, fmt.Sprintf("function still declared in AFTER but missing coverage blocks: %s", key))
			} else if _, ok := changedGo[bf.file]; ok {
				deleted = append(deleted, key)
			} else {
				failures = append(failures, fmt.Sprintf("unchanged function missing in AFTER: %s", key))
			}
		case !inBase && inAfter:
			newCount++
			ac := afterCov[key]
			if ac.covered < 1 {
				failures = append(failures, fmt.Sprintf("new function has 0 executed statements: %s (total=%d)", key, ac.total))
			}
		case inBase && inAfter:
			bc := baseCov[key]
			ac := afterCov[key]
			_, fileChanged := changedGo[bf.file]
			if fileChanged && bf.body != af.body {
				changedCount++
				if ac.uncovered > bc.uncovered {
					failures = append(failures, fmt.Sprintf(
						"changed function uncovered statements increased: %s (base=%d -> after=%d)",
						key, bc.uncovered, ac.uncovered,
					))
				}
			} else {
				unchangedCount++
				if bc.total > 0 && ac.total > 0 && ac.covered*bc.total < bc.covered*ac.total {
					failures = append(failures, fmt.Sprintf(
						"unchanged function coverage dropped: %s (base=%d/%d -> after=%d/%d)",
						key, bc.covered, bc.total, ac.covered, ac.total,
					))
				} else if bc.total > 0 && ac.total == 0 {
					failures = append(failures, fmt.Sprintf(
						"unchanged function lost coverage blocks in AFTER: %s (base=%d/%d -> after=0/0)",
						key, bc.covered, bc.total,
					))
				}
			}
		}
	}

	snapAfter, err := worktreeSnapshot(root)
	if err != nil {
		return err
	}
	if snapBefore != snapAfter {
		return errors.New("work tree state changed during toolcover run")
	}

	fmt.Printf("base: %s\n", baseOID)
	fmt.Printf("after: %s\n", afterOID)
	fmt.Printf("pkgs: %s\n", strings.Join(pkgs, " "))
	fmt.Printf("functions: changed=%d new=%d unchanged=%d deleted=%d\n", changedCount, newCount, unchangedCount, len(deleted))
	for _, d := range deleted {
		fmt.Printf("deleted: %s\n", d)
	}
	if len(failures) > 0 {
		for _, f := range failures {
			fmt.Fprintln(os.Stderr, "toolcover: DIFF:", f)
		}
		return fmt.Errorf("%d coverage regression(s)", len(failures))
	}
	fmt.Println("toolcover: PASS")
	return nil
}

func splitNonEmpty(s string) []string {
	var out []string
	for p := range strings.SplitSeq(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func worktreeSnapshot(root string) (string, error) {
	head, err := runGit(root, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	sym, err := runGit(root, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		sym = "(detached)\n"
	}
	st, err := runGit(root, "status", "--porcelain")
	if err != nil {
		return "", err
	}
	wtDiff, err := runGit(root, "--no-replace-objects", "diff", "--no-color", "--no-ext-diff", "--no-textconv")
	if err != nil {
		return "", err
	}
	idxDiff, err := runGit(root, "--no-replace-objects", "diff", "--cached", "--no-color", "--no-ext-diff", "--no-textconv")
	if err != nil {
		return "", err
	}
	return "HEAD=" + head + "SYM=" + sym + "STATUS=" + st + "WTDIFF=" + wtDiff + "IDXDIFF=" + idxDiff, nil
}

func resolveCommit(root, ref string) (string, error) {
	out, err := runGit(root, "--no-replace-objects", "rev-parse", "--verify", ref+"^{commit}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func changedGoFiles(root, baseOID, afterOID string) (map[string]struct{}, error) {
	// -z keeps git from quoting non-ASCII paths, so each path matches the
	// path the coverage profile reports. Split on NUL and keep the bytes as
	// they are: trimming would break a path that starts or ends with a space.
	out, err := runGit(root, "--no-replace-objects", "diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--name-only", "-z", baseOID, afterOID, "--", "*.go")
	if err != nil {
		return nil, err
	}
	set := map[string]struct{}{}
	for path := range strings.SplitSeq(out, "\x00") {
		if path != "" {
			set[path] = struct{}{}
		}
	}
	return set, nil
}

func makeCheckout(root, dir, oid string) error {
	if _, err := runGit("", "-c", "core.logAllRefUpdates=false", "clone", "-q", "--shared", "--no-checkout", "--", root, dir); err != nil {
		return err
	}
	if _, err := runGit(dir, "-c", "core.logAllRefUpdates=false", "-c", "core.hooksPath=/dev/null", "checkout", "-q", "--detach", oid); err != nil {
		return err
	}
	return nil
}

func runGoCover(dir, profPath string, pkgs []string) error {
	args := []string{"test", "-tags", "test", "-count=1", "-coverpkg=./...", "-coverprofile=" + profPath}
	args = append(args, pkgs...)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w\n%s", err, tailLines(out.String(), 30))
	}
	return nil
}

func tailLines(s string, maxLines int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) <= maxLines {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines[len(lines)-maxLines:], "\n")
}

func readModulePath(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", err
	}
	for raw := range strings.SplitSeq(string(data), "\n") {
		line := raw
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "module" {
			continue
		}
		if len(fields) != 2 || fields[1] == "(" {
			return "", fmt.Errorf("malformed module line in go.mod: %q", raw)
		}
		path := fields[1]
		if strings.HasPrefix(path, `"`) || strings.HasPrefix(path, "`") {
			u, err := strconv.Unquote(path)
			if err != nil {
				return "", fmt.Errorf("unquote module path: %w", err)
			}
			path = u
		}
		if path == "" {
			return "", errors.New("empty module path in go.mod")
		}
		return path, nil
	}
	return "", errors.New("no module directive in go.mod")
}

func parseProfile(profPath, modPath string) ([]profileBlock, error) {
	data, err := os.ReadFile(profPath)
	if err != nil {
		return nil, err
	}
	text := strings.TrimRight(string(data), "\n")
	if text == "" {
		return nil, errors.New("coverage profile is empty")
	}
	lines := strings.Split(text, "\n")
	if lines[0] != "mode: set" && lines[0] != "mode: count" && lines[0] != "mode: atomic" {
		return nil, fmt.Errorf("unexpected coverage mode line: %q", lines[0])
	}
	seen := make(map[blockPos]int, len(lines))
	blocks := make([]profileBlock, 0, len(lines))
	prefix := modPath + "/"
	for i, line := range lines[1:] {
		m := profileLineRE.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("line %d: malformed coverage block: %q", i+2, line)
		}
		rel, ok := strings.CutPrefix(m[1], prefix)
		if !ok || rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, "..") {
			return nil, fmt.Errorf("line %d: block path %q outside module %q", i+2, m[1], modPath)
		}
		sl, err1 := strconv.Atoi(m[2])
		sc, err2 := strconv.Atoi(m[3])
		el, err3 := strconv.Atoi(m[4])
		ec, err4 := strconv.Atoi(m[5])
		st, err5 := strconv.Atoi(m[6])
		ct, err6 := strconv.Atoi(m[7])
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil || err6 != nil || sl < 1 || sc < 1 || el < 1 || ec < 1 || st < 0 || ct < 0 {
			return nil, fmt.Errorf("line %d: invalid integers in block: %q", i+2, line)
		}
		bp := blockPos{file: rel, startLine: sl, startCol: sc, endLine: el, endCol: ec}
		if idx, exists := seen[bp]; exists {
			if blocks[idx].stmts != st {
				return nil, fmt.Errorf("line %d: mismatched statement count for %v", i+2, bp)
			}
			if ct > blocks[idx].count {
				blocks[idx].count = ct
			}
			continue
		}
		seen[bp] = len(blocks)
		blocks = append(blocks, profileBlock{
			file: rel, startLine: sl, startCol: sc, endLine: el, endCol: ec, stmts: st, count: ct,
		})
	}
	if len(blocks) == 0 {
		return nil, errors.New("coverage profile has no blocks")
	}
	slices.SortFunc(blocks, func(a, b profileBlock) int {
		return cmp.Or(
			strings.Compare(a.file, b.file),
			cmp.Compare(a.startLine, b.startLine),
			cmp.Compare(a.startCol, b.startCol),
			cmp.Compare(a.endLine, b.endLine),
			cmp.Compare(a.endCol, b.endCol),
		)
	})
	return blocks, nil
}

func collectCoverage(dir, profPath string) (map[string]funcDecl, map[string]funcCov, map[string]struct{}, error) {
	modPath, err := readModulePath(dir)
	if err != nil {
		return nil, nil, nil, err
	}
	blocks, err := parseProfile(profPath, modPath)
	if err != nil {
		return nil, nil, nil, err
	}

	filesSeen := map[string]struct{}{}
	for _, b := range blocks {
		filesSeen[b.file] = struct{}{}
	}
	files := make([]string, 0, len(filesSeen))
	for rel := range filesSeen {
		files = append(files, rel)
	}
	slices.Sort(files)

	funcsByFile := map[string][]funcDecl{}
	productFile := map[string]bool{}

	for _, rel := range files {
		src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, nil, nil, fmt.Errorf("read %s: %w", rel, err)
		}
		prod, err := isGoProduct(rel, src)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("build constraint in %s: %w", rel, err)
		}
		productFile[rel] = prod
		if !prod {
			continue
		}
		decls, err := parseGoFuncs(rel, src)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("parse %s: %w", rel, err)
		}
		funcsByFile[rel] = decls
	}
	assignFuncKeys(funcsByFile)

	allFuncs := map[string]funcDecl{}
	declared := map[string]struct{}{}
	for _, rel := range files {
		for _, d := range funcsByFile[rel] {
			allFuncs[d.key] = d
			declared[d.key] = struct{}{}
		}
	}
	covByKey := map[string]funcCov{}

	for _, b := range blocks {
		if !productFile[b.file] {
			continue
		}
		decls := funcsByFile[b.file]
		bStart := pos{line: b.startLine, col: b.startCol}
		bEnd := pos{line: b.endLine, col: b.endCol}
		matched := ""
		for _, d := range decls {
			if !bStart.before(d.start) && !d.end.before(bEnd) {
				matched = d.key
				break
			}
		}
		if matched == "" {
			return nil, nil, nil, fmt.Errorf("coverage block %s:%d.%d,%d.%d falls outside all functions", b.file, b.startLine, b.startCol, b.endLine, b.endCol)
		}
		fc := covByKey[matched]
		fc.total += b.stmts
		if b.count > 0 {
			fc.covered += b.stmts
		} else {
			fc.uncovered += b.stmts
		}
		covByKey[matched] = fc
	}

	// Keep only functions that carry at least one coverage block (declarations
	// without bodies such as assembly stubs have no blocks).
	for k := range allFuncs {
		if _, ok := covByKey[k]; !ok {
			delete(allFuncs, k)
		}
	}
	return allFuncs, covByKey, declared, nil
}

// assignFuncKeys keys each declaration by its package and receiver-qualified
// name, so a function moved between files of the same package still matches
// its counterpart in the other commit. A declaration Go allows to repeat
// (init, a blank function, or a blank variable's function literal) is always
// identified by the file and its order in that file, even when the package
// declares only one, so adding another declaration does not change the first
// one's key. The file and order are also what the diagnostic shows.
func assignFuncKeys(funcsByFile map[string][]funcDecl) {
	byPkg := make(map[string][]string, len(funcsByFile))
	for rel := range funcsByFile {
		pkg := filepath.ToSlash(filepath.Dir(rel))
		byPkg[pkg] = append(byPkg[pkg], rel)
	}
	pkgs := make([]string, 0, len(byPkg))
	for pkg := range byPkg {
		pkgs = append(pkgs, pkg)
	}
	slices.Sort(pkgs)
	for _, pkg := range pkgs {
		files := byPkg[pkg]
		slices.Sort(files)
		counts := map[string]int{}
		for _, rel := range files {
			for _, d := range funcsByFile[rel] {
				counts[d.base]++
			}
		}
		seen := map[string]int{}
		for _, rel := range files {
			decls := funcsByFile[rel]
			for i := range decls {
				d := &decls[i]
				d.pkg = pkg
				if counts[d.base] == 1 && !repeatingDeclName(d.base) {
					d.key = pkg + "::" + d.base
					continue
				}
				d.key = pkg + "::" + rel + "::" + d.base
				scope := rel + "\x00" + d.base
				n := seen[scope]
				seen[scope] = n + 1
				if n > 0 {
					d.key = fmt.Sprintf("%s#%d", d.key, n)
				}
			}
		}
	}
}

// repeatingDeclName reports whether Go lets a package declare the name more
// than once. A blank variable's function literal is keyed as "_$lit".
func repeatingDeclName(base string) bool {
	return base == "init" || base == "_" || base == "_$lit"
}

func parseGoFuncs(rel string, src []byte) ([]funcDecl, error) {
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, rel, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var decls []funcDecl
	addDecl := func(base string, startPos, endPos token.Pos) error {
		start := fset.Position(startPos)
		end := fset.Position(endPos)
		if start.Offset < 0 || end.Offset > len(src) || start.Offset > end.Offset {
			return fmt.Errorf("invalid offsets for %s in %s", base, rel)
		}
		decls = append(decls, funcDecl{
			file:  rel,
			base:  base,
			start: pos{line: start.Line, col: start.Column},
			end:   pos{line: end.Line, col: end.Column},
			body:  string(src[start.Offset:end.Offset]),
		})
		return nil
	}
	for _, d := range parsed.Decls {
		switch decl := d.(type) {
		case *ast.FuncDecl:
			if decl.Body == nil {
				continue
			}
			if err := addDecl(goFuncName(decl), decl.Pos(), decl.End()); err != nil {
				return nil, err
			}
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				var walkErr error
				for i, val := range vs.Values {
					varName := "_"
					if i < len(vs.Names) {
						varName = vs.Names[i].Name
					} else if len(vs.Names) > 0 {
						varName = vs.Names[0].Name
					}
					ast.Inspect(val, func(n ast.Node) bool {
						if walkErr != nil {
							return false
						}
						lit, ok := n.(*ast.FuncLit)
						if !ok || lit.Body == nil {
							return true
						}
						walkErr = addDecl(varName+"$lit", lit.Pos(), lit.End())
						// Prune nested FuncLits so their blocks stay attributed
						// to the enclosing top-level FuncLit.
						return false
					})
					if walkErr != nil {
						return nil, walkErr
					}
				}
			}
		}
	}
	return decls, nil
}

func goFuncName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	recv, ptr := goReceiverType(fn.Recv.List[0].Type)
	if ptr {
		return "(*" + recv + ")." + fn.Name.Name
	}
	return recv + "." + fn.Name.Name
}

func goReceiverType(expr ast.Expr) (string, bool) {
	switch e := expr.(type) {
	case *ast.StarExpr:
		name, _ := goReceiverType(e.X)
		return name, true
	case *ast.ParenExpr:
		return goReceiverType(e.X)
	case *ast.IndexExpr:
		return goReceiverType(e.X)
	case *ast.IndexListExpr:
		return goReceiverType(e.X)
	case *ast.Ident:
		return e.Name, false
	default:
		return "?", false
	}
}

func isGoProduct(fileName string, src []byte) (bool, error) {
	if strings.HasSuffix(fileName, "_test.go") {
		return false, nil
	}
	var expr constraint.Expr
	for _, line := range headerLineComments(string(src)) {
		if !constraint.IsGoBuild(line) {
			continue
		}
		parsed, err := constraint.Parse(line)
		if err != nil {
			return false, err
		}
		if expr != nil {
			return false, errors.New("multiple //go:build lines")
		}
		expr = parsed
	}
	if expr == nil {
		return true, nil
	}
	if expr.Eval(measuredBuildTag) {
		return true, nil
	}
	return !namesTestTag(expr, true), nil
}

func headerLineComments(text string) []string {
	var comments []string
	atLineStart := true
	for i := 0; i < len(text); {
		switch {
		case text[i] == '\n':
			atLineStart = true
			i++
		case text[i] == ' ' || text[i] == '\t' || text[i] == '\r':
			i++
		case strings.HasPrefix(text[i:], "/*"):
			end := strings.Index(text[i+2:], "*/")
			if end < 0 {
				return comments
			}
			i += 2 + end + 2
			atLineStart = false
		case strings.HasPrefix(text[i:], "//"):
			end := strings.IndexByte(text[i:], '\n')
			if end < 0 {
				end = len(text) - i
			}
			if atLineStart {
				comments = append(comments, text[i:i+end])
			}
			i += end
		case atLineStart && startsPackageClause(text[i:]):
			return comments
		default:
			atLineStart = false
			i++
		}
	}
	return comments
}

func startsPackageClause(text string) bool {
	rest, ok := strings.CutPrefix(text, "package")
	if !ok {
		return false
	}
	if rest == "" {
		return true
	}
	switch rest[0] {
	case ' ', '\t', '\r', '\n':
		return true
	default:
		return false
	}
}

func measuredBuildTag(tag string) bool {
	switch tag {
	case "unix", runtime.GOOS, runtime.GOARCH, runtime.Compiler:
		return true
	default:
		return slices.Contains(build.Default.ReleaseTags, tag)
	}
}

func namesTestTag(expr constraint.Expr, positive bool) bool {
	switch e := expr.(type) {
	case *constraint.TagExpr:
		return positive && e.Tag == "test"
	case *constraint.NotExpr:
		return namesTestTag(e.X, !positive)
	case *constraint.AndExpr:
		return namesTestTag(e.X, positive) || namesTestTag(e.Y, positive)
	case *constraint.OrExpr:
		return namesTestTag(e.X, positive) || namesTestTag(e.Y, positive)
	default:
		return false
	}
}
