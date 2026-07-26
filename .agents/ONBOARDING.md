# AGENTS.md — ONBOARDING

Read this when starting a new session. After first read, only revisit when
project structure or tooling changes significantly.

## Project

CLI + web GUI for managing operations on the ETSI portal (`portal.etsi.org`)
for ETSI delegates. Go single-static-binary, cross-platform, no runtime deps.
Full docs at `README.md` and `docs/`.

## Quick start

```bash
# build / vet / test — canonical path is mise tasks
mise run build      # = go build ./...
mise run vet        # = go vet ./...
mise run test       # = go test ./...

# build the binary
go build -o bin/etsi-portal-tool ./cmd/etsi-portal-tool/

# run the web GUI
go run ./cmd/etsi-portal-tool/ serve

# Python dev scripts (PEP 723 inline deps, no project venv)
uv run scripts/<name>.py
uv run python -m py_compile scripts/*.py   # syntax check without a browser
```

No Makefile. Cross-compile via `GOOS= GOARCH= go build`.

## Entry points (read these first)

| File                           | Why                                      |
| ------------------------------ | ---------------------------------------- |
| `AGENTS.md`                    | Root rail — rules + `.agents/` index     |
| `.agents/POLICIES.md`          | Boundaries, priorities, verification     |
| `.agents/FILES.md`             | Source-of-truth locations                |
| `internal/cli/serve.go`        | Wires vault + portal client + web server |
| `cmd/etsi-portal-tool/main.go` | Process entry                            |

## Where to dig deeper

- `docs/AUTHENTICATION.md` — EOL login flow
- `docs/reverse-engineering-api.md` — Meetings.svc / tb.aspx findings
- `.agents/HISTORY.md` — past decisions and rationale
- Subtree `internal/*/AGENTS.md` — local contracts per package

## Available tools

- **bd (beads)** — local issue tracker (Dolt-backed). `bd ready`, `bd show <id>`,
  `bd update <id> --claim`, `bd close <id>`. See root `AGENTS.md` beads section.
- **mise** — task runner for build/vet/test (`.config/mise/conf.d/go.toml`).
- **uv** — runs the PEP 723 Python scripts under `scripts/`.
