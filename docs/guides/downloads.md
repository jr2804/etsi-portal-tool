---
title: Downloading documents
---

## Downloading documents

There are two ways to download a TDoc: the single-document path
(`documents download`) and the bulk path (`download meeting`). Both
write to the same per-user cache by default; the bulk path also knows
how to extract the ZIP payloads the portal serves.

### The per-user download cache

By default, every download lands in the per-user cache:

```text
~/.cache/etsi-portal-tool/meetings/<YYYY-MM-DD>-<MeetingID>/<UID>.<ext>
```

- The cache root is `~/.cache/etsi-portal-tool/` on every platform.
- Each meeting has its own subfolder, named by the meeting's start
  date (`YYYY-MM-DD`) and its numeric MeetingID.
- The cache is shared across profiles? No — it sits next to the config
  tree and is a single tree per OS user; profiles are an *identity*
  boundary, not a *cache* boundary.
- Cache hits are free: a document already in the cache is not
  downloaded again. This is what makes the bulk command idempotent —
  re-run it after a meeting's document list grows and only the new
  files fetch.
- `download list` shows the cache contents; `download open
  ~/.cache/etsi-portal-tool` opens the cache root in your file
  manager.
- Each meeting folder also holds a `manifest.json`: the official UID, the numeric
  DL-ID, the cached file name, the fetched size and SHA-256, and the current
  on-disk size for every document of that meeting (including the ones with no
  payload). Read it instead of guessing file names — docbox names embed a
  truncated title slug and cannot be rebuilt. Format:
  [Download cache](../architecture/download-cache.md#manifest).

### Single-document download

```bash
# Numeric ID — fast path, hits the contribution page directly
etsi-portal-tool documents download 339450

# Display UID — searched across all committees, slower first run, cached after
etsi-portal-tool documents download "STQ(26)082030"

# One-off copy (see the -o semantics below)
etsi-portal-tool documents download 339450 -o report.pdf
```

A single-document download targets the docbox download URL the portal
serves on the contribution page. It writes one file (the official
filename from `Content-Disposition`, or `tdoc_<UID>.<ext>` derived
from the response type).

### Bulk download

```bash
etsi-portal-tool download meeting -m 82821 -t stq            # all docs into the cache
etsi-portal-tool download meeting -m 82821 -t stq --type Draft
etsi-portal-tool download meeting -m 82821 -t stq --max 10    # cap on number of documents
etsi-portal-tool download meeting -m 82821 -t stq --no-extract # keep the ZIP archives
etsi-portal-tool download meeting -m 82821 -t stq --overwrite  # re-download, ignoring the cache
etsi-portal-tool download meeting -m 82821 -t stq -o ./stq82_docs # one-off directory
etsi-portal-tool download meeting -m 82821 -t stq --open       # open the folder afterwards
```

ZIP payloads are extracted by default into a folder named after the
archive, which is then removed. The extraction is **one level deep**:
if a TDoc ZIP contains another archive inside (the curated deliverable
in `STQ(26)083005/` for example), the inner archive is left as a
file on disk and the next level down is not unpacked.

### `-o`: one-off copy semantics

`-o` / `--output` is the "I want a copy in a specific place" escape
hatch. It is **not** a synonym for the cache, and the differences
matter:

| Aspect | Cache (no `-o`) | `-o <path>` (directory) | `-o <file>` (single download) |
|--------|------------------|--------------------------|--------------------------------|
| Hits? | Yes, cache files are reused | Files in `-o` directory are skipped unless `--overwrite` | Existing file is skipped unless `--overwrite` |
| Mutates the cache? | N/A (it *is* the cache) | No — the cache is left untouched | No — cache is left untouched |
| Default ZIP behaviour | Extract into a folder, remove the archive | Extract into the target directory, remove the archive | N/A (single file) |

Use the cache for the bulk flow and any workflow that wants cache
hits. Use `-o` when you want a one-off copy in your own working
directory (e.g. dropping the latest draft into a meeting-prep folder)
and you do not want the download to mutate the cache.

### `--overwrite`: re-download, ignore the cache

`--overwrite` re-downloads documents whether or not they are in the
cache, then writes them to the cache (or the `-o` target). Use it when
the portal is showing a newer version of a file and you want to
replace the cached copy.

The flag is what "forces a refresh" looks like; there is no separate
`--no-cache` or `--force` switch. The only escape from the cache is
to pass `-o` (which has its own per-target skip rule) or `--overwrite`
(which re-downloads).

### `--no-extract`: keep the ZIP archives

By default the bulk path extracts every ZIP into a folder named after
the archive, then removes the archive. `--no-extract` keeps the
archive files intact in the cache (or `-o` directory). Use it when
you want to inspect the raw payload, or when an archive contains a
nested archive you want to handle yourself (the standard extraction
is one level only, so a curated second-level archive is already
left in place — this flag extends the same idea to the top level).

### Reserved / no-payload TDocs

A "Reserved" entry is a TDoc that exists on the contribution list
(typically a Reserved report) but has no actual document behind it.
The bulk path skips it: it is **not** an error, and the run still
succeeds. You will see it as a skipped row in the output but it does
not fail the meeting download.

### Inspecting what you downloaded

```bash
etsi-portal-tool download list                                # the cache root
etsi-portal-tool download list ./stq82_docs                   # a specific directory
etsi-portal-tool download open ~/.cache/etsi-portal-tool      # open the cache root
etsi-portal-tool download open ./stq82_docs/tdoc_339450.pdf   # open a file
etsi-portal-tool download extract stq82_docs/tdoc_339450.zip  # re-extract a kept archive
```

`download extract` re-runs the same one-level extraction the bulk
path uses, into a directory named after the ZIP (or `-o` if given).

### Cross-platform cache notes

- Linux / macOS: `~/.cache/etsi-portal-tool/`
- Windows: `%LocalAppData%\etsi-portal-tool\cache\` (the
  `os.UserCacheDir` resolution; `XDG_CACHE_HOME` overrides on Unix).
- The cache root is resolved at runtime; if you set
  `ETSI_PORTAL_TOOL_HOME` to relocate the *config* tree, the cache
  follows the standard cache root, not the home override. The two
  trees are independent on purpose.

### What's next

- [Working with TDocs](tdocs.md) — creating, editing and uploading
  contributions; the portal's form flow.
- [Meeting reports](meeting-reports.md) — the meeting-prep workflow
  that uses this guide's bulk download.
- [Architecture: Download cache](../architecture/download-cache.md)
  (background, not required for everyday use).
- [Troubleshooting](troubleshooting.md) for cache-vs-`-o` confusion
  and other symptoms.
