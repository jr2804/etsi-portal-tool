---
title: Meeting reports
---

## Meeting reports

The "meeting report" in ETSI is the document that captures the agenda,
the schedule matrix, and the per-document status at the end of a TC
meeting. The drafting itself is a separate concern (use the
`etsi-meeting-report` skill and the `officecli-docx` skill for the
Word I/O); this guide covers the tool-side prep that feeds the draft.

The whole prep is a four-step loop: discover, download, extract, and
curate. Each step uses a different command; together they turn
"the meeting is in three days" into a local working set you can
comment on and reference while drafting.

### 1. Discover: the meeting and its documents

```bash
# Find the next STQ plenary
etsi-portal-tool meetings list --tc STQ -r
# -> 82821   STQ#82 Plenary    2026-10-14..2026-10-16   Bologna

# Or by name, which searches the whole history (see the roster section below):
etsi-portal-tool meetings find "STQ#82" --tc STQ -r

# List the documents in that meeting
etsi-portal-tool documents list -m 82821 -t stq
# -> UID, Type, Status, Title, DL-ID (numeric contribution id)
```

`documents list` is read-only and public. For a deep view, add a type
filter or a text search:

```bash
etsi-portal-tool documents list -m 82821 -t stq --type Draft
etsi-portal-tool documents list -m 82821 -t stq --search "study item"
etsi-portal-tool documents list -m 82821 -t stq --head 20     # first 20
```

The list is server-rendered HTML under the hood; if the meeting is
large the portal paginates and the tool handles the "All items"
postback in one go.

### 2. Download: bulk, into the cache

```bash
etsi-portal-tool download meeting -m 82821 -t stq
```

Documents land in `~/.cache/etsi-portal-tool/meetings/2026-10-14-82821/`
(see the [Downloads guide](downloads.md) for the full cache contract).
ZIP payloads are extracted into folders named after the archive; the
archive is then removed. Re-running the command is a no-op for cached
files — only new documents fetch.

If you know you only want a subset (the working drafts, say), filter
on the way down:

```bash
etsi-portal-tool download meeting -m 82821 -t stq --type Draft
etsi-portal-tool download meeting -m 82821 -t stq --max 50
```

For the meeting-prep folder, write a one-off copy alongside your
other working files with `-o`. The cache is left untouched, so a
re-run with a different `-o` target still hits the cache:

```bash
etsi-portal-tool download meeting -m 82821 -t stq -o ./stq82-prep
```

### 3. Extract and inspect

```bash
etsi-portal-tool download list ./stq82-prep
etsi-portal-tool download open ./stq82-prep
etsi-portal-tool download extract ./stq82-prep/tdoc_339450.zip   # only if you kept the archive
```

`download list` shows file sizes, types (file / dir / zip / pdf) and
the extract status. `download open` is the cross-platform "open in
the default app" — it uses the OS file association on Windows and the
`xdg-open` / `open` fallback on Linux / macOS.

The bulk download's automatic extraction is **one level deep**. If a
TDoc ZIP contains a curated nested archive (the second-level
deliverable inside `STQ(26)083005/`, for example), it is left as a
file on disk for you to handle — see the
[Downloads guide](downloads.md).

### 4. Curate: keep the working set in your own repo

The cache is a working area; the curated copy in your own
`meeting-prep/` repo is the durable one. A simple two-step:

```bash
# Sync the cache into your curated folder (rsync, robocopy, ...)
rsync -av --delete ~/.cache/etsi-portal-tool/meetings/2026-10-14-82821/ \
                 ./stq82-meeting-pack/

# Show the latest state of one TDoc for the report
etsi-portal-tool tdoc show 339450
```

For the "what is the status of TDoc N as of now" check during drafting,
`tdoc show <numeric-id>` (or its MCP equivalent `etsi_tdoc_show`) is
the read path. It returns the portal's current view of the
contribution, which is what the meeting report should reflect.

### The participant roster (who is coming)

The chair's attendance list comes from the registration endpoint, not from the
document list:

```bash
etsi-portal-tool register list 82821                    # everyone registered
etsi-portal-tool register list 82821 --presence f2f      # attending on site only
etsi-portal-tool register list 82821 --role Delegate     # delegates only
etsi-portal-tool register list 82821 --json
```

Each row carries name, contact, organisation, role and presence state
(face-to-face vs online, attended vs not), and the listing paginates
automatically. Unlike `documents list`, this endpoint is authenticated — log in
first. The MCP equivalent is `etsi_register_list`.

It works for any meeting in the history, not only upcoming ones. When the
meeting is referred to by name rather than by id — or is one from last year —
`meetings find` resolves it without any date hint:

```bash
etsi-portal-tool meetings find "STQ#78" --tc STQ      # -> 48166 (STQ#78, ENDED)
etsi-portal-tool meetings find "STQ#82" --tc STQ -r   # -> 82821 and 82986
```

It prints **every** match on purpose: `STQ#82` is ambiguous between the plenary
(`STQ#82-Plenary`) and the sub-committee's meeting (`STQMOBILE#82`), so a single
answer would be silently wrong for one of them. Add `--json` to script it, and
note that no match is an error naming the scope it searched rather than an empty
table.

### After the meeting: upload your draft

If your meeting is producing a TDoc (an updated report, a liaison
statement out, a new draft), the `tdoc create` + `tdoc upload` flow
covered in the [Working with TDocs guide](tdocs.md) is the way to
land it. The identity flags (`--source` / `--contact`, or
`ETSI_SOURCE` / `ETSI_CONTACT` / `config.json`) are mandatory — the
tool refuses to create an unattributed contribution.

### Putting it together

A typical prep session for a 3-day meeting looks like:

```bash
# Discover
etsi-portal-tool -p mywork meetings list --tc STQ -r
etsi-portal-tool -p mywork documents list -m 82821 -t stq

# Pull the working set
etsi-portal-tool -p mywork download meeting -m 82821 -t stq
etsi-portal-tool -p mywork download meeting -m 82821 -t stq --type Draft -o ./drafts

# Verify state
etsi-portal-tool -p mywork tdoc show 339450

# After the meeting, upload
etsi-portal-tool -p mywork tdoc create --meeting 82821 --tbid 275 --type 2 \
  --title "STQ#82 Meeting Report" \
  --abstract "Plenary outcomes and action items"
etsi-portal-tool -p mywork tdoc upload <new-id> ./meeting-report.docx
```

### What's next

- [Downloads guide](downloads.md) — the cache, `-o`, `--overwrite`,
  `--no-extract`, one-level extraction rule.
- [Working with TDocs](tdocs.md) — identity flags, `--for`, write
  permission, Reserved entries.
- [Authentication guide](authentication.md) — the headless recipe for
  the meeting-prep agent.
- `etsi-meeting-report` skill (in this repo's `skills/`) — the
  drafting side: agenda, schedule matrix, per-document statuses,
  Word I/O.
- [MCP integration](mcp.md) — every command in this guide has an
  `etsi_*` MCP equivalent.
