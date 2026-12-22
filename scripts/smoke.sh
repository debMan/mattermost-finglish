#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
if [ "$(uname -s)" != Linux ]; then
	echo "The release contains Linux binaries. Run the bundle smoke test on Linux." >&2
	exit 1
fi
version=$(sed -n 's/^[[:space:]]*"version": "\([^"]*\)".*/\1/p' plugin.json)
archive="dist/mattermost-finglish-$version.tar.gz"
if [ ! -f "$archive" ]; then
	sh scripts/package.sh
fi
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT HUP INT TERM
mkdir -p "$stage/plugins/com.debman.mattermost-finglish"
tar -xzf "$archive" -C "$stage/plugins/com.debman.mattermost-finglish"
FINGLISH_SMOKE_BUNDLE_DIR="$stage/plugins" go test -timeout=30s -v ./server -run '^TestBundleRPC$'
