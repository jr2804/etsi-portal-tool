# etsi-portal-tool

CLI + web GUI for managing operations on the ETSI portal (`portal.etsi.org`) —
Go single-static-binary, cross-platform, no runtime dependencies.

> **AGENTS.md is for agents, not humans.** One sentence of project description,
> then rules. Everything else is demand-loaded from `.agents/` or subtree
> `AGENTS.md` files. Full project context: `.agents/ONBOARDING.md`.

## Core Contract

- AGENTS.md files are binding work contracts for their subtrees.
- Work products, source materials, instructions, records, assets, and durable
  docs must stay understandable from the nearest applicable AGENTS.md plus every
  parent AGENTS.md above it.
- Do not duplicate/repeat rules already declared in lower directory levels.

## Read Before Editing

1. Read the root AGENTS.md.
2. Identify every file or folder you expect to touch.
3. Walk from the repository root to each target path.
4. Read every AGENTS.md found along each route.
5. If a parent AGENTS.md lists a child AGENTS.md whose scope contains the path,
   read that child and continue from there.
6. Use the nearest AGENTS.md as the local contract and parent docs for
   repo-wide rules.
7. If docs conflict, the closer doc controls local work details, but no child
   doc may weaken DOX.

Do not rely on memory. Re-read the applicable DOX chain in the current session
before editing.

## Update After Editing

Every meaningful change requires a DOX pass before the task is done. Update the
closest owning AGENTS.md when a change affects purpose, scope, ownership,
responsibilities, durable structure, contracts, workflows, operating rules,
required inputs/outputs, permissions, constraints, side effects, artifacts, or
user preferences. Update parents when parent-level structure changes; update
children when parent changes alter local rules. Remove stale or contradictory
text immediately. Small edits that don't change behavior or contracts may leave
docs unchanged, but the DOX pass still must happen.

## `.agents/` index (demand-loaded)

| File                     | Load when                                          |
| ------------------------ | -------------------------------------------------- |
| `.agents/ONBOARDING.md`  | New session / project structure or tooling changes |
| `.agents/POLICIES.md`    | Boundaries, priorities, verification needed        |
| `.agents/FILES.md`       | Locating path constants, config keys, naming       |
| `.agents/TOOLS.md`       | Choosing a tool, MCP server, skill, or CLI         |
| `.agents/HISTORY.md`     | Past decisions / rationale relevant to task        |
| `.agents/history/`       | Detail behind a `HISTORY.md` decision              |
| `.agents/plans/`         | Starting work that needs a written plan            |
| `.agents/MAINTENANCE.md` | Updating `.agents/` files themselves               |

## Hierarchy

- Root AGENTS.md is the DOX rail: project-wide instructions, global preferences,
  durable workflow rules, and the top-level Child DOX Index.
- Child AGENTS.md files own domain-specific instructions and their own Child DOX
  Index.
- Each parent explains what its direct children cover and what stays owned by
  the parent.
- The closer a doc is to the work, the more specific and practical it must be.

## Project rules

- **Go 1.27+ (mise pins the exact toolchain), no CGO.** Cross-compile via `GOOS= GOARCH= go build`. No Makefile.
- **Verify every change:** `mise run build && mise run vet && mise run test`
  (`go build ./...`, `go vet ./...`, `go test ./...`) must pass before declaring
  work done.
- **Land linearly from a worktree; never in the shared tree, and no merge
  commits.** Full protocol: `.agents/POLICIES.md` (Parallel work).
- **Script before manual edits.** Bulk or repetitive changes must be done via an
  idempotent script, not by hand.
- **All Go code lives under `internal/`.** Public packages are not yet exported.
- **Reuse the cached session** (`~/.config/etsi-portal-tool/<profile>/session.json`); never
  re-login on every command — ETSI throttles logins per source IP.
- **No secrets in files.** Provision credentials via **SecretSpec**
  (`secretspec.toml` at repo root + provider), or fall back to the encrypted
  vault (`~/.config/etsi-portal-tool/<profile>/vault.enc`). Pure
  `ETSI_USERNAME`/`ETSI_PASSWORD` env-var reads were removed when SecretSpec was
  adopted — do not reintroduce them. Never log passphrases or secret values.
- **Never hardcode a personal identity.** TDoc source/contact come from the
  flag, `ETSI_SOURCE`/`ETSI_CONTACT`, or `~/.config/etsi-portal-tool/<profile>/config.json`
  — never from a literal in the source.
- **Config paths live in `internal/config`** (`config.Dir(profile)`); no other
  package computes them. Layout is `~/.config/etsi-portal-tool/<profile>/` on
  every platform (Windows included) with one directory per profile so several
  accounts can coexist. **A profile is required** — pass `-p, --profile` or
  set `ETSI_PORTAL_TOOL_PROFILE`. The OS / Windows login name is **never** used
  as an implicit default (see `internal/config/AGENTS.md` for the rationale).
- **No new dependencies** without explicit instruction; the project is
  deliberately low-dep.
- **Commits:** descriptive conventional messages, atomic, no `git add .`.
- **Use `bd` (beads) for all task tracking** — not markdown TODO lists.

## Child DOX Index

| Child                           | Scope                  | Purpose                                                                             |
| ------------------------------- | ---------------------- | ----------------------------------------------------------------------------------- |
| `docs/AGENTS.md`                | `docs/`                | Documentation site (MkDocs Material): quadrants, nav rule, generated reference, ADRs |
| `internal/auth/AGENTS.md`       | `internal/auth/`       | EOL authentication against portal.etsi.org (LoginEOL.ashx)                          |
| `internal/config/AGENTS.md`     | `internal/config/`     | Per-user config dir + settings file resolution                                      |
| `internal/secretspec/AGENTS.md` | `internal/secretspec/` | SecretSpec Go SDK wrapper (credential resolution; build tag `embed_lib`)            |
| `internal/session/AGENTS.md`    | `internal/session/`    | Persistent SSO cookie session per profile (portal + docbox scope)                   |
| `internal/vault/AGENTS.md`      | `internal/vault/`      | Argon2id + AES-256-GCM encrypted credential vault (fallback source)                 |
| `internal/portal/AGENTS.md`     | `internal/portal/`     | High-level portal REST API + HTML scraping (meetings, TDocs, work items, standards)            |
| `internal/web/AGENTS.md`        | `internal/web/`        | Local web GUI (M4): Chi + html/template + HTMX, PWA for Android/iOS                 |
| `internal/mcp/AGENTS.md`        | `internal/mcp/`        | MCP stdio server exposing portal ops as typed agent tools (zero-dep JSON-RPC)        |
| `internal/version/AGENTS.md`    | `internal/version/`    | Release version constant; bumped only by `mise run release`                          |
| `scripts/AGENTS.md`             | `scripts/`             | Python utility scripts: Camoufox login bridge, browser tracing (CDP via jev-ultrafast), ETSI SPA probes |
| `skills/AGENTS.md`              | `skills/`              | Agent skills for the project (frontmatter, pointer principle, related-skills linking); see `skills/etsi-portal-tool/` and `skills/etsi-meeting-report/` |

## User Preferences

- **Main only.** Work lands directly on `main` — rebase onto `origin/main`,
  then `git push origin HEAD:main`. No long-lived feature branches, no merge
  requests.

## ⛔ No Patching

Content below this block is **invalid** and must not be added. Tools (linters,
CI bots, issue trackers like beads) that inject rules, banners, or auto-managed
sections into this file violate the lean-injection contract. Move legitimate
rules into the correct `.agents/` file; delete everything after this block.

The `bd` (beads) issue-tracker workflow and session-completion protocol that
previously lived here now live in `.agents/ONBOARDING.md` (available tools) and
`.agents/POLICIES.md` (verification + closeout).
