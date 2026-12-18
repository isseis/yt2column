#!/bin/sh
# Checks, on the diff from the merge-base of <upstream> and <commit> to
# <commit>, that the fixprguard protocol number and the expectations of the
# existing pr-state and main tests are unchanged.
#
#   protocol-unchanged  internal/fixprguard/types.go: no removed or added
#                       line declares "const Protocol".
#   tests-unchanged     cmd/fixprguard/pr_state_test.go and main_test.go:
#                       in each hunk, every removed line matches, in order,
#                       an added line of the same hunk once its leading and
#                       trailing blanks are dropped (realignment only).
#
# Besides the checks it lists, for the review to read, the hunks of those two
# test files that add lines inside a function the merge-base has, and the
# hunks that add a TestMain or init function.
#
# Usage, after git fetch origin main:
#
#	docs/tasks/0161_runpr_wait/_checks/ac30_32_diff.sh origin/main HEAD
#
# Exit codes: 0 both checks pass; 1 a check failed; 2 the arguments or the
# repository are unusable. make test and CI do not run it.
set -eu

if [ "$#" -ne 2 ]; then
	echo "usage: $0 <upstream> <commit>" >&2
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
# A compared commit the upstream already holds has no diff to check.
if [ "$base" = "$commit" ]; then
	echo "the compared commit is the merge-base" >&2
	exit 2
fi
echo "merge-base: $base"
echo "compared: $commit"

diff0() {
	# --text: a diff attribute must not turn the hunks into "Binary files
	# differ", which would leave nothing to check.
	git -C "$root" diff --text --no-color --no-ext-diff --no-textconv -U0 "$base" "$commit" -- "$1"
}

status=0

out=$(diff0 internal/fixprguard/types.go) || exit 2
if printf '%s\n' "$out" | grep -Eq '^[-+][[:space:]]*const[[:space:]]+Protocol([^[:alnum:]_]|$)'; then
	echo "protocol-unchanged: FAIL"
	status=1
else
	echo "protocol-unchanged: PASS"
fi

tests_status=0
for file in cmd/fixprguard/pr_state_test.go cmd/fixprguard/main_test.go; do
	out=$(diff0 "$file") || exit 2
	git -C "$root" cat-file -e "$base:$file" || exit 2
	# The function ranges of the merge-base's file: a line starting "func "
	# opens one and the next line that is exactly "}" closes it.
	ranges=$(git -C "$root" show "$base:$file" | awk '
		/^func / { start = NR }
		/^}$/ && start { printf "%d %d ", start, NR; start = 0 }') || exit 2
	result=$(printf '%s\n' "$out" | awk -v file="$file" -v ranges="$ranges" '
		function trim(s) { sub(/^[ \t]+/, "", s); sub(/[ \t]+$/, "", s); return s }
		function finish(   i, j, matched) {
			if (hunk == "") return
			j = 1
			for (i = 1; i <= nrem; i++) {
				matched = 0
				for (; j <= nadd; j++) if (add[j] == rem[i]) { matched = 1; j++; break }
				if (!matched) { print "changed: " file " " hunk; failed = 1; break }
			}
			if (nadd > 0 && infunc(oldstart)) print "added-in-function: " file " " hunk
			if (newfunc) print "added-TestMain-or-init: " file " " hunk
		}
		function infunc(line,   n, k, r) {
			n = split(ranges, r, " ")
			for (k = 1; k + 1 <= n; k += 2) if (line >= r[k] + 0 && line < r[k + 1] + 0) return 1
			return 0
		}
		/^@@ / {
			finish()
			hunk = $2 " " $3; nrem = 0; nadd = 0; newfunc = 0
			split(substr($2, 2), o, ",")
			oldstart = o[1] + 0
			next
		}
		hunk != "" && /^-/ { rem[++nrem] = trim(substr($0, 2)); next }
		hunk != "" && /^\+/ {
			add[++nadd] = trim(substr($0, 2))
			if ($0 ~ /^\+func (TestMain|init)\(/) newfunc = 1
			next
		}
		END { finish(); exit failed }') || tests_status=1
	if [ -n "$result" ]; then
		printf '%s\n' "$result"
	fi
done
if [ "$tests_status" -ne 0 ]; then
	echo "tests-unchanged: FAIL"
	status=1
else
	echo "tests-unchanged: PASS"
fi
exit "$status"
