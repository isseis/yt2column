#!/bin/bash
# test_cache.sh checks that the packages the task moved tests into keep using
# Go's test result cache when a product-only package changes:
#
#   bash docs/tasks/0140_dev_tool_test_split/_checks/test_cache.sh <package>...
#
# with the moved packages as arguments (such as ./internal/devguard). It runs
# `go test -tags test -race -v ./...`, changes the message of a package-level
# error of internal/writer (a product-only package whose file no instruction
# document links to) to a message new on every run, so no result an earlier
# run cached matches it, runs the same command again, and restores the file,
# with its modification time, on every exit.
#
# Check:
#   cached  in the second run, the result line of each named package is
#           "(cached)", and internal/writer's is not (so the change reached
#           the compiled code)
#
# Exit status: 0 when the check passes, 1 when it fails, 2 when it cannot be
# decided (never a pass).
set -u

[ $# -ge 1 ] || { echo "usage: $0 <package>..." >&2; exit 2; }
top=$(git rev-parse --show-toplevel) || exit 2
cd "$top" || exit 2

probe=internal/writer/errors.go
old='ErrMissingCallTime = errors.New("artifact record has no call time")'
token=$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n') || exit 2
[ ${#token} = 16 ] || { echo "ERROR: cannot make a probe token" >&2; exit 2; }
new="ErrMissingCallTime = errors.New(\"artifact record has no call time (test_cache probe $token)\")"
git diff --quiet HEAD -- "$probe" || { echo "ERROR: $probe has uncommitted changes" >&2; exit 2; }
[ "$(grep -cF -- "$old" "$probe")" = 1 ] || { echo "ERROR: $probe does not hold the probe line once" >&2; exit 2; }

tmp=$(mktemp -d) || exit 2
cp -p "$probe" "$tmp/probe.orig" || exit 2
trap 'if cp -p "$tmp/probe.orig" "$probe"; then rm -rf "$tmp"; else echo "ERROR: could not restore $probe; its original is $tmp/probe.orig" >&2; exit 2; fi' EXIT
trap 'exit 2' INT TERM HUP

# one <package> prints the import path of the one package the argument names,
# or fails when it names none or more than one (a pattern such as ./x/...).
one() {
	local out
	out=$(go list -tags test "$1" 2>/dev/null) || { echo "ERROR: go list $1 failed" >&2; return 2; }
	case $out in
	"" | *$'\n'* | *[[:space:]]*) echo "ERROR: $1 does not name exactly one package" | cat -v >&2; return 2 ;;
	esac
	printf '%s\n' "$out"
}

writer=$(one ./internal/writer) || exit 2
paths=()
for p in "$@"; do
	path=$(one "$p") || exit 2
	paths+=("$path")
done

# result <log> <import path> prints the package's last result line of the log:
# an "ok" or "FAIL" line whose second field is the import path, compared as a
# fixed string.
result() { awk -v p="$2" '($1 == "ok" || $1 == "FAIL") && $2 == p { line = $0 } END { if (line != "") print line }' "$1"; }

go test -tags test -race -v ./... >"$tmp/run1.log" 2>&1
for path in "${paths[@]}"; do
	line=$(result "$tmp/run1.log" "$path")
	case $line in ok*) ;; *) echo "ERROR: the first run has no passing result for $path: $line" | cat -v >&2; exit 2 ;; esac
done

f=$(sed "s|$old|$new|" "$probe") || exit 2
printf '%s\n' "$f" >"$probe" || exit 2
[ "$(grep -cF -- "$new" "$probe")" = 1 ] || { echo "ERROR: the probe change did not apply" >&2; exit 2; }

go test -tags test -race -v ./... >"$tmp/run2.log" 2>&1
line=$(result "$tmp/run2.log" "$writer")
case $line in
*"(cached)"*) echo "ERROR: $writer is cached in the second run, so the change did not reach the compiled code" >&2; exit 2 ;;
ok*) ;;
*) echo "ERROR: the second run has no passing result for $writer: $line" | cat -v >&2; exit 2 ;;
esac

status=0
for path in "${paths[@]}"; do
	line=$(result "$tmp/run2.log" "$path")
	printf '%s\n' "$line" | cat -v
	case $line in
	ok*"(cached)"*) ;;
	"") echo "ERROR: the second run has no result line for $path" >&2; exit 2 ;;
	*) status=1 ;;
	esac
done
if [ $status -eq 0 ]; then echo "PASS cached"; else echo "FAIL cached"; fi
exit $status
