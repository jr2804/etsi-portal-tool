---
title: Contributing
---

## Contributing

The work contract for this repository lives in the `AGENTS.md` files: the root
one is the rail, each source subtree carries its own. Read the chain from the
root down to the files you touch before editing, and update the owning
`AGENTS.md` in the same change when a purpose, contract, path or workflow moves.

### Prerequisites

| Tool | For | Notes |
| ---- | --- | ----- |
| [mise](https://mise.jdx.dev/) | all tasks, pinned toolchain | `mise install` picks up Go, uv, rumdl, mkdocs deps |
| Go 1.26+ | building the tool | `mise` pins it; no CGO anywhere |
| uv | the documentation site | dependency group `docs` in `pyproject.toml` |

### The gate

```bash
mise run build     # go build ./...
mise run vet       # go vet ./...
mise run test      # go test ./...
mise run docs      # mkdocs build --strict (documentation changes)
mise run format-md # rumdl: Markdown formatting
```

All five must pass before a change is considered done. A change to the
documentation site must additionally keep `mkdocs build --strict` green —
broken links, missing anchors and pages missing from the navigation fail the
build.

### Conventions

- **Reuse the cached session.** Never log in per command; ETSI throttles logins
  per source IP. Auto-login resolves cached session → SecretSpec → vault.
- **No secrets in files.** Credentials come from SecretSpec or the vault;
  `mise.local.toml` (gitignored) holds local tokens. Never log a passphrase.
- **No hardcoded personal identity.** TDoc source and contact come from the
  flag, `ETSI_SOURCE`/`ETSI_CONTACT` or `config.json` — never a literal.
- **No new dependencies without an instruction.** Standard library first.
- **Paths are resolved in `internal/config`.** No other package computes a
  state or cache path.
- **Commits** are conventional, atomic and descriptive; never `git add .` while
  unrelated work sits in the tree. Work lands linearly on `main`: develop in a
  worktree off `origin/main`, rebase, then `git push origin HEAD:main`. No
  long-lived feature branches, no merge requests.
- **Bulk edits are scripted.** Repetitive changes are done by an idempotent
  script, not by hand.

### Repo tooling beyond the gates

Finding out what a portal page really sends happens outside the product, in
`scripts/` — the binary ships no reverse-engineering commands by design:

| Task | Command |
| ---- | ------- |
| CDP debug browser | `mise run browser` / `browser-stop` / `browser-status` |
| Record a page's traffic | `uv run scripts/trace_flow.py --url <page>` (GET-only unless `--allow-writes`) |
| Record the upload chain | `uv run scripts/trace_upload.py` |
| Compare two contributions' form fields | `uv run scripts/diff_form_fields.py <id-a> <id-b>` |

`scripts/AGENTS.md` owns the detail: how a capture is laid out, what the recorder
refuses to do, and why every script stays standalone.

### Issue tracking

Local-first with [beads](https://github.com/gastownhall/beads): an embedded
Dolt database in `.beads/` (git-ignored) whose history lives on the GitHub
`origin` as the git ref `refs/dolt/data`. `.beads/issues.jsonl` is a tracked,
auto-generated export for reading and review — never edit it by hand.

```bash
bd bootstrap && bd hooks install   # fresh clone: pull the Dolt data, wire the hooks
bd ready          # what can be worked on
bd show <id>      # details, dependencies, notes
bd close <id> --reason "..."
bd sync           # pull, repair, push — after issue edits, before committing
```

The forge mirror carries no Dolt data; never point `sync.remote` at it.

### Project layout

`internal/portal` is the single core that talks to the portal; the CLI, the MCP
server and the web GUI are surfaces over it and must stay aligned with each
other (`.agents/POLICIES.md`). The package-by-package map is in
[Architecture overview](../architecture/overview.md).
