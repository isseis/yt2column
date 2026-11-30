#!/bin/sh
# Checks, between two commits, that PR-3 of task 0137 removed the three
# decision scripts and left no procedure that extracts or runs them:
#
#   deleted-scripts-diff      the three scripts exist at <merge-base>, the
#                             diff deletes each, and <compared-commit> has none
#   no-residual-script-calls  no file under .claude/commands/ at
#                             <compared-commit> names any of the three scripts
#   no-other-decision-shell   the only shell script under
#                             .claude/commands/_lib/ at <compared-commit> is
#                             decide-launcher.sh
#
# Usage: sh check-migration-diff.sh <merge-base> <compared-commit>
#
# This is a temporary script: /runplan runs it by hand before the PR is
# created, and make test and CI do not run it. It prints one line per check
# and exits 1 when any check fails.

set -eu

[ "$#" -eq 2 ] || {
	printf 'usage: %s <merge-base> <compared-commit>\n' "$0" >&2
	exit 2
}
cd "$(git rev-parse --show-toplevel)"
base=$(git rev-parse --verify "$1^{commit}")
head=$(git rev-parse --verify "$2^{commit}")
printf 'merge-base %s\ncompared   %s\n' "$base" "$head"

lib=.claude/commands/_lib
scripts="review-records.sh high-review-decision.sh adr-correction-candidates.sh"
failed=0

result() {
	if [ "$2" = ok ]; then
		printf 'PASS %s\n' "$1"
	else
		printf 'FAIL %s: %s\n' "$1" "$2"
		failed=1
	fi
}

problem=ok
for name in $scripts; do
	if ! git cat-file -e "$base:$lib/$name" 2>/dev/null; then
		problem="$lib/$name is not at the merge-base"
	elif [ "$(git diff --no-renames --name-status "$base" "$head" -- "$lib/$name")" != "D	$lib/$name" ]; then
		problem="the diff does not delete $lib/$name"
	elif git cat-file -e "$head:$lib/$name" 2>/dev/null; then
		problem="$lib/$name is at the compared commit"
	fi
done
result deleted-scripts-diff "$problem"

problem=ok
for name in $scripts; do
	status=0
	hits=$(git grep -n -F -e "$name" "$head" -- .claude/commands) || status=$?
	case $status in
	0) problem="$name is named: $(printf '%s' "$hits" | tr '\n' ' ')" ;;
	1) ;;
	*) problem="git grep for $name failed with exit status $status" ;;
	esac
done
result no-residual-script-calls "$problem"

shells=$(git ls-tree --name-only "$head" -- "$lib/" | grep '\.sh$' || true)
if [ "$shells" = "$lib/decide-launcher.sh" ]; then
	result no-other-decision-shell ok
else
	result no-other-decision-shell "the shell scripts are: $(printf '%s' "$shells" | tr '\n' ' ')"
fi

exit "$failed"
