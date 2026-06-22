# DOX — internal/portal

## Purpose

High-level ETSI portal API client. Wraps the authenticated HTTP session from
`internal/auth` and provides structured methods for meeting data (via
Meetings.svc REST API) and technical documents (via HTML scraping).

## Ownership

| Responsibility | Owned by |
|----------------|----------|
| Portal client lifecycle (session management, login helpers) | `portal.Client` |
| Meeting list/detail via Meetings.svc/GetMeetings | `portal.MeetingService` |
| Meeting permissions/status via Meetings.svc/GetPermissions | `portal.MeetingService` |
| TDoc list via HTML scraping (tb.aspx) | `portal.DocumentService` |
| TDoc download via TDocOutput/TDoc.aspx | `portal.DocumentService` |
| Committee/TBID types and known mappings | `portal/types.go` |

## Local Contracts

- **Session dependency:** Portal methods always use the cached cookie jar from
  auth.Client. Callers (CLI commands) are responsible for ensuring an active
  session before calling portal methods.
- **Meetings API:** Uses the REST-ish JSON endpoint at
  `/webservices/Rest/Meetings.svc/GetMeetings`. Payload: `{"tbid": N}`.
  Response: `{"d": [...]}` — the `d` wrapper is the WCF/ASP.NET pattern.
- **TDoc scraping:** Uses goquery to parse the HTML page at
  `/tb.aspx?tbid=N&SubTB=N,M&View=TDoc&MeetingID=ID`. Page structure varies
  by portal version — the scraper is heuristic and may need updating.
- **TDoc download:** `/TDocOutput/TDoc.aspx?uid=N` returns a binary file
  (typically PDF). Filename extracted from Content-Disposition header.
- **Rate limits:** ETSI throttles API calls ~1-2 logins per 5-15 min per
  source IP. Session caching is essential. DO NOT re-login on every command.
- **Auth re-use:** New portal methods should NOT import or call auth package
  directly. Use `Client.doGet()`, `Client.doPostJSON()`, or
  `Client.doGetHTML()` which handle headers and auth automatically.

## Work Guidance

- New portal API endpoints follow the same pattern:
  1. Add a method on the appropriate service type
  2. Use `s.client.doGet()` / `doPostJSON()` for REST, `doGetHTML()` for pages
  3. Parse JSON via `json.Unmarshal` or HTML via goquery
  4. Return structured types
- Add known committees and TBIDs to `types.go` as they're discovered.
- When portal HTML structure changes (common!), the scraper in
  `documents.go` will need updating — test with `go run .` against a real
  meeting page.

## Verification

- `go vet ./internal/portal/...` — no issues.
- `go build ./internal/portal/...` — must compile without errors.
- Type aliases and constants must match the portal's actual API responses.

## Child DOX Index

No child AGENTS.md files — this package is a leaf node.
