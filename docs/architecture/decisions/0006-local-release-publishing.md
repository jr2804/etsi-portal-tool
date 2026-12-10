# 0006 — Releases are built and published locally

**Date**: 2026-09-18
**Status**: Superseded by [0013](0013-github-primary-releases.md)

> Releases are now built and published by GitHub Actions, with ETSI Forge
> kept as a push mirror. The reasoning below still holds for the forge half
> (it has no usable CI runner); the build moved off the workstation.
>
> See [0013](0013-github-primary-releases.md).

## Context

The ETSI forge (GitLab) has no usable CI runner: 21 pipelines, zero jobs ever
picked up (all `stuck_or_timeout_failure`/`canceled`), and the GitHub mirror
repository referenced by the release task does not exist. The pipeline file was
dead weight.

## Decision

Build and publish releases locally. `mise run release` runs the test gate,
cross-compiles through `scripts/release_build.sh`, and uploads with
`publish_forge.py`. `.gitlab-ci.yml` was deleted.

## Consequences

### Positive

- Releases no longer depend on infrastructure that will never run.
- The whole pipeline is inspectable and reproducible on one machine.

### Negative / Trade-offs

- Cutting a release needs a workstation with `ETSI_FORGE_TOKEN` and the Go
  toolchain; there is no hosted build.
- Nothing enforces the release steps but the task itself (see
  [0008](0008-deterministic-release-pipeline.md)).
