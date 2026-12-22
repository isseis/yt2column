//go:build test

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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
		"null PR list":                 {listFile, func(string) (string, bool) { return "null", true }, ErrBadStore, 0},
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
	for _, tc := range []struct{ in, collection string }{
		{"", "files"},
		{"", "commits"},
		{"", "threads"},
		{"", "comments"},
		{"", "reviews"},
		{"commits", "check_runs"},
		{"threads", "comments"},
		{"comments", "edited_at"},
	} {
		t.Run("no "+tc.in+" "+tc.collection, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "store")
			if err := os.CopyFS(dir, os.DirFS(stored)); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "pr-42.json")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var file object
			if err := json.Unmarshal(data, &file); err != nil {
				t.Fatal(err)
			}
			parent := file["material"].(object)
			if tc.in != "" {
				parent = parent[tc.in].([]any)[0].(object)
			}
			if _, ok := parent[tc.collection]; !ok {
				t.Fatal("the collection is not in the store")
			}
			delete(parent, tc.collection)
			if data, err = json.Marshal(file); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := loadStore(dir); !errors.Is(err, ErrBadStore) {
				t.Errorf("got %v, want ErrBadStore", err)
			}
		})
	}
}
