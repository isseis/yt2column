#!/usr/bin/env bash
# Temporary script for task 0134 (see 02_architecture.md section 3.5).
#
# Usage, from the work tree's top level, after `git fetch origin main`:
#   compare.sh measure <outdir>   measure stage (about 15 minutes, run in a foreground terminal)
#   compare.sh judge <outdir>     judge stage (reads <outdir> and the work tree's test files)
#   compare.sh all <outdir>       measure, then judge
# <outdir> must be outside the work tree and is kept for the caller to delete.
# Exit codes: 0 every check passed, 1 a check failed, 2 undecidable (never 0).
set -u

PKGS=(cmd/yt2column internal/mergepr)
tmp=
TASK_DIR=docs/tasks/0134_serial_test_parallel
RUNS=3

undecided() { echo "UNDECIDABLE: $*" >&2; exit 2; }

# ---------------------------------------------------------------- measure
measure() {
  local out=$1 base head i tree rc t0 t1
  ((BASH_VERSINFO[0] >= 5)) || undecided "bash 5 or later is needed to read inherited signal dispositions"
  [[ -z "$(trap -p SIGINT SIGHUP SIGTERM)" ]] ||
    undecided "SIGINT, SIGHUP or SIGTERM is ignored (background or nohup run); run in a foreground terminal"
  [[ -z "$(git status --porcelain)" ]] || undecided "the work tree has uncommitted changes"
  mkdir -p "$out" || undecided "cannot create $out"
  [[ -z "$(ls -A "$out")" ]] || undecided "$out is not empty"
  base=$(git merge-base origin/main HEAD) || undecided "no merge-base with origin/main"
  head=$(git rev-parse HEAD) || undecided "no HEAD"
  tmp=$(mktemp -d) || undecided "mktemp failed"
  trap '[[ -z $tmp ]] || rm -rf "$tmp"' EXIT
  git clone -q "$PWD" "$tmp/base" && git -C "$tmp/base" checkout -q --detach "$base" || undecided "clone of base failed"
  git clone -q "$PWD" "$tmp/head" && git -C "$tmp/head" checkout -q --detach "$head" || undecided "clone of head failed"
  echo "$base" >"$out/base.commit"
  echo "$head" >"$out/head.commit"
  for tree in base head; do
    (cd "$tmp/$tree" && go test -tags test -race -count=1 -run '^$' ./... >/dev/null 2>&1) ||
      undecided "warm-up build failed in the $tree tree"
  done
  for i in $(seq "$RUNS"); do
    for tree in base head; do
      t0=$EPOCHREALTIME
      (cd "$tmp/$tree" && go test -tags test -race -count=1 -json ./... >"$out/$tree.$i.json" 2>"$out/$tree.$i.err")
      rc=$?
      t1=$EPOCHREALTIME
      echo "$rc" >"$out/$tree.$i.rc"
      awk -v a="$t0" -v b="$t1" 'BEGIN { printf "%.1f\n", b - a }' >"$out/$tree.$i.sec"
      echo "run $i $tree: $(cat "$out/$tree.$i.sec")s (go test exit $rc)"
    done
  done
  # Each package alone, alternating base and head (AC-01).
  for i in $(seq "$RUNS"); do
    for tree in base head; do
      for pkg in "${PKGS[@]}"; do
        t0=$EPOCHREALTIME
        (cd "$tmp/$tree" && go test -tags test -race -count=1 "./$pkg" >/dev/null 2>&1) || undecided "go test ./$pkg failed in the $tree tree"
        t1=$EPOCHREALTIME
        awk -v a="$t0" -v b="$t1" 'BEGIN { printf "%.1f\n", b - a }' >"$out/pkg.$tree.${pkg//\//_}.$i.sec"
        echo "pkg $pkg run $i $tree: $(cat "$out/pkg.$tree.${pkg//\//_}.$i.sec")s"
      done
    done
  done
  (cd "$tmp/head" && go test -tags test -list '^Test' "${PKGS[@]/#/./}") >"$out/list.txt" || undecided "-list failed"
  git diff --name-status --no-renames "$base" "$head" >"$out/names.txt" || undecided "git diff failed"
  git diff -U0 "$base" "$head" -- 'cmd/yt2column/*_test.go' 'internal/mergepr/*_test.go' >"$out/testdiff.txt" ||
    undecided "git diff of test files failed"
}

# ------------------------------------------------------------------ judge
fail=0
bad() { echo "FAIL: $*"; fail=1; }
median() { sort -n | awk '{ v[NR] = $1 } END { print v[int((NR + 1) / 2)] }'; }
# timing_ok FILE...: each file holds exactly one positive number.
timing_ok() {
  local f
  for f in "$@"; do
    [[ $(wc -l <"$f") -eq 1 && $(<"$f") =~ ^[0-9]+(\.[0-9]+)?$ ]] && awk -v v="$(<"$f")" 'BEGIN { exit !(v > 0) }' ||
      undecided "$f is not one positive number"
  done
}

judge() {
  local out=$1 tree i f
  for f in base.commit head.commit list.txt names.txt testdiff.txt; do
    [[ -f "$out/$f" ]] || undecided "missing $out/$f"
  done
  for tree in base head; do
    for i in $(seq "$RUNS"); do
      for f in json sec rc; do [[ -f "$out/$tree.$i.$f" ]] || undecided "missing $out/$tree.$i.$f"; done
    done
  done
  echo "base commit: $(cat "$out/base.commit")"
  echo "head commit: $(cat "$out/head.commit")"

  # AC-01: each package alone is shorter in the head tree than in the base tree.
  # The ./... median ratio is printed for the record and is not judged.
  local bm hm pkg key
  timing_ok "$out"/base.?.sec "$out"/head.?.sec
  bm=$(cat "$out"/base.?.sec | median)
  hm=$(cat "$out"/head.?.sec | median)
  [[ -n "$bm" && -n "$hm" ]] || undecided "no timings"
  echo "AC-01 ./... times: base [$(cat "$out"/base.?.sec | tr '\n' ' ')] head [$(cat "$out"/head.?.sec | tr '\n' ' ')]"
  awk -v b="$bm" -v h="$hm" 'BEGIN { printf "AC-01 ./... medians (not judged): base %.1fs head %.1fs ratio %.3f\n", b, h, h / b }'
  for pkg in "${PKGS[@]}"; do
    key=${pkg//\//_}
    for i in $(seq "$RUNS"); do
      for tree in base head; do [[ -f "$out/pkg.$tree.$key.$i.sec" ]] || undecided "missing $out/pkg.$tree.$key.$i.sec"; done
    done
    timing_ok "$out"/pkg.base."$key".?.sec "$out"/pkg.head."$key".?.sec
    bm=$(cat "$out"/pkg.base."$key".?.sec | median)
    hm=$(cat "$out"/pkg.head."$key".?.sec | median)
    echo "AC-01 $pkg alone: base [$(cat "$out"/pkg.base."$key".?.sec | tr '\n' ' ')] head [$(cat "$out"/pkg.head."$key".?.sec | tr '\n' ' ')]"
    awk -v b="$bm" -v h="$hm" -v p="$pkg" 'BEGIN { printf "AC-01 %s alone medians: base %.1fs head %.1fs ratio %.3f\n", p, b, h, h / b }'
    awk -v b="$bm" -v h="$hm" 'BEGIN { exit !(b > 0 && h < b) }' || bad "AC-01 $pkg alone: head median is not shorter than base median"
  done

  # AC-03: no failure, and the same pass and skip name sets in all six runs.
  for tree in base head; do
    for i in $(seq "$RUNS"); do
      f="$out/$tree.$i.json"
      [[ $(<"$out/$tree.$i.rc") == 0 ]] || bad "AC-03 go test exited $(<"$out/$tree.$i.rc") in $tree run $i"
      jq -e -s 'any(.[]; .Test == null and .Package != null and (.Action | IN("pass", "fail", "skip")))' "$f" >/dev/null ||
        undecided "$f holds no package result"
      if jq -e -s 'any(.[]; .Action == "fail")' "$f" >/dev/null; then bad "AC-03 $tree run $i has a failing test or package"; fi
      # Subtest names can hold a temporary directory's random number or a
      # commit ID that differs in every run; mask them before comparing.
      jq -r 'select(.Test != null and (.Action | IN("pass", "skip"))) | "\(.Action) \(.Package) \(.Test)"' "$f" |
        sed -E 's/-g[0-9a-f]{12}/-gH/g; s/[0-9]{6,}/N/g' | sort -u >"$out/$tree.$i.names"
      [[ -s "$out/$tree.$i.names" ]] || undecided "$f holds no test results"
    done
  done
  for f in "$out"/*.?.names; do
    cmp -s "$f" "$out/base.1.names" || bad "AC-03 name set of $(basename "$f") differs from base.1"
  done
  echo "AC-03 names per run: $(wc -l <"$out/base.1.names") (pass+skip), skipped:"
  grep '^skip ' "$out/head.1.names" | sed 's/^/  /'

  # AC-05: changed files.
  echo "AC-05 changed files:"
  cat -v "$out/names.txt" | sed 's/^/  /'
  while IFS=$'\t' read -r st path; do
    [[ $st == M || $st == A ]] || { bad "AC-05 status $st for $path"; continue; }
    case $path in
      cmd/yt2column/*/* | internal/mergepr/*/*) bad "AC-05 $path is not directly under the package" ;;
      cmd/yt2column/*_test.go | internal/mergepr/*_test.go) ;;
      cmd/yt2column/test_helpers*.go | internal/mergepr/test_helpers*.go)
        grep -qx '//go:build test' "$path" || bad "AC-05 $path lacks a //go:build test line" ;;
      "$TASK_DIR"/*) ;;
      *) bad "AC-05 $path is not an allowed file" ;;
    esac
  done <"$out/names.txt"

  # AC-11: test-file diff lines. Print every line that is not an allowed kind.
  local file="" line
  echo "AC-11 diff lines outside the allowed kinds (read against the AC-09 record):"
  while IFS= read -r line; do
    case $line in
      'diff --git '*) file=${line##* b/} ;;
      '+++'* | '---'* | '@@'*) ;;
      [+-]*)
        if [[ $line == $'+\tt.Parallel()' ||
          $line =~ ^\+[[:space:]]*//\ Serial:\  ||
          $line == $'+\trequireSerial(t)' ]]; then
          continue
        fi
        case $file in
          internal/mergepr/protocolcheck_test.go | internal/mergepr/corrections_test.go | internal/mergepr/mergemain_test.go | \
            cmd/yt2column/deadcode_test.go | cmd/yt2column/makefile_test.go)
            printf '  %s: %s\n' "$file" "$line" | cat -v ;;
          *) bad "AC-11 $file: $(printf '%s' "$line" | cat -v)" ;;
        esac ;;
    esac
  done <"$out/testdiff.txt"

  # AC-06: every listed test that does not call t.Parallel() has a Serial: line.
  local pkg=0 names=() name
  echo "AC-06 serial tests (package, test, reason):"
  while IFS= read -r line; do
    if [[ $line == ok* || $line == FAIL* ]]; then
      pkg=$((pkg + 1))
      for name in "${names[@]}"; do
        judge_serial "${PKGS[$((pkg - 1))]}" "$name"
      done
      names=()
    elif [[ $line == Test* ]]; then
      names+=("$line")
    else
      undecided "unexpected line in list.txt: $line"
    fi
  done <"$out/list.txt"
  ((pkg == ${#PKGS[@]})) || undecided "list.txt names $pkg packages"
}

# judge_serial <package dir> <test name>: print the Serial: reason of a serial test, or fail.
judge_serial() {
  local dir=$1 name=$2 loc file start end doc
  loc=$(grep -n "^func $name(" "$dir"/*_test.go) || undecided "no function $name in $dir"
  [[ $(printf '%s\n' "$loc" | wc -l) -eq 1 ]] || undecided "several functions named $name in $dir"
  file=${loc%%:*}
  start=$(printf '%s' "${loc#*:}" | cut -d: -f1)
  end=$(awk -v s="$start" 'NR > s && /^}/ { print NR; exit }' "$file")
  [[ -n $end ]] || undecided "no end of $name in $file"
  if awk -v s="$start" -v e="$end" 'NR > s && NR < e && /^\tt\.Parallel\(\)$/ { found = 1 } END { exit !found }' "$file"; then
    return
  fi
  doc=$(awk -v s="$start" 'NR < s { if ($0 ~ /^\/\//) buf = buf $0 "\n"; else buf = "" } END { printf "%s", buf }' "$file" |
    grep '^// Serial: ' | head -1)
  if [[ -z $doc ]]; then
    bad "AC-06 $dir $name has no Serial: comment"
  else
    printf '  %s | %s | %s\n' "$dir" "$name" "${doc#// Serial: }" | cat -v
  fi
}

main() {
  local mode=${1:-} out=${2:-}
  [[ -n $out ]] || undecided "usage: compare.sh measure|judge|all <outdir>"
  [[ $out == /* ]] || out=$PWD/$out
  [[ $out != "$PWD"/* ]] || undecided "<outdir> must be outside the work tree"
  [[ -f go.mod && -d $TASK_DIR ]] || undecided "run from the work tree's top level"
  case $mode in
    measure) measure "$out" ;;
    judge) judge "$out" ;;
    all) measure "$out" && judge "$out" ;;
    *) undecided "unknown mode: $mode" ;;
  esac
  if ((fail)); then echo "RESULT: FAIL"; exit 1; fi
  [[ $mode == measure ]] || echo "RESULT: PASS"
  exit 0
}
main "$@"
