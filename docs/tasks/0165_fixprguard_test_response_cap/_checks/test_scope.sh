#!/bin/bash
# Checks the test files of internal/fixprguard for task 0165: setter-callers
# (setResponseCap is called only by the three small-cap helpers and
# TestSetResponseCap), test-writes (responseCap is written in test files only
# inside setResponseCap) and size-words (a word for the production cap's size
# appears only in the allowed uses, and padded / paddedPullBody get a small
# size). It reads the work tree's tracked and untracked files and prints
# control characters in visible form. construction_test.go stays in scope: only
# the source strings and the constant's name of the guard test
# (for test-writes the lines of TestResponseCapSources that match only inside
# a string literal, and the capConstName line; for size-words the whole of
# TestResponseCapSources and that line) are allowed there.
set -u -o pipefail
cd "$(git rev-parse --show-toplevel)" || exit 2
PKG=internal/fixprguard
FILES=$(git ls-files -co --exclude-standard -- "$PKG/*_test.go" "$PKG/test_helpers*.go" "$PKG/fixprguardtest/*.go") || { echo "FAIL: cannot list files"; exit 2; }
[ -n "$FILES" ] || { echo "FAIL: no test files"; exit 2; }
fail=0

# scan REGEX [FILES...]: tab-separated file, line, enclosing function, whether
# whether the match lies only inside string literals (1 or 0; 0 when code
# outside them matches too), and text of every non-comment line that matches.
scan() {
  local re=$1; shift
  RE=$re awk '
    # Walk a line to follow raw string state and to build code, the line without
    # its string literals, rune literals and comment. A backtick inside a comment,
    # a double-quoted string or a rune literal does not open or close a raw string.
    function track(s,   i, ch, n, q) {
      n = length(s); i = 1; code = ""
      while (i <= n) {
        ch = substr(s, i, 1)
        if (raw) { if (ch == "`") raw = 0; i++; continue }
        if (ch == "`") { raw = 1; i++; continue }
        if (ch == "/" && substr(s, i + 1, 1) == "/") return
        if (ch == "\"" || ch == "\047") {
          q = ch; i++
          while (i <= n && substr(s, i, 1) != q) { if (substr(s, i, 1) == "\\") i++; i++ }
          i++; continue
        }
        code = code ch; i++
      }
    }
    # A raw string literal (the guard test fixture) may hold lines that look
    # like function headers; they do not change the enclosing function.
    FNR == 1 { fn = ""; raw = 0 }
    !raw && /^}/ { fn = "" }
    !raw && /^func / { h = $0; sub(/^func (\([^)]*\) )?/, "", h); sub(/\(.*/, "", h); fn = h }
    { track($0) }
    $0 ~ ENVIRON["RE"] { t = $0; sub(/^[ \t]+/, "", t); if (t !~ /^\/\//) print FILENAME "\t" FNR "\t" (fn == "" ? "<top>" : fn) "\t" (code ~ ENVIRON["RE"] ? 0 : 1) "\t" $0 }
  ' "$@"
}
# report CHECK ROWS: print each row the check does not allow and fail.
report() {
  [ -n "$2" ] || return 0
  printf '%s\n' "$2" | while IFS=$'\t' read -r file line fn inraw text; do
    printf 'FAIL %s: %s:%s in %s: %s\n' "$1" "$file" "$line" "$fn" "$text" | cat -v
  done
  fail=1
}

# setter-callers
# shellcheck disable=SC2086
rows=$(scan 'setResponseCap\(' $FILES | awk -F'\t' '$3 != "newTestGitHubSmallCap" && $3 != "runReviewStateStepsSmallCap" && $3 != "runMentionsOnSmallCap" && $3 != "TestSetResponseCap" && $3 != "setResponseCap"') || { echo "FAIL: scan failed"; exit 2; }
report setter-callers "$rows"
echo "setter-callers done"

# test-writes
# guard_only: a row of construction_test.go that a string literal of the guard test (its source strings) or the constant name explains; a statement of the guard test stays in scope.
guard_only='$1 ~ /construction_test.go$/ && ($3 == "TestResponseCapSources" && $4 == 1 || ($3 == "<top>" && $0 ~ /capConstName = "maxResponseBytes"/))'
# shellcheck disable=SC2086
rows=$(scan '\.responseCap[[:space:]]*(=[^=]|[-+*/%&|^]=|\+\+|--)|&[A-Za-z_.()]*\.responseCap|responseCap:' $FILES | awk -F'\t' "$guard_only"' { next } $3 != "setResponseCap"') || { echo "FAIL: scan failed"; exit 2; }
report test-writes "$rows"
echo "test-writes done"

# size-words
# guard_words: the guard test builds its source strings from size words in statements too, so size-words allows the whole guard test.
guard_words='$1 ~ /construction_test.go$/ && ($3 == "TestResponseCapSources" || ($3 == "<top>" && $0 ~ /capConstName = "maxResponseBytes"/))'
WORDS='maxResponseBytes|16 ?<< ?20|1 ?<< ?24|16777216|16 ?\* ?1024 ?\* ?1024'
# shellcheck disable=SC2086
rows=$(scan "$WORDS" $FILES | awk -F'\t' "$guard_words"' { next }
  !($1 ~ /limits_test.go$/ && $3 == "TestLimitsStageErrors") &&
  !($1 ~ /test_helpers.go$/ && ($3 == "testFingerprint" || $3 == "setResponseCap")) &&
  !($1 ~ /threads_test.go$/ && ($3 == "TestSetResponseCap" || $3 == "TestProductionResponseSizeCap"))') || { echo "FAIL: scan failed"; exit 2; }
report size-words "$rows"
# padded and paddedPullBody calls take a small size, except in the one test of the production cap.
# shellcheck disable=SC2086
rows=$(scan '(^|[^A-Za-z_])(padded|paddedPullBody)\(' $FILES | awk -F'\t' '
  $0 !~ /padded :=|func paddedPullBody/ && $0 !~ /testResponseCap|maxLimitsBodyBytes/ && $3 != "TestProductionResponseSizeCap"') || { echo "FAIL: scan failed"; exit 2; }
report size-words "$rows"
echo "size-words done"

if [ "$fail" -ne 0 ]; then echo "test_scope: FAILED"; exit 1; fi
echo "test_scope: ALL PASS"
