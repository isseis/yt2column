#!/bin/sh
# Temporary check for task 0159: the diff between the merge base and a commit
# of the PR stays within the places the plan allows.
# Usage: diff_scope.sh <compared-commit>   (from any directory of the work tree)
# Prints one line per check and exits 0 only when all four pass.
set -u
LC_ALL=C
export LC_ALL

if [ $# -ne 1 ]; then
	echo "usage: $0 <compared-commit>" >&2
	exit 2
fi
cd "$(git rev-parse --show-toplevel)" || exit 2 # pathspecs below are relative to the top
cmp_commit=$(git rev-parse --verify "$1^{commit}") || exit 2
git rev-parse --verify -q "refs/remotes/origin/main^{commit}" >/dev/null || exit 2
base=$(git merge-base origin/main "$cmp_commit") || exit 2

tmp=$(mktemp -d "${TMPDIR:-/tmp}/diff_scope.XXXXXX") || exit 2
trap 'rm -rf "$tmp"' EXIT

M=internal/fixprguard/mentions.go
MT=internal/fixprguard/mentions_test.go
TH=cmd/fixprguard/test_helpers.go
MAIN=cmd/fixprguard/main_test.go
MOCK=internal/cmdrunner/testutil/mocks.go
MOCKT=internal/cmdrunner/testutil/mocks_test.go

fails=0
report() { # name status detail
	echo "$1: $2${3:+ ($3)}"
	[ "$2" = PASS ] || fails=$((fails + 1))
}

# show writes the file as of a commit to $tmp/<tag>.<n> and prints the path.
show() { # commit path tag
	out="$tmp/$3.$(printf %s "$2" | tr '/' '_')"
	git show "$1:$2" >"$out" || return 1
	printf %s "$out"
}

# decls lists the top-level declarations of a Go file as
# "<start>\t<end>\t<header line>"; an import declaration has the header
# "import". A declaration whose header ends in "(" or "{" ends at the next
# line that is exactly ")" (a const, var, or type group) or "}" (a function,
# whose signature may span lines, or a braced value).
decls() {
	awk '
	/^import / {
		if ($0 ~ /\($/) { start = NR; want = ")"; hdr = "import"; open = 1 } else print NR "\t" NR "\timport"
		next
	}
	open == 0 && /^(func|const|var|type) / {
		if ($0 ~ /[({]$/) { start = NR; hdr = $0; want = ($0 !~ /^func / && $0 ~ /\($/) ? ")" : "}"; open = 1 }
		else print NR "\t" NR "\t" $0
		next
	}
	open == 1 && $0 == want { print start "\t" NR "\t" hdr; open = 0 }
	END { if (open) exit 1 }
	' "$1"
}

# decl_range prints "<start>-<end>" of the one declaration whose header starts
# with the prefix; anything but exactly one is a failure.
decl_range() { # decls-file prefix
	awk -F '\t' -v p="$2" 'index($3, p) == 1 { r = $1 "-" $2; n++ } END { if (n != 1) exit 1; print r }' "$1"
}

# tail_range prints the range from the first line matching the pattern inside
# the declaration to its end (for the part of a test that runs the cases).
tail_range() { # file decls-file prefix pattern
	rg=$(decl_range "$2" "$3") || return 1
	awk -v s="${rg%-*}" -v e="${rg#*-}" -v pat="$4" 'NR >= s && NR <= e && $0 ~ pat { print NR "-" e; found = 1; exit } END { if (!found) exit 1 }' "$1"
}

# until_for prints the range from the first line matching the pattern inside
# the declaration to the line before the next `for _, tc := range` line.
until_for() { # file decls-file prefix pattern
	rg=$(decl_range "$2" "$3") || return 1
	awk -v s="${rg%-*}" -v e="${rg#*-}" -v pat="$4" '
	NR >= s && NR <= e {
		if (!from && $0 ~ pat) from = NR
		else if (from && $0 ~ /^\t+for _, tc := range/) { print from "-" (NR - 1); done = 1; exit }
	}
	END { if (!done) exit 1 }' "$1"
}

# changes prints "D <line>" for each base line a diff removes and "A <line>"
# for each line of the compared file it adds.
changes() { # path
	git diff -U0 --no-color --no-ext-diff --no-renames "$base" "$cmp_commit" -- "$1" >"$tmp/diff.out" || return 1
	awk '
	/^@@ / {
		split($2, a, ","); split($3, b, ",")
		as = substr(a[1], 2) + 0; ac = (a[2] == "") ? 1 : a[2] + 0
		bs = substr(b[1], 2) + 0; bc = (b[2] == "") ? 1 : b[2] + 0
		for (i = 0; i < ac; i++) print "D\t" as + i
		for (i = 0; i < bc; i++) print "A\t" bs + i
	}' "$tmp/diff.out"
}

# judge reads the base declarations, the compared file'"'"'s declarations, and
# the changes, and fails on a change outside the allowed ranges. A removed line
# must be in a base range. An added line must be in a compared range, or, when
# new declarations are allowed, outside every declaration, in an import, or in
# a declaration whose header the base does not have.
judge() { # base-decls new-decls changes base-ranges new-ranges allow-new
	awk -F '\t' -v br="$4" -v nr="$5" -v allow="$6" '
	function within(list, ln,   n, i, r, p) {
		n = split(list, r, " ")
		for (i = 1; i <= n; i++) { split(r[i], p, "-"); if (ln >= p[1] + 0 && ln <= p[2] + 0) return 1 }
		return 0
	}
	FILENAME == ARGV[1] { bh[$3] = 1; next }
	FILENAME == ARGV[2] { nd++; ns[nd] = $1; ne[nd] = $2; nh[nd] = $3; next }
	{
		ok = 0
		if ($1 == "D") ok = within(br, $2)
		else {
			ok = within(nr, $2)
			if (!ok && allow == 1) {
				found = 0
				for (i = 1; i <= nd; i++) if ($2 >= ns[i] && $2 <= ne[i]) {
					found = 1
					if (nh[i] == "import" || !(nh[i] in bh)) ok = 1
				}
				if (!found) ok = 1
			}
		}
		if (!ok) { bad++; print "  outside the allowed places: " $1 " line " $2 }
	}
	END { exit bad > 0 }' "$1" "$2" "$3"
}

# --- scope ---------------------------------------------------------------
if files=$(git diff --name-only --no-ext-diff --no-renames "$base" "$cmp_commit" -- internal cmd); then
	extra=$(printf '%s\n' "$files" | grep -v -F -x -e '' -e "$M" -e "$MT" -e "$TH" -e "$MAIN" -e "$MOCK" -e "$MOCKT")
	echo "changed files under internal/ and cmd/:"
	printf '%s\n' "$files" | sed 's/^/  /' | cat -v
	if [ -z "$extra" ]; then report scope PASS; else report scope FAIL "other files changed: $(printf '%s' "$extra" | tr '\n' ' ' | cat -v)"; fi
else
	report scope FAIL "git diff failed"
fi

# --- output-types --------------------------------------------------------
type_block() { # file
	awk '
	/^type MentionScanRequest struct \{/ { on = 1 }
	on { print }
	on && /^type MentionScanResult struct \{/ { last = 1 }
	on && last && $0 == "}" { done = 1; exit }
	END { if (!done) exit 1 }' "$1"
}
if bf=$(show "$base" "$M" base) && nf=$(show "$cmp_commit" "$M" new) &&
	type_block "$bf" >"$tmp/types.base" && type_block "$nf" >"$tmp/types.new" &&
	[ -s "$tmp/types.base" ]; then
	if cmp -s "$tmp/types.base" "$tmp/types.new"; then report output-types PASS; else report output-types FAIL "the output type block differs"; fi
else
	report output-types FAIL "could not locate the type block"
fi

# --- reads-only ----------------------------------------------------------
if bf=$(show "$base" "$M" base) && nf=$(show "$cmp_commit" "$M" new) &&
	decls "$bf" >"$tmp/m.bdecl" && decls "$nf" >"$tmp/m.ndecl" &&
	br=$(decl_range "$tmp/m.bdecl" 'func (g *GitHub) PRMentions(') &&
	nr=$(decl_range "$tmp/m.ndecl" 'func (g *GitHub) PRMentions(') && changes "$M" >"$tmp/m.chg"; then
	if out=$(judge "$tmp/m.bdecl" "$tmp/m.ndecl" "$tmp/m.chg" "$br" "$nr" 1); then report reads-only PASS; else report reads-only FAIL; printf '%s\n' "$out" | cat -v; fi
else
	report reads-only FAIL "could not locate PRMentions"
fi

# --- test-cases ----------------------------------------------------------
ranges_mt() { # decls-file file
	r=""
	for p in 'func (in msInput) restSteps(' 'func (in msInput) steps(' 'func runMentions(' 'func runMentionsCtx('; do
		one=$(decl_range "$1" "$p") || return 1
		r="$r $one"
	done
	tail=$(tail_range "$2" "$1" 'func TestPRMentionsErrors(' '^		t[.]Run[(]tc[.]name,') || return 1
	printf '%s' "$r $tail"
}
tc_ok=1
if bf=$(show "$base" "$MT" base) && nf=$(show "$cmp_commit" "$MT" new) &&
	decls "$bf" >"$tmp/t.bdecl" && decls "$nf" >"$tmp/t.ndecl" &&
	br=$(ranges_mt "$tmp/t.bdecl" "$bf") && nr=$(ranges_mt "$tmp/t.ndecl" "$nf") && changes "$MT" >"$tmp/t.chg"; then
	out=$(judge "$tmp/t.bdecl" "$tmp/t.ndecl" "$tmp/t.chg" "$br" "$nr" 1) || { tc_ok=0; printf '%s\n' "$out" | sed "s|^|  $MT:|" | cat -v; }
else
	tc_ok=0
	echo "  $MT: could not locate the allowed places"
fi
if bf=$(show "$base" "$MAIN" base) && nf=$(show "$cmp_commit" "$MAIN" new) &&
	decls "$bf" >"$tmp/a.bdecl" && decls "$nf" >"$tmp/a.ndecl" &&
	br=$(until_for "$bf" "$tmp/a.bdecl" 'func TestMentionsRun(' '^		t[.]Run[(]tc[.]name,') &&
	nr=$(until_for "$nf" "$tmp/a.ndecl" 'func TestMentionsRun(' '^		t[.]Run[(]tc[.]name,') && changes "$MAIN" >"$tmp/a.chg"; then
	out=$(judge "$tmp/a.bdecl" "$tmp/a.ndecl" "$tmp/a.chg" "$br" "$nr" 0) || { tc_ok=0; printf '%s\n' "$out" | sed "s|^|  $MAIN:|" | cat -v; }
else
	tc_ok=0
	echo "  $MAIN: could not locate the allowed places"
fi
if [ "$tc_ok" = 1 ]; then report test-cases PASS; else report test-cases FAIL; fi

[ "$fails" -eq 0 ]
