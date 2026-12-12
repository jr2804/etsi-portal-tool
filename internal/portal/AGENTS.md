# DOX — internal/portal

## Purpose

High-level ETSI portal API client. Wraps the authenticated HTTP session from
`internal/auth` and provides structured methods for meeting data (via
Meetings.svc REST API), technical documents, and work items (via HTML scraping).

## Ownership

| Responsibility | Owned by |
|----------------|----------|
| Portal client lifecycle (session management, login helpers) | `portal.Client` |
| Meeting list/detail/find (whole-history lookup) via Meetings.svc/GetMeetings | `portal.MeetingService` |
| Meeting permissions/status via Meetings.svc/GetPermissions | `portal.MeetingService` |
| TDoc create/edit/upload/revise + curated metadata show (mutations the portal gates at submit time) | `portal.TDocService` |
| Committee list (live from TB selector) + offline registry | `portal.committee.go` |
| TDoc list via HTML scraping (tb.aspx) | `portal.DocumentService` |
| Meeting contribution list (ContributionSearchForm.aspx) | `portal.DocumentService` |
| TDoc download via TDocOutput/TDoc.aspx | `portal.DocumentService` |
| Download cache layout + hits (cache.go) | `portal.MeetingDownloader` |
| Work items via Portal_WI/form1.asp scraping | `portal.WorkItemService` |
| Work-item Word source download (`workitem_word.go`) | `portal.WorkItemService` |
| Standards catalogue search + filter vocabulary (`standards.go`) | `portal.SpecService` |
| Committee/TBID types and known mappings | `portal/types.go` |

## Local Contracts

- **Download cache (`cache.go`):** downloads default to the per-user cache
  rooted at `config.CacheRoot()` —
  `<root>/meetings/<YYYY-MM-DD>-<MeetingID>/<official TDoc number>.<ext>` —
  with a hit being either that file or the extracted `<name>/` folder (the
  `.zip` is removed after extraction, single level only). The cache is a plain
  presence check on purpose: no size/mtime validation, no eviction. Each meeting
  folder also carries a derived `manifest.json` (official UID ↔ numeric DL-ID ↔
  file, fetched size/SHA-256, refreshed on-disk state); it is never used to
  decide a hit, so a stale manifest cannot make a missing file look present. The cache
  root is injected (CLI/MCP pass it in); this package must not read the
  environment. An explicit output directory bypasses the cache entirely, and
  `--overwrite` means "ignore the cache and download again" (there is no second
  refresh flag). The meeting folder name needs the meeting's start date, so the
  downloader calls `Meetings().GetMeeting`; when that fails it falls back to the
  bare meeting ID (bulk) or `<root>/single/` (single UID) rather than losing the
  file.
- **Meeting-scoped vs committee-wide contributions:** list a meeting's
  documents with `DocumentService.ListTDocsForMeeting(meetingID)` — the
  portal's own page (`ContributionSearchForm.aspx?...&MeetingId=<id>`, the
  iframe target of `Contribution.aspx?MeetingId=`). Do NOT pass a meeting id
  to `ListTDocsHTTP`: `ContributionPortlet.aspx` IGNORES `MeetingID` and
  answers with the whole committee (verified live 2026-10-07: identical
  36-uid/50-row page for 84544, 82821 and a bogus id), which is why meeting
  scoping looked like it worked while pulling entire archives.
  The search-form page is a Telerik RadGrid — no colUID/colTYPE classes: the
  numeric id and status come from `span.gridChkBox` attributes (`pk`,
  `contribStatus`) and the text columns are indexed from the END of the row
  (type, source, status, title).
- **Committee-wide search:** `DocumentService.SearchTDocs(SearchOptions)` runs
  the portlet's own `searchText` filter (`ContributionPortlet.aspx?tbid=N&
  searchText=Q`, matched on UID and title) per committee, in bounded parallel
  (`SearchConcurrency`). The first response is capped at 50 rows: when the page
  has a page-size dropdown, one ASP.NET postback with `ddlNbItemsPerPage=0`
  (All) plus the hidden `__VIEWSTATE`/`__EVENTVALIDATION`/`__VIEWSTATEGENERATOR`
  fields expands it (verified live 2026-12-11). Hits are tagged with
  `ScrapedTDoc.TBID`/`Committee`. A committee that fails is skipped while
  another answers; the call errors only when every committee fails. Rows come
  from `parsePortletRows` (`oddrow`/`evenrow`, `colUID`…, id in
  `viewContribution(N)`). No session needed.
- **Session dependency:** Portal methods always use the cached cookie jar from
  auth.Client. Callers (CLI commands) are responsible for ensuring an active
  session before calling portal methods.
- **Meetings API (GetMeetings):** `POST /webservices/Rest/Meetings.svc/GetMeetings`.
  Body wraps the query in a `getMeetingsInput` object (reverse-engineered from
  the SPA bundle `/webservices/client/Meetings/application.min.js`):
  `{"getMeetingsInput":{"StartRow":0,"ResultsPerPage":100,"SortBy":"Date",
  "SortAscending":false,"StartDate":"…","EndDate":"…","Tbs":[275],
  "IncludeChildTbs":true,"IncludeNonTBMeetings":false}}`.
  - **Tbs** is an array of TBIDs (send top-level bodies; `IncludeChildTbs`
    expands sub-committees server-side — do NOT pre-expand client-side).
  - **Response is a bare JSON array** `[ … ]`, NOT the `{"d":[…]}` WCF wrapper
    (GetPermissions, by contrast, DOES use the `d` wrapper — don't unify them).
  - **Unauthenticated** — the endpoint is public; `meetings list` needs no login.
  - **Dates:** null StartDate/EndDate returns only currently-ongoing meetings.
    For "upcoming" set `StartDate` to start-of-today; for `--all` widen to a
    far-past → far-future window.
  - **Pagination:** repeat with `StartRow += ResultsPerPage` until a partial
    page is returned (bounded by `maxMeetingsPages`).
- **Committee registry:** `KnownCommittees` (committee.go) is an offline
  fallback used for name→TBID resolution. The authoritative, current list is
  `Client.FetchCommittees()`, parsed from the public TB selector at
  `/tb.aspx?tbid=275`. The selector cell `<td class="TB|GOVERNANCE|EXTERNAL">`
  carries the short name (link text), description (`title` attr) and hierarchy
  (`SubTB` query param: self first, then children). Refresh the generated
  block with `scripts/gen_committees.go.js`; hand-kept sub-committees (e.g.
  STQMOBILE 634, CCS WG4/WG6/WG10/WG11 945–948) live after the generated block.
  Children inferred from a parent's `SubTB` list are seeded from the registry by
  `mergeChild`, so they do not stay as placeholder `TB<n>` entries. NB: fetch
  with a plain browser-UA client, not the SURF auth client — the auth client
  renders the active body as a selected `<td>` and omits it from the anchor list.
- **TDoc scraping:** Uses goquery to parse the HTML page at
  `/tb.aspx?tbid=N&SubTB=N,M&View=TDoc&MeetingID=ID`. Page structure varies
  by portal version — the scraper is heuristic and may need updating.
- **TDoc download:** `/TDocOutput/TDoc.aspx?uid=N` returns a binary file
  (typically PDF). Filename extracted from Content-Disposition header.
- **Work items (Portal_WI):** `WorkItemService.ListWorkItems(tbid)` scrapes
  `/Portal_WI/form1.asp?tbid=N&SubTB=N,…&Alone=1` (authenticated) — table
  `summary='Results'` with `BANNER` sub-committee header rows and `ODD`/`EVEN`
  data rows (cells: code+title link, changed flag, download, version, status,
  next status, rapporteur). `SubTB` is derived by `subTBsFor` from the embedded
  `KnownCommittees` hierarchy (self first, then registered children), so a body
  with unregistered sub-committees will under-report. Golden parser fixture:
  `testdata/workitems_form1.html`.
- **Standards catalogue (`standards.go`, observed live 2026-12-12):** the JSON
  feed behind etsi.org/standards — `https://www.etsi.org/custom/standardssearch/data.php`
  — takes the free-text query, a numeric `TB` tb_id, a type code and a status
  set, and pages 50 rows (`total_count` is a string). `SpecService.SearchSpecs`
  wraps it; `SpecService.Filters` reads the vocabulary (bodies, types);
  `ResolveBody` accepts a TBID or a body name that *starts* with the code
  (case-insensitive) and errors on ambiguity. Anonymous: no session. Fixture:
  `testdata/standards_search.json`.
- **Word source (`workitem_word.go`):** `LogonRedirection.asp?wki_id=N` streams
  the editable `.docx` with a session; without one the portal redirects to
  its NTaccount page, surfaced as `ErrLoginRedirect`; a work item with no
  source is `ErrNoWordSource`. The authenticated download path was not
  exercised live on 2026-12-12 (no session on the machine) — verify on first
  real use. Not part of the TDoc download cache: the file goes where the
  caller asks.
- **TDoc form field mapping (verified live 2026-10-13):** the
  `ContributionCreation.aspx` form is dropdown-driven. The portal stores the
  chosen option's VALUE and renders the option's TEXT alongside it. The
  relevant fields are:
  - `hidddlMainContact` — VALUE = "Name - Organisation" string (e.g. "Jan
    Sample - Example Systems GmbH"), TEXT = the same. Resolved against the
    form's options by `resolveContact` (in `tdoc_resolve.go`): exact match
    on the full VALUE, or exact match on the name part (text before " - ",
    trimmed). No leading-prefix substring matching — "Jan" would match every
    Jan* contact. Both sides normalised via `normaliseIDLabel` (lowercase,
    strip whitespace, '-', '/'). Two contacts with the same name at different
    orgs fail with both option values listed. Empty options = deliberate
    permissive fallback (the form may carry no contacts until the committee
    scope is set; passing the label verbatim avoids blocking a legitimate
    create).
  - `hidddlWIReference` — VALUE = numeric WKI id (e.g. "78261"),
    TEXT = "DTS/STQ-332 (TS 104 650)". Resolved by `resolveWorkItem` against
    four canonical forms (in order): the VALUE, the WI code (text up to the
    canonical " (", e.g. "DTS/STQ-332"), the parent standard (text inside
    "()", e.g. "TS 104 650"), and the full option TEXT. No leading-prefix
    substring matching. Empty options = fail (the user is explicitly binding
    a WKI; no silent pass-through).
  - `hidRelatedWI` — when the WKI is resolved, the resolver writes the
    option TEXT (the human-readable label) here. The portal renders this
    alongside the stored WKI id.
  - `hidtxtAdditionalContactInfo` — free text (e.g. "Alexander Samplemark, Jan
    Sample"). No resolution, plain passthrough.
  These resolvers operate on the already-fetched form's options (no extra
  server roundtrip), in line with the TDoc-mutation "no GetPermissions"
  load-bearing test contract.
- **Rate limits:** ETSI throttles API calls ~1-2 logins per 5-15 min per
  source IP. Session caching is essential. DO NOT re-login on every command.
- **`Client.Login` authenticates *and* confirms the session.** The portal's login
  endpoint can answer 200 while `IsLoggedIn` still reports false, so a login that
  did not take must fail right here rather than letting every later fetch trip
  over a login redirect. Keep that confirmation when touching the login path.
- **A login redirect is a first-class error, not a transport failure.**
  `internal/tlsclient` refuses to follow the portal's
  `http://…//LoginRedirection.aspx` redirect and returns `ErrLoginRedirect`
  (matched with `errors.Is`) with an "auth login" hint, because a stale session
  should say "authenticate again" rather than "unsupported scheme".
- **TDoc write permission is NOT client-side checked.** `Meetings.svc/GetPermissions`
  (see `GetPermissions`) returns a flat array of account-scoped capability tokens
  (verified live 2026-10-07: `["CREATE_MEETING"]`) with no per-meeting or
  per-contribution data, so it cannot express "may write to meeting X". An earlier
  design gated `CreateTDoc`/`EditTDocProperties`/`UploadFile` on it (bd etsi-6lg);
  that was removed (bd etsi-35i) after the live contract disproved it — an account
  holding only CREATE_MEETING can create and upload TDocs, so the gate would have
  blocked legitimate writes. The portal enforces write rights when the form is
  submitted; surfaces must not reintroduce a pre-check on these tokens
  (`CreateRevision` is bound by the same rule: the portal answers a refused revise
  with its own message, and no client-side token check can predict it).
  `GetPermissions` stays exposed for inspection only (CLI `register permissions`,
  MCP `etsi_permissions`). `hidFkMeeting` is still parsed where the TBID/meeting
  context is genuinely needed (`tbidFromForm` for the per-committee upload page).
- **Curated TDoc metadata subset:** `TDocMetadataFields`/`TDocMetadataValue`
  (+ `GetTDocMetadata`, `UploadFilePath`) are the single source shared by the
  CLI show/upload commands and the MCP `etsi_tdoc_show`/`etsi_tdoc_upload`
  tools — do not fork the field list per surface.
- **Auth re-use:** New portal methods should NOT import or call auth package
  directly. Use `Client.doGet()`, `Client.doPostJSON()`, or
  `Client.doGetHTML()` which handle headers and auth automatically.

## Work Guidance

- New portal API endpoints follow the same pattern:
  1. Add a method on the appropriate service type
  2. Use `s.client.doGet()` / `doPostJSON()` for REST, `doGetHTML()` for pages
  3. Parse JSON via `json.Unmarshal` or HTML via goquery
  4. Return structured types
- Add known committees and TBIDs to `KnownCommittees` (committee.go) only if
  they must resolve offline; otherwise rely on `FetchCommittees()`. Add a
  sub-committee when it appears only on its parent's body page (not the
  top-level TB selector): `FetchCommittees()` learns its TBID from the parent's
  `SubTB` list, and the registry entry supplies its name/description and makes
  `subTBsFor` include it. Refresh the generated block via
  `scripts/gen_committees.go.js`.
- When portal HTML structure changes (common!), the scraper in
  `documents.go` will need updating — test with `go run .` against a real
  meeting page.

## Verification

- `go vet ./internal/portal/...` — no issues.
- `go build ./internal/portal/...` — must compile without errors.
- Type aliases and constants must match the portal's actual API responses.

## Child DOX Index

No child AGENTS.md files — this package is a leaf node.
