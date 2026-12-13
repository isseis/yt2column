#!/usr/bin/env bash
# Temporary script of task 0141: measure the CPU time (user + sys, child
# processes included) of the Go tests and the child processes they start.
# 02_architecture.md, "計測の手順", defines what each subcommand measures.
# Every subcommand builds and runs the tests without -race (02_architecture.md
# 1.2.2); the selection at the selection commit was measured with -race.
#
# Usage (from anywhere in the work tree, which must be clean):
#   measure.sh overall OUT ROUNDS
#       whole-module CPU: go test ./... ROUNDS times
#   measure.sh files OUT ROUNDS
#       CPU of each test file alone, and of each package's setup alone
#   measure.sh select OUT
#       medians and the selection rule
#   measure.sh spawns OUT FILE...
#       child processes of each test file on HEAD (FILE is a path from root)
#   measure.sh funcs OUT FILE...
#       CPU of each top-level test function of each file alone, once
#   measure.sh f002 OUT BRANCH BASE AFTER ROUNDS BASE_FUNCS AFTER_FUNCS
#       alternating BASE/AFTER CPU measurement for selected functions
#   measure.sh spawns-pair OUT BRANCH BASE AFTER BASE_FUNCS AFTER_FUNCS
#       child processes of BASE and AFTER for the same selected functions
#
# Narrowing (for the breakage check only; a narrowed run is not a measurement):
#   CHECK_PKGS="<import path> ..."  packages that `files` uses
#   MEASURE_LOAD_TIMEOUT=<sec>      override the 600s wait cap for breakage tests
#   MEASURE_LOAD_POLL=<sec>         override the 5s poll interval for breakage tests
#
# OUT must be an absolute path outside every worktree of the repository.
# Before any work, the script copies itself and its helpers to OUT/_helpers
# and re-execs from there, passing the resolved repository root.
set -euo pipefail

fail() { echo "measure: FAIL: $*" >&2; exit 1; }

# Contract: resolve an absolute path without requiring it to exist yet,
# rejecting any ".." component so worktree containment cannot be bypassed.
canonical_path() {
	local p=$1
	case "$p" in
	/*) ;;
	*) fail "path must be absolute: $p" ;;
	esac
	case "/$p/" in
	*/../*) fail "path must not contain ..: $p" ;;
	esac
	local cur=$p tail=""
	while [ ! -d "$cur" ]; do
		local base=${cur##*/}
		cur=${cur%/*}
		[ -n "$cur" ] || cur=/
		if [ -n "$base" ] && [ "$base" != "." ]; then
			tail="/$base$tail"
		fi
	done
	local resolved
	resolved=$(cd "$cur" && pwd -P) || fail "cannot resolve path: $p"
	if [ "$resolved" = "/" ]; then
		printf '%s\n' "${tail:-/}"
	else
		printf '%s\n' "$resolved$tail"
	fi
}

# Contract: fail unless PATH lies outside every worktree listed by git.
assert_outside_worktrees() {
	local target=$1 repo=$2
	local cand
	cand=$(canonical_path "$target")
	local wt_list found=0 line wt wt_real
	wt_list=$(git -C "$repo" worktree list --porcelain) || fail "git worktree list failed"
	while IFS= read -r line; do
		case "$line" in
		"worktree "*)
			found=1
			wt=${line#"worktree "}
			wt_real=$(cd "$wt" && pwd -P) || fail "cannot resolve worktree: $wt"
			if [ "$cand" = "$wt_real" ] || [ "${cand#"$wt_real"/}" != "$cand" ]; then
				fail "path must be outside every git worktree ($wt_real): $target"
			fi
			;;
		esac
	done <<<"$wt_list"
	[ "$found" -eq 1 ] || fail "git worktree list returned no worktrees"
}

[ "$#" -ge 2 ] || fail "usage: measure.sh overall|files|select|spawns|funcs|f002|spawns-pair OUT ..."
cmd=$1 out=$2
shift 2

here=$(cd "$(dirname "$0")" && pwd -P)

if [ -z "${MEASURE_WORKTREE_ROOT:-}" ]; then
	root=$(git -C "$here" rev-parse --show-toplevel) || fail "not in a git work tree"
	root=$(cd "$root" && pwd -P)
	assert_outside_worktrees "$out" "$root"
	assert_outside_worktrees "$out/_helpers" "$root"
	helper_commit=$(git -C "$root" rev-parse HEAD) || fail "cannot read HEAD"
	mkdir -p "$out/_helpers"
	cp "$here/measure.sh" "$here/listtests.go" "$here/forkorigin.go" "$out/_helpers/"
	chmod +x "$out/_helpers/measure.sh"
	exec env MEASURE_WORKTREE_ROOT="$root" MEASURE_HELPER_COMMIT="$helper_commit" \
		"$out/_helpers/measure.sh" "$cmd" "$out" "$@"
fi

root=$MEASURE_WORKTREE_ROOT
helper_commit=${MEASURE_HELPER_COMMIT:-}
[ -n "$helper_commit" ] || fail "missing MEASURE_HELPER_COMMIT"
assert_outside_worktrees "$here" "$root"
assert_outside_worktrees "$out" "$root"
cd "$root"
mkdir -p "$out"

MAX_LOAD=4.0
LOAD_TIMEOUT=${MEASURE_LOAD_TIMEOUT:-600}
LOAD_POLL=${MEASURE_LOAD_POLL:-5}
LAST_LOAD=""

clean_check() {
	local st
	st=$(git status --porcelain) || fail "git status failed ($1)"
	[ -z "$st" ] || fail "the work tree is not clean ($1)"
}

print_env() {
	echo "== environment =="
	echo "commit: $(git rev-parse HEAD)"
	echo "helper-commit: $helper_commit"
	echo "os: $(uname -srm) $(sw_vers -productVersion 2>/dev/null || true)"
	echo "cpu: $(sysctl -n machdep.cpu.brand_string 2>/dev/null || true) cores=$(sysctl -n hw.ncpu)"
	echo "go: $(go version)"
	echo "path-git: $(command -v git) $(git --version)"
	echo "path-bash: $(command -v bash) $(bash -c 'echo $BASH_VERSION')"
	echo "bin-bash: /bin/bash $(/bin/bash -c 'echo $BASH_VERSION')"
	echo "GOMAXPROCS: ${GOMAXPROCS:-unset}"
	echo "load: $(sysctl -n vm.loadavg)"
}

# Contract: wait until 1-minute load average is <= MAX_LOAD within LOAD_TIMEOUT,
# or fail closed if unreadable or still above threshold when time expires.
wait_for_load() {
	local start=$SECONDS raw load
	while :; do
		raw=$(sysctl -n vm.loadavg) || fail "cannot read vm.loadavg"
		load=$(printf '%s\n' "$raw" | awk '{ gsub(/[{}]/, ""); print $1 }')
		[[ "$load" =~ ^[0-9]+(\.[0-9]+)?$ ]] || fail "unreadable 1-minute load average: $raw"
		if awk -v l="$load" -v m="$MAX_LOAD" 'BEGIN { exit !(l <= m) }'; then
			LAST_LOAD=$load
			return 0
		fi
		if [ $((SECONDS - start)) -ge "$LOAD_TIMEOUT" ]; then
			fail "1-minute load average ($load) stayed above $MAX_LOAD for ${LOAD_TIMEOUT}s"
		fi
		sleep "$LOAD_POLL"
	done
}

# time_of FILE: "user sys" from the output of /usr/bin/time -l -o FILE.
time_of() {
	awk 'NR==1 && $2=="real" && $4=="user" && $6=="sys" &&
		$3 ~ /^[0-9]+(\.[0-9]+)?$/ && $5 ~ /^[0-9]+(\.[0-9]+)?$/ {print $3, $5; ok=1}
		END {exit !ok}' "$1" || fail "cannot read the time in $1"
}

commit_dir() { echo "$out/commits/$1"; }
list_of() { echo "$(commit_dir "$1")/list.tsv"; }
bin_of() { echo "$(commit_dir "$1")/bin/$(printf '%s' "$2" | tr '/' '_').test"; }
dir_of() { awk -F'\t' -v p="$2" '$1==p {print $2; exit}' "$(list_of "$1")"; }
funcs_of() { awk -F'\t' -v f="$2" '$3==f {print $4}' "$(list_of "$1")"; }
pkg_of_file() { awk -F'\t' -v f="$2" '$3==f {print $1; exit}' "$(list_of "$1")"; }
regexp_of() { printf '^(%s)$' "$(printf '%s\n' "$@" | paste -sd'|' -)"; }

# Contract: confirm HEAD matches OID and the cached commit.txt matches OID so a
# binary or test list from another commit is never used.
verify_commit_dir() {
	local oid=$1
	local head recorded
	head=$(git rev-parse HEAD) || fail "cannot read HEAD"
	[ "$head" = "$oid" ] || fail "HEAD ($head) does not match expected commit ($oid)"
	local cfile="$(commit_dir "$oid")/commit.txt"
	[ -f "$cfile" ] || fail "missing commit marker $cfile"
	recorded=$(cat "$cfile")
	[ "$recorded" = "$oid" ] || fail "commit marker ($recorded) does not match checked-out commit ($oid)"
}

build_list_for() {
	local oid=$1
	local cdir=$(commit_dir "$oid")
	mkdir -p "$cdir/bin"
	if [ -f "$cdir/commit.txt" ]; then
		verify_commit_dir "$oid"
	else
		local head
		head=$(git rev-parse HEAD) || fail "cannot read HEAD"
		[ "$head" = "$oid" ] || fail "HEAD ($head) does not match expected commit ($oid)"
		printf '%s\n' "$oid" >"$cdir/commit.txt"
	fi
	if [ ! -s "$cdir/list.tsv" ]; then
		go run "$here/listtests.go" >"$cdir/list.tsv.tmp" || fail "listtests failed for $oid"
		[ -s "$cdir/list.tsv.tmp" ] || fail "empty test list for $oid"
		mv "$cdir/list.tsv.tmp" "$cdir/list.tsv"
	fi
}

build_bins_for() {
	local oid=$1
	shift
	verify_commit_dir "$oid"
	local p b d actual expected
	for p in "$@"; do
		d=$(dir_of "$oid" "$p")
		[ -n "$d" ] || fail "unknown package $p ($oid)"
		b=$(bin_of "$oid" "$p")
		[ -x "$b" ] || go test -c -tags test -o "$b" "$p" || fail "go test -c $p ($oid)"
		[ -x "$b" ] || fail "no test binary for $p ($oid)"
		actual=$(cd "$d" && "$b" -test.list '.*' | grep -E '^(Test|Fuzz)' | sort) ||
			fail "failed to list functions of $p ($oid)"
		expected=$(awk -F'\t' -v p="$p" '$1==p {print $4}' "$(list_of "$oid")" | sort)
		[ "$actual" = "$expected" ] ||
			fail "the functions of $p differ from its -test.list ($oid)"
	done
}

# run_bin OID PKG REGEXP LOG TIMEFILE [extra flags]
run_bin() {
	local oid=$1 p=$2 re=$3 log=$4 tf=$5
	shift 5
	verify_commit_dir "$oid"
	local timer=()
	[ -z "$tf" ] || timer=(/usr/bin/time -l -o "$tf")
	(cd "$(dir_of "$oid" "$p")" && "${timer[@]}" "$(bin_of "$oid" "$p")" -test.paniconexit0 -test.timeout=10m -test.count=1 \
		-test.v=test2json -test.run "$re" "$@") >"$log" 2>&1
}

# check_passed_or_skipped LOG PKG FUNCS...: for whole-repo selection runs where
# non-selected platform-specific tests may skip.
check_passed_or_skipped() {
	local log=$1 p=$2
	shift 2
	go tool test2json -p "$p" <"$log" >"$log.json" || fail "test2json $log"
	jq -e -s 'all(.[]; .Action != "fail")' "$log.json" >/dev/null || fail "a test failed in $log"
	local f
	for f in "$@"; do
		jq -e -s --arg p "$p" --arg t "$f" 'any(.[]; (.Action == "pass" or .Action == "skip") and .Package == $p and .Test == $t)' \
			"$log.json" >/dev/null || fail "$f did not pass or skip in $log"
	done
}

# check_all_pass LOG PKG FUNCS...: every selected function must end in "pass"
# (not "skip", not "fail"), and no "fail" event may appear anywhere in the log.
check_all_pass() {
	local log=$1 p=$2
	shift 2
	go tool test2json -p "$p" <"$log" >"$log.json" || fail "test2json $log"
	jq -e -s 'all(.[]; .Action != "fail")' "$log.json" >/dev/null || fail "a test failed in $log"
	local f
	for f in "$@"; do
		jq -e -s --arg p "$p" --arg t "$f" 'any(.[]; .Action == "pass" and .Package == $p and .Test == $t)' \
			"$log.json" >/dev/null || fail "$f did not pass in $log"
	done
}

# Validate a <file>\t<func> list file against commit OID's list.tsv.
validate_func_file() {
	local oid=$1 ffile=$2
	[ -f "$ffile" ] && [ -s "$ffile" ] || fail "missing or empty function list: $ffile"
	awk -F'\t' '
		NF != 2 || $1 == "" || $2 == "" {
			print "measure: FAIL: invalid function list line " NR " in " FILENAME > "/dev/stderr"
			exit 1
		}
		seen[$1 "\t" $2]++ {
			print "measure: FAIL: duplicate entry " $1 "\t" $2 " in " FILENAME > "/dev/stderr"
			exit 1
		}
	' "$ffile" || exit 1
	awk -F'\t' '
		NR==FNR { have[$3 "\t" $4] = 1; next }
		!($1 "\t" $2 in have) {
			print "measure: FAIL: unknown function " $1 "\t" $2 " for commit" > "/dev/stderr"
			exit 1
		}
	' "$(list_of "$oid")" "$ffile" || exit 1
}

files_in_func_file() {
	awk -F'\t' '!seen[$1]++ { print $1 }' "$1"
}

funcs_in_func_file() {
	awk -F'\t' -v f="$2" '$1==f { print $2 }' "$1"
}

pkgs_for_func_file() {
	local oid=$1 ffile=$2
	awk -F'\t' '
		NR==FNR { pkg[$3] = $1; next }
		{ print pkg[$1] }
	' "$(list_of "$oid")" "$ffile" | sort -u
}

# Branch checkout & guaranteed restoration for two-commit subcommands.
ORIG_BRANCH=""
ORIG_HEAD=""
RESTORE_ACTIVE=0

restore_branch() {
	local rc=${1:-$?}
	trap - EXIT INT TERM HUP
	if [ "$RESTORE_ACTIVE" -eq 1 ]; then
		RESTORE_ACTIVE=0
		if ! git -C "$root" checkout -q "$ORIG_BRANCH"; then
			echo "measure: FAIL: failed to restore branch $ORIG_BRANCH" >&2
			exit 1
		fi
		local cur_br cur_hd
		cur_br=$(git -C "$root" symbolic-ref --quiet --short HEAD || true)
		cur_hd=$(git -C "$root" rev-parse HEAD || true)
		if [ "$cur_br" != "$ORIG_BRANCH" ] || [ "$cur_hd" != "$ORIG_HEAD" ]; then
			echo "measure: FAIL: restored state ($cur_br $cur_hd) does not match original ($ORIG_BRANCH $ORIG_HEAD)" >&2
			exit 1
		fi
	fi
	exit "$rc"
}

begin_branch_guard() {
	local expected_branch=$1
	clean_check before
	local cur_br
	cur_br=$(git symbolic-ref --quiet --short HEAD) || fail "HEAD is detached; expected branch $expected_branch"
	[ "$cur_br" = "$expected_branch" ] || fail "HEAD is on branch $cur_br; expected $expected_branch"
	ORIG_BRANCH=$cur_br
	ORIG_HEAD=$(git rev-parse HEAD) || fail "cannot read HEAD"
	RESTORE_ACTIVE=1
	trap 'restore_branch $?' EXIT
	trap 'restore_branch 129' HUP
	trap 'restore_branch 130' INT
	trap 'restore_branch 143' TERM
}

finish_branch_guard() {
	if [ "$RESTORE_ACTIVE" -eq 1 ]; then
		# Keep the handlers installed until the checkout has succeeded: a
		# signal between removing them and the checkout leaves HEAD detached.
		git -C "$root" checkout -q "$ORIG_BRANCH" || fail "failed to restore branch $ORIG_BRANCH"
		RESTORE_ACTIVE=0
		trap - EXIT INT TERM HUP
		local cur_br cur_hd
		cur_br=$(git -C "$root" symbolic-ref --quiet --short HEAD || true)
		cur_hd=$(git -C "$root" rev-parse HEAD || true)
		[ "$cur_br" = "$ORIG_BRANCH" ] && [ "$cur_hd" = "$ORIG_HEAD" ] ||
			fail "restored state ($cur_br $cur_hd) does not match original ($ORIG_BRANCH $ORIG_HEAD)"
	fi
	clean_check after
}

setup_spawn_wrapper() {
	local wrap=$1
	rm -rf "$wrap"
	mkdir -p "$wrap/bin"
	local realpath_list=$PATH
	cat >"$wrap/w" <<EOF
#!/bin/sh
n=\${0##*/}
sub=- skip=
for a in "\$@"; do
	if [ -n "\$skip" ]; then skip=; continue; fi
	case "\$a" in
	-C | -c) [ "\$n" = git ] && skip=1 ;;
	-*) ;;
	*) sub=\${a##*/}; break ;;
	esac
done
case "\$sub" in '' | *[!A-Za-z0-9._-]*) sub=- ;; esac
printf '%s %s %s %s\n' "\$\$" "\$PPID" "\$n" "\$sub" >>"$wrap/log"
rp='$realpath_list'
IFS=:
for d in \$rp; do
	[ "\$d" = "$wrap/bin" ] && continue
	[ -x "\$d/\$n" ] && [ ! -d "\$d/\$n" ] && exec "\$d/\$n" "\$@"
done
echo "spawn wrapper: \$n not found" >&2
exit 127
EOF
	chmod +x "$wrap/w"
	local dirs d x n
	IFS=: read -ra dirs <<<"$PATH"
	for d in "${dirs[@]}"; do
		[ -d "$d" ] || continue
		for x in "$d"/*; do
			n=${x##*/}
			if [ -x "$x" ] && [ ! -d "$x" ] && [ ! -e "$wrap/bin/$n" ]; then
				ln -s ../w "$wrap/bin/$n"
			fi
		done
	done
}

# run_spawns_one OID WRAP BASE_OUT FILE FUNCS...
run_spawns_one() {
	local oid=$1 wrap=$2 base=$3 f=$4
	shift 4
	local fs=("$@")
	local p
	p=$(pkg_of_file "$oid" "$f")
	[ -n "$p" ] || fail "unknown file $f"
	wait_for_load
	verify_commit_dir "$oid"
	: >"$wrap/log"
	(
		cd "$(dir_of "$oid" "$p")"
		PATH=$wrap/bin:$PATH "$(bin_of "$oid" "$p")" -test.paniconexit0 -test.timeout=10m -test.count=1 \
			-test.v=test2json -test.run "$(regexp_of "${fs[@]}")" -test.trace="$base.trace" >"$base.log" 2>&1 &
		echo $! >"$base.pid"
		wait $!
	) || fail "$f failed (see $base.log)"
	check_all_pass "$base.log" "$p" "${fs[@]}"
	cp "$wrap/log" "$base.wraplog"
	# Validate wrapper log format before counting.
	awk 'NF != 4 || $1 !~ /^[0-9]+$/ || $2 !~ /^[0-9]+$/ {
		print "measure: FAIL: unreadable wrapper log line " NR ": " $0 > "/dev/stderr"
		exit 1
	}' "$base.wraplog" || exit 1
	go tool trace -d=parsed "$base.trace" | go run "$here/forkorigin.go" "$root" >"$base.origin" ||
		fail "cannot read the trace of $f"
	local testpid leaves fromtest
	testpid=$(cat "$base.pid")
	[[ "$testpid" =~ ^[0-9]+$ ]] || fail "unreadable test pid in $base.pid"
	echo "== $f (commit $oid, load $LAST_LOAD) =="
	# Leaf names: names across pass/skip/fail that no other name extends with "/".
	jq -r 'select((.Action=="pass" or .Action=="skip" or .Action=="fail") and .Test!=null) | .Test' "$base.log.json" | sort -u >"$base.allnames"
	jq -r 'select(.Action=="pass" and .Test!=null) | .Test' "$base.log.json" | sort -u >"$base.passed"
	leaves=$(awk '
		NR==FNR { all[na++] = $0; next }
		{
			leaf = 1
			for (j = 0; j < na; j++) {
				if (index(all[j], $0 "/") == 1) { leaf = 0; break }
			}
			c += leaf
		}
		END { print c + 0 }
	' "$base.allnames" "$base.passed")
	[[ "$leaves" =~ ^[0-9]+$ ]] || fail "unreadable leaf count: $leaves"
	echo "passed-leaf-names: $leaves"
	echo "-- by command (wrapper; parent: test = the test process, <name> = a logged process, unlogged = a process the wrapper did not log) --"
	awk -v t="$testpid" '{ name[$1] = $3; pp[NR] = $2; nm[NR] = $3; sb[NR] = $4 }
		END { for (i = 1; i <= NR; i++) { par = (pp[i] == t) ? "test" : ((pp[i] in name) ? name[pp[i]] : "unlogged"); c[nm[i] "\t" par]++; s[nm[i] "\t" sb[i]]++; tot++ }
			for (k in c) print "cmd\t" k "\t" c[k]; for (k in s) print "sub\t" k "\t" s[k]; print "total\t-\t-\t" (tot + 0) }' "$base.wraplog" | sort -t"$(printf '\t')" -k1,1 -k4,4nr
	echo "-- by origin (trace of the test process) --"
	cat "$base.origin"
	fromtest=$(awk -v t="$testpid" '$2 == t { c++ } END { print c + 0 }' "$base.wraplog")
	[[ "$fromtest" =~ ^[0-9]+$ ]] || fail "unreadable fromtest count: $fromtest"
	echo "wrapper-starts-from-test-process: $fromtest"
}

case "$cmd" in
overall)
	[ "$#" -eq 1 ] || fail "usage: measure.sh overall OUT ROUNDS"
	rounds=$1
	[[ "$rounds" =~ ^[0-9]+$ ]] && [ "$rounds" -ge 1 ] || fail "invalid rounds: $rounds"
	clean_check before
	oid=$(git rev-parse HEAD)
	print_env | tee "$out/env-overall.txt"
	: >"$out/overall.tsv"
	go test -tags test -count=1 -exec /usr/bin/true ./... >/dev/null || fail "warm-up build"
	for i in $(seq "$rounds"); do
		wait_for_load
		echo "load before round $i: $LAST_LOAD"
		/usr/bin/time -l -o "$out/overall-$i.time" go test -tags test -count=1 ./... >"$out/overall-$i.log" 2>&1 ||
			fail "go test ./... failed in round $i (see $out/overall-$i.log)"
		t=$(time_of "$out/overall-$i.time")
		read -r u s <<<"$t"
		printf 'overall\t%s\t%s\t%s\t%s\n' "$i" "$u" "$s" "$oid" | tee -a "$out/overall.tsv"
	done
	clean_check after
	;;
files)
	[ "$#" -eq 1 ] || fail "usage: measure.sh files OUT ROUNDS"
	rounds=$1
	[[ "$rounds" =~ ^[0-9]+$ ]] && [ "$rounds" -ge 1 ] || fail "invalid rounds: $rounds"
	clean_check before
	oid=$(git rev-parse HEAD)
	print_env | tee "$out/env-files.txt"
	build_list_for "$oid"
	if [ -n "${CHECK_PKGS:-}" ]; then
		read -r -a pkg_list <<<"$CHECK_PKGS"
	else
		pkg_out=$(cut -f1 "$(list_of "$oid")" | sort -u)
		[ -n "$pkg_out" ] || fail "no packages in test list for $oid"
		mapfile -t pkg_list <<<"$pkg_out"
	fi
	build_bins_for "$oid" "${pkg_list[@]}"
	mkdir -p "$out/logs"
	: >"$out/setup.tsv"
	: >"$out/files.tsv"
	for i in $(seq "$rounds"); do
		for p in "${pkg_list[@]}"; do
			wait_for_load
			log=$out/logs/setup-$(basename "$(bin_of "$oid" "$p")")-$i
			run_bin "$oid" "$p" '^$' "$log" "$log.time" ||
				fail "the setup run of $p failed (see $log)"
			t=$(time_of "$log.time")
			read -r u s <<<"$t"
			printf 'setup\t%s\t%s\t%s\t%s\t%s\n' "$p" "$i" "$u" "$s" "$LAST_LOAD" >>"$out/setup.tsv"
			for f in $(awk -F'\t' -v p="$p" '$1==p {print $3}' "$(list_of "$oid")" | sort -u); do
				wait_for_load
				fs_out=$(funcs_of "$oid" "$f")
				[ -n "$fs_out" ] || fail "no functions for $f"
				mapfile -t fs <<<"$fs_out"
				log=$out/logs/$(printf '%s' "$f" | tr '/' '_')-$i
				run_bin "$oid" "$p" "$(regexp_of "${fs[@]}")" "$log" "$log.time" ||
					fail "$f failed in round $i (see $log)"
				check_passed_or_skipped "$log" "$p" "${fs[@]}"
				t=$(time_of "$log.time")
				read -r u s <<<"$t"
				printf 'file\t%s\t%s\t%s\t%s\t%s\t%s\n' "$f" "$i" "$u" "$s" "$LAST_LOAD" "$oid" | tee -a "$out/files.tsv"
			done
		done
	done
	clean_check after
	;;
select)
	[ "$#" -eq 0 ] || fail "usage: measure.sh select OUT"
	[ -s "$out/overall.tsv" ] && [ -s "$out/files.tsv" ] || fail "run overall and files first"
	awk -F'\t' '
		function isnum(x) { return x ~ /^[0-9]+(\.[0-9]+)?$/ }
		function med(a, n,   i, j, t) {
			for (i = 2; i <= n; i++) for (j = i; j > 1 && a[j-1] > a[j]; j--) { t = a[j]; a[j] = a[j-1]; a[j-1] = t }
			return a[int((n + 1) / 2)]
		}
		FNR == 1 { fileno++ }
		fileno == 1 {
			if (NF != 5 || $1 != "overall" || $2 !~ /^[0-9]+$/ || !isnum($3) || !isnum($4) || $5 == "") {
				print "measure: FAIL: unreadable overall row " FNR ": " $0 > "/dev/stderr"
				bad = 1; exit 1
			}
			if (ocommit == "") ocommit = $5
			else if (ocommit != $5) {
				print "measure: FAIL: overall rounds measured different commits" > "/dev/stderr"
				bad = 1; exit 1
			}
			ov[++no] = $3 + $4
			next
		}
		{
			if (NF != 7 || $1 != "file" || $2 == "" || $3 !~ /^[0-9]+$/ || !isnum($4) || !isnum($5) || !isnum($6) || $7 == "") {
				print "measure: FAIL: unreadable file row " FNR ": " $0 > "/dev/stderr"
				bad = 1; exit 1
			}
			if (fcommit[$2] == "") fcommit[$2] = $7
			else if (fcommit[$2] != $7) {
				print "measure: FAIL: " $2 " has rounds from different commits" > "/dev/stderr"
				bad = 1; exit 1
			}
			k = $2; n[k]++; v[k, n[k]] = $4 + $5; raw[k] = raw[k] sprintf(" %.2f", $4 + $5)
		}
		END {
			if (bad) exit 1
			if (no < 1 || no % 2 == 0) { print "measure: FAIL: need an odd number of overall rounds" > "/dev/stderr"; exit 1 }
			for (k in fcommit) {
				if (fcommit[k] != ocommit) {
					print "measure: FAIL: " k " was measured at " fcommit[k] ", not at the overall commit " ocommit > "/dev/stderr"
					exit 1
				}
			}
			for (i = 1; i <= no; i++) { b[i] = ov[i]; ovraw = ovraw sprintf(" %.2f", ov[i]) }
			total = med(b, no)
			printf "overall:%s median %.2f half %.2f\n", ovraw, total, total / 2
			m = 0
			for (k in n) {
				if (n[k] != no) { print "measure: FAIL: " k " has " n[k] " rounds" > "/dev/stderr"; exit 1 }
				for (i = 1; i <= no; i++) c[i] = v[k, i]
				m++; key[m] = k; val[m] = med(c, no)
			}
			if (m == 0) { print "measure: FAIL: no file rows" > "/dev/stderr"; exit 1 }
			for (i = 2; i <= m; i++) for (j = i; j > 1 && val[j-1] < val[j]; j--) { t = val[j]; val[j] = val[j-1]; val[j-1] = t; t = key[j]; key[j] = key[j-1]; key[j-1] = t }
			cum = 0; last = 0
			for (i = 1; i <= m; i++) { cum += val[i]; if (!last && cum > total / 2) last = i }
			if (!last) { printf "measure: STOP: the sum of all files (%.2f) does not exceed half the overall (%.2f)\n", cum, total / 2; exit 2 }
			while (last < m && val[last + 1] >= 0.9 * val[last]) last++
			cum = 0
			for (i = 1; i <= m && i <= last + 1; i++) {
				cum += val[i]
				printf "%s\t%s\t%.2f\t%.2f\t%s\n", (i <= last ? "selected" : "next"), key[i], val[i], cum, raw[key[i]]
			}
			if (last == m) print "next\t(none)"
			printf "selected files: %d\n", last
			if (last > 10) { print "measure: STOP: more than 10 files selected"; exit 2 }
		}' "$out/overall.tsv" "$out/files.tsv"
	;;
spawns)
	[ "$#" -ge 1 ] || fail "usage: measure.sh spawns OUT FILE..."
	clean_check before
	oid=$(git rev-parse HEAD)
	print_env | tee "$out/env-spawns.txt"
	build_list_for "$oid"
	pkg_raw=""
	for f in "$@"; do
		p=$(pkg_of_file "$oid" "$f")
		[ -n "$p" ] || fail "unknown file $f"
		pkg_raw+="$p"$'\n'
	done
	pkg_out=$(printf '%s' "$pkg_raw" | sort -u)
	mapfile -t pkg_list <<<"$pkg_out"
	build_bins_for "$oid" "${pkg_list[@]}"
	wrap=$out/wrap
	setup_spawn_wrapper "$wrap"
	mkdir -p "$out/spawns/$oid"
	for f in "$@"; do
		fs_out=$(funcs_of "$oid" "$f")
		[ -n "$fs_out" ] || fail "no functions for $f"
		mapfile -t fs <<<"$fs_out"
		base=$out/spawns/$oid/$(printf '%s' "$f" | tr '/' '_')
		run_spawns_one "$oid" "$wrap" "$base" "$f" "${fs[@]}"
	done
	clean_check after
	;;
spawns-pair)
	[ "$#" -eq 5 ] || fail "usage: measure.sh spawns-pair OUT BRANCH BASE AFTER BASE_FUNCS AFTER_FUNCS"
	expected_branch=$1 base_ref=$2 after_ref=$3 base_funcs=$4 after_funcs=$5
	[ -f "$base_funcs" ] && [ -s "$base_funcs" ] || fail "missing or empty base function list: $base_funcs"
	[ -f "$after_funcs" ] && [ -s "$after_funcs" ] || fail "missing or empty after function list: $after_funcs"
	cp "$base_funcs" "$out/_helpers/spawns-base-funcs.tsv"
	cp "$after_funcs" "$out/_helpers/spawns-after-funcs.tsv"
	base_funcs=$out/_helpers/spawns-base-funcs.tsv
	after_funcs=$out/_helpers/spawns-after-funcs.tsv
	base_oid=$(git rev-parse --verify "${base_ref}^{commit}") || fail "unknown base commit: $base_ref"
	after_oid=$(git rev-parse --verify "${after_ref}^{commit}") || fail "unknown after commit: $after_ref"
	begin_branch_guard "$expected_branch"
	print_env | tee "$out/env-spawns-pair.txt"
	echo "branch: $expected_branch"
	echo "base: $base_oid"
	echo "after: $after_oid"
	wrap=$out/wrap
	setup_spawn_wrapper "$wrap"
	for side in base after; do
		if [ "$side" = base ]; then
			oid=$base_oid ffile=$base_funcs
		else
			oid=$after_oid ffile=$after_funcs
		fi
		echo "=== spawns $side ($oid) ==="
		git checkout -q --detach "$oid" || fail "checkout $oid failed"
		build_list_for "$oid"
		validate_func_file "$oid" "$ffile"
		pkg_out=$(pkgs_for_func_file "$oid" "$ffile")
		mapfile -t pkg_list <<<"$pkg_out"
		build_bins_for "$oid" "${pkg_list[@]}"
		mkdir -p "$out/spawns/$side-$oid"
		flist_out=$(files_in_func_file "$ffile")
		mapfile -t flist <<<"$flist_out"
		for f in "${flist[@]}"; do
			fs_out=$(funcs_in_func_file "$ffile" "$f")
			mapfile -t fs <<<"$fs_out"
			base=$out/spawns/$side-$oid/$(printf '%s' "$f" | tr '/' '_')
			run_spawns_one "$oid" "$wrap" "$base" "$f" "${fs[@]}"
		done
	done
	finish_branch_guard
	;;
funcs)
	[ "$#" -ge 1 ] || fail "usage: measure.sh funcs OUT FILE..."
	clean_check before
	oid=$(git rev-parse HEAD)
	print_env | tee "$out/env-funcs.txt"
	build_list_for "$oid"
	pkg_raw=""
	for f in "$@"; do
		p=$(pkg_of_file "$oid" "$f")
		[ -n "$p" ] || fail "unknown file $f"
		pkg_raw+="$p"$'\n'
	done
	pkg_out=$(printf '%s' "$pkg_raw" | sort -u)
	mapfile -t pkg_list <<<"$pkg_out"
	build_bins_for "$oid" "${pkg_list[@]}"
	mkdir -p "$out/funcs/$oid"
	: >"$out/funcs.tsv"
	for f in "$@"; do
		p=$(pkg_of_file "$oid" "$f")
		[ -n "$p" ] || fail "unknown file $f"
		fs_out=$(funcs_of "$oid" "$f")
		[ -n "$fs_out" ] || fail "no functions for $f"
		mapfile -t fs <<<"$fs_out"
		for fn in "${fs[@]}"; do
			wait_for_load
			log=$out/funcs/$oid/$(printf '%s' "$f" | tr '/' '_')-$fn
			run_bin "$oid" "$p" "^$fn\$" "$log" "$log.time" || fail "$fn failed (see $log)"
			check_passed_or_skipped "$log" "$p" "$fn"
			t=$(time_of "$log.time")
			read -r u s <<<"$t"
			printf 'func\t%s\t%s\t%s\t%s\t%s\n' "$f" "$fn" "$u" "$s" "$LAST_LOAD" | tee -a "$out/funcs.tsv"
		done
	done
	clean_check after
	;;
f002)
	[ "$#" -eq 6 ] || fail "usage: measure.sh f002 OUT BRANCH BASE AFTER ROUNDS BASE_FUNCS AFTER_FUNCS"
	expected_branch=$1 base_ref=$2 after_ref=$3 rounds=$4 base_funcs=$5 after_funcs=$6
	[ -f "$base_funcs" ] && [ -s "$base_funcs" ] || fail "missing or empty base function list: $base_funcs"
	[ -f "$after_funcs" ] && [ -s "$after_funcs" ] || fail "missing or empty after function list: $after_funcs"
	cp "$base_funcs" "$out/_helpers/f002-base-funcs.tsv"
	cp "$after_funcs" "$out/_helpers/f002-after-funcs.tsv"
	base_funcs=$out/_helpers/f002-base-funcs.tsv
	after_funcs=$out/_helpers/f002-after-funcs.tsv
	[[ "$rounds" =~ ^[0-9]+$ ]] && [ "$rounds" -ge 1 ] && [ $((rounds % 2)) -eq 1 ] ||
		fail "rounds must be an odd positive integer: $rounds"
	base_oid=$(git rev-parse --verify "${base_ref}^{commit}") || fail "unknown base commit: $base_ref"
	after_oid=$(git rev-parse --verify "${after_ref}^{commit}") || fail "unknown after commit: $after_ref"
	begin_branch_guard "$expected_branch"
	print_env | tee "$out/env-f002.txt"
	echo "branch: $expected_branch"
	echo "base: $base_oid"
	echo "after: $after_oid"
	echo "rounds: $rounds"
	mkdir -p "$out/f002-logs"
	: >"$out/f002.tsv"
	for i in $(seq "$rounds"); do
		for side in base after; do
			if [ "$side" = base ]; then
				oid=$base_oid ffile=$base_funcs
			else
				oid=$after_oid ffile=$after_funcs
			fi
			git checkout -q --detach "$oid" || fail "checkout $oid failed"
			if [ "$i" -eq 1 ]; then
				build_list_for "$oid"
				validate_func_file "$oid" "$ffile"
				pkg_out=$(pkgs_for_func_file "$oid" "$ffile")
				mapfile -t pkg_list <<<"$pkg_out"
				build_bins_for "$oid" "${pkg_list[@]}"
			fi
			verify_commit_dir "$oid"
			flist_out=$(files_in_func_file "$ffile")
			mapfile -t flist <<<"$flist_out"
			for f in "${flist[@]}"; do
				wait_for_load
				p=$(pkg_of_file "$oid" "$f")
				fs_out=$(funcs_in_func_file "$ffile" "$f")
				mapfile -t fs <<<"$fs_out"
				log=$out/f002-logs/${side}-${oid}-$(printf '%s' "$f" | tr '/' '_')-$i
				run_bin "$oid" "$p" "$(regexp_of "${fs[@]}")" "$log" "$log.time" ||
					fail "$side $f failed in round $i (see $log)"
				check_all_pass "$log" "$p" "${fs[@]}"
				t=$(time_of "$log.time")
				read -r u s <<<"$t"
				printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$side" "$f" "$i" "$u" "$s" "$LAST_LOAD" | tee -a "$out/f002.tsv"
			done
		done
	done
	finish_branch_guard
	awk -F'\t' -v rounds="$rounds" '
		function isnum(x) { return x ~ /^[0-9]+(\.[0-9]+)?$/ }
		function med(a, n,   i, j, t) {
			for (i = 2; i <= n; i++) for (j = i; j > 1 && a[j-1] > a[j]; j--) { t = a[j]; a[j] = a[j-1]; a[j-1] = t }
			return a[int((n + 1) / 2)]
		}
		{
			if (NF != 6 || ($1 != "base" && $1 != "after") || $2 == "" || $3 !~ /^[0-9]+$/ || !isnum($4) || !isnum($5) || !isnum($6)) {
				print "measure: FAIL: unreadable f002 row " NR ": " $0 > "/dev/stderr"
				bad = 1; exit 1
			}
			side = $1; f = $2; val = $4 + $5
			k = side SUBSEP f
			cnt[k]++
			vals[k, cnt[k]] = val
			raw[k] = raw[k] sprintf(" %.2f", val)
			if (!(f in seen_file)) { seen_file[f] = 1; order[++nf] = f }
		}
		END {
			if (bad) exit 1
			base_sum = 0; after_sum = 0
			for (fi = 1; fi <= nf; fi++) {
				f = order[fi]
				kb = "base" SUBSEP f; ka = "after" SUBSEP f
				bm = 0; am = 0
				if (cnt[kb] > 0) {
					if (cnt[kb] != rounds) { print "measure: FAIL: base " f " has " cnt[kb] " rounds" > "/dev/stderr"; exit 1 }
					for (i = 1; i <= rounds; i++) tmp[i] = vals[kb, i]
					bm = med(tmp, rounds)
					base_sum += bm
				}
				if (cnt[ka] > 0) {
					if (cnt[ka] != rounds) { print "measure: FAIL: after " f " has " cnt[ka] " rounds" > "/dev/stderr"; exit 1 }
					for (i = 1; i <= rounds; i++) tmp[i] = vals[ka, i]
					am = med(tmp, rounds)
					after_sum += am
				}
				printf "median\t%s\tbase=%.2f (%s)\tafter=%.2f (%s)\n", f, bm, raw[kb], am, raw[ka]
			}
			if (base_sum <= 0) { print "measure: FAIL: base sum is not positive" > "/dev/stderr"; exit 1 }
			printf "summary\tbase_sum=%.2f\tafter_sum=%.2f\tratio=%.4f (%.2f%%)\n", base_sum, after_sum, after_sum / base_sum, 100.0 * after_sum / base_sum
		}' "$out/f002.tsv"
	;;
*) fail "unknown subcommand $cmd" ;;
esac
