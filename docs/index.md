---
title: etsi-portal-tool
---

## etsi-portal-tool

Command-line tool and MCP server for ETSI portal operations: find meetings,
browse and download TDocs, file contributions, and manage meeting
registrations — from a terminal, from an agent, or from a local web GUI.

<div class="grid cards" markdown>

- :material-rocket-launch: **Getting started**

    ---

    Install the binary, create a profile, store your ETSI login, and pull a
    meeting's documents in three commands.

    [:octicons-arrow-right-24: Installation](getting-started/installation.md)

- :material-book-open-variant: **Guides**

    ---

    Task-shaped recipes: authentication and profiles (including headless agent
    login), downloading and caching documents, filing TDocs, meeting reports,
    MCP integration, troubleshooting.

    [:octicons-arrow-right-24: Downloading documents](guides/downloads.md)

- :material-console: **Reference**

    ---

    Every CLI command and flag, the MCP tool schemas, configuration files and
    environment variables, and the error taxonomy — generated from the binary
    so it cannot drift.

    [:octicons-arrow-right-24: CLI reference](reference/cli.md)

- :material-sitemap: **Architecture**

    ---

    How the portal actually works: the EOL login flow, the reverse-engineered
    REST/ASPX endpoints, the download cache, and the decisions behind them.

    [:octicons-arrow-right-24: Architecture overview](architecture/overview.md)

</div>

### What it does

| Area | Capabilities |
| ---- | ------------ |
| Meetings | list and inspect meetings for any technical body, including sub-body expansion |
| Documents | list a meeting's TDocs, resolve a UID, download single files or a whole meeting into a per-user cache |
| Contributions | create, edit and upload TDocs through the portal's own forms |
| Registration | check, sign up for, and cancel meeting registrations; read roles and permission tokens |
| Automation | typed MCP tools over stdio, plus a local web GUI with PWA install — the list lives in the [MCP reference](reference/mcp-tools.md) |

### Requirements

- An ETSI portal account (any EOL login) for anything that reads protected
  documents or writes to the portal; public listings work without a login.
- A **profile** per account: the tool never guesses one, so state (vault,
  session, settings) stays isolated per identity.

### Install

```bash
# mise — tracks the newest forge release, no hardcoded version
mise install            # with the [tools."gitlab:reimes/etsi-portal-tool"] entry
```

Or download a binary from the
[release page](https://forge.etsi.org/rep/reimes/etsi-portal-tool/-/releases).

[:octicons-arrow-right-24: Installation details](getting-started/installation.md)

### First three commands

```bash
etsi-portal-tool -p mywork vault init          # create the encrypted vault
etsi-portal-tool -p mywork vault set <username> # store the ETSI login (prompts twice)
etsi-portal-tool -p mywork meetings list --tc STQ -r
```

[:octicons-arrow-right-24: Quickstart](getting-started/quickstart.md)
