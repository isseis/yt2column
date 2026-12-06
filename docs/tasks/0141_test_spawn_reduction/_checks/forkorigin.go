// Temporary script of task 0141: count the child processes a test binary
// started, from its execution trace, and attribute each one to the code that
// started it.
//
// Usage: go tool trace -d=parsed <trace> | go run <this file> <repository root> [-sites]
//
// A start is one trace event whose transition stack holds the first fcntl
// call of syscall.forkExecPipe (the go toolchain's syscall/forkpipe.go; its
// line is read from that file), which runs exactly once per start on darwin.
// Each start is put in one class:
//
//	shared    a frame of the stack is in package snapshottest or is a
//	          TestMain: preparation shared between cases
//	tool      a frame of the module outside internal/cmdrunner is in a file
//	          that is neither a _test.go file nor one built only with the
//	          test tag: the code the tests check started it, possibly through
//	          a runner a test supplied (the package is that of the innermost
//	          such frame)
//	test      otherwise, when the stack holds a frame of the module: the
//	          test's own code (the package of the innermost module frame)
//	unknown   the stack holds no frame of the module
//
// Output, tab-separated: "total <n>", then one line per class and package of
// the deciding frame: "<class> <package> <n>". With -sites it also prints one
// line per class and call site: the frame of the module outside
// internal/cmdrunner that decided the class (the tool frame for tool, the
// innermost module frame otherwise) and the module frame that called it:
// "site <class> <function> < <caller> <n>". Any failure exits non-zero.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const module = "github.com/isseis/yt2column/"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "forkorigin: FAIL:", err)
		os.Exit(1)
	}
}

type frame struct{ fn, file string }

func run() error {
	if len(os.Args) != 2 && (len(os.Args) != 3 || os.Args[2] != "-sites") {
		return errors.New("usage: forkorigin <repository root> [-sites]")
	}
	sites := len(os.Args) == 3
	root := os.Args[1]
	marker, err := forkMarker()
	if err != nil {
		return err
	}
	counts := map[string]int{}
	total := 0
	events := 0
	testFile := map[string]bool{}
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	var stack []frame
	inTransition := false
	flush := func() error {
		defer func() { stack = stack[:0] }()
		hit := false
		for _, f := range stack {
			if strings.HasSuffix(f.file, marker) {
				hit = true
				break
			}
		}
		if !hit {
			return nil
		}
		total++
		class, pkg, fn, err := classify(stack, root, testFile)
		if err != nil {
			return err
		}
		counts[class+"\t"+pkg]++
		if sites {
			counts["site\t"+class+"\t"+fn]++
		}
		return nil
	}
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "M=") && strings.Contains(line, " Time=") {
			events++
		}
		switch {
		case !strings.HasPrefix(line, "\t"):
			if inTransition {
				if err := flush(); err != nil {
					return err
				}
			}
			inTransition = line == "TransitionStack="
		case !inTransition:
		case strings.HasPrefix(line, "\t\t"):
			if len(stack) == 0 {
				return fmt.Errorf("file line before a function line: %q", line)
			}
			stack[len(stack)-1].file = strings.TrimSpace(line)
		default:
			fn, _, ok := strings.Cut(strings.TrimLeft(line, "\t"), " @ ")
			if !ok {
				return fmt.Errorf("unreadable frame line: %q", line)
			}
			stack = append(stack, frame{fn: fn})
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if inTransition {
		if err := flush(); err != nil {
			return err
		}
	}
	if events == 0 {
		return errors.New("no trace events in input")
	}
	fmt.Printf("total\t%d\n", total)
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%s\t%d\n", k, counts[k])
	}
	return nil
}

// forkMarker returns "/syscall/forkpipe.go:<line>" for the line of the first
// fcntl call in the toolchain's forkpipe.go.
func forkMarker() (string, error) {
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return "", fmt.Errorf("go env GOROOT: %w", err)
	}
	path := filepath.Join(strings.TrimSpace(string(out)), "src", "syscall", "forkpipe.go")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for i, l := range strings.Split(string(data), "\n") {
		if strings.Contains(l, "fcntl(") && !strings.HasPrefix(strings.TrimSpace(l), "//") {
			return fmt.Sprintf("/syscall/forkpipe.go:%d", i+1), nil
		}
	}
	return "", fmt.Errorf("no fcntl call in %s", path)
}

func classify(stack []frame, root string, testFile map[string]bool) (string, string, string, error) {
	var mod []int
	for i, f := range stack {
		if strings.HasPrefix(f.fn, module) && !strings.HasPrefix(f.fn, module+"internal/cmdrunner.") {
			mod = append(mod, i)
		}
	}
	// site names the module frame at stack index i and the module frame that
	// called it.
	site := func(i int) string {
		s := strings.TrimPrefix(stack[i].fn, module)
		for _, j := range mod {
			if j > i {
				return s + " < " + strings.TrimPrefix(stack[j].fn, module)
			}
		}
		return s
	}
	inner := "-"
	if len(mod) > 0 {
		inner = site(mod[0])
	}
	for _, f := range stack {
		if strings.Contains(f.fn, "/snapshottest.") || strings.HasSuffix(f.fn, ".TestMain") {
			return "shared", pkgOf(f.fn), inner, nil
		}
	}
	testPkg := ""
	for _, i := range mod {
		f := stack[i]
		path := f.file
		if i := strings.LastIndex(path, ":"); i >= 0 {
			path = path[:i]
		}
		isTest, ok := testFile[path]
		if !ok {
			var err error
			isTest, err = testOnly(path, root)
			if err != nil {
				return "", "", "", err
			}
			testFile[path] = isTest
		}
		if !isTest {
			return "tool", pkgOf(f.fn), site(i), nil
		}
		if testPkg == "" {
			testPkg = pkgOf(f.fn)
		}
	}
	if testPkg != "" {
		return "test", testPkg, inner, nil
	}
	return "unknown", "-", "-", nil
}

// pkgOf returns the import path of a function name such as
// github.com/x/y/internal/p.(*T).m.
func pkgOf(fn string) string {
	slash := strings.LastIndex(fn, "/")
	dot := strings.Index(fn[slash+1:], ".")
	if dot < 0 {
		return fn
	}
	return strings.TrimPrefix(fn[:slash+1+dot], module)
}

// testOnly reports whether a source file is a _test.go file or one whose
// build constraint line names the test tag.
func testOnly(path, root string) (bool, error) {
	if !strings.HasPrefix(path, root+string(filepath.Separator)) {
		return false, fmt.Errorf("frame file %s is outside the root", path)
	}
	if strings.HasSuffix(path, "_test.go") {
		return true, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	for _, l := range strings.Split(string(data), "\n") {
		if c, ok := strings.CutPrefix(l, "//go:build "); ok {
			for _, w := range strings.FieldsFunc(c, func(r rune) bool { return !(r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }) {
				if w == "test" {
					return !strings.Contains(c, "!test"), nil
				}
			}
			return false, nil
		}
		if strings.HasPrefix(l, "package ") {
			return false, nil
		}
	}
	return false, nil
}
