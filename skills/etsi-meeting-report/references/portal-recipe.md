# Portal recipe — exact command sequence per phase

This reference composes `etsi-portal-tool` commands (CLI + MCP) into the
meeting-report workflow. It does **not** duplicate the `etsi-portal-tool`
skill's command reference — for full option/flag docs, go there.

## Phase 1 — Prepare

Goal: download every TDoc for the meeting, fetch the previous report as a
structural baseline, and list open work items.

### 1a. Confirm meeting + committee

```bash
# CLI
etsi-portal-tool meetings list --tc STQ --all
etsi-portal-tool meetings get 82821 --tc STQ
```

```text
# MCP
etsi_meetings_list { tbids: [275], include_past: true }
etsi_meeting_get { meeting_id: 82821, tbid: 275 }
```

### 1b. Bulk-download all TDocs for the meeting

The CLI extracts ZIPs in place (the `--extract` flag):

```bash
etsi-portal-tool download meeting -m 82821 -t stq -o ./stq82 --extract
```

There is no MCP equivalent yet — call the CLI for this step.

### 1c. Fetch the previous report (baseline)

If you don't already have a prior report for this TC, find + download it:

```bash
etsi-portal-tool documents list -m <previous_meeting_id> -t stq --search "report"
etsi-portal-tool documents download <uid> -m <previous_meeting_id>
```

Drop it into `assets/example-report.docx` so future invocations can use it
as ground truth.

### 1d. Work items (committee-level agenda)

```bash
etsi-portal-tool workitems list --tc STQ
```

No MCP equivalent yet.

## Phase 2 — Draft

No portal calls. This is reasoning over the downloaded TDocs, the prior
report, and the chair's input. Build:

- agenda order (from the work-items list + chair)
- time-slot assignments (per `references/schedule-table.md`)
- per-TDoc status (per `references/status-vocabulary.md`)

## Phase 3 — Render (Word)

Hand off to the `officecli-docx` skill. Open the template, fill the agenda
block, the schedule matrix, and the decisions table, save.

## Phase 4 — Publish

### 4a. Create the Meeting-Report TDoc (type 2)

```bash
etsi-portal-tool tdoc create \
  --meeting 82821 --tbid 275 --type 2 \
  --title "STQ#82 Meeting Report" \
  --source "$ETSI_SOURCE" \
  --contact "$ETSI_CONTACT" \
  --abstract "Report of STQ#82 (Sophia-Antipolis, 22–24 June 2026)" \
  --for decision
```

There is no MCP equivalent for `tdoc create` — call the CLI.

### 4b. Upload the report file

```bash
etsi-portal-tool tdoc upload <new_tdoc_id> ./stq82-report.docx
```

CLI only.

### 4c. (Alternative) edit an existing report TDoc in place

```bash
etsi-portal-tool tdoc edit <tdoc_id> --title "Updated title" --abstract "…"
etsi-portal-tool tdoc upload <tdoc_id> ./stq82-report-v2.docx
```

## Phase 5 — Conduct / revise

During the meeting, the chair updates statuses (Noted / Agreed / Postponed /
…) as each document is handled. The agent:

1. Re-renders the report with the updated decisions table
   (`officecli-docx`).
2. If the chair wants the revised report visible on the portal before the
   end of the meeting, re-uploads (`tdoc upload`).

After the meeting, the final report replaces the working copy on the portal.

## Cross-cutting commands

| Concern | CLI | MCP |
|---|---|---|
| Check session | `etsi-portal-tool auth status` | `etsi_auth_status` |
| Refresh session | `etsi-portal-tool auth login --vault` (or `--browser`, `--cookies`) | — |
| Who am I (for source/contact) | `etsi-portal-tool register whoami` | `etsi_whoami` |
| Diagnose | `etsi-portal-tool diagnose` | — |

## Sequencing rules

- **Always download first.** Phases 3+ depend on the local TDocs from
  phase 1b. Do not start phase 2 with placeholder data.
- **Confirm session before phase 4.** `etsi-portal-tool auth status` —
  if expired, refresh before any `tdoc create` / `upload`.
- **Test on past meetings.** End-to-end workflow testing targets a past
  meeting only — live meeting writes are side effects on the portal.
