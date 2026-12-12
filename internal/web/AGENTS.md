# internal/web — Local web GUI (M4)

Local HTTP server that wraps `internal/portal` behind a browser UI. Designed
for single-user, loopback-only use; doubles as an installable PWA so Android
and iOS browsers can add it to the home screen.

## Purpose

Provide a delegate-friendly UI for the M2 read paths (committees, meetings,
TDocs, download) and — when M3 is complete — the M3 write paths (registration,
TDoc reservation, upload, revision). Mobile (Android/iOS) coverage is served
via the PWA install path on this same server. A native Android app was
considered and rejected for now (2026-10-06) — see Pending work.

## Architecture

```text
cmd/etsi-portal-tool
  └─ internal/cli/serve.go        ─┐ opens vault, builds portal.Client,
                                   │ injects LoginFunc, starts the server
  └─ internal/web/
       ├─ server.go               ─┤ chi.Router + middleware + Options
       ├─ handlers.go             ─┤ HTTP handlers + view-models
       ├─ templates.go            ─┤ html/template loader
       ├─ templates/*.html        ─┤ layout + page templates + _partial_*
       └─ static/                 ─┘ vendored libs + PWA assets
            ├─ vendor/pico.min.css
            ├─ vendor/htmx.min.js
            ├─ icons/*.png
            ├─ manifest.webmanifest
            ├─ sw.js               (PWA service worker)
            ├─ app.css             (mobile bottom-nav + small overrides)
            └─ app.js              (registers sw.js)
```

## Local Contracts

- **Templating: stdlib `html/template`.** README originally specified `templ`;
  switched to stdlib for M4.0 to avoid the codegen tool dependency. The
  handler API is identical, so migrating later is mechanical. Layout +
  per-page templates are co-parsed; partials live in `_partial_*.html` and
  are rendered without a layout for HTMX swaps.
- **Router: `go-chi/chi/v5`.** All routes registered in `Server.Handler()`.
- **Sessions: `github.com/alexedwards/scs/v2`** with the default in-memory
  store (sufficient for single-user, single-process). Cookie name
  `etsi_web_session`, `HttpOnly`, `SameSite=Strict`. `Secure=false` because
  the server defaults to plain HTTP on loopback; flip to `true` when TLS
  is added.
- **CSRF: `gorilla/csrf`.** 32-byte key generated per process (sessions do
  not survive restart — acceptable for a local tool). All forms must include
  `{{ .CSRFField }}` (template field name fixed by `baseData`).
- **Embedded assets: `//go:embed`.** Templates and `static/**` ship inside
  the binary; the single-static-binary contract of the root project is
  preserved.
- **No third-party CDNs at runtime.** PicoCSS and HTMX are vendored under
  `static/vendor/`. CSP `default-src 'self'` enforces this.
- **No vault knowledge in this package.** The CLI layer opens the vault and
  injects a `web.LoginFunc` via `Server.SetLoginFunc()` plus a
  `web.VaultCallbacks` bundle via `Server.SetVaultCallbacks()`. This keeps
  `web` free of crypto / passphrase prompts and makes it trivially mockable in
  tests.
- **Surface alignment deviation (recorded):** there is no TDoc write-permission
  pre-check to inherit any more — `Meetings.svc/GetPermissions` returns
  account-scoped capability tokens and cannot express per-meeting write rights,
  so the check was removed from the service layer (see
  `internal/portal/AGENTS.md` and bd etsi-35i). A raw "view my permissions" page
  exists in CLI/MCP only; add a web view only if a real need appears.
- **Further web-side gaps (recorded, `.agents/POLICIES.md`):** no web views
  for `register person|roles`, `workitems`, `documents url`, or the bulk
  `download` family — those are CLI/MCP surfaces. The web GUI covers the
  delegate flows (meetings, TDocs, search, registration, download by UID) and
  grows only on a real need.
- **Document search (`/search`, `search.go`):** the portal's committee-wide
  contribution search (`portal.DocumentService.SearchTDocs`), reached from the
  header nav and the mobile bottom nav. Query params: `q` (term), `tc`
  (committee code/TBID, empty = every top-level committee), `limit` (default
  50, `0` = all). The page renders `search.html`; the form is HTMX-wired to
  `GET /search/partials/results`, which returns only the `_partial_search.html`
  block. A portal failure renders as a message on the page, never a 500.
  `Server.SetSearchFunc` injects the search (tests use it — the web package
  cannot build a `portal.Client`).
- **Standards (`/standards`, `standards.go`):** the standards catalogue
  (`portal.SpecService.SearchSpecs`, anonymous) with the same shape as
  `/search`: query params `q`, `tb` (TBID or body name), `type`, `status`,
  `current=1`, `page`; the form is HTMX-wired to `GET /standards/partials/results`
  (`_partial_standards.html`). The body/type selectors are loaded through
  `specFilters`; a vocabulary failure only leaves the selectors short. The
  search runs only when `q` is set. `GET /standards/draft/{wki}` streams the
  member-only Word source as an attachment (`no-store`); no session → 401
  "Members only", no source → 404, other failures → 502. Tests inject
  `SetSpecSearchFunc`, `SetSpecFiltersFunc`, `SetDraftFunc`.
- **Partials need `//go:embed all:templates`.** embed's plain directory
  pattern skips files whose name starts with `_`, so `templates` alone shipped
  no `_partial_*.html` and `renderPartial` failed with "unknown partial
  template". Keep `all:`.

## Bind-address policy

`Server.New()` rejects any non-loopback `Options.Addr` unless
`Options.AllowPublic` is `true`. The CLI surfaces this as `serve --bind-public`
and includes a stern warning in `--help`. There is **no built-in
authentication for non-loopback exposure** — pair with a real reverse proxy
(nginx, Caddy) and an external auth layer if you really need LAN/internet
access.

## PWA

The manifest declares `display: standalone` plus 192/512 maskable icons; the
service worker runs **cache-first for `/static/**`** and
**network-first with cache fallback for HTML navigations**. POST routes,
`/login`, `/logout`, and `/download/*` are explicitly **network-only** so
write operations and binary downloads never read stale data. The `/offline`
page is precached and rendered when the network is unreachable.

To regenerate the PWA icons (Windows-only):

```powershell
pwsh -File scripts/gen_pwa_icons.ps1
```

The script is idempotent and overwrites existing PNGs.

## Adding a route

1. Add a handler method on `*Server` in `handlers.go`, plus its view-model
   struct (embed `baseData`).
2. Register the route in `Server.Handler()` under the appropriate group
   (`requireAuth` for anything that touches the portal).
3. Add the page template under `templates/` defining
   `{{ define "content" }}…{{ end }}`. For HTMX partials, create
   `_partial_<name>.html` defining a single block.
4. Verify with `mise run build && mise run vet && mise run test`.

## Adding a vendored library

1. Download to `static/vendor/<name>.min.{css,js}`.
2. Reference from `templates/layout.html` (or page).
3. Add to the `APP_SHELL` list in `static/sw.js` so it is precached.
4. Pin the version in this file's changelog.

## Vendored versions

| Library  | Version | Source                                                          |
|----------|---------|-----------------------------------------------------------------|
| PicoCSS  | 2.0.6   | <https://cdn.jsdelivr.net/npm/@picocss/pico@2.0.6/css/pico.min.css> |
| HTMX     | 2.0.4   | <https://unpkg.com/htmx.org@2.0.4/dist/htmx.min.js>                |

## Ownership

| File / area                       | Owner                | Notes |
|-----------------------------------|----------------------|-------|
| `server.go`                       | web package          | router, middleware, security headers |
| `handlers.go`                     | web package          | all HTTP handlers + view-models |
| `search.go`                       | web package          | `/search` page + HTMX results partial, `SetSearchFunc` |
| `standards.go`                    | web package          | `/standards` page + results partial + `/standards/draft/{wki}`; `SetSpecSearchFunc`, `SetSpecFiltersFunc`, `SetDraftFunc` |
| `templates.go` + `templates/*`    | web package          | layout/page/partial templates |
| `static/`                         | web package          | vendored libs + PWA assets |
| `internal/cli/serve.go`           | cli package          | wires vault, portal client, web server |
| `scripts/gen_pwa_icons.ps1`       | scripts (delegated)  | one-shot icon generator (Windows) |

## Pending work

Nothing outstanding. `etsi-90y` — a native Android app (Kotlin) consuming the
M4 server's HTTP API, or a Bubblewrap/TWA wrap of the PWA into an `.aab` for
Play Store distribution — was **rejected** (2026-10-06): not needed for now,
the PWA install path covers mobile. Revisit only on an explicit owner request;
the bead is closed with that reason.
