# assets/

Two files belong here. Neither is committed — they're working artifacts
for the local skill install, not project source.

| File | Status | Purpose |
|---|---|---|
| `meeting-report.docx` | TODO | The Word template the agent fills. Canonical source: ETSI secretariat / chair's institute / your own institute. When the canonical changes, refresh this copy and re-validate the structure against `references/report-structure.md`. |
| `example-report.docx` | provided | A real prior STQ meeting report (STQ#82, June 2026, TDoc STQ(26)082003r1) — ground truth for the status vocabulary, schedule matrix, and section anatomy. Used by `references/*.md`. |

Until both land, the skill still works end-to-end with placeholders:

- `meeting-report.docx` is loaded by `officecli-docx` only — if missing,
  the render phase fails. Drop a minimal template (any .docx with
  placeholders for agenda / schedule / decisions) to get going.
- `example-report.docx` is read by humans (to fill the two TODO reference
  files); the agent does not need it at runtime. The current copy is the
  ground truth for `status-vocabulary.md`, `report-structure.md`, and
  `schedule-table.md`.
