---
title: Standards and drafts
description: Search the ETSI standards catalogue, look up work items and fetch a work item's member-only Word source.
---

## Standards and drafts

This guide covers the three things a rapporteur or delegate needs around a
deliverable: finding it in the standards catalogue, reading its work item,
and fetching the editable Word source ("the draft") behind it.

| You want to… | Use | Login |
| ------------ | --- | ----- |
| find a published TS/EN/… or a draft on approval | [`standards search`](#searching-the-catalogue) | no |
| narrow the search to one technical body | [`standards bodies`](#technical-bodies) | no |
| read a work item's scope, rapporteur, dates | [`workitems show`](#work-items) | no |
| list a committee's work items | `workitems list --tc <code>` | yes |
| download the Word source of a work item | [`standards draft`](#word-sources) | yes |

All three surfaces share one portal service: the CLI commands below, the MCP
tools `etsi_standards_search`, `etsi_standards_bodies`, `etsi_workitem_show`,
`etsi_workitems` and `etsi_workitem_draft` ([MCP
integration](mcp.md#the-tool-surface)), and the **Standards** page of the web
GUI (see [Local web GUI as an alternative](mcp.md#local-web-gui-as-an-alternative)).

### Searching the catalogue

`standards search` queries the catalogue behind
[etsi.org/standards](https://www.etsi.org/standards): every published ETSI
deliverable and every draft on approval. The server matches the query against
the title and the ETSI number.

```bash
etsi-portal-tool standards search eCall
etsi-portal-tool standards search "mobile edge computing" --tc 512 --type GR
etsi-portal-tool standards search 103683 --json
etsi-portal-tool standards search emergency --type EN --status on-approval
```

```text
┌──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────┐
| Deliverable                        | Status     | Body                   | Title                                                         | WI reference   | WKI-ID |
| ETSI TS 103 683 V2.1.1 (2023-02)   | Published  | Mobile Standards Group | Mobile Standards Group (MSG); Testing; Next Generation eCall… | RTS/MSG-001132 | 63498  |
| ETSI TS 103 428 V1.2.2 (2021-04)   | Published  | Mobile Standards Group | Mobile Standards Group (MSG); eCall HLAP Interoperability Te… | RTS/MSG-001131 | 62507  |
| ETSI TR 103 140 V1.1.1 (2014-04)   | Published  | Mobile Standards Group | eCall for VoIP                                                  | DTR/MSG-00eCall03 | 39297 |
└──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────┘
INFO: 14 of 14 match(es) for "eCall" (page 1 of 1).
```

(three of the fourteen rows, cut to the page width). Without `--tc` the same
query hits every body: `50 of 102 match(es) … (page 1 of 3)`.

```text

| Flag | Effect |
| ---- | ------ |
| `--tc, -t` | One technical body: a numeric TBID or a name such as `MSG` (see [below](#technical-bodies)). |
| `--type` | Deliverable type code: `TS`, `TR`, `EN`, `EG`, `ES`, `GS`, `GR`, … |
| `--status` | Comma-separated subset of `published`, `on-approval`, `withdrawn`, `historical`. Default: all. |
| `--current` | Only the rows the server marks as the current version. |
| `--page` | Result page; the server returns 50 rows per page. |
| `--limit` | Show at most N rows of the page (default 50, `0` = all). |
| `--json` | Full records, including the PDF, archive and Word-source URLs. |

Each row carries the **WKI-ID** of the work item that produced the
deliverable. Keep it: it is the key to the Word source. `new_versions` lists
the WKI-IDs of the work items that superseded this one.

`--json` returns everything the catalogue knows about a row:

```json
{
  "wki_id": "63498",
  "deliverable": "ETSI TS 103 683 V2.1.1 (2023-02)",
  "reference": "RTS/MSG-001132",
  "body": "Mobile Standards Group",
  "type": "TS",
  "status": "Published",
  "current": false,
  "new_versions": "75081,",
  "keywords": "ecall,INTEROPERABILITY,TESTING",
  "pdf_url": "https://www.etsi.org/deliver/etsi_ts/103600_103699/103683/02.01.01_60/ts_103683v020101p.pdf",
  "archive_url": "https://www.etsi.org/deliver/etsi_ts/103600_103699/103683/02.01.01_60/ts_103683v020101p0.zip",
  "word_url": "https://portal.etsi.org/webapp/workprogram/LogonRedirection.asp?wki_id=63498"
}
```

`pdf_url` and `archive_url` are public: the published PDF and its source
bundle can be fetched with any HTTP client. `word_url` is the member-only
editable source described below.

!!! note "Draft on approval"
    A draft EN or EG out for approval is in the catalogue with the status
    *On approval*; its public PDF is in `pdf_url`. This is not the member
    Word source — the next section is about that.

### Technical bodies

`--tc` takes a numeric TBID or a name. A name is resolved against the
catalogue's own vocabulary, and an ambiguous name is an error rather than a
guess:

```bash
etsi-portal-tool standards bodies mobile      # names containing "mobile" (case-insensitive)
etsi-portal-tool standards bodies msg
```

```text
┌──────┬────────────────────────────────────────────────────────────────────┐
│ TBID │ Name                                                                │
│ 678  │ ERM GSMOBA - ERM/MSG Joint group on GSM onboard aircraft            │
│ 544  │ ERM TFES - Task Force for ERM and MSG for Harmonized Standards for… │
│ 520  │ MSG - Mobile Standards Group                                        │
│ 893  │ MSG EVAL - Evaluation                                               │
│ 541  │ MSG GSM - Working Group for GSM                                     │
│ 527  │ MSG TFES - Task Force for European Standards for IMT-2000           │
└──────┴────────────────────────────────────────────────────────────────────┘
```

`--tc msg` resolves to the one body whose name *starts* with the code — 520 —
rather than failing on the six bodies that merely contain it:

```text
INFO: Body "MSG - Mobile Standards Group" is 520.
```

### Work items

A deliverable is produced by a work item. `workitems show` reads the work
item's report page — scope, keywords, rapporteur, technical officer, creation
date, supporting organisations. No login required.

```bash
etsi-portal-tool workitems show 63498
etsi-portal-tool workitems list --tc STQ          # the committee's register (login)
```

```text
# Work item RTS/MSG-001132

| Field                    | Value                                                                    |
| Reference                | RTS/MSG-001132                                                           |
| Status                   | Publication (2023-02-20)                                                 |
| Creation date            | 2021-07-14                                                               |
| Rapporteur               | Bostjan Pintar                                                           |
| Technical officer        | Guillermo Vietti                                                        |
| Title                    | Mobile Standards Group (MSG); Testing; Next Generation eCall High Leve… |
| Scope                    | Enhancement of NG eCall interoperability test specification covers up… |
| Supporting organisations | Iskratel d.o.o. Ltd; CETECOM GmbH; FSCOM; Sintesio; Foundation          |
| Keywords                 | ecall; INTEROPERABILITY; TESTING                                         |
```

### Word sources

The editable Word source of a work item sits behind the ETSI portal login:
members, National Standards Organisations, STF members, rapporteurs and ETSI
staff. Fetch it with `standards draft` (or the equivalent `workitems draft`),
using the WKI-ID from a search:

```bash
etsi-portal-tool standards draft 63498                      # into the current directory
etsi-portal-tool standards draft 63498 --out ./drafts       # elsewhere
etsi-portal-tool standards draft 63498 --overwrite          # fetch again
etsi-portal-tool standards draft 63498 --json               # {"wki_id":…,"path":…,"bytes":…}
```

On success the command prints the saved path and the file size as JSON (or a
`SUCCESS:` line without `--json`). The file name comes from the portal (for
example `ts_103683v020101a.docx`); an existing file with that name is kept
unless `--overwrite` is set.

!!! warning "The session must be valid"
    An expired session surfaces as a login-redirect error: run
    `etsi-portal-tool auth login` and retry ([Authentication and
    profiles](authentication.md)).

In the web GUI the **Draft** link of a search result streams the same file
to the browser.

### Not covered yet

- Downloading the public PDF or archive of a catalogue row through the tool
  (use `pdf_url` / `archive_url` for now).
- Pre-vote drafts of a TS/ES that are not yet on approval.

### What's next

- [MCP integration](mcp.md) — the same operations as typed tools for an agent.
- [Working with TDocs](tdocs.md) — meeting contributions, a different
  document lifecycle from deliverable drafts.
- [Troubleshooting](troubleshooting.md) — login and session failures.
