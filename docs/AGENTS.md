# DOX — docs/

## Purpose

The documentation **site** (MkDocs Material) plus the protocol
reverse-engineering prose. The README is a short front door; everything that
explains *how the portal works*, *how to use the tool*, or *why a decision was
taken* lives here.

## Site contract

| Piece | Owner |
| ----- | ----- |
| Site configuration + navigation (`mkdocs.yml`) | this subtree |
| Toolchain (`pyproject.toml`, `uv.lock`, dependency group `docs`) | repo root, owned by this subtree |
| Markdown sources (`docs/**/*.md`) | this subtree |
| Figure generators (`scripts/gen_*.py`, committed SVGs) | this subtree |
| Generated reference (`docs/reference/cli.md`, `docs/reference/mcp-tools.md`) | generated from the binary — never hand-edited |

Structure follows Diátaxis, and the `project-docs` skill
(`.agents/skills/project-docs/`) is the authority on layout, visual style,
prose rules and ADR format:

| Directory | Quadrant | Answers |
| --------- | -------- | ------- |
| `getting-started/` | Tutorials | "I have never used this, walk me through it" |
| `guides/` | How-to | "I need to accomplish X" |
| `reference/` | Reference | "What exactly does flag Y accept?" |
| `architecture/` | Explanation | "Why is it built this way?" (incl. `decisions/` ADRs) |
| `development/` | Project | contributing, releases, this site, credits |

## Local Contracts

- **Every page is in `nav`.** Adding a page means adding its `mkdocs.yml` entry
  in the same change; orphans are not allowed.
- **Strict build is the gate.** `mise run docs` (`mkdocs build --strict`) must
  pass: broken links, missing anchors, unresolved snippets and missing nav
  entries fail it. `mise run format-md` (rumdl) keeps Markdown formatted.
- **Heading convention (rumdl MD025).** Content pages carry a frontmatter
  `title:` **and** a body heading of the same name at level 2 — the linter
  treats the frontmatter title as the document title and demotes a body `#`.
  ADRs are the exception: they have no frontmatter and keep their single `#
  NNNN — Title` heading.
- **Traceable claims.** Every statement about the portal (endpoint, payload
  shape, header, cookie) is backed by live observation, the portal's own
  JS/HTML, or the Go code that implements it. Mark anything unverified as such.
- **No drift between docs and binary.** Reference pages are generated from
  `--help` output and MCP `tools/list`; regenerate rather than retype.
- **Explain, don't instruct** in `architecture/`. Usage instructions belong in
  `guides/` or `getting-started/`; do not duplicate them.
- **The site is published** at <https://jr2804.github.io/etsi-portal-tool/> by
  `.github/workflows/pages.yml` on every push to `main` that touches `docs/`,
  `mkdocs.yml`, `pyproject.toml` or `uv.lock` (details:
  `development/docs-site.md`). No release is needed for a docs change.
- **README stays short.** It is a front door (what it is, install, three
  commands, links into this site). Depth belongs here, never in the README.
