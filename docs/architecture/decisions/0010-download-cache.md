# 0010 — Download cache under ~/.cache with presence-only hits

**Date**: 2026-10-07
**Status**: Accepted

## Context

Downloads landed in the working directory or an explicit `-o` path, so a repeat
run re-fetched everything. Worse, the meeting-scoped listing had been a fiction:
the committee portlet ignores `MeetingID`, so one "download this meeting" run
scraped 3399 documents (~500 MB) from the whole committee before timing out.

## Decision

Give downloads a per-user cache, resolved by `config.CacheRoot()`:

```text
~/.cache/etsi-portal-tool/meetings/<YYYY-MM-DD>-<MeetingID>/<official TDoc number>.<ext>
```

1. A download composes the cache path **before** any request and skips when the
   artefact is present — a file `<name>.*` or an extracted folder `<name>/`.
   The check is existence-only: no size, no mtime, no content validation.
2. ZIP payloads are extracted by default into a folder named after the archive,
   and the archive is then removed; `--no-extract` keeps it. Extraction is one
   level only — the nested archive inside `STQ(26)083005/` is a curated
   deliverable and stays untouched.
3. `--overwrite` means "ignore the cache and download again"; `-o` writes a
   one-off copy and leaves the cache alone (existing files there are skipped
   unless `--overwrite`).
4. Meeting-scoped listings use the portal's own meeting page
   (`ContributionSearchForm.aspx`), never the committee-wide portlet.
5. Every meeting folder carries a derived `manifest.json` mapping official UID →
   numeric DL-ID → cached file, with the fetched size and SHA-256 and the current
   on-disk size, so a consumer (or a report) can verify completeness without the
   portal and without reconstructing docbox file names, which are truncated.

## Consequences

### Positive

- A meeting's documents are fetched once; repeat runs make no request at all.
- The tree is human-browsable and agent-friendly, with official UID names.

### Negative / Trade-offs

- No eviction and no validation: a stale file is trusted, and disk usage is the
  user's responsibility.
- The web GUI's `/download/{uid}` still streams straight from the portal, so it
  does not benefit from the cache yet.
