#!/bin/sh
set -eu

: "${RELEASE_TAG:?release tag required}"
# Publish the archives described by release.json, even if dist contains older builds.
names=$(jq -er '.artifacts[].url | split("/") | last' dist/release.json)
set -- dist/release.json dist/plugin.json
while IFS= read -r name; do
    set -- "$@" "dist/$name"
done <<EOF
$names
EOF
gh release create "$RELEASE_TAG" "$@" --verify-tag --title "$RELEASE_TAG" --generate-notes
