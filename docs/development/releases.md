---
title: Releases
---

## Releases

Versioning is CalVer `vYYYY.M.N`, where `N` counts releases within the month and
resets when the month changes (see [ADR 0003](../architecture/decisions/0003-calendar-versioning.md)).

### Local publishing

The forge has **no usable CI runner** — pipelines are created and never picked
up — so releases are built and published from a workstation
([ADR 0006](../architecture/decisions/0006-local-release-publishing.md)):

```bash
mise run release-check   # dry run: next CalVer, changelog preview, cross-compile into dist/
mise run release         # sync, bump, changelog, test, tag, push, build, upload, verify
```

`ETSI_FORGE_TOKEN` (forge GitLab PAT with `api` scope) must be set; the task
aborts before tagging when it is missing. The pipeline is deterministic
([ADR 0008](../architecture/decisions/0008-deterministic-release-pipeline.md)):
it syncs `origin/main` first (aborting when behind, so a tag is never orphaned),
renders the release notes from conventional commits with
`scripts/release_notes.py`, and after uploading anonymously re-downloads one
binary to compare its SHA-256 with the published `SHA256SUMS.txt`.

`scripts/release_build.sh` cross-compiles the same five targets, then packages
each as a zip containing the binary under `bin/`, the matching offline
documentation under `site/` (built with `--no-directory-urls` so it
double-clicks from the filesystem), and a `README.txt` explaining the layout.
`.github/workflows/publish_forge.py` uploads the five zips plus
`SHA256SUMS.txt` to the generic package registry
([ADR 0007](../architecture/decisions/0007-generic-package-registry-distribution.md)).

The release commit also regenerates the documentation reference from the bumped
binary (`mise run docs-gen-reference`, which formats the two pages it wrote), so
the site always describes the released CLI rather than whatever was in the tree.

### Installing a release

```toml title="mise config"
[tools."gitlab:reimes/etsi-portal-tool"]
version = "latest"
api_url = "https://forge.etsi.org/rep/api/v4/"
```

`latest` resolves the newest release through the forge API, so upgrading is
`mise install`. Binaries are also on the
[release page](https://forge.etsi.org/rep/reimes/etsi-portal-tool/-/releases)
with `SHA256SUMS.txt` for verification.

### Known rough edges

- Deleting a release does **not** delete its package files; the registry keeps
  them until `DELETE /projects/:id/packages/:id` is called.
- The mise inline-table form (`"gitlab:..." = { version, api_url }`) is ignored
  on mise 2026.10.3; use the table header form above.
