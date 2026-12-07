#!/usr/bin/env bash
# Puts dist/memrc.app on a disk image: pack-mac.sh dist/memrc-macos-arm64.dmg
set -euo pipefail
cd "$(dirname "$0")/.."
stage=$(mktemp -d)
ditto dist/memrc.app "$stage/memrc.app"
ln -s /Applications "$stage/Applications"
hdiutil create -quiet -ov -volname memrc -srcfolder "$stage" -fs HFS+ -format UDZO "$1"
ls -lh "$1"
