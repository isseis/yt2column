//go:build test

package devscripts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/doctestutil"
	"github.com/isseis/yt2column/internal/godepstest"
	"github.com/isseis/yt2column/internal/snapshottest"
)

const (
	decideLauncherPath     = "../../.claude/commands/_lib/decide-launcher.sh"
	warmCacheSeedTag       = "warm-cache-seed"
	warmCacheSeedRunID     = "warm-seed"
	hexBucketNameLen       = 2
	warmCacheMaxAddedDenom = 10
)

type warmLauncherCache struct {
	entryCount int
}

var warmLauncherCacheKind = snapshottest.NewKind[warmLauncherCache]("warmLauncherCache", nil)

func isHex2Dir(name string) bool {
	if len(name) != hexBucketNameLen {
		return false
	}
	for i := range hexBucketNameLen {
		c := name[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func listGoCacheHexFiles(t *testing.T, runDir string) map[string]struct{} {
	t.Helper()
	buckets, err := os.ReadDir(runDir)
	if err != nil {
		t.Fatalf("read cache dir %s: %v", runDir, err)
	}
	files := make(map[string]struct{})
	for _, b := range buckets {
		if !b.IsDir() || !isHex2Dir(b.Name()) {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(runDir, b.Name()))
		if err != nil {
			t.Fatalf("read cache bucket %s/%s: %v", runDir, b.Name(), err)
		}
		for _, e := range entries {
			if !e.IsDir() {
				files[b.Name()+"/"+e.Name()] = struct{}{}
			}
		}
	}
	return files
}

func assertOnlyRunDirInCacheRoot(t *testing.T, cacheRoot, runID string) {
	t.Helper()
	entries, err := os.ReadDir(cacheRoot)
	if err != nil {
		t.Fatalf("read cache root %s: %v", cacheRoot, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 1 || names[0] != runID {
		t.Fatalf("cache root %s entries = %v, want only [%s]", cacheRoot, names, runID)
	}
}

func assertNoWorktreeOrPathWriteRun(t *testing.T, f *launcherFixture, runID string) scriptRun {
	t.Helper()
	callerGoPath := t.TempDir()
	callerGoBin := filepath.Join(callerGoPath, "bin")
	if err := os.MkdirAll(callerGoBin, 0o700); err != nil {
		t.Fatal(err)
	}
	beforeStatus := f.git("status", "--porcelain", "--untracked-files=all")

	res := f.runLauncher([]string{"--run", runID, f.commitID, "probe"}, launcherOptions{
		pathEnv:  callerGoBin + ":" + os.Getenv("PATH"),
		extraEnv: []string{"GOPATH=" + callerGoPath},
	})
	if res.code != 0 || res.stderr != "" {
		t.Fatalf("launcher = %v, want exit 0", res)
	}
	if afterStatus := f.git("status", "--porcelain", "--untracked-files=all"); afterStatus != beforeStatus {
		t.Fatalf("worktree changed: before=%q after=%q", beforeStatus, afterStatus)
	}
	if entries, err := os.ReadDir(callerGoBin); err != nil || len(entries) != 0 {
		t.Fatalf("caller GOPATH/bin changed: entries=%d err=%v", len(entries), err)
	}
	if entries, err := os.ReadDir(filepath.Join(f.home, "go", "bin")); !errors.Is(err, fs.ErrNotExist) && (err != nil || len(entries) != 0) {
		t.Fatalf("caller HOME/go/bin written: entries=%d err=%v", len(entries), err)
	}
	return res
}

// buildWarmLauncherCache runs an empty-cache build of the tiny decide fixture
// under no-worktree/no-PATH-write checks with a tag distinct from every test
// case, and copies the resulting per-run GOCACHE into dir. Never skips.
func buildWarmLauncherCache(bt *testing.T, dir string) warmLauncherCache {
	bt.Helper()
	f := newTinyDecideFixture(bt, warmCacheSeedTag)
	res := assertNoWorktreeOrPathWriteRun(bt, f, warmCacheSeedRunID)
	if !strings.Contains(res.stdout, "tag="+warmCacheSeedTag+"\n") {
		bt.Fatalf("warm cache seed stdout = %q, want tag=%s", res.stdout, warmCacheSeedTag)
	}
	srcRunDir := filepath.Join(f.tmp, fmt.Sprintf("decide-launcher-cache-%d", os.Getuid()), warmCacheSeedRunID)
	seedCount := len(listGoCacheHexFiles(bt, srcRunDir))
	if seedCount == 0 {
		bt.Fatalf("warm cache seed build produced 0 hex cache files in %s", srcRunDir)
	}
	if err := os.CopyFS(dir, os.DirFS(srcRunDir)); err != nil {
		bt.Fatalf("copy warm launcher cache into snapshot dir: %v", err)
	}
	return warmLauncherCache{entryCount: seedCount}
}

// seedWarmLauncherCache copies the shared warm tiny-decide GOCACHE into
// tmpDir/decide-launcher-cache-<uid>/<runID> with owner-only permissions and
// verifies pre-build cache placement. The returned function must be called
// immediately after the case's first launcher invocation to verify that the
// build reused the warm cache (every seed file kept, 1 <= added < 10% of
// seedCount, no sibling dir).
func seedWarmLauncherCache(t *testing.T, tmpDir, runID string) func() {
	t.Helper()
	sn := snapshottest.Load(t, snapshotStore, warmLauncherCacheKind, nil, buildWarmLauncherCache)
	seedCount := sn.Value().entryCount
	cacheRoot := filepath.Join(tmpDir, fmt.Sprintf("decide-launcher-cache-%d", os.Getuid()))
	if err := os.MkdirAll(cacheRoot, 0o700); err != nil {
		t.Fatalf("create cache root %s: %v", cacheRoot, err)
	}
	runDir := filepath.Join(cacheRoot, runID)
	sn.CopyTo(t, runDir)
	if err := os.Chmod(cacheRoot, 0o700); err != nil {
		t.Fatalf("chmod cache root %s: %v", cacheRoot, err)
	}
	if err := os.Chmod(runDir, 0o700); err != nil {
		t.Fatalf("chmod run cache dir %s: %v", runDir, err)
	}
	assertOnlyRunDirInCacheRoot(t, cacheRoot, runID)
	beforeFiles := listGoCacheHexFiles(t, runDir)
	if seedCount == 0 || len(beforeFiles) != seedCount {
		t.Fatalf("warm cache copy in %s has %d hex files, want %d", runDir, len(beforeFiles), seedCount)
	}
	return func() {
		t.Helper()
		assertOnlyRunDirInCacheRoot(t, cacheRoot, runID)
		afterFiles := listGoCacheHexFiles(t, runDir)
		// Cache file names are content addressed, so a cold build into an
		// emptied or recreated run dir writes most of the seed's names again
		// and adds few. Only a build that kept the copy keeps all of them.
		for name := range beforeFiles {
			if _, ok := afterFiles[name]; !ok {
				t.Fatalf("warm cache premise failed for run %s: seed file %s is gone after the build, so the build did not reuse the copy", runID, name)
			}
		}
		added := 0
		for name := range afterFiles {
			if _, ok := beforeFiles[name]; !ok {
				added++
			}
		}
		if added < 1 || added*warmCacheMaxAddedDenom >= seedCount {
			t.Fatalf("warm cache premise failed for run %s: added %d hex files (seed=%d, want 1 <= added < 10%% of seed)", runID, added, seedCount)
		}
	}
}

// parseLauncherExtractPaths reads the EXTRACT_PATHS=( ... ) list from
// decide-launcher.sh so tests fail if the script and ./cmd/decide's
// dependencies drift apart.
func parseLauncherExtractPaths(t *testing.T) []string {
	t.Helper()
	raw := doctestutil.ReadDoc(t, decideLauncherPath)
	_, after, ok := strings.Cut(raw, "EXTRACT_PATHS=(\n")
	if !ok {
		t.Fatal("decide-launcher.sh has no EXTRACT_PATHS=( declaration")
	}
	block, _, ok := strings.Cut(after, "\n)")
	if !ok {
		t.Fatal("decide-launcher.sh EXTRACT_PATHS=( is not closed")
	}
	var paths []string
	for line := range strings.Lines(block) {
		p := strings.TrimSpace(line)
		if p == "" || strings.HasPrefix(p, "#") {
			continue
		}
		paths = append(paths, p)
	}
	if len(paths) == 0 {
		t.Fatal("decide-launcher.sh EXTRACT_PATHS is empty")
	}
	return paths
}

func tinyDecideSource(tag string) string {
	return fmt.Sprintf(`package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

const tag = %q

func main() {
	fmt.Printf("tag=%%s\n", tag)
	fmt.Printf("args=%%s\n", strings.Join(os.Args[1:], "|"))
	fmt.Printf("tmpdir=%%s\n", os.Getenv("TMPDIR"))
	env := os.Environ()
	sort.Strings(env)
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		fmt.Printf("env=%%s\n", k)
	}
	if len(os.Args) >= 3 && os.Args[2] == "exit1" {
		os.Exit(1)
	}
	if len(os.Args) >= 3 && os.Args[2] == "exit3" {
		os.Exit(3)
	}
	if len(os.Args) >= 3 && os.Args[2] == "panic" {
		panic("forced panic")
	}
}
`, tag)
}

// assertLauncherBuildFail checks the observable launcher build-failure contract:
// exit code 3, empty stdout, and stderr line 1 equal to
// "decide-launcher: build failed: <reason>".
func assertLauncherBuildFail(t *testing.T, label string, res scriptRun, reason string) {
	t.Helper()
	wantLine1 := "decide-launcher: build failed: " + reason
	if res.code != 3 || res.stdout != "" || firstLine(res.stderr) != wantLine1 {
		t.Errorf("%s = %v, want exit 3, empty stdout, stderr line 1 %q", label, res, wantLine1)
	}
}

type launcherFixture struct {
	*gitFixture
	commitID string
}

func newTinyDecideFixture(t *testing.T, tag string) *launcherFixture {
	t.Helper()
	f := newGitFixture(t)
	f.write("go.mod", "module example.invalid/tinydecide\n\ngo 1.21\n")
	f.write("cmd/decide/main.go", tinyDecideSource(tag))
	f.commit("init tiny decide")
	return &launcherFixture{gitFixture: f, commitID: f.rev("HEAD")}
}

type launcherOptions struct {
	bash     string
	dir      string
	tmpDir   string
	pathEnv  string
	extraEnv []string
}

func (f *gitFixture) runLauncher(args []string, opts launcherOptions) scriptRun {
	f.t.Helper()
	abs, err := filepath.Abs(decideLauncherPath)
	if err != nil {
		f.t.Fatalf("resolve launcher path: %v", err)
	}
	if _, err := os.ReadFile(abs); err != nil { //nolint:gosec // reads repository launcher script to key go test cache
		f.t.Fatalf("read launcher %s: %v", decideLauncherPath, err)
	}
	bashPath := opts.bash
	if bashPath == "" {
		onPath, err := exec.LookPath("bash")
		if err != nil {
			f.t.Fatalf("bash not on PATH: %v", err)
		}
		bashPath = onPath
	}
	tmpDir := opts.tmpDir
	if tmpDir == "" {
		tmpDir = f.tmp
	}
	pathEnv := opts.pathEnv
	if pathEnv == "" {
		pathEnv = os.Getenv("PATH")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bashPath, append([]string{abs}, args...)...) //nolint:gosec // runs repository launcher script under test
	cmd.Dir = filepath.Join(f.repo, filepath.FromSlash(opts.dir))
	env := []string{
		"PATH=" + pathEnv,
		"HOME=" + f.home,
		"TMPDIR=" + tmpDir,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C",
	}
	env = append(env, opts.extraEnv...)
	cmd.Env = env
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	f.invalidateRefCache()
	res := scriptRun{stdout: stdout.String(), stderr: stderr.String()}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		res.code = exitErr.ExitCode()
	} else if err != nil {
		f.t.Fatalf("run launcher: %v", err)
	}
	assertNoLauncherTempDirLeft(f.t, tmpDir)
	return res
}

func assertNoLauncherTempDirLeft(t *testing.T, tmpDir string) {
	t.Helper()
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		// Read-only or non-existent TMPDIR cases cannot list entries.
		return
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "decide-launcher.") {
			t.Errorf("launcher left temporary directory %s in %s", e.Name(), tmpDir)
		}
	}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// copyRealDecideIntoFixture copies go.mod and every non-test Go file under
// EXTRACT_PATHS from the current repository into f, so the test verifies the
// work tree's actual decide source without depending on HEAD.
func copyRealDecideIntoFixture(t *testing.T, f *gitFixture, repoRoot string, extractPaths []string) {
	t.Helper()
	for _, rel := range extractPaths {
		src := filepath.Join(repoRoot, filepath.FromSlash(rel))
		if rel == "go.mod" {
			data, err := os.ReadFile(src)
			if err != nil {
				t.Fatalf("read %s: %v", src, err)
			}
			f.write(rel, string(data))
			continue
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			t.Fatalf("readdir %s: %v", src, err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(src, name))
			if err != nil {
				t.Fatalf("read %s/%s: %v", rel, name, err)
			}
			f.write(rel+"/"+name, string(data))
		}
	}
}

func TestDecideLauncherRealDecide(t *testing.T) {
	t.Parallel()
	root, err := godepstest.Root()
	if err != nil {
		t.Fatalf("godepstest.Root(): %v", err)
	}
	extractPaths := parseLauncherExtractPaths(t)

	f := newGitFixture(t)
	copyRealDecideIntoFixture(t, f, root, extractPaths)
	realContext := doctestutil.ReadDoc(t, contextPath)
	f.write(contextDocRepoPath, realContext)
	f.write(rrMarkersPlan, markersPlanWith(t, "low"))
	f.write("docs/dev/adr/0001-alpha.md", "alpha\n")
	f.commit("init real decide")
	om := f.rev("HEAD")
	f.git("update-ref", "refs/remotes/origin/main", om)
	f.git("switch", "-q", "-c", "feature")
	f.write("docs/dev/adr/0001-alpha.md", "alpha\nchanged\n")

	res := f.runLauncher([]string{"--run", "real-run-1", om, "high-review", rrMarkersPlan, "1", om}, launcherOptions{})
	if res.code != 0 || res.stdout != "NONE value-low\n" || res.stderr != "" {
		t.Fatalf("high-review via launcher = %v, want exit 0 NONE value-low", res)
	}

	// Second call reuses the same per-run cache for a different subcommand.
	res2 := f.runLauncher([]string{"--run", "real-run-1", om, "adr-candidates"}, launcherOptions{})
	if res2.code != 0 || res2.stdout != "docs/dev/adr/0001-alpha.md\n" || res2.stderr != "" {
		t.Fatalf("adr-candidates via launcher = %v, want exit 0 with 0001-alpha.md", res2)
	}

	// fixpr-route builds with internal/fixprroute and internal/strictjson
	// and decides a PR with no task document change as another PR.
	facts := filepath.Join(t.TempDir(), "pr.json")
	view := `{"number":41,"url":"https://github.com/example/repo/pull/41","headRefOid":"` + om + `","headRefName":"feature","baseRefName":"main"}`
	if err := os.WriteFile(facts, []byte(view), 0o600); err != nil {
		t.Fatal(err)
	}
	res3 := f.runLauncher([]string{"--run", "real-run-1", om, "fixpr-route", facts}, launcherOptions{})
	if res3.code != 0 || res3.stdout != "CLASS other\nROW fixpr-other\nOTHER no_plan_line\n" || res3.stderr != "" {
		t.Fatalf("fixpr-route via launcher = %v, want exit 0 with CLASS other", res3)
	}

	// worktree-state builds with internal/gitstate and prints the eleven
	// part lines of the fixture's worktree.
	res4 := f.runLauncher([]string{"--run", "real-run-1", om, "worktree-state"}, launcherOptions{})
	if res4.code != 0 || res4.stderr != "" || !worktreeStateLines.MatchString(res4.stdout) {
		t.Fatalf("worktree-state via launcher = %v, want exit 0 with the eleven part lines", res4)
	}
	res5 := f.runLauncher([]string{"--run", "real-run-1", om, "worktree-state", "extra"}, launcherOptions{})
	if res5.code != 1 || res5.stdout != "" || res5.stderr != "decide: worktree-state: arguments of another form\n" {
		t.Fatalf("worktree-state extra via launcher = %v, want exit 1 with the arguments line", res5)
	}

	// relay-inputs builds with internal/relayinputs, validates the real
	// _context.md Model families table, and resolves a recorded model ID.
	f.commit("docs: update alpha ADR")
	c1 := f.rev("HEAD")
	f.git("commit", "-q", "--allow-empty", "-m", "chore: record impl\n\nImplementation model: "+om[:12]+".."+c1[:12]+" claude-opus-4-7")
	head := f.rev("HEAD")
	res6 := f.runLauncher([]string{"--run", "real-run-1", om, "relay-inputs", head}, launcherOptions{})
	wantAuthor := "author record claude-opus-4-7 Anthropic Opus " + om[:12] + ".." + c1[:12]
	if res6.code != 0 || res6.stderr != "" || !strings.HasPrefix(res6.stdout, "OK v1\n") || !strings.Contains(res6.stdout, wantAuthor+"\n") {
		t.Fatalf("relay-inputs via launcher = %v, want exit 0 with OK v1 and %q", res6, wantAuthor)
	}
}

// worktreeStateLines is the whole output of decide worktree-state: the
// eleven parts in their order, each with a SHA-256 in lowercase hex.
var worktreeStateLines = regexp.MustCompile(`\A` +
	`replace [0-9a-f]{64}\nops [0-9a-f]{64}\nconfig [0-9a-f]{64}\ninfo [0-9a-f]{64}\n` +
	`hooks [0-9a-f]{64}\nindex [0-9a-f]{64}\nstatus [0-9a-f]{64}\nhead [0-9a-f]{64}\n` +
	`flags [0-9a-f]{64}\nwatched [0-9a-f]{64}\nsettings [0-9a-f]{64}\n\z`)

func TestDecideLauncherOfflineAndStdlibOnly(t *testing.T) {
	t.Parallel()

	t.Run("extract paths match godepstest non-standard deps and have no extra files or require", func(t *testing.T) {
		t.Parallel()
		root, err := godepstest.Root()
		if err != nil {
			t.Fatalf("godepstest.Root(): %v", err)
		}
		extractPaths := parseLauncherExtractPaths(t)
		const modPath = "github.com/isseis/yt2column"
		var wantDeps []string
		var pkgPatterns []string
		for _, p := range extractPaths {
			if p == "go.mod" {
				continue
			}
			wantDeps = append(wantDeps, modPath+"/"+p)
			pkgPatterns = append(pkgPatterns, "./"+p)
		}
		deps, err := godepstest.List(root, "./cmd/decide")
		if err != nil {
			t.Fatalf("godepstest.List: %v", err)
		}
		if err := deps.CheckNonStandardExact(wantDeps...); err != nil {
			t.Errorf("EXTRACT_PATHS mismatch vs ./cmd/decide dependencies: %v", err)
		}

		// Verify no EmbedFiles, SFiles, CgoFiles, or SysoFiles in extracted packages
		// for both darwin and linux targets.
		type pkgInfo struct {
			ImportPath string
			EmbedFiles []string
			SFiles     []string
			CgoFiles   []string
			SysoFiles  []string
		}
		for _, goos := range []string{"darwin", "linux"} {
			cmd := exec.Command("go", append([]string{"list", "-json"}, pkgPatterns...)...) //nolint:gosec // fixed go list inspection of extracted packages
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GOOS="+goos, "GOTOOLCHAIN=local", "GOENV=off", "GOFLAGS=", "GOPROXY=off", "GOWORK=off")
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("go list -json (GOOS=%s): %v", goos, err)
			}
			dec := json.NewDecoder(bytes.NewReader(out))
			seen := 0
			for dec.More() {
				var info pkgInfo
				if err := dec.Decode(&info); err != nil {
					t.Fatalf("decode go list json (GOOS=%s): %v", goos, err)
				}
				seen++
				if len(info.EmbedFiles) > 0 || len(info.SFiles) > 0 || len(info.CgoFiles) > 0 || len(info.SysoFiles) > 0 {
					t.Errorf("%s (GOOS=%s) has non-Go build inputs (embed=%v s=%v cgo=%v syso=%v)",
						info.ImportPath, goos, info.EmbedFiles, info.SFiles, info.CgoFiles, info.SysoFiles)
				}
			}
			if seen != len(pkgPatterns) {
				t.Fatalf("go list -json (GOOS=%s) returned %d packages, want %d", goos, seen, len(pkgPatterns))
			}
		}

		// Verify go.mod has no require directive.
		goMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
		if err != nil {
			t.Fatalf("read go.mod: %v", err)
		}
		for line := range strings.Lines(string(goMod)) {
			fields := strings.Fields(line)
			if len(fields) > 0 && (fields[0] == "require" || strings.HasPrefix(fields[0], "require(")) {
				t.Errorf("go.mod must have no require directive, found %q", strings.TrimSpace(line))
			}
		}
	})

	t.Run("partial clone fails offline with exit 2 without lazy fetch", func(t *testing.T) {
		t.Parallel()
		// Git before 2.44 does not know GIT_NO_LAZY_FETCH, so only the empty
		// GIT_ALLOW_PROTOCOL= stops the lazy fetch there. A git wrapper that
		// drops GIT_NO_LAZY_FETCH stands in for such a Git, so the second case
		// fails when the launcher loses GIT_ALLOW_PROTOCOL=.
		realGit, err := exec.LookPath("git")
		if err != nil {
			t.Fatalf("lookpath git: %v", err)
		}
		oldGitBin := t.TempDir()
		oldGitScript := fmt.Sprintf("#!/bin/sh\nunset GIT_NO_LAZY_FETCH\nexec %q \"$@\"\n", realGit)
		if err := os.WriteFile(filepath.Join(oldGitBin, "git"), []byte(oldGitScript), 0o700); err != nil { //nolint:gosec // test-only git wrapper must be executable
			t.Fatal(err)
		}
		cases := []struct {
			name    string
			pathEnv string
		}{
			{"git honoring GIT_NO_LAZY_FETCH", ""},
			{"git ignoring GIT_NO_LAZY_FETCH", oldGitBin + string(os.PathListSeparator) + os.Getenv("PATH")},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				origin := newTinyDecideFixture(t, "v1")
				bare := filepath.Join(t.TempDir(), "origin.git")
				origin.git("clone", "-q", "--bare", origin.repo, bare)
				origin.git("-C", bare, "config", "uploadpack.allowFilter", "true")

				cloneDir := filepath.Join(t.TempDir(), "clone")
				origin.git("clone", "-q", "--filter=blob:none", "--no-checkout", "file://"+bare, cloneDir)

				// Keep bare intact so a lazy fetch would succeed and make
				// this case fail.
				cloneFix := &gitFixture{t: t, repo: cloneDir, home: t.TempDir(), tmp: t.TempDir()}
				res := cloneFix.runLauncher([]string{"--run", "partial-1", origin.commitID, "probe"}, launcherOptions{pathEnv: tc.pathEnv})
				if res.code != 2 || res.stdout != "" || !strings.Contains(res.stderr, "git cat-file blob failed for ") {
					t.Errorf("partial clone launcher = %v, want exit 2, empty stdout, and git cat-file blob failure", res)
				}

				// Confirm the missing blobs were not fetched by the launcher
				// before verifying plain git can lazy-fetch them from the
				// intact bare remote.
				for _, p := range []string{"cmd/decide/main.go", "go.mod"} {
					checkMissing := exec.Command("git", "-C", cloneDir, "cat-file", "-e", origin.commitID+":"+p) //nolint:gosec // checks missing partial-clone blob
					checkMissing.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=")
					if err := checkMissing.Run(); err == nil {
						t.Fatalf("%s blob was unexpectedly fetched into partial clone by launcher", p)
					}
				}
				if got := origin.git("-C", cloneDir, "cat-file", "blob", origin.commitID+":go.mod"); !strings.Contains(got, "module ") {
					t.Fatalf("plain git cat-file without GIT_NO_LAZY_FETCH did not lazy-fetch blob: %q", got)
				}
			})
		}
	})
}

func TestDecideLauncherTreeIsolation(t *testing.T) {
	t.Parallel()

	t.Run("ignores info/attributes, core.attributesFile, refs/replace, worktree edits, and works from subdir", func(t *testing.T) {
		t.Parallel()
		f := newTinyDecideFixture(t, "committed-v1")

		// Poison .git/info/attributes and core.attributesFile with export-ignore,
		// export-subst, and a clean/smudge filter.
		f.write(".git/info/attributes", "cmd/decide/main.go export-ignore export-subst filter=poison\n")
		extAttr := filepath.Join(t.TempDir(), "attrs")
		if err := os.WriteFile(extAttr, []byte("*.go export-ignore filter=poison\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		f.git("config", "core.attributesFile", extAttr)
		f.git("config", "filter.poison.smudge", "echo POISONED")
		f.git("config", "filter.poison.clean", "echo POISONED")

		// Add a refs/replace replacing cmd/decide/main.go blob with poisoned code.
		poisonFile := filepath.Join(t.TempDir(), "poison.go")
		if err := os.WriteFile(poisonFile, []byte(tinyDecideSource("replaced-poison")), 0o600); err != nil {
			t.Fatal(err)
		}
		poisonBlob := strings.TrimSpace(f.git("hash-object", "-w", "--no-filters", poisonFile))
		origBlob := strings.TrimSpace(f.git("rev-parse", f.commitID+":cmd/decide/main.go"))
		f.git("update-ref", "refs/replace/"+origBlob, poisonBlob)
		if !strings.Contains(f.git("cat-file", "blob", f.commitID+":cmd/decide/main.go"), "replaced-poison") {
			t.Fatal("plain git did not apply refs/replace")
		}

		// Edit cmd/decide/main.go in the work tree and create a subdirectory.
		f.write("cmd/decide/main.go", tinyDecideSource("worktree-poison"))
		f.write("sub/dir/marker.txt", "x\n")

		verifyWarm := seedWarmLauncherCache(t, f.tmp, "iso-1")
		res := f.runLauncher([]string{"--run", "iso-1", f.commitID, "probe", "arg1"}, launcherOptions{dir: "sub/dir"})
		if res.code != 0 || res.stderr != "" {
			t.Fatalf("launcher = %v, want exit 0", res)
		}
		verifyWarm()
		if !strings.Contains(res.stdout, "tag=committed-v1\n") {
			t.Errorf("stdout = %q, want tag=committed-v1", res.stdout)
		}
		if !strings.Contains(res.stdout, "args="+f.commitID+"|probe|arg1\n") {
			t.Errorf("stdout = %q, want args with commit and subcommand", res.stdout)
		}
	})

	t.Run("rejects unsafe or incomplete extracted tree", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name  string
			setup func(t *testing.T, f *launcherFixture)
		}{
			{
				name: "symlink entry",
				setup: func(t *testing.T, f *launcherFixture) {
					t.Helper()
					if err := os.Symlink("main.go", filepath.Join(f.repo, "cmd", "decide", "extra.go")); err != nil {
						t.Fatal(err)
					}
					f.commit("add symlink in cmd/decide")
				},
			},
			{
				name: "forbidden filename character",
				setup: func(t *testing.T, f *launcherFixture) {
					t.Helper()
					f.write("cmd/decide/bad name.go", "package main\n")
					f.commit("add filename with space in cmd/decide")
				},
			},
			{
				name: "missing go.mod",
				setup: func(t *testing.T, f *launcherFixture) {
					t.Helper()
					f.git("rm", "-q", "go.mod")
					f.commit("remove go.mod")
				},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				f := newTinyDecideFixture(t, "v1")
				tc.setup(t, f)
				badCommit := f.rev("HEAD")
				res := f.runLauncher([]string{"--run", "reject-1", badCommit, "probe"}, launcherOptions{})
				if res.code != 2 || res.stdout != "" {
					t.Errorf("%s = %v, want exit 2 and empty stdout", tc.name, res)
				}
			})
		}
	})
}

func TestDecideLauncherNoWorktreeOrPathWrite(t *testing.T) {
	t.Parallel()
	f := newTinyDecideFixture(t, "clean-v1")

	verifyWarm := seedWarmLauncherCache(t, f.tmp, "clean-1")
	_ = assertNoWorktreeOrPathWriteRun(t, f, "clean-1")
	verifyWarm()

	// TMPDIR inside worktree or .git must be rejected with exit 3 (temp-dir).
	inWorktree := filepath.Join(f.repo, "nested-tmp")
	if err := os.MkdirAll(inWorktree, 0o700); err != nil {
		t.Fatal(err)
	}
	inGit := filepath.Join(f.repo, ".git", "nested-tmp")
	if err := os.MkdirAll(inGit, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, badTmp := range map[string]string{"worktree": inWorktree, "git-dir": inGit} {
		t.Run("rejects TMPDIR inside "+name, func(t *testing.T) {
			res := f.runLauncher([]string{"--run", "badtmp-1", f.commitID, "probe"}, launcherOptions{tmpDir: badTmp})
			assertLauncherBuildFail(t, "TMPDIR in "+name, res, "temp-dir")
		})
	}
}

func TestDecideLauncherEnvAndCacheIsolation(t *testing.T) {
	t.Parallel()

	t.Run("isolates Go and Git env vars, go.work, caller GOCACHE, and shares per-run cache", func(t *testing.T) {
		t.Parallel()
		f := newTinyDecideFixture(t, "v1")
		// Add a poison-tagged file that fails compilation whenever -tags=poison
		// reaches go build (via GOENV or GOFLAGS).
		f.write("cmd/decide/poison_tag.go", "//go:build poison\n\npackage main\n\nconst _ = undefinedSymbolToFailPoisonBuild\n")
		f.commit("add poison build tag file")
		f.commitID = f.rev("HEAD")

		// Put a broken go.work in the parent of TMPDIR.
		parentTmp := t.TempDir()
		if err := os.WriteFile(filepath.Join(parentTmp, "go.work"), []byte("go 99.0\nuse ./nonexistent\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		tmpDir := filepath.Join(parentTmp, "tmp")
		if err := os.MkdirAll(tmpDir, 0o700); err != nil {
			t.Fatal(err)
		}
		callerCache := t.TempDir()
		badGoEnv := filepath.Join(t.TempDir(), "go.env")
		if err := os.WriteFile(badGoEnv, []byte("GOFLAGS=-tags=poison\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		// Test GOENV independently (without GOFLAGS in env shadowing it), along
		// with other Go/Git poison variables.
		poisonEnv := []string{
			"GOTOOLCHAIN=go1.99.0",
			"GOENV=" + badGoEnv,
			"GOCACHEPROG=/nonexistent/prog",
			"GOWORK=" + filepath.Join(parentTmp, "go.work"),
			"GOCACHE=" + callerCache,
			"GIT_DIR=/nonexistent",
			"GIT_WORK_TREE=/nonexistent",
			"GIT_CONFIG_PARAMETERS='core.bare=true'",
			"GIT_OBJECT_DIRECTORY=/nonexistent",
			"DECIDE_EXTRA_SECRET=should-not-pass",
		}
		res := f.runLauncher([]string{"--run", "env-run-1", f.commitID, "probe"}, launcherOptions{
			tmpDir:   tmpDir,
			extraEnv: poisonEnv,
		})
		if res.code != 0 || res.stderr != "" {
			t.Fatalf("launcher with poison env (GOENV) = %v, want exit 0", res)
		}
		var envKeys []string
		for line := range strings.Lines(res.stdout) {
			if k, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "env="); ok {
				envKeys = append(envKeys, k)
			}
		}
		slices.Sort(envKeys)
		wantKeys := []string{"HOME", "PATH", "TMPDIR"}
		if !slices.Equal(envKeys, wantKeys) {
			t.Errorf("decide env keys = %v, want %v", envKeys, wantKeys)
		}
		if entries, err := os.ReadDir(callerCache); err != nil || len(entries) != 0 {
			t.Errorf("caller GOCACHE was written: entries=%d err=%v", len(entries), err)
		}
		// Caller HOME must remain untouched (telemetry/config isolation).
		if entries, err := os.ReadDir(f.home); err != nil || len(entries) != 0 {
			t.Errorf("caller HOME was written: entries=%d err=%v", len(entries), err)
		}

		// Test GOFLAGS=-tags=poison directly (without GOENV) while updating the
		// commit and sharing the per-run cache directory.
		f.write("cmd/decide/main.go", tinyDecideSource("v2"))
		f.commit("update tiny decide")
		commit2 := f.rev("HEAD")
		res2 := f.runLauncher([]string{"--run", "env-run-1", commit2, "probe"}, launcherOptions{
			tmpDir:   tmpDir,
			extraEnv: []string{"GOFLAGS=-tags=poison"},
		})
		if res2.code != 0 || res2.stderr != "" || !strings.Contains(res2.stdout, "tag=v2\n") {
			t.Errorf("second run with shared cache and GOFLAGS = %v, want exit 0 tag=v2", res2)
		}

		cacheRoot := filepath.Join(tmpDir, fmt.Sprintf("decide-launcher-cache-%d", os.Getuid()))
		runDir := filepath.Join(cacheRoot, "env-run-1")
		if entries, err := os.ReadDir(runDir); err != nil || len(entries) == 0 {
			t.Errorf("per-run cache directory %s was not populated: entries=%d err=%v", runDir, len(entries), err)
		}
	})

	t.Run("cache root validation and invalid --run arguments", func(t *testing.T) {
		t.Parallel()
		f := newTinyDecideFixture(t, "v1")
		uid := os.Getuid()

		// Symlink cache root -> exit 3 temp-dir.
		tmpSym := t.TempDir()
		targetDir := t.TempDir()
		symRoot := filepath.Join(tmpSym, fmt.Sprintf("decide-launcher-cache-%d", uid))
		if err := os.Symlink(targetDir, symRoot); err != nil {
			t.Fatal(err)
		}
		resSym := f.runLauncher([]string{"--run", "r1", f.commitID, "probe"}, launcherOptions{tmpDir: tmpSym})
		assertLauncherBuildFail(t, "symlink cache root", resSym, "temp-dir")

		// World-writable cache root -> exit 3 temp-dir.
		tmpWorld := t.TempDir()
		worldRoot := filepath.Join(tmpWorld, fmt.Sprintf("decide-launcher-cache-%d", uid))
		if err := os.Mkdir(worldRoot, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(worldRoot, 0o777); err != nil {
			t.Fatal(err)
		}
		resWorld := f.runLauncher([]string{"--run", "r1", f.commitID, "probe"}, launcherOptions{tmpDir: tmpWorld})
		assertLauncherBuildFail(t, "world-writable cache root", resWorld, "temp-dir")

		// Bad or missing --run -> exit 2.
		badArgLists := [][]string{
			{f.commitID, "probe"},
			{"--run", ".leading-dot", f.commitID, "probe"},
			{"--run", "bad/slash", f.commitID, "probe"},
			{"--run", strings.Repeat("a", 65), f.commitID, "probe"},
			{"--run", "", f.commitID, "probe"},
			{"--run", "ok-1", "not-a-hex40", "probe"},
		}
		for _, args := range badArgLists {
			res := f.runLauncher(args, launcherOptions{})
			if res.code != 2 || res.stdout != "" {
				t.Errorf("args %v = %v, want exit 2 empty stdout", args, res)
			}
		}
	})

	t.Run("24-hour GC removes only expired safe sibling run dirs", func(t *testing.T) {
		t.Parallel()
		f := newTinyDecideFixture(t, "gc-v1")
		tmpDir := t.TempDir()
		cacheRoot := filepath.Join(tmpDir, fmt.Sprintf("decide-launcher-cache-%d", os.Getuid()))
		if err := os.Mkdir(cacheRoot, 0o700); err != nil {
			t.Fatal(err)
		}

		oldTime := time.Now().Add(-25 * time.Hour)
		recentTime := time.Now().Add(-23 * time.Hour)

		expiredDir := filepath.Join(cacheRoot, "expired-run")
		unremovableDir := filepath.Join(cacheRoot, "unremovable-run")
		unremovableSub := filepath.Join(unremovableDir, "sub")
		unremovableFile := filepath.Join(unremovableSub, "locked.txt")
		recentDir := filepath.Join(cacheRoot, "recent-run")
		ownDir := filepath.Join(cacheRoot, "current-run")
		badNameDir := filepath.Join(cacheRoot, "bad name")
		worldDir := filepath.Join(cacheRoot, "world-run")
		externalTarget := t.TempDir()
		symlinkEntry := filepath.Join(cacheRoot, "symlink-run")

		for _, d := range []string{expiredDir, unremovableDir, unremovableSub, recentDir, ownDir, badNameDir, worldDir} {
			if err := os.Mkdir(d, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(unremovableFile, []byte("locked"), 0o600); err != nil {
			t.Fatal(err)
		}
		// Wrap rm on PATH so removing unremovable-run deterministically fails
		// even under Linux CAP_DAC_OVERRIDE / root, while delegating all other
		// rm invocations to the real rm binary.
		realRM, err := exec.LookPath("rm")
		if err != nil {
			t.Fatalf("lookpath rm: %v", err)
		}
		wrapBin := t.TempDir()
		wrapRM := filepath.Join(wrapBin, "rm")
		rmScript := fmt.Sprintf("#!/bin/sh\nfor arg in \"$@\"; do\n\tcase \"$arg\" in\n\t*/unremovable-run) echo 'simulated rm failure' >&2; exit 1 ;;\n\tesac\ndone\nexec %q \"$@\"\n", realRM)
		if err := os.WriteFile(wrapRM, []byte(rmScript), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(worldDir, 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(externalTarget, symlinkEntry); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(externalTarget, "keep.txt"), []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}

		// Set mtimes: expired/unremovable/own/badName/world/externalTarget/symlink = 25h ago;
		// recent = 23h ago. Backdating both symlinkEntry and externalTarget ensures
		// only the symlink check — not the 24-hour age threshold — protects them.
		for _, d := range []string{expiredDir, unremovableDir, ownDir, badNameDir, worldDir, externalTarget} {
			if err := os.Chtimes(d, oldTime, oldTime); err != nil {
				t.Fatal(err)
			}
		}
		if out, err := exec.Command("touch", "-h", "-t", oldTime.Format("200601021504.05"), symlinkEntry).CombinedOutput(); err != nil { //nolint:gosec // backdates test symlink mtime
			t.Fatalf("touch -h symlinkEntry: %v (%s)", err, out)
		}
		if err := os.Chtimes(recentDir, recentTime, recentTime); err != nil {
			t.Fatal(err)
		}

		res := f.runLauncher([]string{"--run", "current-run", f.commitID, "probe"}, launcherOptions{
			tmpDir:  tmpDir,
			pathEnv: wrapBin + ":" + os.Getenv("PATH"),
		})
		if res.code != 0 || res.stderr != "" || !strings.Contains(res.stdout, "tag=gc-v1\n") {
			t.Fatalf("GC run = %v, want exit 0 with tag=gc-v1 and empty stderr", res)
		}

		if _, err := os.Stat(expiredDir); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("expired-run still exists (err=%v), want removed", err)
		}
		if _, err := os.Stat(unremovableFile); err != nil {
			t.Errorf("unremovable-run/sub/locked.txt should still exist after failed rm -rf: %v", err)
		}
		for name, p := range map[string]string{
			"recent-run":  recentDir,
			"current-run": ownDir,
			"bad name":    badNameDir,
			"world-run":   worldDir,
		} {
			if _, err := os.Stat(p); err != nil {
				t.Errorf("%s was removed unexpectedly: %v", name, err)
			}
		}
		if _, err := os.Lstat(symlinkEntry); err != nil {
			t.Errorf("symlink-run was removed unexpectedly: %v", err)
		}
		if _, err := os.Stat(filepath.Join(externalTarget, "keep.txt")); err != nil {
			t.Errorf("symlink target file was removed unexpectedly: %v", err)
		}
	})

	t.Run("accepts relative TMPDIR outside repo and relative go PATH entry", func(t *testing.T) {
		t.Parallel()
		f := newTinyDecideFixture(t, "reltmp-v1")
		extTmp := t.TempDir()
		relTmp, err := filepath.Rel(f.repo, extTmp)
		if err != nil {
			t.Fatalf("filepath.Rel(tmp): %v", err)
		}
		if filepath.IsAbs(relTmp) {
			t.Fatalf("expected relative path, got %q", relTmp)
		}
		// Expose go only through a relative PATH entry so the launcher must
		// resolve go to an absolute path before cd-ing into SRC_DIR.
		realGo, err := exec.LookPath("go")
		if err != nil {
			t.Fatalf("lookpath go: %v", err)
		}
		relGoDir := t.TempDir()
		if err := os.Symlink(realGo, filepath.Join(relGoDir, "go")); err != nil {
			t.Fatal(err)
		}
		relGoEntry, err := filepath.Rel(f.repo, relGoDir)
		if err != nil {
			t.Fatalf("filepath.Rel(go): %v", err)
		}
		// Build a PATH where go exists only in relGoEntry, with the launcher's
		// required non-go utilities symlinked into a separate directory so
		// environments where go lives in /usr/bin (e.g. Ubuntu CI) still have
		// env, git, and coreutils on PATH.
		sysDir := t.TempDir()
		for _, bin := range []string{"env", "bash", "git", "mktemp", "mkdir", "rm", "find", "touch", "id", "cat", "ls"} {
			p, err := exec.LookPath(bin)
			if err != nil {
				t.Fatalf("lookpath %s: %v", bin, err)
			}
			if err := os.Symlink(p, filepath.Join(sysDir, bin)); err != nil {
				t.Fatal(err)
			}
		}
		res := f.runLauncher([]string{"--run", "reltmp-1", f.commitID, "probe"}, launcherOptions{
			tmpDir:  relTmp,
			pathEnv: strings.Join([]string{relGoEntry, sysDir}, string(os.PathListSeparator)),
		})
		if res.code != 0 || res.stderr != "" || !strings.Contains(res.stdout, "tag=reltmp-v1\n") {
			t.Fatalf("relative TMPDIR/PATH launcher = %v, want exit 0 with tag=reltmp-v1", res)
		}
		// The tool gets the checked base as an absolute, resolved path, not
		// the caller's relative TMPDIR.
		realTmp, err := filepath.EvalSymlinks(extTmp)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(res.stdout, "\ntmpdir="+realTmp+"\n") {
			t.Errorf("relative TMPDIR launcher stdout = %q, want the line tmpdir=%s", res.stdout, realTmp)
		}
		assertNoLauncherTempDirLeft(t, extTmp)
	})
}

func TestDecideLauncherExitCodes(t *testing.T) {
	t.Parallel()

	t.Run("no-go exits 3", func(t *testing.T) {
		t.Parallel()
		f := newTinyDecideFixture(t, "v1")
		// Build a PATH dir containing only env and basic tools, without go.
		noGoDir := t.TempDir()
		for _, bin := range []string{"env", "bash", "git"} {
			p, err := exec.LookPath(bin)
			if err != nil {
				t.Fatalf("lookpath %s: %v", bin, err)
			}
			if err := os.Symlink(p, filepath.Join(noGoDir, bin)); err != nil {
				t.Fatal(err)
			}
		}
		res := f.runLauncher([]string{"--run", "nogo-1", f.commitID, "probe"}, launcherOptions{pathEnv: noGoDir})
		assertLauncherBuildFail(t, "no-go", res, "no-go")
	})

	t.Run("unwritable TMPDIR exits 3 temp-dir", func(t *testing.T) {
		t.Parallel()
		f := newTinyDecideFixture(t, "v1")
		// Pass an existing regular file as TMPDIR so temp-dir creation fails
		// deterministically even under Linux CAP_DAC_OVERRIDE / root.
		fileTmp := filepath.Join(t.TempDir(), "not-a-dir")
		if err := os.WriteFile(fileTmp, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		res := f.runLauncher([]string{"--run", "ro-1", f.commitID, "probe"}, launcherOptions{tmpDir: fileTmp})
		assertLauncherBuildFail(t, "regular-file TMPDIR", res, "temp-dir")
		if want := "decide-launcher: temporary directory base does not exist or is not accessible"; !strings.Contains(res.stderr, want+"\n") {
			t.Errorf("regular-file TMPDIR stderr = %q, want line %q", res.stderr, want)
		}
	})

	t.Run("existing TMPDIR where mktemp -d fails exits 3 temp-dir", func(t *testing.T) {
		t.Parallel()
		f := newTinyDecideFixture(t, "v1")
		// Wrap mktemp on PATH so creating the temporary directory inside an
		// existing, accessible TMPDIR fails deterministically even under
		// Linux CAP_DAC_OVERRIDE / root, where a read-only directory would
		// still be writable.
		wrapBin := t.TempDir()
		if err := os.WriteFile(filepath.Join(wrapBin, "mktemp"), []byte("#!/bin/sh\necho 'simulated mktemp failure' >&2\nexit 1\n"), 0o700); err != nil { //nolint:gosec // test-only mktemp wrapper must be executable
			t.Fatal(err)
		}
		res := f.runLauncher([]string{"--run", "mk-1", f.commitID, "probe"}, launcherOptions{
			tmpDir:  t.TempDir(),
			pathEnv: wrapBin + string(os.PathListSeparator) + os.Getenv("PATH"),
		})
		assertLauncherBuildFail(t, "mktemp failure in existing TMPDIR", res, "temp-dir")
		if want := "decide-launcher: cannot create temporary directory"; !strings.Contains(res.stderr, want+"\n") {
			t.Errorf("mktemp failure stderr = %q, want line %q", res.stderr, want)
		}
	})

	t.Run("newer go.mod version exits 3 go-build with go stderr", func(t *testing.T) {
		t.Parallel()
		f := newTinyDecideFixture(t, "v1")
		f.write("go.mod", "module example.invalid/tinydecide\n\ngo 99.0\n")
		f.commit("require newer go")
		newer := f.rev("HEAD")
		res := f.runLauncher([]string{"--run", "gobuild-1", newer, "probe"}, launcherOptions{})
		assertLauncherBuildFail(t, "newer go.mod", res, "go-build")
		if !strings.Contains(res.stderr, "99.0") {
			t.Errorf("go-build stderr missing go output: %q", res.stderr)
		}
	})

	t.Run("non-executable binary exits 3 exec", func(t *testing.T) {
		t.Parallel()
		f := newTinyDecideFixture(t, "v1")
		fakeBin := t.TempDir()
		fakeGo := filepath.Join(fakeBin, "go")
		// Fake go creates a non-executable file at the -o output path.
		script := `#!/bin/sh
out=""
while [ "$#" -gt 0 ]; do
	if [ "$1" = "-o" ]; then
		out=$2
		shift 2
		continue
	fi
	shift
done
printf '#!/bin/sh\nexit 0\n' > "$out"
chmod 0644 "$out"
exit 0
`
		if err := os.WriteFile(fakeGo, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		res := f.runLauncher([]string{"--run", "exec-1", f.commitID, "probe"}, launcherOptions{
			pathEnv: fakeBin + ":" + os.Getenv("PATH"),
		})
		assertLauncherBuildFail(t, "non-executable binary", res, "exec")
	})

	t.Run("decide exit 1 passes through and abnormal exits normalize to exit 2", func(t *testing.T) {
		t.Parallel()
		f := newTinyDecideFixture(t, "v1")
		verifyWarm := seedWarmLauncherCache(t, f.tmp, "rc-1")
		res1 := f.runLauncher([]string{"--run", "rc-1", f.commitID, "exit1"}, launcherOptions{})
		if res1.code != 1 || !strings.Contains(res1.stdout, "tag=v1\n") {
			t.Errorf("decide exit 1 = %v, want exit 1 with stdout", res1)
		}
		verifyWarm()
		// Both exit 3 (non-2 exit code that would spoof a build failure if not
		// normalized) and panic must normalize to exit 2 with the observable
		// abnormal-exit diagnostic prefix on stderr line 1.
		for _, tc := range []struct {
			arg  string
			want string
		}{
			{"exit3", "decide-launcher: decide exited abnormally (3)"},
			{"panic", "decide-launcher: decide exited abnormally (2)"},
		} {
			res := f.runLauncher([]string{"--run", "rc-1", f.commitID, tc.arg}, launcherOptions{})
			if res.code != 2 || firstLine(res.stderr) != tc.want {
				t.Errorf("decide %s = %v, want exit 2 and stderr line 1 %q", tc.arg, res, tc.want)
			}
		}
	})

	t.Run("SIGTERM during build exits 2 and cleans up temp dir", func(t *testing.T) {
		t.Parallel()
		f := newTinyDecideFixture(t, "v1")
		fakeBin := t.TempDir()
		startedFile := filepath.Join(t.TempDir(), "started")
		fakeGo := filepath.Join(fakeBin, "go")
		script := fmt.Sprintf("#!/bin/sh\necho started > %q\nexec sleep 60\n", startedFile)
		if err := os.WriteFile(fakeGo, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		abs, err := filepath.Abs(decideLauncherPath)
		if err != nil {
			t.Fatal(err)
		}
		bashPath, err := exec.LookPath("bash")
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(bashPath, abs, "--run", "term-1", f.commitID, "probe") //nolint:gosec // runs repository launcher script under test
		cmd.Dir = f.repo
		cmd.Env = []string{
			"PATH=" + fakeBin + ":" + os.Getenv("PATH"),
			"HOME=" + f.home,
			"TMPDIR=" + f.tmp,
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_TERMINAL_PROMPT=0",
			"LC_ALL=C",
		}
		if err := cmd.Start(); err != nil {
			t.Fatalf("start launcher: %v", err)
		}
		waitDone := make(chan struct{})
		var waitErr error
		go func() {
			waitErr = cmd.Wait()
			close(waitDone)
		}()
		t.Cleanup(func() {
			select {
			case <-waitDone:
			default:
				_ = cmd.Process.Kill()
				<-waitDone
			}
		})

		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(startedFile); err == nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if _, err := os.Stat(startedFile); err != nil {
			t.Fatalf("fake go never started within timeout: %v", err)
		}
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatalf("send SIGTERM: %v", err)
		}
		select {
		case <-waitDone:
		case <-time.After(10 * time.Second):
			t.Fatal("launcher did not exit after SIGTERM")
		}
		exitErr, ok := errors.AsType[*exec.ExitError](waitErr)
		if !ok || exitErr.ExitCode() != 2 {
			t.Errorf("launcher after SIGTERM waitErr = %v, want exit code 2", waitErr)
		}
		assertNoLauncherTempDirLeft(t, f.tmp)
	})
}

func TestDecideLauncherBash32(t *testing.T) {
	t.Parallel()
	for _, b := range scriptBashes(t) {
		t.Run(b.name, func(t *testing.T) {
			t.Parallel()
			f := newTinyDecideFixture(t, "bash32-v1")
			var verifyWarm func()
			if b.name == "path-bash" {
				verifyWarm = seedWarmLauncherCache(t, f.tmp, "bash32-run")
			}
			res := f.runLauncher([]string{"--run", "bash32-run", f.commitID, "probe"}, launcherOptions{bash: b.path})
			if res.code != 0 || res.stderr != "" || !strings.Contains(res.stdout, "tag=bash32-v1\n") {
				t.Errorf("%s (%s): got %v, want exit 0 tag=bash32-v1", b.name, b.path, res)
			}
			if verifyWarm != nil {
				verifyWarm()
			}
		})
	}
}
