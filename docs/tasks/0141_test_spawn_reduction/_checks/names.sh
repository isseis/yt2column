#!/usr/bin/env bash
# Temporary script of task 0141: compare the sets of passed and skipped test
# names per BASE top-level test function between BASE and AFTER, using
# temporary --shared clones outside the work tree (02_architecture.md, 3.4.2).
#
# Usage:
#   names.sh [--map FILE] [--deleted FILE] [--added FILE] BASE AFTER PKG [PKG...]
#
# Optional input files (tab-separated, no blank or malformed lines):
#   --map FILE      <base_pkg>\t<base_top>\t<after_pkg>\t<after_top>
#   --deleted FILE  <pkg>\t<test_name>
#   --added FILE    <pkg>\t<test_name>
#
# Per-run commit IDs matching -g[0-9a-f]{12} are normalized to -g<ID> before
# comparison. Any unreadable input, test failure, or mismatch exits non-zero.
set -euo pipefail

fail() { echo "names: FAIL: $*" >&2; exit 1; }

map_file=""
deleted_file=""
added_file=""

while [ "$#" -gt 0 ]; do
	case "$1" in
	--map)
		[ "$#" -ge 2 ] || fail "missing value for --map"
		map_file=$2
		shift 2
		;;
	--deleted)
		[ "$#" -ge 2 ] || fail "missing value for --deleted"
		deleted_file=$2
		shift 2
		;;
	--added)
		[ "$#" -ge 2 ] || fail "missing value for --added"
		added_file=$2
		shift 2
		;;
	--)
		shift
		break
		;;
	-*)
		fail "unknown option: $1"
		;;
	*)
		break
		;;
	esac
done

[ "$#" -ge 3 ] || fail "usage: names.sh [--map FILE] [--deleted FILE] [--added FILE] BASE AFTER PKG [PKG...]"
base_ref=$1 after_ref=$2
shift 2
pkgs=("$@")

root=$(git rev-parse --show-toplevel) || fail "not in a git work tree"
root=$(cd "$root" && pwd -P)

# Validate optional input files before doing any test work.
validate_tsv() {
	local label=$1 path=$2 ncols=$3
	[ -f "$path" ] && [ -r "$path" ] || fail "cannot read $label file: $path"
	awk -F'\t' -v ncols="$ncols" -v label="$label" '
		NF != ncols {
			print "names: FAIL: invalid " label " line " NR ": expected " ncols " tab-separated fields" > "/dev/stderr"
			exit 1
		}
		{
			for (i = 1; i <= ncols; i++) {
				if ($i == "") {
					print "names: FAIL: empty field " i " on " label " line " NR > "/dev/stderr"
					exit 1
				}
			}
		}
	' "$path" || exit 1
}

if [ -n "$map_file" ]; then
	validate_tsv "map" "$map_file" 4
	# Reject mapping one (after_pkg, after_top) to two distinct (base_pkg, base_top).
	awk -F'\t' '
		{
			k = $3 "\t" $4
			v = $1 "\t" $2
			if ((k in seen) && seen[k] != v) {
				print "names: FAIL: conflicting map entries for " $3 " " $4 > "/dev/stderr"
				exit 1
			}
			seen[k] = v
		}
	' "$map_file" || exit 1
fi
[ -z "$deleted_file" ] || validate_tsv "deleted" "$deleted_file" 2
[ -z "$added_file" ] || validate_tsv "added" "$added_file" 2

# Snapshot caller worktree state so we verify nothing in it changed.
worktree_snapshot() {
	local head sym st wt_diff idx_diff
	head=$(git -C "$root" rev-parse HEAD) || fail "git rev-parse HEAD failed"
	sym=$(git -C "$root" symbolic-ref --quiet HEAD || echo "(detached)")
	st=$(git -C "$root" status --porcelain) || fail "git status failed"
	wt_diff=$(git -C "$root" --no-replace-objects diff --no-color --no-ext-diff --no-textconv | shasum -a 256) || fail "git diff failed"
	idx_diff=$(git -C "$root" --no-replace-objects diff --cached --no-color --no-ext-diff --no-textconv | shasum -a 256) || fail "git diff --cached failed"
	printf 'HEAD=%s\nSYM=%s\nWTDIFF=%s\nIDXDIFF=%s\nSTATUS:\n%s\n' "$head" "$sym" "$wt_diff" "$idx_diff" "$st"
}

snap_before=$(worktree_snapshot)

base_oid=$(git -C "$root" --no-replace-objects rev-parse --verify "${base_ref}^{commit}") || fail "cannot resolve BASE commit: $base_ref"
after_oid=$(git -C "$root" --no-replace-objects rev-parse --verify "${after_ref}^{commit}") || fail "cannot resolve AFTER commit: $after_ref"

tmp=$(mktemp -d "${TMPDIR:-/tmp}/names-0141.XXXXXX")
cleanup() { rm -rf "$tmp"; }
trap cleanup EXIT

make_checkout() {
	local oid=$1 dir=$2
	git -c core.logAllRefUpdates=false clone -q --shared --no-checkout -- "$root" "$dir" ||
		fail "git clone --shared failed for $oid"
	git -C "$dir" -c core.logAllRefUpdates=false -c core.hooksPath=/dev/null checkout -q --detach "$oid" ||
		fail "git checkout failed for $oid"
}

run_suite() {
	local label=$1 dir=$2 out_json=$3
	local rc=0
	(cd "$dir" && go test -tags test -race -count=1 -json "${pkgs[@]}") >"$out_json" 2>"$out_json.stderr" || rc=$?
	if [ "$rc" -ne 0 ]; then
		cat "$out_json.stderr" >&2
		fail "go test failed for $label (exit $rc)"
	fi
	[ -s "$out_json" ] || fail "empty go test -json output for $label"
	# Verify every line is a JSON object with a string Action, and no fail event occurred.
	jq -e -s '
		(length > 0) and
		all(.[]; (type == "object") and (.Action | type == "string"))
	' "$out_json" >/dev/null 2>"$out_json.jqerr" || {
		cat "$out_json.jqerr" >&2
		fail "unreadable go test -json output for $label"
	}
	jq -e -s 'all(.[]; .Action != "fail")' "$out_json" >/dev/null ||
		fail "fail event found in go test -json output for $label"
}

extract_events() {
	local in_json=$1 action=$2 out_tsv=$3
	jq -r --arg act "$action" '
		select(.Action == $act and (.Test | type == "string") and .Test != "" and (.Package | type == "string") and .Package != "")
		| [.Package, (.Test | gsub("-g[0-9a-f]{12}"; "-g<ID>"))]
		| @tsv
	' "$in_json" | sort -u >"$out_tsv"
}

make_checkout "$base_oid" "$tmp/base"
make_checkout "$after_oid" "$tmp/after"

run_suite "BASE ($base_oid)" "$tmp/base" "$tmp/base.json"
run_suite "AFTER ($after_oid)" "$tmp/after" "$tmp/after.json"

extract_events "$tmp/base.json" "pass" "$tmp/base.pass"
extract_events "$tmp/base.json" "skip" "$tmp/base.skip"
extract_events "$tmp/after.json" "pass" "$tmp/after.pass"
extract_events "$tmp/after.json" "skip" "$tmp/after.skip"

if [ ! -s "$tmp/base.pass" ] && [ ! -s "$tmp/base.skip" ]; then
	fail "no pass or skip test events found in BASE"
fi

# Ensure distinct placeholder files exist for awk inputs so FILENAME matching
# works reliably even when optional input files are empty.
: >"$tmp/empty.map"
: >"$tmp/empty.del"
: >"$tmp/empty.add"
map_in=${map_file:-$tmp/empty.map}
del_in=${deleted_file:-$tmp/empty.del}
add_in=${added_file:-$tmp/empty.add}

# Compare pass and skip sets per BASE top-level test function.
awk -F'\t' \
	-v map_f="$map_in" \
	-v del_f="$del_in" \
	-v add_f="$add_in" \
	-v bp_f="$tmp/base.pass" \
	-v bs_f="$tmp/base.skip" \
	-v ap_f="$tmp/after.pass" \
	-v as_f="$tmp/after.skip" '
	function top_of(name,   idx) {
		idx = index(name, "/")
		return idx > 0 ? substr(name, 1, idx - 1) : name
	}
	function norm_id(s) {
		gsub(/-g[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]/, "-g<ID>", s)
		return s
	}
	function map_after(pkg, name,   t, k, rest, parts) {
		t = top_of(name)
		k = pkg "\t" t
		if (k in amap) {
			split(amap[k], parts, "\t")
			if (name == t) {
				return parts[1] "\t" parts[2]
			}
			rest = substr(name, length(t) + 1)
			return parts[1] "\t" parts[2] rest
		}
		return pkg "\t" name
	}
	FILENAME == map_f {
		# map: base_pkg, base_top, after_pkg, after_top
		amap[$3 "\t" $4] = $1 "\t" $2
		next
	}
	FILENAME == del_f {
		# deleted: pkg, test_name
		n = norm_id($2)
		del_exact[$1 "\t" n] = 1
		if (index(n, "/") == 0) {
			del_top[$1 "\t" n] = 1
		}
		next
	}
	FILENAME == add_f {
		# added: pkg, test_name
		n = norm_id($2)
		added_ok[$1 "\t" n] = 1
		next
	}
	FILENAME == bp_f {
		# base.pass
		k = $1 "\t" $2
		t = $1 "\t" top_of($2)
		if ((t in del_top) || (k in del_exact)) next
		base_tops[t] = 1
		base_pass[k] = 1
		next
	}
	FILENAME == bs_f {
		# base.skip
		k = $1 "\t" $2
		t = $1 "\t" top_of($2)
		if ((t in del_top) || (k in del_exact)) next
		base_tops[t] = 1
		base_skip[k] = 1
		next
	}
	FILENAME == ap_f {
		# after.pass
		mapped = map_after($1, $2)
		split(mapped, mp, "\t")
		t = mp[1] "\t" top_of(mp[2])
		if (!(t in base_tops)) next
		after_pass[mapped] = 1
		next
	}
	FILENAME == as_f {
		# after.skip
		mapped = map_after($1, $2)
		split(mapped, mp, "\t")
		t = mp[1] "\t" top_of(mp[2])
		if (!(t in base_tops)) next
		after_skip[mapped] = 1
		next
	}
	END {
		err = 0
		for (k in base_pass) {
			if (!(k in after_pass)) {
				print "names: FAIL: missing pass in AFTER: " k > "/dev/stderr"
				err = 1
			}
		}
		for (k in after_pass) {
			if (!(k in base_pass) && !(k in added_ok)) {
				print "names: FAIL: unlisted extra pass in AFTER: " k > "/dev/stderr"
				err = 1
			}
		}
		for (k in base_skip) {
			if (!(k in after_skip)) {
				print "names: FAIL: missing skip in AFTER: " k > "/dev/stderr"
				err = 1
			}
		}
		for (k in after_skip) {
			if (!(k in base_skip)) {
				print "names: FAIL: extra skip in AFTER: " k > "/dev/stderr"
				err = 1
			}
		}
		if (err) exit 1
		nt = 0; np = 0; ns = 0
		for (t in base_tops) nt++
		for (k in base_pass) np++
		for (k in base_skip) ns++
		printf "compared_top_funcs=%d base_pass=%d base_skip=%d\n", nt, np, ns
	}
' "$map_in" "$del_in" "$add_in" "$tmp/base.pass" "$tmp/base.skip" "$tmp/after.pass" "$tmp/after.skip"

snap_after=$(worktree_snapshot)
[ "$snap_before" = "$snap_after" ] || fail "work tree state changed during names.sh run"

echo "base: $base_oid"
echo "after: $after_oid"
echo "packages: ${pkgs[*]}"
echo "names: PASS"
