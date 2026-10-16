# TDoc revisions

Archived detail for the decision indexed in `.agents/HISTORY.md`.

## 2026-10-16 — Revisions are a first-class capability

**Decision.** `tdoc revise <id>` and the MCP tool `etsi_tdoc_revise` create the
child revision of an existing contribution and land on it. `CreateRevision`
(`internal/portal/tdoc_revision.go`) fetches the edit view for the contribution's
source, opens the revise view the page's own `Revise()` builds, and posts the
page's own fields with the ordinary `hidSaveButton` save: no new write mechanism,
no file bytes, no multipart part, no staging call.

**Rationale.** The portal refuses to re-point a contribution that already carries a
payload at a corrected file, so a revision is the way through — and the standard
pre-meeting route (revisions before a meeting are ignored by meeting management, so
this is a publishing step rather than a content change). The tool had no revision
support at all — its create path posts `hidddlRevisionOf` empty — which is why the
job had to be driven by a browser: contribution 083013 was revised into 083013r1 =
345922, and the upload chain then published into it.

**Mechanism, verified live 2026-10-16.** Protocol text lives in
`docs/architecture/portal-protocol.md` ("Writing: revisions").

- The Revise button is a PURE NAVIGATION with zero non-GET exchanges:
  `ContributionCreation.aspx?primarykeys=<id>&revise=true&source=<hidSource>`
  (flow capture `tmp/trace-flow/20261016-105916`; source escaped as
  `encodeURIComponent` would).
- Saving in that view creates the child. The URL keeps the parent's `primarykeys`,
  so the new identity must be read off the form: `hidUID` gains the `rN` suffix and
  `hidContributionId` becomes the new numeric id.
- The child starts with no payload (`hidLongName` empty) — that is the point: upload
  into it afterwards, it cannot re-point the parent.
- The portal's own refusal is `DisplayAlertRevising()` ("there is already a revision
  in status \"reserved\" for this contribution"). That phrase ships as that
  function's source on every revise page whether or not it fires, so the decision is
  structural, never a phrase match.

**Verification inside the command.** `CreateRevision` fails when the response
carries no new id, the parent's own id, a UID that is not the parent's plus `rN`, or
a child that already carries a payload; the error quotes the page's notices.

**Safety.** The command must never carry file bytes anywhere, and no live
contribution was used to test it: the tests are stubs. The 083013 family
(345607/345922) is off limits — 345922 holds a colleague's freshly published
document, and another revision there would mark r1 "Revised".

**Git ref.** `feat/tdoc-revise`
