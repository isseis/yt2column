#!/bin/bash
set -euo pipefail

tmp_dir=""
created_file=""

cleanup() {
  if [ -n "$created_file" ] && [ -e "$created_file" ]; then
    rm -f "$created_file"
  fi
  if [ -n "$tmp_dir" ] && [ -d "$tmp_dir" ]; then
    rm -rf "$tmp_dir"
  fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP

tmp_dir=$(mktemp -d "${TMPDIR:-/tmp}/failure-tail.XXXXXX")

# 1. package: pick the first package with test files from go list -tags test ./...
if ! go list -tags test -f $'{{.ImportPath}}\t{{.Name}}\t{{.Dir}}\t{{len .TestGoFiles}}\t{{len .XTestGoFiles}}' ./... > "$tmp_dir/pkgs.txt"; then
  echo "FAIL package: go list failed"
  exit 1
fi

target_pkg=""
target_name=""
target_dir=""
all_pkgs=""
while IFS=$'\t' read -r import_path pkg_name pkg_dir n_test n_xtest; do
  [ -z "$import_path" ] && continue
  all_pkgs="${all_pkgs}${import_path}"$'\n'
  if [ -z "$target_pkg" ] && [ $((n_test + n_xtest)) -gt 0 ]; then
    target_pkg="$import_path"
    target_name="$pkg_name"
    target_dir="$pkg_dir"
  fi
done < "$tmp_dir/pkgs.txt"

if [ -z "$target_pkg" ] || [ -z "$target_name" ] || [ -z "$target_dir" ]; then
  echo "FAIL package: no package with test files found"
  exit 1
fi

test_file="${target_dir}/zz_failure_tail_check_test.go"
if [ -e "$test_file" ]; then
  echo "FAIL package: target file already exists: $test_file"
  exit 1
fi

# Create the temporary failing test file without overwriting any existing file.
(
  set -C
  : > "$test_file"
)
created_file="$test_file"
cat > "$test_file" <<EOF
//go:build test

package ${target_name}

import "testing"

func TestFailureTailCheck(t *testing.T) {
	t.Error("intentional failure for tail check")
}
EOF
echo "PASS package: ${target_pkg} (${target_name})"

# 2. fail-lines: run make test and inspect the last 16,384 bytes of stdout+stderr
rc=0
make test > "$tmp_dir/stdout" 2> "$tmp_dir/stderr" || rc=$?
cat "$tmp_dir/stdout" "$tmp_dir/stderr" > "$tmp_dir/combined"
tail -c 16384 "$tmp_dir/combined" > "$tmp_dir/tail"

escape_ere() {
  printf '%s' "$1" | sed 's/[.[\*^$()+?{|\\]/\\&/g'
}
target_pkg_re=$(escape_ere "$target_pkg")

overall=0

fail_lines_ok=1
if [ "$rc" -eq 0 ]; then
  echo "FAIL fail-lines: make test exited 0"
  fail_lines_ok=0
else
  if ! grep -Eq '^--- FAIL: TestFailureTailCheck([[:space:]]|$)' "$tmp_dir/tail"; then
    echo "FAIL fail-lines: missing '--- FAIL: TestFailureTailCheck' in last 16384 bytes"
    fail_lines_ok=0
  fi
  if ! grep -Eq "^FAIL	${target_pkg_re}([[:space:]]|\$)" "$tmp_dir/tail"; then
    echo "FAIL fail-lines: missing 'FAIL<TAB>${target_pkg}' in last 16384 bytes"
    fail_lines_ok=0
  fi
fi

if [ "$fail_lines_ok" -eq 1 ]; then
  echo "PASS fail-lines: both failure lines present in last 16384 bytes (exit=${rc})"
else
  overall=1
fi

# 3. others-pass: no other failures, and every other package has an ok or ? line
others_ok=1
other_test_fails=$(grep -E '^--- FAIL:' "$tmp_dir/combined" | grep -Ev '^--- FAIL: TestFailureTailCheck([[:space:]]|$)' || true)
if [ -n "$other_test_fails" ]; then
  echo "FAIL others-pass: unexpected test failure lines found"
  others_ok=0
fi

other_pkg_fails=$(grep -E '^FAIL	' "$tmp_dir/combined" | grep -Ev "^FAIL	${target_pkg_re}([[:space:]]|\$)" || true)
if [ -n "$other_pkg_fails" ]; then
  echo "FAIL others-pass: unexpected package FAIL lines found"
  others_ok=0
fi

missing_pkgs=""
while IFS= read -r pkg; do
  [ -z "$pkg" ] && continue
  [ "$pkg" = "$target_pkg" ] && continue
  pkg_re=$(escape_ere "$pkg")
  if ! grep -Eq "^(ok|\?)[[:space:]]+${pkg_re}([[:space:]]|\$)" "$tmp_dir/combined"; then
    missing_pkgs="${missing_pkgs} ${pkg}"
  fi
done <<< "$all_pkgs"

if [ -n "$missing_pkgs" ]; then
  echo "FAIL others-pass: missing result lines for:${missing_pkgs}"
  others_ok=0
fi

if [ "$others_ok" -eq 1 ]; then
  echo "PASS others-pass: no other failures and all other packages reported ok or ?"
else
  overall=1
fi

exit "$overall"
