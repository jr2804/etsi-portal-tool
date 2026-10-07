# Schedule table — pattern and Word adaptation

The graphical "schedule" in an ETSI TC meeting report is a **time-slot ×
day matrix**: rows are 30-minute time slots, columns are the meeting days,
each cell lists the TDoc UIDs handled in that slot.

## The pattern — verified (STQ#82 single-track meeting)

Source: `assets/example-report.docx` (STQ(26)082003r1, verified live).
Extracted via `officecli query` + `get` on the report's `tbl[1]`.

### Shape (3-day meeting)

```text
              | Monday – 22nd June | Tuesday – 23rd June | Wednesday – 24th June
0900 - 0930  |                    | STQ(26)082009       | STQ(26)082020
                                  | STQ(26)082006r1    |
                                  | STQ(26)082007       |
                                  | STQ(26)08...        |
1100 - 1130  |                    | STQ(26)082027/030/031 | STQ(26)082021
                                  |                      | STQ(26)082024
                                  |                      | STQ(26)082013
1300 - 1330  | Opening, Agenda    |                      | STQ(26)082022
                                  |                      | STQ(26)082025
```

Plus merged break rows that span every column for that slot
(`Coffee break`, `Lunch break`).

### Conventions

- **Time column** (leftmost): `HHMM - HHMM` (30-minute granularity).
- **Day columns** (next N columns): one column per meeting day. The
  column header text combines the day and date, e.g. `Monday – 22nd June`.
- **Cell content:** a list of TDoc display UIDs handled in that slot.
  Empty cell = unused slot. No session label, no topic — just UIDs.
  Multiple UIDs in one cell are **concatenated without separators** (the
  verified report does this, e.g. `STQ(26)082006r1STQ(26)082007STQ(26)08…`).
- **Break rows** span all columns with text `Coffee break` / `Lunch break`.
- **No room columns** for single-track ETSI meetings. The 3GPP pattern
  (multiple rooms in parallel, like SA4#136 in `assets/`) is the exception,
  not the norm. If you encounter parallel sessions in an ETSI meeting,
  add per-room columns under a day header.
- **No legend table** under the schedule. Work-item codes (the legend
  in the 3GPP example) are ETSI's `ETSI/WI number` column in the work-item
  tracking table, not a separate glossary.

### Multi-day meetings

The verified report is 3 days. ETSI meetings range from 1 to 5 days.
The pattern scales: N day columns, one merged "Lunch break" row per day
(multiple lunch rows are fine — each day has its own).

## Word adaptation (via officecli-docx)

Render the matrix as a single Word table:

| Element | officecli primitive | Notes |
|---|---|---|
| Outer table | `add table` at `/body[1]` | 1 + N columns (time + days); row count = time slots + break rows |
| Day header row | one `add row` | one cell per day column, header text = `Monday – 22nd June` |
| Time-slot rows | one `add row` per 30-min slot | first cell = `HHMM - HHMM` (bold); remaining cells = TDoc UIDs or empty |
| Break rows | one `add row` per break | `merge cells` across all columns; text = `Lunch break` / `Coffee break`; light shading |

### Approximate officecli recipe

```text
# 1. open the template (resident process keeps it in memory)
officecli open assets/meeting-report.docx

# 2. locate the schedule placeholder
officecli query assets/meeting-report.docx "table.placeholder=schedule"

# 3. clear the placeholder table, then build the matrix:
#    - add a header row with N day columns (e.g. "Monday – 22nd June")
#    - for each 30-min slot: add a row, set the time cell, set each day cell
#    - for breaks: add a row, merge all columns, set the text and shading

# 4. save
officecli save assets/meeting-report.docx
```

### Don't

- Don't put statuses (Noted / Agreed / Postponed / …) in the schedule
  table — those belong to the per-TDoc decision paragraphs in the report's
  wrap-up section.
- Don't infer UIDs the chair hasn't announced. If the schedule leaves a
  slot blank, leave the cell empty (don't write `TBD`).
- Don't split TDoc UIDs across cells if multiple TDocs share a slot —
  concatenate them in one cell.
- Don't add a work-item-code legend table under the schedule; the codes
  live in the work-item tracking table further down the report.
