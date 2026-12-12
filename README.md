# etsi-portal-tool

<p align="center">
  <img src="assets/readme/banner.png" alt="etsi-portal-tool — meetings, TDocs, contributions and registrations from one static Go binary" width="100%">
</p>

[![Latest release](https://img.shields.io/github/v/tag/jr2804/etsi-portal-tool)](https://github.com/jr2804/etsi-portal-tool/releases/latest)
[![Release workflow](https://github.com/jr2804/etsi-portal-tool/actions/workflows/release.yml/badge.svg)](https://github.com/jr2804/etsi-portal-tool/actions/workflows/release.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go 1.27](https://img.shields.io/badge/go-1.27-00ADD8.svg?logo=go&logoColor=white)](go.mod)
[![PyPI](https://img.shields.io/pypi/v/etsi-portal-tool)](https://pypi.org/project/etsi-portal-tool/)

ETSI's portal ships only a web UI. `etsi-portal-tool` makes the same operations
scriptable: find the meetings of any technical body, browse and download TDocs,
file contributions through the portal's own forms, and manage meeting
registrations — from your terminal, from an agent over MCP, or from a local web
GUI you can install as a PWA.

It is built for ETSI delegates who juggle committees, contributions and
registrations around a meeting: public listings need no account, protected
documents and writes do, and what you download is cached so you are not
re-fetching it before every call.

**[Read the documentation →](https://jr2804.github.io/etsi-portal-tool/)** —
[Getting started](https://jr2804.github.io/etsi-portal-tool/getting-started/installation.md) ·
[Guides](https://jr2804.github.io/etsi-portal-tool/guides/authentication.md) ·
[CLI reference](https://jr2804.github.io/etsi-portal-tool/reference/cli.md) ·
[MCP tools](https://jr2804.github.io/etsi-portal-tool/reference/mcp-tools.md) ·
[Architecture](https://jr2804.github.io/etsi-portal-tool/architecture/overview.md)

**Contents** — [Why](#why) · [Try it](#try-it) · [Quick start](#quick-start) ·
[What it does](#what-it-does) · [Requirements](#requirements) ·
[Web GUI & PWA](#web-gui--pwa) · [Documentation](#documentation) ·
[License](#license) · [Contributing](#contributing) · [Support](#support)

## Why

ETSI work is repetitive: check this week's meetings for a committee, pull the
agenda's TDocs, confirm your registration, file a contribution — and do it
again before every call. The portal's web UI is the only supported interface,
so each of those steps is a trail of clicks through deeply nested pages.

`etsi-portal-tool` wraps the same portal operations in one static binary, so
the repetitive parts become commands: list meetings, fetch a meeting's TDocs
into a per-user cache, submit contributions, join or cancel registrations. The
same operations are also exposed as typed MCP tools, so an agent can do the
legwork while you keep the keyboard for the decisions.

- **One static binary** — a single Go build with no runtime dependencies;
  five platform archives (linux and darwin on amd64/arm64, windows on amd64)
  ship with `SHA256SUMS.txt`
  ([releases](https://github.com/jr2804/etsi-portal-tool/releases/latest)).
- **Public reads need no account** — meeting and TDoc listings answer without
  a login; only protected documents and writes need an ETSI account
  ([Requirements](#requirements)).
- **One login, many commands** — the session is cached per profile at
  `~/.config/etsi-portal-tool/<profile>/session.json` and reused by every
  later command, because ETSI throttles logins per source IP
  ([authentication guide](https://jr2804.github.io/etsi-portal-tool/guides/authentication.md)).
- **Agent-ready** — 27 typed MCP tools over stdio, the list generated from
  the binary itself
  ([MCP reference](https://jr2804.github.io/etsi-portal-tool/reference/mcp-tools.md)).
- **Local web GUI, installable as a PWA** — `serve` binds the loopback
  interface only and ships a web manifest, so Android and iOS browsers can
  install it to the home screen ([Web GUI & PWA](#web-gui--pwa)).

## Try it

```bash
$ export ETSI_PORTAL_TOOL_PROFILE=work
$ etsi-portal-tool meetings list --tc STQ -r
┌─────────────────────────────────────────────────────────────────────────────┐
│ ID    | Title                         | Date       | Location | Status      │
│ 85820 | STQMOBILE#84                  | 2027-02-02 | Prague   | NOT_STARTED │
│ 85819 | STQ#84-Plenary                | 2027-02-01 | Prague   | NOT_STARTED │
│ 86685 | STQ-Ad hoc call on TS 104 650 | 2026-12-16 | Online   | NOT_STARTED │
└─────────────────────────────────────────────────────────────────────────────┘
INFO: 3 meeting(s) found for STQ.
```

## Quick start

1. **Install** — download a platform archive from the
   [release page](https://github.com/jr2804/etsi-portal-tool/releases/latest)
   and put the binary on your `PATH`, install from PyPI
   (`uv tool install etsi-portal-tool` / `pip install etsi-portal-tool`),
   use `mise install`, or build from source with
   `go build -o bin/etsi-portal-tool ./cmd/etsi-portal-tool/`.
   Details:
   [Installation](https://jr2804.github.io/etsi-portal-tool/getting-started/installation.md).
2. **Pick a profile** — `export ETSI_PORTAL_TOOL_PROFILE=work`. Every command
   needs one; the vault, the cached session and the settings are isolated per
   profile, and the tool never guesses one.
3. **See something** — `etsi-portal-tool meetings list --tc STQ -r` lists the
   upcoming meetings of a committee and its sub-committees. Public listings
   need no account.
4. **Add an account** — only for protected documents and writes:
   `etsi-portal-tool vault init`, then `etsi-portal-tool vault set <username>`,
   then `etsi-portal-tool auth login --vault --verify`. SecretSpec is the
   other credential source
   ([Authentication](https://jr2804.github.io/etsi-portal-tool/guides/authentication.md)).
5. **Fetch a document** — `etsi-portal-tool documents download <UID>` stores it
   in the per-user cache under `~/.cache/etsi-portal-tool/meetings/`.

[Quickstart](https://jr2804.github.io/etsi-portal-tool/getting-started/quickstart.md)
walks the same flow with explanations.

## What it does

| Area | Capabilities |
| ---- | ------------ |
| Meetings | list and inspect meetings of any technical body, with sub-body expansion |
| Documents | list a meeting's TDocs, resolve a UID, download single files or a whole meeting into a per-user cache |
| Contributions | create, edit, upload and revise TDocs through the portal's own forms |
| Registration | check, join and cancel meeting registrations; read roles and permission tokens |
| Standards | search the catalogue of published deliverables and drafts on approval; download a work item's member-only Word source |
| Work items | list a committee's work items; show one work item's report page |
| Automation | typed MCP tools over stdio, plus a local web GUI — the list lives in the [MCP reference](https://jr2804.github.io/etsi-portal-tool/reference/mcp-tools.md) |

## Requirements

- An ETSI portal account (EOL login) for protected documents and any write.
  Public listings need no login.
- A **profile** per account: state (vault, session, settings) is isolated per
  identity, and the tool never guesses a profile.

## Web GUI & PWA

`etsi-portal-tool serve` starts a web GUI on the loopback interface
(`http://127.0.0.1:8080` by default) over the same portal core that powers the
CLI. It reuses a cached session when there is one and otherwise shows a login
form. The site ships a web manifest and a service worker, so Android and iOS
browsers can install it to the home screen and run it offline.

Binding anything but loopback requires `--bind-public`, and the server has no
built-in authentication — put TLS and a real auth layer in front of it first.
See the
[MCP & GUI guide](https://jr2804.github.io/etsi-portal-tool/guides/mcp.md).

<!-- SCREENSHOT: web GUI (serve) meeting list in a browser, 16:9, max-width 720px — none committed yet -->

## Documentation

The full documentation is published at
**<https://jr2804.github.io/etsi-portal-tool/>** — built from `docs/` with
MkDocs Material and redeployed automatically on every change to `main`. This
page is the front door; the site holds the depth.

| You want to… | Go to |
| ------------ | ----- |
| install it and see it work | [Getting started](https://jr2804.github.io/etsi-portal-tool/getting-started/quickstart.md) |
| accomplish a task (authenticate, download, file a TDoc, find a draft, write a meeting report) | [Guides](https://jr2804.github.io/etsi-portal-tool/guides/authentication.md) |
| check a flag or an MCP schema | [CLI reference](https://jr2804.github.io/etsi-portal-tool/reference/cli.md) · [MCP tools](https://jr2804.github.io/etsi-portal-tool/reference/mcp-tools.md) |
| understand why it is built this way | [Architecture](https://jr2804.github.io/etsi-portal-tool/architecture/overview.md) (incl. ADRs) |
| build the site locally, contribute, cut a release | [Documentation site](https://jr2804.github.io/etsi-portal-tool/development/docs-site.md) · [Contributing](https://jr2804.github.io/etsi-portal-tool/development/contributing.md) · [Releases](https://jr2804.github.io/etsi-portal-tool/development/releases.md) |

## License

MIT — see [LICENSE](LICENSE). Not affiliated with or endorsed by ETSI.

## Contributing

Read [Contributing](https://jr2804.github.io/etsi-portal-tool/development/contributing.md)
for the work contract, the repo gates and the local-first `bd` issue tracker.
Every change passes `build`, `vet`, `test`, the strict docs build and the
Markdown formatter before it lands. Releases are built and published by
GitHub Actions; ETSI Forge is kept as a push mirror
([Releases](https://jr2804.github.io/etsi-portal-tool/development/releases.md)).

## Support

If something does not work, run `etsi-portal-tool diagnose` for a full auth +
session report and check the
[Troubleshooting guide](https://jr2804.github.io/etsi-portal-tool/guides/troubleshooting.md).
To report a bug or request an operation the tool does not cover yet, open an
issue on GitHub.

Primary: [github.com/jr2804/etsi-portal-tool](https://github.com/jr2804/etsi-portal-tool).
ETSI Forge ([forge.etsi.org/rep/reimes/etsi-portal-tool](https://forge.etsi.org/rep/reimes/etsi-portal-tool))
is kept as a mirror.
