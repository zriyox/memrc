#!/usr/bin/env bash
# Builds dist/memrc-windows-<arch>-setup.exe. Works on any system with NSIS.
# ARCH=arm64 builds for ARM, VERSION=1.2.3 says what to call it.
set -euo pipefail
cd "$(dirname "$0")/.."
version=${VERSION:-0.0.0} arch=${ARCH:-amd64}
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "VERSION should look like 1.2.3, not $version" >&2; exit 1; }
command -v makensis >/dev/null || { echo "Install NSIS first, for makensis" >&2; exit 1; }
out=$PWD/dist/windows-$arch setup=$PWD/dist/memrc-windows-${arch/amd64/x64}-setup.exe

(cd app/frontend && pnpm install --frozen-lockfile --silent && pnpm run --silent build)
if grep -rq VOICE_API_KEY app/frontend/dist; then echo "The app has made-up data in it" >&2; exit 1; fi
mkdir -p "$out"
export GOOS=windows GOARCH="$arch" CGO_ENABLED=0
go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$out/memrc-cli.exe" ./cmd/memrc
(cd app && go build -trimpath -tags production -ldflags "-s -w -H windowsgui -X main.version=$version" -o "$out/memrc.exe" .)
makensis -V2 -INPUTCHARSET UTF8 "-DVERSION=$version" "-DSOURCE=$out" "-DOUT=$setup" app/build/installer.nsi
ls -lh "$setup"
