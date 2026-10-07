# 0008 — Deterministic release pipeline

**Date**: 2026-10-04
**Status**: Accepted

## Context

Two failure modes had bitten: a stale local `main` failed the push *after* the
commit and tag were created (orphaning the tag), and release notes were written
by hand, so they were neither reproducible nor reviewable.

## Decision

`mise run release` now syncs with `origin/main` **before** tagging (pushing
unpushed local commits, aborting when behind), renders the changelog from
conventional commits with `scripts/release_notes.py` (Added/Fixed/Changed/Docs/
Internal, merge commits excluded, UTF-8 pinned for Windows), and verifies one
published asset by anonymous download plus SHA-256.

## Consequences

### Positive

- No orphaned tags, and the changelog is a pure function of the commit range.
- No LLM in the release path; identical input yields identical notes.

### Negative / Trade-offs

- Release notes depend on conventional-commit discipline in the history.
- A release must be cut from a synced `main`; the task enforces this by
  aborting rather than guessing.
