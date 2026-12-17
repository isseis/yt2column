//go:build test

package mergepr

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	buildSubject = "feat: subject (#42)\n"
	buildSummary = "Summary line.\n"
	buildTail    = "Co-Authored-By: Someone <someone@example.com>\n"
	// buildBody is what the three parts above make with testCorrection as the
	// block, which is correctedBody.
	buildBody = correctedBody
)

// buildFixture is a prepared work directory with the parts of one build-body
// call.
type buildFixture struct {
	dir, statePath string
	in             BuildInputs
}

// newBuildFixture writes a work directory, as Prepare makes one, with a
// subject, a summary, and a tail that build into buildBody.
func newBuildFixture(t *testing.T) buildFixture {
	t.Helper()
	dir, statePath, _, _ := mergeFiles(t)
	return buildFixture{dir: dir, statePath: statePath, in: BuildInputs{
		SubjectPath: writeTempFile(t, dir, "subject.txt", buildSubject),
		SummaryPath: writeTempFile(t, dir, "summary.txt", buildSummary),
		TailPath:    writeTempFile(t, dir, "tail.txt", buildTail),
	}}
}

func (f buildFixture) bodyPath() string    { return filepath.Join(f.dir, messageBodyFileName) }
func (f buildFixture) altBodyPath() string { return filepath.Join(f.dir, messageAltBodyFileName) }

// withAlt adds an alternative summary with content.
func (f buildFixture) withAlt(t *testing.T, content string) buildFixture {
	t.Helper()
	f.in.AltSummaryPath = writeTempFile(t, f.dir, "summary-alt.txt", content)
	return f
}

// newBuildTool returns a Tool with no scripted command, so any command the
// call runs fails the test, whose correction reading holds testCorrection.
func newBuildTool(t *testing.T) (*Tool, *fakeRunner, *fakeCorrectionSource) {
	t.Helper()
	tool, runner := newTool(t)
	source := sourceOf(t, tool)
	source.lines = []correctionLine{{Commit: testCommitA, Line: 3, Text: []byte(testCorrection)}}
	return tool, runner, source
}

// requireNoBodyFiles fails when either body file exists.
func requireNoBodyFiles(t *testing.T, f buildFixture) {
	t.Helper()
	for _, path := range []string{f.bodyPath(), f.altBodyPath()} {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s exists: %v", filepath.Base(path), err)
		}
	}
}

// writePrevious puts the previous call's two body files in the work directory.
func writePrevious(t *testing.T, f buildFixture) {
	t.Helper()
	writeTempFile(t, f.dir, messageBodyFileName, "previous body\n")
	writeTempFile(t, f.dir, messageAltBodyFileName, "previous alt body\n")
}

func TestBuildBody(t *testing.T) {
	t.Parallel()
	t.Run("one version", func(t *testing.T) {
		t.Parallel()
		f := newBuildFixture(t)
		tool, runner, source := newBuildTool(t)
		built, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		if err != nil {
			t.Fatalf("BuildBody error = %v", err)
		}
		runner.done()
		if built.Path != f.bodyPath() || built.AltPath != "" || built.Lines != 1 {
			t.Errorf("built = %+v, want path %s, no alt path, 1 line", built, f.bodyPath())
		}
		if got := readFile(t, built.Path); got != buildBody {
			t.Errorf("body = %q, want %q", got, buildBody)
		}
		if _, err := os.Lstat(f.altBodyPath()); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("message-body-alt.txt exists without an alternative summary: %v", err)
		}
		if source.gotBase != "main" || source.gotHead != testHeadOID {
			t.Errorf("range read on base %q, head %q, want main, %s from the state file", source.gotBase, source.gotHead, testHeadOID)
		}
		info, err := os.Stat(built.Path)
		if err != nil {
			t.Fatalf("stat body file: %v", err)
		}
		if info.Mode().Perm() != fileMode {
			t.Errorf("body file mode = %v, want %v", info.Mode().Perm(), os.FileMode(fileMode))
		}
	})

	t.Run("drops are applied", func(t *testing.T) {
		t.Parallel()
		f := newBuildFixture(t)
		tool, runner, source := newBuildTool(t)
		source.lines = []correctionLine{
			{Commit: testCommitA, Line: 3, Text: []byte(testCorrection)},
			{Commit: testCommitA, Line: 4, Text: []byte("Editorial correction: <tag>")},
			{Commit: testCommitB, Line: 2, Text: []byte(testOtherCorrection)},
		}
		drops := Drops{Accepted: []Drop{{Index: 2, Case: DropReverted}}, Rejected: []RejectedDrop{{Commit: testCommitA, Line: 4}}}
		built, err := tool.BuildBody(t.Context(), f.statePath, f.in, drops)
		if err != nil {
			t.Fatalf("BuildBody error = %v", err)
		}
		runner.done()
		want := buildSummary + "\n" + testCorrection + "\n" +
			"Dropped editorial corrections: 0 disputed by a reviewer, 1 reverted on the branch, 1 with rejected characters\n\n" + buildTail
		if got := readFile(t, built.Path); got != want {
			t.Errorf("body = %q, want %q", got, want)
		}
		if built.Lines != 2 {
			t.Errorf("lines = %d, want 2", built.Lines)
		}
	})

	t.Run("a dropped line leaves its record only", func(t *testing.T) {
		t.Parallel()
		f := newBuildFixture(t)
		writeTempFile(t, f.dir, "tail.txt", "")
		tool, runner, _ := newBuildTool(t)
		built, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{Accepted: []Drop{{Index: 1, Case: DropDisputed}}})
		if err != nil {
			t.Fatalf("BuildBody error = %v", err)
		}
		runner.done()
		want := buildSummary + "\nDropped editorial corrections: 1 disputed by a reviewer, 0 reverted on the branch, 0 with rejected characters\n"
		if got := readFile(t, built.Path); got != want || built.Lines != 1 {
			t.Errorf("body = %q, lines = %d; want %q, 1", got, built.Lines, want)
		}
	})

	drops := []struct {
		name  string
		drops Drops
	}{
		{"a rejected line no drop declares", Drops{}},
		{"a drop that names no line", Drops{Accepted: []Drop{{Index: 9, Case: DropDisputed}}}},
	}
	for _, tt := range drops {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newBuildFixture(t)
			tool, runner, source := newBuildTool(t)
			source.lines = append(source.lines, correctionLine{Commit: testCommitA, Line: 4, Text: []byte("Editorial correction: <tag>")})
			if tt.name == "a drop that names no line" {
				source.lines = source.lines[:1]
			}
			_, err := tool.BuildBody(t.Context(), f.statePath, f.in, tt.drops)
			runner.done()
			if !errors.Is(err, errCorrectionMismatch) {
				t.Fatalf("error = %v, want errCorrectionMismatch", err)
			}
			// The drops' own mismatch is a *CorrectionMismatchError, never a
			// *BodyMismatchError, so a caller can tell it from a version that
			// failed.
			if _, ok := errors.AsType[*CorrectionMismatchError](err); !ok {
				t.Errorf("error %T is not found as a *CorrectionMismatchError", err)
			}
			if _, ok := errors.AsType[*BodyMismatchError](err); ok {
				t.Errorf("error %T is found as a *BodyMismatchError", err)
			}
			requireNoBodyFiles(t, f)
		})
	}

	// A reserved-prefix line outside the block never passes, wherever it is.
	reserved := "Editorial correction: docs/dev/adr/0002-y.md: extra; no decision changed"
	for _, tt := range []struct {
		name    string
		prepare func(t *testing.T, f buildFixture)
	}{
		{"in the summary", func(t *testing.T, f buildFixture) { writeTempFile(t, f.dir, "summary.txt", buildSummary+reserved+"\n") }},
		{"in the tail", func(t *testing.T, f buildFixture) { writeTempFile(t, f.dir, "tail.txt", buildTail+reserved+"\n") }},
		// The subject is shared by every version, so only a stop of the
		// subject's wiring can fail this row: the parts are right.
		{"in the subject", func(t *testing.T, f buildFixture) { writeTempFile(t, f.dir, "subject.txt", testCorrection+"\n") }},
	} {
		t.Run("a reserved-prefix line "+tt.name, func(t *testing.T) {
			t.Parallel()
			f := newBuildFixture(t)
			tt.prepare(t, f)
			tool, runner, _ := newBuildTool(t)
			_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
			runner.done()
			mismatch, ok := errors.AsType[*BodyMismatchError](err)
			if !ok || len(mismatch.Versions) != 1 || mismatch.Versions[0].Version != VersionBody || len(mismatch.Versions[0].Mismatch.Extra) == 0 {
				t.Fatalf("error = %v, want a *BodyMismatchError of the body version with an extra line", err)
			}
			if !errors.Is(err, errCorrectionMismatch) {
				t.Errorf("error does not wrap errCorrectionMismatch: %v", err)
			}
			requireNoBodyFiles(t, f)
		})
	}

	t.Run("the error holds no line the reserved prefix does not start", func(t *testing.T) {
		t.Parallel()
		f := newBuildFixture(t)
		writeTempFile(t, f.dir, "subject.txt", "secret subject\n")
		writeTempFile(t, f.dir, "summary.txt", "secret summary\nEditorial correction: shown line\n")
		writeTempFile(t, f.dir, "tail.txt", "secret tail\n")
		tool, runner, _ := newBuildTool(t)
		_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		runner.done()
		mismatch, ok := errors.AsType[*BodyMismatchError](err)
		if !ok {
			t.Fatalf("error = %v, want a *BodyMismatchError", err)
		}
		text := err.Error()
		for _, v := range mismatch.Versions {
			text += strings.Join(v.Mismatch.Missing, "\n") + strings.Join(v.Mismatch.Extra, "\n")
		}
		if strings.Contains(text, "secret") {
			t.Errorf("the error carries a line that does not start with the reserved prefix: %q", text)
		}
		if !strings.Contains(text, "shown line") {
			t.Errorf("the error does not show the reserved-prefix line: %q", text)
		}
	})

	t.Run("a part in a wrong form is reported by name and reason only", func(t *testing.T) {
		t.Parallel()
		f := newBuildFixture(t)
		writeTempFile(t, f.dir, "summary.txt", "secret summary\r\n")
		tool, runner, _ := newBuildTool(t)
		_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		runner.done()
		partErr, ok := errors.AsType[*BodyPartError](err)
		if !ok || len(partErr.Parts) != 1 || partErr.Parts[0].Part != PartSummary || !slices.Equal(partErr.Parts[0].Reasons, []BodyPartReason{ReasonCR}) {
			t.Fatalf("error = %v, want the summary's CR reason", err)
		}
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("the error carries the part's content: %q", err)
		}
		requireNoBodyFiles(t, f)
	})
}

func TestBuildBodyVersions(t *testing.T) {
	t.Parallel()
	t.Run("both versions pass", func(t *testing.T) {
		t.Parallel()
		f := newBuildFixture(t).withAlt(t, "Alternative summary.\n")
		tool, runner, source := newBuildTool(t)
		built, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		if err != nil {
			t.Fatalf("BuildBody error = %v", err)
		}
		runner.done()
		if built.Path != f.bodyPath() || built.AltPath != f.altBodyPath() {
			t.Errorf("paths = %q and %q, want %q and %q", built.Path, built.AltPath, f.bodyPath(), f.altBodyPath())
		}
		wantAlt := "Alternative summary.\n\n" + testCorrection + "\n\n" + buildTail
		if got := readFile(t, built.Path); got != buildBody {
			t.Errorf("body = %q, want %q", got, buildBody)
		}
		if got := readFile(t, built.AltPath); got != wantAlt {
			t.Errorf("alt body = %q, want %q", got, wantAlt)
		}
		if n := countCalls(source, "rangeLines"); n != 1 {
			t.Errorf("the range was read %d times, want once for two versions", n)
		}
	})

	reserved := "Editorial correction: docs/dev/adr/0002-y.md: extra; no decision changed\n"
	t.Run("only the alternative version fails", func(t *testing.T) {
		t.Parallel()
		f := newBuildFixture(t).withAlt(t, "Alternative summary.\n"+reserved)
		tool, runner, _ := newBuildTool(t)
		_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		runner.done()
		mismatch, ok := errors.AsType[*BodyMismatchError](err)
		if !ok || len(mismatch.Versions) != 1 || mismatch.Versions[0].Version != VersionAltBody {
			t.Fatalf("error = %v, want a *BodyMismatchError of the alt-body version only", err)
		}
		// The version that passed is not written either.
		requireNoBodyFiles(t, f)
	})

	t.Run("both versions fail for different reasons", func(t *testing.T) {
		t.Parallel()
		// With no correction line the block is empty, so a reserved-prefix
		// line in a summary is extra and nothing else when it is a paragraph of
		// its own;
		// the alternative summary has two, apart from each other, so it is
		// also not one paragraph.
		other := "Editorial correction: docs/dev/adr/0003-z.md: another; no decision changed\n"
		f := newBuildFixture(t).withAlt(t, reserved+"\nAlternative summary.\n\n"+other)
		writeTempFile(t, f.dir, "summary.txt", buildSummary+"\n"+reserved)
		tool, runner, source := newBuildTool(t)
		source.lines = nil
		_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		runner.done()
		mismatch, ok := errors.AsType[*BodyMismatchError](err)
		if !ok || len(mismatch.Versions) != 2 {
			t.Fatalf("error = %v, want a *BodyMismatchError of two versions", err)
		}
		first, second := mismatch.Versions[0], mismatch.Versions[1]
		if first.Version != VersionBody || second.Version != VersionAltBody {
			t.Errorf("versions = %v, %v; want body, alt-body in that order", first.Version, second.Version)
		}
		if first.Mismatch.NotParagraph || len(first.Mismatch.Extra) != 1 {
			t.Errorf("body: not-paragraph = %v, extra = %d; want false, 1", first.Mismatch.NotParagraph, len(first.Mismatch.Extra))
		}
		if !second.Mismatch.NotParagraph || len(second.Mismatch.Extra) != 2 {
			t.Errorf("alt-body: not-paragraph = %v, extra = %d; want true, 2", second.Mismatch.NotParagraph, len(second.Mismatch.Extra))
		}
		requireNoBodyFiles(t, f)
	})

	t.Run("git unreadable stops without checking the other version", func(t *testing.T) {
		t.Parallel()
		f := newBuildFixture(t).withAlt(t, "Alternative summary.\n")
		tool, runner, source := newBuildTool(t)
		source.trailFailAt = 1
		_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		runner.done()
		if !errors.Is(err, errCorrectionUnreadable) {
			t.Fatalf("error = %v, want errCorrectionUnreadable", err)
		}
		if _, ok := errors.AsType[*BodyMismatchError](err); ok {
			t.Errorf("error %T carries a version, want none", err)
		}
		if source.trailCalls != 1 {
			t.Errorf("trailers read %d times, want 1: the other version must not be checked", source.trailCalls)
		}
		requireNoBodyFiles(t, f)
	})
}

// countCalls counts the readings of method the fake recorded.
func countCalls(source *fakeCorrectionSource, method string) int {
	n := 0
	for _, c := range source.calls {
		if c.method == method {
			n++
		}
	}
	return n
}

func TestBuildBodyStopOrder(t *testing.T) {
	t.Parallel()
	t.Run("a subject in a wrong form hides the parts' form", func(t *testing.T) {
		t.Parallel()
		f := newBuildFixture(t)
		writeTempFile(t, f.dir, "subject.txt", "\n")
		writeTempFile(t, f.dir, "summary.txt", "carriage return\r\n")
		tool, runner, source := newBuildTool(t)
		_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		runner.done()
		if !errors.Is(err, errInvalidSubject) {
			t.Fatalf("error = %v, want errInvalidSubject", err)
		}
		if _, ok := errors.AsType[*BodyPartError](err); ok {
			t.Errorf("error %T names a part, want only the subject", err)
		}
		if len(source.calls) != 0 {
			t.Errorf("git was read %d times before the form was checked", len(source.calls))
		}
	})

	t.Run("a path error comes before the subject's form", func(t *testing.T) {
		t.Parallel()
		f := newBuildFixture(t)
		// The subject is the body file, and its content would be an empty
		// subject: only the path check can have stopped it first.
		f.in.SubjectPath = writeTempFile(t, f.dir, messageBodyFileName, "\n")
		tool, runner, _ := newBuildTool(t)
		_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		runner.done()
		partErr, ok := errors.AsType[*BodyPartError](err)
		if !ok || len(partErr.Parts) != 1 || partErr.Parts[0].Part != PartSubject || !slices.Equal(partErr.Parts[0].Reasons, []BodyPartReason{ReasonOutputPath}) {
			t.Fatalf("error = %v, want the subject's output-path reason", err)
		}
		if errors.Is(err, errInvalidSubject) {
			t.Errorf("the subject's form was judged before its path: %v", err)
		}
	})
}

// forgedWorkDirs builds the three work directories the work directory check
// refuses, each with a previous body file in the directory the state file
// lives in and the call's parts elsewhere.
func forgedWorkDirs(t *testing.T) map[string]func(t *testing.T) (dir, statePath string) {
	t.Helper()
	return map[string]func(t *testing.T) (string, string){
		"forged parent": func(t *testing.T) (string, string) {
			repo := filepath.Join(t.TempDir(), "repo")
			if err := os.Mkdir(repo, 0o700); err != nil {
				t.Fatal(err)
			}
			return repo, writeStateFileRecording(t, repo, repo)
		},
		"no marker": func(t *testing.T) (string, string) {
			dir, err := os.MkdirTemp(t.TempDir(), workDirPrefix)
			if err != nil {
				t.Fatal(err)
			}
			statePath := writeStateFileRecording(t, dir, dir)
			if err := os.Remove(filepath.Join(dir, markerFileName)); err != nil {
				t.Fatal(err)
			}
			return dir, statePath
		},
		"unrelated directory": func(t *testing.T) (string, string) {
			dir, err := os.MkdirTemp(t.TempDir(), workDirPrefix)
			if err != nil {
				t.Fatal(err)
			}
			return dir, writeStateFileRecording(t, dir, filepath.Join(t.TempDir(), workDirPrefix+"original"))
		},
	}
}

func TestBuildBodyKeepsForgedWorkDirectory(t *testing.T) {
	t.Parallel()
	for name, setup := range forgedWorkDirs(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, statePath := setup(t)
			previous := writeTempFile(t, dir, messageBodyFileName, "previous body\n")
			parts := t.TempDir()
			in := BuildInputs{
				SubjectPath: writeTempFile(t, parts, "subject.txt", buildSubject),
				SummaryPath: writeTempFile(t, parts, "summary.txt", buildSummary),
				TailPath:    writeTempFile(t, parts, "tail.txt", buildTail),
			}
			tool, runner, source := newBuildTool(t)
			if _, err := tool.BuildBody(t.Context(), statePath, in, Drops{}); !errors.Is(err, errWorkDirMismatch) {
				t.Fatalf("error = %v, want errWorkDirMismatch", err)
			}
			runner.done()
			if got := readFile(t, previous); got != "previous body\n" {
				t.Errorf("the previous body file was changed or removed: %q", got)
			}
			if _, err := os.Lstat(filepath.Join(dir, messageAltBodyFileName)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("message-body-alt.txt written into %s: %v", dir, err)
			}
			if len(source.calls) != 0 {
				t.Errorf("git was read %d times for a forged work directory", len(source.calls))
			}
		})
	}
}

func TestBuildBodyRemovesPreviousBodies(t *testing.T) {
	// Serial: the removal case replaces the package's removeFile.
	requireSerial(t)
	reserved := "Editorial correction: docs/dev/adr/0002-y.md: extra; no decision changed\n"
	tests := []struct {
		name  string
		setup func(t *testing.T, f *buildFixture, source *fakeCorrectionSource) Drops
		want  func(t *testing.T, err error)
	}{
		{"the state file is unreadable", func(_ *testing.T, f *buildFixture, _ *fakeCorrectionSource) Drops {
			f.statePath = filepath.Join(f.dir, "missing-state.json")
			// A part that cannot be read would be another error if it were read.
			f.in.SummaryPath = filepath.Join(f.dir, "missing-summary.txt")
			return Drops{}
		}, func(t *testing.T, err error) {
			// The state file is read before any part, so its path is the
			// one the error names even though the summary is missing too.
			pathErr, ok := errors.AsType[*fs.PathError](err)
			if !errors.Is(err, fs.ErrNotExist) || !ok || filepath.Base(pathErr.Path) != "missing-state.json" {
				t.Errorf("error = %v, want the state file's not-exist error", err)
			}
		}},
		{"a path is a body file", func(_ *testing.T, f *buildFixture, _ *fakeCorrectionSource) Drops {
			f.in.TailPath = f.bodyPath()
			return Drops{}
		}, wantTypeBodyPart},
		{"the subject is in a wrong form", func(t *testing.T, f *buildFixture, _ *fakeCorrectionSource) Drops {
			writeTempFile(t, f.dir, "subject.txt", "")
			return Drops{}
		}, wantErrIs(errInvalidSubject)},
		{"the tail cannot be read", func(_ *testing.T, f *buildFixture, _ *fakeCorrectionSource) Drops {
			f.in.TailPath = filepath.Join(f.dir, "missing-tail.txt")
			return Drops{}
		}, wantErrIs(fs.ErrNotExist)},
		{"the summary cannot be read", func(_ *testing.T, f *buildFixture, _ *fakeCorrectionSource) Drops {
			f.in.SummaryPath = filepath.Join(f.dir, "missing-summary.txt")
			return Drops{}
		}, wantErrIs(fs.ErrNotExist)},
		{"the alternative summary cannot be read", func(_ *testing.T, f *buildFixture, _ *fakeCorrectionSource) Drops {
			f.in.AltSummaryPath = filepath.Join(f.dir, "missing-alt.txt")
			return Drops{}
		}, wantErrIs(fs.ErrNotExist)},
		{"the alternative summary is in a wrong form", func(t *testing.T, f *buildFixture, _ *fakeCorrectionSource) Drops {
			f.in.AltSummaryPath = writeTempFile(t, f.dir, "summary-alt.txt", "no final line feed")
			return Drops{}
		}, wantTypeBodyPart},
		{"a part is in a wrong form", func(t *testing.T, f *buildFixture, _ *fakeCorrectionSource) Drops {
			writeTempFile(t, f.dir, "tail.txt", "no final line feed")
			return Drops{}
		}, wantTypeBodyPart},
		{"the correction lines cannot be read", func(_ *testing.T, _ *buildFixture, source *fakeCorrectionSource) Drops {
			source.err = errCorrectionUnreadable
			return Drops{}
		}, wantErrIs(errCorrectionUnreadable)},
		{"a rejected line has no drop", func(_ *testing.T, _ *buildFixture, source *fakeCorrectionSource) Drops {
			source.lines = append(source.lines, correctionLine{Commit: testCommitA, Line: 4, Text: []byte("Editorial correction: <tag>")})
			return Drops{}
		}, wantErrIs(errCorrectionMismatch)},
		{"a version does not match", func(t *testing.T, f *buildFixture, _ *fakeCorrectionSource) Drops {
			writeTempFile(t, f.dir, "summary.txt", buildSummary+reserved)
			return Drops{}
		}, wantErrIs(errCorrectionMismatch)},
		{"the trailers cannot be read", func(_ *testing.T, _ *buildFixture, source *fakeCorrectionSource) Drops {
			source.trailFailAt = 1
			return Drops{}
		}, wantErrIs(errCorrectionUnreadable)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newBuildFixture(t)
			writePrevious(t, f)
			tool, runner, source := newBuildTool(t)
			drops := tt.setup(t, &f, source)
			_, err := tool.BuildBody(t.Context(), f.statePath, f.in, drops)
			runner.done()
			tt.want(t, err)
			if tt.name == "the state file is unreadable" {
				// Nothing was read, written, or removed.
				if got := readFile(t, f.bodyPath()); got != "previous body\n" {
					t.Errorf("the previous body file = %q, want it kept", got)
				}
				if len(source.calls) != 0 {
					t.Errorf("git was read %d times, want none", len(source.calls))
				}
				return
			}
			requireNoBodyFiles(t, f)
		})
	}

	t.Run("the removal of the previous body fails", func(t *testing.T) {
		f := newBuildFixture(t)
		writePrevious(t, f)
		failed := errors.New("injected removal failure")
		orig := removeFile
		removeFile = func(path string) error {
			if filepath.Base(path) == messageBodyFileName {
				return failed
			}
			return orig(path)
		}
		t.Cleanup(func() { removeFile = orig })
		tool, runner, source := newBuildTool(t)
		_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		runner.done()
		if !errors.Is(err, failed) {
			t.Fatalf("error = %v, want the removal failure", err)
		}
		// The path is the observable contract here: the caller reports it.
		if !strings.Contains(err.Error(), f.bodyPath()) {
			t.Errorf("error %q does not name %s", err, f.bodyPath())
		}
		if got := readFile(t, f.bodyPath()); got != "previous body\n" {
			t.Errorf("the body file that could not be removed = %q", got)
		}
		if _, err := os.Lstat(f.altBodyPath()); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the other previous body file was left: %v", err)
		}
		if len(source.calls) != 0 {
			t.Errorf("git was read %d times after the removal failed", len(source.calls))
		}
	})
}

// wantErrIs returns a check that the call's error wraps target.
func wantErrIs(target error) func(t *testing.T, err error) {
	return func(t *testing.T, err error) {
		t.Helper()
		if !errors.Is(err, target) {
			t.Errorf("error = %v, want %v", err, target)
		}
	}
}

// wantTypeBodyPart is a check that the call's error is a *BodyPartError.
func wantTypeBodyPart(t *testing.T, err error) {
	t.Helper()
	if _, ok := errors.AsType[*BodyPartError](err); !ok {
		t.Errorf("error = %v, want a *BodyPartError", err)
	}
}

func TestBuildBodyRefusesOutputPathParts(t *testing.T) {
	t.Parallel()
	type link func(t *testing.T, f buildFixture, target string) string
	same := func(_ *testing.T, _ buildFixture, target string) string { return target }
	symlink := func(t *testing.T, f buildFixture, target string) string {
		path := filepath.Join(f.dir, "sym-"+filepath.Base(target))
		if err := os.Symlink(target, path); err != nil {
			t.Skipf("symbolic links are not available: %v", err)
		}
		return path
	}
	hardlink := func(t *testing.T, f buildFixture, target string) string {
		path := filepath.Join(f.dir, "hard-"+filepath.Base(target))
		if err := os.Link(target, path); err != nil {
			t.Skipf("hard links are not available: %v", err)
		}
		return path
	}
	links := map[string]link{"same path": same, "symbolic link": symlink, "hard link": hardlink}
	parts := []struct {
		part   BodyPart
		set    func(f *buildFixture, path string)
		target func(f buildFixture) string
	}{
		{PartSubject, func(f *buildFixture, p string) { f.in.SubjectPath = p }, buildFixture.bodyPath},
		{PartSummary, func(f *buildFixture, p string) { f.in.SummaryPath = p }, buildFixture.bodyPath},
		{PartTail, func(f *buildFixture, p string) { f.in.TailPath = p }, buildFixture.bodyPath},
		{PartAltSummary, func(f *buildFixture, p string) { f.in.AltSummaryPath = p }, buildFixture.altBodyPath},
		// The alternative body file is refused even when no alternative
		// version is built.
		{PartTail, func(f *buildFixture, p string) { f.in.TailPath = p }, buildFixture.altBodyPath},
	}
	for linkName, makeLink := range links {
		for _, p := range parts {
			t.Run(linkName+" "+p.part.String()+" "+filepath.Base(p.target(buildFixture{dir: "d"})), func(t *testing.T) {
				t.Parallel()
				f := newBuildFixture(t)
				writePrevious(t, f)
				target := p.target(f)
				p.set(&f, makeLink(t, f, target))
				tool, runner, source := newBuildTool(t)
				_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
				runner.done()
				partErr, ok := errors.AsType[*BodyPartError](err)
				if !ok || len(partErr.Parts) != 1 || partErr.Parts[0].Part != p.part || !slices.Equal(partErr.Parts[0].Reasons, []BodyPartReason{ReasonOutputPath}) {
					t.Fatalf("error = %v, want %s with output-path", err, p.part)
				}
				if len(source.calls) != 0 {
					t.Errorf("a body was built from the previous call's file: git was read %d times", len(source.calls))
				}
				requireNoBodyFiles(t, f)
			})
		}
		t.Run(linkName+" alternative summary equal to the summary", func(t *testing.T) {
			t.Parallel()
			f := newBuildFixture(t)
			f.in.AltSummaryPath = makeLink(t, f, f.in.SummaryPath)
			tool, runner, _ := newBuildTool(t)
			_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
			runner.done()
			partErr, ok := errors.AsType[*BodyPartError](err)
			if !ok || len(partErr.Parts) != 1 || partErr.Parts[0].Part != PartAltSummary || !slices.Equal(partErr.Parts[0].Reasons, []BodyPartReason{ReasonSameAsSummary}) {
				t.Fatalf("error = %v, want alt-summary with same-as-summary", err)
			}
			requireNoBodyFiles(t, f)
		})
	}
}

// TestBuildBodyRefusesUnCleanOutputPath checks the spelling comparison alone:
// no body file exists, so os.SameFile cannot see the match.
func TestBuildBodyRefusesUnCleanOutputPath(t *testing.T) {
	t.Parallel()
	f := newBuildFixture(t)
	// Joined by hand: filepath.Join would clean the spelling away. The "sub"
	// directory does not exist, so only the lexical comparison can match.
	sep := string(os.PathSeparator)
	f.in.TailPath = f.dir + sep + "." + sep + "sub" + sep + ".." + sep + messageBodyFileName
	tool, runner, _ := newBuildTool(t)
	_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
	runner.done()
	partErr, ok := errors.AsType[*BodyPartError](err)
	if !ok || len(partErr.Parts) != 1 || partErr.Parts[0].Part != PartTail || !slices.Equal(partErr.Parts[0].Reasons, []BodyPartReason{ReasonOutputPath}) {
		t.Fatalf("error = %v, want the tail's output-path reason", err)
	}
}

func TestBuildBodyDoesNotFollowLinkPlacedAfterRemoval(t *testing.T) {
	// Serial: it replaces the package's createBodyFile.
	requireSerial(t)
	f := newBuildFixture(t)
	victim := writeTempFile(t, t.TempDir(), "victim.txt", "must stay\n")
	orig := createBodyFile
	createBodyFile = func(path string) (*os.File, error) {
		// A link appears after the previous body was removed, before the
		// body is created.
		if err := os.Symlink(victim, path); err != nil {
			t.Skipf("symbolic links are not available: %v", err)
		}
		return orig(path)
	}
	t.Cleanup(func() { createBodyFile = orig })
	tool, runner, _ := newBuildTool(t)
	_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
	runner.done()
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("error = %v, want the exclusive creation to fail with ErrExist", err)
	}
	if got := readFile(t, victim); got != "must stay\n" {
		t.Errorf("the link's target = %q, want it untouched", got)
	}
	if info, err := os.Lstat(f.bodyPath()); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link that was not created by this call was removed or replaced: %v, %v", info, err)
	}
}

func TestBuildBodyWriteFailure(t *testing.T) {
	// Serial: every case replaces createBodyFile or removeFile.
	requireSerial(t)
	t.Run("the alternative file cannot be created", func(t *testing.T) {
		f := newBuildFixture(t).withAlt(t, "Alternative summary.\n")
		orig := createBodyFile
		failed := errors.New("injected create failure")
		createBodyFile = func(path string) (*os.File, error) {
			if filepath.Base(path) == messageAltBodyFileName {
				return nil, failed
			}
			return orig(path)
		}
		t.Cleanup(func() { createBodyFile = orig })
		tool, runner, _ := newBuildTool(t)
		_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		runner.done()
		if !errors.Is(err, failed) {
			t.Fatalf("error = %v, want the create failure", err)
		}
		requireNoBodyFiles(t, f)
	})

	t.Run("the file written first cannot be removed afterwards", func(t *testing.T) {
		f := newBuildFixture(t).withAlt(t, "Alternative summary.\n")
		origCreate, origRemove := createBodyFile, removeFile
		created := false
		createBodyFile = func(path string) (*os.File, error) {
			if filepath.Base(path) == messageAltBodyFileName {
				return nil, errors.New("injected create failure")
			}
			created = true
			return origCreate(path)
		}
		removeInjected := errors.New("injected removal failure")
		removeFile = func(path string) error {
			if created {
				return removeInjected
			}
			return origRemove(path)
		}
		t.Cleanup(func() { createBodyFile, removeFile = origCreate, origRemove })
		tool, runner, _ := newBuildTool(t)
		_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		runner.done()
		if !errors.Is(err, removeInjected) || !strings.Contains(err.Error(), f.bodyPath()) {
			t.Errorf("error = %v, want the removal failure naming %s", err, f.bodyPath())
		}
	})

	t.Run("neither file can be removed after a write fails", func(t *testing.T) {
		f := newBuildFixture(t).withAlt(t, "Alternative summary.\n")
		origCreate, origRemove := createBodyFile, removeFile
		created := false
		createBodyFile = func(path string) (*os.File, error) {
			file, err := origCreate(path)
			if err != nil {
				return nil, err
			}
			created = true
			if filepath.Base(path) != messageAltBodyFileName {
				return file, nil
			}
			// The alternative file is made, then written through a
			// read-only handle, so its write fails.
			if err := file.Close(); err != nil {
				return nil, err
			}
			return os.Open(path) //nolint:gosec // the test's own path
		}
		removeInjected := errors.New("injected removal failure")
		var tried []string
		removeFile = func(path string) error {
			if created {
				tried = append(tried, path)
				return removeInjected
			}
			return origRemove(path)
		}
		t.Cleanup(func() { createBodyFile, removeFile = origCreate, origRemove })
		tool, runner, _ := newBuildTool(t)
		_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		runner.done()
		if !errors.Is(err, removeInjected) {
			t.Fatalf("error = %v, want the removal failure", err)
		}
		// Cleanup goes on after the first failure: both files were tried,
		// and each failure is reported (the error's text names each path).
		slices.Sort(tried)
		want := []string{f.altBodyPath(), f.bodyPath()}
		slices.Sort(want)
		if !slices.Equal(tried, want) {
			t.Errorf("removals tried = %v, want %v", tried, want)
		}
		for _, path := range want {
			if !strings.Contains(err.Error(), "remove body file "+path) {
				t.Errorf("error = %v, want a removal failure naming %s", err, path)
			}
		}
	})

	t.Run("a write fails after the file was created", func(t *testing.T) {
		f := newBuildFixture(t)
		orig := createBodyFile
		createBodyFile = func(path string) (*os.File, error) {
			// A read-only handle on a file this call just created: opening
			// succeeds and the write fails.
			created, err := orig(path)
			if err != nil {
				return nil, err
			}
			if err := created.Close(); err != nil {
				return nil, err
			}
			return os.Open(path) //nolint:gosec // the test's own path
		}
		t.Cleanup(func() { createBodyFile = orig })
		tool, runner, _ := newBuildTool(t)
		if _, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{}); err == nil {
			t.Fatal("BuildBody succeeded, want a write failure")
		}
		runner.done()
		requireNoBodyFiles(t, f)
	})

	t.Run("a name taken meanwhile is not removed", func(t *testing.T) {
		f := newBuildFixture(t).withAlt(t, "Alternative summary.\n")
		orig := createBodyFile
		createBodyFile = func(path string) (*os.File, error) {
			if filepath.Base(path) == messageAltBodyFileName {
				writeTempFile(t, filepath.Dir(path), messageAltBodyFileName, "someone else's file\n")
			}
			return orig(path)
		}
		t.Cleanup(func() { createBodyFile = orig })
		tool, runner, _ := newBuildTool(t)
		_, err := tool.BuildBody(t.Context(), f.statePath, f.in, Drops{})
		runner.done()
		if !errors.Is(err, fs.ErrExist) {
			t.Fatalf("error = %v, want ErrExist", err)
		}
		if got := readFile(t, f.altBodyPath()); got != "someone else's file\n" {
			t.Errorf("the file this call did not create = %q, want it kept", got)
		}
		if _, err := os.Lstat(f.bodyPath()); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the file this call created was not removed: %v", err)
		}
	})
}

// mergedAs reads the range and the trailers from git and answers the
// merge commit's correction lines with fixed ones.
type mergedAs struct {
	*gitCorrectionSource
	lines [][]byte
}

func (m mergedAs) mergedLines(context.Context, string, string) ([][]byte, error) {
	return m.lines, nil
}

// TestBuildBodyPassesMerge checks that each version of a body BuildBody wrote
// passes the correction check Merge repeats, against a real git repository.
func TestBuildBodyPassesMerge(t *testing.T) {
	t.Parallel()
	r := newGitRepo(t)
	root := r.Commit("root", map[string]string{"a.txt": "a\n"})
	head := r.Commit("change\n\n"+testCorrection+"\n", map[string]string{"a.txt": "b\n"}, root)
	r.Git("update-ref", testMainRef, root)

	for _, alt := range []bool{false, true} {
		name := "body"
		if alt {
			name = "alt-body"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newBuildFixture(t).withAlt(t, "Alternative summary.\n")
			state := testState
			state.WorkDir = f.dir
			state.HeadRefOID = head
			data, err := json.Marshal(state)
			if err != nil {
				t.Fatal(err)
			}
			statePath := writeTempFile(t, f.dir, stateFileName, string(data))
			builder, builderRunner := newTool(t)
			builder.corrections = r.CorrectionSource(r.Dir)
			built, err := builder.BuildBody(t.Context(), statePath, f.in, Drops{})
			if err != nil {
				t.Fatalf("BuildBody error = %v", err)
			}
			builderRunner.done()

			bodyPath := built.Path
			if alt {
				bodyPath = built.AltPath
			}
			steps := []commandStep{
				viewHeadStep(openState, "main", head),
				fetchMainStep(),
				ghStep("", "pr", "merge", "42", "--squash", "--subject", "feat: subject (#42)", "--body-file", anyBodyFile, "--match-head-commit", head),
			}
			cleanup := cleanupSteps(head)
			cleanup[0] = viewHeadStep(mergedState, "main", head)
			steps = append(steps, cleanup...)
			steps = append(steps, gitStep("", "branch", "-D", "feature/foo"))
			merger, runner := newTool(t, steps...)
			// The post-merge reading fetches origin, which the repository
			// lacks; the correction lines the merge commit would hold are the
			// body's.
			merger.corrections = mergedAs{r.CorrectionSource(r.Dir), [][]byte{[]byte(testCorrection)}}
			report, err := merger.Merge(t.Context(), statePath, f.in.SubjectPath, bodyPath, Drops{})
			if err != nil {
				t.Fatalf("Merge error = %v", err)
			}
			runner.done()
			if !report.Merged || !report.CorrectionsChecked {
				t.Errorf("report = %+v, want merged with the correction lines checked", report)
			}
		})
	}
}
