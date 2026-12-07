#!/bin/sh
# section_diff.sh: diff fixed sections of four command documents between the
# merge base with origin/main and HEAD, for the diff verifications of
# AC-04 (runplan), AC-14 (fixpr), and AC-30 (escalation, recommendation).
#
# Each check takes its section from the line that matches its start pattern,
# which must occur exactly once, up to the line before its end, found after
# the start. It prints the diff of the two sections, made visible with
# cat -v. A check that cannot find its section, or whose diff exits with a
# status other than 0 (same) or 1 (different), prints no diff and fails.
# The recommendation check fails when its section differs.
#
# Usage: run from the work tree's top, with origin/main fetched:
#   sh docs/tasks/0151_local_cli_review_per_pr/_checks/section_diff.sh
# It reads git objects only and writes nothing but a temporary directory,
# which it removes.
set -u

base=$(git merge-base refs/remotes/origin/main HEAD) || { echo "section_diff: no merge base" >&2; exit 2; }
head=$(git rev-parse --verify 'HEAD^{commit}') || { echo "section_diff: no HEAD" >&2; exit 2; }
echo "base $base"
echo "head $head"

tmp=$(mktemp -d) || exit 2
trap 'rm -rf "$tmp"' EXIT

# extract REV PATH START END_KIND OUT: write the section to OUT.
# END_KIND is a pattern for "the first matching line after the start", or
# "indent2" for the first non-empty line indented two characters or fewer.
extract() {
	rev=$1 path=$2 start=$3 end=$4 out=$5
	git show "$rev:$path" > "$tmp/doc" || return 1
	n=$(grep -cE "$start" "$tmp/doc")
	[ "$n" = 1 ] || { echo "section_diff: $path at $rev: start pattern found $n times" >&2; return 1; }
	# The patterns go through the environment: awk -v would read their
	# backslashes as escapes.
	START=$start END_PATTERN=$end awk '
		BEGIN { start = ENVIRON["START"]; end = ENVIRON["END_PATTERN"] }
		found == 0 && $0 ~ start { found = 1; print; next }
		found == 1 {
			if (end == "indent2") {
				if ($0 != "" && $0 !~ /^   /) { closed = 1; exit }
			} else if ($0 ~ end) { closed = 1; exit }
			print
		}
		END { if (closed != 1) exit 1 }
	' "$tmp/doc" > "$out" || { echo "section_diff: $path at $rev: no end after the start" >&2; return 1; }
}

status=0
# check NAME PATH START END [must-match]
check() {
	name=$1 path=$2 start=$3 end=$4 same=${5:-}
	echo "== $name ($path)"
	if ! extract "$base" "$path" "$start" "$end" "$tmp/a" || ! extract "$head" "$path" "$start" "$end" "$tmp/b"; then
		echo "$name: FAIL (section not found)"
		status=1
		return
	fi
	rc=0
	diff -u "$tmp/a" "$tmp/b" > "$tmp/d" || rc=$?
	if [ "$rc" -eq 0 ]; then
		echo "$name: no difference"
	elif [ "$rc" -ne 1 ]; then
		# diff exits 1 for a difference and above 1 when it could not compare.
		echo "$name: FAIL (diff exited $rc)"
		status=1
		return
	else
		sed '1,2d' "$tmp/d" | cat -v
		if [ -n "$same" ]; then
			echo "$name: FAIL (the section differs)"
			status=1
			return
		fi
	fi
	echo "$name: OK"
}

check runplan .claude/commands/runplan.md '^7\. ' '^7\.7\. '
check fixpr .claude/commands/fixpr.md '^## Phase 4 — ' '^## '
check escalation .claude/commands/_lib/pr-review-escalation.md '^## Criteria$' '^## '
check recommendation .claude/commands/runpr.md '^  - \*\*The recommendation\.\*\*' indent2 same
exit $status
