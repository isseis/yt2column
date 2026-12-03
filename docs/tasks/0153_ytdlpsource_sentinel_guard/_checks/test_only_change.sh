#!/bin/sh
# Temporary diff verification for the ytdlpsource sentinel guard task.
# Usage: test_only_change.sh <merge-base> <head>
# It may be run from any directory inside the repository: the paths below are
# relative to the repository root, and the script moves to the root itself.
set -eu
LC_ALL=C
export LC_ALL

fail() {
	printf 'FAIL: %s\n' "$*" >&2
	exit 1
}

# show prints a value written by git with control characters made visible.
show() {
	printf '%s' "$1" | cat -v
}

[ "$#" -eq 2 ] || fail "usage: test_only_change.sh <merge-base> <head>"
base=$1
head=$2

if ! root=$(git rev-parse --show-toplevel 2>/dev/null); then
	fail "not inside a git repository"
fi
cd "$root" || fail "cannot enter $root"

work=$(mktemp -d "${TMPDIR:-/tmp}/test-only-change.XXXXXX") || fail "mktemp failed"
trap 'rm -rf "$work"' EXIT HUP INT TERM

# Check 1: every changed file is a _test.go file, a file whose first line is
# exactly "//go:build test" at the head (and at the base when the file is
# there too), or under docs/. A deleted or unreadable file fails. Renames are
# not detected, so a rename shows as a deletion and fails.
if ! git diff --no-renames --no-ext-diff --no-textconv --no-color \
	--name-only --diff-filter=d "$base" "$head" > "$work/changed"; then
	fail "cannot read the diff"
fi
if ! git diff --no-renames --no-ext-diff --no-textconv --no-color \
	--name-only --diff-filter=D "$base" "$head" > "$work/deleted-files"; then
	fail "cannot read the deleted files"
fi
if [ -s "$work/deleted-files" ]; then
	fail "the diff deletes files: $(show "$(cat "$work/deleted-files")")"
fi
while IFS= read -r path; do
	[ -n "$path" ] || continue
	case $path in
	*_test.go|docs/*) continue ;;
	esac
	if ! content=$(git show "$head:$path" 2>/dev/null); then
		fail "cannot read $(show "$path") at $head"
	fi
	first=$(printf '%s\n' "$content" | head -n 1)
	if [ "$first" != '//go:build test' ]; then
		fail "$(show "$path") is not a _test.go file, a file whose first line is //go:build test, or under docs/"
	fi
	if git cat-file -e "$base:$path" 2>/dev/null; then
		if ! content=$(git show "$base:$path" 2>/dev/null); then
			fail "cannot read $(show "$path") at $base"
		fi
		first=$(printf '%s\n' "$content" | head -n 1)
		if [ "$first" != '//go:build test' ]; then
			fail "$(show "$path") has //go:build test at $head but not at $base"
		fi
	fi
done < "$work/changed"
echo "OK: changed files are _test.go files, test-only files, or docs/"

# Check 2: the transcript guard keeps its six expected names and its failure
# message, and the head file is exactly the base file with the shared-helper
# replacement applied: an unrelated addition or deletion fails too. The base
# file's lines 23-30 hold the expected list and line 43 the message; none of
# them may be a deleted line of the diff.
guard=internal/transcript/sentinel_test.go
if ! git show "$base:$guard" > "$work/guard-base" 2>/dev/null; then
	fail "cannot read $guard at $base"
fi
sed -n '23,30p;43p' "$work/guard-base" > "$work/kept"
if ! sed -n '1p' "$work/kept" | grep -q 'want := \[\]string{'; then
	fail "$guard at $base does not hold the expected list at line 23"
fi
if ! sed -n '8p' "$work/kept" | grep -q '}'; then
	fail "$guard at $base does not end the expected list at line 30"
fi
if ! sed -n '9p' "$work/kept" | grep -q 't\.Errorf('; then
	fail "$guard at $base does not hold the failure message at line 43"
fi
if ! git diff --no-renames --no-ext-diff --no-textconv --no-color -U0 \
	"$base" "$head" -- "$guard" > "$work/guard-diff"; then
	fail "cannot diff $guard"
fi
if ! awk '
BEGIN { n = split("23 24 25 26 27 28 29 30 43", keep, " "); found = 0 }
/^@@ / {
	spec = substr($2, 2)
	count = 1
	if (index(spec, ",") > 0) {
		split(spec, parts, ",")
		spec = parts[1]
		count = parts[2] + 0
	}
	start = spec + 0
	for (i = 1; i <= n; i++) {
		if (keep[i] + 0 >= start && keep[i] + 0 <= start + count - 1) {
			printf "line %s is deleted\n", keep[i]
			found = 1
		}
	}
}
END { exit (found ? 1 : 0) }
' "$work/guard-diff"; then
	fail "$guard deletes or rewrites one of the lines it must keep"
fi
cat > "$work/guard-expected" <<'EOF'
//go:build test

package transcript

import (
	"slices"
	"testing"

	"github.com/isseis/yt2column/internal/sentineltestutil"
)

// TestExportedSentinelErrorsUnchanged fixes the exported sentinel errors of the
// package. A new sentinel changes the error contract that callers branch on
// with errors.Is, so adding one must revisit the callers and this guard.
func TestExportedSentinelErrorsUnchanged(t *testing.T) {
	want := []string{
		"ErrCopiedTranscriptFormat",
		"ErrInvalidVideoURL",
		"ErrNoSubtitles",
		"ErrParseInfo",
		"ErrParseSubtitles",
		"ErrYtDlpExec",
	}
	if got := sentineltestutil.ExportedErrNames(t, "."); !slices.Equal(got, want) {
		t.Errorf("exported sentinel errors = %v, want %v; a new sentinel changes the error contract callers branch on, so revisit the callers and this guard", got, want)
	}
}
EOF
if ! git show "$head:$guard" > "$work/guard-head" 2>/dev/null; then
	fail "cannot read $guard at $head"
fi
if ! cmp -s "$work/guard-expected" "$work/guard-head"; then
	fail "$guard is not the expected post-change file: the diff must be limited to the shared-helper replacement and the removals"
fi
echo "OK: the transcript guard keeps its expected names and failure message and changed only as expected"

# Check 3: both guards take the names from internal/sentineltestutil and do not
# scan or parse the package themselves (no go/ast and no go/parser import).
for file in internal/transcript/sentinel_test.go internal/ytdlpsource/sentinel_test.go; do
	if ! content=$(git show "$head:$file" 2>/dev/null); then
		fail "cannot read $(show "$file") at $head"
	fi
	if ! printf '%s\n' "$content" | grep -Fq '"github.com/isseis/yt2column/internal/sentineltestutil"'; then
		fail "$(show "$file") does not import internal/sentineltestutil"
	fi
	if printf '%s\n' "$content" | grep -Eq '^[[:space:]]*([^"[:space:]]+[[:space:]]+)?"(go/ast|go/parser)"([[:space:]]*(//.*|/\*.*\*/))*[[:space:]]*$'; then
		fail "$(show "$file") imports go/ast or go/parser"
	fi
done
echo "OK: both guards use internal/sentineltestutil and import neither go/ast nor go/parser"
