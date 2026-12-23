//go:build test

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// planSample returns a sample plan of testdata.
func planSample(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "plans", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// kindOf returns the kind of pr in the repository of f, for a population that
// starts on day 5.
func kindOf(t *testing.T, f *fixture, pr prItem, files ...changedFile) (kind PRKind, err error) {
	t.Helper()
	err = withGit(f.repo, func(git gitClient) (err error) {
		kind, err = prKind(t.Context(), git, testRepo, at(5, 0), pr, files)
		return err
	})
	return kind, err
}

func TestPRKind(t *testing.T) {
	f := newFixture(t)
	plan := map[string]string{"docs/tasks/0009_other_task/" + planFile: planSample(t, "recorded.md")}
	f.setPullHead(410, f.commit("HEAD", at(4, 0), "plan", plan))
	f.setPullHead(7, f.main)
	added := func(path string) changedFile { return changedFile{Path: path, ChangeType: "ADDED"} }
	requirements, architecture, taskPlan := added("docs/tasks/0001_a_task/01_requirements.md"),
		added("docs/tasks/0001_a_task/02_architecture.md"), added("docs/tasks/0001_a_task/03_implementation_plan.md")
	modified := requirements
	modified.ChangeType = "MODIFIED"
	const title = "feat(0001): change"
	for name, tc := range map[string]struct {
		number int
		title  string
		merged time.Time
		files  []changedFile
		want   PRKind
	}{
		"merged at the start":         {7, title, at(5, 0), []changedFile{requirements}, PRKindOutside},
		"no scope":                    {7, "feat: change", at(6, 0), []changedFile{requirements}, PRKindOutside},
		"scope of another form":       {7, "feat(chief): change", at(6, 0), []changedFile{requirements}, PRKindOutside},
		"three digits":                {7, "feat(001): change", at(6, 0), []changedFile{requirements}, PRKindOutside},
		"two spaces":                  {7, "feat(0001):  change", at(6, 0), []changedFile{requirements}, PRKindOutside},
		"unknown type":                {7, "feature(0001): change", at(6, 0), []changedFile{requirements}, PRKindOutside},
		"requirements":                {7, title, at(5, 1), []changedFile{added("a.go"), requirements}, PRKindTaskDocs},
		"architecture with the plan":  {7, title, at(6, 0), []changedFile{taskPlan, architecture}, PRKindTaskDocs},
		"plan":                        {7, title, at(6, 0), []changedFile{taskPlan}, PRKindPlan},
		"plan recorded in a plan":     {410, title, at(6, 0), []changedFile{taskPlan}, PRKindPlan},
		"recorded in a plan":          {410, title, at(6, 0), []changedFile{modified}, PRKindImpl},
		"changed requirements":        {7, title, at(6, 0), []changedFile{modified}, PRKindOther},
		"requirements of other tasks": {7, "feat(0002): change", at(6, 0), []changedFile{requirements}, PRKindOther},
		"copy below the directory":    {7, title, at(6, 0), []changedFile{added("docs/tasks/0001_a_task/old/01_requirements.md")}, PRKindOther},
		"copy outside the tasks":      {7, title, at(6, 0), []changedFile{added("0001_a_task/01_requirements.md")}, PRKindOther},
	} {
		got, err := kindOf(t, f, prItem{Number: tc.number, Title: tc.title, MergedAt: tc.merged}, tc.files...)
		if err != nil || got != tc.want {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, tc.want)
		}
	}

	// An unexpected PR has no kind, although its title and time would give one.
	f = newFixture(t)
	f.addPR(1, actor{Login: "stranger", Kind: "User"})
	if tallies := tallyFixture(t, f); !tallies[0].Unexpected || tallies[0].Kind != PRKindOutside {
		t.Errorf("an unexpected PR: %+v", tallies[0])
	}
}

// tallyFixture reads the PRs of f as run does.
func tallyFixture(t *testing.T, f *fixture) (tallies []prTally) {
	t.Helper()
	err := withGit(f.repo, func(git gitClient) (err error) {
		in := inputs{PopulationStart: at(1, 0), SwitchCommit: f.switchCommit}
		tallies, err = tallyPRs(t.Context(), git, in, testRoles(t), f.store)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return tallies
}

func TestPlanPR(t *testing.T) {
	recorded, twice, broken := planSample(t, "recorded.md"), planSample(t, "twice.md"), planSample(t, "broken.md")
	first, second := "docs/tasks/0001_first/"+planFile, "docs/tasks/0002_second/"+planFile
	for name, tc := range map[string]struct {
		number int
		files  map[string]string
		want   PRKind
		stop   error
	}{
		"recorded, next to an unreadable plan": {410, map[string]string{first: recorded, second: broken}, PRKindImpl, nil},
		"URL that starts another one":          {41, map[string]string{first: recorded}, PRKindOther, nil},
		"URL on another line":                  {44, map[string]string{first: recorded}, PRKindOther, nil},
		"URL in another file":                  {410, map[string]string{"docs/tasks/0001_first/notes.md": recorded}, PRKindOther, nil},
		"two lines":                            {42, map[string]string{first: twice}, "", ErrPlanPR},
		"two plans":                            {410, map[string]string{first: recorded, second: recorded}, "", ErrPlanPR},
		"unreadable plan":                      {43, map[string]string{first: recorded, second: broken}, "", ErrPlanPR},
		"no head of the branch":                {45, nil, "", ErrGit},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			if tc.files != nil {
				f.setPullHead(tc.number, f.commit(f.main, at(4, 0), "plan", tc.files))
			}
			got, err := kindOf(t, f, prItem{Number: tc.number, Title: "feat(0001): change", MergedAt: at(6, 0)})
			if tc.stop == nil {
				if err != nil || got != tc.want {
					t.Errorf("got %q, %v, want %q", got, err, tc.want)
				}
				return
			}
			if stop, ok := errors.AsType[*StopError](err); !ok || stop.Rule != tc.stop || stop.PR != tc.number {
				t.Errorf("got %v, want %v for PR %d", err, tc.stop, tc.number)
			}
		})
	}

	// A plan the repository does not have, as in a partial clone, may record the
	// PR, whether another plan does or not.
	for name, kept := range map[string]string{"no other plan": "text\n", "another plan": recorded} {
		f := newFixture(t)
		f.setPullHead(410, f.commit(f.main, at(4, 0), "plan", map[string]string{first: kept, second: recorded + "\n"}))
		blob := strings.TrimSpace(testGit(t, f.repo, "rev-parse", "refs/tally/pull/410:"+second))
		if err := os.Remove(filepath.Join(f.repo, ".git", "objects", blob[:2], blob[2:])); err != nil {
			t.Fatal(err)
		}
		if got, err := kindOf(t, f, prItem{Number: 410, Title: "feat(0001): change", MergedAt: at(6, 0)}); !errors.Is(err, ErrGit) {
			t.Errorf("missing plan, %s: got %q, %v, want ErrGit", name, got, err)
		}
	}
}

func TestSwitch0131(t *testing.T) {
	f := newFixture(t)
	for number := 1; number <= 3; number++ {
		f.addPR(number, owner)
	}
	f.switchCommit = f.store.PRs[1].MergeCommit
	want := map[int]bool{1: false, 2: false, 3: true}
	for _, tally := range tallyFixture(t, f) {
		if tally.Kind == PRKindOutside || tally.AfterSwitch != want[tally.Number] {
			t.Errorf("PR %d: got %+v, want %v", tally.Number, tally, want[tally.Number])
		}
	}
	f.switchCommit = testOID
	checkRunStops(t, f, ErrMissingCommit, 0)
	if stop, ok := errors.AsType[*StopError](f.run(f.repo).err); !ok || stop.Cause == "" {
		t.Errorf("got %v, want which commit is missing", stop)
	}

	// A failure of git is not "no".
	err := withGit(f.repo, func(git gitClient) error {
		_, err := git.isAncestor(t.Context(), testOID, f.store.PRs[1].MergeCommit)
		return err
	})
	if !errors.Is(err, ErrGit) {
		t.Errorf("unknown commit: got %v, want ErrGit", err)
	}
}

func TestGroups(t *testing.T) {
	light := "Cross-check review: run " + testRange + " (model claude-opus-5-5; fixed 0, rejected 0, deferred 0, unclear 0, invalid 0; 12s, tokens 500)"
	heavy := strings.Replace(light, "claude-opus-5-5", "claude-fable-5-1", 1)
	unknown := strings.Replace(light, "claude-opus-5-5", "another-model", 1)
	notRun := func(reason string) string { return "Cross-check review: not run " + testRange + " (" + reason + ")" }
	const cost = "; 12s, tokens 500"
	for name, tc := range map[string]struct {
		messages []string // of days 9, 10, and 11; the PR was created on day 10
		want     Group
	}{
		"no commit":                      {nil, GroupNoRun},
		"heavy":                          {[]string{heavy}, GroupHeavy},
		"light and heavy":                {[]string{light + "\n" + unknown + "\n" + heavy}, GroupHeavy},
		"light and unknown":              {[]string{unknown + "\n" + light}, GroupLight},
		"unknown":                        {[]string{unknown}, GroupUnknownRole},
		"no target, heavy":               {[]string{notRun("no-target; model claude-fable-5-1" + cost)}, GroupHeavy},
		"no target, no model":            {[]string{notRun("no-target")}, GroupUnknownRole},
		"did not run":                    {[]string{notRun("timeout" + cost)}, GroupNoRun},
		"at the creation":                {[]string{"change", light}, GroupLight},
		"after the creation":             {[]string{light, "change", heavy}, GroupLight},
		"only after the creation":        {[]string{"change", "change", heavy}, GroupNoRun},
		"merge gate before the creation": {[]string{heavy + "\nCross-check review: merge-gate"}, GroupNoRun},
	} {
		if got := groupOf(readMessages(t, tc.messages...).Runs); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestRunSince(t *testing.T) {
	f := newFixture(t)
	f.addPR(1, owner)
	start := f.store.Record.Since
	f.since = utc(start.Add(-time.Second))
	checkRunStops(t, f, ErrSinceBeforeFetch, 0)
	if stop, ok := errors.AsType[*StopError](f.run(f.repo).err); !ok || stop.Cause == "" {
		t.Errorf("got %v, want what to do", stop)
	}
	f.since = "2026-01-01"
	checkRunStops(t, f, ErrBadSince, 0)
	// "" gives no --since, so the output shows the default, which is after the
	// merge of the PR.
	for _, tc := range []struct{ since, start, outside string }{
		{utc(start), utc(start), "0"},
		{"", "2026-11-26T07:16:49Z", "1"},
	} {
		f.since = tc.since
		r := f.run(f.repo)
		if r.code != exitOK {
			t.Fatalf("since %q: exit %d, %v", tc.since, r.code, r.err)
		}
		for _, line := range []string{"- Compared PRs merged after: " + tc.start + "\n", "| PRs outside the compared ones | " + tc.outside + " |\n"} {
			if !strings.Contains(f.results(), line) {
				t.Errorf("since %q: no line %q", tc.since, line)
			}
		}
	}
}
