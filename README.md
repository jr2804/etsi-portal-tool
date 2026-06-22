# etsi-portal-tool

A cross-platform CLI + Web GUI for managing operations on the ETSI portal
(`portal.etsi.org`) — designed for ETSI delegates across **any** technical
committee. Built in Go: one static binary, no runtime dependencies.

> **Status:** early development. Authentication, scaffold, and roadmap are in
> place; document/meeting endpoints and write operations are in progress.

## Why

The ETSI portal is a 25-year-old ASP.NET WebForms application with deep
information density but poor ergonomics for delegates who routinely:

- list/filter meetings of a given technical committee
- download TDocs, drafts, contributions
- reserve TDoc numbers, upload contributions, register for meetings

This tool wraps those operations as a clean Go CLI (for scripting and agent
delegation) plus a local web GUI (installable as a PWA on Android/iOS).

## Architecture

| Layer            | Choice                                                               |
| ---------------- | -------------------------------------------------------------------- |
| Language         | **Go** — cross-compile to `windows/linux/darwin × amd64/arm64`       |
| CLI framework    | [Cobra](https://github.com/spf13/cobra)                              |
| Web router       | [Chi](https://github.com/go-chi/chi)                                 |
| HTML templates   | [templ](https://github.com/a-h/templ)                                |
| Interactivity    | HTMX (no SPA framework)                                              |
| Mobile           | PWA — `manifest.json` + service worker, embedded via Go `embed`      |
| HTML scraping    | [goquery](https://github.com/PuerkitoBio/goquery)                    |
| ASP.NET fallback | [chromedp](https://github.com/chromedp/chromedp) — for `__doPostBack` flows |
| Credential vault | Argon2id + AES-256-GCM, pure-Go (`golang.org/x/crypto`), no CGO      |
| Storage          | `~/.etsi-portal-tool/` — encrypted vault + SQLite metadata cache     |
| Issue tracking   | [beads](https://github.com/gastownhall/beads) — embedded Dolt DB     |
| License          | MIT                                                                  |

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

## Quick start

```bash
# Build (requires Go 1.26+)
go build -o bin/etsi-portal-tool ./cmd/etsi-portal-tool/

# Authenticate (env-var mode — replace with vault later)
export ETSI_USERNAME=your-username
export ETSI_PASSWORD=your-password
./bin/etsi-portal-tool login --verify

# Browse the issue tracker
bd ready          # show ready-to-work issues
bd list           # all issues
```

## Project layout

```
etsi-portal-tool/
├── cmd/etsi-portal-tool/       # main entry point
├── internal/
│   ├── auth/                   # EOL login, cookie import, session verify
│   ├── cli/                    # Cobra commands
│   ├── portal/                 # meeting/document scraping (WIP)
│   └── web/                    # Chi + templ + HTMX server (WIP)
├── .beads/                     # beads issue tracker DB (Dolt)
├── .env.example                # template for ETSI_USERNAME/ETSI_PASSWORD
├── go.mod / go.sum
└── bin/                        # build output (gitignored)
```

## Roadmap

| Milestone | Scope                                                                                      |
| --------- | ------------------------------------------------------------------------------------------ |
| **M0**    | Project scaffold + auth PoC (in progress; LoginEOL.ashx wired up)                          |
| **M1**    | Argon2id+AES-256-GCM credential vault (`vault init/add/get/list/rm`)                       |
| **M2**    | Read operations: meeting list/detail, TDoc list/metadata/download                          |
| **M3**    | Write operations: meeting registration, TDoc reservation, upload, revision                 |
| **M4**    | Web GUI: Chi + templ + HTMX, PWA for Android/iOS                                           |
| **M5**    | Publish to forge.etsi.org, release binaries (win/linux/darwin × amd64/arm64)               |

See `bd list` for the full breakdown.

## Hosting

The repo will live at **forge.etsi.org/rep** under the user's namespace, with
mirrors permitted. Issue tracking is local-first via [beads](https://github.com/gastownhall/beads).

## License

MIT — see `LICENSE` (to be added).
