# etsi-portal-tool

One static binary for ETSI portal work: find meetings, browse and download TDocs,
file contributions, and manage meeting registrations — from a terminal, from an
agent (MCP), or from a local web GUI that installs as a PWA.

[Documentation](docs/index.md) ·
[Getting started](docs/getting-started/installation.md) ·
[Guides](docs/guides/authentication.md) ·
[Reference](docs/reference/cli.md) ·
[Architecture](docs/architecture/overview.md)

## What it does

| Area | Capabilities |
| ---- | ------------ |
| Meetings | list and inspect meetings of any technical body, with sub-body expansion |
| Documents | list a meeting's TDocs, resolve a UID, download single files or a whole meeting into a per-user cache |
| Contributions | create, edit, upload and revise TDocs through the portal's own forms |
| Registration | check, join and cancel meeting registrations; read roles and permission tokens |
| Automation | typed MCP tools over stdio, plus a local web GUI — the list lives in the [MCP reference](docs/reference/mcp-tools.md) |

## Requirements

- An ETSI portal account (EOL login) for protected documents and any write.
  Public listings need no login.
- A **profile** per account: state (vault, session, settings) is isolated per
  identity, and the tool never guesses a profile.

## Install

```bash
# mise — tracks the newest forge release, no hardcoded version
mise install
```

```toml title="mise config"
[tools."gitlab:reimes/etsi-portal-tool"]
version = "latest"
api_url = "https://forge.etsi.org/rep/api/v4/"
```

Pre-built binaries for linux/darwin (amd64, arm64) and windows-amd64, with
`SHA256SUMS.txt`, are on the
[release page](https://forge.etsi.org/rep/reimes/etsi-portal-tool/-/releases).
Building from source is one command — see
[Installation](docs/getting-started/installation.md).

## Quick start

```bash
etsi-portal-tool -p mywork vault init           # create the encrypted vault
etsi-portal-tool -p mywork vault set <username> # store the ETSI login (two prompts, two secrets)
etsi-portal-tool -p mywork meetings list --tc STQ -r
```

[Quickstart](docs/getting-started/quickstart.md) walks through login, listing a
meeting's documents and downloading them into the cache.

## Documentation

The documentation site is built from `docs/` with MkDocs Material:

```bash
mise run docs-serve   # live reload on http://127.0.0.1:8000
mise run docs         # strict build into site/ (broken links fail)
```

There is no hosted URL yet: the forge has no usable CI runner, so the site is
built locally. How the site is wired (toolchain, conventions, publishing
options) is in [Documentation site](docs/development/docs-site.md).

| Section | Answers |
| ------- | ------- |
| [Getting started](docs/getting-started/installation.md) | "install it and show me" |
| [Guides](docs/guides/authentication.md) | "how do I accomplish X?" |
| [Reference](docs/reference/cli.md) | "what exactly does this flag accept?" |
| [Architecture](docs/architecture/overview.md) | "why is it built this way?" — incl. [ADRs](docs/architecture/decisions/index.md) |

## Development

```bash
mise run build     # go build ./...
mise run vet       # go vet ./...
mise run test      # go test ./...
```

Releases are built and published locally (`mise run release`, needs
`ETSI_FORGE_TOKEN`) because the forge cannot run CI — see
[Releases](docs/development/releases.md). Contributing conventions, the DOX
rules and the issue tracker (`bd`) are in
[Contributing](docs/development/contributing.md).

Hosted at
[forge.etsi.org/rep/reimes/etsi-portal-tool](https://forge.etsi.org/rep/reimes/etsi-portal-tool);
mirrors are permitted.

## License

MIT — see [LICENSE](LICENSE). Not affiliated with or endorsed by ETSI.
