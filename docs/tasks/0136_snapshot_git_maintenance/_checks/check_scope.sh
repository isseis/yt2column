#!/usr/bin/env bash
# check_scope.sh checks that the files this task's PR changes stay inside the
# range its requirements allow: the test code of cmd/yt2column and
# internal/mergepr (*_test.go, and the test_helpers_*.go files whose first
# line keeps them out of the product build) and this task's directory. A file
# outside that range fails the check, so no change to the product or to
# internal/snapshottest gets past it.
#
# Usage: check_scope.sh [<commit>]   (<commit> defaults to HEAD)
set -euo pipefail

readonly task_dir=docs/tasks/0136_snapshot_git_maintenance

target=${1:-HEAD}

# Read everything before deciding: a failure here must not read as a pass.
# Rename detection stays off, so a moved file shows as the deletion of its old
# path and the addition of its new one, and a product file moved into the task
# directory still fails on its old path.
base=$(git merge-base origin/main "$target")
commit=$(git rev-parse --verify "$target^{commit}")
changed=$(git diff --no-renames --name-only "$base" "$commit")

printf 'merge-base: %s\n' "$base"
printf 'commit: %s\n' "$commit"
printf 'changed files:\n'

status=0
while IFS= read -r path; do
	[ -n "$path" ] || continue
	printf '%s\n' "$path"
	case $path in
	"$task_dir"/*) ;;
	cmd/yt2column/*_test.go | internal/mergepr/*_test.go) ;;
	cmd/yt2column/test_helpers_*.go | internal/mergepr/test_helpers_*.go)
		# A test helper is test code only while its first line keeps it out
		# of the product build. A path the target commit does not have was
		# deleted there, and its name alone keeps it inside the range.
		if git rev-parse --verify --quiet "$commit:$path" >/dev/null; then
			if ! content=$(git show "$commit:$path"); then
				printf 'cannot read the test helper: %s\n' "$path" >&2
				status=1
				continue
			fi
			case ${content%%$'\n'*} in
			"//go:build test" | "//go:build test || integration") ;;
			*)
				printf 'test helper without a test build tag: %s\n' "$path" >&2
				status=1
				;;
			esac
		fi
		;;
	*)
		printf 'out of scope: %s\n' "$path" >&2
		status=1
		;;
	esac
done <<<"$changed"

if [ "$status" -ne 0 ]; then
	printf 'FAIL: changed files outside the allowed scope\n' >&2
	exit 1
fi
printf 'OK: all changed files are within scope\n'
