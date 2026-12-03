#!/usr/bin/env bash
# Temporary verification script for task 0150 (AC-18, AC-02, AC-05, AC-06, AC-13..16).
# Verifies:
# 1. .claude/commands/mkplan2.md and .agents/skills/mkplan2/ do not exist.
# 2. git grep -n mkplan2 matches only AC-18 allowed locations (section-scoped for ADRs).
# 3. "the only place that defines the values" outside docs/tasks/ appears exactly once,
#    inside "## Designing the PR boundaries" of .claude/commands/_lib/pr-boundaries.md.

set -euo pipefail

HEAD_COMMIT="$(git rev-parse HEAD)"
echo "HEAD: $HEAD_COMMIT"

fail=0

# --- Check 1: Deleted paths are absent ---
for p in ".claude/commands/mkplan2.md" ".agents/skills/mkplan2"; do
  if [ -e "$p" ]; then
    echo "FAIL: removed path still exists: $p" >&2
    fail=1
  fi
done
if [ "$fail" -eq 0 ]; then
  echo "PASS: removed paths absent (.claude/commands/mkplan2.md, .agents/skills/mkplan2)"
fi

# Helper: print "start end" line numbers of a level-2 section (outside fenced code blocks).
h2_range() {
  local file="$1" heading="$2"
  awk -v h="## $heading" '
    BEGIN { in_fence = 0; found = 0; start = 0; end = 0 }
    /^[[:space:]]*```/ { in_fence = !in_fence }
    !in_fence && $0 == h { found++; start = NR; next }
    !in_fence && start > 0 && end == 0 && /^## / { end = NR - 1 }
    END {
      if (found != 1) {
        print "FAIL: expected 1 heading \"" h "\" in " FILENAME ", found " found > "/dev/stderr"
        exit 1
      }
      if (end == 0) end = NR
      print start, end
    }
  ' "$file"
}

# Helper: print "start end" line numbers of the list item starting with `/mkplan2` の除外
# inside "## 採らなかった案" of ADR-0050 (strictly a list item, not a heading).
adr0050_rejected_item_range() {
  local file="$1"
  local range s e
  range="$(h2_range "$file" "採らなかった案")"
  read -r s e <<< "$range"
  awk -v s="$s" -v e="$e" '
    BEGIN { found = 0; istart = 0; iend = 0 }
    NR < s || NR > e { next }
    /^-[[:space:]]+\*\*`\/mkplan2` の除外/ {
      found++
      istart = NR
      iend = NR
      next
    }
    istart > 0 && iend == NR - 1 {
      if (/^[[:space:]]+[^[:space:]]/) {
        iend = NR
      }
    }
    END {
      if (found != 1) {
        print "FAIL: expected 1 list item for /mkplan2 exclusion in ADR-0050, found " found > "/dev/stderr"
        exit 1
      }
      print istart, iend
    }
  ' "$file"
}

ADR13="docs/dev/adr/0013-review-setup.md"
ADR50="docs/dev/adr/0050-fable-partial-review.md"
ADR55="docs/dev/adr/0055-harness-independent-commands.md"
ADR59="docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md"
PRB=".claude/commands/_lib/pr-boundaries.md"

r="$(h2_range "$ADR13" "経緯")"; read -r adr13_hist_s adr13_hist_e <<< "$r"
r="$(adr0050_rejected_item_range "$ADR50")"; read -r adr50_rej_s adr50_rej_e <<< "$r"
r="$(h2_range "$ADR50" "経緯")"; read -r adr50_hist_s adr50_hist_e <<< "$r"
r="$(h2_range "$ADR55" "背景")"; read -r adr55_bg_s adr55_bg_e <<< "$r"
r="$(h2_range "$PRB" "Designing the PR boundaries")"; read -r prb_design_s prb_design_e <<< "$r"

# --- Check 2: git grep -n mkplan2 matches only AC-18 allowed locations ---
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

set +e
git grep -n mkplan2 > "$tmp/grep_mkplan2.txt"
rc=$?
set -e
if [ "$rc" -ne 0 ]; then
  echo "FAIL: git grep -n mkplan2 exited $rc (expected matches in docs/tasks/)" >&2
  exit 1
fi

disallowed=0
allowed=0
while IFS= read -r line; do
  path="${line%%:*}"
  rest="${line#*:}"
  lineno="${rest%%:*}"
  if [[ ! "$lineno" =~ ^[0-9]+$ ]]; then
    echo "FAIL: unreadable grep line: $(printf '%s' "$line" | cat -v)" >&2
    exit 1
  fi
  ok=0
  case "$path" in
    docs/tasks/*|internal/chief/testdata/*|"$ADR59")
      ok=1
      ;;
    "$ADR13")
      if [ "$lineno" -ge "$adr13_hist_s" ] && [ "$lineno" -le "$adr13_hist_e" ]; then
        ok=1
      fi
      ;;
    "$ADR50")
      if { [ "$lineno" -ge "$adr50_rej_s" ] && [ "$lineno" -le "$adr50_rej_e" ]; } || \
         { [ "$lineno" -ge "$adr50_hist_s" ] && [ "$lineno" -le "$adr50_hist_e" ]; }; then
        ok=1
      fi
      ;;
    "$ADR55")
      if [ "$lineno" -ge "$adr55_bg_s" ] && [ "$lineno" -le "$adr55_bg_e" ]; then
        ok=1
      fi
      ;;
  esac
  if [ "$ok" -eq 1 ]; then
    allowed=$((allowed + 1))
  else
    echo "FAIL: disallowed mkplan2 match: $path:$lineno" >&2
    disallowed=$((disallowed + 1))
  fi
done < "$tmp/grep_mkplan2.txt"

if [ "$disallowed" -gt 0 ]; then
  fail=1
else
  echo "PASS: all $allowed mkplan2 matches are in AC-18 allowed locations"
fi

# --- Check 3: single-source statement outside docs/tasks/ ---
set +e
git grep -n 'the only place that defines the values' -- ':!docs/tasks' > "$tmp/grep_single.txt"
rc=$?
set -e
if [ "$rc" -gt 1 ]; then
  echo "FAIL: git grep for single-source statement exited $rc" >&2
  exit 1
fi
count="$(wc -l < "$tmp/grep_single.txt" | tr -d ' ')"
if [ "$count" -ne 1 ]; then
  echo "FAIL: expected 1 match for 'the only place that defines the values' outside docs/tasks/, found $count" >&2
  cat -v "$tmp/grep_single.txt" >&2
  fail=1
else
  line="$(cat "$tmp/grep_single.txt")"
  path="${line%%:*}"
  rest="${line#*:}"
  lineno="${rest%%:*}"
  if [ "$path" != "$PRB" ] || [ "$lineno" -lt "$prb_design_s" ] || [ "$lineno" -gt "$prb_design_e" ]; then
    echo "FAIL: single-source match at $path:$lineno is outside $PRB ($prb_design_s..$prb_design_e)" >&2
    fail=1
  else
    echo "PASS: single-source statement appears once at $path:$lineno (inside Designing the PR boundaries)"
  fi
fi

if [ "$fail" -ne 0 ]; then
  exit 1
fi
echo "ALL CHECKS PASSED"
