# Status vocabulary — TODO

> **TODO: verify against `assets/example-report.docx`.**
>
> This file ships as a stub because the ground-truth artifact (a real prior
> ETSI meeting report) has not been provided yet. See bd issue `etsi-5xo`
> (comment "Verified ground truth + design refinements") for context.

## What this reference will contain

Once `assets/example-report.docx` is available, this file will lock down:

1. The **authoritative list** of statuses ETSI uses for per-document
   outcomes in a meeting report. Working list to verify against the real
   artifact:

   - Noted
   - Agreed
   - Postponed
   - Revised
   - (plus any committee-specific additions, e.g. Withdrawn, Approved,
     Liaised-out, …)

2. **Decision rules per status** — when to use which:

   - Noted: document presented, no decision required.
   - Agreed: document accepted as-is (or with the changes discussed).
   - Postponed: decision deferred to a later meeting.
   - Revised: document to be revised and re-submitted.
   - …

3. **Where the status column lives** in the report — the decisions table
   that pairs TDoc UID → status. (Confirmed structurally: a separate table
   from the schedule; cross-reference `references/report-structure.md`.)

## How to fill it (one-time procedure)

1. Drop a real prior report at `assets/example-report.docx`.
2. Inspect its tables with `officecli-docx`:

   ```bash
   officecli open assets/example-report.docx
   officecli query assets/example-report.docx "table"
   ```

3. For each table that looks like a decisions table, extract its columns
   and enumerate every distinct value in the status column.
4. Lock the canonical list in this file.
5. Update the SKILL.md pointers and the DoD checklist on `etsi-5xo`.
6. Commit.

Until then, this file is a placeholder — the skill still works, but the
status vocabulary is whatever the chair supplies inline.
