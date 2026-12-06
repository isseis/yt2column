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
	local head sym st wt_diff idx_diff
	head=$(git -C "$root" rev-parse HEAD) || fail "git rev-parse HEAD failed"
	sym=$(git -C "$root" symbolic-ref --quiet HEAD || echo "(detached)")
	st=$(git -C "$root" status --porcelain) || fail "git status failed"
	wt_diff=$(git -C "$root" --no-replace-objects diff --no-color --no-ext-diff --no-textconv | shasum -a 256) || fail "git diff failed"
	idx_diff=$(git -C "$root" --no-replace-objects diff --cached --no-color --no-ext-diff --no-textconv | shasum -a 256) || fail "git diff --cached failed"
	printf 'HEAD=%s\nSYM=%s\nWTDIFF=%s\nIDXDIFF=%s\nSTATUS:\n%s\n' "$head" "$sym" "$wt_diff" "$idx_diff" "$st"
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
pkg_out=$(cd "$tmp/base" && go list -tags test "${pkgs[@]}") || fail "go list failed on BASE"
[ -n "$pkg_out" ] || fail "no packages resolved"
mapfile -t resolved_pkgs <<<"$pkg_out"

run_traced() {
	local label=$1 dir=$2 log_file=$3 run_tmp=$4
	local run_wrap="$tmp/wrap-$label"
	mkdir -p "$run_tmp" "$run_wrap"
	: >"$log_file"
	# Bake all paths into the wrapper script so tests that scrub their child
	# environment (e.g. env -i PATH=...) still pass every flag to cmdtrace.
	cat >"$run_wrap/git" <<EOF
#!/bin/sh
exec "$tmp/cmdtrace" wrap \
	-log "$log_file" \
	-real-git "$real_git" \
	-real-gh "$real_gh" \
	-root "$dir" \
	-tmpdir "$run_tmp" \
	-path "$PATH" \
	-tool git -- "\$@"
EOF
	chmod +x "$run_wrap/git"
	if [ -n "$real_gh" ]; then
		cat >"$run_wrap/gh" <<EOF
#!/bin/sh
exec "$tmp/cmdtrace" wrap \
	-log "$log_file" \
	-real-git "$real_git" \
	-real-gh "$real_gh" \
	-root "$dir" \
	-tmpdir "$run_tmp" \
	-path "$PATH" \
	-tool gh -- "\$@"
EOF
		chmod +x "$run_wrap/gh"
	fi
	local p funcs_out
	for p in "${resolved_pkgs[@]}"; do
		funcs_out=$(awk -F'\t' -v p="$p" '$1==p {print $4}' "$tmp/base-list.tsv" | sort -u)
		[ -n "$funcs_out" ] || continue
		mapfile -t funcs <<<"$funcs_out"
		local re
		re="^($(printf '%s\n' "${funcs[@]}" | paste -sd'|' -))\$"
		local rc=0
		(
			cd "$dir"
			TMPDIR="$run_tmp" \
				PATH="$run_wrap:$PATH" \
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

snap_after=$(worktree_snapshot)
[ "$snap_before" = "$snap_after" ] || fail "work tree state changed during cmdtrace.sh run"

echo "base: $base_oid"
echo "after: $after_oid"
echo "packages: ${resolved_pkgs[*]}"
"$tmp/cmdtrace" compare "$tmp/base1.jsonl" "$tmp/base2.jsonl" "$tmp/after.jsonl"
