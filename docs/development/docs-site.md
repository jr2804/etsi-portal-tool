---
title: Documentation site
---

## Documentation site

The site is MkDocs with the Material theme. It replaces the long README: the
README is a short front door, everything else lives here.

### Toolchain

The build environment is a **uv dependency group** at the repository root, not a
globally installed MkDocs. The lockfile is committed, so the site builds
reproducibly:

```toml title="pyproject.toml"
[dependency-groups]
docs = [
    "mkdocs>=1.6.1",
    "mkdocs-git-revision-date-localized-plugin>=1.6.0",
    "mkdocs-glightbox>=0.5.2",
    "mkdocs-material>=9.7.7",
    "mkdocs-minify-plugin>=0.8.0",
]
```

| Piece | Version (2026-10-07) | Why |
| ----- | -------------------- | --- |
| MkDocs | 1.6.1 | static site generator |
| Material for MkDocs | 9.7.7 | theme: search, tabs, admonitions, dark mode, code annotations |
| pymdown-extensions | 12.1 (transitive) | Mermaid through `superfences`, snippets, tabbed blocks, Material icon syntax (`:octicons-*:`, `:material-*:`) through `emoji` |
| minify plugin | 0.8.0 | smaller HTML |
| git-revision-date plugin | 1.6.0 | "last updated" per page from git history |
| glightbox | 0.5.2 | zoomable figures |

Zensical is the announced successor to Material, but it is still `0.0.x`; the
site stays on MkDocs until that changes.

### Build and serve

```bash
mise run docs         # mkdocs build --strict — broken links/anchors fail
mise run docs-serve   # live reload on http://127.0.0.1:8000
mise run format-md    # rumdl: Markdown formatting for docs/ and the rest
```

`--strict` is the point: a page that is not reachable, a link that points
nowhere, or a snippet that does not resolve fails the build instead of shipping.

### Publishing

The site is published on **GitHub Pages**:
<https://jr2804.github.io/etsi-portal-tool/>

`.github/workflows/pages.yml` builds and deploys it. A push to `main` that
touches `docs/`, `mkdocs.yml`, `pyproject.toml` or `uv.lock` runs the same
strict build as the local gate and deploys the result:

```bash
uv run --group docs mkdocs build --strict   # what the workflow runs
```

The repository's Pages site is configured with the **GitHub Actions** source.
A workflow cannot create that setting, so a fresh clone needs one click in
*Settings → Pages → Source: GitHub Actions*.

## Generated pages

`docs/reference/cli.md` and `docs/reference/mcp-tools.md` come out of the binary
(`mise run docs-gen-reference` rebuilds the CLI and drives `tools/list` over
stdio). The **generator emits pre-lint Markdown by contract**: the repo linter's
MD005 de-indents the two-space cobra sub-listings that the binary prints, which
is what the committed pages contain. The task formats those two pages itself once
it has written them — and nothing else — so one command is the whole invariant:

```bash
mise run docs-gen-reference   # → git diff docs/reference/ is empty
```

`mise run release` runs that before the release commit, so the reference always
describes the released binary and the header carries that version.

### Conventions

Follow the in-repo `project-docs` skill (`.agents/skills/project-docs/`):

- **Diátaxis quadrants** — `getting-started/` (tutorials), `guides/`
  (how-to), `reference/` (facts), `architecture/` (explanation, incl. ADRs).
- **Every page in `nav`** — `mkdocs.yml` lists the full site; add the page and
  its nav entry in the same change.
- **Visual-first** — Mermaid diagrams, generated figures (`scripts/gen_*.py`,
  committed as SVG) and tables beat prose. Material's card grid is used on the
  landing page.
- **Single source of truth** — the reference quadrant is generated from the
  binary (`scripts/gen_cli_reference.py`, `scripts/gen_mcp_reference.py`), so
  documented flags and tool schemas cannot drift from the code.
- **Snippets** — `--8<--` includes use `base_path: [".", "docs"]`; paths are
  checked at build time.
- **Headings** — a content page has a frontmatter `title:` plus a body heading
  of the same name at level 2; rumdl (MD025) treats the frontmatter title as the
  document title and demotes a body `#`. ADRs are the exception (no frontmatter,
  single `# NNNN — Title`).

### Layout

```text
mkdocs.yml                 site config and navigation
pyproject.toml, uv.lock    docs toolchain (dependency group "docs")
docs/                      Markdown sources
docs/stylesheets/          CSS overrides (when needed)
docs/assets/               logos, committed figures
site/                      build output (gitignored)
```
