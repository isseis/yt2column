#!/bin/bash
set -euo pipefail

if [ $# -ne 2 ]; then
  echo "Usage: $0 <base-commit> <compared-commit>" >&2
  exit 2
fi

base=$(git --no-replace-objects rev-parse --verify "${1}^{commit}") || {
  echo "FAIL: cannot resolve base commit: $1" >&2
  exit 1
}
commit=$(git --no-replace-objects rev-parse --verify "${2}^{commit}") || {
  echo "FAIL: cannot resolve compared commit: $2" >&2
  exit 1
}

# Check one file's -U0 diff: every hunk must consist only of the expected
# exact (-old, +new) pairs and/or comment-only edits (all remaining removed and
# added lines are valid comments, with at least one added comment line).
# Prints accepted comment edits via cat -v, and returns 0 only when all
# expected pairs appeared exactly once and no disallowed edit was found.
check_file_diff() {
  local file="$1"
  local comment_kind="$2"
  local expected_spec="$3"

  if ! git --no-replace-objects cat-file -e "${base}:${file}" 2>/dev/null; then
    echo "  error: ${file} missing at base ${base}"
    return 1
  fi
  if ! git --no-replace-objects cat-file -e "${commit}:${file}" 2>/dev/null; then
    echo "  error: ${file} missing at commit ${commit}"
    return 1
  fi

  local diff_out
  diff_out=$(git --no-pager --literal-pathspecs diff --no-color --no-ext-diff --no-textconv -U0 --no-renames "$base" "$commit" -- "$file")

  printf '%s\n' "$diff_out" | SPEC="$expected_spec" awk -v file="$file" -v kind="$comment_kind" '
    BEGIN {
      n_exp = split(ENVIRON["SPEC"], pairs, "\n")
      exp_count = 0
      for (i = 1; i <= n_exp; i++) {
        if (pairs[i] == "") continue
        sep = index(pairs[i], "\037")
        if (sep == 0) {
          print "  internal error: malformed expected spec"
          failed = 1
          exit 1
        }
        exp_count++
        exp_del[exp_count] = substr(pairs[i], 1, sep - 1)
        exp_add[exp_count] = substr(pairs[i], sep + 1)
        exp_seen[exp_count] = 0
      }
      in_hunk = 0
      d_cnt = 0
      a_cnt = 0
      failed = 0
      comment_edits = ""
    }
    function is_comment(line) {
      if (line ~ /\\$/) return 0
      if (kind == "hash") {
        return (line ~ /^[[:space:]]*#/)
      }
      if (kind == "slash") {
        if (line ~ /^[[:space:]]*\/\/go:/) return 0
        return (line ~ /^[[:space:]]*\/\//)
      }
      return 0
    }
    function flush_hunk(    i, j, k, matched_del, matched_add, rem_d, rem_a, rem_d_n, rem_a_n) {
      if (!in_hunk) return
      delete matched_del
      delete matched_add
      for (k = 1; k <= exp_count; k++) {
        for (i = 1; i <= d_cnt; i++) {
          if (matched_del[i] || dels[i] != exp_del[k]) continue
          for (j = 1; j <= a_cnt; j++) {
            if (matched_add[j] || adds[j] != exp_add[k]) continue
            matched_del[i] = 1
            matched_add[j] = 1
            exp_seen[k]++
            break
          }
        }
      }
      rem_d_n = 0
      rem_a_n = 0
      for (i = 1; i <= d_cnt; i++) {
        if (!matched_del[i]) {
          rem_d_n++
          rem_d[rem_d_n] = dels[i]
        }
      }
      for (j = 1; j <= a_cnt; j++) {
        if (!matched_add[j]) {
          rem_a_n++
          rem_a[rem_a_n] = adds[j]
        }
      }
      if (rem_d_n > 0 || rem_a_n > 0) {
        if (rem_a_n == 0) {
          printf "  disallowed deletion-only hunk in %s\n", file
          failed = 1
        } else {
          ok = 1
          for (i = 1; i <= rem_d_n; i++) {
            if (!is_comment(rem_d[i])) {
              printf "  disallowed removed line in %s: %s\n", file, rem_d[i]
              ok = 0
            }
          }
          for (j = 1; j <= rem_a_n; j++) {
            if (!is_comment(rem_a[j])) {
              printf "  disallowed added line in %s: %s\n", file, rem_a[j]
              ok = 0
            }
          }
          if (!ok) {
            failed = 1
          } else {
            comment_edits = comment_edits "  comment edit (" file "):\n"
            for (i = 1; i <= rem_d_n; i++) {
              comment_edits = comment_edits "    - " rem_d[i] "\n"
            }
            for (j = 1; j <= rem_a_n; j++) {
              comment_edits = comment_edits "    + " rem_a[j] "\n"
            }
          }
        }
      }
      d_cnt = 0
      a_cnt = 0
      delete dels
      delete adds
    }
    /^@@ / {
      flush_hunk()
      in_hunk = 1
      next
    }
    /^--- / || /^\+\+\+ / || /^diff --git / || /^index / {
      next
    }
    /^old mode / || /^new mode / || /^Binary files / {
      printf "  disallowed diff header in %s: %s\n", file, $0
      failed = 1
      next
    }
    /^-/ {
      if (in_hunk) {
        d_cnt++
        dels[d_cnt] = substr($0, 2)
      }
      next
    }
    /^\+/ {
      if (in_hunk) {
        a_cnt++
        adds[a_cnt] = substr($0, 2)
      }
      next
    }
    END {
      flush_hunk()
      for (k = 1; k <= exp_count; k++) {
        if (exp_seen[k] != 1) {
          printf "  expected -v removal #%d in %s seen %d time(s), want 1\n", k, file, exp_seen[k]
          failed = 1
        }
      }
      if (comment_edits != "") {
        printf "%s", comment_edits
      } else if (!failed) {
        printf "  accepted comment edits (%s): none\n", file
      }
      exit failed
    }
  ' | cat -v
}

overall=0

# 1. makefile-precommit
mk_spec=$(printf '%s\037%s\n%s\037%s\n%s\037%s\n%s\037%s' \
  '	$(GOTEST) -tags test -race -v ./...' '	$(GOTEST) -tags test -race ./...' \
  '	$(call run_side_tests,product,-tags test -race -v)' '	$(call run_side_tests,product,-tags test -race)' \
  '	$(call run_side_tests,dev,-tags test -race -v)' '	$(call run_side_tests,dev,-tags test -race)' \
  '	@out=$$( { $(GOTEST) -tags test -race -v $(DOC_GUARD_PKGS) ; } 2>&1 ); status=$$?; \' '	@out=$$( { $(GOTEST) -tags test -race $(DOC_GUARD_PKGS) ; } 2>&1 ); status=$$?; \')

pc_spec=$(printf '%s\037%s' \
  '        entry: tools/without-git-exec-path.sh go test -tags test -race -v ./...' \
  '        entry: tools/without-git-exec-path.sh go test -tags test -race ./...')

mk_ok=0
mk_out=$(check_file_diff "Makefile" "hash" "$mk_spec") || mk_ok=1
pc_ok=0
pc_out=$(check_file_diff ".pre-commit-config.yaml" "hash" "$pc_spec") || pc_ok=1

if [ "$mk_ok" -eq 0 ] && [ "$pc_ok" -eq 0 ]; then
  echo "PASS makefile-precommit"
else
  echo "FAIL makefile-precommit"
  overall=1
fi
[ -n "$mk_out" ] && printf '%s\n' "$mk_out"
[ -n "$pc_out" ] && printf '%s\n' "$pc_out"

# 2. guard-test
gt_ok=0
gt_files=$(git --no-pager --literal-pathspecs diff --no-ext-diff --no-renames --name-only "$base" "$commit" -- internal/devguard internal/doctestutil)
if [ "$gt_files" != "internal/devguard/makefile_test.go" ]; then
  gt_ok=1
  gt_out=$(printf '  unexpected changed files under internal/devguard and internal/doctestutil:\n%s\n' "$gt_files" | cat -v)
else
  gt_spec=$(printf '%s\037%s' \
    '	const wantTest = "go test -tags test -race -v ./..."' \
    '	const wantTest = "go test -tags test -race ./..."')
  gt_out=$(check_file_diff "internal/devguard/makefile_test.go" "slash" "$gt_spec") || gt_ok=1
fi

if [ "$gt_ok" -eq 0 ]; then
  echo "PASS guard-test"
else
  echo "FAIL guard-test"
  overall=1
fi
[ -n "$gt_out" ] && printf '%s\n' "$gt_out"

# 3. contract-unchanged
cu_ok=0
cu_files=".claude/commands/fixpr.md .claude/commands/runpr.md internal/fixprguard/types.go"
for f in $cu_files; do
  if ! git --no-replace-objects cat-file -e "${base}:${f}" 2>/dev/null || ! git --no-replace-objects cat-file -e "${commit}:${f}" 2>/dev/null; then
    echo "  missing contract file: $f"
    cu_ok=1
  fi
done
if [ "$cu_ok" -eq 0 ]; then
  # shellcheck disable=SC2086
  if ! git --no-pager --literal-pathspecs diff --no-ext-diff --no-renames --quiet "$base" "$commit" -- $cu_files; then
    cu_ok=1
  fi
fi

if [ "$cu_ok" -eq 0 ]; then
  echo "PASS contract-unchanged"
else
  echo "FAIL contract-unchanged"
  overall=1
fi

exit "$overall"
