#!/bin/sh
# Run the given command with the entry git puts at the front of PATH for a
# hook taken away, so the command sees the PATH of the shell that ran git.
#
# Go's test result cache keys on the value of every environment variable a
# test reads, and the packages whose tests look up a command read PATH. Run
# from the pre-commit hook with git's exec-path in front, they would miss the
# results `make test` cached in the same shell and run again.
#
# Only a first entry equal to `git --exec-path` is removed, which undoes what
# git did; outside a hook the first entry is something else and PATH is left
# as it is.
set -eu

if [ "$#" -eq 0 ]; then
	echo "usage: $0 command [argument ...]" >&2
	exit 2
fi

exec_path=$(git --exec-path)
case $PATH in
"$exec_path":*) PATH=${PATH#"$exec_path":} ;;
esac
export PATH
exec "$@"
