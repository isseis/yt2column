#!/usr/bin/env bash
# Checks that the diff of runpr.md and fixpr.md between the merge-base with
# origin/main and HEAD removes only calls of the six standalone state reads
# and adds only pr-state calls, then prints every other changed line by hunk
# for the PR review to read. Run it from the repository root after
# `git fetch origin main`; the optional argument names the commit to compare
# in place of HEAD (the breakage check passes a commit no ref points to).
set -euo pipefail

paths=(.claude/commands/runpr.md .claude/commands/fixpr.md)
target=${1:-HEAD}
base=$(git merge-base origin/main "$target")
head=$(git rev-parse --verify "$target^{commit}")
echo "merge-base: $base"
echo "compared:   $head"

diff=$(git diff --no-color --no-ext-diff -U0 "$base" "$head" -- "${paths[@]}")
if [ -z "$diff" ]; then
  echo "FAIL: empty diff"
  exit 1
fi

# A call line: the diff marker, then optional spaces and '>' quoting, then
# "fixprguard ".
call='^[-+][[:space:]>]*fixprguard '
removed=$(printf '%s\n' "$diff" | grep -E "$call" | grep -E '^-' || true)
added=$(printf '%s\n' "$diff" | grep -E "$call" | grep -E '^\+' || true)

status=0
bad=$(printf '%s\n' "$removed" | grep -vE '^-[[:space:]>]*fixprguard (head|interaction-limits|mentions|review-state|list|ci-checks) ' | grep -v '^$' || true)
if [ -n "$bad" ]; then
  echo "FAIL removed-calls:"; printf '%s\n' "$bad"; status=1
else
  echo "PASS removed-calls ($(printf '%s\n' "$removed" | grep -c . || true) lines)"
fi
bad=$(printf '%s\n' "$added" | grep -vE '^\+[[:space:]>]*fixprguard pr-state ' | grep -v '^$' || true)
if [ -n "$bad" ]; then
  echo "FAIL added-calls:"; printf '%s\n' "$bad"; status=1
else
  echo "PASS added-calls ($(printf '%s\n' "$added" | grep -c . || true) lines)"
fi

echo "== other changes, by file and hunk (read in the PR review)"
printf '%s\n' "$diff" | grep -vE "$call" | grep -E '^(\+\+\+ |@@|[-+])' | grep -vE '^--- '
exit "$status"
