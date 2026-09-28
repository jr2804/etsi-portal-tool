# assets/

Two files belong here.

| File | Status | Purpose |
|---|---|---|
| `meeting-report.docx` | **committed** | A minimal Word template the agent fills. Generated from the verified 9-section anatomy in `references/report-structure.md` (title block · schedule placeholder · per-TDoc decisions · WI status key · WI tracking table · 8 wrap-up sub-sections · closure). Edit freely — the agent will read whatever shape you give it. |
| `example-report.docx` | untracked | A real prior STQ meeting report (STQ#82, June 2026, TDoc STQ(26)082003r1) — ground truth for the status vocabulary, schedule matrix, and section anatomy. Used by `references/*.md`. Not committed because the original lives on `docbox.etsi.org` behind auth; this copy is a local working reference. |

Until both land, the skill still works end-to-end with placeholders:

- `meeting-report.docx` is loaded by `officecli-docx` only. If missing, the
  render phase fails. The committed copy above is a minimal starting
  point — replace it with your institute's canonical template.
- `example-report.docx` is read by humans (to fill the two TODO reference
  files); the agent does not need it at runtime. The current copy is the
  ground truth for `status-vocabulary.md`, `report-structure.md`, and
  `schedule-table.md`.
