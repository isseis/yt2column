//go:build test

package ciskip

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	cmdrunnertestutil "github.com/isseis/yt2column/internal/cmdrunner/testutil"
)

func TestResolveSyntheticMergeBase(t *testing.T) {
	t.Run("valid_two_parents_matching_head", func(t *testing.T) {
		fake := cmdrunnertestutil.New(t, cmdrunnertestutil.Step{
			Name: "git",
			Args: gitArgs("rev-list", "--parents", "-n", "1", "HEAD"),
			Out:  testSHA3 + " " + testSHA1 + " " + testSHA2 + "\n",
		})
		base, reason, ok := resolveSyntheticMergeBase(t.Context(), fake, time.Second, testSHA2)
		if !ok || reason != ReasonUnspecified || base != testSHA1 {
			t.Errorf("got (%q, %q, %v), want (%q, %q, true)", base, reason, ok, testSHA1, ReasonUnspecified)
		}
	})

	cases := []struct {
		name string
		out  string
		err  error
		want Reason
	}{
		{name: "head2_mismatch", out: testSHA3 + " " + testSHA1 + " " + testSHA4 + "\n", want: ReasonMergeCommitMismatch},
		{name: "single_parent_not_merge", out: testSHA2 + " " + testSHA1 + "\n", want: ReasonMergeCommitMismatch},
		{name: "root_commit", out: testSHA2 + "\n", want: ReasonMergeCommitMismatch},
		{name: "three_parents_octopus", out: testSHA4 + " " + testSHA1 + " " + testSHA2 + " " + testSHA3 + "\n", want: ReasonMergeCommitMismatch},
		{name: "missing_trailing_newline", out: testSHA3 + " " + testSHA1 + " " + testSHA2, want: ReasonGitFailed},
		{name: "empty_output", out: "", want: ReasonGitFailed},
		{name: "uppercase_sha", out: strings.Repeat("A", 40) + " " + testSHA1 + " " + testSHA2 + "\n", want: ReasonGitFailed},
		{name: "extra_line", out: testSHA3 + " " + testSHA1 + " " + testSHA2 + "\n" + testSHA4 + "\n", want: ReasonGitFailed},
		{name: "git_error", err: errors.New("exit 128"), want: ReasonGitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := cmdrunnertestutil.New(t, cmdrunnertestutil.Step{
				Name: "git",
				Args: gitArgs("rev-list", "--parents", "-n", "1", "HEAD"),
				Out:  tc.out,
				Err:  tc.err,
			})
			base, reason, ok := resolveSyntheticMergeBase(t.Context(), fake, time.Second, testSHA2)
			if ok || base != "" || reason != tc.want {
				t.Errorf("got (%q, %q, %v), want (\"\", %q, false)", base, reason, ok, tc.want)
			}
		})
	}
}

func TestCheckOriginMain(t *testing.T) {
	cases := []struct {
		name       string
		out        string
		err        error
		wantReason Reason
		wantOK     bool
	}{
		{name: "matches", out: testSHA1 + "\n", wantReason: ReasonUnspecified, wantOK: true},
		{name: "moved", out: testSHA2 + "\n", wantReason: ReasonMainMovedAtCheckout, wantOK: false},
		{name: "missing_trailing_newline", out: testSHA1, wantReason: ReasonGitFailed, wantOK: false},
		{name: "malformed_output", out: "not-a-sha\n", wantReason: ReasonGitFailed, wantOK: false},
		{name: "git_error", err: errors.New("unknown revision"), wantReason: ReasonGitFailed, wantOK: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := cmdrunnertestutil.New(t, cmdrunnertestutil.Step{
				Name: "git",
				Args: gitArgs("rev-parse", "--verify", originMainCommitRef),
				Out:  tc.out,
				Err:  tc.err,
			})
			reason, ok := verifyOriginMain(t.Context(), fake, time.Second, testSHA1)
			if ok != tc.wantOK || reason != tc.wantReason {
				t.Errorf("got (%q, %v), want (%q, %v)", reason, ok, tc.wantReason, tc.wantOK)
			}
		})
	}
}

func TestVerifyParentCount(t *testing.T) {
	t.Run("single_parent_fake", func(t *testing.T) {
		fake := cmdrunnertestutil.New(t, cmdrunnertestutil.Step{
			Name: "git",
			Args: gitArgs("rev-list", "--parents", "-n", "1", testSHA2),
			Out:  testSHA2 + " " + testSHA1 + "\n",
		})
		parent, reason, ok := resolveSingleParent(t.Context(), fake, time.Second, testSHA2)
		if !ok || reason != ReasonUnspecified || parent != testSHA1 {
			t.Errorf("got (%q, %q, %v), want (%q, %q, true)", parent, reason, ok, testSHA1, ReasonUnspecified)
		}
	})

	fakeCases := []struct {
		name string
		out  string
		err  error
		want Reason
	}{
		{name: "root_commit", out: testSHA2 + "\n", want: ReasonNotSingleParent},
		{name: "merge_two_parents", out: testSHA2 + " " + testSHA1 + " " + testSHA3 + "\n", want: ReasonNotSingleParent},
		{name: "merge_three_parents", out: testSHA2 + " " + testSHA1 + " " + testSHA3 + " " + testSHA4 + "\n", want: ReasonNotSingleParent},
		{name: "missing_trailing_newline", out: testSHA2 + " " + testSHA1, want: ReasonGitFailed},
		{name: "unexpected_commit_sha", out: testSHA4 + " " + testSHA1 + "\n", want: ReasonGitFailed},
		{name: "git_error", err: errors.New("missing object"), want: ReasonGitFailed},
	}
	for _, tc := range fakeCases {
		t.Run(tc.name+"_fake", func(t *testing.T) {
			fake := cmdrunnertestutil.New(t, cmdrunnertestutil.Step{
				Name: "git",
				Args: gitArgs("rev-list", "--parents", "-n", "1", testSHA2),
				Out:  tc.out,
				Err:  tc.err,
			})
			parent, reason, ok := resolveSingleParent(t.Context(), fake, time.Second, testSHA2)
			if ok || parent != "" || reason != tc.want {
				t.Errorf("got (%q, %q, %v), want (\"\", %q, false)", parent, reason, ok, tc.want)
			}
		})
	}

	t.Run("real_git_root_single_and_merge", func(t *testing.T) {
		repo := newTestGitRepo(t)
		gitRunner, _ := repo.runners()

		root := repo.commit("root", map[string]string{"docs/a.md": "v1\n"})
		side := repo.commit("side", map[string]string{"docs/b.md": "v1\n"}, root)
		single := repo.commit("single", map[string]string{"docs/a.md": "v2\n"}, root)
		merge := repo.commit("merge", map[string]string{"docs/a.md": "v2\n", "docs/b.md": "v1\n"}, single, side)

		if parent, reason, ok := resolveSingleParent(t.Context(), gitRunner, 5*time.Second, root); ok || parent != "" || reason != ReasonNotSingleParent {
			t.Errorf("root commit: got (%q, %q, %v), want (\"\", %q, false)", parent, reason, ok, ReasonNotSingleParent)
		}
		if parent, reason, ok := resolveSingleParent(t.Context(), gitRunner, 5*time.Second, single); !ok || reason != ReasonUnspecified || parent != root {
			t.Errorf("single-parent commit: got (%q, %q, %v), want (%q, %q, true)", parent, reason, ok, root, ReasonUnspecified)
		}
		if parent, reason, ok := resolveSingleParent(t.Context(), gitRunner, 5*time.Second, merge); ok || parent != "" || reason != ReasonNotSingleParent {
			t.Errorf("merge commit: got (%q, %q, %v), want (\"\", %q, false)", parent, reason, ok, ReasonNotSingleParent)
		}
	})
}

func TestValidateDepDirsFile(t *testing.T) {
	t.Run("valid_typical", func(t *testing.T) {
		p := writeTempFile(t, "deps", []byte("internal/llm/\ninternal/writer/\n"))
		if _, reason, ok := validateDepDirsFile(p, defaultScriptMaxOutput, false); !ok || reason != ReasonUnspecified {
			t.Errorf("got (%q, %v), want (%q, true)", reason, ok, ReasonUnspecified)
		}
	})

	// The package directory lists use the same reader with allowEmpty: the
	// deleted list may be empty, but a malformed one is still refused.
	t.Run("allow_empty_accepts_empty_and_returns_content", func(t *testing.T) {
		if data, reason, ok := validateDepDirsFile(writeTempFile(t, "empty", nil), defaultScriptMaxOutput, true); !ok || reason != ReasonUnspecified || len(data) != 0 {
			t.Errorf("empty file: got (%q, %q, %v), want (empty, %q, true)", data, reason, ok, ReasonUnspecified)
		}
		content := []byte("internal/removed/\n")
		if data, reason, ok := validateDepDirsFile(writeTempFile(t, "list", content), defaultScriptMaxOutput, true); !ok || reason != ReasonUnspecified || !bytes.Equal(data, content) {
			t.Errorf("list: got (%q, %q, %v), want (%q, %q, true)", data, reason, ok, content, ReasonUnspecified)
		}
	})
	t.Run("allow_empty_still_refuses_malformed_lines", func(t *testing.T) {
		for name, content := range map[string]string{"no_slash": "internal/removed\n", "nul": "internal/removed/\x00\n"} {
			if _, reason, ok := validateDepDirsFile(writeTempFile(t, name, []byte(content)), defaultScriptMaxOutput, true); ok || reason != ReasonWasmDepDirsFailed {
				t.Errorf("%s: got (%q, %v), want (%q, false)", name, reason, ok, ReasonWasmDepDirsFailed)
			}
		}
	})

	// exactList is a valid dependency list of exactly defaultScriptMaxOutput
	// bytes, made only of "/"-terminated directory lines.
	exactList := func(t *testing.T) []byte {
		t.Helper()
		line := "internal/pkg/\n"
		repeat := defaultScriptMaxOutput / len(line)
		rem := defaultScriptMaxOutput % len(line)
		var buf bytes.Buffer
		for range repeat {
			buf.WriteString(line)
		}
		if rem > 0 {
			// Fill the exact remaining bytes with a valid "/"-terminated directory name.
			buf.WriteString(strings.Repeat("a", rem-1))
			buf.WriteByte('/')
		}
		if buf.Len() != defaultScriptMaxOutput {
			t.Fatalf("built %d bytes, want %d", buf.Len(), defaultScriptMaxOutput)
		}
		return buf.Bytes()
	}

	t.Run("valid_exact_64KiB", func(t *testing.T) {
		p := writeTempFile(t, "deps-exact", exactList(t))
		if _, reason, ok := validateDepDirsFile(p, defaultScriptMaxOutput, false); !ok || reason != ReasonUnspecified {
			t.Errorf("exact 64 KiB: got (%q, %v), want (%q, true)", reason, ok, ReasonUnspecified)
		}
	})

	// Build a defaultScriptMaxOutput + 1 byte file that is a valid list as a
	// whole and whose first defaultScriptMaxOutput bytes are a valid list too,
	// so only the size bound can reject it: a read cut at the bound would be
	// accepted by every line check.
	oversize := append(exactList(t), '\n')

	invalidCases := []struct {
		name    string
		content []byte
	}{
		{name: "empty_file", content: nil},
		{name: "blank_lines_only", content: []byte("\n\n\n")},
		{name: "missing_trailing_slash", content: []byte("internal/llm\n")},
		{name: "crlf_line", content: []byte("internal/llm/\r\n")},
		{name: "whitespace_only_line", content: []byte("internal/llm/\n   \n")},
		{name: "nul_byte", content: []byte("internal/llm/\x00\n")},
		{name: "exceeds_64KiB_by_1", content: oversize},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			p := writeTempFile(t, tc.name, tc.content)
			if _, reason, ok := validateDepDirsFile(p, defaultScriptMaxOutput, false); ok || reason != ReasonWasmDepDirsFailed {
				t.Errorf("got (%q, %v), want (%q, false)", reason, ok, ReasonWasmDepDirsFailed)
			}
		})
	}

	dir := t.TempDir()
	pathCases := []struct {
		name string
		path string
	}{
		{name: "empty_path", path: ""},
		{name: "directory_path", path: dir},
		{name: "missing_file", path: filepath.Join(dir, "does-not-exist")},
	}
	for _, tc := range pathCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, reason, ok := validateDepDirsFile(tc.path, defaultScriptMaxOutput, false); ok || reason != ReasonWasmDepDirsFailed {
				t.Errorf("got (%q, %v), want (%q, false)", reason, ok, ReasonWasmDepDirsFailed)
			}
		})
	}

	for _, tc := range []struct {
		name       string
		withWriter bool
	}{
		// A named pipe with no writer would hold an ordinary open forever.
		{name: "fifo_without_writer", withWriter: false},
		{name: "fifo_with_writer", withWriter: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fifo := filepath.Join(t.TempDir(), "deps-fifo")
			if err := syscall.Mkfifo(fifo, 0o600); err != nil {
				t.Fatalf("mkfifo: %v", err)
			}
			if tc.withWriter {
				// O_RDWR keeps a writer endpoint open on the FIFO without blocking or
				// failing with ENXIO when no reader has opened it yet.
				w, err := os.OpenFile(fifo, os.O_RDWR, 0)
				if err != nil {
					t.Fatalf("open fifo writer: %v", err)
				}
				defer func() { _ = w.Close() }()
			}

			// The refusal must arrive without waiting for a writer or for content.
			done := make(chan struct{})
			var reason Reason
			var ok bool
			go func() {
				defer close(done)
				_, reason, ok = validateDepDirsFile(fifo, defaultScriptMaxOutput, true)
			}()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatalf("validateDepDirsFile did not return on a named pipe")
			}
			if ok || reason != ReasonWasmDepDirsFailed {
				t.Errorf("got (%q, %v), want (%q, false)", reason, ok, ReasonWasmDepDirsFailed)
			}
		})
	}
}

// TestIsNonCodePath pins which parent-diff paths ciskip treats
// as non-code: only rule R6 of the package directory lists. The rule table
// itself is tested in internal/testsplit; here the lists are real files, so the
// test also shows that ciskip asks the lists and not a path pattern of its own.
func TestIsNonCodePath(t *testing.T) {
	depFile := writeTempFile(t, "wasm-dep-dirs", []byte("internal/llm/devfake/\n"))
	// internal/wasmonly/ stands for a package only the js/wasm build lists:
	// the lists carry it like any other package directory.
	pkgFile, delFile := writePkgDirLists(t, testPkgDirsHead+"internal/wasmonly/\n", "internal/removed/\n")
	diffCmdArgs := gitArgs("-c", "core.quotePath=false", "diff", "-z", "--no-renames", "--name-only", testSHA1, testSHA2, "--")

	cases := []struct {
		path string
		// nonCode is true for a path of rule R6: the script is asked about
		// extension changes and the commit may still be skipped.
		nonCode bool
	}{
		// R6: documentation, outside every package directory.
		{path: "README.md", nonCode: true},
		{path: "README.en.md", nonCode: true},
		{path: "docs/tasks/0119_ci_skip_doc_only_commit/03_implementation_plan.md", nonCode: true},
		{path: "docs/tasks/0119_ci_skip_doc_only_commit/_checks/check-ac16-ci-diff.sh", nonCode: true},
		{path: "docs/dev/adr/0054-ci-skip-doc-only-commit.md", nonCode: true},
		{path: "LICENSE", nonCode: true},
		{path: "internal/a.go\ndocs/x.md", nonCode: true}, // ends in .md, not under a package directory

		// Not R6: a .claude/ file runs both test jobs (R2), even a .md one.
		{path: ".claude/commands/runplan.md"},
		{path: ".claude/commands/_lib/review-records.sh"},
		// Not R6: a .md file under a package directory is part of the package (R4),
		// one under a deleted package directory is R3, and a js/wasm-only
		// package directory is a package directory like any other.
		{path: "internal/llm/devfake/articles/sample.md"},
		{path: "internal/removed/README.md"},
		{path: "internal/wasmonly/README.md"},
		// Not R6: extension files are R5, even a .md one.
		{path: "extension/README.md"},
		{path: "extension/src/popup.ts"},
		{path: "extension/scripts/has-extension-changes.sh"},
		// Not R6: R1 files, code, and anything else.
		{path: ".github/workflows/ci.yml"},
		{path: "Makefile"},
		{path: "go.mod"},
		{path: "go.sum"},
		{path: "internal/foo/a.go"},
		{path: "cmd/ciskip/main.go"},
		{path: "internal/ciskip/ciskip.go"},
		{path: "LICENSE.txt"},
		{path: "sub/LICENSE"},
		{path: "sub/docs/a.go"},
		{path: "docs"},
		{path: ".claude"},
		{path: "sub/.claude/a.sh"},
		{path: "extension/scripts/wasm-dep-dirs.sh"},
		{path: "foo.md.go"},
		{path: "foo.MD"},
		{path: "internal/foo.md\na.go"},
	}

	for _, tc := range cases {
		t.Run(fmt.Sprintf("%q", tc.path), func(t *testing.T) {
			gitFake := cmdrunnertestutil.New(t, cmdrunnertestutil.Step{Name: "git", Args: diffCmdArgs, Out: tc.path + "\x00"})
			var steps []cmdrunnertestutil.Step
			if tc.nonCode {
				steps = append(steps, cmdrunnertestutil.Step{Name: "bash", Args: []string{hasExtensionChangesScript, depFile}, Out: "false\n"})
			}
			// With no scripted step the fake fails the test when the script runs.
			scriptFake := cmdrunnertestutil.New(t, steps...)
			reason, ok := classifyParentDiff(t.Context(), gitFake, scriptFake, time.Second, testSHA1, testSHA2, depFile, "true", pkgFile, delFile, defaultScriptMaxOutput)
			if tc.nonCode {
				if !ok || reason != ReasonUnspecified {
					t.Errorf("got (%q, %v), want (%q, true)", reason, ok, ReasonUnspecified)
				}
				return
			}
			if ok || reason != ReasonCodeChanged {
				t.Errorf("got (%q, %v), want (%q, false)", reason, ok, ReasonCodeChanged)
			}
		})
	}
}

func TestClassifyParentDiff(t *testing.T) {
	depFile := writeTempFile(t, "wasm-dep-dirs", []byte("internal/llm/devfake/\n"))
	pkgFile, delFile := writePkgDirLists(t, testPkgDirsHead, "")
	diffCmdArgs := gitArgs("-c", "core.quotePath=false", "diff", "-z", "--no-renames", "--name-only", testSHA1, testSHA2, "--")

	t.Run("empty_commit_skips_script", func(t *testing.T) {
		gitFake := cmdrunnertestutil.New(t, cmdrunnertestutil.Step{
			Name: "git",
			Args: diffCmdArgs,
			Out:  "",
		})
		// Zero scripted steps: fails the test if has-extension-changes.sh is invoked.
		scriptFake := cmdrunnertestutil.New(t)
		reason, ok := classifyParentDiff(t.Context(), gitFake, scriptFake, time.Second, testSHA1, testSHA2, depFile, "true", pkgFile, delFile, defaultScriptMaxOutput)
		if !ok || reason != ReasonUnspecified {
			t.Errorf("got (%q, %v), want (%q, true)", reason, ok, ReasonUnspecified)
		}
	})

	t.Run("invalid_dep_dirs_stops_before_git", func(t *testing.T) {
		// Neither git nor script may be called when depDirsFile fails validation.
		gitFake := cmdrunnertestutil.New(t)
		scriptFake := cmdrunnertestutil.New(t)
		reason, ok := classifyParentDiff(t.Context(), gitFake, scriptFake, time.Second, testSHA1, testSHA2, depFile, "true", pkgFile, delFile, 4)
		if ok || reason != ReasonWasmDepDirsFailed {
			t.Errorf("got (%q, %v), want (%q, false)", reason, ok, ReasonWasmDepDirsFailed)
		}
	})

	t.Run("non_code_non_extension_passes", func(t *testing.T) {
		raw := "docs/tasks/0119_ci_skip_doc_only_commit/03_implementation_plan.md\x00README.md\x00LICENSE\x00"
		gitFake := cmdrunnertestutil.New(t, cmdrunnertestutil.Step{
			Name: "git",
			Args: diffCmdArgs,
			Out:  raw,
		})
		scriptFake := cmdrunnertestutil.New(t, cmdrunnertestutil.Step{
			Name: "bash",
			Args: []string{hasExtensionChangesScript, depFile},
			Out:  "false\n",
		})
		reason, ok := classifyParentDiff(t.Context(), gitFake, scriptFake, time.Second, testSHA1, testSHA2, depFile, "true", pkgFile, delFile, defaultScriptMaxOutput)
		if !ok || reason != ReasonUnspecified {
			t.Errorf("got (%q, %v), want (%q, true)", reason, ok, ReasonUnspecified)
		}
		if len(scriptFake.Stdin) != 1 || string(scriptFake.Stdin[0]) != raw {
			t.Errorf("script stdin = %q, want %q", scriptFake.Stdin, raw)
		}
	})

	t.Run("code_change_stops_before_script", func(t *testing.T) {
		gitFake := cmdrunnertestutil.New(t, cmdrunnertestutil.Step{
			Name: "git",
			Args: diffCmdArgs,
			Out:  "docs/a.md\x00internal/ciskip/git.go\x00",
		})
		scriptFake := cmdrunnertestutil.New(t)
		reason, ok := classifyParentDiff(t.Context(), gitFake, scriptFake, time.Second, testSHA1, testSHA2, depFile, "true", pkgFile, delFile, defaultScriptMaxOutput)
		if ok || reason != ReasonCodeChanged {
			t.Errorf("got (%q, %v), want (%q, false)", reason, ok, ReasonCodeChanged)
		}
	})

	scriptRejectCases := []struct {
		name string
		path string
		out  string
		err  error
		want Reason
	}{
		{name: "extension_changed", path: "README.md\x00", out: "true\n", want: ReasonExtensionChanged},
		{name: "script_exit_error", path: "docs/a.md\x00", err: &cmdrunner.ExitError{Code: 2}, want: ReasonExtensionCheckFailed},
		{name: "script_unexpected_stderr", path: "docs/a.md\x00", err: cmdrunner.ErrUnexpectedStderr, want: ReasonExtensionCheckFailed},
		{name: "script_output_too_large", path: "docs/a.md\x00", err: cmdrunner.ErrOutputTooLarge, want: ReasonExtensionCheckFailed},
		{name: "script_timeout", path: "docs/a.md\x00", err: context.DeadlineExceeded, want: ReasonExtensionCheckFailed},
		{name: "script_empty_stdout", path: "docs/a.md\x00", out: "", want: ReasonExtensionCheckFailed},
		{name: "script_missing_newline", path: "docs/a.md\x00", out: "false", want: ReasonExtensionCheckFailed},
		{name: "script_garbage_stdout", path: "docs/a.md\x00", out: "maybe\n", want: ReasonExtensionCheckFailed},
	}
	for _, tc := range scriptRejectCases {
		t.Run(tc.name, func(t *testing.T) {
			gitFake := cmdrunnertestutil.New(t, cmdrunnertestutil.Step{
				Name: "git",
				Args: diffCmdArgs,
				Out:  tc.path,
			})
			scriptFake := cmdrunnertestutil.New(t, cmdrunnertestutil.Step{
				Name: "bash",
				Args: []string{hasExtensionChangesScript, depFile},
				Out:  tc.out,
				Err:  tc.err,
			})
			reason, ok := classifyParentDiff(t.Context(), gitFake, scriptFake, time.Second, testSHA1, testSHA2, depFile, "true", pkgFile, delFile, defaultScriptMaxOutput)
			if ok || reason != tc.want {
				t.Errorf("got (%q, %v), want (%q, false)", reason, ok, tc.want)
			}
		})
	}

	diffFailCases := []struct {
		name string
		out  string
		err  error
	}{
		{name: "missing_trailing_nul", out: "docs/a.md"},
		{name: "empty_path_only_nul", out: "\x00"},
		{name: "consecutive_nuls", out: "docs/a.md\x00\x00docs/b.md\x00"},
		{name: "git_diff_error", err: errors.New("git failed")},
		{name: "git_diff_output_too_large", err: cmdrunner.ErrOutputTooLarge},
	}
	for _, tc := range diffFailCases {
		t.Run(tc.name, func(t *testing.T) {
			gitFake := cmdrunnertestutil.New(t, cmdrunnertestutil.Step{
				Name: "git",
				Args: diffCmdArgs,
				Out:  tc.out,
				Err:  tc.err,
			})
			scriptFake := cmdrunnertestutil.New(t)
			reason, ok := classifyParentDiff(t.Context(), gitFake, scriptFake, time.Second, testSHA1, testSHA2, depFile, "true", pkgFile, delFile, defaultScriptMaxOutput)
			if ok || reason != ReasonGitFailed {
				t.Errorf("got (%q, %v), want (%q, false)", reason, ok, ReasonGitFailed)
			}
		})
	}
}

func TestClassifyDiffWithRealGitAndScript(t *testing.T) {
	depFile := writeTempFile(t, "wasm-dep-dirs", []byte("internal/llm/devfake/\ninternal/writer/\n"))
	pkgFile, delFile := writePkgDirLists(t, testPkgDirsHead+"internal/wasmonly/\n", "internal/removed/\n")

	t.Run("synthetic_merge_and_origin_main", func(t *testing.T) {
		repo := newTestGitRepo(t)
		gitRunner, scriptRunner := repo.runners()

		mainCommit := repo.commit("main", map[string]string{
			"internal/foo/a.go": "package foo\n",
			"docs/a.md":         "v1\n",
		})
		parentCommit := repo.commit("code change", map[string]string{
			"internal/foo/a.go": "package foo\n// edited\n",
			"docs/a.md":         "v1\n",
		}, mainCommit)
		docCommit := repo.commit("doc only", map[string]string{
			"internal/foo/a.go": "package foo\n// edited\n",
			"docs/a.md":         "v2\n",
			"LICENSE":           "MIT\n",
		}, parentCommit)
		synthMerge := repo.commit("synthetic merge", map[string]string{
			"internal/foo/a.go": "package foo\n// edited\n",
			"docs/a.md":         "v2\n",
			"LICENSE":           "MIT\n",
		}, mainCommit, docCommit)

		repo.setHead(synthMerge)
		repo.setOriginMain(mainCommit)

		base, reason, ok := resolveSyntheticMergeBase(t.Context(), gitRunner, 5*time.Second, docCommit)
		if !ok || reason != ReasonUnspecified || base != mainCommit {
			t.Fatalf("resolveSyntheticMergeBase = (%q, %q, %v), want (%q, %q, true)", base, reason, ok, mainCommit, ReasonUnspecified)
		}
		if reason, ok := verifyOriginMain(t.Context(), gitRunner, 5*time.Second, base); !ok || reason != ReasonUnspecified {
			t.Fatalf("verifyOriginMain = (%q, %v), want (%q, true)", reason, ok, ReasonUnspecified)
		}
		parent, reason, ok := resolveSingleParent(t.Context(), gitRunner, 5*time.Second, docCommit)
		if !ok || reason != ReasonUnspecified || parent != parentCommit {
			t.Fatalf("resolveSingleParent = (%q, %q, %v), want (%q, %q, true)", parent, reason, ok, parentCommit, ReasonUnspecified)
		}
		if reason, ok := classifyParentDiff(t.Context(), gitRunner, scriptRunner, 5*time.Second, parent, docCommit, depFile, "true", pkgFile, delFile, defaultScriptMaxOutput); !ok || reason != ReasonUnspecified {
			t.Fatalf("classifyParentDiff(doc only) = (%q, %v), want (%q, true)", reason, ok, ReasonUnspecified)
		}

		// Advancing origin/main after synthetic merge creation must be caught.
		movedMain := repo.commit("main moved", map[string]string{"docs/other.md": "x\n"}, mainCommit)
		repo.setOriginMain(movedMain)
		if reason, ok := verifyOriginMain(t.Context(), gitRunner, 5*time.Second, base); ok || reason != ReasonMainMovedAtCheckout {
			t.Errorf("verifyOriginMain after move = (%q, %v), want (%q, false)", reason, ok, ReasonMainMovedAtCheckout)
		}
	})

	cases := []struct {
		name       string
		parentTree map[string]string
		headTree   map[string]string
		wantOK     bool
		wantReason Reason
	}{
		{
			name:       "empty_commit",
			parentTree: map[string]string{"internal/a.go": "package a\n"},
			headTree:   map[string]string{"internal/a.go": "package a\n"},
			wantOK:     true,
			wantReason: ReasonUnspecified,
		},
		{
			name:       "doc_only_with_non_ascii_path",
			parentTree: map[string]string{"docs/caf\xc3\xa9.md": "v1\n"},
			headTree:   map[string]string{"docs/caf\xc3\xa9.md": "v2\n"},
			wantOK:     true,
			wantReason: ReasonUnspecified,
		},
		{
			name:       "code_renamed_to_doc_detected_on_old_side",
			parentTree: map[string]string{"internal/foo/a.go": "package foo\n// enough text for rename detection\nfunc F() {}\n"},
			headTree:   map[string]string{"docs/a.md": "package foo\n// enough text for rename detection\nfunc F() {}\n"},
			wantOK:     false,
			wantReason: ReasonCodeChanged,
		},
		{
			name:       "readme_renamed_to_doc_detected_on_old_side",
			parentTree: map[string]string{"README.md": "# Title\nEnough identical content for git rename detection.\n"},
			headTree:   map[string]string{"docs/archived_readme.md": "# Title\nEnough identical content for git rename detection.\n"},
			wantOK:     false,
			wantReason: ReasonExtensionChanged,
		},
		{
			name:       "wasm_dep_md_renamed_to_doc_detected_on_old_side",
			parentTree: map[string]string{"internal/llm/devfake/articles/sample.md": "# Sample\nIdentical content for rename detection.\n"},
			headTree:   map[string]string{"docs/moved_sample.md": "# Sample\nIdentical content for rename detection.\n"},
			wantOK:     false,
			wantReason: ReasonCodeChanged,
		},
		{
			// A .claude/ file runs both test jobs (rule R2), even a .md one.
			name:       "claude_dir_md_changed",
			parentTree: map[string]string{".claude/commands/runplan.md": "v1\n"},
			headTree:   map[string]string{".claude/commands/runplan.md": "v2\n"},
			wantOK:     false,
			wantReason: ReasonCodeChanged,
		},
		{
			// A .md file under a package directory belongs to the package (R4).
			name:       "package_dir_md_changed",
			parentTree: map[string]string{"internal/writer/README.md": "v1\n"},
			headTree:   map[string]string{"internal/writer/README.md": "v2\n"},
			wantOK:     false,
			wantReason: ReasonCodeChanged,
		},
		{
			// A package directory that only the js/wasm build lists is still a
			// package directory in the lists (R4).
			name:       "wasm_only_package_dir_md_changed",
			parentTree: map[string]string{"internal/wasmonly/README.md": "v1\n"},
			headTree:   map[string]string{"internal/wasmonly/README.md": "v2\n"},
			wantOK:     false,
			wantReason: ReasonCodeChanged,
		},
		{
			// A deleted package directory (R3): a later commit that only touches
			// what is left in it must not be skipped.
			name:       "deleted_package_dir_md_changed",
			parentTree: map[string]string{"internal/removed/NOTES.md": "v1\n"},
			headTree:   map[string]string{"internal/removed/NOTES.md": "v2\n"},
			wantOK:     false,
			wantReason: ReasonCodeChanged,
		},
		{
			name:       "readme_en_changed",
			parentTree: map[string]string{"README.en.md": "v1\n"},
			headTree:   map[string]string{"README.en.md": "v2\n"},
			wantOK:     false,
			wantReason: ReasonExtensionChanged,
		},
		{
			name:       "development_guide_changed",
			parentTree: map[string]string{"docs/dev/guides/development.md": "v1\n"},
			headTree:   map[string]string{"docs/dev/guides/development.md": "v2\n"},
			wantOK:     false,
			wantReason: ReasonExtensionChanged,
		},
		{
			name:       "extension_non_ascii_md_path",
			parentTree: map[string]string{"extension/caf\xc3\xa9.md": "v1\n"},
			headTree:   map[string]string{"extension/caf\xc3\xa9.md": "v2\n"},
			wantOK:     false,
			wantReason: ReasonCodeChanged,
		},
		{
			name:       "extension_tab_path_md",
			parentTree: map[string]string{"extension/a\tb.md": "v1\n"},
			headTree:   map[string]string{"extension/a\tb.md": "v2\n"},
			wantOK:     false,
			wantReason: ReasonCodeChanged,
		},
		{
			name:       "extension_newline_path_md",
			parentTree: map[string]string{"extension/a\nb.md": "v1\n"},
			headTree:   map[string]string{"extension/a\nb.md": "v2\n"},
			wantOK:     false,
			wantReason: ReasonCodeChanged,
		},
		{
			name:       "code_non_ascii_path",
			parentTree: map[string]string{"internal/caf\xc3\xa9.go": "package x\n"},
			headTree:   map[string]string{"internal/caf\xc3\xa9.go": "package x\n// changed\n"},
			wantOK:     false,
			wantReason: ReasonCodeChanged,
		},
		{
			name:       "code_tab_path",
			parentTree: map[string]string{"internal/a\tb.go": "package x\n"},
			headTree:   map[string]string{"internal/a\tb.go": "package x\n// changed\n"},
			wantOK:     false,
			wantReason: ReasonCodeChanged,
		},
		{
			// Whole path is code, but splitting on "\n" would yield two non-code,
			// non-extension fragments ("internal/x.md" and "LICENSE") and wrongly skip.
			name:       "code_newline_path",
			parentTree: map[string]string{"internal/x.md\nLICENSE": "package x\n"},
			headTree:   map[string]string{"internal/x.md\nLICENSE": "package x\n// changed\n"},
			wantOK:     false,
			wantReason: ReasonCodeChanged,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newTestGitRepo(t)
			gitRunner, scriptRunner := repo.runners()

			parent := repo.commit("parent", tc.parentTree)
			head := repo.commit("head", tc.headTree, parent)

			reason, ok := classifyParentDiff(t.Context(), gitRunner, scriptRunner, 5*time.Second, parent, head, depFile, "true", pkgFile, delFile, defaultScriptMaxOutput)
			if ok != tc.wantOK || reason != tc.wantReason {
				t.Errorf("classifyParentDiff = (%q, %v), want (%q, %v)", reason, ok, tc.wantReason, tc.wantOK)
			}
		})
	}
}

// recordingInputRunner wraps a real cmdrunner.InputRunner to record the raw error
// returned by RunInput so deadlock tests can distinguish exit 2 from a timeout.
type recordingInputRunner struct {
	inner  cmdrunner.InputRunner
	calls  int
	rawErr error
}

func (r *recordingInputRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return r.RunInput(ctx, nil, name, args...)
}

func (r *recordingInputRunner) RunInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	r.calls++
	out, err := r.inner.RunInput(ctx, stdin, name, args...)
	r.rawErr = err
	return out, err
}

// TestCheckExtensionChangesEarlyExitNoDeadlock verifies that passing more than 64 KiB
// on stdin to the real has-extension-changes.sh when it exits early (exit 2 on an invalid
// dependency directory line without reading stdin) returns promptly with *cmdrunner.ExitError
// (code 2) rather than timing out on a full stdin pipe. The ProcessGroup=false runner setting
// itself is pinned by TestRunnerOptions.
func TestCheckExtensionChangesEarlyExitNoDeadlock(t *testing.T) {
	rec := &recordingInputRunner{inner: newRealScriptRunner(t)}

	// Invalid line (no trailing "/") forces has-extension-changes.sh to exit 2
	// before entering the stdin read loop.
	badDepFile := writeTempFile(t, "bad-deps", []byte("internal/llm\n"))

	// Build > 256 KiB of NUL-delimited input (well above the 64 KiB pipe buffer).
	largeStdin := bytes.Repeat([]byte("docs/entry.md\x00"), 20000)
	if len(largeStdin) <= 64<<10 {
		t.Fatalf("largeStdin len = %d, want > 65536", len(largeStdin))
	}

	reason, ok := checkExtensionChanges(t.Context(), rec, 5*time.Second, badDepFile, largeStdin)
	if ok || reason != ReasonExtensionCheckFailed {
		t.Errorf("got (%q, %v), want (%q, false)", reason, ok, ReasonExtensionCheckFailed)
	}
	if rec.calls != 1 {
		t.Fatalf("runner calls = %d, want 1", rec.calls)
	}
	if errors.Is(rec.rawErr, context.DeadlineExceeded) {
		t.Fatalf("script timed out (possible stdin deadlock): %v", rec.rawErr)
	}
	exitErr, isExit := errors.AsType[*cmdrunner.ExitError](rec.rawErr)
	if !isExit || exitErr.Code != 2 {
		t.Fatalf("raw error = %v, want *cmdrunner.ExitError with exit code 2", rec.rawErr)
	}
}
