#!/bin/sh
# Checks that the screen samples and their expected readings differ from the
# merge-base only for the samples the architecture replaces or adds.
# Usage: screen_samples_diff.sh [<commit>]; the compared commit is HEAD unless
# given.
set -eu

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

cd "$(git rev-parse --show-toplevel)"
commit=$(git rev-parse --verify "${1:-HEAD}^{commit}")
base=$(git merge-base origin/main "$commit")
echo "merge-base: $base"
echo "compared commit: $commit"

replaced="claude-question-single claude-question-single-cursor claude-question-multi claude-question-tabs claude-question-tabs-second claude-question-tabs-review claude-merge-question"
added="claude-question-tabs-back claude-question-wrapped-text claude-question-wrapped-option claude-question-no-description claude-permission-current"
status=0

# Check "sample files".
dir=internal/chief/testdata/screens
{
	for n in $replaced; do printf 'M\t%s/%s.ansi\n' "$dir" "$n"; done
	for n in $added; do printf 'A\t%s/%s.ansi\n' "$dir" "$n"; done
} | LC_ALL=C sort >"$work/files.want"
git diff --no-renames --no-ext-diff --no-relative --name-status "$base" "$commit" -- "$dir" >"$work/files.raw"
LC_ALL=C sort "$work/files.raw" >"$work/files.got"
if cmp -s "$work/files.want" "$work/files.got"; then
	echo "OK: sample files"
else
	echo "NG: sample files (expected <, found >)"
	diff "$work/files.want" "$work/files.got" | cat -v || true
	status=1
fi

# Check "expected readings": the table and the values it shares, with the
# entries of the samples above and the values only they use taken out.
rest() {
	git show "$1:internal/chief/screen_test.go" >"$work/source"
	awk -v names="$replaced $added" '
		BEGIN { n = split(names, a, " "); for (i = 1; i <= n; i++) changed[a[i] ".ansi"] = 1 }
		/^const sampleModel / { inside = 1; begun++ }
		/^func TestParseScreenSamples\(/ { inside = 0; ended++ }
		!inside { next }
		skip != "" { if ($0 == skip) skip = ""; next }
		/^\t"[^"]+":/ {
			split($0, part, "\"")
			if (part[2] in changed) { if ($0 ~ /\{$/) skip = "\t},"; next }
		}
		/^\tclaudeFruitSingle[ \t]*= wantScreen\{$/ { skip = "\t}"; next }
		/^\tclaudeFreeTextLabel[ \t]*= "/ { next }
		/^\/\/ wrappedOptionLabel / { comment = 1 }
		/^const wrappedOptionLabel = / { comment = 0; next }
		comment || /^[ \t]*$/ { next }
		{ print }
		END { if (begun != 1 || ended != 1 || skip != "" || comment) exit 1 }
	' "$work/source" >"$work/filtered"
	# gofmt aligns values after ":" and before "=".
	sed -e 's/^[[:space:]]*//' -e 's/^\("[^"]*":\)[[:space:]]*/\1 /' \
		-e 's/^\([A-Za-z]*\)[[:space:]]*= /\1 = /' -e 's/^\([a-z]*:\)[[:space:]]*/\1 /' "$work/filtered"
}
rest "$base" >"$work/table.base"
rest "$commit" >"$work/table.head"
if [ ! -s "$work/table.base" ]; then
	echo "NG: expected readings (the table was not found)"
	status=1
elif ! cmp -s "$work/table.base" "$work/table.head"; then
	echo "NG: expected readings (merge-base <, compared commit >)"
	diff "$work/table.base" "$work/table.head" | cat -v || true
	status=1
else
	echo "OK: expected readings"
fi

exit "$status"
