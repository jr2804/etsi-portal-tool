# assets/

| File | Purpose |
|---|---|
| `schedule-config.example.ps1` | Config template for the schedule grid (legacy PowerShell path): manifest path, UID prefix, heading and caption, topics, slot rows, topic per cell, document cells, merges, legend note. |
| `stq83-schedule.ps1` | Worked example of the schedule config (meeting 84544). Its `Doc` path assumes the file sits in `scripts/`, next to the report. |
| `agenda-template.md` | Lead-document skeleton (for reference; the Python `lead` command now generates new lead documents). |
| `meeting-report.docx` | Generic Word template (title block, admin boilerplate, per-TDoc block shape, WI tables, wrap-up sub-labels). Use as a checklist of required content. |
| `example-report.docx` | An anonymised prior report — section order, schedule and vocabulary are the original structure, but every personal name, organisation and document metadata value is synthetic. A real report must stay local and untracked. |

The Python pipeline (agenda body, lead document, round trip) lives in `tools/`, see
`references/python-pipeline.md`. The agenda builder in PowerShell has been removed.

Issues convention (`docs/<tc><nn>/issues.md`): see `references/issues-and-data-conflicts.md`.
Chair data for a meeting: `docs/<tc><nn>/meeting.toml` (see the python pipeline reference).

## Regenerating the schedule (PowerShell, until ported)

1. Copy `schedule-config.example.ps1` to `scripts/<tc><nn>-schedule.ps1`, and fill it in.
2. Run `powershell -ExecutionPolicy Bypass -File scripts/build-schedule.ps1 -Config scripts/<config>.ps1`.
3. Check the summary (`failed=0`, `rolledBack=False`), render the pages, update the lead document.

All configs must be saved as UTF-8 **with BOM** (they contain dashes). The builder refuses a config without one.
