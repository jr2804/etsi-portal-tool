---
title: Releases
---

## Releases

Versioning is CalVer `vYYYY.M.N`, where `N` counts releases within the month and
resets when the month changes (see [ADR 0003](../architecture/decisions/0003-calendar-versioning.md)).

### Publishing

Releases are built and published by GitHub Actions; ETSI Forge is kept as a
push mirror ([ADR 0013](../architecture/decisions/0013-github-primary-releases.md)):

```bash
mise run release-check   # dry run: next CalVer + changelog preview + cross-compile into dist/
mise run release         # main only: sync origin, bump, changelog, test, tag, push the tag
```

`mise run release` stops at the tag push. The push triggers
`.github/workflows/release.yml`, which

1. resolves the tag to its commit and skips the release when that commit's
   message carries `[skip release]` — a tag push has no `head_commit`, so
   the tag is the only reliable pointer to the commit;
2. refuses a tag whose version does not match `internal/version/version.go`;
3. runs `go vet ./...` and `go test ./...`;
4. builds the five platform archives **once** with `scripts/release_build.sh`;
5. attaches them to a **GitHub Release** with the deterministic changelog from
   `scripts/release_notes.py`;
6. mirrors the branch, the tag and the same archives to ETSI Forge (the
   `forge-mirror` job, which needs the `FORGE_MIRROR_TOKEN` secret) and
   re-downloads one archive anonymously to match its SHA-256 against
   `SHA256SUMS.txt`;
7. repacks the same five binaries into PEP 427 platform wheels with
   `scripts/build_wheels.py`, validates them (`twine check --strict` plus an
   isolated `uvx` smoke test), and publishes them to PyPI via OIDC Trusted
   Publishing (the `pypi` job — `id-token: write`, empty environment, no
   stored token secret; see [ADR 0015](../architecture/decisions/0015-pypi-wheel-distribution.md)).

`scripts/release_build.sh` cross-compiles the same five targets, then packages
each as a zip containing the binary under `bin/`, the matching offline
documentation under `site/` (built with `--no-directory-urls` so it
double-clicks from the filesystem), and a `README.txt` explaining the layout.

### Installing a release

```toml title="mise config"
[tools."github:jr2804/etsi-portal-tool"]
version = "latest"
```

`latest` resolves the newest GitHub release, so upgrading is `mise install`.
The archives are also on the
[release page](https://github.com/jr2804/etsi-portal-tool/releases/latest) with
`SHA256SUMS.txt` for verification. ETSI Forge carries the same releases as a
mirror.

### Known rough edges

- Deleting a release does **not** delete its package files; the registry keeps
  them until `DELETE /projects/:id/packages/:id` is called.
- The mise inline-table form (`"github:..." = { version }`) is ignored
  on mise 2026.10.3; use the table header form above.
