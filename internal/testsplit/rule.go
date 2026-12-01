package testsplit

import (
	"slices"
	"strconv"
	"strings"
)

// Rule is the row of the classification table a changed path matched.
type Rule int

// The rules, in the order they are tried. RuleUnset is the zero value and
// never the result of a classification.
const (
	RuleUnset      Rule = iota // never returned for a classified path
	RuleClassifier             // R1: classifier files and build configuration
	RuleClaude                 // R2: under .claude/
	RuleDeletedPkg             // R3: under a package directory the change removed
	RulePackage                // R4: under a package directory at HEAD
	RuleExtension              // R5: under extension/
	RuleNonCode                // R6: non-code
	RuleOther                  // R7: anything else
)

// String returns the rule's row name, R1 to R7, for the log. A value outside
// the table prints as "R?".
func (r Rule) String() string {
	if r < RuleClassifier || r > RuleOther {
		return "R?"
	}
	return "R" + strconv.Itoa(int(r))
}

// buildConfigFiles are the build configuration files at the repository root
// that run both jobs (rule R1).
var buildConfigFiles = []string{"go.mod", "go.sum", "Makefile", ".golangci.yml", ".pre-commit-config.yaml"}

// classifierScripts are the scripts check-changes runs next to the classifier
// (rule R1).
var classifierScripts = []string{"extension/scripts/wasm-dep-dirs.sh", "extension/scripts/has-extension-changes.sh"}

const (
	workflowsDir = ".github/workflows/"
	claudeDir    = ".claude/"
	extensionDir = "extension/"
	docsDir      = "docs/"
	licenseFile  = "LICENSE"
	markdownExt  = ".md"
)

// isClassifierPath reports whether path is a file of rule R1.
func isClassifierPath(path string) bool {
	if slices.Contains(buildConfigFiles, path) || slices.Contains(classifierScripts, path) {
		return true
	}
	if strings.HasPrefix(path, workflowsDir) {
		return true
	}
	return slices.ContainsFunc(ClassifierDirs(), func(dir string) bool { return strings.HasPrefix(path, dir) })
}

// isNonCodePath reports whether path is a file of rule R6, once the rules
// above it did not match.
func isNonCodePath(path string) bool {
	return strings.HasSuffix(path, markdownExt) || strings.HasPrefix(path, docsDir) || path == licenseFile
}

// PackageDirs holds the HEAD and deleted package directories, each relative
// to the repository root and ending in "/". It can be made only by
// ComputePackageDirs or by ParsePackageDirs, which validate the lists, so a
// PackageDirs value always holds lists in the accepted form.
//
// The zero value, and the value a failed constructor returns, holds no list:
// its Rule returns RuleOther for every path, so a caller that keeps it by
// mistake runs both jobs and never treats a file as non-code.
type PackageDirs struct {
	head    map[string]struct{}
	deleted map[string]struct{}
	valid   bool
}

// Rule returns the rule path matches. A path is compared as bytes, never
// normalized: a package directory matches only at a directory boundary
// because every directory ends in "/".
func (d PackageDirs) Rule(path string) Rule {
	rule, _ := d.classify(path)
	return rule
}

// classify returns the rule path matches and, for R3 and R4, the deepest
// package directory that holds it.
//
// Contract: the first matching row of R1 to R7 wins, so a path under
// .claude/ is R2 even when it ends in .md, and a .md file under a package
// directory is R4, not R6.
func (d PackageDirs) classify(path string) (Rule, string) {
	if !d.valid {
		return RuleOther, ""
	}
	if isClassifierPath(path) {
		return RuleClassifier, ""
	}
	if strings.HasPrefix(path, claudeDir) {
		return RuleClaude, ""
	}
	if dir, ok := deepestDir(d.deleted, path); ok {
		return RuleDeletedPkg, dir
	}
	if dir, ok := deepestDir(d.head, path); ok {
		return RulePackage, dir
	}
	if strings.HasPrefix(path, extensionDir) {
		return RuleExtension, ""
	}
	if isNonCodePath(path) {
		return RuleNonCode, ""
	}
	return RuleOther, ""
}

// deepestDir returns the longest prefix of path that ends in "/" and is in
// dirs. Only prefixes ending at a "/" are tried, so "internal/llm/" never
// matches "internal/llmx/a.go".
func deepestDir(dirs map[string]struct{}, path string) (string, bool) {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] != '/' {
			continue
		}
		if _, ok := dirs[path[:i+1]]; ok {
			return path[:i+1], true
		}
	}
	return "", false
}

// Jobs is the set of Go test jobs a change needs. The lint job runs when
// either is set.
type Jobs struct {
	Product bool
	Dev     bool
}

// Lint reports whether the lint job runs.
func (j Jobs) Lint() bool { return j.Product || j.Dev }

// Decision is the classification of one changed path, kept for the log.
type Decision struct {
	Path string
	Rule Rule
	// Dir is the package directory R3 or R4 chose, empty for the other rules.
	Dir  string
	Jobs Jobs
}

// Triggers holds the package directories that trigger each Go test job: the
// directories of every module package the job's test builds depend on. It can
// be made only by newTriggers (ComputeLists calls it).
type Triggers struct {
	product map[string]struct{}
	dev     map[string]struct{}
}

// newTriggers returns the triggers of the two jobs.
func newTriggers(product, dev []string) Triggers {
	return Triggers{product: toSet(product), dev: toSet(dev)}
}

// Jobs returns the jobs the changed paths need, and the decision for each
// path in order.
//
// Contract: R1, R3, and R7 run both jobs; R2 runs the development job; R4 runs
// every job whose trigger directories hold the package directory, and both
// when none does (for example a package only an integration build lists); R5
// and R6 run neither.
func (t Triggers) Jobs(dirs PackageDirs, paths []string) (Jobs, []Decision) {
	var all Jobs
	decisions := make([]Decision, 0, len(paths))
	for _, path := range paths {
		rule, dir := dirs.classify(path)
		var jobs Jobs
		switch rule {
		case RuleClassifier, RuleDeletedPkg, RuleOther:
			jobs = Jobs{Product: true, Dev: true}
		case RuleClaude:
			jobs = Jobs{Dev: true}
		case RulePackage:
			_, jobs.Product = t.product[dir]
			_, jobs.Dev = t.dev[dir]
			if !jobs.Product && !jobs.Dev {
				jobs = Jobs{Product: true, Dev: true}
			}
		case RuleExtension, RuleNonCode:
		default:
			// classify returns only the rules above; an unknown one runs both.
			jobs = Jobs{Product: true, Dev: true}
		}
		all.Product = all.Product || jobs.Product
		all.Dev = all.Dev || jobs.Dev
		decisions = append(decisions, Decision{Path: path, Rule: rule, Dir: dir, Jobs: jobs})
	}
	return all, decisions
}

// toSet returns the members of items as a set.
func toSet(items []string) map[string]struct{} {
	set := make(map[string]struct{}, len(items))
	for _, item := range items {
		set[item] = struct{}{}
	}
	return set
}
