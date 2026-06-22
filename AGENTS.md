# DOX framework

- DOX is a highly performant AGENTS.md hierarchy installed here
- Agent must follow DOX instructions across any edits

## Core Contract

- AGENTS.md files are binding work contracts for their subtrees
- Work products, source materials, instructions, records, assets, and durable docs must stay understandable from the nearest applicable AGENTS.md plus every parent AGENTS.md above it

## Read Before Editing

1. Read the root AGENTS.md
2. Identify every file or folder you expect to touch
3. Walk from the repository root to each target path
4. Read every AGENTS.md found along each route
5. If a parent AGENTS.md lists a child AGENTS.md whose scope contains the path, read that child and continue from there
6. Use the nearest AGENTS.md as the local contract and parent docs for repo-wide rules
7. If docs conflict, the closer doc controls local work details, but no child doc may weaken DOX

Do not rely on memory. Re-read the applicable DOX chain in the current session before editing.

## Update After Editing

Every meaningful change requires a DOX pass before the task is done.

Update the closest owning AGENTS.md when a change affects:

- purpose, scope, ownership, or responsibilities
- durable structure, contracts, workflows, or operating rules
- required inputs, outputs, permissions, constraints, side effects, or artifacts
- user preferences about behavior, communication, process, organization, or quality
- AGENTS.md creation, deletion, move, rename, or index contents

Update parent docs when parent-level structure, ownership, workflow, or child index changes. Update child docs when parent changes alter local rules. Remove stale or contradictory text immediately. Small edits that do not change behavior or contracts may leave docs unchanged, but the DOX pass still must happen.

## Hierarchy

- Root AGENTS.md is the DOX rail: project-wide instructions, global preferences, durable workflow rules, and the top-level Child DOX Index
- Child AGENTS.md files own domain-specific instructions and their own Child DOX Index
- Each parent explains what its direct children cover and what stays owned by the parent
- The closer a doc is to the work, the more specific and practical it must be

## Purpose

CLI + Web GUI for managing operations on the ETSI portal (`portal.etsi.org`) — designed for ETSI delegates across any technical committee. Go single-static-binary, cross-platform (win/linux/darwin × amd64/arm64), no runtime dependencies.

## Ownership

| Path | Owner | Notes |
|------|-------|-------|
| `internal/auth/` | auth package | EOL authentication |
| `internal/cli/` | cli package | Cobra command tree |
| `internal/session/` | session package | Cookie persistence |
| `internal/tlsclient/` | tlsclient package | SURF TLS impersonation |
| `internal/vault/` | vault package | Encrypted credential store |
| `internal/portal/` | portal package | High-level portal API (meetings, TDocs) |
| `internal/scraper/` | scraper package | Headless Chrome (chromedp) DOM scraping |
| `docs/` | project docs | Authentication guide etc. |
| `scripts/` | utility scripts | Camoufox browser-automation login |
| `go.mod` / `go.sum` | module root | Go module definition |
| `README.md` | project root | Project overview |

## Local Contracts

- **Go 1.26+**, no CGO. Cross-compile via `GOOS= GOARCH= go build`.
- **No Makefile.** Build: `go build -o bin/etsi-portal-tool ./cmd/etsi-portal-tool/`
- **Cobra** for CLI, **Chi** for web router, **SURF** for TLS fingerprint impersonation.
- **Credentials:** Argon2id + AES-256-GCM encrypted vault at `~/.etsi-portal-tool/vault.enc`, or `ETSI_USERNAME`/`ETSI_PASSWORD` env vars, or browser Cookie header import.
- **Session:** cached at `~/.etsi-portal-tool/session.json` — reuse to avoid ETSI IP rate limits.
- **Commits:** descriptive conventional messages, atomic, no blanket `git add .`.
- All Go code lives under `internal/`. Public packages are not yet exported.

## Work Guidance

- **Check branch** (`git status`, `git branch`) before making changes. Never commit to `main`; ask to create a feature branch.
- **Script before manual edits.** Any bulk or repetitive change must be done via a script, not by editing files by hand.
- **Idempotency.** Scripts must check current state before applying mutations.
- **Verification.** Every mutation must be followed by an automated check (`go build ./...`, `go vet ./...`, `go test ./...`) proving the change succeeded.

## Verification

- `go build ./...` must compile without errors.
- `go vet ./...` must pass.
- `go test ./...` must pass (when tests exist).
- All checks above run before declaring any task done.

## Child DOX Index

| Child | Scope | Purpose |
|-------|-------|---------|
| `internal/auth/AGENTS.md` | `internal/auth/` | EOL authentication against portal.etsi.org (LoginEOL.ashx) |
| `internal/vault/AGENTS.md` | `internal/vault/` | Argon2id + AES-256-GCM encrypted credential vault |
| `internal/portal/AGENTS.md` | `internal/portal/` | High-level portal REST API + HTML scraping (meetings, TDocs) |
| `internal/scraper/AGENTS.md` | `internal/scraper/` | Headless Chrome (chromedp) DOM scraping |

## User Preferences

No user preferences recorded yet.
