# 0013 — GitHub is the primary home; ETSI Forge is a push mirror

**Date**: 2026-12-10
**Status**: Accepted

Supersedes [0006](0006-local-release-publishing.md). ADR 0007 (the generic
package registry) still governs how the archives reach the Forge; ADR 0008
(the deterministic changelog) still governs the release notes.

## Context

The ETSI Forge (GitLab) has no usable CI runner: 21 pipelines, zero jobs
ever picked up (all `stuck_or_timeout_failure`/`canceled`). ADR 0006
reacted by moving release building and publishing onto a workstation, which
works but ties every release to one machine that holds a Forge token.

GitHub was meanwhile only a CI mirror: `build-release.yml` built binaries
on GitHub runners and published them to the Forge. Two homes, one build, and
a workflow that ran on every tag push whether or not a release was wanted.

Jan approved the move: GitHub becomes the primary home for the source, the
tags and the releases, with the Forge kept as a mirror. Nothing depends on
the project yet, so the Go module path could move with it.

## Decision

GitHub is the primary home. `origin` points at
`github.com/jr2804/etsi-portal-tool`; `forge` points at the ETSI Forge
project and receives a mirror push.

`.github/workflows/release.yml` owns the whole release. A tag push (v*)
resolves the tag to its commit, applies the `[skip release]` rule and the
version guard, runs the tests, builds the five platform archives **once**
with `scripts/release_build.sh`, attaches them to a GitHub Release with the
deterministic changelog, and then mirrors the branch, the tag and the same
files to the Forge generic registry.

The Go module path becomes `github.com/jr2804/etsi-portal-tool`.

`mise run release` stops at the tag push. Building and publishing happen on
the runners, not on the workstation.

## Consequences

### Positive

- One build, one release, two homes in sync: the Forge release page and the
  GitHub Release carry the same archives and the same checksums.
- Cutting a release no longer needs a workstation with a Forge token and
  the Go toolchain.
- The skip rule finally has a home: `[skip release]` on the tagged commit
  suppresses the release.
- The version guard rejects a tag that does not match the binary, so an
  archive can no longer be published under the wrong version.

### Negative / Trade-offs

- The mirror job needs a Forge token as the GitHub secret
  `FORGE_MIRROR_TOKEN`; without it the mirror step fails and the Forge falls
  behind GitHub.
- The module path change breaks every import path. Approved, because no
  consumer depends on the project yet.
- The mirror pushes the branch and the released tag, not the whole tag set:
  the two tags that only ever existed on GitHub would otherwise become Forge
  tags for versions that were never released there.
- The forge keeps its own history. The two repositories are mirrored by
  push, not by a two-way sync, so a change made on the Forge alone would
  have to be pushed to GitHub by hand.
