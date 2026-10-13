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
    -o "dist/etsi-portal-tool-$os-$arch$ext" ./cmd/etsi-portal-tool

  # Package bin/ + site/ + README into the platform zip, then drop the bare
  # binary: the archives are the release artifacts.
  uv run python - "$os" "$arch" "$ext" <<'PY'
import pathlib, sys, zipfile

os_name, arch, ext = sys.argv[1], sys.argv[2], sys.argv[3]
root = pathlib.Path("dist")
exe = root / f"etsi-portal-tool-{os_name}-{arch}{ext}"
out = root / f"etsi-portal-tool-{os_name}-{arch}.zip"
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

( cd dist && sha256sum etsi-portal-tool-*.zip > SHA256SUMS.txt )

echo "== dist/ =="
ls -l dist
