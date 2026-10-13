#!/usr/bin/env bash
# Build the per-platform release archives into dist/ and write SHA256SUMS.txt.
#
# Each archive is a zip with the platform executable under bin/ and the offline
# documentation site under site/ (owner decision 2026-10-13, closing the
# "how is the docs site published" question: every release ships its own manual,
# and one download serves offline use — meeting rooms, trains, air-gapped hosts).
#
# Single source of truth for the release target list. Used by the
# `build-release`, `release-check` and `release` mise tasks, and by
# scripts/publish_forge.py downstream (which expects ./dist to hold the
# archives plus SHA256SUMS.txt).
#
# Toolchain: Go for the binaries, uv for the offline site build and the zip
# packaging (python's zipfile module) — both are already release-time
# dependencies of this repository.
set -euo pipefail

cd "$(dirname "$0")/.."

targets="linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64"

# The version comes from the release task ("v2026.10.19" etc.); fall back to the
# newest local tag so ad-hoc build-release runs still pick up a meaningful name
# (and the first release, with no tags, uses 0.0.0-dev). Accept either "vX.Y.Z"
# or "X.Y.Z" — the script prints and files the version with a single leading v.
version="${1:-}"
version="${version#v}"
if [ -z "$version" ]; then
  version="$(git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//' || true)"
fi
if [ -z "$version" ]; then
  version="0.0.0-dev"
fi
echo ">>> version: v$version"

rm -rf dist site-offline
mkdir -p dist

# The offline site: relative links, page.html filenames — double-clickable from
# the filesystem (the hosted-shaped build under site/ uses root-absolute links
# and only works behind a web server).
echo ">>> offline documentation site"
uv run --group docs mkdocs build --strict --no-directory-urls -d site-offline >/dev/null

for t in $targets; do
  os=${t%/*}
  arch=${t#*/}
  ext=""
  if [ "$os" = "windows" ]; then ext=".exe"; fi
  echo ">>> $os/$arch"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w" \
    -o "dist/etsi-portal-tool-v$version-$os-$arch$ext" ./cmd/etsi-portal-tool

  # Package bin/ + site/ + README into the platform zip, then drop the bare
  # binary: the archives are the release artifacts.
  uv run python - "$os" "$arch" "$ext" "$version" <<'PY'
import pathlib, sys, zipfile

os_name, arch, ext, version = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
root = pathlib.Path("dist")
exe = root / f"etsi-portal-tool-v{version}-{os_name}-{arch}{ext}"
out = root / f"etsi-portal-tool-v{version}-{os_name}-{arch}.zip"
readme = pathlib.Path("scripts", "release-readme.txt").read_text(encoding="utf-8")

site = pathlib.Path("site-offline")
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as zf:
    zf.writestr("README.txt", readme)
    zf.write(exe, f"bin/etsi-portal-tool{ext}")
    for p in sorted(site.rglob("*")):
        if p.is_file():
            zf.write(p, f"site/{p.relative_to(site).as_posix()}")
exe.unlink()
PY
done

( cd dist && sha256sum "etsi-portal-tool-v${version}-"*.zip > SHA256SUMS.txt )

echo "== dist/ =="
ls -l dist
