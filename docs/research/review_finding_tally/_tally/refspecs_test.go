//go:build test

package main

import (
	"errors"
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

	before := repoState(t, repo)
	if r := runTally(t, repo, gh, "refspecs", "--data", dir); r.code != exitOK || r.stdout != want {
		t.Errorf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if after := repoState(t, repo); after != before {
		t.Errorf("the repository changed from %q to %q", before, after)
	}

	// A URL rewrite of the user's must not make another repository pass.
	testGit(t, repo, "config", "url.https://github.com/"+testRepo+".insteadOf", "https://github.com/example/other")
	for _, tc := range []struct {
		urls     []string
		accepted bool
	}{
		{[]string{"https://github.com/" + testRepo}, true},
		{[]string{"https://github.com/" + testRepo + ".git"}, true},
		{[]string{"git@github.com:" + testRepo}, true},
		{[]string{"git@github.com:" + testRepo + ".git"}, true},
		{[]string{"ssh://git@github.com/" + testRepo}, true},
		{[]string{"ssh://git@github.com/" + testRepo + ".git"}, true},
		{[]string{"https://github.com/example/other"}, false},
		{[]string{"https://github.com/" + testRepo + "2"}, false},
		{[]string{"https://github.com/" + testRepo + "/"}, false},
		{[]string{"https://example.com/" + testRepo}, false},
		{[]string{"http://github.com/" + testRepo}, false},
		{[]string{"https://user@github.com/" + testRepo}, false},
		{[]string{"../local"}, false},
		{[]string{"https://github.com/example/other", "https://github.com/" + testRepo}, false},
	} {
		testGit(t, repo, "config", "--unset-all", "remote.origin.url")
		for _, url := range tc.urls {
			testGit(t, repo, "config", "--add", "remote.origin.url", url)
		}
		r := runTally(t, repo, gh, "refspecs", "--data", dir)
		if tc.accepted && (r.err != nil || r.stdout != want) || !tc.accepted && (!errors.Is(r.err, ErrOrigin) || r.stdout != "") {
			t.Errorf("%q: stdout %q, error %v", tc.urls, r.stdout, r.err)
		}
	}
}
