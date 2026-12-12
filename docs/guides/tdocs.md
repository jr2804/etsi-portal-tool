---
title: Working with TDocs
---

## Working with TDocs

`tdoc create`, `tdoc edit`, `tdoc upload` and `tdoc revise` are thin Go wrappers
over the portal's ASPX form posts. They fetch the form, override the fields
you pass, and submit. There is no client-side shortcut — the portal
validates the form server-side, and the tool simply translates the
result.

### Identity: source and contact

Every new TDoc needs a **source organisation** and a **main contact**.
Neither has a built-in default — the tool refuses to attribute a
contribution to the wrong person. The resolution is the same for the
CLI and the MCP server:

| Priority | Source | Example |
|----------|--------|---------|
| 1 | Flag | `--source "<your-org>"` / `--contact "<your-name>"` |
| 2 | Environment | `ETSI_SOURCE` / `ETSI_CONTACT` |
| 3 | Settings file | `config.json` keys `source` / `contact` |

The resolution helper is `config.ResolveTDocIdentity(profile, flagSource,
flagContact)`. If none of the three sources is set, the command errors
out before touching the portal.

```bash
# Per-call, on the command line
etsi-portal-tool tdoc create --meeting 82821 --tbid 275 --type 7 \
  --title "My New Draft" --source "<your-org>" --contact "<your-name>"

# Per-environment, for a shell session
export ETSI_SOURCE="<your-org>"
export ETSI_CONTACT="<your-name>"

# Per-profile, persistent (recommended for agents)
cat > ~/.config/etsi-portal-tool/<profile>/config.json <<'EOF'
{ "source": "<your-org>", "contact": "<your-name>" }
EOF
```

### Creating a TDoc

```bash
etsi-portal-tool tdoc create \
  --meeting 82821 --tbid 275 --type 7 \
  --title "My New Draft" \
  --source "<your-org>" \
  --contact "<your-name>" \
  --abstract "Description of the contribution" \
  --for rbForDiscussion
```

Required flags:

- `--meeting` — numeric MeetingID (`meetings list --tc STQ` to find it)
- `--tbid` — committee TBID
- `--type` — contribution type (see below)
- `--title` — document title
- `--source` and `--contact` — unless the env or `config.json` provide
  them

Common optional flags:

- `--abstract` — description / abstract shown on the portal
- `--for` — one of `rbForDecision`, `rbForDiscussion`,
  `rbForInformation` (default: `rbForDiscussion`)
- `--source-type` — source type code (rare; defaults to a safe value)
- `--long-name` — long file name (auto-generated from the title if
  empty)

#### Contribution types

| Code | Meaning |
|------|---------|
| 1 | Meeting Agenda |
| 2 | Meeting Report |
| 4 | Change Request |
| 5 | Liaison Statement IN |
| 6 | Liaison Statement OUT |
| 7 | New Draft |
| 8 | New WI Proposal / Description |
| 9 | Other Contribution (default) |
| 10 | Board Contribution (Test) |

The committee and meeting names embedded in the form are derived from
the registry (not hardcoded): `CommitteeName(tbid)` for the community
name and a `Meetings.svc/GetMeeting` lookup for the meeting title. A
missing or wrong `tbid` no longer silently defaults to STQ.

### Editing a TDoc

```bash
etsi-portal-tool tdoc edit 339463 --title "Updated Title"
etsi-portal-tool tdoc edit 339463 --abstract "New abstract text"
etsi-portal-tool tdoc edit 339463 --status "Noted"
etsi-portal-tool tdoc edit 339463 --title "New" --abstract "Updated"
```

Only the fields you pass change. Omitted fields stay as-is. The tool
fetches the current form, merges your overrides, and submits. `tdoc
edit` requires at least one field to change.

### Uploading a file

```bash
etsi-portal-tool tdoc upload 339463 /path/to/document.docx
```

The file must exist on disk at the path you provide. The upload uses
multipart/form-data via the Telerik RadAsyncUpload control the portal
exposes. The committee scope (TBID) is read from the contribution's
form (`hidddlCommitte`) — the upload form is per-committee, so the
tool fails closed rather than route to the wrong scope if the field
is missing or non-numeric.

### Revising a TDoc (republishing a document)

The portal will not re-point a contribution that already carries a payload at a
corrected file. The way through is a **revision**: a child contribution (`r1`,
`r2`, …) that starts with no payload, which you then publish into.

```bash
# 1. Create the child revision — two GETs and one save, no file involved
etsi-portal-tool tdoc revise 345607
# -> Created revision STQ(26)083013r1 (contribution 345922)

# 2. Publish the corrected file into the revision
etsi-portal-tool tdoc upload 345922 /path/to/corrected.docx
```

The command prints the child's numeric id and `rN` UID, which is what the upload
needs: the revision is a *different contribution*, not a new version of the same
id. `tdoc revise <id> --json` returns `previous_contribution_id`, `previous_uid`,
`contribution_id`, `uid` — plus `warning`, see below.

The MCP equivalent is `etsi_tdoc_revise`.

### The ended-meeting advisory

A revision is a write, and the portal lists it as recent activity on the
document, so `tdoc revise` warns — **it never blocks, and never changes the exit
code** — when the target's meeting has already ended. The warning says which side
of the project's window the target is on:

```text
# inside the window
Warning: the meeting ended 5 days ago; an agreed revision/addition within 2-3 weeks
is acceptable — the project rule is .agents/POLICIES.md → Boundaries

# outside it
Warning: the meeting ended 59 days ago: the project rule (.agents/POLICIES.md →
Boundaries) is not to touch old documents without explicit authorization for this change
```

The rule (`.agents/POLICIES.md` → Boundaries) is that adding to an ended meeting's
documents is agreed only **within 2-3 weeks** of the meeting, and needs explicit
authorization for the change beyond that. The tool compares against the outward
bound, 21 days, and says so plainly when it cannot establish the meeting's age at
all — it never guesses and never fails the revision. The warning goes to stderr,
so `--json` output stays machine-readable.

### Showing a TDoc

```bash
etsi-portal-tool tdoc show 339463
etsi-portal-tool tdoc show 339463 --json
```

Read-only. Useful for verifying state before an edit, or for
double-checking the contribution ID after a `tdoc create`.

### Finding a TDoc

`documents list --search` only filters inside one meeting. To find a
contribution anywhere, use the portal's own search — it matches the UID and
the title, case-insensitively, over each committee's whole history:

```bash
etsi-portal-tool documents search agenda
etsi-portal-tool documents search "eCall" --tc stq,erm     # two committees only
etsi-portal-tool documents search S4-260123 --limit 5 --json
```

Without `--tc` every top-level committee is searched in parallel, so a broad
term takes a few seconds and returns a lot; `--limit` (default 50, `0` = all)
caps the table. Each row carries the committee, which a meeting-scoped listing
does not need. No login required. The same search is the MCP tool
`etsi_documents_search` and the **Search** page of the web GUI.

### Reserved TDocs and no-payload entries

A "Reserved" entry is a TDoc that exists on the contribution list
(typically a Reserved report) but has no actual document behind it.
It cannot be uploaded to, edited, or downloaded — there is no payload
slot. The bulk download path skips it (see the
[Downloads guide](downloads.md)). The CLI `tdoc show` still works for
Reserved entries: it returns whatever fields the portal serves.

### Write-permission reality

There is **no client-side write-permission pre-check** in the
`tdoc create`, `tdoc edit` or `tdoc upload` commands. The portal
exposes only account-scoped capability tokens (a token that says
"this account may create meetings" does not, on its own, entitle the
account to upload to a specific meeting), so the tool submits the
form and the portal decides.

The symptom of insufficient permission is the portal's normal
submission failure: an HTTP error from the form post, with the
portal's error page in the body. The tool surfaces the HTTP status
and a snippet of the response, exactly as it does for any portal
submission error. To check ahead of time, use
`etsi-portal-tool register permissions <meeting-id>` (also available
as the MCP tool `etsi_permissions`) to see what the portal
would report — but treat it as advisory, not as a guarantee.

### What TDocs are not

The `tdoc` commands are for the ETSI portal's contribution form
("TDoc" in ETSI parlance). They are not for:

- **Work items** — use `etsi-portal-tool workitems list --tc <tbid>`
  (the MCP `etsi_workitems` tool) for the committee's work-item
  register.
- **Deliverable drafts** — ETSI drafts (`ETSI EN/TS/TR/ES/GS`) are a
  separate document lifecycle with their own procedures (the
  `etsi-drafting` and `etsi-directives` skills cover them). To find one in
  the standards catalogue or to fetch its Word source, see
  [Standards and drafts](standards.md).

### What's next

- [Meeting reports](meeting-reports.md) — the meeting-prep workflow
  that uses `tdoc show` to verify the latest contribution state.
- [MCP integration](mcp.md) — the equivalent `etsi_tdoc_create`,
  `etsi_tdoc_edit`, `etsi_tdoc_upload` and `etsi_tdoc_revise` tools.
- [Architecture: Portal protocol](../architecture/portal-protocol.md)
  (background on the form fields and the contribution lifecycle).
- [Troubleshooting](troubleshooting.md) for identity-resolution
  failures and the portal submission error pattern.
