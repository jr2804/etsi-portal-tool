---
title: Architecture overview
---

## Architecture overview

etsi-portal-tool is one static Go binary that speaks to `portal.etsi.org` and
`docbox.etsi.org`. There are no runtime dependencies by design: no CGO, no
service to install, no configuration file required beyond what the user's
`vault init` writes. Three surfaces (CLI, MCP server, local web GUI) sit on a
single core package, so behaviour cannot diverge between them.

### Components

```mermaid
flowchart TB
  subgraph surfaces [Surfaces]
    CLI["CLI<br/>internal/cli"]
    MCP["MCP stdio server<br/>internal/mcp"]
    WEB["Web GUI + PWA<br/>internal/web"]
  end

  subgraph core [Single core]
    PORTAL["internal/portal<br/>meetings · TDocs · documents · work items · downloader · cache"]
  end

  subgraph adapters [Adapters]
    AUTH["internal/auth<br/>EOL login, cookies, session"]
    SCR["internal/scraper<br/>headless Chrome (optional)"]
    TLS["internal/tlsclient"]
  end

  subgraph state [Per-profile state]
    CFG["internal/config"]
    VAULT["internal/vault"]
    SS["internal/secretspec"]
    SESS["internal/session"]
  end

  EXT[("portal.etsi.org<br/>REST · ASPX forms · docbox")]
  CACHE[("~/.cache/etsi-portal-tool")]

  CLI --> PORTAL
  MCP --> PORTAL
  WEB --> PORTAL
  PORTAL --> AUTH
  PORTAL --> TLS
  PORTAL --> EXT
  PORTAL --> CACHE
  AUTH --> SESS
  AUTH --> VAULT
  AUTH --> SS
  CFG --> SESS
  CFG --> VAULT
  SCR --> EXT
```

| Package | Responsibility |
| ------- | -------------- |
| `internal/portal` | the only place that talks to the portal: `Meetings()`, `TDocs()`, `Documents()`, `WorkItems()`, `Forms()`, `Downloader()` |
| `internal/auth` | EOL login, cookie handling, session verification and persistence |
| `internal/config` | the single resolver for every state path (config dir, cache root) and for settings |
| `internal/vault` | Argon2id + AES-256-GCM encrypted credential fallback |
| `internal/secretspec` | SecretSpec SDK wrapper (only compiled with `-tags embed_lib`) |
| `internal/session` | the cached session file per profile |
| `internal/scraper` | headless-Chrome DOM scraping, used only where no HTTP path exists |
| `internal/mcp` | typed MCP tools over stdio, thin wrappers over `internal/portal` |
| `internal/web` | local web GUI (Chi + templates + HTMX) with a PWA manifest |
| `internal/cli` | flag parsing, terminal UX, and the wiring that injects credentials into the surfaces |

### How a request flows

Take "download every document of a meeting": the CLI parses flags, resolves the
profile, ensures a session (cached session → SecretSpec → vault), asks
`portal.Downloader()` for the meeting's document list, and the downloader walks
the cache, fetches only what is missing from docbox, and extracts archives. The
MCP tool `etsi_documents_download` and the web GUI's download route call the
same methods with the same defaults — that is the rule enforced in
`.agents/POLICIES.md`: every capability lives in `internal/portal`, and the
surfaces must stay aligned.

### Constraints that shape the design

- **No CGO, single static binary.** Cross-compiled for linux/darwin (amd64,
  arm64) and windows-amd64. Native libraries are only ever an opt-in build
  variant (see [0009](decisions/0009-secretspec-inert-in-released-binaries.md)).
- **Low dependency count.** New dependencies need an explicit instruction;
  standard-library and existing packages come first.
- **Profiles are required.** State is per identity and never guessed, because
  ETSI throttles logins per source IP and delegates hold several accounts (see
  [0005](decisions/0005-per-profile-state-partitioning.md)).
- **The portal is the authority.** Where the portal's own SPA defines a
  contract (endpoint shape, payload casing), the tool follows it rather than
  inventing a friendlier model — and the reverse-engineered record is kept in
  [Portal protocol](portal-protocol.md).

### Where the knowledge lives

| Question | Document |
| -------- | -------- |
| How do I install and run it? | [Getting started](../getting-started/installation.md) |
| How do I accomplish X? | [Guides](../guides/authentication.md) |
| What exactly does flag Y accept? | [Reference](../reference/cli.md) |
| Why is it built this way? | this section, plus the [ADRs](decisions/index.md) |
| What is the portal's protocol? | [Portal protocol](portal-protocol.md), [Authentication internals](authentication-internals.md) |
