---
title: Portal protocol
---

## Reverse-Engineering the ETSI Portal API

This document captures the reverse-engineering process for the ETSI portal's
backend APIs, in support of the `etsi-portal-tool` Go project.

> **Scope:** how the portal's *endpoints* were discovered. For the login
> protocol itself see [authentication-internals.md](authentication-internals.md). For the tool's
> CLI that calls these endpoints see [../guides/authentication.md](../guides/authentication.md).

### Architecture Overview

portal.etsi.org runs on:

- **DNN (DotNetNuke)**: ASP.NET CMS hosting the parent page structure
- **Vue.js SPA (Webpack)**: Client-side meeting calendar app at
  `/webservices/client/Meetings/application.min.js`
- **WCF REST API**: ASP.NET WCF services at `/webservices/Rest/Meetings.svc/`
- **ASP.NET WebForms**: Server-rendered pages (contribution portlet, TDoc output)

### Known API Endpoints

| Endpoint | Method | Purpose | Status |
|---|---|---|---|
| `/LoginEOL.ashx` | POST | Authenticate (JSON body) | ✅ Works |
| `/webservices/Rest/Meetings.svc/IsLoggedIn` | GET | Session verification | ✅ Works |
| `Meetings.svc/GetPermissions` | POST | Capability tokens for the current account | ✅ Works (no request body; returns a token array) |
| `Meetings.svc/GetMeetings` | POST | List meetings | ✅ Works (payload solved) |
| `Meetings.svc/GetMeeting` | POST | Meeting detail | ❓ Untested |
| `/ngppapp/ContributionPortlet.aspx` | GET/POST | **Committee-wide** TDoc list (ignores `MeetingID`) | ✅ Works (plain HTTP) |
| `/ngppapp/ContributionSearchForm.aspx` | GET/POST | TDoc list **for one meeting** (`?MeetingId=<id>`) | ✅ Works (plain HTTP) |
| `/TDocOutput/TDoc.aspx` | GET | Download TDoc by numeric ID | ✅ Works |
| `/Portal_WI/form1.asp` | GET | Work Programme list for a committee (`?tbid=<T>&SubTB=<T>,<S>&Alone=1`); each row links to the report page | ✅ Works (needs a session) |
| `/webapp/WorkProgram/Report_WorkItem.asp` | GET | Work item report: the full record for one `?WKI_ID=<id>`; **public**, and the only page that renders the rapporteur given-first | ✅ Works (no session) |

### Authentication Flow

```text
GET  /login.aspx                     → Sets ASP.NET_SessionId
POST /ETSIPages/LoginEOL.ashx        → JSON: {"username":"...","password":"..."}
     Headers: X-Requested-With, Content-Type: application/json
     Success → 302 redirect + .DOTNETNUKE cookie
GET  /tb.aspx?tbid=275               → DNN module page + SPA init
```

### The GetMeetings Payload (solved)

The SPA calls `POST /webservices/Rest/Meetings.svc/GetMeetings` and receives
HTTP 200 with meeting data. Earlier, 29+ guessed payloads returned HTTP 400.

**Resolution:** the payload format was recovered from the SPA bundle
`/webservices/client/Meetings/application.min.js` (a public static asset). The
query is wrapped in a `getMeetingsInput` object whose shape is visible in the
bundle's `getPageOfMeetings` / `getMeeting` handlers:

```json
{
  "getMeetingsInput": {
    "StartRow": 0,
    "ResultsPerPage": 100,
    "SortBy": "Date",
    "SortAscending": false,
    "StartDate": "2026-06-23 00:00:00",
    "EndDate": "2100-01-01 00:00:00",
    "Tbs": [275],
    "IncludeChildTbs": true,
    "IncludeNonTBMeetings": false
  }
}
```

Key facts (verified live):

- The committee is `Tbs` — an **array** of TBIDs (the old `{"tbid":N}` returns
  HTTP 400). `IncludeChildTbs:true` expands sub-committees server-side.
- The **response is a bare JSON array** `[ … ]`, not the `{"d":[…]}` wrapper.
- The endpoint is **unauthenticated** (public) — `meetings list` needs no login.
- Null `StartDate`/`EndDate` returns only currently-ongoing meetings; set
  `StartDate` to start-of-today for upcoming, or a wide window for `--all`.
- Paginate via `StartRow` until a partial page is returned.

Implemented in `internal/portal/meetings.go` (`MeetingService.ListMeetings`).

### Where This Lives in the Code

| Endpoint / surface | Implementation |
|--------------------|----------------|
| Auth + cookie jar | `internal/auth/`, `internal/tlsclient/` |
| Meetings (`GetMeetings`, `IsLoggedIn`) | `portal.MeetingService` |
| Committees (`KnownCommittees`, TBIDs) | `portal.committee.go` |
| TDoc listing + download | `internal/portal/documents.go`, `download.go` |
| TDoc create / edit / upload (form field mapping + resolvers) | `internal/portal/tdoc.go`, `tdoc_resolve.go` |

### Writing: the ASPX save trigger (verified live 2026-10-13)

This is the trap that made every create fail silently: the page's visible
"Save changes" control is an `<input type="button">` that only opens the
change-notification dialog; the real submit is `ProxySave()`, which clears
`hidIsanEditMode` and `hidIsanCreateMode` (for non-NWI contributions) and then
clicks **`<input type="submit" name="hidSaveButton" value="">`**. A browser
submits the form from that click, so the body carries `hidSaveButton=` and
ASP.NET raises the save handler.

Posting `__EVENTTARGET=btnSaveContribution` instead does nothing at all: the
server re-renders the form *without* a contribution id, which the old code read
as "success with ID 0". Both the create and the edit path now post
`hidSaveButton=` with an empty `__EVENTTARGET` (and, for non-NWI types, empty
`hidIsan*` flags). A save that returns no id is an error, never a success.

Two further facts from the same investigation:

- The form's visible controls must be submitted, not just the `hid*` shadows:
  the server binds `Tabs$TabGeneral$txtTitle`, `…$ddlCommitte`, `…$ddlType`,
  `…$ddlMainContact`, the `…$ContributionFor` radio and the rest. `ASPXForm.Fields`
  captures them (buttons skipped, `selected`/`checked` semantics) and `PostForm`
  sends both sets.
- **The published file name is `hidLongName` = `<UID>_<slug>.<ext>`, derived by the
  portal from the TITLE at upload time.** Posting it (or the upload page's
  `hidFileName`, which its JavaScript fills from the chosen file) on the create or
  edit form is accepted and then ignored — so a file-less record correctly shows as
  `STQ(26)083013_`, and the lever for a different published name is the title.
- **The upload page binds its contribution from the QUERY STRING.** The page's
  own UI opens it as
  `ContributionUpload.aspx?reloadAfter=true&selected=<id>&primarykeys=<id>`
  (`openRadWinUpload()` on `ContributionCreation.aspx`, read from the live
  page). Fetching it with `TBID` alone — what `UploadFile` did until
  2026-10-16 — binds nothing: the server answers with its **"No contribution Id
  found. Please select a contribution before uploading a file."** page and
  renders no RadAsyncUpload control at all, so a file posted to it can never
  attach. With `selected`/`primarykeys` the control renders and the POST echoes
  the contribution back (`hidContributionId=345607` live). `TBID` is inert: the
  render is identical whether it matches the contribution's committee, names
  another one, or is absent — the tool still sends it, because the page has
  always been fetched per committee and it costs nothing. The POST target is the
  page's own `<form action>`, which echoes that query string verbatim.
- **A file posted straight into the multipart form is ignored; the file has to go
  through RadAsyncUpload's own staging chain first.** Verified live 2026-10-16 with
  the page correctly bound: `tdoc upload 345607 <file>` posted the bytes in the
  form multipart and the server answered 200 with the contribution bound and our
  `hidFileName` echoed back — yet `hidLongName` stayed empty,
  `RadUploadContribution_ClientState` stayed empty, the contribution page's upload
  history gained no row, and the docbox object kept its `Last-Modified`/ETag. The
  chain the portal's own UI runs instead was captured end to end with
  `scripts/trace_upload.py --stage-only` (bd etsi-5xy; the capture, one JSON object
  per exchange, is the authority for the shapes below):

  1. **Stage the bytes.** `POST` the control's own `_handlerUrl`,
     `/ngppapp/Telerik.Web.UI.WebResource.axd?type=rau` (no query string),
     `multipart/form-data`, six parts in this order:

     | Part | Value |
     | ---- | ----- |
     | `rauPostData` | the page's `_serializedConfiguration`, then `&`, then the page's `_serializedConfigurationType` — both are rendered inside the page's `$create(Telerik.Web.UI.RadAsyncUpload, …)` block, and the config **alone** makes the handler answer **500 "Index was outside the bounds of the array."** |
     | `file` | the bytes, `filename="blob"`, `Content-Type: application/octet-stream` |
     | `fileName` | the file's base name |
     | `contentType` | its MIME type |
     | `lastModifiedDate` | the local file's mtime, `2026-10-15T16:25:26.154Z` |
     | `metadata` | `{"TotalChunks":1,"ChunkIndex":0,"TotalFileSize":54810,"UploadID":"<epoch-ms><fileName>","IsSingleChunkUpload":false}` |

     The handler answers **200 `application/json`**:
     `{"fileInfo":{"FileName":…,"ContentType":…,"ContentLength":…,"DateJson":…,"Index":0},"metaData":"<~500-character base64 token>"}`.
     The token is what the postback carries back, and a fresh one is minted per
     staging request (it is tied to the control instance, not to the file).
     `_chunkSize` is 2097152 (2 MiB) and `metadata.TotalChunks` stays 1 for a file
     this size, so no chunked upload was observed. The tail is *not* secret or
     page-bound: config + the `_serializedConfigurationType` of the *same* page load
     is accepted, so the whole request is reproducible outside a browser.

  2. **Register the staged file with the page — this is the PUBLISH step.** The
     control's own callback: an ASP.NET Ajax partial postback
     (`X-MicrosoftAjax: Delta=true`, `X-Requested-With: XMLHttpRequest`) to
     `ContributionUpload.aspx?…&RadUrid=<client-generated guid>` carrying
     `__ASYNCPOST=true`, `RadAJAXControlID=…`, `__EVENTTARGET=btnReloadFileName`,
     the page's viewstate/eventvalidation, `hidFileName`, the page's own
     `RadUploadContribution_ClientState`, and one field that no page HTML carries:

     `SearchFormScriptManager1 = "<ScriptManager client id>|<the control that
     triggered the postback>"` — captured live as
     `SearchFormScriptManager1|btnReloadFileName`. The page's own
     `_initialize('SearchFormScriptManager1', 'form1', […])` names the
     ScriptManager; the client writes the field when it submits. **Omit it and the
     portal answers the pipe line
     `1|#||4|46|pageRedirect||%2fngppapp%2fAppErrorPages%2fGeneralError.aspx|`**
     instead of the response below (verified live 2026-10-16; the same request with
     the field is accepted, with or without the Ajax headers).

     Its reply is the Ajax pipe string, which re-renders `divReloadFileName` (the
     "Future filename" link) and `RadAjaxManager1SU` plus a fresh
     `__VIEWSTATE`/`__EVENTVALIDATION`. The future filename it shows is the name the
     portal will publish, so this step is also where the published name and
     extension are minted.

     **It publishes, it does not merely preview.** A registration postback whose
     staged file held new content wrote the docbox object and changed the
     contribution's published payload (verified live: a 74-byte staged probe became
     the contribution's published file at 09:36:16 GMT). The submit alone did not:
     it recorded the submission (history row and submission date) without renaming
     or republishing. A client that skips this step therefore cannot choose the
     published name, and one that sends it owns the publish.

  3. **Submit.** The page's own postback (`hidUploadDoc=""`, `__EVENTTARGET`
     present but empty, as the browser sends it) to the same URL with
     `&RadUrid=<guid>`, carrying the `RadUploadContribution_ClientState` of step 2's
     staged file, `hidFileName` and the **refreshed** viewstate — and **no file
     part at all**, because the bytes are already staged. The page's own
     `hidContributionId`/`hidAction` are `0` on the wire; the contribution is bound
     by the query string only.

     It answers **HTTP 200 whether it is accepted or refused**, so its page is the
     only signal: a refused submit renders the server's own
     `alert('An Error occured during upload !')` with an empty `lblError`. **The
     portal refuses content and names it already holds**: re-registering a file
     whose published object already exists on docbox leaves the published payload
     untouched and the submit is refused — seen live on 2026-10-16 through both the
     client and the browser's own click — while a staged file with new content
     published immediately.

  The upload page then closes its own window (it is a RadWindow in the portal's
  UI, and a tab opened over CDP really does close), which is why the tracer reads
  the result in a fresh tab. The client's own version of this chain exists in
  `internal/portal` but is **held back until the success check below can see a
  refused publish** (bd etsi-hro); until then the tool reports success for a write
  the portal refused.

  **What a failed attempt leaves behind** (asked for rather than a happy-path
  assertion): the three steps fail differently, and the tool reports which one
  stopped instead of a bare failure. A **stage** that is refused leaves nothing:
  no token exists, nothing is registered or submitted, and the contribution is
  untouched. A stage that succeeds followed by a refused **registration or
  submit** is the messy case — the portal keeps the staged blob in its own staging
  area (`TemporaryFolder` / `TargetFolder`, `D:\AppTrans\download` on the live
  server, from the serialized viewstate) unreferenced by any contribution, and the
  contribution keeps whatever payload and name it had. That blob is orphaned rather
  than attached — and because the identity the submit carries is minted per staging
  request, an orphan can never be attached by a later run: the next attempt stages
  again and references only its own token, so nothing accumulates in a
  contribution's state. A second attempt at a file the portal already holds
  therefore re-stages rather than building on the first attempt's leftovers.

  **What the success check must use, and what it must not** (bd etsi-hro, bd
  etsi-0ql): the published OBJECT's own identity — a HEAD on the file link for its
  `Last-Modified`, `ETag` and size — compared before and after the write, with the
  link's absence/presence answering a first upload. Nothing on the page can stand
  in for it. A history row is **not** payload evidence: the portal appends its
  "Contribution Uploaded" event for a submit it refuses as well as one it takes
  (observed live 2026-10-16, which is how a dropped write reported success again),
  and a same-name replacement legitimately keeps the file link identical. A payload
  that cannot be read back is an unverifiable write, so the tool fails and says so
  rather than guessing.
- **The portal's publish machinery writes, then refuses the POINTER update.**
  Observed live 2026-10-16 (bd etsi-0ql): an attempt on a contribution that already
  had a payload minted a NEW name and wrote a real docbox object for it — 79,482
  bytes, i.e. the 54,810-byte source plus the portal-generated cover page
  (`ContributionCoverPage`) — while the contribution went on linking the 74-byte
  file it already had. So the refusal is not about the minted name (a different
  name did not unblock it) and not about the staging or the registration: it is the
  contribution's pointer that does not move. Both objects stayed on docbox; a
  contribution can therefore hold orphaned published objects under names it never
  links to.
- **An upload POST can succeed at the HTTP level and still not attach the file.**
  Observed live 2026-10-14 (bd etsi-bp6): `tdoc upload` to a `Reserved`
  contribution (type 9, no payload) posted the multipart form to
  `ContributionUpload.aspx` (`hidAction=UPLOAD`), got a **200 with an ordinary
  form** back, and reported success — while the contribution page carried no
  file link afterwards and the document stayed `Reserved` / `payload: none`.
  The same body is served whether the file attaches or not, so neither the
  status code nor the response page is a usable success signal. The
  authoritative signal is the **published object's identity behind the file link
  (`#Tabs_TabGeneral_hlinkFile`)** — a HEAD for `Last-Modified`/`ETag`/size,
  compared before and after, and the link's absence before answering a first
  upload (bd etsi-hro). Since this was recorded, `UploadFile` re-reads that
  page after the POST and fails loudly when the link is missing ("carries no
  file — the upload was dropped"), and both `PostForm` and `PostFormMultipart`
  reject a non-200 response instead of parsing an error page as a form.
- **A multipart POST must not repeat a field name.** ASP.NET joins a repeated
  name with a comma, so sending the page's own hidden `hidContributionId="0"`
  *and* the caller's `"345607"` arrived as `"0,345607"` and the upload page
  answered **"No contribution Id found. Please select a contribution before
  uploading a file."** (live, bd etsi-bp6). `PostForm` and `PostFormRaw` built
  their bodies with `url.Values.Set`, so the caller's value silently won; only
  `PostFormMultipart` wrote both loops. It now skips a raw field the caller
  overrides. The upload POST also carries the page's own trigger,
  `<input type="submit" name="hidUploadDoc" value="">`, on the same rule as
  `hidSaveButton` — WebForms runs a button's handler only when the button
  itself is posted. The DOM's file input is
  `<input type="file" name="RadUploadContributionfile0">` — rendered by the
  control's script, so it is absent from the served HTML — but that name never
  reaches the wire: the control reads the input in its own JavaScript and stages
  the bytes as the rau request's `file` part (see the staging chain above), which
  is why posting either name in the form multipart attaches nothing.
  To see the server's own message on such a rejection, set
  **`ETSI_DEBUG_POST_RESPONSE=<dir>`**: every POST response body is then written
  to that directory (one numbered file per POST, so a multi-POST flow keeps the
  page that matters). `ETSI_DEBUG_POST_BODY=<file>` dumps the request body the
  same way. Both are development aids and are gated on the env var being set.
- **The slug rule (verified against nine live published names):** take the first
  **60** characters of the *raw* title, then map each character — ASCII letters,
  digits and `-` are kept, everything else (space, `.`, `/`, `(`…, `"`, `&`, `™`,
  non-ASCII) becomes `_`. Nothing is collapsed, trimmed or dropped, so two spaces
  give two underscores, and a 60-character cut can land mid-word. The extension comes
  from the uploaded file. Implemented as `SlugifyFileName` (see
  `internal/portal/tdoc_slug_portal_test.go` for the live pairs), and used by the CLI
  to warn when a title is long enough to be truncated.
  **Compare against `hidTitle`, not the listing's title:** the portal's *list*
  collapses whitespace, which silently breaks a slug comparison. One documented
  exception (STQ(26)083004) is a title that appears to have been edited after its
  file was published — a dropped stop word is ruled out, because STQ(26)000001 keeps
  `of` in `Updated_Draft_of_TR_103_138`.
- **Titles are ASCII-only in practice**: a title posted with `%E2%84%A2` (`™`) or
  `%C2%AE` (`®`) comes back stripped to plain characters, so a document title
  cannot carry trademarks. The POST is correct; the portal drops them. The tool
  now applies that rule itself and warns (`title adjusted for the portal …`)
  instead of silently letting the portal alter the document.
- **Main contacts likewise commit only through the `ContributionNotification`
  popup** (numeric portal user id, e.g. Jan Sample=424242, Maximilian
  Sampleton=424243); plain-save label posts are silently ignored. The
  `edit --contact` path follows the same edit-mode + notification-confirm chain.
- `Tabs_ClientState` is 7 in the rendered page and 3 in every browser postback.
  Posting the rendered 7 throws the deserializer. The tool trims to 3.
- `hidWorkItemIds` stays empty on the wire (the close-argument theory was
  wrong); the WI ids travel only in the popup's own postbacks, and persistence
  needs a final `hidSaveButton` save. The 8-step chain in `tdoc_workitems.go`
  covers that ground (see "Writing: binding a work item" below).

### Writing: revisions (`tdoc revise`, verified live 2026-10-16)

The portal will not re-point a contribution that already carries a payload at a
corrected file. A **revision** is the way through, and the standard republishing
route — revisions before a meeting are ignored by meeting management, so a
revision is a publishing step rather than a content change. The mechanism is the
edit path plus one query parameter: the page's `Revise()` button posts nothing —
it navigates to the SAME page with `&revise=true&source=<hidSource>` appended
(`source` is the contribution's own source, escaped as `encodeURIComponent`
would), and saving there — the ordinary `hidSaveButton` save below — creates the
child and leaves you on it.

- **Read the new identity off the form, not the address bar.** The URL keeps the
  parent's `primarykeys`; the response's `hidUID` gains the `rN` suffix and
  `hidContributionId` becomes the new numeric id. Live: contribution **083013**
  revised into **083013r1** = 345922, which the upload chain then published into.
- **The child starts with no payload** (no `hidLongName`), which is the point:
  upload into it afterwards. It cannot be used to re-point the parent, which is
  what the portal refuses in the first place.
- **The portal's own refusal is `DisplayAlertRevising()`**: *"There is already a
  revision in status \"reserved\" for this contribution…"*. That phrase ships as
  that function's source on every revise page whether or not it fires, so the
  decision has to be structural: a save that returns no new id, or the parent's own
  id, is a failure and must say so — never a silent no-op. `CreateRevision`
  (`internal/portal/tdoc_revision.go`) also fails when the child unexpectedly
  already carries a payload.

**The ended-meeting boundary.** A revision is a write, and the portal lists it as
recent activity on the document, so the project does not treat "technically
possible" as permission (`.agents/POLICIES.md` → Boundaries): adding to an ended
meeting's documents is agreed only within **2-3 weeks** of it, and otherwise needs
explicit authorization for that change. `CreateRevision` therefore checks the target
meeting's age — the revise form carries `hidFkMeeting`, and `Meetings.svc/GetMeetings`
answers with the dates — and returns an advisory in `TDocRevision.Warning` saying
which side of the window the target is on, or that the age could not be determined.
It warns and never blocks: the exit code is unaffected. The comparison uses the
window's outward bound, **21 days**, because that is the word the rule itself uses —
and it only decides which of the advisories is printed.

### TDoc Form Fields (verified live 2026-10-13, STQ#83)

`/ngppapp/ContributionCreation.aspx` is dropdown-driven. The portal stores
the chosen option's VALUE and renders the option's TEXT alongside it.
Submitting a value that the form does not list is silently mis-attributed
(the contribution ends up routed to no real person); the resolvers in
`tdoc_resolve.go` close that hole by matching the user-supplied identifier
against the form's options and refusing to submit on a non-match or an
ambiguous match. The resolvers operate on the already-fetched form's
options (no extra server roundtrip), in line with the TDoc-mutation
"no GetPermissions" load-bearing test contract.

| Field | Shape | Resolver | Accepted user input |
|-------|-------|----------|---------------------|
| `hidddlMainContact` | VALUE = "Name - Organisation" string (e.g. "Jan Sample - Example Systems GmbH"), TEXT = same | `resolveContact` | full label OR the name part (text before " - ", trimmed) |
| `hidddlWIReference` | VALUE = numeric WKI id (e.g. "78261"), TEXT = "DTS/STQ-332 (TS 104 650)" | `resolveWorkItem` | numeric WKI id, full text, WI code (e.g. "DTS/STQ-332"), or parent standard (e.g. "TS 104 650") |
| `hidRelatedWI` | (rendered alongside the WKI; not a dropdown) | derived from `hidddlWIReference` resolution | (auto; written by the resolver) |
| `hidtxtAdditionalContactInfo` | free text | (none) | (passed through verbatim) |

Match order: full canonical form (no leading-prefix substring on any
sub-form). Both sides are normalised via `normaliseIDLabel` (lowercase,
then strip every rune in `{ whitespace, '-', '/' }`) before comparison;
the name part / WI code / parent standard are extracted *before* the
normaliser so the " - " / " (" separators are preserved. Empty WKI
options = fail (the user is explicitly binding a WKI, no fallback);
empty contact options = deliberate permissive fallback (the form may
carry no contacts until the committee scope is set; refusing the
submit would block a legitimate create).

Examples (STQ#83, in-scope reservations):

  WKI binding: input "78261" -> hidddlWIReference=78261,
                            hidRelatedWI="DTS/STQ-332 (TS 104 650)"
  WKI binding: input "DTS/STQ-332 (TS 104 650)" -> same
  WKI binding: input "DTS/STQ-332" (WI code alone) -> same
  WKI binding: input "TS 104 650" (parent standard alone) -> same
  WKI binding: input "TS 104" (prefix, not a canonical form) -> fail
  Contact: input "Jan Sample - Example Systems GmbH" -> hidddlMainContact
                                  ="Jan Sample - Example Systems GmbH"
  Contact: input "Jan Sample" (bare name) -> same (resolved via name part)
  Contact: input "Jan" (bare first name, prefix) -> fail
  Contact: two contacts named "Jan Sample" at different orgs ->
                                  fail, list both option values

### Contribution Listing — Plain HTTP

Two server-rendered ASP.NET WebForms pages cover TDocs, and the difference
matters: `/ngppapp/ContributionPortlet.aspx` lists the **whole committee** and
silently ignores `MeetingID`, while
`/ngppapp/ContributionSearchForm.aspx?tbid=&SubTB=&Param=&MeetingId=<id>` is the
page the portal itself uses for one meeting (it is the iframe target of
`Contribution.aspx?MeetingId=<id>`, and it renders a Telerik RadGrid without the
`colUID`-style classes). Verified live on 2026-10-07: the portlet returned the
same 36 unique UIDs and 50 rows for meetings 84544, 82821 **and a bogus id**,
while the search form returned 9–10 UIDs for 84544, 34 for 82821 and nothing for
the bogus id. Use the search form whenever a meeting is meant; the portlet is
only correct for committee-wide listings.

#### Docbox file URLs — scrape, never compose

Each contribution page
(`/ngppapp/ContributionCreation.aspx?primarykeys=<DL-ID>`) carries the real file
link in an anchor with `id="Tabs_TabGeneral_hlinkFile"`; that href is what the
downloader fetches. Its shape is

```text
https://docbox.etsi.org/<TB>/<TB>/05-CONTRIBUTIONS/<year>/<UID>_<title-slug>.<ext>
```

- The two leading segments are both the TB code for the TCs checked (STQ, HF).
  The second level is a docbox folder, which for a TC with working groups holds
  the group, so `TB/TB` is not a rule for every body.
- `<ext>` is the payload's **original** extension (`.pdf`, `.docx`, `.doc`,
  `.zip`), never normalised.
- The title slug has spaces and punctuation replaced by `_` and is **truncated
  mid-word** at roughly 60 characters, so the URL cannot be reconstructed from
  the UID and title.

| UID | Scraped docbox URL (2026-10-07) |
| --- | ------------------------------- |
| `STQ(26)083004` | `…/STQ/STQ/05-CONTRIBUTIONS/2026/STQ(26)083004_LS_IEC_TC_100_on_revision_of_IEC_60268-24__Active_acoustic_n.pdf` |
| `STQ(26)083009` | `…/STQ/STQ/05-CONTRIBUTIONS/2026/STQ(26)083009_Draft_-_DTS_STQ-326__v0_3_1__TS_104_234____M-Measure_framewo.zip` |
| `HF(26)100015` | `…/HF/HF/05-CONTRIBUTIONS/2026/HF(26)100015_Childs_Right_by_Design.pdf` |
| `STQ(26)083003` | none — the Reserved report TDoc has no payload, so no link exists |

Two consequences for anything that needs a link per TDoc: a payload-less
contribution has no file URL at all (use the portal viewer link
`…/ContributionCreation.aspx?primarykeys=<DL-ID>`, which always exists), and a
docbox file URL is only usable by a client that carries the portal session —
docbox answers an HTML login shell without it.

#### How it works

1. **GET** the page with `?tbid=275&MeetingID=82821&Alone=1`
2. The server returns a Telerik RadGrid with the first 50 TDocs
3. To get **all** items, perform an ASP.NET `__doPostBack`:
   - Extract `__VIEWSTATE`, `__EVENTVALIDATION`, `__VIEWSTATEGENERATOR`
     from the initial page
   - POST with `__EVENTTARGET=ddlNbItemsPerPage` and `ddlNbItemsPerPage=0`
     (value `0` = "All")
4. Parse the resulting HTML with goquery

#### URL Parameters

| Parameter | Description |
|---|---|
| `tbid` | Technical body ID (e.g. 275 for STQ) |
| `MeetingID` | Portal meeting ID (e.g. 82821 for STQ#82) |
| `Alone=1` | Render without DNN chrome (clean page) |

#### DOM Structure (per TDoc row)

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

#### Page Size Dropdown Options

| Value | Label |
|---|---|
| 50 | 50 (default) |
| 100 | 100 |
| 200 | 200 |
| 400 | 400 |
| 0 | All |

#### Key Findings

- **No authentication required** — contributions are publicly visible
- The RadGrid is server-rendered; the "All" postback triggers a full
  server round-trip (not AJAX)
- The `__VIEWSTATE` is large (~2KB) and must be extracted fresh from
  each initial GET — it contains the RadGrid's current page state
- The postback response contains the complete dataset (95+ rows for
  STQ#82) with all columns

### TDoc Download

TDocs are downloaded via a simple GET:

```text
GET https://portal.etsi.org/TDocOutput/TDoc.aspx?uid=339450
```

- The `uid` parameter is the **numeric** portal ID (not the display UID)
- Response is the raw file (PDF, DOC, ZIP, etc.) with appropriate
  `Content-Type` and `Content-Disposition` headers
- No authentication required for public TDocs

### Sample Output (STQ#82, June 2026)

```text
UID              Type    Status      Title                                                         DL-ID
---              ----    ------      -----                                                         -----
STQ(26)082029    Draft   Available   Draft agenda for STQ#82                                      339450
STQ(26)082030    Report  Available   Report of STQ#81                                             339451
STQ(26)082031    LSin    Available   LS from 3GPP SA2 on new study item                           339452
...95 rows total...
```

### Changelog

| Date | Author | Change |
|---|---|---|
| 2026-06-22 | Worky | Initial document — 29+ payload probes, all failed |
| 2026-06-22 | Worky | chromedp DOM scraping implemented and verified |
| 2026-06-23 | Worky | **Solved GetMeetings payload** via SPA bundle analysis (`getMeetingsInput` wrapper, `Tbs` array, bare-array response, public/no-auth). `meetings list` now works. |
| 2026-09-18 | jan   | Added a "Where This Lives in the Code" map and cross-links to the usage guides and the authentication internals. |
| 2026-10-15 | jan   | The chromedp scraper and the reverse-engineering commands (`debug fetch|render`, `form test|submit`, `contrib`) were removed: browser discovery happens outside the product (an owner DevTools HAR supplied the participants endpoint), so the tool ships no analysis surface. All findings below were re-confirmed as plain HTTP calls. |
| 2026-10-16 | jan   | **Revisions solved**: the Revise view is the edit view plus `&revise=true&source=<hidSource>`, and the ordinary save creates the child and lands on it (083013 → 083013r1 = 345922). `tdoc revise` / `etsi_tdoc_revise` added; the child starts with no payload, and the portal's `DisplayAlertRevising()` refusal is handled as a failure. |
