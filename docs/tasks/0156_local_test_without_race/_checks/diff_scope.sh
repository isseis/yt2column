#!/bin/bash
# Check the scope of task 0156's diff between the merge base and a commit
# (docs/tasks/0156_local_test_without_race, 03_implementation_plan.md
# step 1-2).
#
# Usage: diff_scope.sh BASE COMMIT
#
# Contract: one line per check, "<check>: pass" or "<check>: FAIL <detail>";
# exit 0 only when all four pass. A commit or file that cannot be read, or
# output of an unexpected form, is a FAIL, never a pass.

set -u
if [ $# -ne 2 ]; then
	echo "usage: diff_scope.sh BASE COMMIT" >&2
	exit 2
fi
root=$(git rev-parse --show-toplevel) || exit 2
cd "$root" || exit 2
base=$(git rev-parse --verify --quiet "$1^{commit}") || { echo "diff_scope.sh: cannot read commit BASE" >&2; exit 2; }
head=$(git rev-parse --verify --quiet "$2^{commit}") || { echo "diff_scope.sh: cannot read commit COMMIT" >&2; exit 2; }

work=$(mktemp -d "${TMPDIR:-/tmp}/diffscope0156.XXXXXX") || exit 2
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

failed=0
report() {
	if [ "$2" = pass ]; then
		echo "$1: pass"
	else
		echo "$1: FAIL $2"
		failed=1
	fi
}

gitq() { git --no-replace-objects -c core.quotePath=false "$@"; }

# show COMMIT PATH OUT: the file's content, or failure.
show() { gitq show "$1:$2" >"$3" 2>/dev/null; }

# --- precommit-scope (AC-02) ----------------------------------------------
# Allowed lines: the go-test hook's entry line, and the comment lines right
# before the hook's "- id: go-test" line.
allowed_lines() {
	awk '
		{ line[NR] = $0 }
		$0 ~ /^[[:space:]]*-[[:space:]]+id:[[:space:]]*go-test[[:space:]]*$/ { hook = NR; nh++ }
		END {
			if (nh != 1) exit 1
			for (i = hook - 1; i >= 1 && line[i] ~ /^[[:space:]]*#/; i--) print i
			for (i = hook + 1; i <= NR; i++) {
				if (line[i] ~ /^[[:space:]]*-[[:space:]]+id:/ || line[i] ~ /^[[:space:]]*$/) break
				if (line[i] ~ /^[[:space:]]+entry:/) { print i; ne++ }
			}
			if (ne != 1) exit 1
		}
	' "$1"
}

check_precommit() {
	f=.pre-commit-config.yaml
	show "$base" $f "$work/pc.old" && show "$head" $f "$work/pc.new" || { report precommit-scope "cannot read $f"; return; }
	allowed_lines "$work/pc.old" >"$work/pc.old.ok" || { report precommit-scope "go-test hook not found at BASE"; return; }
	allowed_lines "$work/pc.new" >"$work/pc.new.ok" || { report precommit-scope "go-test hook not found at COMMIT"; return; }
	env -u GIT_DIFF_OPTS git --no-pager diff --no-index --no-color --no-ext-diff --no-textconv --text --unified=0 \
		"$work/pc.old" "$work/pc.new" >"$work/pc.diff"
	rc=$?
	[ $rc -le 1 ] || { report precommit-scope "diff failed"; return; }
	# Changed line numbers on each side from the hunk headers.
	awk '
		/^@@ / {
			split($2, o, ","); split($3, n, ",")
			os = substr(o[1], 2); oc = (2 in o) ? o[2] : 1
			ns = substr(n[1], 2); nc = (2 in n) ? n[2] : 1
			for (i = 0; i < oc; i++) print "old", os + i
			for (i = 0; i < nc; i++) print "new", ns + i
			seen = 1
		}
	' "$work/pc.diff" >"$work/pc.changed"
	bad=$(awk -v oldok="$work/pc.old.ok" -v newok="$work/pc.new.ok" '
		BEGIN { while ((getline l < oldok) > 0) o[l] = 1; while ((getline l < newok) > 0) n[l] = 1 }
		$1 == "old" && !($2 in o) { printf "old:%s ", $2 }
		$1 == "new" && !($2 in n) { printf "new:%s ", $2 }
	' "$work/pc.changed")
	if [ $rc -eq 1 ] && [ ! -s "$work/pc.changed" ]; then
		report precommit-scope "diff output unreadable"
	elif [ -n "$bad" ]; then
		report precommit-scope "lines outside the go-test entry and its comment: $bad"
	else
		report precommit-scope pass
	fi
}

# --- doc-guard-pkgs (AC-03) and ci-unchanged (AC-05) -----------------------

# The DOC_GUARD_PKGS assignment with its continuation lines. Any other line
# that assigns the variable (+=, ?=, override, a target-specific value)
# makes the block unreadable.
docguard_block() {
	awk '
		$0 ~ /(^|[[:space:]:])DOC_GUARD_PKGS[[:space:]]*(\+|\?|!|::?)?=/ { m++ }
		$0 ~ /^DOC_GUARD_PKGS[[:space:]]*:?=/ { on = 1; n++ }
		on { print; if ($0 !~ /\\$/) on = 0 }
		END { if (n != 1 || m != 1) exit 1 }
	' "$1"
}

# A recipe: the target line and the recipe lines after it. Blank lines
# and comment lines, indented or not, do not end a recipe in make, so a
# recipe line after them still belongs to it; they are compared only when
# such a line follows.
recipe_block() {
	awk -v t="$2" '
		index($0, t ":") == 1 { on = 1; n++; print; next }
		on && /^\t/ { printf "%s", held; held = ""; print; next }
		on && /^[[:space:]]*(#|$)/ { held = held $0 "\n"; next }
		on { on = 0; held = "" }
		END { if (n != 1) exit 1 }
	' "$1"
}

check_makefile() {
	show "$base" Makefile "$work/mk.old" && show "$head" Makefile "$work/mk.new" || {
		report doc-guard-pkgs "cannot read Makefile"
		report ci-unchanged "cannot read Makefile"
		return 1
	}
	if docguard_block "$work/mk.old" >"$work/dg.old" && docguard_block "$work/mk.new" >"$work/dg.new"; then
		if cmp -s "$work/dg.old" "$work/dg.new"; then
			report doc-guard-pkgs pass
		else
			report doc-guard-pkgs "DOC_GUARD_PKGS differs"
		fi
	else
		report doc-guard-pkgs "DOC_GUARD_PKGS assignment not found once"
	fi
}

check_ci() {
	gitq diff --no-renames --name-only "$base" "$head" -- .github/workflows/ >"$work/wf.txt" 2>/dev/null || {
		report ci-unchanged "git diff failed"
		return
	}
	if [ -s "$work/wf.txt" ]; then
		report ci-unchanged "changed under .github/workflows/: $(tr '\n' ' ' <"$work/wf.txt")"
		return
	fi
	[ -s "$work/mk.old" ] && [ -s "$work/mk.new" ] || { report ci-unchanged "cannot read Makefile"; return; }
	for t in test-product-ci test-dev-ci test-ci doc-guard-ci; do
		recipe_block "$work/mk.old" $t >"$work/r.old" && recipe_block "$work/mk.new" $t >"$work/r.new" || {
			report ci-unchanged "recipe $t not found once"
			return
		}
		cmp -s "$work/r.old" "$work/r.new" || { report ci-unchanged "recipe $t differs"; return; }
	done
	report ci-unchanged pass
}

# --- fixprguard-scope (AC-15) ---------------------------------------------

# test_only FILE: a Go file whose build constraint before the package clause
# is exactly "//go:build test". Any other constraint form is not accepted.
test_only() {
	awk '
		/^package[[:space:]]/ { exit }
		# A block comment before the package clause could hide the
		# constraint line from Go, so it is not accepted.
		/\/\*/ { n += 2 }
		/^\/\/go:build/ { n++; if ($0 == "//go:build test") ok++ }
		/^\/\/[[:space:]]*\+build/ { n++ }
		END { exit (n == 1 && ok == 1) ? 0 : 1 }
	' "$1"
}

check_fixprguard() {
	gitq diff --no-renames --name-status "$base" "$head" -- internal/fixprguard/ cmd/fixprguard/ >"$work/fx.txt" 2>/dev/null || {
		report fixprguard-scope "git diff failed"
		return
	}
	bad=
	while IFS="$(printf '\t')" read -r st path rest; do
		[ -n "$path" ] && [ -z "$rest" ] || { bad="$bad unreadable-line"; continue; }
		case $path in *_test.go) continue ;; esac
		case $path in
		*.go) ;;
		*) bad="$bad $path(not a Go test file)"; continue ;;
		esac
		case $st in
		A) sides=$head ;;
		D) sides=$base ;;
		M) sides="$base $head" ;;
		*) bad="$bad $path(status $st)"; continue ;;
		esac
		for c in $sides; do
			if ! show "$c" "$path" "$work/f.go"; then
				bad="$bad $path(unreadable)"
			elif ! test_only "$work/f.go"; then
				bad="$bad $path(not test-only at ${c:0:12})"
			fi
		done
	done <"$work/fx.txt"
	if [ -n "$bad" ]; then
		report fixprguard-scope "$bad"
	else
		report fixprguard-scope pass
	fi
}

check_precommit
check_makefile
check_ci
check_fixprguard
exit $failed
