# DOX — internal/auth

## Purpose

Handle ETSI portal authentication via the EOL (ETSI Online) login system at `LoginEOL.ashx`.
Provide a reusable authenticated HTTP client (`auth.Client`) with SURF TLS fingerprint
impersonation, session cookie management, cookie import fallback, and session diagnostics.

## Ownership

| Responsibility | Owned by |
|----------------|----------|
| EOL login flow (warmup → JSON POST → fetch auth cookie → verify) | `auth.Client.Login()` |
| Session verification via `IsLoggedIn` REST API | `auth.Client.VerifySession()` |
| Cookie header import fallback | `auth.Client.ImportCookies()` |
| Full diagnostic report with wire-level logging | `auth.Client.DiagnoseSession()` |
| SURF-based TLS impersonation (Chrome/Firefox) | via `internal/tlsclient` |

## Local Contracts

- **Request flow order:** warmup GET (login.aspx) → JSON POST (LoginEOL.ashx) → Classic ASP page GET (form1.asp) for ASPSESSIONID cookies.
- **Login POST:** `Content-type: application/json; charset=UTF-8`, body `{"username":"...","password":"..."}`. Do NOT send form-encoded.
- **Success detection:** empty response body (the 302 redirect to `success.txt` is followed by
  Go's `net/http`). Body `"Failed"` means bad credentials, lockout, or IP rate limit.
- **Cookie completion:** after login POST, load a Classic ASP page (`Portal_Pub/form1.asp`, **no
  query string**) to establish ASPSESSIONID cookies that the DNN layer needs. It used to carry
  `?tbid=275&SubTB=275,634&Alone=1`, which pinned one committee into every login (bd etsi-hr5);
  the page issues its cookie without parameters. Keep it committee-agnostic, and keep the
  `Portal_Pub` directory — each ASP application path sets its own ASPSESSIONID* cookie and that is
  the one this tool's pages use.
- **Verification:** use `IsLoggedIn` REST API — do NOT check for `EOLUsername` in HTML (it's always present, even when authenticated).
- **User-Agent:** SURF provides the correct UA for the chosen impersonation profile. Leave `UserAgent` empty (default) unless overriding explicitly.
- **Rate limits:** ETSI throttles ~1-2 logins per 5-15 min per source IP. Cache sessions aggressively.
- **Corporate WAF:** Go's HTTP/2 via SURF bypasses FortiGate/Palo Alto WAFs that block Python/curl POSTs with password in body.

## Work Guidance

- When adding new endpoints, follow the same cookie-jar reuse pattern (`client.HTTP.Do(req)`).
- New auth methods (e.g. OAuth, SAML) get their own files, not stuffed into `login.go`.
- The `DiagnoseSession` method in `diagnose.go` is the debugging entry point — add wire probes there, not in production paths.

## Verification

- `go vet ./internal/auth/...` — no issues.
- All exported symbols have doc comments.
- `Login()` followed by `VerifySession()` is the canonical success path.

## Child DOX Index

No child AGENTS.md files — this package is a leaf node.
