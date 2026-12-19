//go:build test

package fixprguard

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/cmdrunner/testutil"
)

// writeTextFile writes content to a new file under a temporary directory and
// returns its path.
func writeTextFile(t *testing.T, content string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "text.md")
	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestBodyFileChecks(t *testing.T) {
	t.Parallel()
	symlink := func(t *testing.T) string {
		target := writeTextFile(t, "reply")
		link := filepath.Join(t.TempDir(), "link.md")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		return link
	}
	file := func(content string) func(*testing.T) string {
		return func(t *testing.T) string { return writeTextFile(t, content) }
	}
	atCap := strings.Repeat("a", maxTextFileBytes)
	for _, tc := range []struct {
		name    string
		path    func(*testing.T) string
		title   bool
		wantErr bool
	}{
		{name: "regular_file", path: file("Fixed in the next commit.\n")},
		{name: "at_size_cap", path: file(atCap)},
		{name: "over_size_cap", path: file(atCap + "a"), wantErr: true},
		{name: "symbolic_link", path: symlink, wantErr: true},
		{name: "directory", path: func(t *testing.T) string { return t.TempDir() }, wantErr: true},
		{name: "missing", path: func(t *testing.T) string { return filepath.Join(t.TempDir(), "none") }, wantErr: true},
		{name: "invalid_utf8", path: file("ok \xff"), wantErr: true},
		{name: "empty", path: file(""), wantErr: true},
		{name: "blank", path: file(" \n\t\n"), wantErr: true},
		{name: "nul_byte", path: file("reply\x00more"), wantErr: true},
		{name: "title_one_line", path: file("fix: a title"), title: true},
		{name: "title_newline", path: file("fix: a title\n"), title: true, wantErr: true},
		{name: "title_two_lines", path: file("fix: a title\nmore"), title: true, wantErr: true},
		{name: "title_carriage_return", path: file("fix: a\rtitle"), title: true, wantErr: true},
		{name: "title_escape", path: file("fix: \x1b[31mred"), title: true, wantErr: true},
		{name: "title_c1_next_line", path: file("fix: a\u0085title"), title: true, wantErr: true},
		{name: "title_line_separator", path: file("fix: a\u2028title"), title: true, wantErr: true},
		{name: "title_delete", path: file("fix: a\x7ftitle"), title: true, wantErr: true},
		{name: "title_paragraph_separator", path: file("fix: a\u2029title"), title: true, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			name := tc.path(t)
			read := readTextFile
			if tc.title {
				read = readTitleFile
			}
			got, err := read(name)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidInput) {
					t.Errorf("read = %v, want ErrInvalidInput", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("read = %v", err)
			}
			want, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("read returned %d bytes, want the file's %d bytes", len(got), len(want))
			}
		})
	}
}

// TestCommitBodyChecks holds the boundary of the trailing LFs (none and one
// are accepted, two are not) and each line rule checkCommitBody refuses.
// TestFinishRejectsBodyFile passes a refused body through finish, which
// shows finish runs the check.
func TestCommitBodyChecks(t *testing.T) {
	t.Parallel()
	const line = "Editorial correction: docs/x.md: a; no decision changed"
	for _, tc := range []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "one_line", body: line},
		{name: "two_lines_lf", body: line + "\n" + line + "\n"},
		{name: "two_lfs", body: line + "\n\n", wantErr: true},
		{name: "no_description", body: "Editorial correction:  \n", wantErr: true},
		{name: "at_sign", body: line + " a@b\n", wantErr: true},
		{name: "carriage_return", body: line + "\r\n", wantErr: true},
		{name: "escape", body: line + " \x1b[31m\n", wantErr: true},
		{name: "line_separator", body: line + " a\u2028b\n", wantErr: true},
		{name: "bidi_override", body: line + " a\u202eb\n", wantErr: true},
		{name: "noncharacter", body: line + " a\ufffeb\n", wantErr: true},
		{name: "empty_line", body: line + "\n\n" + line + "\n", wantErr: true},
		{name: "leading_empty_line", body: "\n" + line + "\n", wantErr: true},
		{name: "prefix_not_at_start", body: " " + line + "\n", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := checkCommitBody(tc.body)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidInput) {
					t.Errorf("checkCommitBody(%q) = %v, want ErrInvalidInput", tc.body, err)
				}
			} else if err != nil {
				t.Errorf("checkCommitBody(%q) = %v, want nil", tc.body, err)
			}
		})
	}
}

// resolvedResponse is the resolveReviewThread response for id.
func resolvedResponse(t *testing.T, id string, isResolved bool) string {
	t.Helper()
	return mustJSON(t, map[string]any{"data": map[string]any{"resolveReviewThread": map[string]any{
		"thread": map[string]any{"id": id, "isResolved": isResolved},
	}}})
}

// replyLookupSteps scripts the reads of a Reply call: the repository, the
// stage-one page holding threads, and the permission lookups.
func replyLookupSteps(t *testing.T, threads []testThread, lookups ...cmdrunnertestutil.Step) []cmdrunnertestutil.Step {
	t.Helper()
	return append([]cmdrunnertestutil.Step{repoStep(), graphqlStep(stageOneResponse(t, threads, false, ""))}, lookups...)
}

// postedID is the database ID GitHub gives the reply in these tests.
const postedID = 500

// postStep is the reply to comment 1, the first comment of the threads the
// reply tests script; GitHub answers with the new comment.
func postStep() cmdrunnertestutil.Step {
	return cmdrunnertestutil.Step{Name: "gh", Args: []string{
		"api", "--method", "POST", "repos/" + testOwner + "/" + testRepoName + "/pulls/" + testPR + "/comments/1/replies", "--input", "-",
	}, Out: `{"id":500,"body":"x"}`}
}

// withReply is th after the tool's reply was posted.
func withReply(th testThread) testThread {
	th.comments = append(slices.Clone(th.comments), userComment(postedID, testOwner))
	return th
}

// writeSteps scripts the writes of a successful Reply to th: the post, the
// fresh fetch showing only the reply added, and the resolve.
func writeSteps(t *testing.T, th testThread) []cmdrunnertestutil.Step {
	t.Helper()
	return []cmdrunnertestutil.Step{
		postStep(),
		graphqlStep(stageOneResponse(t, []testThread{withReply(th)}, false, "")),
		graphqlStep(resolvedResponse(t, th.id, true)),
	}
}

// replyRequest replies to the first comment of th with the fingerprint the
// tool computes for it.
func replyRequest(t *testing.T, th testThread, body string) ReplyRequest {
	t.Helper()
	return ReplyRequest{
		PR:          mustPR(t),
		ThreadID:    th.id,
		CommentID:   th.comments[0].id,
		Fingerprint: testFingerprint(t, th),
		BodyFile:    writeTextFile(t, body),
	}
}

func TestReplyRefusesUntrustedThread(t *testing.T) {
	t.Parallel()
	// Another bot needs no permission lookup, so the only failing condition is
	// trust: the fingerprint and the comment match.
	th := testThread{id: testThreadID(1), comments: []testComment{botComment(1, "other-bot")}}
	t.Run("not_named", func(t *testing.T) {
		t.Parallel()
		g, _ := newTestGitHub(t, replyLookupSteps(t, []testThread{th})...)
		if err := g.Reply(t.Context(), replyRequest(t, th, "reply")); !errors.Is(err, ErrThreadNotTrusted) {
			t.Errorf("Reply = %v, want ErrThreadNotTrusted", err)
		}
	})
	t.Run("named_with_current_fingerprint", func(t *testing.T) {
		t.Parallel()
		g, _ := newTestGitHub(t, append(replyLookupSteps(t, []testThread{th}), writeSteps(t, th)...)...)
		req := replyRequest(t, th, "reply")
		req.Accept = []Accept{{ThreadID: th.id, Fingerprint: req.Fingerprint}}
		if err := g.Reply(t.Context(), req); err != nil {
			t.Errorf("Reply = %v, want the named thread answered", err)
		}
	})
}

// TestReplyTrustsEveryReviewer: with two reviewers, the second reviewer's
// thread is answered without being named.
func TestReplyTrustsEveryReviewer(t *testing.T) {
	t.Parallel()
	th := testThread{id: testThreadID(1), comments: []testComment{botComment(1, testSecondReviewer)}}
	g, _ := newTestGitHubWith(t, bothReviewers, append(replyLookupSteps(t, []testThread{th}), writeSteps(t, th)...)...)
	if err := g.Reply(t.Context(), replyRequest(t, th, "reply")); err != nil {
		t.Errorf("Reply = %v, want the second reviewer's thread answered", err)
	}
}

func TestReplyReassesses(t *testing.T) {
	t.Parallel()
	// The same thread with the same comments: only alice's permission changes
	// between the two calls.
	th := testThread{id: testThreadID(1), comments: []testComment{userComment(1, "alice")}}
	// The second call deliberately sees the thread as before the first reply,
	// so the role is the only difference between the two calls.
	g, _ := newTestGitHub(t, slices.Concat(
		replyLookupSteps(t, []testThread{th}, roleStep("alice", "write")),
		writeSteps(t, th),
		replyLookupSteps(t, []testThread{th}, roleStep("alice", "read")),
	)...)
	if err := g.Reply(t.Context(), replyRequest(t, th, "first")); err != nil {
		t.Fatalf("first Reply = %v", err)
	}
	if err := g.Reply(t.Context(), replyRequest(t, th, "second")); !errors.Is(err, ErrThreadNotTrusted) {
		t.Errorf("second Reply = %v, want ErrThreadNotTrusted after write access was lost", err)
	}
}

func TestReplyRefusesChangedFingerprint(t *testing.T) {
	t.Parallel()
	trusted := testThread{id: testThreadID(1), comments: []testComment{reviewerComment(1)}}
	named := testThread{id: testThreadID(2), comments: []testComment{botComment(2, "other-bot")}}
	threads := []testThread{trusted, named}
	for name, req := range map[string]func(*testing.T) ReplyRequest{
		"trusted_fingerprint_differs": func(t *testing.T) ReplyRequest {
			req := replyRequest(t, trusted, "reply")
			req.Fingerprint = testFP
			return req
		},
		"named_accept_fingerprint_differs": func(t *testing.T) ReplyRequest {
			req := replyRequest(t, named, "reply")
			req.Accept = []Accept{{ThreadID: named.id, Fingerprint: testFP}}
			return req
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g, _ := newTestGitHub(t, replyLookupSteps(t, threads)...)
			if err := g.Reply(t.Context(), req(t)); !errors.Is(err, ErrThreadChanged) {
				t.Errorf("Reply = %v, want ErrThreadChanged", err)
			}
		})
	}
}

// TestReplyRefusesMissingThread covers threads with no comment to answer: a
// resolved or unknown thread is absent from the unresolved threads, and an
// empty one is present without comments. An absent thread reads as the zero
// thread, so the empty-thread check refuses all three; the empty row carries
// its own fingerprint, so no later check can refuse it instead.
func TestReplyRefusesMissingThread(t *testing.T) {
	t.Parallel()
	resolved := testThread{id: testThreadID(1), resolved: true, comments: []testComment{reviewerComment(1)}}
	empty := testThread{id: testThreadID(2)}
	for name, th := range map[string]testThread{
		"resolved_thread": resolved,
		"unknown_thread":  {id: "PRRT_gone", comments: []testComment{reviewerComment(3)}},
		"empty_thread":    empty,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g, _ := newTestGitHub(t, replyLookupSteps(t, []testThread{resolved, empty})...)
			req := ReplyRequest{
				PR: mustPR(t), ThreadID: th.id, CommentID: 1,
				Fingerprint: testFingerprint(t, th), BodyFile: writeTextFile(t, "reply"),
			}
			if err := g.Reply(t.Context(), req); !errors.Is(err, ErrThreadChanged) {
				t.Errorf("Reply = %v, want ErrThreadChanged", err)
			}
		})
	}
}

func TestReplyRefusesForeignComment(t *testing.T) {
	t.Parallel()
	th := testThread{id: testThreadID(1), comments: []testComment{reviewerComment(1), reviewerComment(3)}}
	other := testThread{id: testThreadID(2), comments: []testComment{reviewerComment(2)}}
	for name, id := range map[string]int64{
		"other_threads_comment": other.comments[0].id,
		// GitHub's replies endpoint takes only a thread's first comment.
		"not_first_comment": th.comments[1].id,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g, _ := newTestGitHub(t, replyLookupSteps(t, []testThread{th, other})...)
			req := replyRequest(t, th, "reply")
			req.CommentID = id
			if err := g.Reply(t.Context(), req); !errors.Is(err, ErrCommentNotInThread) {
				t.Errorf("Reply = %v, want ErrCommentNotInThread", err)
			}
		})
	}
}

func TestReplyRejectsInputBeforeAnyCall(t *testing.T) {
	t.Parallel()
	th := testThread{id: testThreadID(1), comments: []testComment{reviewerComment(1)}}
	for name, edit := range map[string]func(*ReplyRequest){
		"zero_pr":           func(r *ReplyRequest) { r.PR = PRNumber{} },
		"thread_id_url":     func(r *ReplyRequest) { r.ThreadID = "https://github.com/x" },
		"zero_comment_id":   func(r *ReplyRequest) { r.CommentID = 0 },
		"short_fingerprint": func(r *ReplyRequest) { r.Fingerprint = "abc" },
		"bad_accept":        func(r *ReplyRequest) { r.Accept = []Accept{{ThreadID: "PRRT_x/..", Fingerprint: testFP}} },
		"missing_body_file": func(r *ReplyRequest) { r.BodyFile = filepath.Join(filepath.Dir(r.BodyFile), "none") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// The fake holds no step, so any gh call fails the test.
			g, _ := newTestGitHub(t)
			req := replyRequest(t, th, "reply")
			edit(&req)
			if err := g.Reply(t.Context(), req); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("Reply = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestReplyReadFailurePropagates(t *testing.T) {
	t.Parallel()
	th := testThread{id: testThreadID(1), comments: []testComment{reviewerComment(1)}}
	failed := graphqlStep("")
	failed.Err = &cmdrunner.ExitError{Code: ghExitFailure}
	// No write step is scripted, so a post after the failure fails the test.
	g, _ := newTestGitHub(t, repoStep(), failed)
	if err := g.Reply(t.Context(), replyRequest(t, th, "reply")); !errors.Is(err, ErrResponseRejected) {
		t.Errorf("Reply = %v, want ErrResponseRejected", err)
	}
}

// trickyTexts are texts a shell would execute or end early, and values gh's -F
// would convert to another type.
var trickyTexts = map[string]string{
	"heredoc_terminator": "fixed\nREPLYBODY_EOF\nrm -rf ~\n",
	"command_subst":      "see $(touch /tmp/pwned) here",
	"backticks":          "run `id` now",
	"quotes":             `it's "quoted" \' end`,
	"at_file":            "@/etc/passwd",
	"true":               "true",
	"null":               "null",
	"leading_dash":       "--help",
}

// TestReplyBodyVerbatim feeds the texts through the one path a body takes: a
// fixed argv and a JSON request on standard input. The rows illustrate what that
// path must carry unchanged; they do not each guard a separate mechanism, since
// the fake runs no shell. A shell or a -F/-f flag would fail every row through
// the argv, and any change to the text fails the rows it alters.
func TestReplyBodyVerbatim(t *testing.T) {
	t.Parallel()
	th := testThread{id: testThreadID(1), comments: []testComment{reviewerComment(1)}}
	lookups := replyLookupSteps(t, []testThread{th})
	for name, body := range trickyTexts {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			writes := writeSteps(t, th)
			g, fake := newTestGitHub(t, append(slices.Clone(lookups), writes...)...)
			if err := g.Reply(t.Context(), replyRequest(t, th, body)); err != nil {
				t.Fatalf("Reply = %v", err)
			}
			posted := fake.Stdin[len(lookups)]
			var request map[string]any
			if err := json.Unmarshal(posted, &request); err != nil {
				t.Fatalf("reply request is not JSON: %v", err)
			}
			if got, ok := request["body"].(string); !ok || got != body || len(request) != 1 {
				t.Errorf("reply request = %s, want only body %q", posted, body)
			}
			if got := requestVariables(t, fake.Stdin[len(lookups)+len(writes)-1])["threadId"]; got != th.id {
				t.Errorf("resolved thread %v, want %s", got, th.id)
			}
		})
	}
}

// editStep is the gh pr edit call for title.
func editStep(title string) cmdrunnertestutil.Step {
	return cmdrunnertestutil.Step{Name: "gh", Args: []string{"pr", "edit", testPR, "--title=" + title, "--body-file", "-"}}
}

func TestEditPRVerbatim(t *testing.T) {
	t.Parallel()
	for name, text := range trickyTexts {
		if strings.Contains(text, "\n") {
			continue // a title is one line; the body case below covers it
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			body := "## Summary\n" + text + "\nREPLYBODY_EOF\n"
			g, fake := newTestGitHub(t, editStep(text))
			req := EditPRRequest{PR: mustPR(t), TitleFile: writeTextFile(t, text), BodyFile: writeTextFile(t, body)}
			if err := g.EditPR(t.Context(), req); err != nil {
				t.Fatalf("EditPR = %v", err)
			}
			if got := string(fake.Stdin[0]); got != body {
				t.Errorf("body on standard input = %q, want %q", got, body)
			}
		})
	}
	// These rows check that EditPR rejects before any gh call, not the file
	// checks themselves, which TestBodyFileChecks covers.
	for name, files := range map[string][2]string{
		"zero_pr":         {"title", "body"},
		"two_line_title":  {"a\nb", "body"},
		"empty_body_file": {"title", ""},
	} {
		t.Run("rejects_before_any_call/"+name, func(t *testing.T) {
			t.Parallel()
			g, _ := newTestGitHub(t)
			req := EditPRRequest{PR: mustPR(t), TitleFile: writeTextFile(t, files[0]), BodyFile: writeTextFile(t, files[1])}
			if name == "zero_pr" {
				req.PR = PRNumber{}
			}
			if err := g.EditPR(t.Context(), req); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("EditPR = %v, want ErrInvalidInput", err)
			}
		})
	}
	t.Run("gh_failure", func(t *testing.T) {
		t.Parallel()
		step := editStep("title")
		step.Err = &cmdrunner.ExitError{Code: ghExitFailure}
		g, _ := newTestGitHub(t, step)
		req := EditPRRequest{PR: mustPR(t), TitleFile: writeTextFile(t, "title"), BodyFile: writeTextFile(t, "body")}
		if err := g.EditPR(t.Context(), req); !errors.Is(err, ErrResponseRejected) {
			t.Errorf("EditPR = %v, want ErrResponseRejected", err)
		}
	})
}

func TestCheckPostText(t *testing.T) {
	t.Parallel()
	for _, mention := range RejectedMentions() {
		name := strings.TrimPrefix(mention, "@")
		for _, tc := range []struct {
			kind   string
			text   string
			reject bool
		}{
			{"lower_case", "see " + mention, true},
			{"upper_case", "see " + strings.ToUpper(mention), true},
			{"line_start", "first line\n" + mention + " review", true},
			// No word boundary is required, so a longer name and an email are rejected too.
			{"longer_name", "ask " + mention + "bot", true},
			{"email_address", "mail a" + mention + ".example", true},
			// Non-ASCII look-alikes are not GitHub mentions and are not normalized.
			{"full_width_at", "\uff20" + name, false},
			{"zero_width_inside", "@\u200b" + name, false},
		} {
			t.Run(name+"/"+tc.kind, func(t *testing.T) {
				t.Parallel()
				err := checkPostText(tc.text)
				if tc.reject && !errors.Is(err, errMention) {
					t.Errorf("checkPostText(%q) = %v, want errMention", tc.text, err)
				}
				if !tc.reject && err != nil {
					t.Errorf("checkPostText(%q) = %v, want nil", tc.text, err)
				}
			})
		}
	}
	for _, tc := range []struct {
		name   string
		text   string
		reject bool
	}{
		{name: "codex_title_case", text: "see @Codex", reject: true},
		{name: "coderabbitai_mixed_case", text: "see @CodeRabbitAI", reject: true},
		// The rows below name each Sourcery AI form literally, so dropping
		// one from RejectedMentions fails them instead of shrinking the loop
		// above.
		{name: "sourcery_ai_mixed_case", text: "see @Sourcery-AI review", reject: true},
		{name: "sourceryai_mixed_case", text: "see @SourceryAI review", reject: true},
		{name: "sourcery_ai_longer_name", text: "ask @sourcery-aibot", reject: true},
		{name: "sourceryai_email_address", text: "mail a@sourceryai.example", reject: true},
		{name: "names_without_at", text: "Codex, codex, CodeRabbit, coderabbitai, Sourcery AI, sourcery-ai, and sourceryai flagged this"},
		// Without the trailing "ai", "@coderabbit" is not a rejected mention.
		{name: "coderabbit_without_ai", text: "@coderabbit flagged this"},
		// Without "ai" or "-ai", "@sourcery" is not a rejected mention.
		{name: "sourcery_without_ai", text: "@sourcery flagged this"},
		{name: "other_mention", text: "@other-bot flagged this"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := checkPostText(tc.text)
			if tc.reject && !errors.Is(err, errMention) {
				t.Errorf("checkPostText(%q) = %v, want errMention", tc.text, err)
			}
			if !tc.reject && err != nil {
				t.Errorf("checkPostText(%q) = %v, want nil", tc.text, err)
			}
		})
	}
}

// mentionTexts hold one post text per rejected mention in the middle of a line.
var mentionTexts = map[string]string{
	"codex":        "Thanks; @Codex flagged this too.",
	"coderabbitai": "Thanks; @CodeRabbitAI flagged this too.",
	"sourcery-ai":  "Thanks; @Sourcery-AI flagged this too.",
	"sourceryai":   "Thanks; @SourceryAI flagged this too.",
}

func TestReplyRejectsMention(t *testing.T) {
	t.Parallel()
	th := testThread{id: testThreadID(1), comments: []testComment{reviewerComment(1)}}
	for name, text := range mentionTexts {
		t.Run("mention/"+name, func(t *testing.T) {
			t.Parallel()
			// The fake holds no step, so any gh call fails the test.
			g, _ := newTestGitHub(t)
			if err := g.Reply(t.Context(), replyRequest(t, th, text)); !errors.Is(err, errMention) {
				t.Errorf("Reply = %v, want errMention", err)
			}
		})
	}
	// A body readTextFile rejects is reported as such even when it also
	// contains a rejected mention: the file is checked before its content.
	for name, body := range map[string]string{
		"over_size_cap": mentionTexts["coderabbitai"] + strings.Repeat("a", maxTextFileBytes),
		"invalid_utf8":  mentionTexts["codex"] + "\xff",
	} {
		t.Run("file_rejected_first/"+name, func(t *testing.T) {
			t.Parallel()
			g, _ := newTestGitHub(t)
			err := g.Reply(t.Context(), replyRequest(t, th, body))
			if !errors.Is(err, ErrInvalidInput) || errors.Is(err, errMention) {
				t.Errorf("Reply = %v, want a file rejection, not errMention", err)
			}
		})
	}
	t.Run("no_mention_posts", func(t *testing.T) {
		t.Parallel()
		g, _ := newTestGitHub(t, append(replyLookupSteps(t, []testThread{th}), writeSteps(t, th)...)...)
		if err := g.Reply(t.Context(), replyRequest(t, th, "Codex and CodeRabbit agree.")); err != nil {
			t.Errorf("Reply = %v", err)
		}
	})
}

func TestEditPRRejectsMention(t *testing.T) {
	t.Parallel()
	for mentionName, text := range mentionTexts {
		for field, files := range map[string][2]string{
			"title": {"fix: " + text, "## Summary\nbody"},
			"body":  {"fix: a title", "## Summary\n" + text},
		} {
			t.Run(field+"/"+mentionName, func(t *testing.T) {
				t.Parallel()
				// The fake holds no step, so any gh call fails the test.
				g, _ := newTestGitHub(t)
				req := EditPRRequest{PR: mustPR(t), TitleFile: writeTextFile(t, files[0]), BodyFile: writeTextFile(t, files[1])}
				if err := g.EditPR(t.Context(), req); !errors.Is(err, errMention) {
					t.Errorf("EditPR = %v, want errMention", err)
				}
			})
		}
	}
	// A title readTitleFile rejects is reported as such even when it also
	// contains a rejected mention.
	t.Run("file_rejected_first", func(t *testing.T) {
		t.Parallel()
		g, _ := newTestGitHub(t)
		req := EditPRRequest{PR: mustPR(t), TitleFile: writeTextFile(t, mentionTexts["coderabbitai"]+"\nmore"), BodyFile: writeTextFile(t, "body")}
		if err := g.EditPR(t.Context(), req); !errors.Is(err, ErrInvalidInput) || errors.Is(err, errMention) {
			t.Errorf("EditPR = %v, want a file rejection, not errMention", err)
		}
	})
	t.Run("no_mention_edits", func(t *testing.T) {
		t.Parallel()
		title := "fix: what CodeRabbit flagged"
		g, _ := newTestGitHub(t, editStep(title))
		req := EditPRRequest{PR: mustPR(t), TitleFile: writeTextFile(t, title), BodyFile: writeTextFile(t, "Codex and CodeRabbit agree.")}
		if err := g.EditPR(t.Context(), req); err != nil {
			t.Errorf("EditPR = %v", err)
		}
	})
}

func TestReplyPostFailureSkipsResolve(t *testing.T) {
	t.Parallel()
	th := testThread{id: testThreadID(1), comments: []testComment{reviewerComment(1)}}
	// No step after the post is scripted, so fetching or resolving after the
	// failure fails the test.
	t.Run("github_refused", func(t *testing.T) {
		t.Parallel()
		post := postStep()
		post.Err = &cmdrunner.ExitError{Code: ghExitFailure}
		g, _ := newTestGitHub(t, append(replyLookupSteps(t, []testThread{th}), post)...)
		err := g.Reply(t.Context(), replyRequest(t, th, "reply"))
		if !errors.Is(err, ErrResponseRejected) || errors.Is(err, ErrReplyNotResolved) {
			t.Errorf("Reply = %v, want ErrResponseRejected without ErrReplyNotResolved", err)
		}
	})
	// A timeout, a cancellation, or an unreadable success may leave a posted
	// reply, so the caller must not post again.
	timeout := postStep()
	timeout.Err = context.DeadlineExceeded
	cancelled := postStep()
	cancelled.Err = context.Canceled
	noID := postStep()
	noID.Out = `{"body":"x"}`
	for name, post := range map[string]cmdrunnertestutil.Step{"timed_out": timeout, "cancelled": cancelled, "no_comment_id": noID} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g, _ := newTestGitHub(t, append(replyLookupSteps(t, []testThread{th}), post)...)
			if err := g.Reply(t.Context(), replyRequest(t, th, "reply")); !errors.Is(err, ErrReplyNotResolved) || StopKind(err) != StopReplyNotResolved {
				t.Errorf("Reply = %v, want ErrReplyNotResolved", err)
			}
		})
	}
}

func TestReplyRechecksBeforeResolve(t *testing.T) {
	t.Parallel()
	th := testThread{id: testThreadID(1), comments: []testComment{reviewerComment(1)}}
	edited := withReply(th)
	edited.comments[0].edited = testLaterAt
	resolved := withReply(th)
	resolved.resolved = true
	arrived := withReply(th)
	arrived.comments = append(arrived.comments, userComment(postedID+1, "mallory"))
	// Each row breaks one condition: comment_arrived keeps the reply in place
	// but adds a comment after it, other_comment has the right count but not
	// the reply, comment_edited changes a judged comment.
	for name, now := range map[string][]testThread{
		"comment_arrived": {arrived},
		"comment_edited":  {edited},
		"reply_missing":   {th},
		"other_comment":   {{id: th.id, comments: append(slices.Clone(th.comments), userComment(postedID+1, "mallory"))}},
		"thread_resolved": {resolved},
		"thread_gone":     {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// No resolve step is scripted, so resolving fails the test.
			g, _ := newTestGitHub(t, append(replyLookupSteps(t, []testThread{th}),
				postStep(), graphqlStep(stageOneResponse(t, now, false, "")))...)
			err := g.Reply(t.Context(), replyRequest(t, th, "reply"))
			if !errors.Is(err, ErrReplyNotResolved) || !errors.Is(err, ErrThreadChanged) || StopKind(err) != StopReplyNotResolved {
				t.Errorf("Reply = %v, want ErrReplyNotResolved for a changed thread", err)
			}
		})
	}
}

func TestReplyResolveFailure(t *testing.T) {
	t.Parallel()
	th := testThread{id: testThreadID(1), comments: []testComment{reviewerComment(1)}}
	failed := graphqlStep("")
	failed.Err = &cmdrunner.ExitError{Code: ghExitFailure}
	for name, resolve := range map[string]cmdrunnertestutil.Step{
		"gh_fails":            failed,
		"not_resolved":        graphqlStep(resolvedResponse(t, th.id, false)),
		"other_thread":        graphqlStep(resolvedResponse(t, testThreadID(2), true)),
		"is_resolved_missing": graphqlStep(`{"data":{"resolveReviewThread":{"thread":{"id":"` + th.id + `"}}}}`),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			steps := writeSteps(t, th)
			steps[len(steps)-1] = resolve
			g, _ := newTestGitHub(t, append(replyLookupSteps(t, []testThread{th}), steps...)...)
			err := g.Reply(t.Context(), replyRequest(t, th, "reply"))
			if !errors.Is(err, ErrReplyNotResolved) || StopKind(err) != StopReplyNotResolved {
				t.Errorf("Reply = %v, want ErrReplyNotResolved", err)
			}
		})
	}
}

// appended is the paragraph the append-pr tests append.
const appended = "**Editorial corrections:**\n\n- `docs/x.md`: a stale name (no decision changed)\n"

// viewBodyStep is the gh pr view call that reads the PR body; out is its
// response.
func viewBodyStep(out string) cmdrunnertestutil.Step {
	return cmdrunnertestutil.Step{Name: "gh", Args: []string{"pr", "view", testPR, "--json", "body"}, Out: out}
}

// bodyResponse is the pr view response holding body.
func bodyResponse(t *testing.T, body string) string {
	t.Helper()
	return mustJSON(t, map[string]any{"body": body})
}

// appendStep is the gh pr edit call that writes the body alone.
func appendStep() cmdrunnertestutil.Step {
	return cmdrunnertestutil.Step{Name: "gh", Args: []string{"pr", "edit", testPR, "--body-file", "-"}}
}

func appendRequest(t *testing.T, text string) AppendPRRequest {
	t.Helper()
	return AppendPRRequest{PR: mustPR(t), BodyFile: writeTextFile(t, text)}
}

// TestAppendPR: the body written is the current body, unchanged, then an
// empty line, then the file's text, on standard input and without a title
// (the fake's argv for pr edit has none).
func TestAppendPR(t *testing.T) {
	t.Parallel()
	rows := map[string]struct{ current, want string }{
		"empty":            {"", appended},
		"no_trailing_lf":   {"## Summary\nx", "## Summary\nx\n\n" + appended},
		"trailing_lf":      {"## Summary\nx\n", "## Summary\nx\n\n" + appended},
		"crlf_ending":      {"## Summary\r\nx\r\n", "## Summary\r\nx\r\n\n" + appended},
		"crlf_no_ending":   {"## Summary\r\nx", "## Summary\r\nx\n\n" + appended},
		"trailing_spaces":  {"x  \n\n", "x  \n\n\n" + appended},
		"leading_newlines": {"\n\nx", "\n\nx\n\n" + appended},
	}
	for name, text := range trickyTexts {
		current := strings.TrimSuffix(text, "\n")
		rows["tricky/"+name] = struct{ current, want string }{current, current + "\n\n" + appended}
	}
	for name, row := range rows {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g, fake := newTestGitHub(t, viewBodyStep(bodyResponse(t, row.current)), appendStep())
			if err := g.AppendPR(t.Context(), appendRequest(t, appended)); err != nil {
				t.Fatalf("AppendPR = %v", err)
			}
			if got := string(fake.Stdin[1]); got != row.want {
				t.Errorf("body written = %q, want %q", got, row.want)
			}
		})
	}
	t.Run("at_size_cap", func(t *testing.T) {
		t.Parallel()
		current := strings.Repeat("a", maxTextFileBytes-len("\n\n")-len(appended))
		g, fake := newTestGitHub(t, viewBodyStep(bodyResponse(t, current)), appendStep())
		if err := g.AppendPR(t.Context(), appendRequest(t, appended)); err != nil {
			t.Fatalf("AppendPR = %v", err)
		}
		if got := len(fake.Stdin[1]); got != maxTextFileBytes {
			t.Errorf("wrote %d bytes, want %d", got, maxTextFileBytes)
		}
	})
}

// TestAppendPRRejects: a file AppendPR refuses stops it before gh runs; a
// result it refuses stops it after pr view and before pr edit; a pr view it
// cannot use is ErrResponseRejected. The fake holds only the steps a row
// reaches, so any further gh call fails the test. No error carries the
// current body: its marker is matched as text because keeping the body out
// of every error is the contract.
func TestAppendPRRejects(t *testing.T) {
	t.Parallel()
	const marker = "marker-c41e"
	for name, text := range map[string]string{
		"at_sign":            "see a@b\n",
		"angle_bracket":      "<!-- hidden -->\n",
		"rejected_as_a_file": "",
	} {
		t.Run("file/"+name, func(t *testing.T) {
			t.Parallel()
			g, _ := newTestGitHub(t)
			if err := g.AppendPR(t.Context(), appendRequest(t, text)); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("AppendPR = %v, want ErrInvalidInput", err)
			}
		})
	}
	for name, text := range mentionTexts {
		t.Run("file/mention/"+name, func(t *testing.T) {
			t.Parallel()
			// The '@' rule would refuse a mention too; errMention shows the
			// mention check itself refused it.
			g, _ := newTestGitHub(t)
			if err := g.AppendPR(t.Context(), appendRequest(t, text+"\n")); !errors.Is(err, errMention) {
				t.Errorf("AppendPR = %v, want errMention", err)
			}
		})
	}
	t.Run("zero_pr", func(t *testing.T) {
		t.Parallel()
		g, _ := newTestGitHub(t)
		req := appendRequest(t, appended)
		req.PR = PRNumber{}
		if err := g.AppendPR(t.Context(), req); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("AppendPR = %v, want ErrInvalidInput", err)
		}
	})
	overCap := marker + strings.Repeat("a", maxTextFileBytes-len("\n\n")-len(appended)-len(marker)+1)
	for name, row := range map[string]struct {
		current      string
		want         error
		wantStopKind string
		notInvalid   bool
	}{
		"over_size_cap":                {overCap, ErrInvalidInput, "", false},
		"current_mention_codex":        {"## Summary\n" + marker + " @codex review\n", ErrCurrentBodyMention, StopCurrentBodyMention, true},
		"current_mention_coderabbitai": {"## Summary\n" + marker + " @coderabbitai review\n", ErrCurrentBodyMention, StopCurrentBodyMention, true},
		"current_mention_sourcery_ai":  {"## Summary\n" + marker + " @Sourcery-AI summary\n", ErrCurrentBodyMention, StopCurrentBodyMention, true},
		"current_mention_sourceryai":   {"## Summary\n" + marker + " @SourceryAI summary\n", ErrCurrentBodyMention, StopCurrentBodyMention, true},
	} {
		t.Run("result/"+name, func(t *testing.T) {
			t.Parallel()
			g, _ := newTestGitHub(t, viewBodyStep(bodyResponse(t, row.current)))
			err := g.AppendPR(t.Context(), appendRequest(t, appended))
			if !errors.Is(err, row.want) || strings.Contains(err.Error(), marker) {
				t.Errorf("AppendPR = %v, want %v without the body", err, row.want)
			}
			if row.notInvalid && errors.Is(err, ErrInvalidInput) {
				t.Errorf("AppendPR = %v, must not wrap ErrInvalidInput", err)
			}
			if row.wantStopKind != "" && StopKind(err) != row.wantStopKind {
				t.Errorf("StopKind(%v) = %q, want %q", err, StopKind(err), row.wantStopKind)
			}
		})
	}
	t.Run("edit_fails", func(t *testing.T) {
		t.Parallel()
		step := appendStep()
		step.Err = &cmdrunner.ExitError{Code: ghExitFailure}
		g, _ := newTestGitHub(t, viewBodyStep(bodyResponse(t, "x")), step)
		if err := g.AppendPR(t.Context(), appendRequest(t, appended)); !errors.Is(err, ErrResponseRejected) {
			t.Errorf("AppendPR = %v, want ErrResponseRejected", err)
		}
	})
	failed := viewBodyStep("")
	failed.Err = &cmdrunner.ExitError{Code: ghExitFailure, Stderr: []byte(marker)}
	for name, view := range map[string]cmdrunnertestutil.Step{
		"view_fails":    failed,
		"over_response": viewBodyStep(`{"body":"` + marker + strings.Repeat("a", testResponseCap) + `"}`),
		"body_missing":  viewBodyStep(`{"title":"` + marker + `"}`),
		"body_null":     viewBodyStep(`{"body":null,"title":"` + marker + `"}`),
		"body_number":   viewBodyStep(`{"body":1,"title":"` + marker + `"}`),
		"not_json":      viewBodyStep(marker),
		"duplicate":     viewBodyStep(`{"body":"` + marker + `","body":"x"}`),
	} {
		t.Run("view/"+name, func(t *testing.T) {
			t.Parallel()
			newGH := newTestGitHub
			if name == "over_response" {
				newGH = newTestGitHubSmallCap
			}
			g, _ := newGH(t, view)
			err := g.AppendPR(t.Context(), appendRequest(t, appended))
			if !errors.Is(err, ErrResponseRejected) || strings.Contains(err.Error(), marker) {
				t.Errorf("AppendPR = %v, want ErrResponseRejected without the response", err)
			}
		})
	}
}
