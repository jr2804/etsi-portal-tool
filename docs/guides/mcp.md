---
title: MCP integration
---

## MCP integration

`etsi-portal-tool mcp` exposes the portal operations as typed MCP
tools over stdio. Any MCP-capable client (Claude Code, Cursor, VS Code
Copilot, custom agents) can launch the binary and call the tools
without parsing CLI output.

### Wire the server

The minimal client config is one entry:

```json title="mcp config (Claude Code, Cursor, ...) "
{
  "mcpServers": {
    "etsi-portal-tool": {
      "command": "etsi-portal-tool",
      "args": ["mcp"]
    }
  }
}
```

For an agent, the same config plus a profile and a headless credential
recipe is enough. The MCP server reuses the cached session, and falls
back to SecretSpec then the vault on a fresh start, exactly like the
CLI:

```toml title="mise.local.toml (gitignored)"
[env]
ETSI_PORTAL_TOOL_PROFILE = "agent"
ETSI_PORTAL_TOOL_VAULT_PASSPHRASE    = "your-master-passphrase"
```

```json title="mcp config (agent)"
{
  "mcpServers": {
    "etsi-portal-tool": {
      "command": "etsi-portal-tool",
      "args": ["mcp"]
    }
  }
}
```

The `mise.local.toml` environment is in scope for the subprocess,
because `mise exec` re-reads the file per invocation. Add it to your
agent's launcher (Claude Code's `~/.claude/`, Cursor's
`~/.cursor/`, or a wrapper script) and the agent picks it up without
a restart.

If you cannot use `mise`, plain shell exports work for a short-lived
session:

```bash
export ETSI_PORTAL_TOOL_PROFILE=agent
export ETSI_PORTAL_TOOL_VAULT_PASSPHRASE='...'
etsi-portal-tool mcp
```

### The tool surface

The authoritative list is always `tools/list` on a live server, and the
[generated MCP reference](../reference/mcp-tools.md) carries every schema; the
table below mirrors the bucket boundaries the binary exposes (driven
by each tool's `withClient(auth bool)` flag).

#### Public — no login required

| Tool | What it does |
|------|--------------|
| `etsi_committees` | List the known ETSI technical committees (offline registry; no network) |
| `etsi_meetings_list` | List meetings for a committee (date range, recursive) |
| `etsi_meeting_get` | Get a single meeting by ID (fetches the list, filters) |
| `etsi_meeting_find` | Find meetings by title, short title, number or id across the whole history (every match) |
| `etsi_tdoc_list` | List TDocs for a meeting (meeting-scoped) |
| `etsi_tdoc_get` | Get one TDoc's metadata (display UID or numeric ID) |
| `etsi_documents_search` | Search contributions by UID or title across committees (every top-level committee unless narrowed) |
| `etsi_workitem_show` | Show one work item's report page (public: no session needed) |
| `etsi_standards_search` | Search the standards catalogue (published deliverables and drafts on approval) by title or ETSI number |
| `etsi_standards_bodies` | Resolve a technical body name for `etsi_standards_search` |

#### Authenticated, read-only

These require a session (cached or fresh) and do not modify the portal.

| Tool | What it does |
|------|--------------|
| `etsi_documents_url` | Resolve a TDoc UID to the portal viewer URL |
| `etsi_documents_download` | Download a TDoc to disk (writes the file; does not mutate the portal) |
| `etsi_tdoc_show` | Show a TDoc's current portal-side state |
| `etsi_workitems` | List work items for a committee |
| `etsi_workitem_draft` | Download a work item's member-only Word source to disk |
| `etsi_meeting_roles` | List available meeting roles (Delegate, Chair, ...) |
| `etsi_permissions` | Show the portal's per-item write-permission flags |
| `etsi_auth_status` | Whether the session is authenticated |
| `etsi_whoami` | Current user's person data |
| `etsi_registration_status` | Registration status for a meeting |
| `etsi_register_list` | The meeting's participant roster: name, contact, organisation, role, presence |

#### Mutating

These require a session **and** the portal-reported capability for
the meeting. There is no client-side pre-check; the portal decides.

| Tool | What it does |
|------|--------------|
| `etsi_tdoc_create` | Create a new TDoc (identity flags mandatory) |
| `etsi_tdoc_edit` | Edit an existing TDoc's properties |
| `etsi_tdoc_upload` | Upload a file to an existing TDoc |
| `etsi_tdoc_revise` | Create a child revision (rN) of a TDoc — the route to republish a document; returns an advisory when the meeting has ended |
| `etsi_registration_signup` | Register for a meeting |
| `etsi_registration_cancel` | Deregister from a meeting |

### How an agent should pick a tool

A few recipes for common agent tasks, all using only MCP tools:

- "What is on the agenda for the next STQ plenary?"
  - `etsi_meetings_list` (no auth)
  - `etsi_tdoc_list` for the chosen meeting (no auth)
- "Download the latest draft."
  - `etsi_documents_url` (authenticated) to confirm the URL
  - `etsi_documents_download` (authenticated) to write the file
- "Find every contribution about eCall."
  - `etsi_documents_search` with `query: "eCall"` (no auth; add
    `committees: ["STQ", "ERM"]` to narrow, `limit` to cap)
  - `etsi_documents_download` (authenticated) with a hit's `uid`
- "Am I registered for meeting 82821?"
  - `etsi_registration_status` with `meeting_id: 82821`
- "Upload the report."
  - `etsi_permissions` for the meeting (advisory)
  - `etsi_tdoc_create` to create the contribution
  - `etsi_tdoc_upload` with the returned contribution id and the file
    path

### Tool error handling

Tool errors come back as MCP results with `isError: true`, not as
JSON-RPC protocol errors. Treat them like any function-call error:
read the message, fix the input, retry. Network failures (portal
down, rate-limited) show up in the message; the schema validation
errors include which argument failed.

The full list of tool names, schemas, and per-tool behaviour is
regenerated from the binary into the [MCP tools reference](../reference/mcp-tools.md)
on every release. The bucket structure above is stable; the tool
list grows.

### Local web GUI as an alternative

If the agent or the human prefers a clickable interface to the same
operations, `etsi-portal-tool serve` runs the local web GUI. The
server reads the same vault and the same cached session, and exposes
the same operations over HTTP on `127.0.0.1:8080`. See the
[Web GUI section of the authentication guide](authentication.md#web-gui).

The site is a PWA: install it on Android (Chrome/Edge *Install app*)
or iOS (Safari share menu) to get a launcher icon and offline
caching. The installed app and the MCP server are complementary
front-ends over the same binary; the choice is about who is driving.

### What's next

- [Authentication guide](authentication.md) — the headless recipe,
  SecretSpec caveat, profiles.
- [Working with TDocs](tdocs.md) — the `etsi_tdoc_*` tools in detail.
- [MCP tools reference](../reference/mcp-tools.md) — full schemas,
  per-tool behaviour, regenerated on every release.
- [Architecture: Authentication internals](../architecture/authentication-internals.md)
  for background on the EOL flow and the cookie format the MCP
  reuses.
