# Reverse-Engineering the ETSI Portal API

This document captures the reverse-engineering process for the ETSI portal's
backend APIs, in support of the `etsi-portal-tool` Go project.

## Architecture Overview

portal.etsi.org runs on:
- **DNN (DotNetNuke)**: ASP.NET CMS hosting the parent page structure
- **Vue.js SPA (Webpack)**: Client-side meeting calendar app at
  `/webservices/client/Meetings/application.min.js`
- **WCF REST API**: ASP.NET WCF services at `/webservices/Rest/Meetings.svc/`

## Known API Endpoints

| Endpoint | Method | Purpose | Status |
|---|---|---|---|
| `/LoginEOL.ashx` | POST | Authenticate (JSON body) | ✅ Works |
| `/webservices/Rest/Meetings.svc/IsLoggedIn` | GET | Session verification | ✅ Works |
| `Meetings.svc/GetPermissions` | POST | User permissions | ✅ Works |
| `Meetings.svc/GetMeetings` | POST | List meetings | ⚠️ Payload unknown |
| `Meetings.svc/GetMeeting` | POST | Meeting detail | ❓ Untested |

## Authentication Flow

```
GET  /login.aspx                     → Sets ASP.NET_SessionId
POST /ETSIPages/LoginEOL.ashx        → JSON: {"username":"...","password":"..."}
     Headers: X-Requested-With, Content-Type: application/json
     Success → 302 redirect + .DOTNETNUKE cookie
GET  /tb.aspx?tbid=275               → DNN module page + SPA init
```

## The GetMeetings Payload Problem

The SPA calls `POST /webservices/Rest/Meetings.svc/GetMeetings` with a
specific JSON body and receives HTTP 200 with meeting data.

**All direct XHR/fetch attempts with guessed payloads return HTTP 400.**
29+ payload format variations were tested (different casing, wrapping,
array vs. scalar, WCF DataContract naming conventions, etc.).

### Why the SPA succeeds but manual calls fail:

The payload format is **dynamically constructed** at runtime by the Webpack
bundle (205 KB minified). Method names like `"GetMeetings"` do NOT appear
literally in the JS source — they are composed via a WCF service proxy
pattern with dynamic key resolution.

## Solution: chromedp DOM Scraping

Since the WCF payload is opaque, we use **headless Chrome** (via `chromedp`,
a pure Go Chrome DevTools Protocol library) to load the SPA page and extract
meeting data from the rendered DOM.

### How it works:

1. Launch headless Chromium (Playwright's bundled binary or system Chrome)
2. Navigate to `https://portal.etsi.org/tb.aspx?tbid=275#/meetings`
3. Wait 6 seconds for the Vue.js SPA to render all meeting items
4. Extract the `<body>` HTML
5. Parse `<li class="meetingInList">` elements with goquery
6. Filter results by TB name (e.g., "STQ")

### DOM Structure (per meeting):

Each meeting renders as:
```html
<li class="meetingInList table-layout">
  <div class="table-cell">...icon...</div>
  <div class="table-cell">
    <div class="truncText">STQ</div>          <!-- TB name -->
    <div>STQ#82-Plenary</div>                  <!-- Title -->
    <div>STQ#82-Plenary</div>                  <!-- Title (full) -->
    <div>Starts the 2026-06-22 13:00</div>
    <div>Ends the 2026-06-24 17:00</div>
    <div>Sophia-Antipolis, FR</div>            <!-- Location -->
    <div>(7,15)</div>                           <!-- f2f, online -->
    <div>(34)</div>                             <!-- doc count -->
  </div>
</li>
```

The parser inserts `\n` before each HTML block element to produce clean
text lines, then uses a line-based extraction approach.

### Performance:

- Page load + SPA render: ~8 seconds total
- The SPA renders ALL committees' meetings (~300-400 items) — filtering
  by TB name happens client-side after extraction
- Works without authentication (meetings are public)

### CLI Usage:

```bash
# Use browser scraping (chromedp)
etsi-portal-tool meetings list --tbid 275 --browser

# Set Chrome binary path explicitly
ETSI_CHROME_BIN=/path/to/chrome etsi-portal-tool meetings list --tbid 275 --browser

# Debug: dump the rendered HTML
etsi-portal-tool dump --tbid 275
```

## Sample Output (STQ, June 2026):

```
TB    Title                               Start        End          Location               Participants        Docs
--    -----                               -----        ---          --------               ------------        ----
STQ   STQ#82-Plenary                      2026-06-22   2026-06-24   Sophia-Antipolis, FR   8 f2f / 15 online   35
STQ   HF - STQ coordination meeting  #1   2026-07-01   2026-07-01   Online                                     
STQ   STQ#83-Plenary                      2026-10-19   2026-10-21   Aachen, DE             1 f2f / 1 online    3
```

## Chrome Binary Discovery

The scraper resolves the Chrome/Chromium binary in this order:
1. `ETSI_CHROME_BIN` environment variable
2. Playwright cache: `~/.cache/ms-playwright/chromium-*/chrome-linux64/chrome`
3. System PATH: `chromium-browser`, `chromium`, `google-chrome`, etc.

## Future Improvements

- **Authenticated scraping**: Some meetings/documents require login.
  The scraper could authenticate inside the browser (navigate to login form,
  fill credentials, submit) to access private data.
- **SPA payload interception**: Use CDP's Fetch domain to intercept the
  actual `GetMeetings` POST body sent by the SPA, then replicate it in the
  Go REST client for faster direct API access.
- **Scroll-based lazy loading**: If the SPA lazy-loads meetings on scroll,
  chromedp can scroll the page to trigger rendering of all items.

## Changelog

| Date | Author | Change |
|---|---|---|
| 2026-06-22 | Worky | Initial document — 29+ payload probes, all failed |
| 2026-06-22 | Worky | chromedp DOM scraping implemented and verified |
