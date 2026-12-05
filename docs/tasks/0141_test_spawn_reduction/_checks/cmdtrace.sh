#!/usr/bin/env bash
# Temporary script of task 0141: compare write/network commands and resulting
# git repository state between BASE (run twice) and AFTER (run once), using
# temporary --shared clones outside the work tree (02_architecture.md, 3.4.4).
#
# Usage:
#   cmdtrace.sh BASE AFTER PKG [PKG...]
#
# Only top-level test functions present at BASE are run in BASE and AFTER.
set -euo pipefail

fail() { echo "cmdtrace: FAIL: $*" >&2; exit 1; }

[ "$#" -ge 3 ] || fail "usage: cmdtrace.sh BASE AFTER PKG [PKG...]"
base_ref=$1 after_ref=$2
shift 2
pkgs=("$@")

here=$(cd "$(dirname "$0")" && pwd -P)
root=$(git rev-parse --show-toplevel) || fail "not in a git work tree"
root=$(cd "$root" && pwd -P)

worktree_snapshot() {
	local head sym st
	head=$(git -C "$root" rev-parse HEAD) || fail "git rev-parse HEAD failed"
	sym=$(git -C "$root" symbolic-ref --quiet HEAD || echo "(detached)")
	st=$(git -C "$root" status --porcelain) || fail "git status failed"
	printf 'HEAD=%s\nSYM=%s\nSTATUS:\n%s\n' "$head" "$sym" "$st"
}

snap_before=$(worktree_snapshot)

base_oid=$(git -C "$root" --no-replace-objects rev-parse --verify "${base_ref}^{commit}") ||
	fail "cannot resolve BASE commit: $base_ref"
after_oid=$(git -C "$root" --no-replace-objects rev-parse --verify "${after_ref}^{commit}") ||
	fail "cannot resolve AFTER commit: $after_ref"

real_git=$(command -v git) || fail "git not found on PATH"
real_gh=$(command -v gh || true)

tmp=$(mktemp -d "${TMPDIR:-/tmp}/cmdtrace-0141.XXXXXX")
tmp=$(cd "$tmp" && pwd -P)
cleanup() { rm -rf "$tmp"; }
trap cleanup EXIT

# Build cmdtrace.go once so the wrapper runs without per-call go run overhead.
go build -o "$tmp/cmdtrace" "$here/cmdtrace.go" || fail "building cmdtrace.go failed"

mkdir -p "$tmp/wrap"
cat >"$tmp/wrap/git" <<EOF
#!/bin/sh
exec "$tmp/cmdtrace" wrap \
	-log "\$CMDTRACE_LOG" \
	-real-git "\$CMDTRACE_REAL_GIT" \
	-real-gh "\$CMDTRACE_REAL_GH" \
	-root "\$CMDTRACE_ROOT" \
	-tmpdir "\$CMDTRACE_TMPDIR" \
	-path "\$CMDTRACE_REAL_PATH" \
	-tool git -- "\$@"
EOF
chmod +x "$tmp/wrap/git"

if [ -n "$real_gh" ]; then
	cat >"$tmp/wrap/gh" <<EOF
#!/bin/sh
exec "$tmp/cmdtrace" wrap \
	-log "\$CMDTRACE_LOG" \
	-real-git "\$CMDTRACE_REAL_GIT" \
	-real-gh "\$CMDTRACE_REAL_GH" \
	-root "\$CMDTRACE_ROOT" \
	-tmpdir "\$CMDTRACE_TMPDIR" \
	-path "\$CMDTRACE_REAL_PATH" \
	-tool gh -- "\$@"
EOF
	chmod +x "$tmp/wrap/gh"
fi

make_checkout() {
	local oid=$1 dir=$2
	git -c core.logAllRefUpdates=false clone -q --shared --no-checkout -- "$root" "$dir" ||
		fail "git clone --shared failed for $oid"
	git -C "$dir" -c core.logAllRefUpdates=false -c core.hooksPath=/dev/null checkout -q --detach "$oid" ||
		fail "git checkout failed for $oid"
}

make_checkout "$base_oid" "$tmp/base"
make_checkout "$after_oid" "$tmp/after"

# Collect top-level test functions per package from BASE.
(cd "$tmp/base" && go run "$here/listtests.go") >"$tmp/base-list.tsv" || fail "listtests failed on BASE"

# Resolve input package specs to import paths using BASE's go list.
mapfile -t resolved_pkgs < <(cd "$tmp/base" && go list -tags test "${pkgs[@]}") || fail "go list failed on BASE"
[ "${#resolved_pkgs[@]}" -gt 0 ] || fail "no packages resolved"

run_traced() {
	local label=$1 dir=$2 log_file=$3 run_tmp=$4
	mkdir -p "$run_tmp"
	: >"$log_file"
	local p
	for p in "${resolved_pkgs[@]}"; do
		mapfile -t funcs < <(awk -F'\t' -v p="$p" '$1==p {print $4}' "$tmp/base-list.tsv" | sort -u)
		[ "${#funcs[@]}" -gt 0 ] || continue
		local re
		re="^($(printf '%s\n' "${funcs[@]}" | paste -sd'|' -))\$"
		local rc=0
		(
			cd "$dir"
			TMPDIR="$run_tmp" \
				PATH="$tmp/wrap:$PATH" \
				CMDTRACE_LOG="$log_file" \
				CMDTRACE_REAL_GIT="$real_git" \
				CMDTRACE_REAL_GH="$real_gh" \
				CMDTRACE_REAL_PATH="$PATH" \
				CMDTRACE_ROOT="$dir" \
				CMDTRACE_TMPDIR="$run_tmp" \
				go test -tags test -count=1 -run "$re" "$p"
		) >"$tmp/test-${label}.log" 2>&1 || rc=$?
		if [ "$rc" -ne 0 ]; then
			tail -n 30 "$tmp/test-${label}.log" >&2
			fail "go test failed for $label ($p, exit $rc)"
		fi
	done
}

run_traced "base1" "$tmp/base" "$tmp/base1.jsonl" "$tmp/tdir-base1"
run_traced "base2" "$tmp/base" "$tmp/base2.jsonl" "$tmp/tdir-base2"
run_traced "after" "$tmp/after" "$tmp/after.jsonl" "$tmp/tdir-after"

echo "base: $base_oid"
echo "after: $after_oid"
echo "packages: ${resolved_pkgs[*]}"
"$tmp/cmdtrace" compare "$tmp/base1.jsonl" "$tmp/base2.jsonl" "$tmp/after.jsonl"

snap_after=$(worktree_snapshot)
[ "$snap_before" = "$snap_after" ] || fail "work tree state changed during cmdtrace.sh run"
