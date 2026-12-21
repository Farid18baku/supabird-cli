#!/bin/sh
# Cross-compiles every release binary with Docker (no local Go needed) and writes SHA256SUMS.
# Usage: ./build.sh 1.0.0
set -e
V="${1:-1.0.0}"
rm -rf dist && mkdir dist
docker run --rm -v "$PWD":/src -w /src -e CGO_ENABLED=0 golang:1.22 sh -c '
for t in windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 linux/amd64 linux/arm64; do
  os=${t%/*}; arch=${t#*/}; ext=""; [ "$os" = windows ] && ext=".exe"
  GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version='"$V"'" -o dist/supabird-$os-$arch$ext .
done'
cd dist && shasum -a 256 supabird-* > SHA256SUMS && cat SHA256SUMS
