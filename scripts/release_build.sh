#!/usr/bin/env bash
# Cross-compile the release binaries into dist/ and write SHA256SUMS.txt.
#
# Single source of truth for the release target list. Used by the
# `build-release`, `release-check` and `release` mise tasks, and by
# scripts/publish_forge.py downstream (which expects ./dist to hold the
# binaries plus SHA256SUMS.txt).
set -euo pipefail

cd "$(dirname "$0")/.."

targets="linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64"

rm -rf dist
mkdir -p dist

for t in $targets; do
  os=${t%/*}
  arch=${t#*/}
  ext=""
  if [ "$os" = "windows" ]; then ext=".exe"; fi
  echo ">>> $os/$arch"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w" \
    -o "dist/etsi-portal-tool-$os-$arch$ext" ./cmd/etsi-portal-tool
done

( cd dist && sha256sum etsi-portal-tool-* > SHA256SUMS.txt )

echo "== dist/ =="
ls -l dist
