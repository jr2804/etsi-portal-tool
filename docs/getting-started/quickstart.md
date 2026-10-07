---
title: Quickstart
---

## Quickstart

A five-minute path from a fresh install to your first downloaded
document. The whole flow is interactive here; for headless / agent use
see the [Authentication guide](../guides/authentication.md).

### 1. Pick a profile name

Every command needs `-p <profile>` (or `ETSI_PORTAL_TOOL_PROFILE`).
Profiles keep a separate vault, cached session and settings so several
accounts can coexist. There is no implicit default, and your OS login
name is never used — an ETSI login name has no relation to the local
account.

```bash
export ETSI_PORTAL_TOOL_PROFILE=mywork
```

The profile becomes a directory component under
`~/.config/etsi-portal-tool/<profile>/`.

### 2. Create the encrypted vault

```bash
etsi-portal-tool vault init
# prompts: "Vault master passphrase (new):" twice
```

The **master passphrase** is one secret: it encrypts the vault file on
disk (`~/.config/etsi-portal-tool/<profile>/vault.enc`). Pick something
you can type blind — you will be asked for it on every login.

### 3. Store your ETSI credentials in the vault

```bash
etsi-portal-tool vault set <your-ETSI-username>
# prompt 1: "ETSI account password:"       — your portal.etsi.org password (stored in the vault)
# prompt 2: "Vault master passphrase:"     — the secret you chose in step 2 (key to the vault)
```

The tool distinguishes the two prompts by name; the **ETSI account
password** is what goes inside the vault, the **vault master passphrase**
unlocks it.

### 4. Log in

```bash
etsi-portal-tool auth login --vault --verify
# prompts for the master passphrase (unless ETSI_PORTAL_TOOL_VAULT_PASSPHRASE is set)
```

`--verify` probes the portal's `IsLoggedIn` after authenticating and
prints the result. The session is cached at
`~/.config/etsi-portal-tool/<profile>/session.json` and reused by every
later command — no further password prompts.

### 5. Try the read-only commands

```bash
etsi-portal-tool tc list
etsi-portal-tool meetings list --tc STQ -r
```

The `-r` flag includes sub-committees (STQ + STQ Mobile in this case).
Output uses boxed tables; pipe to `--json` or a non-TTY to get machine
output.

### 6. Download a document

```bash
# By numeric ID (the value of the "DL-ID" column in documents list):
etsi-portal-tool documents download 339463

# Or by display UID (searches the portal to resolve it):
etsi-portal-tool documents download STQ(26)082030
```

Downloads land in a per-user cache by default (see the
[Downloads guide](../guides/downloads.md)); pass `-o path` to write a one-off
copy elsewhere.

### Where to go next

- **[Authentication guide](../guides/authentication.md)** — SecretSpec, browser
  login, cookies, headless / agent auto-login, profiles and settings.
- **[Downloads guide](../guides/downloads.md)** — the per-user cache, `--overwrite`,
  `--no-extract`, `-o` semantics, single-document vs bulk.
- **[Working with TDocs](../guides/tdocs.md)** — creating, editing and uploading
  contributions, identity flags, write-permission reality.
- **[Meeting reports](../guides/meeting-reports.md)** — the meeting-prep workflow.
- **[MCP integration](../guides/mcp.md)** — wiring the typed MCP server into an
  AI agent.

If something does not work, run `etsi-portal-tool diagnose` for a full
auth + session report, then check the
[Troubleshooting guide](../guides/troubleshooting.md).
