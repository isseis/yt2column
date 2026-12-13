#!/bin/bash
# Measure the maximum resident set size and the wall time of the Go tests
# before and after task 0156 (docs/tasks/0156_local_test_without_race,
# 02_architecture.md sections 3.7, 6.2, and 6.3).
#
# Usage: measure.sh [BEFORE_MAX_BYTES]
#   BEFORE_MAX_BYTES  the "ac17-input" value of the run before the change;
#                     when given, the fixprguard -race median is compared
#                     with it (AC-17).
#   MEASURE_COMBOS    optional space-separated subset of the combinations
#                     (fx-race fx-norace all-race all-norace), to narrow a
#                     breakage check; a narrowed run never passes.
#
# Contract: it prints values only when every check passes, and exits 0
# then. On any check that cannot decide or fails, it prints one line
# "measure.sh: FAIL <check> run=<n> <detail>" to stderr and exits non-zero.
# Work files live in a temporary directory outside the work tree, removed
# on every exit; the build cache is only warmed, never cleaned.
#
# Intended environment: a developer's macOS work tree only (bash 3.2, BSD
# /usr/bin/time -l, vm_stat).

set -u
unset GOGC GOMEMLIMIT GOMAXPROCS GOFLAGS

script_dir=$(cd "$(dirname "$0")" && pwd -P) || exit 2
root=$(cd "$script_dir" && git rev-parse --show-toplevel) || exit 2
root=$(cd "$root" && pwd -P) || exit 2
wrapper="$script_dir/measure_exec.sh"
cd "$root" || exit 2

tmp=${TMPDIR:-/tmp}
work=$(mktemp -d "${tmp%/}/measure0156.XXXXXX") || exit 2
cleanup() { rm -rf "$work"; }
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
# go test builds its binaries under this run's work directory, so the idle
# checks can tell the helpers this run's own tests leave behind (a test may
# leave a detached copy of its binary running for minutes) from another
# work tree's tests.
mkdir "$work/gotmp" || exit 2
export GOTMPDIR="$work/gotmp"

run_no=0
out=
# fail shows what was measured so far (the per-run lines, with the
# compression and swap counts of the runs a pressure stop discarded) before
# the work directory is removed.
fail() {
	if [ -n "$out" ] && [ -s "$out" ]; then cat "$out" >&2; fi
	printf 'measure.sh: FAIL %s run=%s %s\n' "$1" "$run_no" "$2" >&2
	exit 1
}

# first_failure LOG: the first failing test line and the first failing
# package line of a go test log, with control characters replaced.
first_failure() {
	{
		grep -m1 -E '^(--- FAIL|panic)' "$1"
		grep -m1 -E '^FAIL[[:space:]]' "$1"
	} | tr '[:cntrl:]' '?'
}

before_max=
if [ $# -gt 1 ]; then
	echo "usage: measure.sh [BEFORE_MAX_BYTES]" >&2
	exit 2
fi
if [ $# -eq 1 ]; then
	case $1 in
	'' | *[!0-9]* | 0*)
		echo "usage: BEFORE_MAX_BYTES must be a positive integer" >&2
		exit 2
		;;
	esac
	before_max=$1
fi

combos=${MEASURE_COMBOS:-fx-race fx-norace all-race all-norace}
for c in $combos; do
	case $c in
	fx-race | fx-norace | all-race | all-norace) ;;
	*) fail precondition "unknown combination $c" ;;
	esac
done

page_size=
# vm_counters sets vc (Compressions) and vs (Swapouts) in this shell;
# record-format on anything unreadable.
vm_counters() {
	vm_stat >"$work/vm.txt" 2>&1 || fail record-format "vm_stat failed"
	awk '
		NR == 1 { if (match($0, /page size of [0-9]+ bytes/)) { split(substr($0, RSTART, RLENGTH), a, " "); ps = a[4] } }
		/^Compressions:/ { v = $2; sub(/\.$/, "", v); if (v ~ /^[0-9]+$/) { c = v; nc++ } }
		/^Swapouts:/ { v = $2; sub(/\.$/, "", v); if (v ~ /^[0-9]+$/) { s = v; ns++ } }
		END { if (ps == "" || nc != 1 || ns != 1) exit 1; print ps, c, s }
	' "$work/vm.txt" >"$work/vm.val" || fail record-format "vm_stat output"
	read -r ps vc vs <"$work/vm.val"
	if [ -z "$page_size" ]; then page_size=$ps; fi
	[ "$ps" = "$page_size" ] || fail record-format "page size changed"
}

# idle_check before|after: no go build or test and no test binary runs,
# other than a test binary under this run's own work directory.
idle_check() {
	ps -axo pid=,args= >"$work/ps.txt" 2>/dev/null || fail precondition "ps failed"
	awk -v self=$$ -v own="$work/" '
		{
			pid = $1; exe = $2; n = split(exe, p, "/"); b = p[n]
			if (pid == self) next
			if (index(exe, own) == 1 && b ~ /\.test$/) next
			if (b ~ /\.test$/) { print pid, b; found = 1; next }
			if (b == "go" && ($3 == "test" || $3 == "build" || $3 == "run" || $3 == "vet" || $3 == "install")) { print pid, b, $3; found = 1 }
		}
		END { exit found ? 0 : 1 }
	' "$work/ps.txt" >"$work/busy.txt"
	st=$?
	case $st in
	0) fail precondition "$1: $(tr '\n' ';' <"$work/busy.txt" | tr '[:cntrl:]' '?')" ;;
	1) ;;
	*) fail precondition "$1: cannot read the process list (awk exit $st)" ;;
	esac
}

# time_values FILE prints "<maxrss> <real> <footprint>".
time_values() {
	awk '
		NR == 1 && $2 == "real" { r = $1; nr++ }
		$2 == "maximum" && $3 == "resident" { m = $1; nm++ }
		$2 == "peak" && $3 == "memory" && $4 == "footprint" { f = $1; nf++ }
		END {
			if (nr != 1 || nm != 1 || nf != 1) exit 1
			if (m !~ /^[0-9]+$/ || f !~ /^[0-9]+$/ || r !~ /^[0-9]+(\.[0-9]+)?$/) exit 1
			print m, r, f
		}
	' "$1" 2>/dev/null
}

median3() { printf '%s\n' "$@" | sort -g | sed -n 2p; }

go_version=$(go version) || fail precondition "go version failed"
commit=$(git rev-parse HEAD) || fail precondition "git rev-parse failed"
dirty=$(git status --porcelain --untracked-files=no) || fail precondition "git status failed"

out="$work/out.txt"
: >"$out"
emit() { printf '%s\n' "$*" >>"$out"; }

emit "commit: $commit"
[ -z "$dirty" ] || emit "note: the work tree had tracked changes"
emit "machine: $(sw_vers -productName) $(sw_vers -productVersion), $(sysctl -n hw.ncpu) cores, $(sysctl -n hw.memsize) bytes"
emit "go: $go_version"
emit "cache: build cache warmed by one discarded run per combination; -count=1 (no test result cache)"
emit "env: GOGC GOMEMLIMIT GOMAXPROCS GOFLAGS unset"
emit "note: maximum resident set size is the largest of the binary and the descendants it waited for, so it may be a child process's value"
emit "note: the idle checks look only before and after each run, and ignore test binaries under this run's own temporary directory (helpers its own tests leave behind)"

# --- fixprguard package: binary built once, run directly ---------------

measure_fx() {
	combo=$1
	race=
	[ "$combo" = fx-race ] && race=-race
	bin="$work/$combo.test"
	idle_check before
	go test -c -tags test $race -o "$bin" ./internal/fixprguard >"$work/build.log" 2>&1 ||
		fail go-test-exit "$combo build: $(tail -1 "$work/build.log" | tr '[:cntrl:]' '?')"
	limit=3
	[ "$combo" = fx-race ] && limit=6
	valid=0 tries=0 vals_m= vals_r= vals_f= pressed=
	emit ""
	emit "[$combo] /usr/bin/time -l <go test -c -tags test $race ./internal/fixprguard> (in internal/fixprguard)"
	run_no=0
	while :; do
		idle_check before
		vm_counters
		c0=$vc s0=$vs
		(cd internal/fixprguard && /usr/bin/time -l -o "$work/time.txt" "$bin" >"$work/run.log" 2>&1)
		rc=$?
		idle_check after
		vm_counters
		c1=$vc s1=$vs
		[ $rc -eq 0 ] || fail go-test-exit "$combo exit=$rc: $(first_failure "$work/run.log")"
		vals=$(time_values "$work/time.txt") || fail record-format "$combo time file"
		set -- $vals
		m=$1 r=$2 f=$3
		dc=$((c1 - c0)) ds=$((s1 - s0))
		if [ $run_no -eq 0 ]; then
			emit "  warmup: discarded"
			run_no=1
			continue
		fi
		tries=$((tries + 1))
		mark=
		# Pressure: compressed bytes over 5% of the run's max RSS, or any swapout.
		if [ $ds -gt 0 ] || [ $((dc * page_size * 20)) -gt "$m" ]; then
			mark=pressure
			pressed=1
		fi
		if [ "$combo" = fx-race ] && [ -n "$mark" ]; then
			emit "  run $tries: INVALID(pressure) maxrss=$m real=$r footprint=$f compressions+=$dc swapouts+=$ds"
		else
			valid=$((valid + 1))
			vals_m="$vals_m $m" vals_r="$vals_r $r" vals_f="$vals_f $f"
			emit "  run $tries: maxrss=$m real=$r footprint=$f compressions+=$dc swapouts+=$ds${mark:+ (pressure)}"
		fi
		run_no=$((run_no + 1))
		[ $valid -ge 3 ] && break
		if [ $tries -ge $limit ]; then
			fail pressure "$combo valid=$valid of $tries runs"
		fi
	done
	med_m=$(median3 $vals_m) med_r=$(median3 $vals_r) med_f=$(median3 $vals_f)
	emit "  median: maxrss=$med_m real=$med_r footprint=$med_f"
	eval "done_$(echo "$combo" | tr - _)=1"
	if [ "$combo" = fx-race ]; then
		max_m=$(printf '%s\n' $vals_m | sort -g | tail -1)
		emit "ac17-input: fx-race max maxrss=$max_m"
		if [ -n "$before_max" ]; then
			if [ "$med_m" -le "$before_max" ]; then
				emit "ac17: pass median=$med_m before_max=$before_max"
			else
				fail ac17 "median=$med_m before_max=$before_max"
			fi
		fi
	fi
}

# --- whole module: go test -exec wrapper ---------------------------------

measure_all() {
	combo=$1
	race=
	[ "$combo" = all-race ] && race=-race
	go list -tags test $race -f '{{if or .TestGoFiles .XTestGoFiles}}{{.Dir}}{{end}}' ./... >"$work/expected.raw" 2>"$work/list.err" ||
		fail package-set "$combo go list failed"
	awk -v root="$root" 'NF { d = $0; if (d == root) print "."; else if (index(d, root "/") == 1) print substr(d, length(root) + 2); else print "outside:" d }' \
		"$work/expected.raw" | sort >"$work/expected.txt"
	[ -s "$work/expected.txt" ] || fail package-set "$combo expected set is empty"
	valid=0 vals_m= vals_s= vals_r=
	emit ""
	emit "[$combo] /usr/bin/time -l go test -count=1 -exec <measure_exec.sh> -tags test $race ./..."
	run_no=0
	while :; do
		rec="$work/rec"
		rm -rf "$rec" && mkdir "$rec" || fail record-format "record dir"
		idle_check before
		vm_counters
		c0=$vc s0=$vs
		MEASURE_REC_DIR=$rec MEASURE_ROOT=$root /usr/bin/time -l -o "$work/time.txt" \
			go test -count=1 -exec "$wrapper" -tags test $race ./... >"$work/run.log" 2>&1
		rc=$?
		idle_check after
		vm_counters
		c1=$vc s1=$vs
		[ $rc -eq 0 ] || fail go-test-exit "$combo exit=$rc: $(first_failure "$work/run.log")"
		vals=$(time_values "$work/time.txt") || fail record-format "$combo go test time file"
		set -- $vals
		r=$2
		[ -s "$rec/records.tsv" ] || fail record-format "$combo no wrapper records"
		# Per-binary rows: rel start end maxrss, with record-format checks.
		: >"$work/rows.txt"
		while IFS="$(printf '\t')" read -r rel st en brc tf; do
			case $st$en in *[!0-9.]* | '') fail record-format "$combo times of $rel" ;; esac
			[ "$brc" = 0 ] || fail go-test-exit "$combo $rel exit=$brc"
			bv=$(time_values "$tf") || fail record-format "$combo time file of $rel"
			set -- $bv
			printf '%s %s %s %s\n' "$rel" "$st" "$en" "$1" >>"$work/rows.txt"
		done <"$rec/records.tsv"
		cut -d' ' -f1 "$work/rows.txt" | sort >"$work/got.txt"
		extra=$(uniq -d "$work/got.txt" | tr '\n' ' ')
		[ -z "$extra" ] || fail package-set "$combo duplicate: $extra"
		missing=$(comm -23 "$work/expected.txt" "$work/got.txt" | tr '\n' ' ')
		surplus=$(comm -13 "$work/expected.txt" "$work/got.txt" | tr '\n' ' ')
		[ -z "$missing$surplus" ] || fail package-set "$combo missing: $missing surplus: $surplus"
		# Max of the binaries, and the upper bound of the concurrent sum:
		# intervals widened by 1 microsecond each way, starts before ends at
		# equal times, so the bound only grows.
		stats=$(awk '
			{ if ($4 > mx) mx = $4; ev[++n] = sprintf("%.6f 0 %s", $2 - 0.000001, $4); ev[++n] = sprintf("%.6f 1 %s", $3 + 0.000001, $4) }
			END { for (i = 1; i <= n; i++) print ev[i] > "/dev/stderr"; print mx }
		' "$work/rows.txt" 2>"$work/ev.txt")
		sum=$(sort -k1,1g -k2,2n "$work/ev.txt" | awk '{ if ($2 == 0) { cur += $3; if (cur > best) best = cur } else cur -= $3 } END { print best + 0 }')
		dc=$((c1 - c0)) ds=$((s1 - s0))
		mark=
		if [ $ds -gt 0 ] || [ $((dc * page_size * 20)) -gt "$stats" ]; then mark=" (pressure)"; fi
		if [ $run_no -eq 0 ]; then
			emit "  warmup: discarded"
			run_no=1
			continue
		fi
		valid=$((valid + 1))
		vals_m="$vals_m $stats" vals_s="$vals_s $sum" vals_r="$vals_r $r"
		emit "  run $valid: binaries=$(wc -l <"$work/rows.txt" | tr -d ' ') max_binary_maxrss=$stats sum_upper_bound=$sum real=$r compressions+=$dc swapouts+=$ds$mark"
		run_no=$((run_no + 1))
		[ $valid -ge 3 ] && break
	done
	emit "  median: max_binary_maxrss=$(median3 $vals_m) sum_upper_bound=$(median3 $vals_s) real=$(median3 $vals_r)"
	emit "  note: sum_upper_bound is an upper bound of the per-binary values; time precision: /bin/date +%s.%N, widened by 1 microsecond"
	eval "done_$(echo "$combo" | tr - _)=1"
}

for c in $combos; do
	case $c in
	fx-*) measure_fx "$c" ;;
	all-*) measure_all "$c" ;;
	esac
done

run_no=-
for c in fx_race fx_norace all_race all_norace; do
	eval "d=\${done_$c:-}"
	[ -n "$d" ] || fail completeness "missing combination $c"
done
go_version_after=$(go version) || fail precondition "go version failed"
[ "$go_version_after" = "$go_version" ] || emit "note: go version changed to $go_version_after"

cat "$out"
