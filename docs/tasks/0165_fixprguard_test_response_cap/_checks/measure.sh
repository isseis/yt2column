#!/bin/bash
# Measures the peak resident size and wall time of internal/fixprguard's test
# binary before and after task 0165 (macOS, /usr/bin/time -l).
# usage: measure.sh <before-commit> <output-dir>
# <output-dir> must exist and lie outside the work tree. The "after" tree is
# the work tree, which must be clean. Only the directory this script makes
# with mktemp inside <output-dir> is removed when it ends.
set -u -o pipefail

[ $# -eq 2 ] || { echo "usage: measure.sh <before-commit> <output-dir>" >&2; exit 2; }
root=$(git rev-parse --show-toplevel) || exit 2
cd "$root" || exit 2
root=$(pwd -P)

# out-dir: the physical path of the output directory, not inside the work tree.
[ -d "$2" ] || { echo "STOP out-dir: $2 is not a directory" >&2; exit 2; }
out=$(CDPATH= cd -P -- "$2" && pwd -P) || { echo "STOP out-dir: cannot resolve $2" >&2; exit 2; }
[ -n "$out" ] || { echo "STOP out-dir: empty path" >&2; exit 2; }
d=$out
while :; do
  if [ "$d" -ef "$root" ]; then echo "STOP out-dir: $out is inside the work tree" >&2; exit 2; fi
  parent=$(dirname "$d")
  [ "$parent" = "$d" ] && break
  d=$parent
done

# clean-tree: the "after" tree must be HEAD.
[ -z "$(git status --porcelain --untracked-files=all)" ] || { echo "STOP clean-tree: the work tree has changes" >&2; exit 2; }

# goflags-empty: the saved GOFLAGS must be empty, or a build could gain -race.
goflags=$(env -u GOFLAGS go env GOFLAGS) || { echo "STOP goflags-empty: go env failed" >&2; exit 2; }
echo "go env GOFLAGS (GOFLAGS unset): '$goflags'"
[ -z "$goflags" ] || { echo "STOP goflags-empty: GOFLAGS is saved in the Go environment" >&2; exit 2; }

before=$(git rev-parse --verify "$1^{commit}") || { echo "STOP: bad before commit" >&2; exit 2; }
after=$(git rev-parse HEAD) || exit 2

tmp=$(mktemp -d "$out/measure.XXXXXX") || { echo "STOP: mktemp failed" >&2; exit 2; }
case "$tmp" in "$out"/measure.?*) ;; *) echo "STOP: unexpected mktemp path" >&2; exit 2 ;; esac
# cleanup: only the directory made above.
trap 'rm -rf -- "$tmp"' EXIT

CLEAN=(env -u GOGC -u GOMEMLIMIT -u GOMAXPROCS -u GOFLAGS -u GORACE)
mkdir "$tmp/before" "$tmp/bin" || exit 2
git archive "$before" | tar -x -C "$tmp/before" || { echo "STOP: cannot extract $before" >&2; exit 2; }

echo "before: $before"
echo "after:  $after"
echo "before go version: $(cd "$tmp/before" && "${CLEAN[@]}" go version)"
echo "after go version:  $(cd "$root" && "${CLEAN[@]}" go version)"
echo "first git on PATH: $(command -v git)"
echo "os: $(uname -srm); machine: $(sysctl -n machdep.cpu.brand_string 2>/dev/null || echo unknown)"
echo "build: env -u GOGC -u GOMEMLIMIT -u GOMAXPROCS -u GOFLAGS -u GORACE go test -c -tags test [-race] -o <bin> ./internal/fixprguard"
echo "run:   env -u GOGC -u GOMEMLIMIT -u GOMAXPROCS -u GOFLAGS -u GORACE /usr/bin/time -l -o <file> <bin>  (cwd: internal/fixprguard of the tree)"

for name in before after; do
  tree=$tmp/before; [ "$name" = after ] && tree=$root
  for mode in race norace; do
    flag=(); [ "$mode" = race ] && flag=(-race)
    (cd "$tree" && "${CLEAN[@]}" go test -c -tags test "${flag[@]}" -o "$tmp/bin/$name-$mode.test" ./internal/fixprguard) \
      || { echo "STOP: build of $name-$mode failed" >&2; exit 2; }
  done
done

for round in 1 2 3; do
  for variant in before-race after-race before-norace after-norace; do
    name=${variant%-*}
    tree=$tmp/before; [ "$name" = after ] && tree=$root
    (cd "$tree/internal/fixprguard" && "${CLEAN[@]}" /usr/bin/time -l -o "$tmp/time.txt" "$tmp/bin/$variant.test" >"$tmp/stdout.txt" 2>"$tmp/stderr.txt")
    rc=$?
    [ "$rc" -eq 0 ] || { echo "STOP test-exit: $variant exited $rc in round $round" >&2; tail -20 "$tmp/stdout.txt" | cat -v >&2; exit 2; }
    rss=$(awk '/maximum resident set size/ { print $1 }' "$tmp/time.txt")
    real=$(awk '$2 == "real" { print $1 }' "$tmp/time.txt")
    case "$rss" in ''|*[!0-9]*) echo "STOP record-format: no resident size for $variant" >&2; exit 2 ;; esac
    case "$real" in ''|*[!0-9.]*) echo "STOP record-format: no real time for $variant" >&2; exit 2 ;; esac
    echo "round=$round variant=$variant max_rss_bytes=$rss real_s=$real"
  done
done
echo "measure: DONE"
