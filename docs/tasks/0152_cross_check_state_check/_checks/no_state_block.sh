#!/usr/bin/env bash
# no_state_block.sh: check that no command document keeps a bash code block
# that takes the worktree state and hashes it, as the shell state check block
# of cross-check-review.md did before the procedures called
# decide worktree-state.
#
# Scope: every Markdown file under .claude/commands/ and .agents/skills/.
# A state block is a code block whose info string is bash, sh, or shell and
# that runs a hash program (shasum, sha256sum, sha1sum, md5sum, md5, or
# openssl dgst), as the removed block did. git hash-object is not one:
# mktrans.md uses it to name a blob, not to take a state.
#
# Run it from anywhere inside the work tree. Exit status: 0 when no state
# block is found, 1 when one is (each printed as <file>:<line>), 2 when a
# directory or a file cannot be read, a code block is never closed, or a
# tilde fence, which this script does not read, is found.
set -eu -o pipefail

root=$(git rev-parse --show-toplevel)
cd "$root"

files=$(find .claude/commands .agents/skills -type f -name '*.md' | LC_ALL=C sort) || {
	echo "no-state-block: cannot list the Markdown files" >&2
	exit 2
}
if [ -z "$files" ]; then
	echo "no-state-block: no Markdown file found" >&2
	exit 2
fi

found=0
while IFS= read -r f; do
	if [ ! -r "$f" ]; then
		echo "no-state-block: cannot read $f" >&2
		exit 2
	fi
	set +e
	out=$(awk '
		# fence returns the number of backquotes that start s after its
		# indentation, and leaves the text after them in after_fence.
		function fence(s,   t) {
			t = s; sub(/^[ \t]*/, "", t)
			if (!match(t, /^`+/)) { after_fence = ""; return 0 }
			after_fence = substr(t, RLENGTH + 1)
			return RLENGTH
		}
		{
			if (!open && $0 ~ /^[ \t]*~~~/) { tilde = 1; exit }
			if (!open) {
				n = fence($0)
				if (n >= 3) {
					open = 1; len = n; start = NR
					info = after_fence
					sub(/^[ \t]+/, "", info); sub(/[ \t].*$/, "", info)
					shell = (info == "bash" || info == "sh" || info == "shell")
				}
				next
			}
			n = fence($0)
			if (n >= len) {
				if (after_fence ~ /^[ \t]*$/) { open = 0; next }
			}
			if (shell && $0 ~ /(^|[^A-Za-z0-9_-])(shasum|sha256sum|sha1sum|md5sum|md5|openssl[ \t]+dgst)([^A-Za-z0-9_-]|$)/) {
				print FILENAME ":" start
				shell = 0
			}
		}
		END { if (tilde) exit 4; if (open) exit 3 }
	' "$f")
	code=$?
	set -e
	if [ "$code" -eq 4 ]; then
		echo "no-state-block: tilde fence in $f" >&2
		exit 2
	elif [ "$code" -eq 3 ]; then
		echo "no-state-block: unclosed code block in $f" >&2
		exit 2
	elif [ "$code" -ne 0 ]; then
		echo "no-state-block: awk failed on $f" >&2
		exit 2
	fi
	if [ -n "$out" ]; then
		printf '%s\n' "$out"
		found=1
	fi
done <<<"$files"

if [ "$found" -ne 0 ]; then
	echo "no-state-block: FAIL: state block found" >&2
	exit 1
fi
echo "no-state-block: PASS: no state block in $(printf '%s\n' "$files" | wc -l | tr -d ' ') files"
