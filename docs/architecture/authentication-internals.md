---
title: Authentication internals
---

## ETSI Portal Authentication — Implementation Guide

> **Comprehensive reference for authenticating against portal.etsi.org (and
> portal.3gpp.org).** Based on reverse-engineering the portal's JavaScript,
> network traffic analysis, and iterative testing in Go, Python, curl, and
> browser automation (Camoufox, Browser Use).
>
> **Scope:** how the portal's auth *protocol* works. For the tool's own
> login commands and credential setup, see
> [../guides/authentication.md](../guides/authentication.md).
>
> **Last updated:** 2026-09-18

### Overview

The ETSI portal (`portal.etsi.org`) and the 3GPP portal (`portal.3gpp.org`)
share the same **EOL (ETSI Online)** authentication system. ETSI maintains
the technical infrastructure for 3GPP, so credentials and auth endpoints are
interchangeable — the same username/password works for both portals.

The portal is a **mix of ASP.NET (DotNetNuke/DNN2)** and **Classic ASP**,
running on IIS. This hybrid architecture means authentication involves
multiple cookie domains and mechanisms.

### Authentication Protocol

#### Step 1: Warmup GET

Visit the portal to establish session cookies.

| Portal | URL |
|--------|-----|
| ETSI | `https://portal.etsi.org/tb.aspx` or `https://portal.etsi.org/login.aspx` |
| 3GPP | `https://portal.3gpp.org/login.aspx` |

**Headers to send (browser-like):**

```text
User-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 ...
Accept: text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8
Accept-Language: en-US,en;q=0.9
Accept-Encoding: gzip, deflate, br
Connection: keep-alive
Upgrade-Insecure-Requests: 1
```

**Cookies set by this step:**

| Cookie | Purpose | HttpOnly |
|--------|---------|----------|
| `.ASPXANONYMOUS` | DNN anonymous user ticket (encrypted) | Yes |
| `__RequestVerificationToken` | ASP.NET anti-forgery token | Yes |
| `dnn_IsMobile` | DNN mobile detection | Yes |
| `language` | UI language | Yes |
| `Analytics_VisitorId` | Analytics tracking | Yes |
| `Analytics` | Analytics session | Yes |

#### Step 2: Login POST (AJAX)

POST credentials as JSON to the EOL login handler.

```text
POST https://portal.etsi.org/ETSIPages/LoginEOL.ashx
Content-Type: application/json; charset=UTF-8
Accept: application/json, text/javascript, */*; q=0.01
X-Requested-With: XMLHttpRequest
Referer: https://portal.etsi.org/login.aspx
Origin: https://portal.etsi.org
```

**Body:**

```json
{"username": "your-username", "password": "your-password"}
```

> **Note:** The field names are `username` and `password` (lowercase), NOT
> `EOLUsername`/`EOLPassword` (those are the HTML form input IDs, not the
> JSON payload keys).

#### Step 3: Handle the Response

##### Success case (HTTP clients see different things)

The server returns a **302 redirect** to `/ETSIPages/success.txt`:

```text
HTTP/1.1 302 Found
Set-Cookie: .DOTNETNUKE=<encrypted-auth-ticket>; path=/; HttpOnly
Location: /ETSIPages/success.txt
```

HTTP clients that follow redirects (Go `net/http`, Python `requests`,
browsers' `fetch()`) will see the **final 200 response** from `success.txt`
with an **empty body**. The critical auth cookie (`.DOTNETNUKE`) is set in
the **intermediate 302 response**, not the final 200.

##### Failure case

```text
HTTP/1.1 200 OK
Content-Type: text/html; charset=utf-8

Failed
```

The body is literally `Failed` (6 bytes including newline).

##### Detection logic

```text
if body == "Failed":
    → authentication failed (bad creds, rate limit, or lockout)
elif status == 200 and body == "":
    → success (auth cookie .DOTNETNUKE was set in the 302 redirect)
```

#### Step 4: Establish Full Session (Critical!)

After the login POST succeeds, the `.DOTNETNUKE` cookie authenticates the
DNN (ASP.NET) layer. However, the ETSI portal also uses **Classic ASP**
components (iframes) that require their own session cookies
(`ASPSESSIONID*`).

In a browser, `location.reload()` after login triggers a full page load that
loads these iframes:

```text
/Portal_Pub/form1.asp?tbid=275&SubTB=275,634&Alone=1      → sets ASPSESSIONIDCUERDDAS
/Portal_TBofficials/form1.asp?tbid=275&SubTB=275,634&Alone=1 → sets ASPSESSIONIDAWDRCDBS
/Portal_MailingList/form1.asp?tbid=275&SubTB=275,634&Alone=1 → sets ASPSESSIONIDASHRCDBS
```

Each Classic ASP page sets its own `ASPSESSIONID*` cookie (IIS creates one
per ASP application).

For a programmatic HTTP client, you should load at least one of these URLs
after login to establish the full session:

```go
// After login POST succeeds, load a Classic ASP page to pick up ASPSESSIONID cookies
resp, _ := client.Get("https://portal.etsi.org/Portal_Pub/form1.asp?tbid=275&SubTB=275,634&Alone=1")
io.Copy(io.Discard, resp.Body)
resp.Body.Close()
```

!!! note "This tool fetches the page without a query string"
    The browser's iframe URLs above show a committee because the iframe was
    rendering committee information — the query is irrelevant to the cookie. The
    tool fetches the bare `/Portal_Pub/form1.asp` (verified anonymously on
    2026-10-07: it issues `ASPSESSIONID*` by itself), which keeps one committee
    out of every login. The *directory* does matter — each ASP application path
    issues its own `ASPSESSIONID*` cookie, and `Portal_Pub` is the one this
    tool's pages are served from.

#### Step 5: Verify Authentication

**DO NOT check for `EOLUsername` in the HTML** — it is ALWAYS present in the
page HTML, even when authenticated. The login form is hidden by CSS/JS when
the user is logged in, but the HTML still contains it.

**Correct verification methods:**

1. **Check for `Welcome` text** in the HTML (only present when authenticated):

   ```text
   if html.contains("Welcome") → authenticated
   ```

2. **Call the REST API**:

   ```text
   GET https://portal.etsi.org/webservices/Rest/Meetings.svc/IsLoggedIn
   → "true" (authenticated) or "false" (not authenticated)
   ```

### Cookie Reference

#### Authentication cookies

| Cookie | Set By | Purpose | HttpOnly |
|--------|--------|---------|----------|
| `.DOTNETNUKE` | Login 302 response | DNN Forms Authentication ticket | Yes |
| `.ASPXANONYMOUS` | Warmup GET | Anonymous user ticket (replaced by `.DOTNETNUKE` after login) | Yes |
| `ASPSESSIONID*` | Classic ASP pages (iframes) | Classic ASP session IDs (one per ASP application) | Yes |

Observed on a live login (2026-10-07, tool v2026.10.10, `/Portal_Pub/form1.asp`
fetched without a query string): `dnn_IsMobile=False`,
`.ASPXANONYMOUS=66sZXRKN3QEk…`, `.DOTNETNUKE=1FEB0FA7ABC4…`,
`ASPSESSIONIDCWTSSDAA=OBCIAGMCKHCN…`. The suffix after `ASPSESSIONID`
(`CWTSSDAA` here, `CUERDDAS` in the captured browser flow) varies per server
instance and restarts — never match on the full name; the prefix is what
matters, and that is what the login test asserts.

#### Session/preference cookies

| Cookie | Set By | Purpose | HttpOnly |
|--------|--------|---------|----------|
| `__RequestVerificationToken` | Warmup GET | ASP.NET anti-forgery token | Yes |
| `GItbid` | Page load | Current technical body ID (e.g., `275` = STQ) | No |
| `Location` | Page load | Meeting location filter | No |
| `StartDate` / `EndDate` | Page load | Meeting date range filter | No |
| `StartEndDates` | Page load | Date range type | No |
| `PresenceTypeAllowed` | Page load | Presence type filter | No |

### Key Endpoints

#### Authentication

| Endpoint | Method | Purpose |
|----------|--------|---------|
| `/ETSIPages/LoginEOL.ashx` | POST | EOL login (JSON body) |
| `/ETSIPages/success.txt` | GET | Redirect target after successful login |
| `/login.aspx` | GET | Login page (warmup) |

#### REST APIs (authenticated)

| Endpoint | Method | Purpose |
|----------|--------|---------|
| `/webservices/Rest/Meetings.svc/IsLoggedIn` | GET | Check if session is authenticated |
| `/webservices/Rest/Meetings.svc/GetMeetings` | POST | List meetings for a committee |
| `/webservices/Rest/Meetings.svc/GetPermissions` | POST | Get user permissions |

#### Classic ASP pages (loaded as iframes)

| Endpoint | Purpose |
|----------|---------|
| `/Portal_Pub/form1.asp?tbid=<T>&SubTB=<T>,<S>&Alone=1` | Committee info |
| `/Portal_TBofficials/form1.asp?...&Alone=1` | TB officials list |
| `/Portal_MailingList/form1.asp?...&Alone=1` | Mailing list management |

#### 3GPP portal equivalents

| 3GPP Endpoint | Purpose |
|---------------|---------|
| `/ngppapp/CreateTdoc.Aspx?mode=view&contributionUid=<ID>` | TDoc metadata view |
| `/ngppapp/DownloadTDoc.aspx?contributionUid=<ID>` | TDoc download |
| `/webservices/Rest/Meetings.svc/GetMeetings` | Meeting list |

### Known Issues & Gotchas

#### 1. IP-Based Rate Limiting

ETSI aggressively rate-limits login attempts from the same source IP.
After **1–2 successful or failed logins**, subsequent attempts return `Failed`
for **5–15 minutes**. This is NOT an account lockout — the same credentials
work from a different IP during the lockout period.

**Workaround:** Cache session cookies after a successful login and reuse them
until expiry. Only re-authenticate when the session expires.

#### 2. Corporate WAF (Web Application Firewall)

Corporate firewalls (FortiGate, Palo Alto, Zscaler) may block login POSTs
that contain password-like patterns in the JSON body. The WAF returns a 403
with a "Web Application Firewall" page.

**Observed:** `curl` and Python `requests` from a corporate network
(194.8.207.83) were WAF-blocked; Go's `net/http` with HTTP/2 bypassed the
WAF (different TLS fingerprint). Browser tools (Camoufox, Browser Use)
naturally bypass WAF.

**Workaround:** Use Go's HTTP/2 client, or a browser automation tool
(Camoufox), or route through a non-corporate IP (VPN, cloud proxy).

#### 3. Login Form Always in HTML

The `EOLUsername` and `EOLPassword` input elements are ALWAYS present in the
`tb.aspx` HTML, even when authenticated. They are hidden by CSS/JS. Do not
use their presence as an authentication indicator.

**Correct checks:** `Welcome` text in HTML, or `IsLoggedIn` REST API.

#### 4. No `.ASPXAUTH` Cookie

Unlike standard ASP.NET Forms Authentication, ETSI's portal uses
`.DOTNETNUKE` (DNN's auth ticket), not `.ASPXAUTH`. Don't look for
`.ASPXAUTH`.

#### 5. HttpOnly Cookies

The critical auth cookies (`.DOTNETNUKE`, `ASPSESSIONID*`) are HttpOnly and
cannot be read via `document.cookie` in JavaScript. To extract them from a
browser session, use the browser's DevTools or a Playwright/Puppeteer API
that accesses the browser context's cookie store directly.

### Failed Approaches (What Doesn't Work)

#### Form-Encoded POST

```text
Content-Type: application/x-www-form-urlencoded
Body: username=user&password=pass
```

→ **HTTP 500** (ASP.NET runtime error). The handler expects JSON, not
form-encoded data.

#### Cookie-Based Session Without Full Page Load

Performing the login POST and then a simple GET to `tb.aspx` without
loading the Classic ASP iframes results in an incomplete session. The
DNN layer sees `.DOTNETNUKE` and recognizes the user, but Classic ASP
components don't have their `ASPSESSIONID*` cookies yet.

#### Checking `EOLUsername` for Authentication

As noted above, `EOLUsername` is always in the HTML. Using it as an
authentication check produces false negatives.

#### Vaultwarden Credential Retrieval

Three approaches were tried to retrieve ETSI credentials from a
self-hosted Vaultwarden instance:

1. `bw` CLI (Bitwarden CLI) — `bw list items` returned suspiciously short
   output (legacy cipher / decryption issue)
2. Manual Python AES-CBC-HMAC decrypt — PBKDF2 key derivation didn't match
   the Rust SDK's output (MAC mismatch on all ciphers)
3. `bitwarden-sdk` Python package — turned out to be Secrets Manager SDK,
   not personal vault SDK

All three failed. The tool's own encrypted vault (Argon2id + AES-256-GCM)
is the recommended credential storage, not Vaultwarden retrieval.

### Credential Sources (this tool)

The portal protocol below is independent of how the tool obtains the username
and password. Credential resolution lives in `internal/cli/auth.go`
(`resolveCredentials`) and follows this precedence:

| Order | Source | Compiled in | Notes |
|-------|--------|-------------|-------|
| 1 | **SecretSpec** (`secretspec.toml`) | `-tags embed_lib` + native `libsecretspec_ffi` under `lib/` | Provider-agnostic (keyring, dotenv, 1Password, Vault, …); selected via `SECRETSPEC_PROVIDER` / `SECRETSPEC_PROFILE` |
| 2 | **Encrypted vault** (`~/.config/etsi-portal-tool/<profile>/vault.enc`) | always | Argon2id + AES-256-GCM; the source available in the standard build |

The pure `ETSI_USERNAME` / `ETSI_PASSWORD` environment-variable path was
**removed** when SecretSpec was adopted; only `ETSI_PORTAL_TOOL_VAULT_PASSPHRASE` is read
by the tool itself. The Vaultwarden retrieval attempts below are recorded as
rejected alternatives — the tool ships its own vault instead.

### Recommended Architecture

#### Primary: Direct HTTP Login (Go `net/http`)

```text
warmup GET → login POST (JSON) → load Classic ASP page → cache cookies
```

- Fast, no browser dependency
- Go's HTTP/2 TLS fingerprint bypasses corporate WAFs
- Rate limiting is the main obstacle — cache sessions aggressively

#### Fallback: Camoufox Browser Automation

When direct HTTP login is rate-limited or blocked:

1. Launch Camoufox (Firefox-based anti-detect browser)
2. Navigate to portal login page
3. Fill credentials via JS evaluation
4. Call login via fetch (same JSON POST)
5. Navigate to portal page (triggers full page load + iframes)
6. Extract all cookies via Playwright `context.cookies()`
7. Import cookies into the HTTP client

#### Emergency: Manual Cookie Import

User logs in via their regular browser, copies the `Cookie:` header from
DevTools, and imports it:

```bash
etsi-portal-tool auth login --cookies "ASPSESSIONID...=...; .DOTNETNUKE=..."
```

### Language/Framework Notes

#### Go (`net/http`)

- ✅ Bypasses corporate WAF (HTTP/2 TLS fingerprint)
- ✅ Cookie jar handles redirects correctly (captures 302 Set-Cookie)
- ✅ Single static binary, cross-platform
- ⚠️ Rate limiting affects all clients equally

#### Python (`requests`/`niquests`)

- ❌ WAF blocks POST with password in body (from corporate networks)
- ✅ The 3gpp-crawler (`niquests`) works from non-corporate networks
- ✅ `curl_cffi` with `impersonate="chrome131"` may bypass WAF

#### curl

- ❌ WAF blocks from corporate networks (tested, confirmed)
- ✅ Works from non-corporate IPs

#### Browser Automation (Camoufox, Playwright, Puppeteer)

- ✅ Always works (real browser TLS fingerprint)
- ✅ Handles all cookies, redirects, JavaScript automatically
- ⚠️ Heavier dependency (requires browser binary)
- ✅ Camoufox adds anti-detect fingerprinting for bot-detection bypass

### Related

- [../guides/authentication.md](../guides/authentication.md) — the tool's `auth login` modes
  (credentials / vault / cookies / browser) and vault setup.
- [portal-protocol.md](portal-protocol.md) — how the REST and
  ASPX endpoints called after login were discovered.
- `internal/auth/` — EOL login client, cookie import, session verification.
- `internal/secretspec/`, `internal/vault/` — credential sources above.

### References

- ETSI Portal: <https://portal.etsi.org/>
- 3GPP Portal: <https://portal.3gpp.org/>
- Login JS source: inline in `tb.aspx` (search for `function login()`)
- 3gpp-crawler reference: `forge.3gpp.org/rep/reimes/3gpp-crawler` (Python, `niquests`)
- WAF documentation: FortiGate Web Application Firewall, Event ID 110000003

### Changelog

- **2026-09-18:** Documented the tool's credential-source precedence
  (SecretSpec → encrypted vault) and the removal of the
  `ETSI_USERNAME`/`ETSI_PASSWORD` env-var path; narrowed scope to the portal
  protocol and cross-linked the usage guides.
- **2026-06-21:** Initial documentation. Discovered 302 redirect on success,
  login form always in HTML, Classic ASP iframe cookies needed for full
  session, Go HTTP/2 bypasses corporate WAF.
