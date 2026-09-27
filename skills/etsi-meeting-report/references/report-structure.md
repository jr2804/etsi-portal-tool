# Report structure — TODO

> **TODO: verify against `assets/example-report.docx`.**
>
> This file ships as a stub because the ground-truth artifact (a real prior
> ETSI meeting report) has not been provided yet. See bd issue `etsi-5xo`
> (comment "Verified ground truth + design refinements") for context.

## What this reference will contain

Once `assets/example-report.docx` is available, this file will lock down the
**anatomy** of an ETSI meeting report:

1. **Section order** (top-level headings, in the order they appear).
   Working hypothesis to verify:

   1. Meeting metadata (TC, location, dates, chair, vice-chair, secretary)
   2. Agenda (numbered list of agenda items)
   3. Meeting schedule (the time × rooms matrix from
      `references/schedule-table.md`)
   4. Decisions (TDoc UID → status table; vocabulary from
      `references/status-vocabulary.md`)
   5. Actions (who does what by when)
   6. AOB (any other business)
   7. Annexes (attendees list, contribution list, …)

2. **Per-block structure** — for each section above:

   - heading style and level
   - table layout (column headers, formatting)
   - cross-references to other blocks (e.g. "see §X.Y" in the agenda
     pointing at the corresponding TDoc row in the decisions table)

3. **Required boilerplate** — meeting metadata fields the template must
   carry (location, dates, chair's name, etc.) and where each comes from
   (CLI / config / chair's input).

## How to fill it (one-time procedure)

1. Drop a real prior report at `assets/example-report.docx`.
2. Inspect its heading hierarchy and tables with `officecli-docx`:

   ```bash
   officecli open assets/example-report.docx
   officecli query assets/example-report.docx "heading"
   officecli query assets/example-report.docx "table"
   ```

3. From the heading order, lock the section sequence.
4. For each top-level section, capture the heading level + table layout.
5. Lock the boilerplate field list.
6. Update `SKILL.md` pointers and the DoD checklist on `etsi-5xo`.
7. Commit.

Until then, the skill treats the report as a flexible Word document and
follows whatever structure the template (`assets/meeting-report.docx`)
already has — without claiming it's the ETSI standard.
