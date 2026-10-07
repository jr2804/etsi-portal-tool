# 0011 — TDoc writes are not gated client-side

**Date**: 2026-10-07
**Status**: Accepted

## Context

`Meetings.svc/GetPermissions` had been recorded during reverse engineering and
was wired as a per-meeting write gate for `tdoc create`/`edit`/`upload`. The
first live authenticated call disproved the model: the endpoint takes **no**
request body, returns a flat array of account-scoped capability tokens
(`["CREATE_MEETING"]`), and carries no per-meeting information. An account
holding only `CREATE_MEETING` can still create and upload TDocs — so the gate
would have blocked legitimate writes, and it also failed to parse at all (the
object-shaped model was fiction).

## Decision

Remove the gate from `CreateTDoc`, `EditTDocProperties` and `UploadFile`. Keep
`GetPermissions` as an informational surface (CLI `register permissions`, MCP
`etsi_permissions`) that prints the tokens for inspection, and let the portal
itself reject a write that is not permitted.

## Consequences

### Positive

- No false denials, and one less request per mutation.
- The documented behaviour matches the endpoint's real shape (tokens, not
  per-meeting records).

### Negative / Trade-offs

- A refused write surfaces only as the portal's own response; the tool cannot
  explain it in advance.
- The permission tokens are not a capability model for TDocs — anyone tempted to
  reintroduce a gate must re-read this record.
