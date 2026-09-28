---
name: etsi-portal-tool
description: >-
  Practical CLI usage of the etsi-portal-tool binary for ETSI delegates.
  Covers authentication setup (vault, env, browser, cookies), committee
  browsing, meeting management (list, get, register), document operations
  (list, get, download, bulk), and TDoc write operations (create, edit,
  upload, show). Also covers the MCP stdio server mode for AI agents.
  Use when the user asks about running the etsi-portal-tool CLI/MCP,
  needs help with specific commands, or wants to follow a workflow for
  handling ETSI portal tasks.
---

# etsi-portal-tool — CLI & MCP Usage

`etsi-portal-tool` is a single-binary CLI for managing ETSI portal
operations: authentication, committee/meeting browsing, document download,
meeting registration, and TDoc write operations (create, edit, upload).

## Quick Reference

| Area          | Commands                                                                                                        | Auth needed?              |
| ------------- | --------------------------------------------------------------------------------------------------------------- | ------------------------- |
| Auth          | `auth login`, `auth status`, `auth logout`, `auth refresh`, `diagnose`, `vault`                                 | No (creates session)      |
| Committees    | `tc list`, `tc get`                                                                                             | No                        |
| Meetings      | `meetings list`, `meetings get`                                                                                 | No (list), Yes (get)      |
| Documents     | `documents list`, `documents get`, `documents download`                                                         | No (list), Yes (download) |
| Bulk download | `download meeting`, `download extract`, `download list`, `download open`                                        | Yes                       |
| Registration  | `register status`, `register signup`, `register cancel`, `register person`, `register roles`, `register whoami` | Yes                       |
| TDoc ops      | `tdoc create`, `tdoc edit`, `tdoc show`, `tdoc upload`                                                          | Yes                       |
| Work items    | `workitems list`                                                                                                | No                        |
| Debug         | `form test`, `form submit`, `diagnose`                                                                          | Varies                    |

## MCP Server Mode (AI agents)

`etsi-portal-tool mcp` runs the binary as an MCP stdio server
(newline-delimited JSON-RPC 2.0). Prefer this over shelling out to the
CLI when operating as an AI agent — typed tool schemas, no pterm parsing.

Tools (v0.1): `etsi_committees`, `etsi_meetings_list`, `etsi_meeting_get`,
`etsi_tdoc_list`, `etsi_tdoc_get`, `etsi_auth_status`, `etsi_whoami`,
`etsi_registration_status`, `etsi_registration_signup`,
`etsi_registration_cancel`. Mutating tools: signup/cancel only. Auth is
identical to the CLI (cached session, SecretSpec, vault fallback).

## Authentication

### 1. Vault (recommended for headless/agent use)

```bash
# Initialize vault
etsi-portal-tool vault init

# Store ETSI credentials
etsi-portal-tool vault set <username>
# Prompts for password interactively

# Login from vault
etsi-portal-tool auth login --vault --verify

# Headless: set ETSI_VAULT_PASSPHRASE env var
export ETSI_VAULT_PASSPHRASE="your-master-passphrase"
etsi-portal-tool auth login --vault
```

### 2. Environment variables (quick)

```bash
export ETSI_USERNAME=<your-username>
export ETSI_PASSWORD=<your-password>
etsi-portal-tool auth login --verify
```

### 3. Browser (bypasses IP rate limits)

```bash
etsi-portal-tool auth login --browser
# Launches Camoufox (anti-detect Firefox) for interactive login
```

### 4. Cookie import (from DevTools)

```bash
# Copy Cookie header from browser DevTools → Network → request → Headers
etsi-portal-tool auth login --cookies "ASP.NET_SessionId=...; .DOTNETNUKE=..."
```

### Session management

- Session is cached at `~/.config/etsi-portal-tool/<profile>/session.json`
- Subsequent commands reuse the session automatically
- Session expires after some hours; re-run `auth login` to refresh
- Use `diagnose` to check full auth status

## Workflows

### A: Browse meetings and documents (read-only, no auth)

```bash
# 1. List known committees
etsi-portal-tool tc list

# 2. Get details for a specific committee
etsi-portal-tool tc get STQ

# 3. List upcoming meetings
etsi-portal-tool meetings list --tc STQ

# 4. List all meetings (including past) with date range
etsi-portal-tool meetings list --tc STQ --all
etsi-portal-tool meetings list --tc STQ -s 2026-01-01 -e 2026-12-31

# 5. Get meeting details
etsi-portal-tool meetings get 82821 --tc STQ

# 6. List documents for a meeting
etsi-portal-tool documents list -m 82821 -t stq

# 7. Filter documents by type or search
etsi-portal-tool documents list -m 82821 -t stq --type Draft
etsi-portal-tool documents list -m 82821 -t stq --search "agenda"

# 8. Paginate document list
etsi-portal-tool documents list -m 82821 -t stq --head 5
etsi-portal-tool documents list -m 82821 -t stq --tail 3
etsi-portal-tool documents list -m 82821 -t stq --nbr 10
```

### B: Download documents (needs auth)

```bash
# 1. Login first
etsi-portal-tool auth login --vault

# 2. Download a single document by numeric ID
etsi-portal-tool documents download 339463

# 3. Download by display UID (needs meeting context)
etsi-portal-tool documents download STQ-2025-001 -m 82821

# 4. Bulk download all documents for a meeting
etsi-portal-tool download meeting -m 82821 -t stq

# 5. Bulk download with ZIP auto-extraction
etsi-portal-tool download meeting -m 82821 -t stq --extract

# 6. Limit to N documents, custom output dir
etsi-portal-tool download meeting -m 82821 -t stq --limit 10 -o ./dl

# 7. List downloaded files
etsi-portal-tool download list -m 82821

# 8. Extract a ZIP manually
etsi-portal-tool download extract STQ-2025-001.zip

# 9. Open a downloaded file with the system default app
etsi-portal-tool download open STQ-2025-001.pdf
```

### C: Meeting registration (needs auth)

```bash
# 1. Check registration status
etsi-portal-tool register status 82821

# 2. Register for a meeting
#    Uses the Register REST endpoint with full payload
#    (PersonId, RepresentingOrganisationId, PresenceType)
etsi-portal-tool register signup 82821 --present f2f

# 3. Cancel registration
etsi-portal-tool register cancel 82821

# 4. Check your identity / delegate profile
etsi-portal-tool register whoami

# 5. List available roles for a meeting
etsi-portal-tool register roles 82821
```

### D: TDoc write operations (needs auth)

```bash
# 1. Show TDoc metadata
etsi-portal-tool tdoc show 339463
etsi-portal-tool tdoc show 339463 --json

# 2. Create a new TDoc
#    --source/--contact have no default: pass them, set ETSI_SOURCE/ETSI_CONTACT,
#    or put them in ~/.config/etsi-portal-tool/<profile>/config.json
etsi-portal-tool tdoc create \
  --meeting 82821 --tbid 275 --type 7 \
  --title "My New Draft" \
  --source "<your-org>" \
  --contact "<your-name>" \
  --abstract "Description of the contribution" \
  --for discussion

# Contribution types:
#   1  Meeting Agenda
#   2  Meeting Report
#   4  Change Request
#   5  Liaison Statement IN
#   6  Liaison Statement OUT
#   7  New Draft
#   8  New WI Proposal / Description
#   9  Other Contribution (default)
#   10 Board Contribution (Test)

# 3. Edit TDoc properties (only provided flags change)
etsi-portal-tool tdoc edit 339463 --title "Updated Title"
etsi-portal-tool tdoc edit 339463 --abstract "New abstract text"
etsi-portal-tool tdoc edit 339463 --status "Noted"
etsi-portal-tool tdoc edit 339463 --title "New" --abstract "Updated"

# 4. Upload a file to an existing TDoc
etsi-portal-tool tdoc upload 339463 /path/to/document.docx
```

### E: Debugging & diagnostics

```bash
# Full auth diagnostic
etsi-portal-tool diagnose

# Test ASPX form state (no side effects)
etsi-portal-tool form test --url "https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=339463"

# Submit a form with custom fields
etsi-portal-tool form submit --url "https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=339463" \
  --field "hidTitle=New Title" --field "hidAbstract=Updated"
```

### F: Work items (committee agenda)

```bash
# List open work items for a committee by code
etsi-portal-tool workitems list --tc STQ

# By numeric TBID
etsi-portal-tool workitems list --tc 275
```

## Common patterns

### TC codes

Committees can be referenced by:

- **Numeric TBID:** `275`, `276`
- **Short code:** `STQ`, `stq`, `Stq` (case-insensitive)
- **Comma-separated:** `STQ,ERM` or `275,276`
- **Recursive:** `--tc STQ -r` includes sub-committees (e.g. STQ + STQ Mobile)

### Date filtering for meetings

```bash
# Default: upcoming/ongoing meetings from today onward
etsi-portal-tool meetings list --tc STQ

# Past meetings: use --all or set --start-date in the past
etsi-portal-tool meetings list --tc STQ --all
etsi-portal-tool meetings list --tc STQ -s 2025-01-01

# Specific range
etsi-portal-tool meetings list --tc STQ -s 2026-06-01 -e 2026-12-31

# Limit results
etsi-portal-tool meetings list --tc STQ -s 2026-01-01 -l 5
```

### Document pagination

```bash
# First N documents
--head 5

# Last N documents
--tail 3

# Every Nth document (e.g. one per 10)
--nbr 10
```

### JSON output

```bash
etsi-portal-tool register status 82821 --json
etsi-portal-tool tdoc show 339463 --json
```

### Profile support

A profile is a complete isolated identity — its own encrypted vault, cached
session and settings — so several accounts coexist without logging out. The
profile is **required**: pass `-p, --profile` or set `$ETSI_PORTAL_TOOL_PROFILE`.
There is NO implicit default — the OS / Windows login name is never used
(ETSI login names have no relation to the local account, so silently picking
the OS login would leak a personal identity into the vault directory name).
State lives under `~/.config/etsi-portal-tool/<profile>/`.

```bash
# Default profile (your OS login name)
etsi-portal-tool vault init
etsi-portal-tool vault set alice
etsi-portal-tool vault get
etsi-portal-tool auth login --vault

# Account 2, same binary, separate vault and session
etsi-portal-tool -p acct2 vault init
etsi-portal-tool -p acct2 vault set bob
etsi-portal-tool -p acct2 auth login --vault

etsi-portal-tool -p acct2 meetings list --tc STQ -r   # acts as bob
etsi-portal-tool meetings list --tc STQ -r            # acts as alice
```

Names may contain letters, digits, `.`, `_` and `-`, starting with a letter or
digit. State lives under `~/.config/etsi-portal-tool/<profile>/`.

### Styled output

- **Tables** with boxed borders for list/detail views
- **Section headers** (`── Registration Status ──`) group output
- **Colored status** — green ✓ / yellow ⚠ / red ✗
- **Progress bars** during bulk operations
- **Auto-disable** when stdout is piped (`| grep`, `> file`, `--json`)

## Pitfalls

1. **Session expiry:** The ETSI portal session expires after some hours
   of inactivity. If commands start failing with auth errors, re-run
   `auth login --vault` to refresh.

2. **Rate limiting:** The portal has IP-level rate limiting on the EOL
   login endpoint. If `auth login` fails repeatedly with correct
   credentials, use `auth login --browser` (Camoufox) or
   `auth login --cookies` to bypass.

3. **Registration endpoint:** The tool uses the `Register` REST endpoint
   with the full payload (`PersonId`, `RepresentingOrganisationId`,
   `PresenceType`). A `RegisterUserToGTW` endpoint exists for
   GoToWebinar meetings, but the tool uses the generic `Register`
   endpoint by default.

4. **TDoc edit is incremental:** Only fields you pass via flags are
   changed. Omitted fields stay as-is. The tool fetches the current
   form state, merges your overrides, and submits.

5. **TDoc upload requires a real file:** The file must exist on disk
   at the path you provide. The tool uses multipart/form-data via the
   Telerik RadAsyncUpload control.

6. **No live testing on ongoing meetings:** TDoc create/upload operations
   create real contributions on the portal. Test on past meetings or
   use `tdoc show` to verify state without side effects.

## Related skills

- `etsi-portal-client` — REST API internals, ASPX form engine details,
  TDoc workflow field mapping, JS bundle analysis
- `etsi-basics` — ETSI organisation, deliverable types, committee structure
- `etsi-drafting` — ETSI deliverable drafting conventions, style names
- `etsi-portal-authentication` — EOL auth flow, session management
- `etsi-meeting-report` — prepare / conduct / document ETSI TC meetings;
  drafts the meeting report (agenda + schedule + per-document statuses)
  by composing this skill's commands with `officecli-docx`
