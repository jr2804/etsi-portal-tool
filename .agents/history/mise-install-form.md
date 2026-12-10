# mise install form

The working mise `[tools]` form for installing the tool from the forge.

**Superseded 2026-12-10**: the forge is the mirror now, and the install form is
the `github:` backend - `[tools."github:jr2804/etsi-portal-tool"]` with
`version = "latest"` (see ADR 0013). The form below is kept as the record of
what was verified at the time.

Archived detail for `.agents/HISTORY.md`, which carries a one-line summary. Decision and rationale text is
preserved verbatim from the original entry; only line wrapping was reflowed.

## 2026-10-07 — mise install form for the tool

**Decision.** **mise install form for the tool:** `[tools."gitlab:reimes/etsi-portal-tool"]` table header with
`version = "latest"` + `api_url = "https://forge.etsi.org/rep/api/v4/"` resolves releases from the forge with
no hardcoded URL. The inline form (`"gitlab:..." = { … }`) is ignored on mise 2026.10.3, and
`GITLAB_API_URL`/`MISE_GITLAB_API_URL` do not exist in the binary.

**Rationale.** Consumer install path must track releases; verified by installing 2026.10.6 on this machine.

**Git ref.** — (documented recipe, not a repo commit; the form lives in the consumer's own mise config)
