# Report structure

Verified against `assets/example-report.docx` (STQ#82, June 2026). ETSI
TC meeting reports follow a de-facto section order. The exact section
titles vary by TC; the *pattern* is stable. The agent must produce all
sections the chair's notes imply, even if some are "N/A" — leaving them
out is a deliverable gap.

## Section order (verified)

| # | Section | Purpose | Where the agent's input lands |
|---|---|---|---|
| 1 | **Title block** | TC name · TDoc UID · meeting number · dates · location · source / TO | Header from meeting metadata + `tdoc create --source` flag |
| 2 | **Opening / Agenda** | Reference to the agenda items handled this meeting | Pulled from `documents list -m <id> -t <tc> --type Agenda` |
| 3 | **Meeting schedule** | Time-slot × day matrix: which TDoc handled in which slot | `references/schedule-table.md` |
| 4 | **Per-TDoc decisions** | One paragraph group per TDoc: presenter, outcome, next steps | Chair's notes (free text) → parsed via `references/status-vocabulary.md` |
| 5 | **Open Work Items' status** | Heading + narrative intro referencing ETSI Directives 1.6.5 | Static boilerplate from the chair / ETSI Directives |
| 6 | **WI status key** | Small table mapping the lifecycle codes (`0a`/`1`/`2`/…/`12`) to stages | Read from the report itself (varies per TC) |
| 7 | **WI tracking table** | One row per active WI: ETSI number · title · rapporteur · last-draft + status · planned approval · notes | Chair-supplied; mostly copied from the previous report with updates |
| 8 | **Wrap-up and closure** | Sub-sections: Any Other Business · Approvals · Final drafts · LSs OUT · STF/TTF Reports · New WIs · Stopped WIs · Future Meetings | Per-sub-section: chair's notes (paragraph form) or `N/A` |
| 9 | **Closure** | One line: chair closes at HH:MM TZ on date | Static from the chair's call |

Sections 1–4 are mandatory. Sections 5–9 are mandatory *if* the meeting
addresses them; render each one, defaulting to `N/A` if the chair had
nothing to report.

## Title block — exact fields

From the verified report:

```text
ETSI TC STQ                                              STQ(26)082003r1
Report for STQ#82 (22-24 June 2026)            ETSI Sophia Antipolis, France
Source: ETSI Secretariat, TO Antoine Samplecourt
```

Fields:

- TC name + TDoc display UID on the first line, separated by tabs to
  align right vs left.
- Meeting number + date range + location on the second line.
- `Source:` line naming the responsible organisation and TO.

The TDoc display UID is the same one used to publish the report
(`STQ(YY)MMDDXX[rev]`), accessible via `documents list -m <id>`.

## Per-TDoc paragraph shape

From the verified report (rendered with bullet markers):

```text
STQ(26)082024 Draft – DTS/STQ-332 v0.0.1 (TSD 104 650) "Immersive Sound
Field Reproduction" — Example Systems GmbH

Jan Sample presented the first draft for TS 104 650. The contribution
is Noted as agreed for basis for further work.
```

Each paragraph carries:

- TDoc UID + title + contributing organisation (header line, bold).
- Presenter name + outcome sentence (one to three lines).
- Sometimes a "Schedule is updated as follows: ..." line.
- Sometimes a "Decision: ..." prefix for formal approvals.

The agent's draft step parses each paragraph into:

- `uid`, `title`, `organisation`, `presenter`, `outcome` (status),
  `next_step`, `decision?`.

## Wrap-up sub-section order

These eight sub-headings appear in this order under "Wrap-up and
closure", each either filled by the chair's notes or marked `N/A`:

1. Any Other Business
2. Approvals
3. Final drafts
4. LSs OUT
5. STF/TTF Reports
6. New WIs
7. Stopped WIs
8. Future Meetings / Events

The "LSs OUT" sub-section is the most decision-dense — each LS gets a
"Decision: TC STQ approved the LSout in <uid>" sentence. The agent must
surface every LS with its disposition.

## Future Meetings sub-section shape

From the verified report:

```text
STQ#83   Mon 19 to Wed 21 Oct. 2026 (starting 13:00 first day,
         ending 17:00 last day) in Aachen, Germany
STQ MOBILE#83   Tue 20 to Wed 21 Oct. 2026 (starting 10:00 first day,
         ending 13:00 last day) in Aachen, Germany tbc
```

Fields per line: meeting name · date range · daily start/end times ·
location.

## Putting it together

The skill's phase-3 render step writes the Word document in the section
order above. Phase 2's draft step collects the inputs (chair's notes,
agenda, previous report, WI tracking table) and maps each one to a
target section. Per-TDoc decisions are the most structured — they map to
section 4 — and the most variable — every paragraph has its own shape.
