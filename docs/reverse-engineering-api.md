# Reverse-Engineering the ETSI Portal API

This document captures the reverse-engineering process for the ETSI portal's
backend APIs, in support of the `etsi-portal-tool` Go project.

## Architecture Overview

portal.etsi.org runs on:
- **DNN (DotNetNuke)**: ASP.NET CMS hosting the parent page structure
- **Vue.js SPA (Webpack)**: Client-side meeting calendar app at
  `/webservices/client/Meetings/application.min.js`
- **WCF REST API**: ASP.NET WCF services at `/webservices/Rest/Meetings.svc/`
- **ASP.NET WebForms**: Server-rendered pages (contribution portlet, TDoc output)

## Known API Endpoints

| Endpoint | Method | Purpose | Status |
|---|---|---|---|
| `/LoginEOL.ashx` | POST | Authenticate (JSON body) | ✅ Works |
| `/webservices/Rest/Meetings.svc/IsLoggedIn` | GET | Session verification | ✅ Works |
| `Meetings.svc/GetPermissions` | POST | User permissions | ✅ Works |
| `Meetings.svc/GetMeetings` | POST | List meetings | ⚠️ Payload unknown |
| `Meetings.svc/GetMeeting` | POST | Meeting detail | ❓ Untested |
| `/ngppapp/ContributionPortlet.aspx` | GET/POST | List TDocs for a meeting | ✅ Works (plain HTTP) |
| `/TDocOutput/TDoc.aspx` | GET | Download TDoc by numeric ID | ✅ Works |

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

**Current status:** The meetings API is not usable via plain HTTP. The
`meetings list` command uses the REST API (which requires authentication)
and returns HTTP 400 for external calls. This is a known limitation.

## Contribution Portlet (TDoc Listing) — Plain HTTP

The contribution portlet at `/ngppapp/ContributionPortlet.aspx` is a
**server-rendered ASP.NET WebForms** page (not a SPA). It works with
plain HTTP requests — no browser needed.

### How it works:

1. **GET** the page with `?tbid=275&MeetingID=82821&Alone=1`
2. The server returns a Telerik RadGrid with the first 50 TDocs
3. To get **all** items, perform an ASP.NET `__doPostBack`:
   - Extract `__VIEWSTATE`, `__EVENTVALIDATION`, `__VIEWSTATEGENERATOR`
     from the initial page
   - POST with `__EVENTTARGET=ddlNbItemsPerPage` and `ddlNbItemsPerPage=0`
     (value `0` = "All")
4. Parse the resulting HTML with goquery

### URL Parameters:

| Parameter | Description |
|---|---|
| `tbid` | Technical body ID (e.g. 275 for STQ) |
| `MeetingID` | Portal meeting ID (e.g. 82821 for STQ#82) |
| `Alone=1` | Render without DNN chrome (clean page) |

### DOM Structure (per TDoc row):

```html
<tr class="oddrow">
  <td class="colUID">STQ(26)082029</td>
  <td class="colTYPE">Draft</td>
  <td class="colTITLE">...title...</td>
  <td class="colSTATUS">Available</td>
  <td class="colFOR">Decision</td>
  <td class="colMTG">STQ#82</td>
</tr>
```

The numeric download ID is extracted from `onclick` handlers:
```html
<img onclick="viewContribution(339450)" ... />
```

### Page Size Dropdown Options:

| Value | Label |
|---|---|
| 50 | 50 (default) |
| 100 | 100 |
| 200 | 200 |
| 400 | 400 |
| 0 | All |

### Key Findings:

- **No authentication required** — contributions are publicly visible
- The RadGrid is server-rendered; the "All" postback triggers a full
  server round-trip (not AJAX)
- The `__VIEWSTATE` is large (~2KB) and must be extracted fresh from
  each initial GET — it contains the RadGrid's current page state
- The postback response contains the complete dataset (95+ rows for
  STQ#82) with all columns

## TDoc Download

TDocs are downloaded via a simple GET:

```
GET https://portal.etsi.org/TDocOutput/TDoc.aspx?uid=339450
```

- The `uid` parameter is the **numeric** portal ID (not the display UID)
- Response is the raw file (PDF, DOC, ZIP, etc.) with appropriate
  `Content-Type` and `Content-Disposition` headers
- No authentication required for public TDocs

## Sample Output (STQ#82, June 2026):

```
UID              Type    Status      Title                                                         DL-ID
---              ----    ------      -----                                                         -----
STQ(26)082029    Draft   Available   Draft agenda for STQ#82                                      339450
STQ(26)082030    Report  Available   Report of STQ#81                                             339451
STQ(26)082031    LSin    Available   LS from 3GPP SA2 on new study item                           339452
...95 rows total...
```

## Changelog

| Date | Author | Change |
|---|---|---|
| 2026-06-22 | Worky | Initial document — 29+ payload probes, all failed |
| 2026-06-22 | Worky | chromedp DOM scraping implemented and verified |
| 2026-06-22 | Worky | **Replaced chromedp with plain HTTP + ASP.NET postback** for contribution portlet. Tool is now self-contained — no browser needed. |
