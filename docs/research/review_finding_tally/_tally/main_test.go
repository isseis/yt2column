//go:build test

package main

import (
	"errors"
	"testing"
)

func TestSinceForm(t *testing.T) {
	for _, since := range []string{"2026-11-26", "2026-11-26T07:16:49", "2026-11-26 07:16:49Z", "2026-11-26T7:16:49Z", "2026-11-26T07:16:49+24:00", "2026-11-26T07:16:49+00:60"} {
		if _, err := parseSince(since); !errors.Is(err, ErrBadSince) {
			t.Errorf("parseSince(%q): got %v, want ErrBadSince", since, err)
		}
	}
	for _, since := range []string{"2026-11-26T07:16:49Z", "2026-11-26T16:16:49+09:00", "2026-11-27T07:15:49+23:59"} {
		got, err := parseSince(since)
		if err != nil || got.Format("2006-01-02T15:04:05Z07:00") != "2026-11-26T07:16:49Z" {
			t.Errorf("parseSince(%q) = %v, %v", since, got, err)
		}
	}
	// Outside a repository, so a fetch that read the time later would stop for
	// another reason.
	for _, args := range [][]string{
		{"fetch", "--repo", testRepo, "--since", "2026-11-26", "--out", "o"},
		{"run", "--data", "d", "--judgments", "j", "--leaks", "l", "--since", "2026-11-26", "--out", "o", "--work", "w"},
	} {
		if r := runTally(t, t.TempDir(), newFakeGitHub(t), args...); r.code != exitStop || !errors.Is(r.err, ErrBadSince) {
			t.Errorf("%s: exit %d, %v", args[0], r.code, r.err)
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
		// Outside a repository a complete command line stops, but not as a
		// usage error, so each case below fails for the change it makes.
		if r := runTally(t, t.TempDir(), newFakeGitHub(t), append([]string{command}, flags...)...); r.code != exitStop {
			t.Errorf("complete %s: exit %d, want %d", command, r.code, exitStop)
		}
		cases[command+" with an argument"] = append(append([]string{command}, flags...), "extra")
		for i := 0; i < len(flags); i += 2 {
			args := append([]string{command}, flags[:i]...)
			cases[command+" without "+flags[i]] = append(args, flags[i+2:]...)
		}
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			gh := newFakeGitHub(t)
			if r := runTally(t, t.TempDir(), gh, args...); r.code != exitUsage || len(gh.calls) != 0 {
				t.Errorf("exit %d, %d gh calls, stderr %q", r.code, len(gh.calls), r.stderr)
			}
		})
	}
}
