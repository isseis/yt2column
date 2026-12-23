#!/usr/bin/env bash
# Checks, before any paid call, the character count of a cached transcript and
# the body limit of the length tier it gets, with the reader and the functions
# the CLI uses. It never uses the network and never changes the cache.
#
# Usage (from the repository root):
#   bash docs/tasks/0170_variable_body_limit/_checks/transcript_tier/run.sh \
#       <cache-dir> <video-url> <expected-body-limit>
set -euo pipefail

if [ $# -ne 3 ]; then
	echo "usage: run.sh <cache-dir> <video-url> <expected-body-limit>" >&2
	exit 2
fi

root=$(git rev-parse --show-toplevel)
here="$root/docs/tasks/0170_variable_body_limit/_checks/transcript_tier"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The reader may tidy the cache it reads, so it reads a copy.
# Copy the contents, so that a symbolic link given as the directory is followed.
mkdir -m 700 "$work/cache"
cp -Rp "$1/." "$work/cache/"
printf '{"Replace":{"%s/internal/writer/zz_transcript_tier_test.go":"%s/tier_test.go"}}\n' \
	"$root" "$here" >"$work/overlay.json"

status=0
(cd "$root" && TIER_CACHE_DIR="$work/cache" TIER_VIDEO_URL="$2" TIER_EXPECT_LIMIT="$3" \
	go test -tags test -overlay "$work/overlay.json" -run '^TestTranscriptTier$' \
	-v -count=1 ./internal/writer) >"$work/out" 2>&1 || status=$?
cat -v "$work/out"

# go test also succeeds when it ran no test, so require the result line.
if [ "$status" -ne 0 ] || ! grep -q 'transcript_tier: chars=' "$work/out"; then
	echo "FAIL: transcript_tier"
	exit 1
fi
echo "PASS: transcript_tier"
