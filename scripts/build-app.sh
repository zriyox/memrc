#!/usr/bin/env bash
# Builds dist/memrc.app. Arguments are extra Go build tags, for tests.
# ARCH=amd64 builds for Intel, VERSION=1.2.3 says what to call it.
set -euo pipefail
cd "$(dirname "$0")/.."
version=${VERSION:-0.0.0}
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "VERSION should look like 1.2.3, not $version" >&2; exit 1; }
arch=${ARCH:-$(go env GOARCH)}
tags=production${1:+,$1}
app=dist/memrc.app

(cd app/frontend && pnpm install --frozen-lockfile --silent && pnpm run --silent build)
if grep -rq VOICE_API_KEY app/frontend/dist; then echo "The app has made-up data in it" >&2; exit 1; fi
rm -rf "$app" && mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
clang=arm64; [ "$arch" = amd64 ] && clang=x86_64
export MACOSX_DEPLOYMENT_TARGET=13.0 GOOS=darwin GOARCH="$arch" CGO_ENABLED=1 CC="clang -arch $clang"
export CGO_CFLAGS="-mmacosx-version-min=13.0" CGO_LDFLAGS="-mmacosx-version-min=13.0"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$app/Contents/MacOS/memrc" ./cmd/memrc
(cd app && go build -trimpath -tags "$tags" -ldflags "-s -w -X main.version=$version" -o "../$app/Contents/MacOS/memrc-app" .)
sed "s/VERSION/$version/" app/build/Info.plist > "$app/Contents/Info.plist"
cp app/build/icon.icns "$app/Contents/Resources/icon.icns"
for lang in en zh-Hans zh-Hant; do
  mkdir -p "$app/Contents/Resources/$lang.lproj"
  cp app/build/InfoPlist.strings "$app/Contents/Resources/$lang.lproj/"
done
find "$app" -name '._*' -delete
# Not a real signature, but a Mac won't run an app without one.
codesign --force --sign - "$app/Contents/MacOS/memrc" "$app"
du -sh "$app"
