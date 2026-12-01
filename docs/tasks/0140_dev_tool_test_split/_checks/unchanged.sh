#!/bin/bash
# unchanged.sh checks that the parts of the CI workflow and the Makefile that
# task 0140 must not change are unchanged between two commits, the PR's
# merge-base and its head:
#
#   bash docs/tasks/0140_dev_tool_test_split/_checks/unchanged.sh <merge-base> <head>
#
# Checks:
#   ext_job      the extension job's if: lines in ci.yml, and
#                extension/scripts/has-extension-changes.sh and
#                extension/scripts/wasm-dep-dirs.sh, have no diff
#   lint_job     the lint job's diff in ci.yml is limited to its if: lines
#   always_jobs  the doc-guard and secret-scan jobs in ci.yml have no diff
#   make_test    the Makefile's test recipe has no diff
#
# Exit status: 0 when every check passes, 1 when one fails, 2 when an input
# cannot be read (never a pass). It reads the two commits only through git
# and writes only to a temporary directory it removes on every exit.
set -u

[ $# -eq 2 ] || { echo "usage: $0 <merge-base> <head>" >&2; exit 2; }
base=$(git rev-parse --verify --quiet "$1^{commit}") || { echo "ERROR: cannot resolve $1" >&2; exit 2; }
head=$(git rev-parse --verify --quiet "$2^{commit}") || { echo "ERROR: cannot resolve $2" >&2; exit 2; }
tmp=$(mktemp -d) || exit 2
trap 'rm -rf "$tmp"' EXIT

for side in base head; do
	rev=${!side}
	git show "$rev:.github/workflows/ci.yml" >"$tmp/$side.ci.yml" || { echo "ERROR: cannot read ci.yml at $rev" >&2; exit 2; }
	git show "$rev:Makefile" >"$tmp/$side.Makefile" || { echo "ERROR: cannot read Makefile at $rev" >&2; exit 2; }
done

# job prints the block of job $2 in workflow file $1: from its "  <job>:" line
# to the line before the next top-level job, or exits 2 when there is none.
job() {
	awk -v j="  $2:" '
		$0 == j { in_job = 1; found = 1; print; next }
		in_job && /^  [A-Za-z0-9_-]+:$/ { exit }
		in_job { print }
		END { if (!found) exit 2 }' "$1"
}

# recipe prints the Makefile rule of target $2 in $1: its "<target>:" line and
# the tab-indented lines after it, read past blank and comment lines, which
# make allows inside a recipe, or exits 2 when there is none. Blank and comment
# lines are printed only when a tab-indented line follows them, so the comment
# of the next target is not part of the rule.
recipe() {
	awk -v t="$2:" '
		$0 == t { in_rule = 1; found = 1; print; next }
		in_rule && /^\t/ { printf "%s", held; held = ""; print; next }
		in_rule && /^[[:space:]]*(#.*)?$/ { held = held $0 "\n"; next }
		in_rule { exit }
		END { if (!found) exit 2 }' "$1"
}

status=0
report() { # report <check> <0|1|2>
	case $2 in
	0) echo "PASS $1" ;;
	1) echo "FAIL $1"; [ $status -eq 0 ] && status=1 ;;
	*) echo "ERROR $1"; status=2 ;;
	esac
}

# compare <check> <base-file> <head-file>: 0 equal, 1 different (diff shown).
compare() {
	cmp -s "$2" "$3"
	case $? in 0) return 0 ;; 1) ;; *) return 2 ;; esac
	diff "$2" "$3" | cat -v
	return 1
}

# ext_job
check_ext() {
	local s
	for s in base head; do
		job "$tmp/$s.ci.yml" extension >"$tmp/$s.ext" || return 2
		grep '^    if:' "$tmp/$s.ext" >"$tmp/$s.ext.if" || return 2
	done
	compare ext_job "$tmp/base.ext.if" "$tmp/head.ext.if" || return $?
	git diff --quiet "$base" "$head" -- extension/scripts/has-extension-changes.sh extension/scripts/wasm-dep-dirs.sh
	case $? in 0) return 0 ;; 1) git diff --stat "$base" "$head" -- extension/scripts/ | cat -v; return 1 ;; *) return 2 ;; esac
}
check_ext; report ext_job $?

# lint_job
check_lint() {
	local s
	for s in base head; do
		job "$tmp/$s.ci.yml" lint >"$tmp/$s.lint" || return 2
		grep -v '^    if:' "$tmp/$s.lint" >"$tmp/$s.lint.rest"
		[ $? -le 1 ] || return 2
	done
	compare lint_job "$tmp/base.lint.rest" "$tmp/head.lint.rest"
}
check_lint; report lint_job $?

# always_jobs
check_always() {
	local s j r=0
	for j in doc-guard secret-scan; do
		for s in base head; do
			job "$tmp/$s.ci.yml" "$j" >"$tmp/$s.$j" || return 2
		done
		compare always_jobs "$tmp/base.$j" "$tmp/head.$j"
		case $? in 0) ;; 1) r=1 ;; *) return 2 ;; esac
	done
	return $r
}
check_always; report always_jobs $?

# make_test
check_make_test() {
	local s
	for s in base head; do
		recipe "$tmp/$s.Makefile" test >"$tmp/$s.test" || return 2
	done
	compare make_test "$tmp/base.test" "$tmp/head.test"
}
check_make_test; report make_test $?

exit $status
