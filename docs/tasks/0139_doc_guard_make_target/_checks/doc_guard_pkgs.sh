#!/bin/sh
# Checks that the package list of the doc-guard job at the merge base is the
# same, in the same order, as the Makefile's DOC_GUARD_PKGS at HEAD.
#
# This is a temporary script: it runs once by hand on the PR branch before the
# PR is created, and make test and CI do not run it.

set -eu

cd "$(git rev-parse --show-toplevel)"

base=$(git merge-base origin/main HEAD)
head=$(git rev-parse HEAD)

# The packages of the doc-guard job's go test line at the merge base. A missing
# job or line, or an unreadable file, is reported as a failed check.
if ! base_packages=$(git show "$base:.github/workflows/ci.yml" | awk '
	/^  [a-z0-9-]+:$/ { in_job = ($0 == "  doc-guard:"); next }
	in_job && /^[[:space:]]*run:.*go test/ {
		found = 1
		n = split($0, word, /[[:space:]]+/)
		for (i = 1; i <= n; i++) {
			if (word[i] ~ /^\.\//) print word[i]
		}
		exit
	}
	END { if (!found) exit 1 }
'); then
	printf 'the merge base has no doc-guard go test package list\n' >&2
	exit 1
fi

# DOC_GUARD_PKGS at HEAD, joining its backslash continuation lines. A missing
# assignment is reported as a failed check.
if ! head_packages=$(awk '
	/^DOC_GUARD_PKGS[[:space:]]*:=/ { in_list = 1 }
	in_list {
		line = $0
		sub(/#.*/, "", line)
		n = split(line, word, /[[:space:]]+/)
		for (i = 1; i <= n; i++) {
			if (word[i] ~ /^\.\//) print word[i]
		}
		if (line !~ /\\[[:space:]]*$/) exit
	}
	END { if (!in_list) exit 1 }
' Makefile); then
	printf 'the Makefile has no DOC_GUARD_PKGS package list\n' >&2
	exit 1
fi

if [ -z "$base_packages" ]; then
	printf 'the merge base has no doc-guard go test package list\n' >&2
	exit 1
fi
if [ -z "$head_packages" ]; then
	printf 'the Makefile has no DOC_GUARD_PKGS package list\n' >&2
	exit 1
fi

printf 'merge-base: %s\nhead: %s\n' "$base" "$head"
if [ "$base_packages" != "$head_packages" ]; then
	printf 'the package lists differ\nmerge-base:\n%s\nhead:\n%s\n' "$base_packages" "$head_packages" >&2
	exit 1
fi
printf '%s\n' "$head_packages"
