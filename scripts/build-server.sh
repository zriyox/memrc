#!/usr/bin/env bash
# Builds memrc-server for every system a team might keep one on, into dist/.
# VERSION=1.2.3 says what to call it. It's all Go, so any system can build all of them.
set -euo pipefail
cd "$(dirname "$0")/.."
version=${VERSION:-0.0.0}
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "VERSION should look like 1.2.3, not $version" >&2; exit 1; }
mkdir -p dist
for target in linux/amd64 linux/arm64 darwin/arm64 darwin/amd64 windows/amd64 windows/arm64; do
  os=${target%/*} arch=${target#*/}
  name=memrc-server-${os/darwin/macos}-${arch/amd64/x64}
  [ "$os" = windows ] && name=$name.exe
  GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$version" -o "dist/$name" ./cmd/memrc-server
done
ls -lh dist/memrc-server-*
