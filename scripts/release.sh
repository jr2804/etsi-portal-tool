#!/usr/bin/env bash
# Release script for etsi-portal-tool
# Builds cross-platform binaries and creates a git tag.
set -euo pipefail

VERSION="${1:-v0.1.0}"
RELEASE_DIR="release"

echo "=== Building etsi-portal-tool ${VERSION} ==="

# Ensure we're in the project root
cd "$(dirname "$0")/.."

# Build for all platforms
PLATFORMS=(
  "linux/amd64"
  "linux/arm64"
  "windows/amd64"
  "darwin/amd64"
  "darwin/arm64"
)

mkdir -p "${RELEASE_DIR}"

for platform in "${PLATFORMS[@]}"; do
  GOOS="${platform%/*}"
  GOARCH="${platform#*/}"
  binary="etsi-portal-tool"
  if [ "${GOOS}" = "windows" ]; then
    binary="${binary}.exe"
  fi
  output="${RELEASE_DIR}/${binary}-${GOOS}-${GOARCH}"
  echo "  Building ${GOOS}/${GOARCH}..."
  GOOS="${GOOS}" GOARCH="${GOARCH}" CGO_ENABLED=0 go build -ldflags="-s -w" -o "${output}" ./cmd/etsi-portal-tool/
  sha256sum "${output}" > "${output}.sha256"
done

echo ""
echo "=== Binaries in ${RELEASE_DIR}/ ==="
ls -lh "${RELEASE_DIR}/"

echo ""
echo "=== Creating git tag ${VERSION} ==="
git tag -a "${VERSION}" -m "Release ${VERSION}"
echo "Tag ${VERSION} created. Push with: git push origin ${VERSION}"
