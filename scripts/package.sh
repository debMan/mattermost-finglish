#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

version=$(sed -n 's/^[[:space:]]*"version": "\([^"]*\)".*/\1/p' plugin.json)
test -n "$version"
mkdir -p dist
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT HUP INT TERM
mkdir -p "$stage/server/dist"
cp plugin.json "$stage/"
mkdir "$stage/licenses"
cp internal/finglish/upstream/LICENSE.txt "$stage/licenses/elektito-finglish-MIT.txt"
cp internal/finglish/upstream/NOTICE.md "$stage/licenses/elektito-finglish-NOTICE.md"

for arch in amd64 arm64; do
	CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -buildvcs=false -trimpath -ldflags='-s -w' \
		-o "$stage/server/dist/plugin-linux-$arch" ./server
done

archive="dist/mattermost-finglish-$version.tar.gz"
tar -czf "$stage/bundle.tar.gz" -C "$stage" plugin.json server licenses
mv "$stage/bundle.tar.gz" "$archive"
printf 'Built %s\n' "$archive"
