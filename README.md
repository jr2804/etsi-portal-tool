# etsi-portal-tool

A cross-platform CLI + Web GUI for managing operations on the ETSI portal
(`portal.etsi.org`) — designed for ETSI delegates across **any** technical
committee. Built in Go: one static binary, no runtime dependencies.

![Go](https://img.shields.io/badge/Go-1.26-blue)
[![forge.etsi.org](https://img.shields.io/badge/hosted-forge.etsi.org-blueviolet)](https://forge.etsi.org/rep/reimes/etsi-portal-tool)
![License](https://img.shields.io/badge/license-MIT-green)

## Features

| Area | Commands | Status |
|------|----------|--------|
| Auth | `login`, `diagnose`, `vault` | ✅ Done |
| Meetings | `list` (with date filters, limit, recursive), `get` | ✅ Done |
| Documents | `list` (with type/search/pagination), `get`, `download`, `url` | ✅ Done |
| Committees | `tc list`, `tc get` | ✅ Done |
| Write ops | registration, TDoc create/edit/upload | ✅ Done |
| Work items | `workitems list` (committee agenda items) | ✅ Done |
| Web GUI | Chi + html/template + HTMX, PWA | ✅ Done |
| Publishing | releases, docs, CI | ✅ M5 |

## Quick start

### Option 1: Download a pre-built binary

Grab the latest release for your platform from the
[releases page](https://forge.etsi.org/rep/reimes/etsi-portal-tool/releases):

```bash
# Linux x86-64
curl -LO https://forge.etsi.org/rep/reimes/etsi-portal-tool/-/releases/v0.1.0/etsi-portal-tool-linux-amd64
chmod +x etsi-portal-tool-linux-amd64
./etsi-portal-tool-linux-amd64 --help

# macOS ARM (Apple Silicon)
curl -LO https://forge.etsi.org/rep/reimes/etsi-portal-tool/-/releases/v0.1.0/etsi-portal-tool-darwin-arm64
chmod +x etsi-portal-tool-darwin-arm64

# Windows x86-64
curl -LO https://forge.etsi.org/rep/reimes/etsi-portal-tool/-/releases/v0.1.0/etsi-portal-tool-windows-amd64.exe
```

### Option 2: Build from source

Requires Go 1.26+.

```bash
git clone https://forge.etsi.org/rep/reimes/etsi-portal-tool.git
cd etsi-portal-tool
go build -o bin/etsi-portal-tool ./cmd/etsi-portal-tool/
```

## Authentication (EOL)

ETSI and 3GPP share the **EOL (ETSI Online)** login. The flow:

1. (optional) `GET https://portal.etsi.org/tb.aspx` — establishes session
2. `POST https://portal.etsi.org/ETSIPages/LoginEOL.ashx`
   - `Content-type: application/json; charset=UTF-8`
   - Body: `{"username": "...", "password": "..."}`
   - Response: empty body on success, `Failed` on bad credentials / lockout /
     IP rate-limit

### Credential Vault (recommended)

Credentials are stored in an **Argon2id + AES-256-GCM** encrypted vault at
`~/.etsi-portal-tool/vault.enc`:

```bash
# Initialize the vault (creates ~/.etsi-portal-tool/vault.enc)
etsi-portal-tool vault init

# Store ETSI/3GPP credentials
etsi-portal-tool vault set etsi <username>
# Prompts for password interactively, or pass as third arg

# Login using vault credentials
etsi-portal-tool login --vault

# For headless/agent use, set ETSI_VAULT_PASSPHRASE env var
export ETSI_VAULT_PASSPHRASE="your-master-passphrase"
etsi-portal-tool login --vault
```

### Env-var fallback

When no vault is configured, the tool reads `ETSI_USERNAME` and
`ETSI_PASSWORD` from the environment:

```bash
export ETSI_USERNAME=your-username
export ETSI_PASSWORD=your-password
etsi-portal-tool login --verify
```

### Cookie-import fallback

Some corporate networks see their ETSI login attempts rejected by IP-level
rate limits even with correct credentials (the JSON POST to LoginEOL.ashx is
unusual traffic; ETSI seems to throttle/lock per source IP). For those
sessions, capture a `Cookie:` header from a successful browser login and
import it:

```bash
etsi-portal-tool login --cookies "GItbid=275; ASPSESSIONIDxxx=...; .ASPXAUTH=..."
```

## Usage

### Quickly

```bash
# Authenticate
etsi-portal-tool login --vault

# List committees
etsi-portal-tool tc list

# List meetings for STQ (recursive includes sub-committees)
etsi-portal-tool meetings list --tc STQ -r
etsi-portal-tool meetings list --tc STQ -s 2026-06-01 -e 2026-12-31 -l 5

# Show meeting details
etsi-portal-tool meetings get 82821 --tc STQ

# List documents for a meeting
etsi-portal-tool documents list -m 82821 -t stq --type Draft
etsi-portal-tool documents list -m 82821 -t stq --head 5
etsi-portal-tool documents list -m 82821 -t stq --nbr 10

# Download a document
etsi-portal-tool documents download 339463
etsi-portal-tool documents download "STQ(26)082030" -m 82821 -t stq
```

### Subcommands overview

```
  login          Authenticate against the ETSI portal
  diagnose       Full login + session diagnostic report
  vault          Manage the encrypted credential vault
  meetings       List and manage ETSI meetings
  documents      List, inspect, and download technical documents (TDocs)
  download       Bulk-download and manage meeting document archives
  register       Manage meeting registration (status, signup, cancel, person, roles)
  tdoc           TDoc write operations (create, edit, show, upload)
  tc             List and inspect ETSI technical committees
  workitems      List work items (agenda items) for a committee
  contrib        Dump contribution/TDoc page HTML for debugging
  form           Low-level ASPX form test/submit (debugging)
  serve          Run the local web GUI (M4) — PWA-installable on Android/iOS
  mcp            Run as an MCP server over stdio (AI agent integration)
```

### MCP server (AI agents)

Expose the portal operations as typed MCP tools over stdio:

```bash
etsi-portal-tool mcp
```

Speaks the MCP stdio transport (newline-delimited JSON-RPC 2.0, protocol
versions 2024-11-05 … 2025-06-18). Tools: `etsi_committees`,
`etsi_meetings_list`, `etsi_meeting_get`, `etsi_tdoc_list`, `etsi_tdoc_get`,
`etsi_auth_status`, `etsi_whoami`, `etsi_registration_status`,
`etsi_registration_signup`, `etsi_registration_cancel`. Public tools need no
login; session/registration tools reuse the cached session and auto-login
via SecretSpec/vault like the CLI. Register e.g. with Hermes:

```bash
hermes mcp add etsi-portal-tool --command /path/to/etsi-portal-tool --args mcp
```

### Web GUI (M4)

Run the local web UI on loopback:

```bash
export ETSI_VAULT_PASSPHRASE="your-master-passphrase"   # so login can read the vault
etsi-portal-tool serve                                  # http://127.0.0.1:8080
```

Open the URL in any modern browser. On Android Chrome or Edge, use the
*Install app* / *Add to Home Screen* menu to install as a PWA. On iOS Safari,
use the share menu → *Add to Home Screen*. The installed app gets its own
launcher icon and runs in standalone mode.

> **Security:** `serve` binds to `127.0.0.1:8080` by default. To bind a
> public interface pass `--bind-public`, but be aware there is no built-in
> authentication for LAN/internet exposure — put a reverse proxy with proper
> auth in front of it.

## Project layout

```
etsi-portal-tool/
├── cmd/etsi-portal-tool/       # main entry point
├── internal/
│   ├── auth/                   # EOL login, cookie import, session verify
│   ├── cli/                    # Cobra commands
│   ├── portal/                 # portal API + HTML scraping (read + write ops)
│   ├── session/                # persistent cookie storage
│   ├── vault/                  # Argon2id + AES-256-GCM credential vault
│   └── web/                    # Chi + html/template + HTMX server (PWA)
├── scripts/                    # Camoufox login bridge, RE probes
├── .beads/                     # beads issue tracker DB
├── go.mod / go.sum
└── bin/                        # build output (gitignored)
```

## Roadmap

| Milestone | Scope | Status |
|-----------|-------|--------|
| **M0** | Project scaffold + auth PoC | ✅ Closed |
| **M1** | Encrypted credential vault (init/set/get/list/rm/passwd, Argon2id+AES-256-GCM) | ✅ Closed |
| **M2** | Read operations: meeting list/detail, TDoc list/metadata/download | ✅ Closed |
| **M3** | Write operations: meeting registration, TDoc create/edit/upload | ✅ Closed |
| **M4** | Web GUI: Chi + html/template + HTMX, PWA for Android/iOS | ✅ Closed |
| **M5** | Publish to forge.etsi.org, release binaries, documentation | ✅ Closed |

See `bd list` for the full breakdown.

## Issue tracking

Local-first via [beads](https://github.com/gastownhall/beads) — an embedded
Dolt-based tracker. No external issue tracker needed:

```bash
bd list           # all issues
bd ready          # show ready-to-work issues
bd show <id>      # issue details
```

## Hosting

The repo is hosted at **[forge.etsi.org/rep/reimes/etsi-portal-tool](https://forge.etsi.org/rep/reimes/etsi-portal-tool)**,
mirrors permitted. Issue tracking is local-first via beads.

## License

MIT — see `LICENSE`.
