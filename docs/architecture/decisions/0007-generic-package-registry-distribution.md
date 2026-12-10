# 0007 — Distribution through the generic package registry

**Date**: 2026-09-18 (amended 2026-10-07; 2026-10-13; 2026-12-10)
**Status**: Accepted

> The generic package registry is now the **mirror** channel: releases are
> published on GitHub and mirrored here
> ([0013](0013-github-primary-releases.md)). The endpoint rules below still hold.

## Context

An earlier note claimed the forge had no package registry — it does, and
`v0.1.0` had shipped all five binaries through it. The endpoint that fails is
the project uploads API (`POST /projects/:id/uploads`), which rejects the ~40 MB
binaries with HTTP 413. Release asset links also need care: the web route
`/-/packages/generic/...` redirects to the sign-in page even for a public
project.

## Decision

Publish artefacts with `PUT /projects/:id/packages/generic/etsi-portal-tool/<tag>/<file>`
and attach asset links through the API route
`/api/v4/projects/reimes%2Fetsi-portal-tool/packages/generic/...`. After
publishing, download one asset **anonymously** and compare its SHA-256 with the
published `SHA256SUMS.txt`. Consumers install through mise with the table form

```toml
[tools."github:jr2804/etsi-portal-tool"]
version = "latest"
```

## Consequences

### Positive

- Works without any runner, and every artefact is publicly downloadable.
- The anonymous checksum check proves the public path, not just the upload.
- One archive per platform is self-contained: the binary under `bin/` and the
  matching documentation under `site/`, so a single download serves both the
  tool and its manual (offline).

### Negative / Trade-offs

- The mise inline-table form (`"gitlab:..." = { version, api_url }`) is ignored
  on mise 2026.10.3 — the table header form is required.
- Deleting a release does not delete its package files; `DELETE
  /projects/:id/packages/:id` is needed, so old artefacts accumulate.
