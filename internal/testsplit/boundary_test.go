//go:build test

package testsplit

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/isseis/yt2column/internal/godepstest"
)

// The tests in this file run the split against this module itself. They are
// the standing guard of the boundary: a product package that starts to depend
// on development code, or a development package on product code, fails here
// whichever pull request makes it, because internal/testsplit is one of the
// doc-guard packages every pull request runs.

// declaredSharedPackages are the module packages both the product commands
// and the developer tool commands build from. A package that joins or leaves
// this set changes which job's directories a change to it runs, so the set is
// declared here and the test below fails until the declaration is changed
// with it.
var declaredSharedPackages = []string{
	"internal/cachelock/",
	"internal/signalrun/",
	"internal/strictjson/",
}

// realModule is the split of this module, computed once per test binary.
type realModule struct {
	root   string
	lister *Lister
	lists  Lists
	// devCommands is the packages the developer tool commands build from in
	// the host configurations, without the development test packages.
	devCommands map[string]struct{}
}

var (
	realOnce   sync.Once
	realModErr error
	realMod    realModule
)

// loadRealModule returns the split of this module, computing it on first use.
func loadRealModule(t *testing.T) *realModule {
	t.Helper()
	realOnce.Do(func() { realMod, realModErr = computeRealModule() })
	if realModErr != nil {
		t.Fatal(realModErr)
	}
	return &realMod
}

func computeRealModule() (realModule, error) {
	root, err := godepstest.Root()
	if err != nil {
		return realModule{}, err
	}
	lister, err := NewLister(root, os.Environ())
	if err != nil {
		return realModule{}, err
	}
	ctx := context.Background()
	roots := DeclaredRoots()
	lists, err := ComputeLists(ctx, lister, roots)
	if err != nil {
		return realModule{}, err
	}
	if len(roots.DevCommands) == 0 {
		// go list with no pattern would list the current directory.
		return realModule{}, errors.New("no developer tool command is declared")
	}
	devCommands := make(map[string]struct{})
	for _, cfg := range hostConfigs(testTag) {
		if err := lister.addDirs(ctx, devCommands, cfg, depsFlags, roots.DevCommands); err != nil {
			return realModule{}, err
		}
	}
	// go test keys its result cache on the files the test process opened, and
	// the child go list's reads are not among them. Reading every Go package
	// directory and its sources, and walking the directories go sees, makes a
	// new package, a new file, or an edited import invalidate a cached pass.
	dirs := make(map[string]struct{})
	for _, dir := range lists.Head {
		dirs[filepath.Join(lister.root, dir)] = struct{}{}
	}
	if err := godepstest.TrackSources(dirs); err != nil {
		return realModule{}, err
	}
	// The child go list also reads the module files; opening them keys the
	// cache on a changed go directive or requirement.
	// go.sum does not exist while the module has no outside dependency.
	for _, name := range []string{"go.mod", "go.sum"} {
		if _, err := os.ReadFile(filepath.Join(lister.root, name)); err != nil && (name != "go.sum" || !errors.Is(err, fs.ErrNotExist)) {
			return realModule{}, err
		}
	}
	if err := walkGoVisibleDirs(lister.root); err != nil {
		return realModule{}, err
	}
	return realModule{root: lister.root, lister: lister, lists: lists, devCommands: devCommands}, nil
}

// walkGoVisibleDirs lists every directory under root that go could treat as
// a package directory, so a directory added or removed changes what the test
// process read.
func walkGoVisibleDirs(root string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			return nil
		}
		if path != root && (ignoredByGo(entry.Name()+"/") || entry.Name() == "node_modules") {
			return filepath.SkipDir
		}
		_, err = os.ReadDir(path)
		return err
	})
}

// productOnly is the module packages the product commands build from and the
// developer tool commands do not; devOnly is the converse, including what the
// development test packages build from. They are the same sets ComputeLists
// assigns jobs by, derived again here on purpose: the test is an independent
// check of that assignment, not a reuse of it.
func (m *realModule) productOnly() map[string]struct{} {
	return difference(toSet(m.lists.Product), m.devCommands)
}

func (m *realModule) devOnly() map[string]struct{} {
	return difference(toSet(m.lists.Dev), toSet(m.lists.Product))
}

// TestBoundaryJobDependencies checks that no package of the product job has a
// test build that depends on a development-only package, and no package of
// the development job one that depends on a product-only package. The two
// jobs then each build from their own side's directories only, which the
// directories that trigger them rely on.
func TestBoundaryJobDependencies(t *testing.T) {
	m := loadRealModule(t)
	devOnly, productOnly := m.devOnly(), m.productOnly()
	// The sets must hold packages, or the checks below pass on nothing.
	for name, set := range map[string]map[string]struct{}{"product-only": productOnly, "development-only": devOnly} {
		if len(set) == 0 {
			t.Fatalf("no %s package was found", name)
		}
	}
	checks := []struct {
		name      string
		side      Side
		forbidden map[string]struct{}
	}{
		{"product job", SideProduct, devOnly},
		{"development job", SideDev, productOnly},
	}
	ctx := t.Context()
	for _, check := range checks {
		job := m.lists.ProductJob
		if check.side == SideDev {
			job = m.lists.DevJob
		}
		// Every host configuration, with and without the race tag: a file
		// tagged !race adds dependencies only to the build without it.
		for _, cfg := range hostConfigs(testTag) {
			goos := cfg.platform.GOOS + " " + cfg.tags
			listed, err := m.lister.listDirs(ctx, cfg, nil, everyPackage)
			if err != nil {
				t.Fatal(err)
			}
			var patterns []string
			for pkg := range intersection(toSet(job), toSet(listed)) {
				patterns = append(patterns, pattern(pkg))
			}
			slices.Sort(patterns)
			if len(patterns) == 0 {
				t.Fatalf("the %s has no package in the %s build", check.name, goos)
			}
			deps, err := m.lister.listDirs(ctx, cfg, testDepsFlags, patterns)
			if err != nil {
				t.Fatal(err)
			}
			if bad := intersection(toSet(deps), check.forbidden); len(bad) == 0 {
				continue
			}
			// Name the packages that bring the forbidden ones in.
			for _, pattern := range patterns {
				own, err := m.lister.listDirs(ctx, cfg, testDepsFlags, []string{pattern})
				if err != nil {
					t.Fatal(err)
				}
				for _, dir := range sorted(intersection(toSet(own), check.forbidden)) {
					t.Errorf("%s: the test build of %s (%s) depends on %s, a package of the other side", check.name, pattern, goos, dir)
				}
			}
		}
	}
}

// TestBoundaryEveryPackageInOneJob checks (as a regression guard of the job
// assignment, which builds the two jobs from the same listing) that every package of the host
// listing is in exactly one of the two jobs, and that the package directories
// HEAD holds (the directories with a Go file that go does not ignore) are the
// ones the classifier treats as packages.
func TestBoundaryEveryPackageInOneJob(t *testing.T) {
	m := loadRealModule(t)
	product, dev := toSet(m.lists.ProductJob), toSet(m.lists.DevJob)
	if len(product) == 0 || len(dev) == 0 {
		t.Fatalf("a job has no package: product %d, development %d", len(product), len(dev))
	}
	for _, pkg := range m.lists.All {
		_, inProduct := product[pkg]
		_, inDev := dev[pkg]
		if inProduct == inDev {
			t.Errorf("%s is in the product job: %t, in the development job: %t; want exactly one", pkg, inProduct, inDev)
		}
	}

	files := workTreeGoFiles(t, m.root)
	// A directory with a Go file that go does not ignore is a HEAD
	// package directory (ComputePackageDirs lists what the base tree holds
	// that HEAD does not as deleted), and the converse.
	dirs, err := ComputePackageDirs(m.lists.Head, files)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range sorted(dirs.deleted) {
		t.Errorf("%s holds a Go file but go list reports no package there (for example only files a build constraint excludes): the classifier would treat it as a deleted package", dir)
	}
	withFile := make(map[string]struct{})
	for _, file := range files {
		if slash := strings.LastIndexByte(file, '/'); slash >= 0 {
			withFile[file[:slash+1]] = struct{}{}
		}
	}
	for _, dir := range m.lists.Head {
		if _, ok := withFile[dir]; !ok {
			t.Errorf("%s is a package directory in the listing but holds no Go file", dir)
		}
	}
}

// TestBoundaryDeclarations checks the declarations against the module: the
// shared packages, that every declared root exists, and that every command
// is declared exactly once.
func TestBoundaryDeclarations(t *testing.T) {
	m := loadRealModule(t)

	shared := sorted(intersection(toSet(m.lists.Product), m.devCommands))
	if want := slices.Sorted(slices.Values(declaredSharedPackages)); !slices.Equal(shared, want) {
		t.Errorf("shared packages = %q, declared %q: declare the change in declaredSharedPackages", shared, want)
	}

	head := toSet(m.lists.Head)
	roots := DeclaredRoots()
	for _, group := range [][]string{roots.Product, roots.ProductWasm, roots.DevCommands, roots.DevTestPackages} {
		if len(group) == 0 {
			t.Error("a declaration of roots is empty")
		}
		for _, root := range group {
			if _, ok := head[strings.TrimPrefix(root, "./")+"/"]; !ok {
				t.Errorf("declared root %s is not a package of the module", root)
			}
		}
	}

	declared := make(map[string]int)
	for _, group := range [][]string{roots.Product, roots.ProductWasm, roots.DevCommands} {
		for _, root := range group {
			declared[strings.TrimPrefix(root, "./")+"/"]++
		}
	}
	commands := 0
	for _, dir := range m.lists.Head {
		if !strings.HasPrefix(dir, commandsDir) {
			continue
		}
		commands++
		if n := declared[dir]; n != 1 {
			t.Errorf("command %s is declared %d times in ProductRoots, ProductWasmRoots, and DevCommands, want 1", dir, n)
		}
	}
	if commands == 0 {
		t.Error("the module lists no command")
	}
}

// TestBoundaryExampleDirectories checks the directories a change to the
// obvious product and development packages runs: a product package's
// directory does not run the development job, and the reverse.
//
// The directory names are examples chosen in the requirements; when one of
// these packages is renamed or removed, update the lists below.
func TestBoundaryExampleDirectories(t *testing.T) {
	m := loadRealModule(t)
	triggers := m.lists.Triggers
	for _, dir := range []string{"internal/writer/", "internal/transcript/", "internal/ytdlpsource/"} {
		if _, ok := triggers.product[dir]; !ok {
			t.Errorf("%s does not run the product job", dir)
		}
		if _, ok := triggers.dev[dir]; ok {
			t.Errorf("%s runs the development job", dir)
		}
	}
	for _, dir := range []string{"internal/chief/", "internal/privatefile/"} {
		if _, ok := triggers.dev[dir]; !ok {
			t.Errorf("%s does not run the development job", dir)
		}
		if _, ok := triggers.product[dir]; ok {
			t.Errorf("%s runs the product job", dir)
		}
	}
}

// embedFormat prints a package's directory and every file its embed
// directives name, tab separated.
const embedFormat = "{{.Dir}}{{range .EmbedFiles}}\t{{.}}{{end}}{{range .TestEmbedFiles}}\t{{.}}{{end}}{{range .XTestEmbedFiles}}\t{{.}}{{end}}"

// TestBoundaryNoHiddenReads checks the two reads the compile dependencies do
// not show, which rule R4's deepest-package assignment would send to the wrong
// job: a symbolic link under a package directory, and an embedded file that
// belongs to another package's directory.
func TestBoundaryNoHiddenReads(t *testing.T) {
	m := loadRealModule(t)
	head := toSet(m.lists.Head)

	out := runGit(t, m.root, "ls-files", "-s", "-z")
	links := 0
	for entry := range bytes.SplitSeq(out, []byte{0}) {
		meta, path, ok := strings.Cut(string(entry), "\t")
		if !ok {
			continue
		}
		if mode, _, _ := strings.Cut(meta, " "); mode != "120000" {
			continue
		}
		links++
		if dir, ok := deepestDir(head, path); ok {
			t.Errorf("%s is a symbolic link under the package directory %s: the file it points to is read without a compile dependency", path, dir)
		}
	}
	t.Logf("tracked symbolic links: %d", links)

	ctx := t.Context()
	configs := append(hostConfigs(testTag), wasmConfig)
	for _, cfg := range configs {
		// -test fills TestEmbedFiles and XTestEmbedFiles; without it go list
		// leaves both empty. It also lists each package's test variants, so a
		// violation is reported once.
		out, err := m.lister.runner(cfg.platform).Run(ctx, "go", "list", "-test", "-tags", cfg.tags, "-f", embedFormat, "./...")
		if err != nil {
			t.Fatal(err)
		}
		packages := 0
		reported := make(map[string]struct{})
		for line := range strings.Lines(string(out)) {
			fields := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
			dir, err := m.lister.relDir(fields[0])
			if err != nil {
				t.Fatal(err)
			}
			packages++
			for _, file := range fields[1:] {
				if got, _ := deepestDir(head, dir+file); got != dir {
					key := dir + "\t" + file
					if _, done := reported[key]; done {
						continue
					}
					reported[key] = struct{}{}
					t.Errorf("%s (%s) embeds %s, which belongs to the package directory %q", dir, cfg.platform, file, got)
				}
			}
		}
		if packages == 0 {
			t.Fatalf("go list printed no package for %s", cfg.platform)
		}
	}
}

// workTreeGoFiles returns the Go files in the work tree that git does not
// ignore (tracked, staged, or new), relative to root: the set go list sees
// in CI's checkout, and in a local run before the new files are added. A path
// git still lists but the work tree no longer holds (a deletion not yet
// staged) is left out.
func workTreeGoFiles(t *testing.T, root string) []string {
	t.Helper()
	out := runGit(t, root, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "*.go")
	var files []string
	for file := range bytes.SplitSeq(out, []byte{0}) {
		if len(file) == 0 {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, string(file))); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			t.Fatal(err)
		}
		files = append(files, string(file))
	}
	if len(files) == 0 {
		t.Fatal("the work tree holds no Go file")
	}
	return files
}

// runGit runs git in root and returns its standard output.
func runGit(t *testing.T, root string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return out
}

// intersection returns the members both sets hold.
func intersection(a, b map[string]struct{}) map[string]struct{} {
	out := make(map[string]struct{})
	for k := range a {
		if _, ok := b[k]; ok {
			out[k] = struct{}{}
		}
	}
	return out
}
