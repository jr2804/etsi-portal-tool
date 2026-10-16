# CalVer release versioning

Why release versions are calendar-based instead of semantic.

Archived detail for `.agents/HISTORY.md`, which carries a one-line summary. Decision and rationale text is
preserved verbatim from the original entry; only line wrapping was reflowed.

## 2026-08-26 — CalVer versioning

**Decision.** Switched release versioning from semver to **CalVer `vYYYY.M.N`** (N increments per release within a month,
resets on a new month). Computed and bumped by `mise run release`; tag push triggers the GitHub mirror build
(`build-release.yml`). First CalVer release: `v2026.8.1`.

**Rationale.** Calendar versioning maps releases to when they shipped, avoids fake "semantic" major bumps for an app (not a
library).

**Git ref.** 8d9697b
