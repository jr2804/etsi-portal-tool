---
name: etsi-meeting-report
description: >-
  Prepare, conduct and document ETSI technical-committee meetings — draft the
  meeting report containing the agenda, a graphical time-slot schedule of
  documents, and per-document status assignments (Noted / Agreed / Postponed /
  Revised / …). Drives `etsi-portal-tool` for meeting and document access plus
  TDoc upload, and `officecli-docx` for the Word template. Use this skill
  whenever the user asks to draft, build, revise or update an ETSI meeting
  report, agenda or schedule; when a chair, vice-chair or technical officer
  needs a meeting prepared or a report produced; when assigning statuses to
  documents handled in a meeting; or whenever working with an ETSI TC meeting
  (past or upcoming) and a Word deliverable is the goal.
compatibility: requires etsi-portal-tool skill (CLI + portal session for writes) and officecli-docx skill, plus assets/meeting-report.docx template. Reads work without a portal session; tdoc create / upload need one.
---

# etsi-meeting-report

Workflow for an ETSI TC meeting: prepare the artifacts, draft the report,
render it in Word, publish, and update through the meeting.

The flagship deliverable is the **meeting report** — a Word document
containing the agenda, a graphical time-slot schedule mapping documents to
slots, and per-document status assignments (Noted / Agreed / Postponed /
Revised / …).

## Workflow (5 phases)

| # | Phase | Actions (summary) | Reference |
|---|---|---|---|
| 1 | Prepare | Pull the meeting, download all TDocs, fetch the previous report as structural baseline, list open work items | `references/portal-recipe.md` |
| 2 | Draft | Build the agenda order; map each TDoc → time slot; assign a status per TDoc | `references/schedule-table.md`, `references/status-vocabulary.md`, `references/report-structure.md` |
| 3 | Render | Read `assets/meeting-report.docx`, fill agenda + schedule matrix + status column, save `.docx` | `officecli-docx` skill |
| 4 | Publish | Create a TDoc of type 2 (Meeting Report) → upload, or edit the existing report TDoc | `references/portal-recipe.md` |
| 5 | Conduct / revise | Update schedule + statuses from the chair during the meeting; re-render and re-upload after | `officecli-docx` + `etsi-portal-tool` |

## MCP vs CLI (current capability)

The portal `etsi-portal-tool` exposes both a CLI and an MCP stdio server. Use
MCP where the tool exists; fall back to the CLI otherwise.

| Step | MCP tool | CLI |
|---|---|---|
| Meeting list | `etsi_meetings_list` | `meetings list --tc <tc>` |
| Meeting detail | `etsi_meeting_get` | `meetings get <id> --tc <tc>` |
| TDoc list / get | `etsi_tdoc_list`, `etsi_tdoc_get` | `documents list -m <id> -t <tc>`, `documents get <uid>` |
| Work items | — | `workitems list --tc <tc>` |
| Auth / whoami | `etsi_auth_status`, `etsi_whoami` | `auth status`, `register whoami` |
| Bulk download (all TDocs for a meeting) | — | `download meeting -m <id> -t <tc> --extract` |
| Single TDoc download | — | `documents download <uid> -m <id>` |
| TDoc create / upload / edit | — | `tdoc create …`, `tdoc upload <id> <file>`, `tdoc edit …` |

> **MCP coverage gap:** current MCP v0.1 is read-only — downloads and all
> TDoc writes are CLI-only. Treat MCP as the read path; fall through to the
> CLI for everything that mutates the portal.

## Pitfalls

- **Live meeting side effects.** `tdoc create` and `tdoc upload` write real
  contributions on `portal.etsi.org`. End-to-end testing of this skill MUST
  target a past meeting; do not exercise the full workflow against an
  upcoming meeting.
- **Schedule ≠ statuses.** The schedule table is the *plan* (which document
  goes into which slot). Document statuses (Noted / Agreed / Postponed /
  Revised) are *outcomes* recorded in the meeting report. They live in
  different tables in the Word document — do not mix them.
- **Session expiry.** The ETSI portal session expires after some hours.
  Re-run `auth login --vault` (or `--cookies`) if phase 4 starts failing.
  The rate limiter on EOL login is IP-bound — use `--browser` (Camoufox)
  or `--cookies` to bypass.
- **Per-committee status sets.** Real committees sometimes add custom
  statuses beyond the default vocabulary. Treat the global table as a
  baseline and verify against a real prior report per committee; see
  `references/status-vocabulary.md`.
- **One template, not many.** The skill stores a single copy of the report
  template. When the canonical changes, refresh `assets/meeting-report.docx`
  and re-validate the structure against `references/report-structure.md`.

## Pointers

- `references/schedule-table.md` — the graphical schedule layout (time ×
  rooms matrix), how to render it in Word via `officecli-docx`.
- `references/status-vocabulary.md` — the per-document outcome vocabulary
  used in the report. **TODO: verify against `assets/example-report.docx`.**
- `references/report-structure.md` — the report's section order and the
  anatomy of each block (agenda, schedule table, decisions table, AOB).
  **TODO: verify against `assets/example-report.docx`.**
- `references/portal-recipe.md` — the precise portal command sequence per
  phase, MCP/CLI mapping, and pitfalls. References (does not duplicate) the
  `etsi-portal-tool` skill for full CLI reference.
- `assets/meeting-report.docx` — the Word template the agent fills.
- `assets/example-report.docx` — a real prior report = ground truth for the
  status vocabulary and section order. **TODO: provide.**
- Related skills: `etsi-portal-tool` (CLI / MCP command reference),
  `officecli-docx` (Word I/O mechanics), `etsi-drafting` (deliverable
  conventions), `etsi-basics` (organisation / deliverable types).
