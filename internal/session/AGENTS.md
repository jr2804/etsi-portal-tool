# internal/session

Persistent cookie storage (`session.json` per profile) so the tool re-authenticates
rarely — ETSI throttles logins per source IP.

## Contract

- **One file per profile**: `<config dir>/<profile>/session.json`, written `0600`
  in a `0700` directory. It holds auth tickets: never log its contents.
- **The session is an SSO session**: it spans `portal.etsi.org` AND
  `docbox.etsi.org` (the `etsiSSODomain` constant). Go's cookiejar never reports
  `Domain` on the cookies it returns, so both `Save` and `Load` pin the SSO scope
  explicitly — a cookie saved naively comes back host-only for the portal, and
  docbox then refuses every restored session while a fresh login works (found by
  inspecting a live session on 2026-10-13; the load-side backfill also repairs
  legacy files).
- **Save collects from both SSO hosts** (portal and docbox), so a docbox-issued
  cookie survives a restart as well.
- Only `internal/auth` and the CLI's session surfaces construct jars; production
  surfaces go through `portal.Client`.
