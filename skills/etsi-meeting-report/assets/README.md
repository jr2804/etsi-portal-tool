# assets/

Two real `.docx` files are expected here. Both are **TODO** until provided.

| File | Status | Purpose |
|---|---|---|
| `meeting-report.docx` | TODO | The Word template the agent fills. Canonical source: ETSI secretariat / chair's institute / your own institute. When the canonical changes, refresh this copy and re-validate the structure against `references/report-structure.md`. |
| `example-report.docx` | TODO | A real prior ETSI meeting report = **ground truth** for the status vocabulary and the report section order. Drop one in here to unblock `references/status-vocabulary.md` and `references/report-structure.md` (see bd issue `etsi-5xo`). |

Until both land, the skill still works end-to-end with placeholders:

- `meeting-report.docx` is loaded by `officecli-docx` only — if missing,
  the render phase fails. Drop a minimal template (any .docx with
  placeholders for agenda / schedule / decisions) to get going.
- `example-report.docx` is read by humans (to fill the two TODO reference
  files); the agent does not need it at runtime.

Neither file is committed binary content here until you supply them.
