---
title: Download cache
---

## Download cache

Documents are fetched once and reused. The cache is a plain directory tree the
user can browse; there is no index, no database and no eviction. It exists
because a meeting's document set is stable in practice and a delegate re-reads
the same files across sessions — and because a repeat run over a whole committee
used to cost hundreds of megabytes (see
[ADR 0010](decisions/0010-download-cache.md)).

### Layout

```text
~/.cache/etsi-portal-tool/meetings/<YYYY-MM-DD>-<MeetingID>/<official TDoc number>.<ext>
```

| Part | Source | Fallback |
| ---- | ------ | -------- |
| cache root | `config.CacheRoot()`: `$ETSI_PORTAL_TOOL_HOME/cache` → `$XDG_CACHE_HOME/etsi-portal-tool` → `~/.cache/etsi-portal-tool` | platform cache dir if no home can be determined |
| meeting folder | meeting start date + numeric meeting ID, e.g. `2026-10-19-84544` | bare meeting ID when the meeting lookup fails |
| file name | the official display UID, e.g. `STQ(26)083009.doc` | `tdoc_<numeric id>.<ext>` when the UID is unknown |
| single-document downloads without a resolvable meeting | `<root>/single/` | — |

`<ext>` comes from the server's content type (`pdf`, `zip`, `doc`, …) and is
sniffed from the payload when the response offers nothing usable.

### Hit rules

A document counts as cached when either exists:

- a **file** `<meeting folder>/<UID>.*`, or
- a **directory** `<meeting folder>/<UID>/` — an archive that was extracted, after
  which the `.zip` was removed.

The check is existence-only and runs **before any network request**, in the cache
mode and in an explicit `-o` directory alike. There is no size, mtime or content
validation: a file the user edited in place stays "cached".

```mermaid
flowchart TD
  A[download request] --> B{cache or -o?}
  B -- cache --> C["compose path<br/>root/meetings/&lt;date&gt;-&lt;id&gt;/&lt;UID&gt;.&lt;ext&gt;"]
  B -- "-o &lt;path&gt;" --> D[use that path]
  C --> E{artefact present?}
  D --> F{file present?}
  E -- yes --> G[["skip — no request"]]
  F -- "yes, no --overwrite" --> G
  E -- no --> H[fetch from docbox]
  F -- "no, or --overwrite" --> H
  H --> I{zip?}
  I -- "yes (default)" --> J[extract into a folder named after the archive, then delete the archive]
  I -- "no, or --no-extract" --> K[keep the file]
```

### Switches

| Switch | Effect |
| ------ | ------ |
| *(none)* | cache mode: compose the cache path, skip hits, extract ZIPs and drop the archive |
| `--overwrite` | ignore what is present and download again (there is no second "refresh" flag) |
| `--no-extract` | keep the `.zip` archive instead of extracting it |
| `-o <dir>` / `-o <file>` | one-off copy at that location; the cache is untouched, existing files there are skipped unless `--overwrite` |

### What it deliberately does not do

- **Nested extraction.** One level only. A TDoc whose payload is a ZIP that
  itself contains an archive (for example `STQ(26)083005.zip` containing
  `STQ-327v0133.zip`) keeps the inner archive as delivered — that inner file is
  the curated deliverable.
- **Validation or eviction.** A cached file is trusted; cleaning up disk usage
  is the user's decision (`download list` shows the cache, the path is printed
  after every run).
- **Web-GUI integration.** The browser download route still streams straight
  from the portal; the cache serves the CLI and MCP surfaces.

### Observed behaviour

Measured on meeting `84544` (STQ#83-Plenary, ten documents) with an
authenticated profile:

| Run | Result |
| --- | ------ |
| first | `Downloaded 9 documents (0 already cached), 1 skipped (no payload), 0 failed, 3 archives extracted` — ≈10 s |
| second | `Downloaded 0 documents (9 already cached), 1 skipped (no payload), 0 failed, 0 archives extracted` |
| single UID into `-o` (existing file) | `Already present: … (use --overwrite to download again)` — ≈0.25 s, no payload fetch |

The tenth document (`STQ(26)083003`, a Reserved report TDoc) has no payload at
all: it is reported as *skipped*, not as a failure, and does not affect the exit
status.
