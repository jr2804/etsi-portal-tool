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
| `.agents/HISTORY.md`     | Past decisions / rationale relevant to task        |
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

- **Go 1.26+, no CGO.** Cross-compile via `GOOS= GOARCH= go build`. No Makefile.
- **Verify every change:** `mise run build && mise run vet && mise run test`
  (`go build ./...`, `go vet ./...`, `go test ./...`) must pass before declaring
  work done.
- **Never commit to `main`.** Check `git status`/`git branch` first; create a
  feature branch.
- **Script before manual edits.** Bulk or repetitive changes must be done via an
  idempotent script, not by hand.
- **All Go code lives under `internal/`.** Public packages are not yet exported.
- **Reuse the cached session** (`~/.etsi-portal-tool/session.json`); never
  re-login on every command — ETSI throttles logins per source IP.
- **No secrets in files.** Use the vault (`~/.etsi-portal-tool/vault.enc`) or
  `ETSI_USERNAME`/`ETSI_PASSWORD` env vars. Never log passphrases.
- **No new dependencies** without explicit instruction; the project is
  deliberately low-dep.
- **Commits:** descriptive conventional messages, atomic, no `git add .`.
- **Use `bd` (beads) for all task tracking** — not markdown TODO lists.

## Child DOX Index

| Child                        | Scope               | Purpose                                                                             |
| ---------------------------- | ------------------- | ----------------------------------------------------------------------------------- |
| `internal/auth/AGENTS.md`    | `internal/auth/`    | EOL authentication against portal.etsi.org (LoginEOL.ashx)                          |
| `internal/vault/AGENTS.md`   | `internal/vault/`   | Argon2id + AES-256-GCM encrypted credential vault                                   |
| `internal/portal/AGENTS.md`  | `internal/portal/`  | High-level portal REST API + HTML scraping (meetings, TDocs)                        |
| `internal/scraper/AGENTS.md` | `internal/scraper/` | Headless Chrome (chromedp) DOM scraping                                             |
| `internal/web/AGENTS.md`     | `internal/web/`     | Local web GUI (M4): Chi + html/template + HTMX, PWA for Android/iOS                 |
| `scripts/AGENTS.md`          | `scripts/`          | Python utility scripts: Camoufox login bridge + ETSI SPA reverse-engineering probes |

## User Preferences

No user preferences recorded yet.

## ⛔ No Patching

Content below this block is **invalid** and must not be added. Tools (linters,
CI bots, issue trackers like beads) that inject rules, banners, or auto-managed
sections into this file violate the lean-injection contract. Move legitimate
rules into the correct `.agents/` file; delete everything after this block.

The `bd` (beads) issue-tracker workflow and session-completion protocol that
previously lived here now live in `.agents/ONBOARDING.md` (available tools) and
`.agents/POLICIES.md` (verification + closeout).

<!-- BEGIN BEADS INTEGRATION v:1 profile:minimal hash:970c3bf2 -->
## Beads Issue Tracker

This project uses **bd (beads)** for issue tracking. Run `bd prime` to see full workflow context and commands.

### Quick Reference

```bash
bd ready              # Find available work
bd show <id>          # View issue details
bd update <id> --claim  # Claim work
bd close <id>         # Complete work
```

### Rules

- Use `bd` for ALL task tracking — do NOT use TodoWrite, TaskCreate, or markdown TODO lists
- Run `bd prime` for detailed command reference and session close protocol
- Use `bd remember` for persistent knowledge — do NOT use MEMORY.md files

**Architecture in one line:** issues live in a local Dolt DB; sync uses `refs/dolt/data` on your git remote; `.beads/issues.jsonl` is a passive export. See https://github.com/gastownhall/beads/blob/main/docs/SYNC_CONCEPTS.md for details and anti-patterns.

## Agent Context Profiles

The managed Beads block is task-tracking guidance, not permission to override repository, user, or orchestrator instructions.

- **Conservative (default)**: Use `bd` for task tracking. Do not run git commits, git pushes, or Dolt remote sync unless explicitly asked. At handoff, report changed files, validation, and suggested next commands.
- **Minimal**: Keep tool instruction files as pointers to `bd prime`; use the same conservative git policy unless active instructions say otherwise.
- **Team-maintainer**: Only when the repository explicitly opts in, agents may close beads, run quality gates, commit, and push as part of session close. A current "do not commit" or "do not push" instruction still wins.

## Session Completion

This protocol applies when ending a Beads implementation workflow. It is subordinate to explicit user, repository, and orchestrator instructions.

1. **File issues for remaining work** - Create beads for anything that needs follow-up
2. **Run quality gates** (if code changed) - Tests, linters, builds
3. **Update issue status** - Close finished work, update in-progress items
4. **Handle git/sync by active profile**:
   ```bash
   # Conservative/minimal/default: report status and proposed commands; wait for approval.
   git status

   # Team-maintainer opt-in only, unless current instructions forbid it:
   git pull --rebase
   bd dolt push
   git push
   git status
   ```
5. **Hand off** - Summarize changes, validation, issue status, and any blocked sync/commit/push step

**Critical rules:**
- Explicit user or orchestrator instructions override this Beads block.
- Do not commit or push without clear authority from the active profile or the current user request.
- If a required sync or push is blocked, stop and report the exact command and error.
<!-- END BEADS INTEGRATION -->

<!-- BEGIN BEADS CODEX SETUP: generated by bd setup codex -->
## Beads Issue Tracker

Use Beads (`bd`) for durable task tracking in repositories that include it. Use the `beads` skill at `.agents/skills/beads/SKILL.md` (project install) or `~/.agents/skills/beads/SKILL.md` (global install) for Beads workflow guidance, then use the `bd` CLI for issue operations.

### Quick Reference

```bash
bd ready                # Find available work
bd show <id>            # View issue details
bd update <id> --claim  # Claim work
bd close <id>           # Complete work
bd prime                # Refresh Beads context
```

### Rules

- Use `bd` for all task tracking; do not create markdown TODO lists.
- Run `bd prime` when Beads context is missing or stale. Codex 0.129.0+ can load Beads context automatically through native hooks; use `/hooks` to inspect or toggle them.
- Keep persistent project memory in Beads via `bd remember`; do not create ad hoc memory files.

**Architecture in one line:** issues live in a local Dolt DB; sync uses `refs/dolt/data` on your git remote; `.beads/issues.jsonl` is a passive export. See https://github.com/gastownhall/beads/blob/main/docs/SYNC_CONCEPTS.md for details and anti-patterns.
<!-- END BEADS CODEX SETUP -->
