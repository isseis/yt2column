#!/bin/bash
# go test -exec wrapper for measure.sh. go test starts it as
# "<wrapper> <test binary> <args>..." in the package directory.
#
# Contract: it runs the binary under /usr/bin/time -l, passes the binary's
# stdout, stderr, and exit code through unchanged, and appends one record
# line per run to a file named after the package directory relative to the
# repository root, so two binaries with the same name never share a file.
# It writes nothing else and never changes the binary's arguments.

rec_dir=${MEASURE_REC_DIR:?MEASURE_REC_DIR is not set}
root=${MEASURE_ROOT:?MEASURE_ROOT is not set}

pkg_dir=$(pwd -P)
case $pkg_dir in
"$root") rel=. ;;
"$root"/*) rel=${pkg_dir#"$root"/} ;;
*) rel="outside:$pkg_dir" ;;
esac
# Encode the relative path into one file name: % first, then /.
name=$rel
name=${name//%/%25}
name=${name//\//%2F}
base="$rec_dir/$name"
# A second run of the same package gets its own time file; measure.sh
# reports it as an extra record.
n=1
while [ -e "$base.time.$n" ]; do n=$((n + 1)); done

start=$(/bin/date +%s.%N)
/usr/bin/time -l -o "$base.time.$n" "$@"
rc=$?
end=$(/bin/date +%s.%N)
printf '%s\t%s\t%s\t%s\t%s\n' "$rel" "$start" "$end" "$rc" "$base.time.$n" >>"$rec_dir/records.tsv"
exit "$rc"
