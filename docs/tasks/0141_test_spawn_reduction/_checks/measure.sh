#!/usr/bin/env bash
# Temporary script of task 0141: measure the CPU time (user + sys, child
# processes included) of the Go tests and the child processes they start, on
# the commit checked out in the work tree. 02_architecture.md, "計測の手順",
# defines what each subcommand measures and why.
#
# Usage (from anywhere in the work tree, which must be clean):
#   measure.sh overall OUT ROUNDS   whole-module CPU: go test ./... ROUNDS times
#   measure.sh files OUT ROUNDS     CPU of each test file alone, and of each
#                                   package's setup alone, ROUNDS rounds
#   measure.sh select OUT           medians and the selection rule (AC-02)
#   measure.sh spawns OUT FILE...   child processes of each test file (AC-05,
#                                   AC-08); FILE is a path from the root
#   measure.sh funcs OUT FILE...    CPU of each top-level test function of each
#                                   file alone, once (where a file's time goes;
#                                   not a measurement of F-002)
# Narrowing (for the breakage check only; a narrowed run is not a measurement):
#   CHECK_PKGS="<import path> ..."  packages that `files` and `spawns` use
#
# OUT is a directory outside the work tree; the subcommands of one measurement
# share it. Every subcommand prints the environment first and stops with
# "measure: FAIL" (exit 1) on anything it cannot read; it never reports a
# value it did not measure.
set -euo pipefail

fail() { echo "measure: FAIL: $*" >&2; exit 1; }

here=$(cd "$(dirname "$0")" && pwd)
root=$(git -C "$here" rev-parse --show-toplevel) || fail "not in a git work tree"
cd "$root"
[ "$#" -ge 2 ] || fail "usage: measure.sh overall|files|select|spawns OUT ..."
cmd=$1 out=$2
shift 2
case "$out" in
/*) ;;
*) fail "OUT must be an absolute path" ;;
esac
case "$out/" in
"$root"/*) fail "OUT must be outside the work tree" ;;
esac
mkdir -p "$out"

clean_check() { [ -z "$(git status --porcelain)" ] || fail "the work tree is not clean ($1)"; }

print_env() {
	echo "== environment =="
	echo "commit: $(git rev-parse HEAD)"
	echo "os: $(uname -srm) $(sw_vers -productVersion 2>/dev/null || true)"
	echo "cpu: $(sysctl -n machdep.cpu.brand_string 2>/dev/null || true) cores=$(sysctl -n hw.ncpu)"
	echo "go: $(go version)"
	echo "path-git: $(command -v git) $(git --version)"
	echo "path-bash: $(command -v bash) $(bash -c 'echo $BASH_VERSION')"
	echo "bin-bash: /bin/bash $(/bin/bash -c 'echo $BASH_VERSION')"
	echo "GOMAXPROCS: ${GOMAXPROCS:-unset}"
	echo "load: $(sysctl -n vm.loadavg)"
}

# time_of FILE: "user sys" from the output of /usr/bin/time -l -o FILE.
time_of() {
	awk 'NR==1 && $2=="real" && $4=="user" && $6=="sys" {print $3, $5; ok=1} END {exit !ok}' "$1" ||
		fail "cannot read the time in $1"
}

# list: the test functions of the module, checked against each test binary.
build_list() {
	go run "$here/listtests.go" >"$out/list.tsv" || fail "listtests"
	[ -s "$out/list.tsv" ] || fail "empty test list"
}

pkgs() {
	if [ -n "${CHECK_PKGS:-}" ]; then
		printf '%s\n' $CHECK_PKGS
	else
		cut -f1 "$out/list.tsv" | sort -u
	fi
}

bin_of() { echo "$out/bin/$(printf '%s' "$1" | tr '/' '_').test"; }
dir_of() { awk -F'\t' -v p="$1" '$1==p {print $2; exit}' "$out/list.tsv"; }

build_bins() {
	mkdir -p "$out/bin"
	local p b
	for p in $(pkgs); do
		b=$(bin_of "$p")
		[ -x "$b" ] || go test -c -tags test -race -o "$b" "$p" || fail "go test -c $p"
		[ -x "$b" ] || fail "no test binary for $p"
		diff <(cd "$(dir_of "$p")" && "$b" -test.list '.*' | grep -E '^(Test|Fuzz)' | sort) \
			<(awk -F'\t' -v p="$p" '$1==p {print $4}' "$out/list.tsv" | sort) >/dev/null ||
			fail "the functions of $p differ from its -test.list"
	done
}

# run_bin PKG REGEXP LOG TIMEFILE [extra flags]: run the test binary in the
# package directory as go test does, with the flags go test passes, under
# /usr/bin/time -l when TIMEFILE is not empty (the time covers the binary and
# the children it waits for, and nothing else).
run_bin() {
	local p=$1 re=$2 log=$3 tf=$4
	shift 4
	local timer=()
	[ -z "$tf" ] || timer=(/usr/bin/time -l -o "$tf")
	(cd "$(dir_of "$p")" && "${timer[@]}" "$(bin_of "$p")" -test.paniconexit0 -test.timeout=10m -test.count=1 \
		-test.v=test2json -test.run "$re" "$@") >"$log" 2>&1
}

# passed LOG PKG FUNCS...: every function ran to a pass or a skip (a test that
# skips itself on this machine, as it does under make test) and nothing failed.
check_passed() {
	local log=$1 p=$2
	shift 2
	go tool test2json -p "$p" <"$log" >"$log.json" || fail "test2json $log"
	jq -e -s 'all(.[]; .Action != "fail")' "$log.json" >/dev/null || fail "a test failed in $log"
	local f
	for f in "$@"; do
		jq -e -s --arg p "$p" --arg t "$f" 'any(.[]; (.Action == "pass" or .Action == "skip") and .Package == $p and .Test == $t)' \
			"$log.json" >/dev/null || fail "$f did not pass in $log"
	done
}

funcs_of() { awk -F'\t' -v f="$1" '$3==f {print $4}' "$out/list.tsv"; }
pkg_of_file() { awk -F'\t' -v f="$1" '$3==f {print $1; exit}' "$out/list.tsv"; }
regexp_of() { printf '^(%s)$' "$(printf '%s\n' "$@" | paste -sd'|' -)"; }

case "$cmd" in
overall)
	[ "$#" -eq 1 ] || fail "usage: measure.sh overall OUT ROUNDS"
	rounds=$1
	clean_check before
	print_env | tee "$out/env-overall.txt"
	# Warm the build cache without running a test, so round 1 builds no more
	# than the others (go test still links every test binary each round).
	go test -tags test -race -count=1 -exec /usr/bin/true ./... >/dev/null || fail "warm-up build"
	for i in $(seq "$rounds"); do
		echo "load before round $i: $(sysctl -n vm.loadavg)"
		/usr/bin/time -l -o "$out/overall-$i.time" go test -tags test -race -count=1 ./... >"$out/overall-$i.log" 2>&1 ||
			fail "go test ./... failed in round $i (see $out/overall-$i.log)"
		read -r u s < <(time_of "$out/overall-$i.time")
		printf 'overall\t%s\t%s\t%s\n' "$i" "$u" "$s" | tee -a "$out/overall.tsv"
	done
	clean_check after
	;;
files)
	[ "$#" -eq 1 ] || fail "usage: measure.sh files OUT ROUNDS"
	rounds=$1
	clean_check before
	print_env | tee "$out/env-files.txt"
	build_list
	build_bins
	mkdir -p "$out/logs"
	for i in $(seq "$rounds"); do
		echo "load before round $i: $(sysctl -n vm.loadavg)"
		for p in $(pkgs); do
			# The package's setup alone: TestMain and init, no test function.
			log=$out/logs/setup-$(basename "$(bin_of "$p")")-$i
			run_bin "$p" '^$' "$log" "$log.time" ||
				fail "the setup run of $p failed (see $log)"
			read -r u s < <(time_of "$log.time")
			printf 'setup\t%s\t%s\t%s\t%s\n' "$p" "$i" "$u" "$s" >>"$out/setup.tsv"
			for f in $(awk -F'\t' -v p="$p" '$1==p {print $3}' "$out/list.tsv" | sort -u); do
				mapfile -t fs < <(funcs_of "$f")
				log=$out/logs/$(printf '%s' "$f" | tr '/' '_')-$i
				run_bin "$p" "$(regexp_of "${fs[@]}")" "$log" "$log.time" ||
					fail "$f failed in round $i (see $log)"
				check_passed "$log" "$p" "${fs[@]}"
				read -r u s < <(time_of "$log.time")
				printf 'file\t%s\t%s\t%s\t%s\n' "$f" "$i" "$u" "$s" | tee -a "$out/files.tsv"
			done
		done
	done
	clean_check after
	;;
select)
	[ "$#" -eq 0 ] || fail "usage: measure.sh select OUT"
	[ -s "$out/overall.tsv" ] && [ -s "$out/files.tsv" ] || fail "run overall and files first"
	awk -F'\t' '
		function med(a, n,   i, j, t) {
			for (i = 2; i <= n; i++) for (j = i; j > 1 && a[j-1] > a[j]; j--) { t = a[j]; a[j] = a[j-1]; a[j-1] = t }
			return a[int((n + 1) / 2)]
		}
		FNR == 1 { fileno++ }
		fileno == 1 { ov[++no] = $3 + $4; next }
		{ k = $2; n[k]++; v[k, n[k]] = $4 + $5; raw[k] = raw[k] sprintf(" %.2f", $4 + $5) }
		END {
			if (no < 1 || no % 2 == 0) { print "measure: FAIL: need an odd number of overall rounds" > "/dev/stderr"; exit 1 }
			for (i = 1; i <= no; i++) { b[i] = ov[i]; ovraw = ovraw sprintf(" %.2f", ov[i]) }
			total = med(b, no)
			printf "overall:%s median %.2f half %.2f\n", ovraw, total, total / 2
			m = 0
			for (k in n) {
				if (n[k] != no) { print "measure: FAIL: " k " has " n[k] " rounds" > "/dev/stderr"; exit 1 }
				for (i = 1; i <= no; i++) c[i] = v[k, i]
				m++; key[m] = k; val[m] = med(c, no)
			}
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
		}' "$out/overall.tsv" <(awk -F'\t' '$1=="file"' "$out/files.tsv")
	;;
spawns)
	[ "$#" -ge 1 ] || fail "usage: measure.sh spawns OUT FILE..."
	clean_check before
	print_env | tee "$out/env-spawns.txt"
	[ -s "$out/list.tsv" ] || build_list
	CHECK_PKGS=$(for f in "$@"; do pkg_of_file "$f"; done | sort -u)
	[ -n "$CHECK_PKGS" ] || fail "unknown files"
	build_bins
	# A wrapper for every command name on PATH logs "pid ppid name sub" and
	# execs the real command by its absolute path, leaving the environment as it
	# was. sub is the first argument that is not an option (for git, after the
	# -C and -c values), cut to its base name, or "-" when it has another form.
	wrap=$out/wrap
	rm -rf "$wrap"
	mkdir -p "$wrap/bin" "$out/spawns"
	realpath_list=$PATH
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
	IFS=: read -ra dirs <<<"$PATH"
	for d in "${dirs[@]}"; do
		[ -d "$d" ] || continue
		for x in "$d"/*; do
			n=${x##*/}
			[ -x "$x" ] && [ ! -d "$x" ] && [ ! -e "$wrap/bin/$n" ] && ln -s ../w "$wrap/bin/$n"
		done
	done
	for f in "$@"; do
		p=$(pkg_of_file "$f")
		[ -n "$p" ] || fail "unknown file $f"
		mapfile -t fs < <(funcs_of "$f")
		base=$out/spawns/$(printf '%s' "$f" | tr '/' '_')
		: >"$wrap/log"
		(
			cd "$(dir_of "$p")"
			PATH=$wrap/bin:$PATH "$(bin_of "$p")" -test.paniconexit0 -test.timeout=10m -test.count=1 \
				-test.v=test2json -test.run "$(regexp_of "${fs[@]}")" -test.trace="$base.trace" >"$base.log" 2>&1 &
			echo $! >"$base.pid"
			wait $!
		) || fail "$f failed (see $base.log)"
		check_passed "$base.log" "$p" "${fs[@]}"
		cp "$wrap/log" "$base.wraplog"
		go tool trace -d=parsed "$base.trace" | go run "$here/forkorigin.go" "$root" >"$base.origin" ||
			fail "cannot read the trace of $f"
		testpid=$(cat "$base.pid")
		echo "== $f =="
		# Leaf names: passed names no other name of the package extends with "/".
		jq -r 'select(.Action=="pass" and .Test!=null) | .Test' "$base.log.json" | sort -u >"$base.passed"
		leaves=$(awk '{ n[NR] = $0 } END { for (i = 1; i <= NR; i++) { leaf = 1; for (j = 1; j <= NR; j++) if (index(n[j], n[i] "/") == 1) { leaf = 0; break }; c += leaf }; print c }' "$base.passed")
		echo "passed-leaf-names: $leaves"
		echo "-- by command (wrapper; parent: test = the test process, <name> = a logged process, unlogged = a process the wrapper did not log) --"
		awk -v t="$testpid" '{ name[$1] = $3; pp[NR] = $2; nm[NR] = $3; sb[NR] = $4 }
			END { for (i = 1; i <= NR; i++) { par = (pp[i] == t) ? "test" : ((pp[i] in name) ? name[pp[i]] : "unlogged"); c[nm[i] "\t" par]++; s[nm[i] "\t" sb[i]]++; tot++ }
				for (k in c) print "cmd\t" k "\t" c[k]; for (k in s) print "sub\t" k "\t" s[k]; print "total\t-\t-\t" tot }' "$wrap/log" | sort -t"$(printf '\t')" -k1,1 -k4,4nr
		echo "-- by origin (trace of the test process) --"
		cat "$base.origin"
		fromtest=$(awk -v t="$testpid" '$2 == t' "$wrap/log" | wc -l | tr -d ' ')
		echo "wrapper-starts-from-test-process: $fromtest"
	done
	clean_check after
	;;
funcs)
	[ "$#" -ge 1 ] || fail "usage: measure.sh funcs OUT FILE..."
	clean_check before
	print_env | tee "$out/env-funcs.txt"
	[ -s "$out/list.tsv" ] || build_list
	CHECK_PKGS=$(for f in "$@"; do pkg_of_file "$f"; done | sort -u)
	[ -n "$CHECK_PKGS" ] || fail "unknown files"
	build_bins
	mkdir -p "$out/funcs"
	for f in "$@"; do
		p=$(pkg_of_file "$f")
		[ -n "$p" ] || fail "unknown file $f"
		for fn in $(funcs_of "$f"); do
			log=$out/funcs/$fn
			run_bin "$p" "^$fn\$" "$log" "$log.time" || fail "$fn failed (see $log)"
			check_passed "$log" "$p" "$fn"
			read -r u s < <(time_of "$log.time")
			printf 'func\t%s\t%s\t%s\t%s\n' "$f" "$fn" "$u" "$s" | tee -a "$out/funcs.tsv"
		done
	done
	clean_check after
	;;
*) fail "unknown subcommand $cmd" ;;
esac
