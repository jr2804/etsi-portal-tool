# 0012 — Documentation site on MkDocs Material, README as front door

**Date**: 2026-10-07 (amended 2026-12-10)
**Status**: Accepted

> The publishing target was left open here and is now decided: the site is
> published on GitHub Pages
> ([0014](0014-github-pages-documentation.md)). The decision below otherwise
> stands.

## Context

The README had grown to 451 lines, including two separate quickstarts, a
142-line authentication section and a 110-line usage section, while `docs/` was
a near-stub with four files. Readers had no navigation, no search and no place
for rationale.

## Decision

Build a documentation site with MkDocs and the Material theme, driven by a **uv
dependency group** at the repository root (`pyproject.toml` + committed
`uv.lock`) rather than a globally installed tool, so the site builds
reproducibly and the same environment can run the figure generators. Organise
content by Diátaxis (getting-started, guides, reference, architecture incl.
ADRs, development); require every page to appear in `mkdocs.yml` nav; treat
`mkdocs build --strict` as the gate; generate the CLI and MCP reference from the
binary so it cannot drift. The README becomes a short front door.

## Consequences

### Positive

- Navigable, searchable documentation, with an explicit home for ADRs.
- Reference pages are derived from `--help` and `tools/list`, so drift is a
  build-time failure rather than a documentation bug.

### Negative / Trade-offs

- A Python/uv toolchain now lives in a Go repository (dev-only, locked).
- Documentation must be regenerated when the CLI surface changes; the tasks
  (`mise run docs`, `docs-gen-reference`) make it mechanical.
- Publishing the site was left open here; it is now GitHub Pages
  ([0014](0014-github-pages-documentation.md)).
