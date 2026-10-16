# Login confirmation and session hardening

How the tool detects a stale session and how it pins the SSO cookie scope.

Archived detail for `.agents/HISTORY.md`, which carries a one-line summary. Decision and rationale text is
preserved verbatim from the original entry; only line wrapping was reflowed.

## 2026-10-07 — Stale session diagnosis and login confirmation

**Decision.** **A stale session now diagnoses itself, and a login must confirm.** The portal answers an unauthenticated
protected request with a redirect to `http://portal.etsi.org//LoginRedirection.aspx` (plain http, doubled
slash) — `internal/tlsclient` recognises it and returns `ErrLoginRedirect` with an `auth login` hint instead
of an "unsupported scheme" transport error, and refuses other non-https redirects. Separately, `Client.Login`
returned nil when the login POST did not answer "Failed", but the portal can answer 200 while `IsLoggedIn`
stays false (WAF handshake not run / throttling), so the tool saved a session that was never authenticated and
every later fetch tripped over the redirect. `Login` now confirms the session
(`login did not establish a session: …`).

**Rationale.** Observed live by the report workflow (10 fetch failures, no auth error) and reproduced from its evidence; the
confirmation fixed the underlying silent-login failure.

**Git ref.** 5661178

## 2026-10-13 — Session cookies pinned to the ETSI SSO domain

**Decision.** **Session cookies are pinned to the ETSI SSO domain (.etsi.org).** Go's cookiejar never reports Domain on
returned cookies, so session files came back host-only for portal.etsi.org and docbox refused every restored
session while fresh logins worked (found through the docbox probe on bd etsi-mzw). Save now collects from both
SSO hosts and pins the scope; Load backfills legacy files, so existing sessions were repaired without a
re-login.

**Rationale.** One login, two hosts: portal.etsi.org + docbox.etsi.org.

**Git ref.** 78cda92
