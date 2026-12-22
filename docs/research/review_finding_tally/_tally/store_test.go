//go:build test

package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestStoreRead(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addFullPR(41)
	gh.addFullPR(42)
	stored := newStore(t, newTestRepo(t), gh)
	if _, err := loadStore(stored); err != nil {
		t.Fatalf("the store does not load before a change: %v", err)
	}

	replace := func(from, to string) func(string) (string, bool) {
		return func(text string) (string, bool) { return strings.Replace(text, from, to, 1), true }
	}
	remove := func(string) (string, bool) { return "", false }
	dropMember := func(name string) func(string) (string, bool) {
		line := regexp.MustCompile(`(?m)^ *"` + name + `": .*,\n`)
		return func(text string) (string, bool) {
			return strings.Replace(text, line.FindString(text), "", 1), true
		}
	}
	for name, tc := range map[string]struct {
		file   string
		edit   func(string) (string, bool)
		want   error
		wantPR int
	}{
		"unknown member of fetch.json": {recordFile, replace("{", `{"extra": 1,`), ErrBadStore, 0},
		"unknown member of a PR file":  {"pr-42.json", replace(`"material": {`, `"material": {"extra": 1,`), ErrBadStore, 42},
		"another version":              {recordFile, replace(`"version": 1`, `"version": 2`), ErrBadStore, 0},
		"PR file of another PR":        {"pr-42.json", replace(`"number": 42`, `"number": 41`), ErrBadStore, 42},
		"bad commit ID":                {"pr-42.json", replace(`"oid": "0`, `"oid": "-`), ErrBadStore, 42},
		"null PR list":                 {listFile, func(string) (string, bool) { return "{\n  \"prs\": null\n}\n", true }, ErrBadStore, 0},
		"no body":                      {"pr-42.json", dropMember("body"), ErrBadStore, 42},
		"no resolved":                  {"pr-42.json", dropMember("resolved"), ErrBadStore, 42},
		"repeated PR":                  {listFile, replace(`"number": 42`, `"number": 41`), ErrBadStore, 0},
		"no fetch.json":                {recordFile, remove, ErrIncomplete, 0},
		"not complete":                 {recordFile, replace("true", "false"), ErrIncomplete, 0},
		"no PR file":                   {"pr-42.json", remove, ErrMissingPR, 42},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "store")
			if err := os.CopyFS(dir, os.DirFS(stored)); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, tc.file)
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			after, keep := tc.edit(string(before))
			if after == string(before) {
				t.Fatal("the edit changed nothing")
			}
			if keep {
				err = os.WriteFile(path, []byte(after), 0o600)
			} else {
				err = os.Remove(path)
			}
			if err != nil {
				t.Fatal(err)
			}
			_, err = loadStore(dir)
			stop, ok := errors.AsType[*StopError](err)
			if !ok || !errors.Is(err, tc.want) || stop.PR != tc.wantPR {
				t.Errorf("got %v, want %v for PR %d", err, tc.want, tc.wantPR)
			}
		})
	}
	// Written as the program writes them, so only the null stops the load.
	for name, clearCollection := range map[string]func(*prMaterial){
		"files":              func(m *prMaterial) { m.Files = nil },
		"commits":            func(m *prMaterial) { m.Commits = nil },
		"threads":            func(m *prMaterial) { m.Threads = nil },
		"comments":           func(m *prMaterial) { m.Comments = nil },
		"reviews":            func(m *prMaterial) { m.Reviews = nil },
		"commits check_runs": func(m *prMaterial) { m.Commits[0].CheckRuns = nil },
		"threads comments":   func(m *prMaterial) { m.Threads[0].Comments = nil },
		"comments edited_at": func(m *prMaterial) { m.Comments[0].EditedAt = nil },
	} {
		t.Run("null "+name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "store")
			if err := os.CopyFS(dir, os.DirFS(stored)); err != nil {
				t.Fatal(err)
			}
			var file prFile
			if err := readStoreFile(dir, "pr-42.json", &file); err != nil {
				t.Fatal(err)
			}
			clearCollection(file.Material)
			data, err := encodeStoreFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "pr-42.json"), data, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := loadStore(dir); !errors.Is(err, ErrBadStore) {
				t.Errorf("got %v, want ErrBadStore", err)
			}
		})
	}
}

// checkRunStops checks that run stops by rule at pr and writes nothing.
func checkRunStops(t *testing.T, f *fixture, rule error, pr int) {
	t.Helper()
	f.save()
	r := f.run(f.repo)
	stop, ok := errors.AsType[*StopError](r.err)
	if !ok || r.code != exitStop || stop.Rule != rule || stop.PR != pr {
		t.Errorf("exit %d, %v, want %v for PR %d", r.code, r.err, rule, pr)
	}
	for _, dir := range []string{f.out, f.work} {
		if _, err := os.Lstat(dir); !os.IsNotExist(err) {
			t.Errorf("%s was created", dir)
		}
	}
}

func TestRunListCheck(t *testing.T) {
	f := newFixture(t)
	f.addPR(1, owner)
	f.squash(f.store.Record.Since, "feat: at the start (#90)")
	f.squash(f.store.Record.FetchedAt, "feat: at the fetch (#91)")
	f.squash(at(12, 0), "feat: no number")
	f.squash(at(12, 0), "feat: number (#92) inside")
	f.squash(at(12, 0), "Merge a branch (#93)")
	f.save()
	if r := f.run(f.repo); r.code != exitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}

	// A commit that came to main by a merge is not in the first-parent history.
	side := f.commit(f.main, at(12, 0), "feat: on a side branch (#94)", nil)
	f.setMain(f.main)
	testGitAt(t, f.repo, at(12, 1), "", "merge", "--quiet", "--no-ff", "--no-gpg-sign", "-m", "take in a branch", side)
	f.setMain("HEAD")
	if r := f.run(f.repo); r.code != exitOK {
		t.Fatalf("a side branch: exit %d, stderr %q", r.code, r.stderr)
	}

	f = newFixture(t)
	f.squash(at(12, 0), "docs(0001): a change (#95)")
	checkRunStops(t, f, ErrListIncomplete, 95)
}

func TestRunMissingCommit(t *testing.T) {
	for name, tc := range map[string]struct {
		author actor
		edit   func(file *prFile, tree string)
		stops  bool
	}{
		"squash commit":               {owner, func(f *prFile, _ string) { f.PR.MergeCommit = testOID }, true},
		"object that is not a commit": {owner, func(f *prFile, tree string) { f.PR.MergeCommit = tree }, true},
		"branch commit":               {owner, func(f *prFile, _ string) { f.Material.Commits[0].OID = testOID }, true},
		"squash commit of an unexpected PR": {
			actor{Login: "stranger", Kind: "User"}, func(f *prFile, _ string) { f.PR.MergeCommit = testOID }, true,
		},
		"none, with an unexpected PR": {actor{Login: "stranger", Kind: "User"}, func(*prFile, string) {}, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.addPR(1, owner)
			if m := f.addPR(2, tc.author); m != nil {
				f.addCommit(m, at(10, 1), "change", nil)
			}
			file := f.store.Files[2]
			tc.edit(&file, strings.TrimSpace(testGit(t, f.repo, "rev-parse", "HEAD^{tree}")))
			f.store.PRs[1], f.store.Files[2] = file.PR, file
			if tc.stops {
				checkRunStops(t, f, ErrMissingCommit, 2)
				return
			}
			f.save()
			if r := f.run(f.repo); r.code != exitOK {
				t.Errorf("exit %d, stderr %q", r.code, r.stderr)
			}
		})
	}
}

func TestRunOrigin(t *testing.T) {
	f := newFixture(t)
	testGit(t, f.repo, "remote", "set-url", "origin", "https://github.com/example/other")
	checkRunStops(t, f, ErrOrigin, 0)
}
