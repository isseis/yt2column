#!/usr/bin/env bash
# Temporary diff verification script for task 0150 (AC-01, AC-02, AC-03, AC-11).
# Compares moved text from the merge-base's mkplan2.md and mkplan.md step 8.5
# against .claude/commands/_lib/pr-boundaries.md after applying the rewrite
# pairs declared in 03_implementation_plan.md section 2.1.

set -euo pipefail

BASE="$(git merge-base origin/main HEAD)"
HEAD_COMMIT="$(git rev-parse HEAD)"
if [ -z "$BASE" ] || [ -z "$HEAD_COMMIT" ]; then
  echo "FAIL: could not resolve merge-base or HEAD" >&2
  exit 1
fi

PRB=".claude/commands/_lib/pr-boundaries.md"
if [ ! -f "$PRB" ]; then
  echo "FAIL: missing $PRB" >&2
  exit 1
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

git --no-replace-objects show "${BASE}:.claude/commands/mkplan2.md" > "$tmp/mkplan2.md"
git --no-replace-objects show "${BASE}:.claude/commands/mkplan.md" > "$tmp/mkplan.md"
if [ ! -s "$tmp/mkplan2.md" ] || [ ! -s "$tmp/mkplan.md" ]; then
  echo "FAIL: could not read mkplan2.md or mkplan.md from merge-base $BASE" >&2
  exit 1
fi

echo "Merge-base: $BASE"
echo "HEAD: $HEAD_COMMIT"

# Extract a level-2 Markdown section (lines strictly between "## <heading>" and
# the next "## " heading outside fenced code blocks). Fails if missing or empty.
extract_h2() {
  local file="$1" heading="$2" out="$3"
  awk -v h="## $heading" '
    BEGIN { in_fence = 0; found = 0; active = 0 }
    /^[[:space:]]*```/ { in_fence = !in_fence }
    !in_fence && $0 == h { found++; active = 1; next }
    !in_fence && active && /^## / { active = 0 }
    active { print }
    END {
      if (found != 1) {
        print "FAIL: expected 1 heading \"" h "\", found " found > "/dev/stderr"
        exit 1
      }
    }
  ' "$file" > "$out"
  if [ ! -s "$out" ]; then
    echo "FAIL: extracted empty section \"$heading\" from $file" >&2
    exit 1
  fi
}

# Normalize text per 03_implementation_plan.md section 2.1:
# - Strip base_indent spaces from lines that carry it.
# - Inside fenced code blocks, keep every line verbatim after base_indent removal.
# - Outside fenced code blocks, join wrapped lines of each paragraph or list item
#   with a single space and collapse internal runs of spaces while keeping
#   relative leading indentation.
normalize_text() {
  local base_indent="$1" in_file="$2" out_file="$3"
  awk -v bi="$base_indent" '
    function flush_para() {
      if (para != "") {
        print "PARA|" para
        para = ""
      }
    }
    function strip_bi(s) {
      if (bi > 0 && substr(s, 1, bi) == sprintf("%*s", bi, "")) {
        return substr(s, bi + 1)
      }
      return s
    }
    function collapse_ws(s) {
      gsub(/[[:space:]]+/, " ", s)
      sub(/^ /, "", s)
      sub(/ $/, "", s)
      return s
    }
    BEGIN { in_fence = 0; para = "" }
    {
      line = strip_bi($0)
      if (line ~ /^[[:space:]]*```/) {
        flush_para()
        in_fence = !in_fence
        print "CODE|" line
        next
      }
      if (in_fence) {
        print "CODE|" line
        next
      }
      if (line ~ /^[[:space:]]*$/) {
        flush_para()
        next
      }
      match(line, /^[[:space:]]*/)
      lead = substr(line, 1, RLENGTH)
      rest = substr(line, RLENGTH + 1)
      if (rest ~ /^(- |[0-9]+(\.[0-9]+)?\. )/) {
        flush_para()
        para = lead collapse_ws(rest)
      } else if (para == "") {
        para = lead collapse_ws(rest)
      } else {
        para = para " " collapse_ws(rest)
      }
    }
    END { flush_para() }
  ' "$in_file" > "$out_file"
  if [ ! -s "$out_file" ]; then
    echo "FAIL: normalized output is empty for $in_file" >&2
    exit 1
  fi
}

# Apply a literal rewrite pair (old -> new) to file, print the pair, and fail
# closed if old did not match at least once.
apply_rewrite() {
  local section="$1" file="$2" old="$3" new="$4"
  local count
  count="$(awk -v o="$old" -v n="$new" -v out="$file.rewritten" '
    BEGIN { c = 0; olen = length(o) }
    {
      line = $0
      res = ""
      while ((pos = index(line, o)) > 0) {
        res = res substr(line, 1, pos - 1) n
        line = substr(line, pos + olen)
        c++
      }
      print res line > out
    }
    END { print c }
  ' "$file")"
  mv "$file.rewritten" "$file"
  if [ "$count" -lt 1 ]; then
    echo "FAIL: [$section] rewrite pair matched 0 times: $old -> $new" >&2
    exit 1
  fi
  printf '  rewrite (%dx): %s  ==>  %s\n' "$count" "$old" "$new"
}

compare_normalized() {
  local label="$1" src_norm="$2" dst_norm="$3"
  if ! diff -u "$src_norm" "$dst_norm"; then
    echo "FAIL: unexpected diff in $label" >&2
    exit 1
  fi
  echo "PASS: $label"
}

# --- Check 1: Designing the PR boundaries (mkplan2.md steps 4-8 -> steps 1-5) ---
echo ""
echo "[Check 1] Designing the PR boundaries (mkplan2.md steps 4-8 -> pr-boundaries.md)"
awk '
  /^4\. Analyse the implementation steps and design PR groupings\.$/ { active = 1 }
  /^8\.5\. Set the plan/ { active = 0 }
  active { print }
' "$tmp/mkplan2.md" > "$tmp/c1_src.txt"
if [ ! -s "$tmp/c1_src.txt" ]; then
  echo "FAIL: could not extract steps 4-8 from mkplan2.md" >&2
  exit 1
fi
extract_h2 "$PRB" "Designing the PR boundaries" "$tmp/c1_dst.txt"

normalize_text 0 "$tmp/c1_src.txt" "$tmp/c1_src.norm"
normalize_text 0 "$tmp/c1_dst.txt" "$tmp/c1_dst.norm"

apply_rewrite "Designing the PR boundaries" "$tmp/c1_src.norm" \
  "4. Analyse the implementation steps" \
  "1. Analyse the implementation steps"
apply_rewrite "Designing the PR boundaries" "$tmp/c1_src.norm" \
  "5. If reordering is needed" \
  "2. If reordering is needed"
apply_rewrite "Designing the PR boundaries" "$tmp/c1_src.norm" \
  "6. Insert \`### PR-N " \
  "3. Insert \`### PR-N "
apply_rewrite "Designing the PR boundaries" "$tmp/c1_src.norm" \
  "7. Add or update a \`### 3.2 PR 構成\`" \
  "4. Add or update a \`### 3.2 PR 構成\`"
apply_rewrite "Designing the PR boundaries" "$tmp/c1_src.norm" \
  "8. Update §6 (checklist" \
  "5. Update §6 (checklist"
apply_rewrite "Designing the PR boundaries" "$tmp/c1_src.norm" \
  "**Model requirement** principle in step 4" \
  "**Model requirement** principle in step 1"
apply_rewrite "Designing the PR boundaries" "$tmp/c1_src.norm" \
  "**Auto-send** principle in step 4" \
  "**Auto-send** principle in step 1"

compare_normalized "Designing the PR boundaries" "$tmp/c1_src.norm" "$tmp/c1_dst.norm"

# --- Check 2: Writing the PR structure of a single-phase plan (mkplan.md step 8.5) ---
echo ""
echo "[Check 2] Writing the PR structure of a single-phase plan (mkplan.md step 8.5 -> pr-boundaries.md)"
awk '
  /^8\.5\. Design the PR boundaries/ { in_85 = 1 }
  in_85 && /^9\. / { in_85 = 0 }
  in_85 { print }
' "$tmp/mkplan.md" > "$tmp/mkplan_85.txt"
awk '
  BEGIN { active = 0 }
  {
    line = $0
    if (!active) {
      pos = index(line, "With one")
      if (pos > 0) {
        active = 1
        line = substr(line, pos)
      }
    }
    if (active) {
      endpos = index(line, " Step 8 ran before this subsection existed")
      if (endpos > 0) {
        print substr(line, 1, endpos - 1)
        active = 0
        exit
      }
      print line
    }
  }
' "$tmp/mkplan_85.txt" > "$tmp/c2_src.txt"
if [ ! -s "$tmp/c2_src.txt" ]; then
  echo "FAIL: could not extract single-phase PR structure from mkplan.md step 8.5" >&2
  exit 1
fi
extract_h2 "$PRB" "Writing the PR structure of a single-phase plan" "$tmp/c2_dst.txt"

normalize_text 3 "$tmp/c2_src.txt" "$tmp/c2_src.norm"
normalize_text 0 "$tmp/c2_dst.txt" "$tmp/c2_dst.norm"

apply_rewrite "Writing the PR structure of a single-phase plan" "$tmp/c2_src.norm" \
  "(no other place: \`/runplan\` reads the value only from there) instead:" \
  "(no other place: \`/runplan\` reads the value only from there):"
apply_rewrite "Writing the PR structure of a single-phase plan" "$tmp/c2_src.norm" \
  "\`mkplan2.md\` step 4, \"Model requirement\", says" \
  "\"Designing the PR boundaries\", step 1, \"Model requirement\", says"

compare_normalized "Writing the PR structure of a single-phase plan" "$tmp/c2_src.norm" "$tmp/c2_dst.norm"

# --- Check 3: Reviewing the PR boundaries (mkplan2.md step 9 and checklist) ---
echo ""
echo "[Check 3] Reviewing the PR boundaries (mkplan2.md step 9 + checklist -> pr-boundaries.md)"
awk '
  /^9\. Run the critical-review subagent procedure/ { active = 1 }
  /^9\.5\. / { active = 0 }
  active { print }
' "$tmp/mkplan2.md" > "$tmp/c3_src_step9.txt"
awk '
  /^\*\*PR boundary review checklist / { active = 1 }
  /^11\. Open the PR/ { active = 0 }
  active { print }
' "$tmp/mkplan2.md" > "$tmp/c3_src_list.txt"
if [ ! -s "$tmp/c3_src_step9.txt" ] || [ ! -s "$tmp/c3_src_list.txt" ]; then
  echo "FAIL: could not extract step 9 or checklist from mkplan2.md" >&2
  exit 1
fi

normalize_text 4 "$tmp/c3_src_step9.txt" "$tmp/c3_src_step9.norm"
normalize_text 0 "$tmp/c3_src_list.txt" "$tmp/c3_src_list.norm"
cat "$tmp/c3_src_step9.norm" "$tmp/c3_src_list.norm" > "$tmp/c3_src.norm"

apply_rewrite "Reviewing the PR boundaries" "$tmp/c3_src.norm" \
  "9. Run the critical-review subagent procedure" \
  "Run the critical-review subagent procedure"

extract_h2 "$PRB" "Reviewing the PR boundaries" "$tmp/c3_dst.txt"
normalize_text 0 "$tmp/c3_dst.txt" "$tmp/c3_dst.norm"
compare_normalized "Reviewing the PR boundaries" "$tmp/c3_src.norm" "$tmp/c3_dst.norm"

# --- Check 4: Adding PR boundaries to an approved plan (preamble + moved steps) ---
echo ""
echo "[Check 4] Adding PR boundaries to an approved plan (mkplan2.md preamble + steps 1,2,3,8.5,9.5,10 -> preamble + steps 1,3,4,6,8,9)"

# Source preamble: > **Project context... through conventions. and > **Harness.** paragraph.
awk '
  /^> \*\*Project context \(read first\)\*\*/ { p1 = 1 }
  p1 {
    line = $0
    sub(/^> ?/, "", line)
    endpos = index(line, " Porting instructions live")
    if (endpos > 0) {
      print substr(line, 1, endpos - 1)
      p1 = 0
      next
    }
    print line
  }
  /^> \*\*Harness\.\*\*/ { p2 = 1; print "" }
  p2 {
    if ($0 !~ /^>/) { p2 = 0; next }
    line = $0
    sub(/^> ?/, "", line)
    print line
  }
' "$tmp/mkplan2.md" > "$tmp/c4_src_pre.txt"

# Source moved steps: 1, 2, 3, 8.5, 9.5, 10.
awk '
  /^1\. Identify the target task directory/ { s = 1 }
  /^1\.5\. / { s = 0 }
  /^2\. Read `03_implementation_plan\.md`/ { s = 1 }
  /^3\. Read `02_architecture\.md`/ { s = 1 }
  /^4\. Analyse / { s = 0 }
  /^8\.5\. Set the plan/ { s = 1 }
  /^9\. Run / { s = 0 }
  /^9\.5\. Run the Japanese prose-quality pass/ { s = 1 }
  /^10\. Commit the fixes/ { s = 1 }
  /^\*\*PR boundary review checklist/ { s = 0 }
  s { print }
' "$tmp/mkplan2.md" > "$tmp/c4_src_steps.txt"

if [ ! -s "$tmp/c4_src_pre.txt" ] || [ ! -s "$tmp/c4_src_steps.txt" ]; then
  echo "FAIL: could not extract preamble or moved steps from mkplan2.md" >&2
  exit 1
fi
{ cat "$tmp/c4_src_pre.txt"; printf '\n'; cat "$tmp/c4_src_steps.txt"; } > "$tmp/c4_src.txt"

normalize_text 0 "$tmp/c4_src.txt" "$tmp/c4_src.norm"

apply_rewrite "Adding PR boundaries to an approved plan" "$tmp/c4_src.norm" \
  "value this command names" \
  "value this procedure names"
apply_rewrite "Adding PR boundaries to an approved plan" "$tmp/c4_src.norm" \
  "operation this command and its shared procedures" \
  "operation this procedure and its shared procedures"
apply_rewrite "Adding PR boundaries to an approved plan" "$tmp/c4_src.norm" \
  "2. Read \`03_implementation_plan.md\`" \
  "3. Read \`03_implementation_plan.md\`"
apply_rewrite "Adding PR boundaries to an approved plan" "$tmp/c4_src.norm" \
  "3. Read \`02_architecture.md\`" \
  "4. Read \`02_architecture.md\`"
apply_rewrite "Adding PR boundaries to an approved plan" "$tmp/c4_src.norm" \
  "8.5. Set the plan's status back to" \
  "6. Set the plan's status back to"
apply_rewrite "Adding PR boundaries to an approved plan" "$tmp/c4_src.norm" \
  "9.5. Run the Japanese prose-quality pass" \
  "8. Run the Japanese prose-quality pass"
apply_rewrite "Adding PR boundaries to an approved plan" "$tmp/c4_src.norm" \
  "after step 9's Critical and Major issues" \
  "after step 7's Critical and Major issues"
apply_rewrite "Adding PR boundaries to an approved plan" "$tmp/c4_src.norm" \
  "the Japanese text this command adds" \
  "the Japanese text this procedure adds"
apply_rewrite "Adding PR boundaries to an approved plan" "$tmp/c4_src.norm" \
  "10. Commit the fixes from steps 9 and 9.5" \
  "9. Commit the fixes from steps 7 and 8"

extract_h2 "$PRB" "Adding PR boundaries to an approved plan" "$tmp/c4_dst_all.txt"
# Extract moved preamble (**Project context... and **Harness.**) and moved steps (1, 3, 4, 6, 8, 9).
awk '
  /^\*\*Project context \(read first\)\*\*/ { keep = 1 }
  /^\*\*Session model\.\*\*/ { keep = 0 }
  /^Work in the following order\.$/ { keep = 0 }
  /^1\. / { keep = 1 }
  /^2\. / { keep = 0 }
  /^3\. / { keep = 1 }
  /^4\. / { keep = 1 }
  /^5\. / { keep = 0 }
  /^6\. / { keep = 1 }
  /^7\. / { keep = 0 }
  /^8\. / { keep = 1 }
  /^9\. / { keep = 1 }
  /^10\. / { keep = 0 }
  /^11\. / { keep = 0 }
  keep { print }
' "$tmp/c4_dst_all.txt" > "$tmp/c4_dst.txt"
if [ ! -s "$tmp/c4_dst.txt" ]; then
  echo "FAIL: could not extract moved preamble/steps from pr-boundaries.md" >&2
  exit 1
fi

normalize_text 0 "$tmp/c4_dst.txt" "$tmp/c4_dst.norm"
compare_normalized "Adding PR boundaries to an approved plan" "$tmp/c4_src.norm" "$tmp/c4_dst.norm"

echo ""
echo "ALL CHECKS PASSED"
