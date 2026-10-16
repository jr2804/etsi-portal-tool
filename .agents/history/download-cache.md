# Download cache and manifest

The on-disk cache for meeting documents and the derived per-meeting manifest.

Archived detail for `.agents/HISTORY.md`, which carries a one-line summary. Decision and rationale text is
preserved verbatim from the original entry; only line wrapping was reflowed.

## 2026-10-07 — Per-user download cache

**Decision.** **Download cache** at `~/.cache/etsi-portal-tool/meetings/<YYYY-MM-DD>-<MeetingID>/<official UID>.<ext>`; the
artefact is checked for before any network request (existence only, file or extracted folder), ZIPs are
extracted by default into a folder named after the archive which is then removed (one level; `--no-extract`
keeps it), `--overwrite` means "ignore the cache", `-o` writes a one-off copy and leaves the cache untouched.
Meeting-scoped listings use `ContributionSearchForm.aspx`, never the committee-wide portlet.

**Rationale.** Repeat runs re-downloaded everything (the portlet ignores `MeetingID`, so a whole committee was scraped: 3399
docs / ~500 MB).

**Git ref.** 0d6461f, 1024da8, dfefa4d

## 2026-10-07 — Per-meeting download manifest

**Decision.** **Download cache manifest** (`manifest.json` per meeting folder): the derived mapping official UID ↔ numeric
DL-ID ↔ cached file, with `download{bytes,sha256}` (written once, at fetch time),
`cached{path,kind,size,present}` (refreshed every run, derived from disk even when the run fetched nothing),
and `portal_url`/`docbox_url`. `payload` distinguishes `file`/`extracted`/`none` (payload-less Reserved
TDoc)/`unknown` (fetch failed). Reason: docbox file names embed a truncated title slug and cannot be
reconstructed, and payload-less contributions have no URL at all. It is metadata only — the files stay the
source of truth for cache hits.

**Rationale.** A report workflow needed one canonical record per document (id, file name, size, links) to fill its cells;
independently verified live (10/10 documents, digests recomputed from disk).

**Git ref.** f0891d2
