# Schedule table — pattern and Word adaptation

The graphical "schedule" in an ETSI/3GPP meeting report is a **time-slot ×
rooms matrix**: rows are 30-minute time slots, columns are rooms or
parallel-session tracks, each cell names the documents handled in that slot.

## The pattern (verified)

Source: 3GPP S4-260870 (SA4#136 Montreal, public). Extracted via
`officecli xlsx` query + get; see `skills/etsi-meeting-report/` bd issue
`etsi-5xo` for the full extraction.

### Shape

```
              Mon                       Tue                       Wed                       Thu                       Fri
Time    | Room D | AB | C  | Room D | AB | C  | Room D | AB | C  | Room D | AB | C  | ABC
0800-30 |        |    |    | FS_6G_MED item 11          | TBD | Video (FS_3DGS_MED) | TBD | TBD | TBD | TBD | Plenary items 11-21
0900-30 | Plenary items 1-6           |                     | Audio (FS_ULBC) |         | MBS (FS_Energy_Ph2_MED) | Audio (washup) | Video (washup) | RTC (washup) |
1100-30 | Items 1-6, FS_6G_MED 11     | Audio (FS_ACAPI) | Video (Maint.) | RTC (FS_DCTC_eQOS_MED) | Audio (FS_ULBC) | Video (FS_AVFOPS_MED) | MBS (FS_AMD_Ph2) | Audio (washup) | MBS (washup) | RTC (washup) | Items 11-21
1230    | ======== Lunch break (merged across all rooms) ========
1330-1400| Audio (FS_ULBC) | MBS (Rel-19) | RTC (Maintenance) | Audio (FS_ULBC) | MBS (FS_Energy_Ph2_MED) | RTC (FS_DCE_MED) | … | Items 11-21 | | | Items 11-21 → 1600 End
1530    | ======== Coffee break (merged) ========
…
```

### Conventions

- **Cell content:** `Session (document(s) handled)` — e.g.
  `Audio (FS_ULBC)`, `Joint MBS/RTC (FS_Q4RTC_MED)`. Document codes match
  the TDoc UID prefix (`FS_…`, `ATIAS_…`, `DaCAS`, etc.).
- **Empty cells** = unused (visual whitespace, not "TBD" — TBD is explicit).
- **Merged break rows** ("Coffee break", "Lunch break", "Social event …")
  span all rooms for that slot.
- **Trailing legend** lists every work-item code used in the schedule, as
  a glossary.
- **30-minute granularity** is standard; ETSI single-track meetings may
  collapse to one room column.

### Scope caveat

The SA4 example is multi-room. Many ETSI TCs run single-room, single-track.
The matrix pattern still applies — just with one room column.

## Word adaptation (via officecli-docx)

Render the matrix as a single Word table:

| Element | officecli primitive | Notes |
|---|---|---|
| Outer table | `add table` at `/body[1]` | 1 + N+M columns (time column + room columns); N rows + break rows + legend |
| Day header row | one `add row` per day | `merge cells` across the room columns for that day |
| Room sub-header row | one `add row` | cell text = room name; one cell per room column |
| Time column | fixed left column | cell text = `HHMM-HHMM`; bold |
| Session cells | one cell per (row, room) | text = `Session (documents)`. Empty = leave the cell empty (don't write "—" or "TBD" unless the source explicitly says TBD) |
| Break rows | one `add row` | `merge cells` across **all** columns; text = `Lunch break` / `Coffee break` / `Social event: …`; shading |
| Legend table | a second small table below | two columns: code, meaning |

### Approximate officecli recipe

```text
# 1. open the template (resident process keeps it in memory)
officecli open assets/meeting-report.docx

# 2. locate the schedule placeholder (inserted by the report template)
officecli query assets/meeting-report.docx "table.placeholder=schedule"

# 3. clear the placeholder table, then build the matrix:
#    - add a row per 30-min slot, then set the time cell
#    - for each room, set the cell text to "Session (documents)" or leave blank
#    - for breaks, add one row, merge all columns, set the text and shading

# 4. for the legend, add a second small table beneath the schedule table
#    with the work-item codes collected from the schedule cells

# 5. save (flushes to disk; subsequent officecli reads still see edits,
#    non-officecli readers need the flush)
officecli save assets/meeting-report.docx
```

### Don't

- Don't put statuses (Noted / Agreed / Postponed / …) in the schedule
  table — those belong to the report's decisions table.
- Don't infer room assignments the chair hasn't announced. If the source
  says "TBD", write `TBD`, not a guess.
- Don't merge room columns within a single slot — break rows are the
  only horizontal merge.
