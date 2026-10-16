# TDoc write gating

Why the tool no longer gates TDoc writes client-side.

Archived detail for `.agents/HISTORY.md`, which carries a one-line summary. Decision and rationale text is
preserved verbatim from the original entry; only line wrapping was reflowed.

## 2026-10-07 — TDoc writes are not gated client-side

**Decision.** **TDoc writes are not gated client-side.** `Meetings.svc/GetPermissions` returns account-scoped capability
tokens (`["CREATE_MEETING"]` live) with no per-meeting data, and an account holding only that token can still
create and upload TDocs — so the per-meeting gate wired earlier was removed from create/edit/upload.
`GetPermissions` stays as an inspection surface (CLI `register permissions`, MCP `etsi_permissions`); the
portal enforces writes.

**Rationale.** The endpoint's real shape disproved the object-shaped model; a gate on it would have blocked legitimate
writes.

**Git ref.** 72062be
