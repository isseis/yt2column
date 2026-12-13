package testsplit

import (
	"context"
	"maps"
	"slices"
	"strings"
)

// Lists is the module's split into the product and development sides and the
// two Go test jobs. Every directory is relative to the repository root and
// ends in "/"; every list is sorted.
type Lists struct {
	// Product and Dev are the packages the product and development roots
	// reach through their non-test build dependencies (-tags test).
	Product []string
	Dev     []string
	// All is every package go list -tags test ./... lists in a host
	// configuration. Packages only js/wasm builds are not in it.
	All []string
	// ProductJob and DevJob split All between the two test jobs.
	ProductJob []string
	DevJob     []string
	// Head is every HEAD package directory: the test and integration
	// listings of the host configurations and the js/wasm test listing.
	Head []string
	// Triggers holds the directories that run each job.
	Triggers Triggers
	// listedByGOOS is, per host GOOS, the packages its race listing
	// (-tags test,race) holds. The lists are built from this listing, so they
	// hold what a -race run builds there; the local make targets themselves
	// run without -race.
	listedByGOOS map[string]map[string]struct{}
}

// ComputeLists computes the lists for roots with go list.
//
// Contract: the product side is the union of the host configurations'
// dependencies of roots.Product and the js/wasm dependencies of
// roots.ProductWasm; the development side is the union of the host
// configurations' dependencies of the development roots. A product-only
// package is one the developer tool commands do not reach (the development
// test packages are not counted), and a development-only package one the
// product roots do not reach; each goes to its side's job. A package of both sides or of neither
// goes by its test build's dependencies: to the product job when they include
// a product-only package, else to the development job when they include a
// development-only package, else to the product job. A job's trigger
// directories are, in each host configuration, the directories of its
// packages' test build dependencies (only its packages that configuration
// lists are passed, since go list fails on a package the configuration
// excludes), joined across the configurations; the product job also gets the
// js/wasm-only package directories. Any go list failure is returned.
func ComputeLists(ctx context.Context, l *Lister, roots Roots) (Lists, error) {
	sides, err := l.listSides(ctx, roots)
	if err != nil {
		return Lists{}, err
	}
	productJob, devJob, err := l.assignJobs(ctx, sides)
	if err != nil {
		return Lists{}, err
	}
	productTriggers := difference(sides.wasm, sides.all)
	devTriggers := make(map[string]struct{})
	listedByGOOS := make(map[string]map[string]struct{})
	for i, cfg := range hostConfigs(testTag) {
		if cfg.tags == raceTestTags {
			// The lists are built from the race listing, which holds what a
			// go test -race run builds: a package of !race files only is not
			// listed. The local make targets run without -race.
			listedByGOOS[cfg.platform.GOOS] = sides.listed[i]
		}
		if err := l.addJobTriggers(ctx, productTriggers, cfg, productJob, sides.listed[i]); err != nil {
			return Lists{}, err
		}
		if err := l.addJobTriggers(ctx, devTriggers, cfg, devJob, sides.listed[i]); err != nil {
			return Lists{}, err
		}
	}
	return Lists{
		Product:    sorted(sides.product),
		Dev:        sorted(sides.dev),
		All:        sorted(sides.all),
		ProductJob: sorted(productJob),
		DevJob:     sorted(devJob),
		Head:       sorted(sides.head),
		Triggers:   newTriggers(sorted(productTriggers), sorted(devTriggers)),

		listedByGOOS: listedByGOOS,
	}, nil
}

// Side names one of the two Go test jobs.
type Side int

// The sides. SideUnset is the zero value and names no job.
const (
	SideUnset Side = iota
	SideProduct
	SideDev
)

// JobPatterns returns the packages of side's job that goos builds, as
// package patterns ("./internal/writer"), sorted.
//
// Contract: only the packages a listing for goos holds are returned, so go
// test on a goos host is never given a package only another OS builds. A
// goos with no listing, and SideUnset, return nothing.
func (l Lists) JobPatterns(side Side, goos string) []string {
	var job []string
	switch side {
	case SideProduct:
		job = l.ProductJob
	case SideDev:
		job = l.DevJob
	default:
		return nil
	}
	listed := l.listedByGOOS[goos]
	var patterns []string
	for _, pkg := range job {
		if _, ok := listed[pkg]; ok {
			patterns = append(patterns, pattern(pkg))
		}
	}
	// Dropping the trailing "/" can change the order ("a-b/" sorts before
	// "a/", "./a" before "./a-b"), so the patterns are sorted again.
	slices.Sort(patterns)
	return patterns
}

var (
	depsFlags     = []string{"-deps"}
	testDepsFlags = []string{"-deps", "-test"}
	everyPackage  = []string{"./..."}
)

// sides is what the listings before the job assignment found.
type sides struct {
	product, dev, all, head, wasm map[string]struct{}
	// devCommands is the development side reached from the developer tool
	// commands alone. A product package only the development test packages
	// reach is still product-only: they are not roots for that purpose, so
	// the boundary check can find a moved test that imports product code.
	devCommands map[string]struct{}
	// listed holds, per host configuration in hostConfigs order, the
	// packages its listing holds.
	listed []map[string]struct{}
}

// listSides runs the listings of the two sides, of every package, and of
// the HEAD package directories.
func (l *Lister) listSides(ctx context.Context, roots Roots) (sides, error) {
	host := hostConfigs(testTag)
	integration := hostConfigs(integrationTag)
	s := sides{
		product:     map[string]struct{}{},
		dev:         map[string]struct{}{},
		devCommands: map[string]struct{}{},
		all:         map[string]struct{}{},
		head:        map[string]struct{}{},
		wasm:        map[string]struct{}{},
		listed:      make([]map[string]struct{}, len(host)),
	}
	for i, cfg := range host {
		s.listed[i] = map[string]struct{}{}
		for _, run := range []struct {
			set      map[string]struct{}
			cfg      buildConfig
			flags    []string
			patterns []string
		}{
			{s.product, cfg, depsFlags, roots.Product},
			{s.devCommands, cfg, depsFlags, roots.DevCommands},
			{s.dev, cfg, depsFlags, roots.DevTestPackages},
			{s.listed[i], cfg, nil, everyPackage},
			{s.head, integration[i], nil, everyPackage},
		} {
			if len(run.patterns) == 0 {
				// go list with no pattern lists the current directory.
				continue
			}
			if err := l.addDirs(ctx, run.set, run.cfg, run.flags, run.patterns); err != nil {
				return sides{}, err
			}
		}
		maps.Copy(s.all, s.listed[i])
	}
	maps.Copy(s.dev, s.devCommands)
	if len(roots.ProductWasm) > 0 {
		if err := l.addDirs(ctx, s.product, wasmConfig, depsFlags, roots.ProductWasm); err != nil {
			return sides{}, err
		}
	}
	if err := l.addDirs(ctx, s.wasm, wasmConfig, nil, everyPackage); err != nil {
		return sides{}, err
	}
	maps.Copy(s.head, s.all)
	maps.Copy(s.head, s.wasm)
	return s, nil
}

// assignJobs splits every package between the two jobs.
func (l *Lister) assignJobs(ctx context.Context, s sides) (productJob, devJob map[string]struct{}, err error) {
	productOnly := difference(s.product, s.devCommands)
	devOnly := difference(s.dev, s.product)
	productJob = map[string]struct{}{}
	devJob = map[string]struct{}{}
	for _, pkg := range sorted(s.all) {
		if _, ok := productOnly[pkg]; ok {
			productJob[pkg] = struct{}{}
			continue
		}
		if _, ok := devOnly[pkg]; ok {
			devJob[pkg] = struct{}{}
			continue
		}
		deps := map[string]struct{}{}
		for i, cfg := range hostConfigs(testTag) {
			if _, ok := s.listed[i][pkg]; !ok {
				continue
			}
			if err := l.addDirs(ctx, deps, cfg, testDepsFlags, []string{pattern(pkg)}); err != nil {
				return nil, nil, err
			}
		}
		switch {
		case intersects(deps, productOnly):
			productJob[pkg] = struct{}{}
		case intersects(deps, devOnly):
			devJob[pkg] = struct{}{}
		default:
			productJob[pkg] = struct{}{}
		}
	}
	return productJob, devJob, nil
}

// addJobTriggers adds to triggers the directories of the test build
// dependencies of the job's packages that cfg lists.
func (l *Lister) addJobTriggers(ctx context.Context, triggers map[string]struct{}, cfg buildConfig, job, listed map[string]struct{}) error {
	var patterns []string
	for _, pkg := range sorted(job) {
		if _, ok := listed[pkg]; ok {
			patterns = append(patterns, pattern(pkg))
		}
	}
	if len(patterns) == 0 {
		return nil
	}
	return l.addDirs(ctx, triggers, cfg, testDepsFlags, patterns)
}

// addDirs runs one listing and adds its directories to set.
func (l *Lister) addDirs(ctx context.Context, set map[string]struct{}, cfg buildConfig, flags, patterns []string) error {
	dirs, err := l.listDirs(ctx, cfg, flags, patterns)
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		set[dir] = struct{}{}
	}
	return nil
}

// pattern returns the go package pattern of a directory: "internal/writer/"
// becomes "./internal/writer".
func pattern(dir string) string {
	return "./" + strings.TrimSuffix(dir, "/")
}

// difference returns the members of a that are not in b.
func difference(a, b map[string]struct{}) map[string]struct{} {
	out := make(map[string]struct{})
	for k := range a {
		if _, ok := b[k]; !ok {
			out[k] = struct{}{}
		}
	}
	return out
}

// intersects reports whether a and b share a member.
func intersects(a, b map[string]struct{}) bool {
	for k := range a {
		if _, ok := b[k]; ok {
			return true
		}
	}
	return false
}

// sorted returns the members of set in order.
func sorted(set map[string]struct{}) []string {
	return slices.Sorted(maps.Keys(set))
}
