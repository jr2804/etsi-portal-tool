# AGENTS.md — ONBOARDING

Read this when starting a new session. After first read, only revisit when
project structure or tooling changes significantly.

## Project

CLI + web GUI for managing operations on the ETSI portal (`portal.etsi.org`)
for ETSI delegates. Go single-static-binary, cross-platform, no runtime deps.
Full docs site at `docs/` (MkDocs Material, built with `mise run docs`,
published on GitHub Pages); the README is the short front door.

## Quick start

```bash
# build / vet / test — canonical path is mise tasks
mise run build      # go build ./... + builds executables into bin/
mise run vet        # = go vet ./...
mise run test       # = go test ./...

# build the binary: default (vault fallback) or embed_lib — see "Secrets / credentials"
go build -o bin/etsi-portal-tool ./cmd/etsi-portal-tool/
#go build -tags embed_lib -o bin/etsi-portal-tool ./cmd/etsi-portal-tool/

# run the web GUI
go run ./cmd/etsi-portal-tool/ serve

# Python dev scripts (PEP 723 inline deps, no project venv)
uv run scripts/<name>.py
uv run python -m py_compile scripts/*.py   # syntax check without a browser
```

No Makefile. Cross-compile via `GOOS= GOARCH= go build`.

**Go gate trap.** `compile: version "go1.27.2" does not match go tool version "go1.27.1"` means an earlier
toolchain switch left a `toolchain@v0.0.1-go1.27.1*` dir ahead of mise's pinned Go on PATH. Session fix:

```powershell
$env:PATH = (($env:PATH -split ';') | Where-Object { $_ -notmatch 'toolchain@v0\.0\.1-go' }) -join ';'
mise exec -- go version   # must print the Go version go.mod requires
```

### Releases

GitHub is the primary home; the forge (`forge.etsi.org`) is kept as a push
mirror and **has no usable CI runner**: every pipeline job ends as
`stuck_or_timeout_failure` (never picked up) or `canceled`.

```bash
mise run release-check   # dry run: next CalVer + changelog preview + cross-compile into dist/
mise run release         # main only: sync origin, bump, changelog, test, tag, push the tag
```

`mise run release` stops at the tag push, triggering `.github/workflows/release.yml`:
`guard` checks `[skip release]` and `version.go`, `test` runs the Go suite,
`build` runs `scripts/release_build.sh` **once** for the five platform archives,
and `release` attaches them to a GitHub Release with `scripts/release_notes.py`.
Two parallel downstream jobs consume the same archives: `forge-mirror` pushes
the branch/tag and uploads to the Forge generic registry via `publish_forge.py`
(needs `FORGE_MIRROR_TOKEN`, `api` scope), and `pypi` repacks the five binaries
into PEP 427 wheels via `scripts/build_wheels.py`, validates them, and publishes
to PyPI via OIDC Trusted Publishing (`id-token: write`, empty environment).
Two verified Forge constraints:

- The release **asset links must use the API route**
  (`/api/v4/projects/reimes%2Fetsi-portal-tool/packages/generic/...`): the web
  route `/-/packages/generic/...` 302s to `/users/sign_in` even though the
  project is public, so it cannot serve anonymous downloads.
- The project **uploads endpoint cannot be used** (`POST /projects/:id/uploads`):
  it rejects the ~40 MB binaries with `HTTP 413 entity is too large`.

## Secrets / credentials

Credentials are provisioned via **SecretSpec** (`secretspec.toml` at the repo
root + a provider of your choice: keyring, dotenv, 1Password, Vault, ...). The
encrypted Argon2id+AES-256-GCM vault
(`~/.config/etsi-portal-tool/<profile>/vault.enc`) remains as a fallback for offline /
no-SecretSpec use. Pure `ETSI_USERNAME` / `ETSI_PASSWORD` env-var reads were
removed; if you previously relied on them, provision the same values through a
SecretSpec provider instead.

The SecretSpec Go SDK loads the native `libsecretspec_ffi` cdylib at runtime
via purego (dlopen, **not** CGO). To produce a self-contained binary:

1. Build/install `libsecretspec_ffi` for each target `GOOS/GOARCH`.
2. Stage the cdylib under `lib/` (gitignored) — e.g.
   `lib/libsecretspec_ffi.so`, `lib/libsecretspec_ffi.dylib`,
   `lib/libsecretspec_ffi.dll`.
3. Build with `-tags embed_lib`. The embedded lib is extracted to a per-user,
   owner-only cache dir on first run.

Without `-tags embed_lib`, `secretspec.LoadETSI()` returns `ErrNotConfigured`
and callers transparently fall back to the vault. The tree always compiles.

## Entry points (read these first)

| File                           | Why                                      |
| ------------------------------ | ---------------------------------------- |
| `AGENTS.md`                    | Root rail — rules + `.agents/` index     |
| `.agents/POLICIES.md`          | Boundaries, priorities, verification     |
| `.agents/FILES.md`             | Source-of-truth locations                |
| `secretspec.toml`              | Secret declaration (keys, no values)     |
| `internal/secretspec/`         | SecretSpec Go SDK wrapper + build tags   |
| `internal/cli/serve.go`        | Wires vault + portal client + web server |
| `cmd/etsi-portal-tool/main.go` | Process entry                            |

## Where to dig deeper

- `docs/architecture/authentication-internals.md` — EOL login flow
- `docs/architecture/portal-protocol.md` — Meetings.svc / tb.aspx findings
- `docs/index.md` — landing page; `docs/AGENTS.md` — the site's own contract
- `.agents/HISTORY.md` — past decisions and rationale
- Subtree `internal/*/AGENTS.md` — local contracts per package

## Available tools

Inventory of CLIs, MCP servers, skills and project tasks: `.agents/TOOLS.md`.
Issue tracker: `bd` (beads, prefix `etsi-`), embedded Dolt in `.beads/`, history on the GitHub
`origin` ref `refs/dolt/data`. Fresh clone: `bd bootstrap && bd hooks install`; after
issue edits: `bd sync`, then commit the regenerated `.beads/issues.jsonl`.
