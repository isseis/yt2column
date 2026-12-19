#!/bin/sh
# Gives the material for reading whether the diff of .claude/commands/runpr.md,
# from the merge-base of <upstream> and <commit> to <commit>, is limited to
# what the switch to fixprguard wait may change.
#
#   removed-calls  the removed lines that are fixprguard calls (after the
#                  leading blanks and ">" of a line) are exactly the three
#                  lines named by their merge-base line numbers, which must
#                  be the pr-state calls of the three waits: two reading
#                  mentions and review-state, one reading ci-checks with
#                  --head.
#   added-calls    the added lines that are fixprguard calls are all
#                  fixprguard wait calls.
#
# Besides the checks it prints, for the review to read, the range of every
# hunk that changes a line neither check covers.
#
# Usage, after git fetch origin main, with the merge-base line numbers of the
# three pr-state calls the waits replaced:
#
#	docs/tasks/0161_runpr_wait/_checks/ac26_diff.sh origin/main HEAD 627 823 1763
#
# Exit codes: 0 both checks pass; 1 a check failed; 2 the arguments or the
# repository are unusable, or a named line is not such a pr-state call.
# make test and CI do not run it.
set -eu

if [ "$#" -ne 5 ]; then
	echo "usage: $0 <upstream> <commit> <line> <line> <line>" >&2
	exit 2
fi
root=$(git rev-parse --show-toplevel) || exit 2
upstream=$(git -C "$root" rev-parse --verify --quiet "$1^{commit}") || {
	echo "not a commit: $1" >&2
	exit 2
}
commit=$(git -C "$root" rev-parse --verify --quiet "$2^{commit}") || {
	echo "not a commit: $2" >&2
	exit 2
}
base=$(git -C "$root" merge-base "$upstream" "$commit") || exit 2
if [ "$base" = "$commit" ]; then
	echo "the compared commit is the merge-base" >&2
	exit 2
fi
shift 2
file=.claude/commands/runpr.md
echo "merge-base: $base"
echo "compared: $commit"
echo "lines: $*"

old=$(git -C "$root" show "$base:$file") || exit 2
# The three named lines are distinct, and each must be a pr-state call of a
# wait: its sorted --read items, with --head appended when given, are
# mentions+review-state twice and ci-checks+--head once.
kinds=$(printf '%s\n' "$old" | awk -v lines="$*" '
	BEGIN { n = split(lines, want, " "); for (i = 1; i <= n; i++) { if (want[i] !~ /^[1-9][0-9]*$/ || (want[i] in seen)) bad = 1; seen[want[i]] = 1 } }
	{ for (i = 1; i <= n; i++) if (NR == want[i]) text[i] = $0 }
	END {
		if (bad) { print "bad"; exit }
		for (i = 1; i <= n; i++) {
			s = text[i]; sub(/^[ \t>]+/, "", s)
			k = split(s, f, /[ \t]+/)
			if (f[1] != "fixprguard" || f[2] != "pr-state") { print "bad"; exit }
			reads = ""; head = 0; m = 0
			for (j = 1; j <= k; j++) {
				if (f[j] == "--read") r[++m] = f[j + 1]
				if (f[j] == "--head") head = 1
			}
			# sort the few items in place
			for (a = 1; a <= m; a++) for (b = a + 1; b <= m; b++) if (r[b] < r[a]) { t = r[a]; r[a] = r[b]; r[b] = t }
			for (a = 1; a <= m; a++) reads = reads (a > 1 ? "+" : "") r[a]
			if (head) reads = reads "+--head"
			print reads
		}
	}' | sort | tr '\n' ' ')
if [ "$kinds" != "ci-checks+--head mentions+review-state mentions+review-state " ]; then
	echo "the named lines are not the three pr-state calls of the waits: $kinds" >&2
	exit 2
fi

# --text: a diff attribute must not turn the hunks into "Binary files differ".
out=$(git -C "$root" diff --text --no-color --no-ext-diff --no-textconv -U0 "$base" "$commit" -- "$file") || exit 2
printf '%s\n' "$out" | awk -v lines="$*" '
	BEGIN { n = split(lines, want, " "); for (i = 1; i <= n; i++) named[want[i]] = 1 }
	function call(s) { sub(/^[ \t>]+/, "", s); return s ~ /^fixprguard / }
	function finish() { if (hunk != "" && other) print "other-hunk: " hunk }
	/^@@ / {
		finish()
		split($2, o, ","); split($3, a, ",")
		oldn = substr(o[1], 2) + 0; hunk = $2 " " $3; other = 0
		next
	}
	hunk == "" { next }
	/^-/ {
		s = substr($0, 2)
		if (call(s)) {
			if (oldn in named) removed[oldn] = 1
			else { print "removed-call: -" oldn; fail_r = 1 }
		} else other = 1
		oldn++
		next
	}
	/^\+/ {
		s = substr($0, 2)
		if (call(s)) {
			sub(/^[ \t>]+/, "", s)
			if (s !~ /^fixprguard wait /) { print "added-call: " hunk; fail_a = 1 }
		} else other = 1
		next
	}
	END {
		finish()
		for (l in named) if (!(l in removed)) { print "not-removed: -" l; fail_r = 1 }
		print "removed-calls: " (fail_r ? "FAIL" : "PASS")
		print "added-calls: " (fail_a ? "FAIL" : "PASS")
		exit (fail_r || fail_a) ? 1 : 0
	}'
