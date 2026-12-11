# 0015 — PyPI wheel distribution via Trusted Publishing

**Date**: 2026-12-11
**Status**: Accepted

Extends [0013](0013-github-primary-releases.md): GitHub Releases and the
ETSI Forge mirror remain; PyPI becomes a third distribution channel fed
from the same single build.

## Context

Many delegates and agent setups already use `uv`, `uvx`, `pipx`, `pip` or
`mise`'s `pypi:` backend to install CLI tools without downloading release
archives by hand. Distributing `etsi-portal-tool` on PyPI lets those users
install or run it in one command (`uv tool install etsi-portal-tool`,
`uvx etsi-portal-tool`, `pip install etsi-portal-tool`).

The repository's root `pyproject.toml` exists solely for the local docs and
browser-tracing toolchain (`requires-python = ">=3.13"`, git URL dependency
on `jev-ultrafast`). It cannot be used to build a distributable package
for PyPI.

## Decision

Add a `pypi` job to `.github/workflows/release.yml` (downstream of
`release`, in parallel with `forge-mirror`) that repacks the already-built
binaries from `dist/` into five PEP 427 platform wheels using a standalone
stdlib-only script (`scripts/build_wheels.py`) and uploads them to PyPI via
`pypa/gh-action-pypi-publish@release/v1` using OIDC Trusted Publishing.

- **One build, three channels.** `scripts/build_wheels.py` reads the exact
  compiled binaries from `dist/etsi-portal-tool-v<ver>-<os>-<arch>.zip`
  with zero Go recompilation.
- **Direct native executable.** Each wheel places the static Go binary
  under `etsi_portal_tool-<ver>.data/scripts/etsi-portal-tool[.exe]` with
  zero runtime Python dependencies (`py3-none-<platform>`). Installers copy
  the native binary straight onto `PATH` with no Python shim process in
  front of CLI or stdio MCP invocations.
- **Platform tags match Go 1.27 outputs.** Static Linux (`CGO_ENABLED=0`)
  ships compressed `manylinux_2_17` + `manylinux2014` + `musllinux_1_1`
  tags; macOS ships `macosx_13_0_x86_64` and `macosx_13_0_arm64` (matching
  the Mach-O `LC_BUILD_VERSION` `minos=13.0.0`); Windows ships `win_amd64`.
- **Wheels only (no sdist).** Unsupported platforms get a clean resolver
  error instead of downloading a source tarball that fails without Go 1.27.
- **Trusted Publishing with empty environment.** The `pypi` job requests
  `id-token: write` and omits `environment:` to match the configured PyPI
  Trusted Publisher (`release.yml`, empty environment). No API token secret
  is stored in GitHub.
- **Pre-publish gate.** Before uploading, the job runs `twine check
  --strict` on all five wheels and smoke-tests installing the Linux x86_64
  wheel with `uvx --isolated --no-index --find-links dist/wheels`.

## Consequences

### Positive

- Delegates and agent runners can install or run `etsi-portal-tool` via
  `uvx`, `uv tool install`, `pip`, `pipx` or `mise` (`pypi:`) with zero
  Go toolchain and zero Python runtime overhead.
- No long-lived PyPI token to rotate; OIDC Trusted Publishing mints
  short-lived credentials and PEP 740 attestations automatically.
- `pyproject.toml` and `uv.lock` stay dedicated to the docs and tracing
  toolchain with no build-backend complexity.
- `skip-existing: true` keeps `workflow_dispatch` re-runs idempotent if a
  later sibling job needs retrying.

### Negative / Trade-offs

- PyPI versions are immutable: a broken release cannot be overwritten and
  requires cutting the next CalVer patch.
- Platform coverage on PyPI matches the five Go targets in
  `scripts/release_build.sh`; other architectures still build from source.
- The PyPI wheel carries only the binary, not the bundled offline docs
  site (which stays in the GitHub/Forge release archives and on GitHub
  Pages).
