#!/usr/bin/env bash
# decide-launcher.sh extracts the Go decision tool (cmd/decide) from a
# resolved commit via git plumbing, builds it in an isolated environment with
# a per-command-run build cache, executes it with that commit as origin/main,
# and removes its temporary directory on every exit path.
#
# Usage: bash decide-launcher.sh --run <run-id> <commit> <subcommand> [<argument>...]
#
#   --run <run-id>   command-run identifier ([A-Za-z0-9._-]{1,64}, not starting
#                    with "."); selects the per-run GOCACHE subdirectory under
#                    ${TMPDIR:-/tmp}/decide-launcher-cache-<uid>
#   <commit>         resolved origin/main commit (40 lowercase hex digits)
#   <subcommand>...  passed verbatim to decide after <commit>
#
# Exit status contract:
#   0, 1   decide completed and exited with 0 or 1; stdout is decide's stdout
#   2      launch or execution failure (bad arguments, git failure, rejected
#          tree entry, abnormal decide exit such as panic, or signal)
#   3      build failure (no-go, temp-dir, go-build, exec); stdout is empty
#          and the first line of stderr is:
#            decide-launcher: build failed: <reason>
#
# This launcher makes no review decision, reads no work tree source files,
# writes nothing inside the work tree or PATH, connects to no network, and
# uses no bash feature newer than 3.2.

# Re-exec in a clean environment keeping only PATH, HOME, and TMPDIR.
if [[ ${DECIDE_LAUNCHER_CLEAN_ENV-} != "$$" ]]; then
	exec env -i DECIDE_LAUNCHER_CLEAN_ENV=$$ PATH="${PATH:-}" HOME="${HOME:-}" TMPDIR="${TMPDIR:-}" \
		"${BASH:-bash}" --noprofile --norc "$0" "$@" </dev/null
fi
unset DECIDE_LAUNCHER_CLEAN_ENV

set -u -o pipefail
export LC_ALL=C

CALLER_PATH=${PATH:-}
CALLER_HOME=${HOME:-}
CALLER_TMPDIR=${TMPDIR:-}

for name in ${!GIT_@}; do
	unset "$name"
done
unset -f git go mktemp mkdir rm find touch id cat ls printf env pwd cd 2>/dev/null || true

# Fixed set of repository paths extracted from <commit>. Kept in sync with
# ./cmd/decide's non-standard transitive dependencies by
# internal/devscripts/decide_launcher_test.go.
EXTRACT_PATHS=(
	go.mod
	cmd/decide
	internal/decide
	internal/modelpattern
	internal/harnessmapping
	internal/planmarker
	internal/cmdrunner
	internal/tasknaming
	internal/fixprroute
	internal/strictjson
	internal/gitstate
	internal/gitmerge
	internal/relayinputs
)

EXIT_CODE=2
WORK_DIR=""
CHILD_PID=""

cleanup() {
	local pid=$CHILD_PID
	CHILD_PID=""
	if [ -n "$pid" ]; then
		kill "$pid" 2>/dev/null || true
		wait "$pid" 2>/dev/null || true
	fi
	local dir=$WORK_DIR
	WORK_DIR=""
	if [ -n "$dir" ] && [ -d "$dir" ]; then
		if ! rm -rf -- "$dir" 2>/dev/null; then
			printf 'decide-launcher: failed to remove temporary directory %s\n' "$dir" >&2
		fi
	fi
}

on_signal() {
	trap - EXIT
	EXIT_CODE=2
	cleanup
	exit 2
}

trap cleanup EXIT
trap on_signal INT TERM HUP

fail_launch() {
	printf 'decide-launcher: %s\n' "$1" >&2
	EXIT_CODE=2
	exit 2
}

fail_build() {
	local reason=$1 detail=${2-}
	printf 'decide-launcher: build failed: %s\n' "$reason" >&2
	if [ -n "$detail" ]; then
		printf 'decide-launcher: %s\n' "$detail" >&2
	fi
	EXIT_CODE=3
	exit 3
}

g() {
	env -i \
		PATH="$CALLER_PATH" \
		HOME="$CALLER_HOME" \
		TMPDIR="$CALLER_TMPDIR" \
		LC_ALL=C \
		GIT_CONFIG_NOSYSTEM=1 \
		GIT_CONFIG_GLOBAL=/dev/null \
		GIT_ATTR_NOSYSTEM=1 \
		GIT_NO_REPLACE_OBJECTS=1 \
		GIT_GRAFT_FILE=/dev/null \
		GIT_NO_LAZY_FETCH=1 \
		GIT_ALLOW_PROTOCOL= \
		GIT_TERMINAL_PROMPT=0 \
		GIT_OPTIONAL_LOCKS=0 \
		git \
		--no-pager \
		--no-replace-objects \
		-c core.fsmonitor=false \
		-c core.sshCommand=ssh \
		-c protocol.ext.allow=never \
		-c gc.auto=0 \
		-c maintenance.auto=false \
		-c color.ui=false \
		-c advice.graftFileDeprecated=false \
		"$@"
}

is_valid_run_id() {
	local id=$1
	[ "${#id}" -ge 1 ] && [ "${#id}" -le 64 ] || return 1
	case $id in
	.*) return 1 ;;
	esac
	[[ $id =~ ^[A-Za-z0-9_-][A-Za-z0-9._-]*$ ]]
}

is_hex40() {
	local h=$1
	[ "${#h}" -eq 40 ] && [[ $h =~ ^[0-9a-f]+$ ]]
}

is_inside_dir() {
	local candidate=$1 forbidden=$2
	[ -n "$forbidden" ] || return 1
	if [ "$candidate" = "$forbidden" ]; then
		return 0
	fi
	case $candidate in
	"$forbidden"/*) return 0 ;;
	esac
	return 1
}

is_dir_owner_only_writable() {
	local dir=$1 line perm
	[ ! -L "$dir" ] && [ -d "$dir" ] && [ -O "$dir" ] || return 1
	line=$(ls -ld -- "$dir" 2>/dev/null) || return 1
	perm=${line%% *}
	[ "${#perm}" -ge 10 ] || return 1
	[ "${perm:0:1}" = "d" ] || return 1
	[ "${perm:5:1}" = "-" ] && [ "${perm:8:1}" = "-" ]
}

# Step 3a: validate argument syntax before checking go or invoking git.
[ "$#" -ge 4 ] || fail_launch "usage: decide-launcher.sh --run <run-id> <commit> <subcommand> [<argument>...]"
[ "$1" = "--run" ] || fail_launch "first argument must be --run"
RUN_ID=$2
COMMIT=$3
shift 3
[ -n "$1" ] || fail_launch "missing subcommand"
is_valid_run_id "$RUN_ID" || fail_launch "invalid --run identifier"
is_hex40 "$COMMIT" || fail_launch "commit must be 40 lowercase hex digits"

# Step 4: verify go is on PATH before running git so environments without Go
# fail immediately with exit 3 (no-go). Resolve any relative PATH entry to an
# absolute executable path before cd-ing into SRC_DIR.
GO_BIN=$(command -v go 2>/dev/null) || fail_build no-go "go is not on PATH"
case $GO_BIN in
/*) ;;
*/*)
	GO_BIN_DIR=$(cd -- "${GO_BIN%/*}" 2>/dev/null && pwd -P) ||
		fail_build no-go "cannot resolve go executable directory"
	GO_BIN="${GO_BIN_DIR}/${GO_BIN##*/}"
	;;
*)
	fail_build no-go "cannot resolve go executable path"
	;;
esac

# Step 3b: verify git repository and that <commit> names a commit object.
TOP=$(g rev-parse --show-toplevel 2>/dev/null) || fail_launch "not inside a git work tree"
TOP_REAL=$(cd -- "$TOP" 2>/dev/null && pwd -P) || fail_launch "cannot resolve work tree top level"
GIT_DIR_RAW=$(g rev-parse --git-dir 2>/dev/null) || fail_launch "cannot determine git directory"
GIT_DIR_REAL=$(cd -- "$GIT_DIR_RAW" 2>/dev/null && pwd -P) || fail_launch "cannot resolve git directory"
GIT_COMMON_RAW=$(g rev-parse --git-common-dir 2>/dev/null) || GIT_COMMON_RAW=""
GIT_COMMON_REAL=""
if [ -n "$GIT_COMMON_RAW" ]; then
	GIT_COMMON_REAL=$(cd -- "$GIT_COMMON_RAW" 2>/dev/null && pwd -P) || GIT_COMMON_REAL=""
fi

COMMIT_TYPE=$(g cat-file -t "$COMMIT" 2>/dev/null) || fail_launch "commit object not found: $COMMIT"
[ "$COMMIT_TYPE" = "commit" ] || fail_launch "object is not a commit: $COMMIT"

check_outside_repo() {
	local p=$1
	if is_inside_dir "$p" "$TOP_REAL" || is_inside_dir "$p" "$GIT_DIR_REAL" || is_inside_dir "$p" "$GIT_COMMON_REAL"; then
		return 1
	fi
	return 0
}

# Step 5: validate TMPDIR lies outside the repository before creating any
# temporary directory, then prepare per-run build cache.
BASE_TMP=${CALLER_TMPDIR:-/tmp}
BASE_TMP_REAL=$(cd -- "$BASE_TMP" 2>/dev/null && pwd -P) ||
	fail_build temp-dir "temporary directory base does not exist or is not accessible"
check_outside_repo "$BASE_TMP_REAL" ||
	fail_build temp-dir "temporary directory is inside work tree or git directory"
if [ "$BASE_TMP_REAL" = "/" ]; then
	BASE_TMP_NORM=""
else
	BASE_TMP_NORM=${BASE_TMP_REAL%/}
fi

WORK_DIR=$(mktemp -d "${BASE_TMP_NORM}/decide-launcher.XXXXXX" 2>/dev/null) ||
	fail_build temp-dir "cannot create temporary directory"
WORK_DIR_REAL=$(cd -- "$WORK_DIR" 2>/dev/null && pwd -P) ||
	fail_build temp-dir "cannot resolve temporary directory"
WORK_DIR=$WORK_DIR_REAL
check_outside_repo "$WORK_DIR_REAL" ||
	fail_build temp-dir "temporary directory is inside work tree or git directory"
if ! ( : >"$WORK_DIR/.write-check" ) 2>/dev/null || ! rm -f -- "$WORK_DIR/.write-check" 2>/dev/null; then
	fail_build temp-dir "temporary directory is not writable"
fi

UID_NUM=$(id -u 2>/dev/null) || fail_build temp-dir "cannot determine user ID"
[[ $UID_NUM =~ ^[0-9]+$ ]] || fail_build temp-dir "unexpected user ID"

CACHE_ROOT="${BASE_TMP_NORM}/decide-launcher-cache-${UID_NUM}"
if [ ! -e "$CACHE_ROOT" ] && [ ! -L "$CACHE_ROOT" ]; then
	mkdir -m 0700 -- "$CACHE_ROOT" 2>/dev/null || true
fi
is_dir_owner_only_writable "$CACHE_ROOT" ||
	fail_build temp-dir "cache root is missing, a symlink, or not owner-only writable"
CACHE_ROOT_REAL=$(cd -- "$CACHE_ROOT" 2>/dev/null && pwd -P) ||
	fail_build temp-dir "cannot resolve cache root"
check_outside_repo "$CACHE_ROOT_REAL" ||
	fail_build temp-dir "cache root is inside work tree or git directory"

RUN_DIR="${CACHE_ROOT_REAL}/${RUN_ID}"
if [ ! -e "$RUN_DIR" ] && [ ! -L "$RUN_DIR" ]; then
	mkdir -m 0700 -- "$RUN_DIR" 2>/dev/null || true
fi
is_dir_owner_only_writable "$RUN_DIR" ||
	fail_build temp-dir "run cache directory is missing, a symlink, or not owner-only writable"
RUN_DIR_REAL=$(cd -- "$RUN_DIR" 2>/dev/null && pwd -P) ||
	fail_build temp-dir "cannot resolve run cache directory"
check_outside_repo "$RUN_DIR_REAL" ||
	fail_build temp-dir "run cache directory is inside work tree or git directory"
touch -- "$RUN_DIR_REAL" 2>/dev/null ||
	fail_build temp-dir "cannot update run cache directory timestamp"
PROBE_FILE="$RUN_DIR_REAL/.write-check.$$"
if ! ( : >"$PROBE_FILE" ) 2>/dev/null || ! rm -f -- "$PROBE_FILE" 2>/dev/null; then
	fail_build temp-dir "run cache directory is not writable"
fi

# GC: remove sibling run directories in CACHE_ROOT_REAL untouched for >24h.
# Output and errors are discarded so GC never alters exit status or stderr.
gc_expired_caches() {
	local entry base
	shopt -s nullglob dotglob
	for entry in "$CACHE_ROOT_REAL"/*; do
		base=${entry##*/}
		[ "$base" != "$RUN_ID" ] || continue
		is_valid_run_id "$base" || continue
		is_dir_owner_only_writable "$entry" || continue
		if [ -n "$(find "$entry" -maxdepth 0 -mmin +1440 2>/dev/null)" ]; then
			rm -rf -- "$entry" 2>/dev/null || true
		fi
	done
	shopt -u nullglob dotglob
}
gc_expired_caches >/dev/null 2>&1 || true

# Step 6: extract go.mod and non-test .go files directly under EXTRACT_PATHS
# via git plumbing (ls-tree --full-tree and cat-file blob).
SRC_DIR="$WORK_DIR/src"
mkdir -p -- "$SRC_DIR" 2>/dev/null || fail_build temp-dir "cannot create source directory"

LS_FILE="$WORK_DIR/ls-tree.out"
if ! g ls-tree -r -z --full-tree "$COMMIT" -- "${EXTRACT_PATHS[@]}" >"$LS_FILE" 2>/dev/null; then
	fail_launch "git ls-tree failed"
fi

is_allowed_extract_path() {
	local rel=$1 pkg rest
	if [ "$rel" = "go.mod" ]; then
		return 0
	fi
	for pkg in "${EXTRACT_PATHS[@]}"; do
		[ "$pkg" != "go.mod" ] || continue
		case $rel in
		"$pkg"/*.go)
			rest=${rel#"$pkg"/}
			case $rest in
			*/* | *_test.go) return 1 ;;
			*) return 0 ;;
			esac
			;;
		esac
	done
	return 1
}

TAB=$(printf '\t')
HAVE_GOMOD=0
while IFS= read -r -d '' entry; do
	case $entry in
	*"$TAB"*) ;;
	*) fail_launch "malformed ls-tree entry" ;;
	esac
	meta=${entry%%"$TAB"*}
	rel=${entry#*"$TAB"}
	IFS=' ' read -r mode objtype oid extra <<<"$meta"
	[ -z "${extra-}" ] && is_hex40 "$oid" || fail_launch "malformed ls-tree metadata"

	# Reject forbidden characters, dot segments, symlinks, and submodules.
	[[ $rel =~ ^[A-Za-z0-9._/-]+$ ]] || fail_launch "rejected path characters: $rel"
	case "/$rel/" in
	*//* | */./* | */../*) fail_launch "rejected path segment: $rel" ;;
	esac
	case $mode in
	120000 | 160000) fail_launch "rejected tree entry mode $mode: $rel" ;;
	esac

	if [ "$objtype" != "blob" ]; then
		continue
	fi
	if [ "$mode" != "100644" ] && [ "$mode" != "100755" ]; then
		continue
	fi
	if ! is_allowed_extract_path "$rel"; then
		continue
	fi
	if [ "$rel" = "go.mod" ]; then
		HAVE_GOMOD=1
	fi

	dest="$SRC_DIR/$rel"
	dest_dir=${dest%/*}
	mkdir -p -- "$dest_dir" 2>/dev/null || fail_build temp-dir "cannot create directory for $rel"
	if [ -e "$dest" ] || [ -L "$dest" ]; then
		fail_launch "duplicate path on filesystem: $rel"
	fi
	if ! ( set -C; : >"$dest" ) 2>/dev/null; then
		if [ -e "$dest" ] || [ -L "$dest" ]; then
			fail_launch "duplicate path on filesystem: $rel"
		fi
		fail_build temp-dir "cannot write extracted file $rel"
	fi
	if ! g cat-file blob "$oid" >"$dest" 2>/dev/null; then
		fail_launch "git cat-file blob failed for $rel"
	fi
done <"$LS_FILE"

[ "$HAVE_GOMOD" -eq 1 ] || fail_launch "go.mod not found in commit $COMMIT"

# Step 7: build cmd/decide in an isolated environment.
mkdir -p -- \
	"$WORK_DIR/home/Library/Application Support/go/telemetry" \
	"$WORK_DIR/home/.config/go/telemetry" \
	"$WORK_DIR/gopath" \
	"$WORK_DIR/work" 2>/dev/null ||
	fail_build temp-dir "cannot create build work directories"
# Pre-set Go telemetry mode to off in the isolated HOME (macOS and Linux paths)
# so cmd/go never spawns a detached telemetry child that races with cleanup.
printf 'off\n' >"$WORK_DIR/home/Library/Application Support/go/telemetry/mode" 2>/dev/null ||
	fail_build temp-dir "cannot write telemetry mode"
printf 'off\n' >"$WORK_DIR/home/.config/go/telemetry/mode" 2>/dev/null ||
	fail_build temp-dir "cannot write telemetry mode"

BIN="$WORK_DIR/decide"
BUILD_ERR="$WORK_DIR/build.err"
(
	cd -- "$SRC_DIR" || exit 1
	exec env -i \
		PATH="$CALLER_PATH" \
		TMPDIR="$CALLER_TMPDIR" \
		HOME="$WORK_DIR/home" \
		GOPATH="$WORK_DIR/gopath" \
		GOCACHE="$RUN_DIR_REAL" \
		GOTMPDIR="$WORK_DIR/work" \
		GOTOOLCHAIN=local \
		GOENV=off \
		GOFLAGS= \
		GOPROXY=off \
		GOWORK=off \
		CGO_ENABLED=0 \
		"$GO_BIN" build -trimpath -buildvcs=false -o "$BIN" ./cmd/decide
) </dev/null >"$BUILD_ERR" 2>&1 &
CHILD_PID=$!
wait "$CHILD_PID"
BUILD_RC=$?
CHILD_PID=""

if [ "$BUILD_RC" -ne 0 ]; then
	printf 'decide-launcher: build failed: go-build\n' >&2
	if [ -s "$BUILD_ERR" ]; then
		cat -- "$BUILD_ERR" >&2
	fi
	EXIT_CODE=3
	exit 3
fi

# Step 8: execute the built decide binary in the caller's working directory
# with only PATH, HOME, and TMPDIR, stdin from /dev/null, and <commit> as the
# internal first argument. TMPDIR is the temporary directory base step 5
# checked, as an absolute path outside the repository, so the temporary
# object directory the tool makes for a merge computation is never inside
# the work tree or a relative path. Capture stderr so build-failure exec errors (126/127)
# always put "decide-launcher: build failed: exec" on line 1 of stderr.
RUN_ERR="$WORK_DIR/run.err"
env -i \
	PATH="$CALLER_PATH" \
	HOME="$CALLER_HOME" \
	TMPDIR="$BASE_TMP_REAL" \
	"$BIN" "$COMMIT" "$@" </dev/null 2>"$RUN_ERR" &
CHILD_PID=$!
wait "$CHILD_PID"
RUN_RC=$?
CHILD_PID=""

case $RUN_RC in
0 | 1)
	if [ -s "$RUN_ERR" ]; then
		cat -- "$RUN_ERR" >&2
	fi
	EXIT_CODE=$RUN_RC
	;;
126 | 127)
	printf 'decide-launcher: build failed: exec\n' >&2
	if [ -s "$RUN_ERR" ]; then
		cat -- "$RUN_ERR" >&2
	fi
	EXIT_CODE=3
	;;
*)
	printf 'decide-launcher: decide exited abnormally (%d)\n' "$RUN_RC" >&2
	if [ -s "$RUN_ERR" ]; then
		cat -- "$RUN_ERR" >&2
	fi
	EXIT_CODE=2
	;;
esac

exit "$EXIT_CODE"
