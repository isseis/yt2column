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
