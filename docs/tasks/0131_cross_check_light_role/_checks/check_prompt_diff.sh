#!/usr/bin/env bash
# check_prompt_diff.sh checks that the "## The prompt" section of
# .claude/commands/_lib/cross-check-review.md at COMMIT differs from the
# section at the merge-base of origin/main and COMMIT only by added lines,
# and prints the added lines.
#
# Usage: bash check_prompt_diff.sh <COMMIT>
#
# Checks:
#   section-present  each of the two commits has exactly one "## The prompt"
#                    heading line
#   additions-only   the section's diff has no removed line
# Exit 0 when both pass, 1 when a check fails or anything cannot be read.
set -u -o pipefail

doc=.claude/commands/_lib/cross-check-review.md
fail() {
	printf 'FAIL %s\n' "$1"
	exit 1
}

[ $# -eq 1 ] || fail "usage: check_prompt_diff.sh <COMMIT>"
commit=$(git rev-parse --verify "$1^{commit}") || fail "cannot resolve the commit"
base=$(git merge-base refs/remotes/origin/main "$commit") || fail "cannot compute the merge-base"

tmp=$(mktemp -d "${TMPDIR:-/tmp}/check-prompt-diff.XXXXXX") || fail "cannot make a temporary directory"
trap 'rm -rf "$tmp"' EXIT

# section writes the section of the document at $1 to $2: from the
# "## The prompt" line to the line before the next "## " heading.
section() {
	git show "$1:$doc" >"$tmp/doc" || fail "cannot read $doc at $1"
	n=$(grep -c '^## The prompt$' "$tmp/doc")
	[ "$n" = 1 ] || fail "section-present: $n \"## The prompt\" headings at $1"
	awk '/^## The prompt$/ { p = 1; print; next } p && /^## / { exit } p' "$tmp/doc" >"$2" ||
		fail "cannot extract the section at $1"
}

section "$base" "$tmp/base"
section "$commit" "$tmp/head"
echo "OK section-present"

diff "$tmp/base" "$tmp/head" >"$tmp/diff"
status=$?
[ "$status" -le 1 ] || fail "diff failed"
grep -q '^<' "$tmp/diff"
status=$?
[ "$status" -le 1 ] || fail "cannot read the diff"
if [ "$status" -eq 0 ]; then
	echo "FAIL additions-only: removed lines:"
	grep '^<' "$tmp/diff" | cat -v
	exit 1
fi
echo "OK additions-only (base $base, commit $commit)"
echo "Added lines:"
sed -n 's/^> \{0,1\}//p' "$tmp/diff" | cat -v
