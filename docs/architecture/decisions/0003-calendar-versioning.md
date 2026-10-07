# 0003 — Calendar versioning for releases

**Date**: 2026-08-26
**Status**: Accepted

## Context

Semantic versioning implies compatibility promises that an end-user CLI does not
make: there is no API contract to break, and "major" bumps would be invented to
signal significance.

## Decision

Version releases as CalVer `vYYYY.M.N`, where `N` counts releases within the
month and resets when the month changes. `mise run release` computes and bumps
it from `git tag --list 'v2*'`.

## Consequences

### Positive

- The tag states when the release shipped; no fake major versions.
- Version bumps are mechanical, not a negotiation.

### Negative / Trade-offs

- The version says nothing about compatibility; breaking changes are described
  in the changelog instead.
- Two releases in one month share a prefix, so `N` carries the ordering.
