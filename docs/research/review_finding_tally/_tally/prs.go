package main

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/planmarker"
	"github.com/isseis/yt2column/internal/tasknaming"
)

// Group is a comparison group: the roles of the cross-check runs a PR had
// before it was created.
type Group string

// The groups, in the order of precedence.
const (
	GroupHeavy       Group = "heavy-run"
	GroupLight       Group = "light-run"
	GroupUnknownRole Group = "unknown-role-run"
	GroupNoRun       Group = "no-run"
)

// PRKind is the kind of a task PR.
type PRKind string

// The kinds. PRKindOutside is a PR that is not in the population of the
// comparison.
const (
	PRKindOutside  PRKind = ""
	PRKindTaskDocs PRKind = "task-docs"
	PRKindPlan     PRKind = "plan"
	PRKindImpl     PRKind = "implementation"
	PRKindOther    PRKind = "other"
)

// checkPopulationStart stops when the population would start before the period
// of the store: the PRs in between were never fetched.
func checkPopulationStart(start time.Time, record fetchRecord) error {
	if start.Before(record.Since) {
		return &StopError{Rule: ErrSinceBeforeFetch, Cause: "fetch again with an earlier --since"}
	}
	return nil
}

// scopedTitle is the form of a PR title whose prefix has a scope.
var scopedTitle = regexp.MustCompile(`^(?:` + prefixTypes + `)\(([a-z0-9-]+)\): [^ ]`)

// titleTask returns the number of the task a PR title names as its scope.
func titleTask(title string) (tasknaming.Number, bool) {
	m := scopedTitle.FindStringSubmatch(title)
	if m == nil {
		return tasknaming.Number{}, false
	}
	number, err := tasknaming.ParseNumber(m[1])
	return number, err == nil
}

// Places of the task documents.
const (
	taskDocsPrefix = "docs/tasks/"
	planFile       = "03_implementation_plan.md"
	planPathspec   = ":(top,glob)" + taskDocsPrefix + "*/" + planFile
)

// addsTaskDoc reports whether the PR added one of the documents names of task.
func addsTaskDoc(files []changedFile, task tasknaming.Number, names ...string) bool {
	return slices.ContainsFunc(files, func(f changedFile) bool {
		rest, ok := strings.CutPrefix(f.Path, taskDocsPrefix)
		dir, name, _ := strings.Cut(rest, "/")
		number, isTask := tasknaming.ParseTaskDir(dir)
		return ok && isTask && number == task && f.ChangeType == "ADDED" && slices.Contains(names, name)
	})
}

// prKind returns the kind of an expected PR of the repository repo, for a
// population that starts at start. An error names the PR.
func prKind(ctx context.Context, git gitClient, repo string, start time.Time, pr prItem, files []changedFile) (PRKind, error) {
	task, ok := titleTask(pr.Title)
	if !ok || !pr.MergedAt.After(start) {
		return PRKindOutside, nil
	}
	if addsTaskDoc(files, task, "01_requirements.md", "02_architecture.md") {
		return PRKindTaskDocs, nil
	}
	if addsTaskDoc(files, task, planFile) {
		return PRKindPlan, nil
	}
	recorded, err := planRecords(ctx, git, repo, pr.Number)
	if err != nil {
		return PRKindOutside, atPR(err, pr.Number)
	}
	if recorded {
		return PRKindImpl, nil
	}
	return PRKindOther, nil
}

// planRecords reports whether a plan at the head of PR number's branch records
// the PR as created.
//
// Contract: it stops, rather than guess, when more than one line records the PR
// or when a plan that holds the PR's URL cannot be read. A plan without the URL
// is never read.
func planRecords(ctx context.Context, git gitClient, repo string, number int) (bool, error) {
	head := "refs/tally/pull/" + strconv.Itoa(number)
	url := "https://github.com/" + repo + "/pull/" + strconv.Itoa(number)
	paths, err := git.filesHolding(ctx, head, url, taskDocsPrefix, planPathspec)
	if err != nil {
		return false, err
	}
	lines := 0
	for _, path := range paths {
		plan, err := git.readFile(ctx, head, path)
		if err != nil {
			return false, err
		}
		matches, err := planmarker.FindCreatedURLMatches(plan, url)
		if err != nil {
			return false, &StopError{Rule: ErrPlanPR}
		}
		lines += len(matches)
	}
	if lines > 1 {
		return false, &StopError{Rule: ErrPlanPR}
	}
	return lines == 1, nil
}

// atPR adds the PR that was read to a stop.
func atPR(err error, number int) error {
	if stop, ok := errors.AsType[*StopError](err); ok {
		stop.PR = number
	}
	return err
}

// checkSwitchCommit stops when the repository lacks the commit id, the one that
// split the cross-check into two roles.
func checkSwitchCommit(ctx context.Context, git gitClient, id string) error {
	missing, err := git.missingCommits(ctx, []string{id})
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return &StopError{Rule: ErrMissingCommit, Cause: "the switch to two cross-check roles"}
	}
	return nil
}

// afterSwitch reports whether the squash commit merge came after the commit
// switchCommit, which is not after itself.
func afterSwitch(ctx context.Context, git gitClient, switchCommit, merge string) (bool, error) {
	if merge == switchCommit {
		return false, nil
	}
	return git.isAncestor(ctx, switchCommit, merge)
}

// groupOf returns the group of a PR from its runs. A merge gate's run and a
// record made after the PR was created do not count. A review that found no
// target counts as a run: its worker ran, or its record does not tell.
func groupOf(runs []ReviewRun) Group {
	var roles []Role
	for _, r := range runs {
		if r.Source == SourceCrossCheck && !r.AfterCreation && r.State != RunStateNotRun {
			roles = append(roles, r.Role)
		}
	}
	switch {
	case slices.Contains(roles, RoleHeavy):
		return GroupHeavy
	case slices.Contains(roles, RoleLight):
		return GroupLight
	case len(roles) > 0:
		return GroupUnknownRole
	default:
		return GroupNoRun
	}
}
