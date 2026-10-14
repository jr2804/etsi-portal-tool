# Python pipeline for the agenda body and the lead document

Scope: the agenda body (sections 1.2 to 4.4) and the lead document. The schedule grid is
still built by PowerShell (`scripts/build-schedule.ps1`, officecli) until it is ported to
python-docx.

## Layout

The pipeline is part of the skill folder (`.agents/skills/etsi-meeting-report/tools/`),
which is not committed in the Meeting repository.

```text
tools/
  pyproject.toml          uv project: docxtpl, python-docx, jinja2
  build_template.py       builds templates/agenda.docx from a report (one-off; re-run when the template changes)
  meeting_report/
    cli.py                commands: roundtrip, render, crawl, lead
    model.py              chair data + portal rows -> render context; work-item normalisation
    render.py             docxtpl render; body comparison (roundtrip)
    lead.py               Jinja2 lead document; refuses to overwrite an existing file
  templates/
    agenda.docx           tagged agenda body; head (cover, schedule, IPR) kept from the STQ#83 report
    lead.md.j2            lead document template (new meetings)
  spike/spike_docxtpl.py  the docxtpl spike (kept as a reference test)
  var/                    git-ignored: crawled output, scratch renders, round-trip files
```

## Chair data (committed with the meeting)

`docs/<tc><nn>/meeting.toml`: meeting IDs and profile, placeholders, agenda, LS OUT, officials and
plugtest text, the LS IN documents (`[[ls.docs]]`, section 1.4), the topics with their documents
(UID, title, chair summary; section 2), work-item title and note overrides, wrap-up text and future
meetings. The file contains no crawled data.

## Commands (run from `tools/`)

```powershell
uv sync
uv run python -m meeting_report crawl --meeting <meeting.toml>                      # raw + normalised -> var/
uv run python -m meeting_report roundtrip --meeting <meeting.toml> --reference <report.docx>
uv run python -m meeting_report render --meeting <meeting.toml> --out <scratch.docx>
uv run python -m meeting_report lead --meeting <meeting.toml> --out <file.md>      # refuses if the file exists
```

`--workitems <file>` reads the work-item table from a saved `workitems list` output instead of
calling the portal (useful for a repeatable round trip).

## Rules

- **The live report and the lead document are not regenerated.** Render to a scratch file,
  compare, and then patch the live file deliberately.
- **Round trip before patch.** `roundtrip` compares the body from "Approval of agenda" to the
  end (paragraph style and text, table cells). Every difference is listed and explained before
  anything is changed.
- **Portal data is read at run time.** Work items come from `workitems list`; document titles
  for checks come from the cache manifest. Raw output stays in `tools/var/`.
- **Tabs:** the template holds real tab elements (python-docx writes them). docxtpl inserts
  tag values as plain text, so tabs belong in the template, not in the values.
- **Source:** the official portal source per TDoc, from `documents list --json`. The chair's
  source text is only a fallback; every difference is reported (issues file, C8).
- **Styles:** body text in Normal (no direct font); TDoc title lines in Header; the key lines
  Source, Presenter, Summary and Outcome in EX, each with a tab after the key.
- **Work-item titles:** the portal list truncates long titles. Full titles come from the
  work-item page; until `--json` is released, use `[wi_titles]` in `meeting.toml`.

## docxtpl spike (docxtpl 0.20.2, python-docx 1.2.0)

Passed (`spike/spike_docxtpl.py`):

- a tag split over three runs with different formatting;
- paragraph loops `{%p for %}` with a paragraph style, and nested loops (topics, documents);
- table-row loops `{%tr for %}` where the tag rows are removed and cell paragraph styles stay;
- optional blocks `{%p if %}`;
- a hyperlink created in a loop with `RichText` and `build_url_id`, with the link text inside
  `w:hyperlink`.

Not yet tested: a template saved by Word itself. Word splits runs at revision boundaries. To
test it, retype one tag in `templates/agenda.docx` in Word, save, and run `roundtrip`.

Verification caveat: python-docx `paragraph.text` does not show hyperlink text, so check
hyperlinks in the XML.

## Milestone 1 result (STQ#83)

The agenda body round-trips with 8 differing lines, all intended:

- two work-item lines: the DTR/STQ-00243m title is the full title again (it was truncated
  since v9; flagged as unverified against WKI 70026);
- six future-meeting lines: a tab replaces the colon.

The live report has not been changed.

## Known limitations

- The cover, schedule and IPR blocks in the template head are STQ#83-specific. They are not
  yet tagged, so a new meeting needs its schedule and cover prepared first.
- The schedule grid is still PowerShell (`build-schedule.ps1`, officecli). The port to
  python-docx is the next step.
- Presenters stay placeholders until the participants list is available (portal, `etsi-mzw`).
- Summaries and outcomes are text in `meeting.toml`; nothing is summarised automatically.
