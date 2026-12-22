//go:build test

package main

import (
	"strings"
	"testing"
)

func TestRefspecs(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addPR(1, user(testOwner), false)
	gh.addPR(2, user("stranger"), false)
	gh.addPR(3, bot(testOwner), false)
	gh.addPR(4, user(testOwner), true)
	gh.addPR(15, user(testOwner), false)
	repo := newTestRepo(t)
	dir := newStore(t, repo, gh)
	const want = "+refs/pull/1/head:refs/tally/pull/1\n+refs/pull/15/head:refs/tally/pull/15\n"

	for _, url := range []string{
		"https://github.com/" + testRepo, "https://github.com/" + testRepo + ".git",
		"git@github.com:" + testRepo, "git@github.com:" + testRepo + ".git",
		"ssh://git@github.com/" + testRepo, "ssh://git@github.com/" + testRepo + ".git",
	} {
		testGit(t, repo, "remote", "set-url", "origin", url)
		before := repoState(t, repo)
		if r := runTally(t, repo, gh, "refspecs", "--data", dir); r.code != exitOK || r.stdout != want {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", url, r.code, r.stdout, r.stderr)
		}
		if after := repoState(t, repo); after != before {
			t.Errorf("%s: the repository changed from %q to %q", url, before, after)
		}
	}
	testGit(t, repo, "config", "--replace-all", "remote.origin.url", "https://github.com/example/other")
	testGit(t, repo, "config", "--add", "remote.origin.url", "https://github.com/"+testRepo)
	if r := runTally(t, repo, gh, "refspecs", "--data", dir); r.code != exitStop || !strings.Contains(r.stderr, ErrOrigin.Error()) {
		t.Errorf("two URLs: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	testGit(t, repo, "config", "--unset-all", "remote.origin.url")
	testGit(t, repo, "config", "remote.origin.url", "https://github.com/"+testRepo)
	// A URL rewrite of the user's must not make another repository pass.
	testGit(t, repo, "config", "url.https://github.com/"+testRepo+".insteadOf", "https://github.com/example/other")
	for _, url := range []string{
		"https://github.com/example/other", "https://github.com/" + testRepo + "2", "https://github.com/" + testRepo + "/",
		"https://example.com/" + testRepo, "http://github.com/" + testRepo, "https://user@github.com/" + testRepo, "../local",
	} {
		testGit(t, repo, "remote", "set-url", "origin", url)
		if r := runTally(t, repo, gh, "refspecs", "--data", dir); r.code != exitStop || r.stdout != "" || !strings.Contains(r.stderr, ErrOrigin.Error()) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", url, r.code, r.stdout, r.stderr)
		}
	}
}
