#!/usr/bin/env bash
# Temporary script of task 0141: verify between BASE and HEAD that Makefile and
# .github/workflows/ are unchanged, no tool's const Protocol line changed, and
# output the diff hunks of tests that exercise decide's contract.
#
# Usage:
#   unchanged.sh BASE HEAD
set -euo pipefail

fail() { echo "unchanged: FAIL: $*" >&2; exit 1; }

[ "$#" -eq 2 ] || fail "usage: unchanged.sh BASE HEAD"
base_ref=$1 head_ref=$2

root=$(git rev-parse --show-toplevel) || fail "not in a git work tree"
cd "$root"

base_oid=$(git --no-replace-objects rev-parse --verify "${base_ref}^{commit}") || fail "cannot resolve BASE commit: $base_ref"
head_oid=$(git --no-replace-objects rev-parse --verify "${head_ref}^{commit}") || fail "cannot resolve HEAD commit: $head_ref"

echo "base: $base_oid"
echo "head: $head_oid"

# 1. Makefile and .github/workflows/ must have no diff.
mc_diff=$(git --no-replace-objects diff --no-ext-diff --no-textconv --no-renames --name-only "$base_oid" "$head_oid" -- Makefile .github/workflows) ||
	fail "git diff failed for Makefile/.github/workflows"
if [ -n "$mc_diff" ]; then
	echo "changed Makefile or .github/workflows paths:" >&2
	printf '%s\n' "$mc_diff" >&2
	fail "Makefile or .github/workflows/ changed"
fi
echo "makefile_and_workflows: unchanged"

# 2. No tool's const Protocol declaration may change.
protocol_lines() {
	local oid=$1
	local out rc=0
	out=$(git --no-replace-objects grep --no-color -E '^[[:space:]]*const[[:space:]]+Protocol[[:space:]]*=' "$oid" -- 'internal/*/*.go' ':!internal/*/*_test.go') || rc=$?
	if [ "$rc" -gt 1 ]; then
		fail "git grep failed for const Protocol at $oid (exit $rc)"
	fi
	[ -n "$out" ] || fail "no const Protocol declarations found at $oid"
	# Strip leading "<oid>:" so BASE and HEAD compare on path:declaration.
	printf '%s\n' "$out" | sed "s|^${oid}:||" | sort
}

tmp=$(mktemp -d "${TMPDIR:-/tmp}/unchanged-0141.XXXXXX")
trap 'rm -rf "$tmp"' EXIT

protocol_lines "$base_oid" >"$tmp/proto-base.txt"
protocol_lines "$head_oid" >"$tmp/proto-head.txt"
if ! diff -u "$tmp/proto-base.txt" "$tmp/proto-head.txt" >"$tmp/proto.diff"; then
	cat "$tmp/proto.diff" >&2
	fail "const Protocol declarations changed"
fi
echo "const_protocol: unchanged ($(wc -l <"$tmp/proto-base.txt" | tr -d ' ') declarations)"

# 3. Collect decide contract test files as the union across BASE and HEAD.
decide_test_files() {
	local oid=$1
	local ls_out rc=0
	ls_out=$(git --no-replace-objects ls-tree -r --name-only "$oid" -- internal/decide) ||
		fail "git ls-tree failed for internal/decide at $oid"
	if [ -n "$ls_out" ]; then
		printf '%s\n' "$ls_out" | grep '_test\.go$' || true
	fi
	rc=0
	local matched
	matched=$(git --no-replace-objects grep --no-color -lE 'decide\.Run|runDecideTool|decide-launcher' "$oid" -- 'internal/devscripts/*_test.go') || rc=$?
	if [ "$rc" -gt 1 ]; then
		fail "git grep failed for internal/devscripts at $oid (exit $rc)"
	fi
	if [ -n "$matched" ]; then
		printf '%s\n' "$matched" | sed "s|^${oid}:||"
	fi
}

{
	decide_test_files "$base_oid"
	decide_test_files "$head_oid"
} | sort -u >"$tmp/decide-files.txt"

[ -s "$tmp/decide-files.txt" ] || fail "no decide contract test files found"

mapfile -t targets <"$tmp/decide-files.txt"
echo "decide_test_files (${#targets[@]}):"
printf '  %s\n' "${targets[@]}"

echo "== decide test diff hunks =="
hunks=$(git --no-replace-objects diff --no-color --no-ext-diff --no-textconv --no-renames "$base_oid" "$head_oid" -- "${targets[@]}") ||
	fail "git diff failed for decide test files"
if [ -z "$hunks" ]; then
	echo "(no diff)"
else
	printf '%s\n' "$hunks"
fi

echo "unchanged: PASS"
