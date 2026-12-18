#!/bin/bash
# Checks the scope of task 0165's change against the merge-base with
# origin/main: file-list, production-lines, test-names-kept, test-lines (a
# diff between the merge-base and the compared commit) and cap-sites (the
# compared commit's own state). Run it from the work tree after
# `git fetch origin main`; the compared commit is $1 (default HEAD).
# It reads only git objects and prints control characters in visible form.
set -u -o pipefail

PKG=internal/fixprguard
TASK=docs/tasks/0165_fixprguard_test_response_cap
cd "$(git rev-parse --show-toplevel)" || exit 2
commit=$(git rev-parse --verify "${1:-HEAD}^{commit}") || { echo "FAIL: bad commit"; exit 2; }
base=$(git merge-base origin/main "$commit") || { echo "FAIL: no merge-base"; exit 2; }
echo "merge-base: $base"
echo "compared:   $commit"

fail=0
bad() { printf 'FAIL %s: %s\n' "$1" "$(printf '%s' "$2" | cat -v)"; fail=1; }

PROD="github.go threads.go pr_state.go relay_pr.go trust.go review_state.go limits.go write.go"
TESTS7="threads_test.go mentions_test.go limits_test.go trust_test.go review_state_test.go write_test.go pr_state_test.go"
HELPERS="test_helpers.go test_helpers_review.go testmain_test.go construction_test.go"

# diff_lines FILE: the changed lines (with their +/- mark) of one file.
diff_lines() { git diff -U0 --no-renames "$base" "$commit" -- "$PKG/$1" | grep -E '^[-+]' | grep -vE '^(\+\+\+|---) '; }

# --- file-list ---
allowed=" $(for f in $PROD $TESTS7 $HELPERS; do printf '%s/%s ' "$PKG" "$f"; done)"
files=$(git diff --name-only --no-renames "$base" "$commit") || { bad file-list "git diff failed"; files=; }
while IFS= read -r f; do
  [ -z "$f" ] && continue
  case "$f" in "$TASK"/*) continue ;; esac
  case "$allowed" in *" $f "*) ;; *) bad file-list "unexpected file $f" ;; esac
done <<<"$files"
[ -n "$files" ] || bad file-list "empty diff"
echo "file-list done"

# --- production-lines ---
FUNCS='graphqlData|parseThreadPage|parseCommitsPage|parseLimitsResponse|postedCommentID'
for f in $PROD; do
  while IFS= read -r line; do
    body=${line:1}
    case "$body" in
      *[![:space:]]*) ;;
      *) continue ;;
    esac
    if printf '%s\n' "$body" | grep -Eq '^[[:space:]]*//'; then continue; fi                         # comment
    if printf '%s\n' "$body" | grep -Eq '^[[:space:]]*if len\(out\) > (maxResponseBytes|(r\.g\.|g\.)?responseCap) \{$'; then continue; fi  # the comparison
    if printf '%s\n' "$body" | grep -Eq "(^|[^A-Za-z0-9_])($FUNCS)\\("; then continue; fi         # a signature or a call of the five functions
    if printf '%s\n' "$body" | grep -Eq '^[[:space:]]*responseCap[[:space:]]+int$'; then continue; fi  # the field
    if printf '%s\n' "$body" | grep -Eq '^[[:space:]]*return &GitHub\{run: run'; then continue; fi    # the constructors
    bad production-lines "$f: $line"
  done < <(diff_lines "$f")
done
echo "production-lines done"

# slice FILE FUNC REF: the body of one top-level function at REF (base or commit).
slice() {
  git show "$2:$PKG/$1" 2>/dev/null | awk -v n="$3" '
    $0 ~ "^func (\\([^)]*\\) )?" n "\\(" { p = 1 }
    p { print }
    p && /^}/ { p = 0 }'
}
RESULT_WORDS='Err[A-Za-z]+|Unreadable[A-Za-z]+|Unverifiable[A-Za-z]+|Cause[A-Za-z]+|BaseHead[A-Za-z]+|newBaseHead|failedBaseHead|wantUnreadable|rsUnreadable|unverifiable|unverifiableStatus'
NAMED="threads_test.go:TestResponseSizeCap mentions_test.go:TestPRMentionsErrors limits_test.go:TestInteractionLimits limits_test.go:TestInteractionLimitsLists limits_test.go:limitsCases trust_test.go:TestPermissionCause review_state_test.go:TestReviewStateUnreadable review_state_test.go:TestReviewStateReadBounds write_test.go:TestAppendPRRejects pr_state_test.go:TestReadBaseHead"

# --- test-names-kept ---
for item in $NAMED; do
  f=${item%%:*}; fn=${item#*:}
  b=$(slice "$f" "$base" "$fn"); c=$(slice "$f" "$commit" "$fn")
  if [ -z "$b" ] || [ -z "$c" ]; then bad test-names-kept "$fn missing"; continue; fi
  # Each quoted name of a t.Run call or a table row.
  # A name after t.Run(, name:, or {, or a quoted name that starts its line
  # (a row name on a line of its own, or a map key).
  bn=$(printf '%s\n' "$b" | grep -Eo '(t\.Run\(|name: +|\{|^[[:space:]]*)"[A-Za-z0-9_/ -]+"' | sed -E 's/^[[:space:]]+//' | tr -s ' ' | sort)
  cn=$(printf '%s\n' "$c" | grep -Eo '(t\.Run\(|name: +|\{|^[[:space:]]*)"[A-Za-z0-9_/ -]+"' | sed -E 's/^[[:space:]]+//' | tr -s ' ' | sort)
  [ "$bn" = "$cn" ] || bad test-names-kept "$fn: names changed"
  # The expected-result words, as a multiset.
  br=$(printf '%s\n' "$b" | grep -Eow "$RESULT_WORDS" | sort)
  cr=$(printf '%s\n' "$c" | grep -Eow "$RESULT_WORDS" | sort)
  [ "$br" = "$cr" ] || bad test-names-kept "$fn: expected-result words changed"
done
echo "test-names-kept done"

# --- test-lines ---
# Each changed line in the seven test files is judged on its own. It is
# allowed when it holds a size word or a name this change introduces, is a
# comment, a line of braces or else, an import or a bare row name, is a line
# of a call this change replaces (CALLS: the old call and the new one), is a
# line that only changes its alignment (the same text without spaces on the
# opposite side of the same hunk), or belongs to a hunk that only adds a new
# function or type. The expected-result words are checked separately by
# test-names-kept.
WORDS='Err[A-Za-z]+|Unreadable[A-Za-z]+|Unverifiable[A-Za-z]+|Cause[A-Za-z]+|BaseHead[A-Za-z]+|newBaseHead|failedBaseHead|wantUnreadable|rsUnreadable|unverifiable|unverifiableStatus'
NAMED="threads_test.go:TestResponseSizeCap mentions_test.go:TestPRMentionsErrors limits_test.go:TestInteractionLimits limits_test.go:TestInteractionLimitsLists limits_test.go:limitsCases trust_test.go:TestPermissionCause review_state_test.go:TestReviewStateUnreadable review_state_test.go:TestReviewStateReadBounds write_test.go:TestAppendPRRejects pr_state_test.go:TestReadBaseHead"

# --- test-names-kept ---
for item in $NAMED; do
  f=${item%%:*}; fn=${item#*:}
  b=$(slice "$f" "$base" "$fn"); c=$(slice "$f" "$commit" "$fn")
  if [ -z "$b" ] || [ -z "$c" ]; then bad test-names-kept "$fn missing"; continue; fi
  # Each quoted name of a t.Run call or a table row.
  # A name after t.Run(, name:, or {, or a quoted name that starts its line
  # (a row name on a line of its own, or a map key).
  bn=$(printf '%s\n' "$b" | grep -Eo '(t\.Run\(|name: +|\{|^[[:space:]]*)"[A-Za-z0-9_/ -]+"' | sed -E 's/^[[:space:]]+//' | tr -s ' ' | sort)
  cn=$(printf '%s\n' "$c" | grep -Eo '(t\.Run\(|name: +|\{|^[[:space:]]*)"[A-Za-z0-9_/ -]+"' | sed -E 's/^[[:space:]]+//' | tr -s ' ' | sort)
  [ "$bn" = "$cn" ] || bad test-names-kept "$fn: names changed"
  # The expected-result words, as a multiset.
  br=$(printf '%s\n' "$b" | grep -Eow "$RESULT_WORDS" | sort)
  cr=$(printf '%s\n' "$c" | grep -Eow "$RESULT_WORDS" | sort)
  [ "$br" = "$cr" ] || bad test-names-kept "$fn: expected-result words changed"
done
echo "test-names-kept done"

# --- test-lines ---
# Each changed line in the seven test files is judged on its own. It is
# allowed when it holds a size word or a name this change introduces, is a
# comment, a line of braces or else, an import or a bare row name, is a line
# of a call this change replaces (CALLS), only changes alignment (the same
# text without spaces on the opposite side of its hunk), or belongs to a hunk
# that only adds a new function or type. The expected-result words are
# checked separately by test-names-kept.
WORDS='Err[A-Za-z]+|Unreadable[A-Za-z]+|Unverifiable[A-Za-z]+|Cause[A-Za-z]+|BaseHead[A-Za-z]+|newBaseHead|failedBaseHead|wantUnreadable|rsUnreadable|unverifiable|unverifiableStatus'
NAMED="threads_test.go:TestResponseSizeCap mentions_test.go:TestPRMentionsErrors limits_test.go:TestInteractionLimits limits_test.go:TestInteractionLimitsLists limits_test.go:limitsCases trust_test.go:TestPermissionCause review_state_test.go:TestReviewStateUnreadable review_state_test.go:TestReviewStateReadBounds write_test.go:TestAppendPRRejects pr_state_test.go:TestReadBaseHead"

# --- test-names-kept ---
for item in $NAMED; do
  f=${item%%:*}; fn=${item#*:}
  b=$(slice "$f" "$base" "$fn"); c=$(slice "$f" "$commit" "$fn")
  if [ -z "$b" ] || [ -z "$c" ]; then bad test-names-kept "$fn missing"; continue; fi
  # Each quoted name of a t.Run call or a table row.
  # A name after t.Run(, name:, or {, or a quoted name that starts its line
  # (a row name on a line of its own, or a map key).
  bn=$(printf '%s\n' "$b" | grep -Eo '(t\.Run\(|name: +|\{|^[[:space:]]*)"[A-Za-z0-9_/ -]+"' | sed -E 's/^[[:space:]]+//' | tr -s ' ' | sort)
  cn=$(printf '%s\n' "$c" | grep -Eo '(t\.Run\(|name: +|\{|^[[:space:]]*)"[A-Za-z0-9_/ -]+"' | sed -E 's/^[[:space:]]+//' | tr -s ' ' | sort)
  [ "$bn" = "$cn" ] || bad test-names-kept "$fn: names changed"
  # The expected-result words, as a multiset.
  br=$(printf '%s\n' "$b" | grep -Eow "$RESULT_WORDS" | sort)
  cr=$(printf '%s\n' "$c" | grep -Eow "$RESULT_WORDS" | sort)
  [ "$br" = "$cr" ] || bad test-names-kept "$fn: expected-result words changed"
done
echo "test-names-kept done"

# --- test-lines ---
# Each changed line in the seven test files is judged on its own. It is
# allowed when it holds a size word or a name this change introduces, is a
# comment, a line of braces or else, an import or a bare row name, is a line
# of a call this change replaces (CALLS: the old call and the new one), is a
# line that only changes its alignment (the same text without spaces on the
# opposite side of the same hunk), or belongs to a hunk that only adds a new
# function or type. The expected-result words are checked separately by
# test-names-kept.
WORDS='Err[A-Za-z]+|Unreadable[A-Za-z]+|Unverifiable[A-Za-z]+|Cause[A-Za-z]+|BaseHead[A-Za-z]+|newBaseHead|failedBaseHead|wantUnreadable|rsUnreadable|unverifiable|unverifiableStatus'
NAMED="threads_test.go:TestResponseSizeCap mentions_test.go:TestPRMentionsErrors limits_test.go:TestInteractionLimits limits_test.go:TestInteractionLimitsLists limits_test.go:limitsCases trust_test.go:TestPermissionCause review_state_test.go:TestReviewStateUnreadable review_state_test.go:TestReviewStateReadBounds write_test.go:TestAppendPRRejects pr_state_test.go:TestReadBaseHead"

# --- test-names-kept ---
for item in $NAMED; do
  f=${item%%:*}; fn=${item#*:}
  b=$(slice "$f" "$base" "$fn"); c=$(slice "$f" "$commit" "$fn")
  if [ -z "$b" ] || [ -z "$c" ]; then bad test-names-kept "$fn missing"; continue; fi
  # Each quoted name of a t.Run call or a table row.
  # A name after t.Run(, name:, or {, or a quoted name that starts its line
  # (a row name on a line of its own, or a map key).
  bn=$(printf '%s\n' "$b" | grep -Eo '(t\.Run\(|name: +|\{|^[[:space:]]*)"[A-Za-z0-9_/ -]+"' | sed -E 's/^[[:space:]]+//' | tr -s ' ' | sort)
  cn=$(printf '%s\n' "$c" | grep -Eo '(t\.Run\(|name: +|\{|^[[:space:]]*)"[A-Za-z0-9_/ -]+"' | sed -E 's/^[[:space:]]+//' | tr -s ' ' | sort)
  [ "$bn" = "$cn" ] || bad test-names-kept "$fn: names changed"
  # The expected-result words, as a multiset.
  br=$(printf '%s\n' "$b" | grep -Eow "$RESULT_WORDS" | sort)
  cr=$(printf '%s\n' "$c" | grep -Eow "$RESULT_WORDS" | sort)
  [ "$br" = "$cr" ] || bad test-names-kept "$fn: expected-result words changed"
done
echo "test-names-kept done"

# --- test-lines ---
# Allowed changed lines in the seven test files: a line with a size word or a
# name this change introduces, a comment, a line of braces or else, an import
# or a bare row name, any line of a hunk that only adds a new function or
# type, and the other lines of a small hunk (at most 10 changed lines) that
# holds one such word line: they are the lines the word line's change needs
# (the old call it replaces, a re-aligned field). The expected-result words
# are checked separately by test-names-kept.
WORDS='maxResponseBytes|testResponseCap|smallCap|SmallCap|small\(|small :=|newGH|user_response_over_max_bytes|size_at_limit|rejects/over_size_limit|over_response|run := |run = |run\(t\.Context'
CALLS='(newTestGitHub|runMentionsOn|runReviewStateSteps|parseLimitsResponse)\(|runner := |runner, req'
for f in $TESTS7; do
  out=$(git diff -U0 --no-renames "$base" "$commit" -- "$PKG/$f" | WORDS="$WORDS" CALLS="$CALLS" awk -v file="$f" '
    BEGIN { words = ENVIRON["WORDS"]; calls = ENVIRON["CALLS"] }
    function flush(   i, opp) {
      for (i = 1; i <= n; i++) {
        opp = (substr(buf[i], 1, 1) == "-" ? "+" : "-") norm[i]
        if (!ok[i] && !(decl && !removed) && !(opp in seen)) { printf "FAIL test-lines: %s: %s\n", file, buf[i]; bad = 1 }
      }
      n = 0; removed = 0; decl = 0
      for (i in seen) delete seen[i]
    }
    /^(\+\+\+|---) / { next }
    /^@@ / { flush(); next }
    /^[-+]/ {
      n++; buf[n] = $0; body = substr($0, 2)
      if ($0 ~ /^-/) removed = 1
      norm[n] = body; gsub(/[ \t]/, "", norm[n]); seen[substr($0, 1, 1) norm[n]] = 1
      ok[n] = (body ~ words) || (body ~ calls) || (body ~ /^[[:space:]]*\/\//) || (body ~ /^[[:space:]]*[})]?[[:space:]]*(else \{)?[[:space:]]*$/) || (body ~ /^[[:space:]]*"[a-z0-9\/]+"$/) || (body ~ /^[[:space:]]*return in$/)
      if ($0 ~ /^\+(func|type) /) decl = 1
      next
    }
    END { flush(); exit bad }
  ') || fail=1
  [ -z "$out" ] || printf '%s\n' "$out" | cat -v
done
echo "test-lines done"

# --- cap-sites ---
SITES="github.go:Head github.go:prViewString github.go:currentPRDigits limits.go:parseLimitsResponse pr_state.go:ReadBaseHead relay_pr.go:relayPRConditions trust.go:queryPermission review_state.go:readUser review_state.go:restGet review_state.go:readRuns threads.go:graphqlData write.go:postedCommentID"
count=0
for item in $SITES; do
  f=${item%%:*}; fn=${item#*:}
  body=$(slice "$f" "$commit" "$fn")
  if [ -z "$body" ]; then bad cap-sites "$f:$fn not found"; continue; fi
  count=$((count + 1))
  printf '%s\n' "$body" | grep -Eq 'len\(out\) > (g\.|r\.g\.)?responseCap([^A-Za-z0-9_]|$)' || bad cap-sites "$f:$fn does not compare len(out) with a cap"
done
[ "$count" -eq 12 ] || bad cap-sites "found $count of 12 functions"
echo "cap-sites done"

if [ "$fail" -ne 0 ]; then echo "diff_scope: FAILED"; exit 1; fi
echo "diff_scope: ALL PASS"
