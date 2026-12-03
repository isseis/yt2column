#!/bin/bash
# doc_guard_tests.sh compares the tests make doc-guard runs at two commits,
# the PR's merge-base and its head:
#
#   bash docs/tasks/0140_dev_tool_test_split/_checks/doc_guard_tests.sh <merge-base> <head> <check>...
#
# Each commit's tree is extracted with git archive into a temporary
# directory, its DOC_GUARD_PKGS is read from its Makefile, and the top-level
# tests of each of those packages are listed with `go test -tags test -list`,
# the build tags of make doc-guard-ci, which CI runs.
#
# Checks (name them as arguments):
#   kept        every test doc-guard ran at the merge-base, except the script
#               tests of cmd/yt2column and of internal/devscripts, where they
#               moved to (scriptTests below), is a test of some
#               package of the head's DOC_GUARD_PKGS; a name several packages
#               share has at least as many tests of that name at the head
#   no_scripts  the head's DOC_GUARD_PKGS does not hold ./internal/devscripts,
#               and none of its packages holds a script test
#
# Exit status: 0 when every named check passes, 1 when one fails, 2 when an
# input cannot be read (never a pass). The extracted trees are removed on
# every exit.
set -u

# scriptTests are the script tests of cmd/yt2column at the start of the task's
# implementation (plan section 7, step 3-2).
scriptTests="TestReviewRecordsCoverage TestReviewRecordsUnreviewed TestReviewRecordsMode
TestReviewRecordsCrossCheck TestReviewRecordsFableAlias TestReviewRecordsReviewRange
TestCrossCheckKindTable TestHighReviewDecision TestADRCorrectionCandidates
TestCrossCheckStateCheckBlock TestFixtureSnapshotsMatchRebuilt
TestGitFixtureDisablesAutoMaintenance TestDecideLauncherRealDecide
TestDecideLauncherOfflineAndStdlibOnly TestDecideLauncherTreeIsolation
TestDecideLauncherNoWorktreeOrPathWrite TestDecideLauncherEnvAndCacheIsolation
TestDecideLauncherExitCodes TestDecideLauncherBash32"

[ $# -ge 3 ] || { echo "usage: $0 <merge-base> <head> kept|no_scripts..." >&2; exit 2; }
base=$(git rev-parse --verify --quiet "$1^{commit}") || { echo "ERROR: cannot resolve $1" >&2; exit 2; }
head=$(git rev-parse --verify --quiet "$2^{commit}") || { echo "ERROR: cannot resolve $2" >&2; exit 2; }
shift 2
for c in "$@"; do
	case $c in kept | no_scripts) ;; *) echo "ERROR: unknown check $c" >&2; exit 2 ;; esac
done

tmp=$(mktemp -d) || exit 2
trap 'chmod -R u+w "$tmp" 2>/dev/null; rm -rf "$tmp"' EXIT
printf 'print-doc-guard-pkgs:\n\t@printf "%%s\\n" $(DOC_GUARD_PKGS)\n' >"$tmp/print.mk" || exit 2

# list <side> <rev> writes "<package> <test>" lines for the doc-guard tests of
# rev to $tmp/<side>.tests and the package list to $tmp/<side>.pkgs.
list() {
	local side=$1 rev=$2 dir=$tmp/$1 pkg out
	mkdir "$dir" || return 2
	git archive --format=tar "$rev" | tar -x -C "$dir" || return 2
	make -s -C "$dir" --no-print-directory -f Makefile -f "$tmp/print.mk" print-doc-guard-pkgs >"$tmp/$side.pkgs" || return 2
	[ -s "$tmp/$side.pkgs" ] || return 2
	: >"$tmp/$side.tests"
	while read -r pkg; do
		out=$(cd "$dir" && go test -tags test -list '.*' "$pkg") || { printf '%s\n' "$out" | cat -v >&2; return 2; }
		printf '%s\n' "$out" | grep -q '^ok ' || return 2
		printf '%s\n' "$out" | awk -v pkg="$pkg" '/^Test/ { print pkg " " $0 }' >>"$tmp/$side.tests" || return 2
	done <"$tmp/$side.pkgs"
	[ -s "$tmp/$side.tests" ] || return 2
}

list base "$base" || { echo "ERROR: cannot list the doc-guard tests at $base" >&2; exit 2; }
list head "$head" || { echo "ERROR: cannot list the doc-guard tests at $head" >&2; exit 2; }

isScript() { printf '%s\n' $scriptTests | grep -qx -- "$1"; }

status=0
for c in "$@"; do
	failed=0
	case $c in
	kept)
		# Names are compared across packages (a test may move), so a name
		# several packages share must keep at least as many occurrences.
		: >"$tmp/base.kept" || exit 2
		while read -r pkg name; do
			if { [ "$pkg" = ./cmd/yt2column ] || [ "$pkg" = ./internal/devscripts ]; } && isScript "$name"; then continue; fi
			printf '%s %s\n' "$pkg" "$name" >>"$tmp/base.kept" || exit 2
		done <"$tmp/base.tests"
		awk '
			FNR == NR { head[$2]++; next }
			{ base[$2]++; where[$2] = where[$2] " " $1 }
			END {
				for (n in base) if (head[n] + 0 < base[n]) {
					printf "missing: %s (%d at the merge-base:%s; %d at the head)\n", n, base[n], where[n], head[n] + 0
					bad = 1
				}
				exit bad
			}' "$tmp/head.tests" "$tmp/base.kept" | sort
		case ${PIPESTATUS[0]} in 0) ;; 1) failed=1 ;; *) exit 2 ;; esac
		;;
	no_scripts)
		if grep -qx './internal/devscripts' "$tmp/head.pkgs"; then
			echo "DOC_GUARD_PKGS holds ./internal/devscripts"
			failed=1
		fi
		while read -r pkg name; do
			if isScript "$name"; then
				echo "script test in doc-guard: $pkg $name"
				failed=1
			fi
		done <"$tmp/head.tests"
		;;
	esac
	if [ $failed -eq 0 ]; then echo "PASS $c"; else echo "FAIL $c"; status=1; fi
done
echo "doc-guard tests: $(wc -l <"$tmp/base.tests" | tr -d ' ') at the merge-base, $(wc -l <"$tmp/head.tests" | tr -d ' ') at the head"
exit $status
