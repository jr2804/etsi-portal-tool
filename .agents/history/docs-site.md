# Documentation site (MkDocs Material)

The documentation site toolchain and what the README is for.

Archived detail for `.agents/HISTORY.md`, which carries a one-line summary. Decision and rationale text is
preserved verbatim from the original entry; only line wrapping was reflowed.

## 2026-10-07 — Documentation site on MkDocs Material

**Decision.** **Documentation site on MkDocs Material; README reduced to a front door (451 → 100 lines).** Toolchain is a uv
dependency group at the repo root (`pyproject.toml` + committed `uv.lock`: mkdocs 1.6.1, Material 9.7.7,
minify, git-revision-date, glightbox) rather than a `mise pypi:` tool, because the docs skill prescribes
reproducible figure generators and scripting that need one locked environment. Diátaxis quadrants, every page
in `mkdocs.yml` nav, `mise run docs` (strict) as the gate, CLI/MCP reference generated from the binary, ADRs
under `docs/architecture/decisions/`. Zensical (0.0.68, Material's successor) noted, not used.

**Rationale.** Owner instruction: proper docs site, short README, bulk of the documentation in `docs/`; reference must not be
able to drift from the binary.

**Git ref.** e8da307, 1487995
