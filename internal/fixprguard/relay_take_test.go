//go:build test

package fixprguard

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cmdrunnertestutil "github.com/isseis/yt2column/internal/cmdrunner/testutil"
	"github.com/isseis/yt2column/internal/fixprguard/fixprguardtest"
	"github.com/isseis/yt2column/internal/relayinputs"
)

// takeMarker is placed in a result file where no output may carry it.
const takeMarker = "MARKER-7f3a"

// relayTake is a prompt made in a relay repository, ready for a take.
type relayTake struct {
	r      relayRepo
	w      *Worktree
	prompt RelayPromptResult
}

func newRelayTake(t *testing.T) relayTake {
	t.Helper()
	return newRelayTakeIn(t, newRelayRepo(t))
}

// newRelayTakeIn makes the prompt in r, so a caller can set r up (a hook, a
// file) before the baseline is taken.
func newRelayTakeIn(t *testing.T, r relayRepo) relayTake {
	t.Helper()
	files := formatRelayFiles(t, relayTestInputs(t, r), relayinputs.Answers{ReviewerFamily: relayinputs.FamilyGemini})
	w, _ := newTestWorktree(t, r.Dir, r.Home)
	res, err := w.RelayPrompt(t.Context(), relayGitHub(t, openPRJSON(r)), files.request(t))
	if err != nil {
		t.Fatalf("RelayPrompt: %v", err)
	}
	return relayTake{r: r, w: w, prompt: res}
}

// header is a valid header for the take's prompt.
func (k relayTake) header(model string) string {
	return fmt.Sprintf("Relay-Review-Model: %s\nRelay-Review-Family: Gemini\nRelay-Review-Range: %s..%s\nRelay-Review-Prompt: %s\nRelay-Review-End\n",
		model, k.r.base, k.r.head, k.prompt.PromptID)
}

// validResult is an accepted result file with one finding on the tracked
// test file, the marker only in its problem text.
func (k relayTake) validResult() string {
	return k.header("gemini-3-pro") + "\n### F1\nLocation: " + testFile + ":1\nProblem: " + takeMarker +
		"\nIntroduced: this-pr\nHarm: h\nVerification: v\nSeverity: medium\n"
}

func (k relayTake) writeResult(t *testing.T, content string) {
	t.Helper()
	writeFile(t, filepath.Join(k.r.Dir, k.prompt.ResultFile), content)
}

// run takes the result with gh answering steps, writing the findings to a
// new path; it returns the output, the findings path, and the error.
func (k relayTake) run(t *testing.T, steps ...cmdrunnertestutil.Step) (TakeResult, string, error) {
	t.Helper()
	g, err := NewGitHubWithoutReviewer(cmdrunnertestutil.New(t, steps...))
	if err != nil {
		t.Fatal(err)
	}
	arg, err := ParseRelayPRArg(testPR)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "findings.md")
	w, _ := newTestWorktree(t, k.r.Dir, k.r.Home)
	res, err := w.RelayTake(t.Context(), g, RelayTakeRequest{PR: arg, Token: k.prompt.Token, FindingsOut: out})
	return res, out, err
}

// ghSteps answer the PR conditions with prJSON.
func ghSteps(prJSON string) []cmdrunnertestutil.Step {
	return []cmdrunnertestutil.Step{repoStep(), prViewStep(relayPRFields, prJSON, nil)}
}

func TestRelayTakeAccepted(t *testing.T) {
	t.Parallel()
	k := newRelayTake(t)
	k.writeResult(t, k.validResult())
	res, out, err := k.run(t, ghSteps(openPRJSON(k.r))...)
	if err != nil {
		t.Fatalf("RelayTake: %v", err)
	}
	want := []FindingIndex{{Number: 1, Kind: LocationFileLines, Path: testFile, Start: 1, End: 1, Severity: "medium"}}
	if !slices.Equal(res.Findings, want) || len(res.Malformed) != 0 || res.PromptHead != k.r.head ||
		res.PromptCreated != "2026-12-07T08:09:10Z" || res.Model != "gemini-3-pro" || res.FamilyDiffers ||
		res.Family != relayinputs.FamilyGemini || res.PerspectiveChanged || res.AuthorSeries != ComparisonIncomparable || res.CrossSeries != ComparisonIncomparable ||
		res.Author != ComparisonDifferent || res.CrossCheck != ComparisonDifferent || res.FindingsFile != out ||
		res.ResultDigest != recordDigest([]byte(k.validResult())) {
		t.Errorf("result = %+v", res)
	}
	// The prompt's own values, from the value section the take checked.
	wantAuthors := []TakeModel{{Source: "record", Family: relayinputs.FamilyAnthropic, Series: "opus", Model: "claude-opus-5-5"}}
	wantCross := []TakeModel{{Source: "record", Family: relayinputs.FamilyAnthropic, Series: "fable", Model: "claude-fable-5-2"}}
	if res.PromptID != k.prompt.PromptID.String() || res.Range != k.r.base+".."+k.r.head || !slices.Equal(res.Kinds, []string{"code"}) ||
		!slices.Equal(res.Authors, wantAuthors) || !slices.Equal(res.CrossChecks, wantCross) {
		t.Errorf("prompt values = %q %q %q %+v %+v", res.PromptID, res.Range, res.Kinds, res.Authors, res.CrossChecks)
	}
	findings := readTestFile(t, out)
	if !strings.Contains(findings, "Problem: "+takeMarker) || !strings.HasPrefix(findings, "F1\n"+fenceBeginPrefix) {
		t.Errorf("findings file = %q", findings)
	}
	data, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), takeMarker) {
		t.Errorf("the output carries the finding's text: %s", data)
	}
}

// TestRelayTakeStateFirst: the git state is compared before the handoff
// files and GitHub, so a state change is reported as one even when the
// prompt file is also gone or rewritten, and gh never runs.
func TestRelayTakeStateFirst(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, k relayTake)
		parts  []string
	}{
		{"config_and_prompt_removed", func(t *testing.T, k relayTake) {
			k.r.Git("config", "core.relaytest", "x")
			if err := os.Remove(filepath.Join(k.r.Dir, k.prompt.PromptFile)); err != nil {
				t.Fatal(err)
			}
		}, []string{PartConfig}},
		{"replace_and_prompt_rewritten", func(t *testing.T, k relayTake) {
			k.r.Git("update-ref", "refs/replace/"+k.r.base, k.r.head)
			appendFile(t, filepath.Join(k.r.Dir, k.prompt.PromptFile), "more\n")
		}, []string{PartReplace}},
		{"replace_and_head", func(_ *testing.T, k relayTake) {
			k.r.Git("update-ref", "refs/replace/"+k.r.base, k.r.head)
			k.r.Write("docs/notes/new.md", "x\n")
			k.r.CommitAll("moved")
		}, []string{PartReplace}},
		{"replace_and_branch", func(_ *testing.T, k relayTake) {
			k.r.Git("update-ref", "refs/replace/"+k.r.base, k.r.head)
			k.r.Git("checkout", "-q", "-b", "elsewhere")
		}, []string{PartReplace}},
		{"ops_and_dirty", func(t *testing.T, k relayTake) {
			writeFile(t, filepath.Join(k.r.Dir, ".git", "MERGE_HEAD"), k.r.head+"\n")
			writeFile(t, filepath.Join(k.r.Dir, "untracked.txt"), "x\n")
		}, []string{PartOps}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			k := newRelayTake(t)
			k.writeResult(t, k.validResult())
			tc.change(t, k)
			_, out, err := k.run(t)
			wantStateParts(t, err, tc.parts...)
			if errors.Is(err, ErrWrongBranch) || errors.Is(err, ErrHeadDrift) {
				t.Errorf("the state change is also reported as a branch or head stop: %v", err)
			}
			if _, statErr := os.Lstat(out); !errors.Is(statErr, os.ErrNotExist) {
				t.Errorf("a findings file was written: %v", statErr)
			}
		})
	}
}

// TestRelayTakeStops: each check stops the take by its own kind.
func TestRelayTakeStops(t *testing.T) {
	t.Parallel()
	open := func(k relayTake) []cmdrunnertestutil.Step { return ghSteps(openPRJSON(k.r)) }
	none := func(relayTake) []cmdrunnertestutil.Step { return nil }
	pr := func(state, base, branch string, head func(k relayTake) string, cross bool) func(k relayTake) []cmdrunnertestutil.Step {
		return func(k relayTake) []cmdrunnertestutil.Step {
			return ghSteps(relayPRJSON(state, base, branch, head(k), cross))
		}
	}
	promptHead := func(k relayTake) string { return k.r.head }
	// whileGH makes a change while gh answers the PR view: a check made only
	// before gh would miss it.
	whileGH := func(change func(k relayTake)) func(k relayTake) []cmdrunnertestutil.Step {
		return func(k relayTake) []cmdrunnertestutil.Step {
			steps := open(k)
			steps[len(steps)-1].Effect = func() error { change(k); return nil }
			return steps
		}
	}
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, k relayTake)
		gh     func(k relayTake) []cmdrunnertestutil.Step
		want   error
		// outTaken puts a file at the findings path before the take.
		outTaken bool
	}{
		{"wrong_branch_local", func(_ *testing.T, k relayTake) { k.r.Git("checkout", "-q", "-b", "elsewhere") }, none, ErrWrongBranch, false},
		{"head_drift_local", func(_ *testing.T, k relayTake) {
			k.r.Write("docs/notes/new.md", "x\n")
			k.r.CommitAll("moved")
		}, none, ErrHeadDrift, false},
		{"head_drift_remote", func(_ *testing.T, k relayTake) {
			k.r.Write("docs/notes/new.md", "x\n")
			k.r.CommitAll("moved")
			k.r.Git("push", "-q", testRemote, testBranch)
			k.r.Git("reset", "-q", "--hard", k.r.head)
		}, none, ErrHeadDrift, false},
		{"dirty_work_tree", func(t *testing.T, k relayTake) { writeFile(t, filepath.Join(k.r.Dir, "untracked.txt"), "x\n") }, none, ErrDirtyWorkTree, false},
		{"result_missing", func(t *testing.T, k relayTake) {
			if err := os.Remove(filepath.Join(k.r.Dir, k.prompt.ResultFile)); err != nil {
				t.Fatal(err)
			}
		}, none, ErrMissingFile, false},
		{"result_is_a_link", func(t *testing.T, k relayTake) {
			target := filepath.Join(t.TempDir(), "outside.md")
			writeFile(t, target, k.validResult())
			name := filepath.Join(k.r.Dir, k.prompt.ResultFile)
			if err := os.Remove(name); err != nil {
				t.Fatal(err)
			}
			symlink(t, target, name)
		}, none, ErrNotRegular, false},
		{"prompt_changed", func(t *testing.T, k relayTake) {
			appendFile(t, filepath.Join(k.r.Dir, k.prompt.PromptFile), "more\n")
		}, none, ErrPromptChanged, false},
		{"pr_closed", nil, pr("CLOSED", "main", testBranch, promptHead, false), ErrPRClosed, false},
		{"base_not_main", nil, pr("OPEN", "release", testBranch, promptHead, false), ErrBaseNotMain, false},
		{"cross_repository", nil, pr("OPEN", "main", testBranch, promptHead, true), ErrCrossRepository, false},
		{"wrong_branch_on_github", nil, pr("OPEN", "main", "elsewhere", promptHead, false), ErrWrongBranch, false},
		{"head_drift_on_github", nil, pr("OPEN", "main", testBranch, func(k relayTake) string { return k.r.base }, false), ErrHeadDrift, false},
		{"findings_out_taken", nil, open, ErrNotRegular, true},
		// A switch to another clean branch or HEAD while gh ran leaves the
		// work tree clean, so only comparing the state again stops it.
		{"wrong_branch_while_gh", nil, whileGH(func(k relayTake) { k.r.Git("checkout", "-q", "-b", "elsewhere") }), ErrWrongBranch, false},
		{"head_drift_while_gh", nil, whileGH(func(k relayTake) {
			k.r.Write("docs/notes/new.md", "x\n")
			k.r.CommitAll("moved")
		}), ErrHeadDrift, false},
		// The same branch and head in another repository: the prompt names
		// another PR.
		{"prompt_for_another_pr", nil, func(k relayTake) []cmdrunnertestutil.Step {
			other := repoStep()
			other.Out = `{"nameWithOwner":"someone/else"}`
			return []cmdrunnertestutil.Step{other, prViewStep(relayPRFields, openPRJSON(k.r), nil)}
		}, ErrInvalidInput, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			k := newRelayTake(t)
			k.writeResult(t, k.validResult())
			if tc.change != nil {
				tc.change(t, k)
			}
			g, err := NewGitHubWithoutReviewer(cmdrunnertestutil.New(t, tc.gh(k)...))
			if err != nil {
				t.Fatal(err)
			}
			arg, err := ParseRelayPRArg(testPR)
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "findings.md")
			if tc.outTaken {
				writeFile(t, out, "earlier\n")
			}
			_, err = k.w.RelayTake(t.Context(), g, RelayTakeRequest{PR: arg, Token: k.prompt.Token, FindingsOut: out})
			if !errors.Is(err, tc.want) {
				t.Fatalf("RelayTake = %v, want %v", err, tc.want)
			}
			if errors.Is(err, ErrGitStateChanged) {
				t.Errorf("also a git state stop: %v", err)
			}
			if tc.outTaken {
				if got := readTestFile(t, out); got != "earlier\n" {
					t.Errorf("the findings path was written: %q", got)
				}
			} else if _, statErr := os.Lstat(out); !errors.Is(statErr, os.ErrNotExist) {
				t.Errorf("a findings file was written: %v", statErr)
			}
		})
	}
	t.Run("other_repository_url", func(t *testing.T) {
		t.Parallel()
		k := newRelayTake(t)
		k.writeResult(t, k.validResult())
		g, err := NewGitHubWithoutReviewer(cmdrunnertestutil.New(t, repoStep()))
		if err != nil {
			t.Fatal(err)
		}
		arg, err := ParseRelayPRArg("https://github.com/someone/else/pull/" + testPR)
		if err != nil {
			t.Fatal(err)
		}
		_, err = k.w.RelayTake(t.Context(), g, RelayTakeRequest{PR: arg, Token: k.prompt.Token, FindingsOut: filepath.Join(t.TempDir(), "f.md")})
		if !errors.Is(err, ErrInvalidInput) {
			t.Errorf("RelayTake = %v, want ErrInvalidInput", err)
		}
	})
	t.Run("target_file_stop_record", func(t *testing.T) {
		t.Parallel()
		k := newRelayTake(t)
		k.writeResult(t, k.validResult())
		writeFile(t, filepath.Join(k.r.Dir, "build", "CLAUDE.md"), "watched\n")
		_, _, err := k.run(t)
		wantStateParts(t, err, PartIgnored)
		if _, statErr := os.Stat(filepath.Join(k.r.Dir, ".git", relayRecords(k.prompt.PromptID).stop)); statErr != nil {
			t.Errorf("no stop record under the prompt's name: %v", statErr)
		}
	})
}

// TestRelayTakeRejectsWithoutEcho: a rejected result file is named by its
// rule only; the marker placed in the part the rule rejects reaches neither
// the error nor a findings file.
func TestRelayTakeRejectsWithoutEcho(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		content func(k relayTake) string
		want    RelayRejection
	}{
		{"encoding", func(k relayTake) string { return k.validResult() + takeMarker + "\x01\n" }, RejectEncoding},
		{"too_large", func(k relayTake) string {
			return k.validResult() + takeMarker + strings.Repeat("x", maxRelayResultBytes) + "\n"
		}, RejectTooLarge},
		{"header", func(k relayTake) string { return strings.Replace(k.validResult(), "gemini-3-pro", takeMarker+"@x", 1) }, RejectHeader},
		{"prompt_id", func(k relayTake) string {
			return strings.Replace(k.validResult(), k.prompt.PromptID.String(), "relay-7f3a7f3a7f3a7f3a", 1)
		}, RejectPromptID},
		{"range", func(k relayTake) string {
			return strings.Replace(k.validResult(), k.r.base+"..", strings.Repeat("7", 40)+"..", 1)
		}, RejectRange},
		{"findings", func(k relayTake) string { return k.header("gemini-3-pro") + takeMarker + "\n" }, RejectFindings},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			k := newRelayTake(t)
			k.writeResult(t, tc.content(k))
			_, out, err := k.run(t, ghSteps(openPRJSON(k.r))...)
			rej, ok := errors.AsType[*ResultRejectedError](err)
			if !ok || rej.Rule != tc.want {
				t.Fatalf("RelayTake = %v, want the %q rule", err, tc.want)
			}
			if strings.Contains(err.Error(), takeMarker) || strings.Contains(err.Error(), "7f3a") || strings.Contains(err.Error(), "7777") {
				t.Errorf("the error carries the file's text: %v", err)
			}
			if _, statErr := os.Lstat(out); !errors.Is(statErr, os.ErrNotExist) {
				t.Errorf("a findings file was written: %v", statErr)
			}
		})
	}
}

// TestRelayCheck: the conditions a relay review starts from, with nothing
// written in build/ or the git directory.
func TestRelayCheck(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		pr    func(r relayRepo) string
		dirty bool
		want  error
	}{
		{"ok", openPRJSON, false, nil},
		{"closed", func(r relayRepo) string { return relayPRJSON("CLOSED", "main", testBranch, r.head, false) }, false, ErrPRClosed},
		{"wrong_branch", func(r relayRepo) string { return relayPRJSON("OPEN", "main", "other", r.head, false) }, false, ErrWrongBranch},
		{"head_drift", func(r relayRepo) string { return relayPRJSON("OPEN", "main", testBranch, r.base, false) }, false, ErrHeadDrift},
		{"dirty", openPRJSON, true, ErrDirtyWorkTree},
		// A cross-repository flag of another shape is a rejected response,
		// not a cross-repository PR.
		{"cross_flag_not_bool", func(r relayRepo) string {
			return strings.Replace(openPRJSON(r), `"isCrossRepository":false`, `"isCrossRepository":"false"`, 1)
		}, false, ErrResponseRejected},
		{"head_repository_null", func(r relayRepo) string {
			return strings.Replace(openPRJSON(r), `"headRepository":{"id":"R"}`, `"headRepository":null`, 1)
		}, false, ErrResponseRejected},
		// A PR from a deleted fork: GitHub gives no head repository, and the
		// flag alone makes it a cross-repository PR.
		{"cross_head_repository_null", func(r relayRepo) string {
			return strings.Replace(strings.Replace(openPRJSON(r), `"headRepository":{"id":"R"}`, `"headRepository":null`, 1),
				`"isCrossRepository":false`, `"isCrossRepository":true`, 1)
		}, false, ErrCrossRepository},
		{"cross_head_repository_string", func(r relayRepo) string {
			return strings.Replace(strings.Replace(openPRJSON(r), `"headRepository":{"id":"R"}`, `"headRepository":"R"`, 1),
				`"isCrossRepository":false`, `"isCrossRepository":true`, 1)
		}, false, ErrResponseRejected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRelayRepo(t)
			if tc.dirty {
				writeFile(t, filepath.Join(r.Dir, "untracked.txt"), "x\n")
			}
			arg, err := ParseRelayPRArg("https://github.com/isseis/yt2column/pull/" + testPR)
			if err != nil {
				t.Fatal(err)
			}
			w, _ := newTestWorktree(t, r.Dir, r.Home)
			res, err := w.RelayCheck(t.Context(), relayGitHub(t, tc.pr(r)), arg)
			if !errors.Is(err, tc.want) || (tc.want == ErrResponseRejected && errors.Is(err, ErrCrossRepository)) {
				t.Fatalf("RelayCheck = %v, want %v", err, tc.want)
			}
			if err == nil && (res.PR != 42 || res.Head != r.head) {
				t.Errorf("result = %+v", res)
			}
			if build, records := relayWritten(t, r); build != nil || records != nil {
				t.Errorf("written: build/ %v, records %v", build, records)
			}
		})
	}
}

// TestRelayLocations: the paths a location may name are the range's changes
// (a deleted path while nothing, or a file git does not ignore, is at it)
// and HEAD's tracked files, less the tracked files git's ignore rules match
// and anything under .git (a crafted tree can hold one), and the commits are
// the range's.
func TestRelayLocations(t *testing.T) {
	t.Parallel()
	r := newRelayRepo(t)
	r.Write(".gitignore", "build/\nignored.md\n")
	r.Write("ignored.md", "x\n")
	r.Git("add", "-f", "ignored.md")
	r.Write(".gitignore", "build/\nignored.md\nplanted.log\ncased.log\nCASED.LOG\n")
	r.Write("planted.log", "x\n")
	r.Write("cased.log", "x\n")
	r.Write("gone.md", "x\n")
	r.Write("dir/old.md", "x\n")
	r.Write("restored.md", "x\n")
	r.Git("add", "-f", "planted.log", "cased.log")
	r.CommitAll("track an ignored file")
	base := r.Head()
	r.Git("rm", "-q", "planted.log", "cased.log", "gone.md", "dir/old.md", "restored.md")
	// The range replaces the directory with a file: dir/old.md is deleted,
	// and nothing can be at it (lstat says ENOTDIR, not ENOENT).
	r.Write("dir", "x\n")
	r.CommitAll("delete three files")
	// An ignored file written where the range deleted one: the status stays
	// clean, and the path must not name it.
	r.Write("planted.log", "x\n")
	blob := strings.TrimSpace(r.Git("hash-object", "-w", "--stdin", "--path", "x"))
	tree := strings.TrimSpace(r.Git("write-tree"))
	sub := strings.TrimSpace(runGitStdin(t, r, "100644 blob "+blob+"\tx\n", "mktree"))
	nested := strings.TrimSpace(runGitStdin(t, r, "040000 tree "+sub+"\t.GIT\n", "mktree"))
	listing := r.Git("ls-tree", tree) + "100644 blob " + blob + "\t.git\n" + "040000 tree " + nested + "\tsub\n"
	crafted := strings.TrimSpace(runGitStdin(t, r, listing, "mktree"))
	head := strings.TrimSpace(r.Git("commit-tree", crafted, "-p", r.Head(), "-m", "crafted"))
	r.Write("untracked.md", "x\n")
	// A file git does not ignore written back where the range deleted one,
	// as a fix that restores it does: the path still names it.
	r.Write("restored.md", "x\n")
	// An ignored file whose name differs from a deleted path only in case.
	// On a filesystem that ignores case, os.Lstat finds it at cased.log, and
	// git's pathspec does not list it under that name: the path must not
	// name it. Elsewhere nothing is at cased.log, so the path names nothing
	// and stays a location.
	r.Write("CASED.LOG", "x\n")
	_, statErr := os.Lstat(filepath.Join(r.Dir, "cased.log"))
	foldsCase := statErr == nil
	w, _ := newTestWorktree(t, r.Dir, r.Home)
	loc, err := w.relayLocations(t.Context(), relayinputs.CommitRange{Base: base, Head: head})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{testFile, ".gitignore", "gone.md", "dir/old.md", "restored.md"} {
		if _, ok := loc.paths[p]; !ok {
			t.Errorf("%s is not a location", p)
		}
	}
	for _, p := range []string{"ignored.md", ".git", "sub/.GIT/x", "untracked.md", "planted.log"} {
		if _, ok := loc.paths[p]; ok {
			t.Errorf("%s is a location", p)
		}
	}
	if _, ok := loc.paths["cased.log"]; ok == foldsCase {
		t.Errorf("cased.log is a location: %v, on a filesystem that ignores case: %v", ok, foldsCase)
	}
	if _, ok := loc.commits[head]; !ok || len(loc.commits) != 2 {
		t.Errorf("commits = %v", loc.commits)
	}
	if _, ok := loc.commits[base]; ok {
		t.Errorf("the range's base is a location")
	}
}

// runGitStdin runs git in the test repository with stdin.
func runGitStdin(t *testing.T, r relayRepo, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gitCommand, args...) //nolint:gosec // test setup runs git with fixed arguments
	cmd.Dir = r.Dir
	cmd.Env = fixprguardtest.Env(r.Home, r.Dir)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return string(out)
}

// TestRelayTakeFamilyDiffers: a reviewer that declares a family other than
// the one the user chose is reported, and its series is not compared.
func TestRelayTakeFamilyDiffers(t *testing.T) {
	t.Parallel()
	k := newRelayTake(t)
	k.writeResult(t, strings.Replace(k.validResult(), "Relay-Review-Family: Gemini", "Relay-Review-Family: Anthropic", 1))
	res, _, err := k.run(t, ghSteps(openPRJSON(k.r))...)
	if err != nil {
		t.Fatalf("RelayTake: %v", err)
	}
	if !res.FamilyDiffers || res.Family != relayinputs.FamilyAnthropic || res.Author != ComparisonSame ||
		res.AuthorSeries != ComparisonIncomparable || res.CrossSeries != ComparisonIncomparable {
		t.Errorf("result = %+v", res)
	}
}

// TestRelayGitStateStop: only a difference in the branch alone, or in HEAD
// and the push target alone, is sorted out of git-state-changed; any other
// part, and a difference that names no part, stays one.
func TestRelayGitStateStop(t *testing.T) {
	t.Parallel()
	other := errors.New("other")
	for _, tc := range []struct {
		name  string
		err   error
		want  error
		state bool
	}{
		{"branch", &GitStateError{Parts: []string{PartBranch}}, ErrWrongBranch, false},
		{"head", &GitStateError{Parts: []string{PartHead}}, ErrHeadDrift, false},
		{"head_and_remote", &GitStateError{Parts: []string{PartHead, PartRemote}}, ErrHeadDrift, false},
		{"branch_and_head", &GitStateError{Parts: []string{PartBranch, PartHead}}, ErrGitStateChanged, true},
		{"head_and_config", &GitStateError{Parts: []string{PartHead, PartConfig}}, ErrGitStateChanged, true},
		{"no_part", &GitStateError{}, ErrGitStateChanged, true},
		{"not_a_state_error", other, other, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := relayGitStateStop(tc.err)
			if !errors.Is(got, tc.want) {
				t.Errorf("relayGitStateStop = %v, want %v", got, tc.want)
			}
			if tc.state != errors.Is(got, ErrGitStateChanged) || (tc.state && (errors.Is(got, ErrHeadDrift) || errors.Is(got, ErrWrongBranch))) {
				t.Errorf("relayGitStateStop = %v: git-state-changed is %t", got, errors.Is(got, ErrGitStateChanged))
			}
		})
	}
}
