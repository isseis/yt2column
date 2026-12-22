//go:build test

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSinceForm(t *testing.T) {
	repo := newTestRepo(t)
	for _, since := range []string{
		"2026-11-26", "2026-11-26T07:16:49", "2026-11-26 07:16:49Z", "2026-11-26T7:16:49Z", "yesterday",
	} {
		for _, command := range []string{"fetch", "run"} {
			t.Run(command+" "+since, func(t *testing.T) {
				gh := newFakeGitHub(t)
				out := filepath.Join(t.TempDir(), "out")
				args := []string{"fetch", "--repo", testRepo, "--since", since, "--out", out}
				if command == "run" {
					args = []string{"run", "--data", "d", "--judgments", "j", "--leaks", "l", "--since", since, "--out", out, "--work", "w"}
				}
				r := runTally(t, repo, gh, args...)
				if r.code != exitStop || !strings.Contains(r.stderr, ErrBadSince.Error()) {
					t.Errorf("exit %d, stderr %q", r.code, r.stderr)
				}
				if len(gh.calls) != 0 {
					t.Errorf("gh was called: %q", gh.calls)
				}
			})
		}
	}
	for _, since := range []string{"2026-11-26T07:16:49Z", "2026-11-26T16:16:49+09:00"} {
		got, err := parseSince(since)
		if err != nil || got.Format("2006-01-02T15:04:05Z07:00") != "2026-11-26T07:16:49Z" {
			t.Errorf("parseSince(%q) = %v, %v", since, got, err)
		}
	}
}

func TestExitCodes(t *testing.T) {
	complete := map[string][]string{
		"fetch":    {"--repo", testRepo, "--since", testSince, "--out", "o"},
		"run":      {"--data", "d", "--judgments", "j", "--leaks", "l", "--out", "o", "--work", "w"},
		"refspecs": {"--data", "d"},
	}
	cases := map[string][]string{
		"no subcommand":      {},
		"unknown subcommand": {"push"},
		"unknown flag":       {"refspecs", "--data", "d", "--force"},
		"bad repository":     {"fetch", "--repo", "example", "--since", testSince, "--out", "o"},
	}
	for command, flags := range complete {
		cases[command+" with an argument"] = append(append([]string{command}, flags...), "extra")
		for i := 0; i < len(flags); i += 2 {
			args := append([]string{command}, flags[:i]...)
			cases[command+" without "+flags[i]] = append(args, flags[i+2:]...)
		}
	}
	// A complete run command line stops too, but not as a usage error.
	if r := runTally(t, t.TempDir(), newFakeGitHub(t), append([]string{"run"}, complete["run"]...)...); r.code != exitStop {
		t.Errorf("run: exit %d, want %d", r.code, exitStop)
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			gh := newFakeGitHub(t)
			// Outside a repository, so a command line taken as valid exits 1.
			if r := runTally(t, t.TempDir(), gh, args...); r.code != exitUsage || len(gh.calls) != 0 {
				t.Errorf("exit %d, %d gh calls, stderr %q", r.code, len(gh.calls), r.stderr)
			}
		})
	}
}
