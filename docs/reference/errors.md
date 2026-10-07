---
title: Error reference
---

Errors print to stderr as `Error: <message>` (cobra) and exit non-zero. This
page lists every error family the tool emits, the exact wording where it is
stable, and what fixes it. Messages are part of the contract: they are asserted
in tests and some (the TDoc identity errors) are surfaced verbatim to MCP
clients.

## Profile and configuration errors

| Message | Cause | Fix |
| ------- | ----- | --- |
| `no profile set — pass -p <profile> or set ETSI_PORTAL_TOOL_PROFILE` | no profile given | pass `-p <name>` or set the env var |
| `invalid profile name "<name>": use letters, digits, '.', '_' or '-', starting with a letter or digit` | profile is not a safe directory component | rename the profile |
| `resolving config dir (ETSI_PORTAL_TOOL_HOME, XDG_CONFIG_HOME and home dir all unavailable): ...` | no config root can be determined | set `ETSI_PORTAL_TOOL_HOME` |
| `cannot determine cache directory: ...` | no cache root can be determined | set `ETSI_PORTAL_TOOL_HOME` or `XDG_CACHE_HOME` |
| `no source organisation: pass --source, set ETSI_SOURCE, or add "source" to <settings path>` | `tdoc create` with unresolved source | supply one of the three |
| `no main contact: pass --contact, set ETSI_CONTACT, or add "contact" to <settings path>` | `tdoc create` with unresolved contact | supply one of the three |

The TDoc identity precedence is flag → environment → settings file, with no
built-in default (see [Configuration](configuration.md)).

## Authentication errors

Credential resolution tries, in order:

1. **SecretSpec** (`secretspec.toml` + provider such as `keyring`, `env`,
   `dotenv`). When SecretSpec is not configured at all the fallback is silent;
   when it *is* configured but a secret is missing, the mismatch is reported on
   stderr (`SecretSpec: <detail> (falling back to vault)`) before falling back.
2. **Encrypted vault** (`<profile>/vault.enc`), unlocked with
   `ETSI_PORTAL_TOOL_VAULT_PASSPHRASE` or an interactive prompt.
3. **Explicit alternatives** for `auth login` only: `--vault` (vault only) and
   `--cookies "<header>"` (import a captured Cookie header); `--browser`
   delegates to the Camoufox bridge. These are mutually exclusive.

When every source fails, the error names what each one said instead of a single
opaque message — a stale cached session used to look identical to a missing
credential:

```text
cannot authenticate for profile "stq" — sources tried, in order:
  - cached session rejected (<reason>) — re-login to refresh it: <dir>
  - SecretSpec: <detail>
  - no vault at <path>
Fix one of them, or log in explicitly: `auth login` (--vault, --browser or --cookies)
```

Stable vault messages and their fixes:

| Message | Fix |
| ------- | --- |
| `vault not initialized for profile "<p>" — run `vault init -p <p>` then `vault set <username>`` | initialise the vault |
| `no credential stored in vault (run `vault set <username>`)` | store a credential |
| `vault is in the outdated version 1 format — run `vault init --force -p <p>` to recreate it` | recreate the vault |
| `opening vault (set ETSI_PORTAL_TOOL_VAULT_PASSPHRASE or use --browser/--cookies): ...` | wrong/missing passphrase |

Portal login semantics: the EOL login POST succeeds with an empty body (the
redirect to `success.txt` is followed automatically); a body of `Failed` means
bad credentials, account lockout, or an IP rate limit (ETSI throttles roughly
1–2 logins per 5–15 minutes per source IP — reuse the cached session).

A login that *looks* successful must also leave the session authenticated: the
login endpoint can answer `200` while `IsLoggedIn` still reports false (a WAF
handshake that did not run, throttling, or credentials the portal rejects without
an error status). `Login` therefore confirms the session before returning and
reports `login did not establish a session: …` when it did not take, instead of
letting every later fetch fail.

When an authenticated request is made *without* a session, the portal redirects
to `http://portal.etsi.org//LoginRedirection.aspx?ReturnUrl=…` (plain http, with a
doubled slash). That redirect is never followed: it is recognised and surfaces as
its own error class, with the fix in the message.

```text
portal session not authenticated (login redirect): the portal redirected to
/LoginRedirection.aspx — the session is not (or no longer) authenticated; run
`auth login` for this profile
```

Any other redirect to a non-`https` target is refused explicitly (`refusing to
follow a http:// redirect …: the fingerprinted transport speaks https only`)
rather than failing deep inside the transport with an "unsupported scheme" error.

## Portal HTTP errors

REST (WCF) and HTML endpoints wrap failures with the endpoint, the status code
and, for JSON endpoints, the first 200 bytes of the body:

| Message shape | Source |
| ------------- | ------ |
| `GET <url>: HTTP <status>: <body>` | Meetings.svc REST call |
| `POST <url>: HTTP <status>: <body>` | Meetings.svc REST call (register/cancel, GetPermissions) |
| `GET <url>: HTTP <status>` | HTML pages (tb.aspx, ContributionPortlet.aspx, ContributionCreation.aspx) |
| `downloading TDoc <uid> from docbox: HTTP <status>` | docbox file download |
| `fetching form <url>: ...` | ASPX form fetch (create/edit/upload) |

`HTTP 200` with an HTML login page or a portal error page is not an HTTP error;
the scrapers detect those shapes and report them as parse errors pointing at
the page they got. Non-2xx statuses surface verbatim — the portal's own error
body is included so WCF fault strings stay visible.

## Download outcomes

A meeting download classifies every document into three buckets; only the
third is an error:

| Outcome | Meaning |
| ------- | ------- |
| downloaded | fetched and written into the cache (or the `-o` target) |
| skipped | already cached (`--overwrite` to refetch), or the contribution has no file: `contribution has no downloadable payload (TDoc <id>)` (`ErrNoPayload`) |
| failed | HTTP or I/O error — aborts the run unless the downloader is told to continue |

`ErrNoPayload` is a sentinel (`errors.Is`-matchable), not a string match: a
contribution that exists but carries no file (an agenda entry, a placeholder)
is *skipped*, never a failure.

## Write permission

TDoc mutations (`tdoc create`, `tdoc edit`, `tdoc upload` and their MCP
counterparts) check permission before they submit:

- The client resolves the meeting and asks the portal (`GetPermissions`): any
  item with `CanWrite=true` allows the write. An empty response denies.
- The check **fails closed**: a contribution whose meeting cannot be determined
  (`cannot determine meeting for contribution <id>`) is refused, never
  submitted.
- The portal enforces the same rule again server-side when the form is
  submitted — the client-side check is a convenience, not the boundary. The
  error `no write permission for meeting <id>` comes from the pre-check; a
  portal-side rejection surfaces as the HTTP/form error of the submit.

Account-level capability tokens shown by `register permissions` (e.g.
`CREATE_MEETING`) do not encode per-meeting write rights and are not used for
this decision.
