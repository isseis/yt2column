//go:build test

package testsplit

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// fakeModule answers go list the way the go command would for a small
// synthetic module, so ComputeLists can be checked without the real module.
// Each package is a directory relative to the root, ending in "/".
type fakeModule struct {
	t    *testing.T
	root string
	// listed is what go list -tags <tags> ./... prints, per "GOOS tags".
	listed map[string][]string
	// deps and testDeps are each package's module dependencies (itself
	// included) in its non-test and its test build. They are the same in
	// every configuration that lists the package.
	deps     map[string][]string
	testDeps map[string][]string
	// raceTestDeps are added to testDeps with the race tag.
	raceTestDeps map[string][]string
	// calls records every call as "GOOS tags flags patterns".
	calls []string
}

// runnerFor returns a runner that answers as fakeModule for one platform.
func (m *fakeModule) runnerFor(p platform) cmdrunner.Runner {
	return fakeRunnerFunc(func(_ context.Context, name string, args ...string) ([]byte, error) {
		return m.answer(p, name, args)
	})
}

type fakeRunnerFunc func(ctx context.Context, name string, args ...string) ([]byte, error)

func (f fakeRunnerFunc) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return f(ctx, name, args...)
}

// answer parses "list -tags T [-deps] [-test] -f F patterns..." and prints
// the matching directories, with an empty line standing for a standard
// library package as dirFormat prints it.
func (m *fakeModule) answer(p platform, name string, args []string) ([]byte, error) {
	m.t.Helper()
	if name != "go" || len(args) < 3 || args[0] != "list" || args[1] != "-tags" {
		m.t.Fatalf("unexpected command %s %q", name, args)
	}
	tags := args[2]
	rest := args[3:]
	var deps, test bool
	for len(rest) > 0 && rest[0] != "-f" {
		switch rest[0] {
		case "-deps":
			deps = true
		case "-test":
			test = true
		default:
			m.t.Fatalf("unexpected flag %q in %q", rest[0], args)
		}
		rest = rest[1:]
	}
	if len(rest) == 2 && rest[1] == dirFormat {
		m.t.Fatalf("a listing ran with no pattern, which lists the current directory: %q", args)
	}
	if len(rest) < 3 || rest[1] != dirFormat {
		m.t.Fatalf("missing -f %q in %q", dirFormat, args)
	}
	patterns := rest[2:]
	m.calls = append(m.calls, fmt.Sprintf("%s %s %v %v %s", p.GOOS, tags, deps, test, strings.Join(patterns, " ")))

	listed, ok := m.listed[p.GOOS+" "+tags]
	if !ok {
		m.t.Fatalf("no listing for %s %s", p.GOOS, tags)
	}
	out := map[string]struct{}{}
	for _, pat := range patterns {
		if pat == "./..." {
			for _, pkg := range listed {
				out[pkg] = struct{}{}
			}
			continue
		}
		pkg := strings.TrimPrefix(pat, "./") + "/"
		if !slices.Contains(listed, pkg) {
			// The go command fails on a package the configuration excludes;
			// this failure is what checks that only listed packages are passed.
			return nil, fmt.Errorf("build constraints exclude all Go files in %s", pkg)
		}
		switch {
		case deps && test:
			addListed(out, m.testDeps[pkg], listed)
			if strings.HasSuffix(tags, ",race") {
				addListed(out, m.raceTestDeps[pkg], listed)
			}
		case deps:
			addListed(out, m.deps[pkg], listed)
		default:
			out[pkg] = struct{}{}
		}
	}
	var b strings.Builder
	b.WriteString("\n") // a standard library package
	for _, pkg := range slices.Sorted(maps.Keys(out)) {
		b.WriteString(filepath.Join(m.root, filepath.FromSlash(pkg)) + "\n")
	}
	return []byte(b.String()), nil
}

// addListed adds the dependencies the configuration lists: a package the
// configuration excludes is never a dependency there.
func addListed(out map[string]struct{}, deps, listed []string) {
	for _, d := range deps {
		if slices.Contains(listed, d) {
			out[d] = struct{}{}
		}
	}
}

// newFakeModule creates the module's directories under a temporary root,
// since the lister resolves every printed directory on disk.
func newFakeModule(t *testing.T) *fakeModule {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// cmd/p is the product root, cmd/w the js/wasm product root, cmd/d the
	// development root. internal/s is shared. internal/po and internal/do
	// belong to one side. internal/hp, internal/hd, and internal/hn belong
	// to neither side, and their tests import a product-only package, a
	// development-only package, and nothing of either side; internal/hb's
	// test imports one of each. internal/lx, internal/lxdep, and the helper
	// internal/lxh exist on linux only, internal/wo on js/wasm only, and
	// internal/integ in the integration listing only. internal/dt is a
	// development test package whose test-tagged helper imports the
	// product-only internal/po. internal/rdep exists only with the race tag,
	// and internal/s's test imports it there. internal/hr belongs to neither
	// side; its test imports the development-only internal/do, and with the
	// race tag also the product-only internal/po.
	base := []string{
		"cmd/d/", "cmd/p/", "internal/do/", "internal/dt/", "internal/hb/", "internal/hd/", "internal/hn/", "internal/hr/",
		"internal/hp/", "internal/po/", "internal/s/",
	}
	linux := append(slices.Clone(base), "internal/lx/", "internal/lxdep/", "internal/lxh/")
	linuxRace := append(slices.Clone(linux), "internal/rdep/")
	darwinRace := append(slices.Clone(base), "internal/rdep/")
	m := &fakeModule{
		t:    t,
		root: root,
		listed: map[string][]string{
			"linux test":              linux,
			"linux test,race":         linuxRace,
			"darwin test":             base,
			"darwin test,race":        darwinRace,
			"linux integration":       append(slices.Clone(linux), "internal/integ/"),
			"linux integration,race":  linux,
			"darwin integration":      base,
			"darwin integration,race": base,
			"js test":                 {"cmd/p/", "cmd/w/", "internal/po/", "internal/s/", "internal/wo/"},
		},
		deps: map[string][]string{
			"cmd/p/":       {"cmd/p/", "internal/po/", "internal/s/"},
			"cmd/w/":       {"cmd/w/", "internal/wo/", "internal/s/"},
			"cmd/d/":       {"cmd/d/", "internal/do/", "internal/s/"},
			"internal/dt/": {"internal/dt/", "internal/po/"},
		},
		testDeps: map[string][]string{
			"cmd/d/":          {"cmd/d/", "internal/do/", "internal/s/"},
			"cmd/p/":          {"cmd/p/", "internal/po/", "internal/s/"},
			"internal/dt/":    {"internal/dt/", "internal/po/"},
			"internal/do/":    {"internal/do/"},
			"internal/hb/":    {"internal/hb/", "internal/do/", "internal/po/"},
			"internal/hd/":    {"internal/hd/", "internal/do/"},
			"internal/hr/":    {"internal/hr/", "internal/do/"},
			"internal/hn/":    {"internal/hn/", "internal/s/"},
			"internal/hp/":    {"internal/hp/", "internal/po/"},
			"internal/lx/":    {"internal/lx/", "internal/lxdep/"},
			"internal/lxdep/": {"internal/lxdep/"},
			"internal/lxh/":   {"internal/lxh/"},
			"internal/po/":    {"internal/po/"},
			"internal/rdep/":  {"internal/rdep/"},
			"internal/s/":     {"internal/s/", "internal/rdep/"},
		},
	}
	m.raceTestDeps = map[string][]string{"internal/hr/": {"internal/po/"}}
	// cmd/d reaches internal/lx on linux only.
	m.deps["cmd/d/"] = append(m.deps["cmd/d/"], "internal/lx/", "internal/lxdep/")
	for pkg := range m.allDirs() {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(pkg)), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func (m *fakeModule) allDirs() map[string]struct{} {
	dirs := map[string]struct{}{}
	for _, pkgs := range m.listed {
		for _, pkg := range pkgs {
			dirs[pkg] = struct{}{}
		}
	}
	return dirs
}

func (m *fakeModule) lister() *Lister {
	return &Lister{root: m.root, runner: m.runnerFor, limits: defaultListLimits()}
}

var fakeRoots = Roots{
	Product:         []string{"./cmd/p"},
	ProductWasm:     []string{"./cmd/w"},
	DevCommands:     []string{"./cmd/d"},
	DevTestPackages: []string{"./internal/dt"},
}

func TestComputeLists(t *testing.T) {
	m := newFakeModule(t)
	lists, err := ComputeLists(t.Context(), m.lister(), fakeRoots)
	if err != nil {
		t.Fatalf("ComputeLists: %v", err)
	}

	checks := []struct {
		name      string
		got, want []string
	}{
		{"Product", lists.Product, []string{"cmd/p/", "cmd/w/", "internal/po/", "internal/s/", "internal/wo/"}},
		// internal/dt's helper reaches internal/po, which stays product-only
		// because the development test packages do not count for it.
		{"Dev", lists.Dev, []string{"cmd/d/", "internal/do/", "internal/dt/", "internal/lx/", "internal/lxdep/", "internal/po/", "internal/s/"}},
		{"All", lists.All, []string{"cmd/d/", "cmd/p/", "internal/do/", "internal/dt/", "internal/hb/", "internal/hd/", "internal/hn/", "internal/hp/", "internal/hr/", "internal/lx/", "internal/lxdep/", "internal/lxh/", "internal/po/", "internal/rdep/", "internal/s/"}},
		// internal/s is shared and internal/hn imports neither side: both go
		// to the product job. internal/hp's test imports a product-only
		// package, internal/hd's a development-only one, and internal/hb's
		// both, which goes to the product job. The race-only internal/rdep
		// belongs to neither side. internal/hr's race build imports a
		// product-only package, which every host configuration's union sees.
		{"ProductJob", lists.ProductJob, []string{"cmd/p/", "internal/hb/", "internal/hn/", "internal/hp/", "internal/hr/", "internal/lxh/", "internal/po/", "internal/rdep/", "internal/s/"}},
		{"DevJob", lists.DevJob, []string{"cmd/d/", "internal/do/", "internal/dt/", "internal/hd/", "internal/lx/", "internal/lxdep/"}},
		{"Head", lists.Head, []string{"cmd/d/", "cmd/p/", "cmd/w/", "internal/do/", "internal/dt/", "internal/hb/", "internal/hd/", "internal/hn/", "internal/hp/", "internal/hr/", "internal/integ/", "internal/lx/", "internal/lxdep/", "internal/lxh/", "internal/po/", "internal/rdep/", "internal/s/", "internal/wo/"}},
	}
	for _, c := range checks {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}

	// The trigger directories: internal/s is in both jobs' test builds, the
	// js/wasm-only internal/wo and cmd/w run the product job, and the
	// linux-only internal/lxdep runs the development job.
	dirs, err := ComputePackageDirs(lists.Head, nil)
	if err != nil {
		t.Fatalf("ComputePackageDirs: %v", err)
	}
	both := Jobs{Product: true, Dev: true}
	for path, want := range map[string]Jobs{
		"internal/s/a.go": both,
		// internal/dt, in the development job, tests with internal/po.
		"internal/po/a.go": both,
		"internal/dt/a.go": {Dev: true},
		// Only internal/s's race build imports internal/rdep.
		"internal/rdep/a.go": {Product: true},
		"internal/wo/a.go":   {Product: true},
		"cmd/w/a.go":         {Product: true},
		"internal/hp/a.go":   {Product: true},
		// internal/hb, in the product job, tests with internal/do.
		"internal/do/a.go":    both,
		"internal/lxdep/a.go": {Dev: true},
		"internal/hd/a.go":    {Dev: true},
		"internal/integ/a.go": both,
	} {
		if got, _ := lists.Triggers.Jobs(dirs, []string{path}); got != want {
			t.Errorf("Jobs(%q) = %+v, want %+v", path, got, want)
		}
	}
}

func TestComputeListsSkipsEmptyRootGroup(t *testing.T) {
	// An empty group (as DevTestPackages is before its packages exist) is not
	// listed; the fake fails a listing that has no pattern.
	roots := fakeRoots
	roots.DevTestPackages = nil
	roots.ProductWasm = nil
	if _, err := ComputeLists(t.Context(), newFakeModule(t).lister(), roots); err != nil {
		t.Fatalf("ComputeLists with empty root groups: %v", err)
	}
}
