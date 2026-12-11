---
title: Decisions (ADRs)
---

## Architecture decision records

Code explains *what* exists; these records explain *why* the alternatives were
rejected and *when* the choice was made, so settled questions are not
relitigated. Format is Nygard's (Context / Decision / Consequences); the
lifecycle is Proposed → Accepted → Superseded.

| ADR | Decision | Status | Date |
| --- | -------- | ------ | ---- |
| [0001](0001-lean-dox-framework.md) | Lean DOX framework instead of one verbose agent file | Accepted | 2026-07-26 |
| [0002](0002-secretspec-primary-credential-source.md) | SecretSpec as the primary credential source | Accepted | 2026-07-26 |
| [0003](0003-calendar-versioning.md) | Calendar versioning for releases | Accepted | 2026-08-26 |
| [0004](0004-per-user-state-directory.md) | Per-user state under `~/.config`, no personal identity defaults | Accepted | 2026-09-18 |
| [0005](0005-per-profile-state-partitioning.md) | State partitioned per profile; a profile is required | Accepted | 2026-09-18 |
| [0006](0006-local-release-publishing.md) | Releases are built and published locally | Superseded by [0013](0013-github-primary-releases.md) | 2026-09-18 |
| [0007](0007-generic-package-registry-distribution.md) | Distribution through the generic package registry | Accepted | 2026-09-18 |
| [0008](0008-deterministic-release-pipeline.md) | Deterministic release pipeline | Accepted | 2026-10-04 |
| [0009](0009-secretspec-inert-in-released-binaries.md) | SecretSpec stays a build-variant question; no Bitwarden wrapper | Accepted | 2026-10-07 |
| [0010](0010-download-cache.md) | Download cache under `~/.cache` with presence-only hits | Accepted | 2026-10-07 |
| [0011](0011-tdoc-writes-not-client-side-gated.md) | TDoc writes are not gated client-side | Accepted | 2026-10-07 |
| [0012](0012-documentation-site.md) | Documentation site on MkDocs Material, README as front door | Accepted | 2026-10-07 |
| [0013](0013-github-primary-releases.md) | GitHub is the primary home; ETSI Forge is a push mirror | Accepted | 2026-12-10 |
| [0014](0014-github-pages-documentation.md) | Documentation site on GitHub Pages | Accepted | 2026-12-10 |
| [0015](0015-pypi-wheel-distribution.md) | PyPI wheel distribution via Trusted Publishing | Accepted | 2026-12-11 |

### Adding a record

1. Take the next zero-padded number and a kebab-case title:
   `docs/architecture/decisions/0014-some-decision.md`.
2. Use the template: title, `**Date**`, `**Status**`, then `## Context`,
   `## Decision`, `## Consequences` (positive, then negative/trade-offs).
3. Add the page to the `Decisions` section of `mkdocs.yml` **in the same change**
   (the strict build fails on pages missing from the navigation).
4. When a decision replaces an older one, mark the old record
   `Superseded by [NNNN](NNNN-....md)` and link back from the new one.
5. Keep it short — the goal is a reconstructable rationale, not an essay. The
   agent-facing ledger in `.agents/HISTORY.md` stays the terse index; these
   records carry the reasoning.
