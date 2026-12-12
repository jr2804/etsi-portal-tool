// Package mcp — tool registry. Tools are thin, typed wrappers over the
// existing internal/portal client; session/credential wiring is injected by
// the CLI package via Deps so this package stays free of secretspec/vault
// concerns.
package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/jr2804/etsi-portal-tool/internal/portal"
	"github.com/jr2804/etsi-portal-tool/internal/version"
)

// serverVersion is reported in initialize.serverInfo. Kept in
// internal/version so the CLI --version flag and MCP serverInfo agree.
var serverVersion = version.Version

// Deps injects client construction and session handling from the CLI layer.
type Deps struct {
	// NewClient returns a portal client with the cached session loaded.
	NewClient func() (*portal.Client, error)
	// EnsureSession verifies the session and logs in via SecretSpec/vault
	// if needed.
	EnsureSession func(*portal.Client) error
	// ResolveIdentity resolves the TDoc source organisation and main contact
	// (flag → environment → settings). Injected from the CLI layer, which owns
	// the active profile; backed by config.ResolveTDocIdentity.
	ResolveIdentity func(flagSource, flagContact string) (string, string, error)
	// CacheRoot returns the download cache root (config.CacheRoot). Injected
	// from the CLI layer so this package stays free of config/environment
	// knowledge, like the other Deps fields.
	CacheRoot func() (string, error)
}

// resolveCacheRoot applies the injected cache-root resolver, failing loudly
// when the wiring omitted it rather than downloading into the working
// directory silently.
func (d Deps) resolveCacheRoot() (string, error) {
	if d.CacheRoot == nil {
		return "", fmt.Errorf("cache root resolver not wired")
	}
	return d.CacheRoot()
}

// resolveIdentity applies the injected identity resolver, failing loudly
// when the wiring omitted it (a panic would kill the stdio server).
func (d Deps) resolveIdentity(flagSource, flagContact string) (string, string, error) {
	if d.ResolveIdentity == nil {
		return "", "", fmt.Errorf("identity resolver not wired")
	}
	return d.ResolveIdentity(flagSource, flagContact)
}

// Tool is a single MCP tool.
type Tool struct {
	Name        string
	Description string
	// InputSchema is a JSON Schema object (type: object) for arguments.
	InputSchema map[string]interface{}
	// Handler executes the tool; args may be empty/JSON null.
	Handler func(args json.RawMessage) (string, error)
}

// Tools builds the full tool registry for the given deps.
func Tools(d Deps) []Tool {
	// withClient runs fn with a fresh portal client, ensuring a session
	// first when auth is required. It passes the raw tool arguments through.
	withClient := func(auth bool, fn func(args json.RawMessage, pc *portal.Client) (string, error)) func(json.RawMessage) (string, error) {
		return func(args json.RawMessage) (string, error) {
			pc, err := d.NewClient()
			if err != nil {
				return "", fmt.Errorf("creating portal client: %w", err)
			}
			defer pc.Close()
			if auth {
				if err := d.EnsureSession(pc); err != nil {
					return "", fmt.Errorf("session: %w", err)
				}
			}
			return fn(args, pc)
		}
	}

	return []Tool{
		{
			Name:        "etsi_committees",
			Description: "List known ETSI committees/TBs (TBID, short code, name, type). No login required; offline registry, no network.",
			InputSchema: obj(nil),
			Handler: func(json.RawMessage) (string, error) {
				all := portal.AllCommittees()
				sort.Slice(all, func(i, j int) bool { return all[i].TBID < all[j].TBID })
				return marshal(all)
			},
		},
		{
			Name:        "etsi_meetings_list",
			Description: "List meetings for one or more committees. Public endpoint, no login. tc accepts a numeric TBID, short code (e.g. STQ), or comma-separated list; recursive includes sub-committees; all also returns past meetings (default: upcoming only).",
			InputSchema: obj(map[string]any{
				"tc":         strReq("Committee spec: TBID, short code, or comma-separated list (e.g. \"STQ\" or \"275,276\")"),
				"recursive":  prop("boolean", false, "Include each committee's sub-committees (server-side expansion)."),
				"all":        prop("boolean", false, "Also return past meetings (default: upcoming only)."),
				"start_date": prop("string", false, "Earliest start date, YYYY-MM-DD (default: today)."),
				"end_date":   prop("string", false, "Latest start date, YYYY-MM-DD."),
				"limit":      prop("integer", false, "Max meetings to return."),
			}),
			Handler: withClient(false, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					TC        string `json:"tc"`
					Recursive bool   `json:"recursive"`
					All       bool   `json:"all"`
					StartDate string `json:"start_date"`
					EndDate   string `json:"end_date"`
					Limit     int    `json:"limit"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				tbids, err := portal.ResolveTCs(a.TC)
				if err != nil {
					return "", err
				}
				meetings, err := pc.Meetings().ListMeetings(tbids, portal.ListMeetingsOptions{
					IncludeChildTbs: a.Recursive,
					IncludePast:     a.All,
					StartDate:       a.StartDate,
					EndDate:         a.EndDate,
					Limit:           a.Limit,
				})
				if err != nil {
					return "", err
				}
				return marshal(meetings)
			}),
		},
		{
			Name:        "etsi_meeting_get",
			Description: "Get details for a single meeting by ID. tc scopes the query (TBID or short code). Public endpoint.",
			InputSchema: obj(map[string]any{
				"tc":         strReq("Committee spec (TBID or short code)."),
				"meeting_id": prop("integer", true, "Numeric meeting ID."),
			}),
			Handler: withClient(false, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					TC        string `json:"tc"`
					MeetingID int    `json:"meeting_id"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				tbid, err := portal.ResolveTC(a.TC)
				if err != nil {
					return "", err
				}
				m, err := pc.Meetings().GetMeeting(tbid, a.MeetingID)
				if err != nil {
					return "", err
				}
				return marshal(m)
			}),
		},
		{
			Name:        "etsi_meeting_find",
			Description: "Find meetings by title, short title, number or id across the WHOLE history (public endpoint, no login): the lookup for when a meeting is named rather than numbered, or is a past one, since etsi_meetings_list hides past meetings unless all is set. Returns EVERY match rather than one record - a query like \"STQ#82\" matches both STQ#82-Plenary and a sub-committee's STQMOBILE#82, so a single answer would be silently wrong for one of them. Matching is case-insensitive over title, short title, committee and id; an id or a number fragment works too. Errors when nothing matches, naming the scope searched.",
			InputSchema: obj(map[string]any{
				"tc":        strReq("Committee spec: TBID, short code, or comma-separated list (e.g. \"STQ\" or \"275,276\")."),
				"query":     strReq("Title, short title, number or id to look for (e.g. \"STQ#82\", \"82821\", \"plenary\")."),
				"recursive": prop("boolean", false, "Include each committee's sub-committees (server-side expansion)."),
			}),
			Handler: withClient(false, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					TC        string `json:"tc"`
					Query     string `json:"query"`
					Recursive bool   `json:"recursive"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				tbids, err := portal.ResolveTCs(a.TC)
				if err != nil {
					return "", err
				}
				matches, err := pc.Meetings().FindMeetings(tbids, a.Query, a.Recursive)
				if err != nil {
					return "", err
				}
				if len(matches) == 0 {
					return "", fmt.Errorf("no meeting matches %q for %s — searched the whole history; "+
						"set recursive to include sub-committees", a.Query, a.TC)
				}
				return marshal(matches)
			}),
		},
		{
			Name:        "etsi_tdoc_list",
			Description: "List the contributions (TDocs) of ONE meeting (HTML scraping): uid, numeric id, type, title, status, download URL. Scoped by meeting_id through the portal's meeting-scoped contribution page. Public.",
			InputSchema: obj(map[string]any{
				"meeting_id": prop("integer", true, "Numeric meeting ID."),
			}),
			Handler: withClient(false, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					MeetingID int `json:"meeting_id"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				tdocs, err := pc.Documents().ListTDocsForMeeting(a.MeetingID)
				if err != nil {
					return "", err
				}
				return marshal(tdocs)
			}),
		},
		{
			Name:        "etsi_tdoc_get",
			Description: "Resolve a TDoc UID (e.g. \"S4-260123\") to its portal metadata (title, meeting, links). Public.",
			InputSchema: obj(map[string]any{
				"uid": prop("string", true, "TDoc UID, e.g. \"S4-260123\"."),
			}),
			Handler: withClient(false, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					UID string `json:"uid"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				td, err := pc.Documents().ResolveUID(strings.TrimSpace(a.UID))
				if err != nil {
					return "", err
				}
				// tdocGetOutput embeds the scraped metadata and adds the portal
				// viewer/download URL derived from the numeric ID (parity with the
				// CLI 'documents get' Download row).
				type tdocGetOutput struct {
					*portal.ScrapedTDoc
					DownloadURL string `json:"download_url,omitempty"`
				}
				out := tdocGetOutput{ScrapedTDoc: td}
				if td.NumericID != "" {
					out.DownloadURL = portal.ContributionViewerURL(td.NumericID)
				}
				return marshal(out)
			}),
		},
		{
			Name:        "etsi_documents_search",
			Description: "Search contributions (TDocs) across committees with the portal's own search: the query is matched case-insensitively against the UID and the title, over each committee's whole history. Every hit carries uid, numeric_id, type, title, status, meeting, committee and its portal viewer URL. committees is a list of committee codes or numeric TBIDs (default: every top-level committee, searched in parallel). Returns {query, committees, count, truncated, results}. Public.",
			InputSchema: obj(map[string]any{
				"query":      prop("string", true, "Search term, e.g. \"agenda\" or a UID fragment."),
				"committees": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Committee codes (e.g. [\"STQ\", \"ERM\"]) or numeric TBIDs (e.g. [\"275\"]). Default: all top-level committees."},
				"limit":      prop("integer", false, "Maximum hits to return, in committee then page order (default 50, 0 = all)."),
			}),
			Handler: withClient(false, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					Query      string   `json:"query"`
					Committees []string `json:"committees"`
					Limit      *int     `json:"limit"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				query := strings.TrimSpace(a.Query)
				if query == "" {
					return "", fmt.Errorf("query is required")
				}
				tbids, scopes, err := resolveCommitteeScopes(a.Committees)
				if err != nil {
					return "", err
				}
				docs, err := pc.Documents().SearchTDocs(portal.SearchOptions{
					Query:     query,
					TBIDs:     tbids,
					Committee: portal.CommitteeName,
				})
				if err != nil {
					return "", err
				}
				if len(scopes) == 0 {
					scopes = []string{"all top-level committees"}
				}
				limit := defaultSearchLimit
				if a.Limit != nil {
					limit = *a.Limit
				}
				truncated := false
				if limit >= 0 && len(docs) > limit {
					docs = docs[:limit]
					truncated = true
				}
				type hit struct {
					*portal.ScrapedTDoc
					URL string `json:"url"`
				}
				results := make([]hit, 0, len(docs))
				for i := range docs {
					results = append(results, hit{ScrapedTDoc: &docs[i], URL: portal.ContributionViewerURL(docs[i].NumericID)})
				}
				return marshal(map[string]any{
					"query":      query,
					"committees": scopes,
					"count":      len(results),
					"truncated":  truncated,
					"results":    results,
				})
			}),
		},
		{
			Name:        "etsi_documents_url",
			Description: "Resolve a TDoc UID to the portal contribution viewer URL (the page that serves the document download). Accepts a numeric ID (no resolution needed) or a display UID (e.g. \"STQ(26)082029\", resolved by searching the portal like the CLI 'documents url' command). Requires login.",
			InputSchema: obj(map[string]any{
				"uid": prop("string", true, "TDoc UID: numeric ID (\"339450\") or display UID (\"STQ(26)082029\")."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					UID string `json:"uid"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				uid := strings.TrimSpace(a.UID)
				if uid == "" {
					return "", fmt.Errorf("uid is required")
				}
				numeric := uid
				if !isNumeric(uid) {
					doc, err := pc.Documents().ResolveUID(uid)
					if err != nil {
						return "", err
					}
					numeric = doc.NumericID
				}
				return marshal(struct {
					URL string `json:"url"`
				}{URL: portal.ContributionViewerURL(numeric)})
			}),
		},
		{
			Name:        "etsi_documents_download",
			Description: "Download a TDoc document file (PDF/zip/doc) by UID. Without output it goes into the per-user download cache (~/.cache/etsi-portal-tool/meetings/<YYYY-MM-DD>-<MeetingID>/<UID>.<ext>) and an already-cached document is not downloaded again; with output it is written to that exact path instead. ZIP archives are extracted into a folder named after the archive, which is then removed, unless extract=false. The binary is never embedded in the tool result — it returns {path, uid, bytes, cached, extracted}. Requires login.",
			InputSchema: obj(map[string]any{
				"uid":     prop("string", true, "TDoc UID: numeric ID (\"339450\") or display UID (\"STQ(26)082029\")."),
				"output":  prop("string", false, "Output file path (default: the per-user download cache)."),
				"extract": prop("boolean", false, "Extract ZIP archives into a folder of the same name and delete the archive (default: true)."),
				"refresh": prop("boolean", false, "Re-download even if the document is already cached (default: false)."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					UID     string `json:"uid"`
					Output  string `json:"output"`
					Extract *bool  `json:"extract"`
					Refresh bool   `json:"refresh"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				uid := strings.TrimSpace(a.UID)
				if uid == "" {
					return "", fmt.Errorf("uid is required")
				}
				extract := true
				if a.Extract != nil {
					extract = *a.Extract
				}

				// Cache mode: no explicit output path.
				if strings.TrimSpace(a.Output) == "" {
					cacheRoot, err := d.resolveCacheRoot()
					if err != nil {
						return "", fmt.Errorf("resolving cache directory: %w", err)
					}
					res, err := pc.Downloader().DownloadTDocToCache(cacheRoot, uid, extract, a.Refresh)
					if err != nil {
						return "", err
					}
					return marshal(res)
				}

				// Explicit output path: a one-off copy, cache untouched, existing file
				// left alone (no request) unless refresh is set.
				res, err := pc.Downloader().DownloadTDocToPath(uid, a.Output, a.Refresh)
				if err != nil {
					return "", err
				}
				return marshal(res)
			}),
		},
		{
			Name:        "etsi_auth_status",
			Description: "Check whether an authenticated ETSI portal session is available (cached session or auto-login via SecretSpec/vault).",
			InputSchema: obj(nil),
			Handler: withClient(true, func(_ json.RawMessage, pc *portal.Client) (string, error) {
				ok, err := pc.Meetings().IsLoggedIn()
				if err != nil {
					return "", err
				}
				return fmt.Sprintf(`{"logged_in":%t}`, ok), nil
			}),
		},
		{
			Name:        "etsi_whoami",
			Description: "Show the logged-in user's ETSI person data (name, org, person ID). Requires login.",
			InputSchema: obj(nil),
			Handler: withClient(true, func(_ json.RawMessage, pc *portal.Client) (string, error) {
				p, err := pc.Meetings().GetPersonData()
				if err != nil {
					return "", err
				}
				return marshal(p)
			}),
		},
		{
			Name:        "etsi_registration_status",
			Description: "Show the current user's registration status for a meeting. Requires login.",
			InputSchema: obj(map[string]any{
				"meeting_id": prop("integer", true, "Numeric meeting ID."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					MeetingID int `json:"meeting_id"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				reg, err := pc.Meetings().GetRegistration(a.MeetingID)
				if err != nil {
					return "", err
				}
				return marshal(reg)
			}),
		},
		{
			Name:        "etsi_registration_signup",
			Description: "Register the current user for a meeting. Mutating. Requires login.",
			InputSchema: obj(map[string]any{
				"meeting_id": prop("integer", true, "Numeric meeting ID."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					MeetingID int `json:"meeting_id"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				ok, err := pc.Meetings().RegisterForMeeting(a.MeetingID)
				if err != nil {
					return "", err
				}
				return fmt.Sprintf(`{"registered":%t,"meeting_id":%d}`, ok, a.MeetingID), nil
			}),
		},
		{
			Name:        "etsi_registration_cancel",
			Description: "Deregister the current user from a meeting. Mutating. Requires login.",
			InputSchema: obj(map[string]any{
				"meeting_id": prop("integer", true, "Numeric meeting ID."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					MeetingID int `json:"meeting_id"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				// Simple deregistration: no per-presence IDs needed.
				if err := pc.Meetings().UnregisterFromMeeting(a.MeetingID, nil); err != nil {
					return "", err
				}
				return fmt.Sprintf(`{"cancelled":true,"meeting_id":%d}`, a.MeetingID), nil
			}),
		},
		{
			Name:        "etsi_permissions",
			Description: "Show the permission tokens the portal reports for the current account (e.g. CREATE_MEETING). These are account-scoped capability tokens — they do NOT encode per-meeting write rights, so do not use them to decide whether a TDoc create/edit/upload is allowed; the portal enforces that itself when the form is submitted. Requires login.",
			InputSchema: obj(map[string]any{}),
			Handler: withClient(true, func(_ json.RawMessage, pc *portal.Client) (string, error) {
				tokens, err := pc.Meetings().GetPermissions()
				if err != nil {
					return "", err
				}
				return marshal(tokens)
			}),
		},
		{
			Name:        "etsi_meeting_roles",
			Description: "List the available roles for a meeting (Delegate, Chair, Vice Chair, Secretary, etc.). Requires login.",
			InputSchema: obj(map[string]any{
				"meeting_id": prop("integer", true, "Numeric meeting ID."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					MeetingID int `json:"meeting_id"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				roles, err := pc.Meetings().GetRoles(a.MeetingID)
				if err != nil {
					return "", err
				}
				return marshal(roles)
			}),
		},
		{
			Name:        "etsi_register_list",
			Description: "List the registered participants of a meeting (the chair's roster): name, e-mail, phone, organisation, role and presence state (face-to-face vs online, attended vs not). Results are paginated automatically. Requires login.",
			InputSchema: obj(map[string]any{
				"meeting_id": prop("integer", true, "Numeric meeting ID."),
				"presence":   prop("string", false, "Filter by registration mode: f2f | online (default: all)."),
				"role":       prop("string", false, "Filter by role code: Delegate | Chairman | ViceChairman | Staff (default: all)."),
				"limit":      prop("integer", false, "Cap the number of returned participants (default: no cap)."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					MeetingID int    `json:"meeting_id"`
					Presence  string `json:"presence"`
					Role      string `json:"role"`
					Limit     int    `json:"limit"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				if a.MeetingID <= 0 {
					return "", fmt.Errorf("meeting_id is required")
				}
				opts := &portal.ListParticipantsOptions{Role: a.Role, Limit: a.Limit}
				switch strings.ToLower(a.Presence) {
				case "", "all":
				case "f2f", "face-to-face", "facetoface":
					opts.PresenceType = portal.PresenceTypeFaceToFace
				case "online", "remote":
					opts.PresenceType = portal.PresenceTypeOnline
				default:
					return "", fmt.Errorf("unknown presence %q (want f2f|online|all)", a.Presence)
				}
				participants, err := pc.Participants().List(a.MeetingID, opts)
				if err != nil {
					return "", err
				}
				return marshal(participants)
			}),
		},
		{
			Name:        "etsi_workitem_show",
			Description: "Show one work item's full record from its portal report page (public): reference, ETSI number, technical body, status, creation date, rapporteur (given-first, unlike the list), technical officer, harmonised-standard flag, full title, scope, supporting organisations and keywords. Take the wki_id from etsi_workitems.",
			InputSchema: obj(map[string]any{
				"wki_id": prop("string", true, "Work item id from etsi_workitems (the WKI-ID column), e.g. 78260."),
			}),
			Handler: withClient(false, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					WKIID string `json:"wki_id"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				details, err := pc.WorkItems().WorkItemDetails(a.WKIID)
				if err != nil {
					return "", err
				}
				return marshal(details)
			}),
		},
		{
			Name:        "etsi_standards_search",
			Description: "Search the ETSI standards catalogue (the data behind https://www.etsi.org/standards) by title or ETSI number: published deliverables and drafts on approval, each with deliverable, type, status, body, title, work-item reference, wki_id, PDF and archive URLs and word_url. 50 results to a page. Take the wki_id to etsi_workitem_draft for the member-only Word source. Public.",
			InputSchema: obj(map[string]any{
				"query":   prop("string", true, "Search term: title words or an ETSI number, e.g. \"eCall\" or \"103683\"."),
				"tb":      prop("string", false, "Technical body: numeric TBID or name (e.g. \"520\" or \"MSG\"); see etsi_standards_bodies. Default: all."),
				"type":    prop("string", false, "Deliverable type code: TS, TR, EN, EG, ES, GS, ..."),
				"status":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "enum": []string{"published", "on-approval", "withdrawn", "historical"}, "description": "Statuses to keep. Default: all four."},
				"current": prop("boolean", false, "Only the current version of each deliverable (default false)."),
				"page":    prop("integer", false, "Result page, 1-based (default 1)."),
				"limit":   prop("integer", false, "Maximum results to return from the page (default 50, 0 = all)."),
			}),
			Handler: withClient(false, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					Query   string   `json:"query"`
					TB      string   `json:"tb"`
					Type    string   `json:"type"`
					Status  []string `json:"status"`
					Current bool     `json:"current"`
					Page    int      `json:"page"`
					Limit   *int     `json:"limit"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				opts := portal.SpecOptions{Query: a.Query, Type: a.Type, Statuses: a.Status, CurrentOnly: a.Current, Page: a.Page}
				if strings.TrimSpace(a.TB) != "" {
					body, err := pc.Specs().ResolveBody(a.TB)
					if err != nil {
						return "", err
					}
					opts.TBID = body.ID
				}
				page, err := pc.Specs().SearchSpecs(opts)
				if err != nil {
					return "", err
				}
				truncated := false
				if a.Limit != nil && *a.Limit > 0 && len(page.Specs) > *a.Limit {
					page.Specs, truncated = page.Specs[:*a.Limit], true
				}
				return marshal(struct {
					*portal.SpecPage
					Truncated bool `json:"truncated"`
				}{page, truncated})
			}),
		},
		{
			Name:        "etsi_standards_bodies",
			Description: "List the technical bodies the standards search can filter by (TBID and name): the vocabulary for the tb argument of etsi_standards_search. Public.",
			InputSchema: obj(map[string]any{
				"term": prop("string", false, "Keep only bodies whose name contains this text (case-insensitive)."),
			}),
			Handler: withClient(false, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					Term string `json:"term"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				filters, err := pc.Specs().Filters()
				if err != nil {
					return "", err
				}
				bodies := filters.Bodies
				if term := strings.ToLower(strings.TrimSpace(a.Term)); term != "" {
					bodies = bodies[:0]
					for _, b := range filters.Bodies {
						if strings.Contains(strings.ToLower(b.Name), term) {
							bodies = append(bodies, b)
						}
					}
				}
				return marshal(bodies)
			}),
		},
		{
			Name:        "etsi_workitem_draft",
			Description: "Download the member-only editable Word source (the draft) of a work item from the ETSI portal. Requires login (members, NSOs, STF members, rapporteurs, ETSI staff). Saved under <cache>/drafts/ unless output gives a file path; an existing file is kept unless refresh is set. Returns wki_id, file_path, file_name, file_size, cached. Not mutating on the portal.",
			InputSchema: obj(map[string]any{
				"wki_id":  prop("string", true, "Work item id, e.g. 63498 (from etsi_standards_search or etsi_workitems)."),
				"output":  prop("string", false, "Explicit file path to save to (default: the download cache, drafts/ folder)."),
				"refresh": prop("boolean", false, "Fetch again when the file is already there (default false)."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					WKIID   string `json:"wki_id"`
					Output  string `json:"output"`
					Refresh bool   `json:"refresh"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				body, name, err := pc.WorkItems().DownloadWordSource(a.WKIID)
				if err != nil {
					return "", err
				}
				dest := strings.TrimSpace(a.Output)
				if dest == "" {
					cacheRoot, err := d.resolveCacheRoot()
					if err != nil {
						return "", fmt.Errorf("resolving cache directory: %w", err)
					}
					dest = filepath.Join(cacheRoot, "drafts", name)
				}
				res := draftResult{WKIID: a.WKIID, FilePath: dest, FileName: filepath.Base(dest), FileSize: len(body)}
				if info, err := os.Stat(dest); err == nil && !a.Refresh {
					res.Cached, res.FileSize = true, int(info.Size())
					return marshal(res)
				}
				if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
					return "", fmt.Errorf("creating %s: %w", filepath.Dir(dest), err)
				}
				if err := os.WriteFile(dest, body, 0o644); err != nil {
					return "", fmt.Errorf("writing %s: %w", dest, err)
				}
				return marshal(res)
			}),
		},
		{
			Name:        "etsi_workitems",
			Description: "List work items (ETSI Work Programme) for one committee: code, title, version, status, next status, rapporteur, sub-committee. Requires login.",
			InputSchema: obj(map[string]any{
				"tc": prop("string", true, "Committee: numeric TBID or short code (e.g. 275 or STQ). Exactly one committee."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					TC string `json:"tc"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				tbid, err := portal.ResolveTC(a.TC)
				if err != nil {
					return "", err
				}
				items, err := pc.WorkItems().ListWorkItems(tbid)
				if err != nil {
					return "", err
				}
				return marshal(items)
			}),
		},
		{
			Name:        "etsi_tdoc_create",
			Description: "Create a new TDoc/contribution. Mutating; requires login and write permission for the meeting. Source and contact have no built-in default: pass them as arguments or configure the ETSI_SOURCE/ETSI_CONTACT environment variables or the profile settings file. The main contact is resolved against the form's dropdown options (a bare name like 'Jan Sample' matches the full option value via the name part, but a non-match or an ambiguous match fails with the available options listed). The work-item identifier accepts the numeric WKI id, the full option text, the WI code, or the parent standard; --wi is an alias for --wki.",
			InputSchema: obj(map[string]any{
				"meeting_id":         prop("integer", true, "Numeric meeting ID."),
				"tbid":               prop("integer", true, "Technical committee TBID (e.g. 275 for STQ)."),
				"type":               prop("integer", true, "Contribution type 1-10: 1=meeting agenda, 2=meeting report, 4=change request, 5=LS in, 6=LS out, 7=new draft, 8=new work item, 9=other, 10=board contribution."),
				"title":              strReq("Document title."),
				"source":             prop("string", false, "Source organisation (default: ETSI_SOURCE env or profile settings)."),
				"contact":            prop("string", false, "Main contact (default: ETSI_CONTACT env or profile settings); resolved against the form's hidddlMainContact options."),
				"abstract":           prop("string", false, "Abstract/description."),
				"long_name":          prop("string", false, "Long file name (auto-generated if empty)."),
				"source_type":        prop("string", false, "Source type."),
				"contribution_for":   prop("string", false, "Contribution for: rbForDecision, rbForDiscussion (default) or rbForInformation."),
				"wki":                prop("string", false, "Work item code or id: numeric WKI id (e.g. 78261), full option text (e.g. 'DTS/STQ-332 (TS 104 650)'), WI code (e.g. 'DTS/STQ-332'), or parent standard (e.g. 'TS 104 650'). A non-match or an ambiguous match fails with the available options listed."),
				"additional_contact": prop("string", false, "Free text for hidtxtAdditionalContactInfo (e.g. 'Alexander Samplemark, Jan Sample')."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					MeetingID         int    `json:"meeting_id"`
					TBID              int    `json:"tbid"`
					Type              int    `json:"type"`
					Title             string `json:"title"`
					Source            string `json:"source"`
					Contact           string `json:"contact"`
					Abstract          string `json:"abstract"`
					LongName          string `json:"long_name"`
					SourceType        string `json:"source_type"`
					ContributionFor   string `json:"contribution_for"`
					WKI               string `json:"wki"`
					AdditionalContact string `json:"additional_contact"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				if a.MeetingID == 0 {
					return "", fmt.Errorf("meeting_id is required")
				}
				if a.TBID == 0 {
					return "", fmt.Errorf("tbid is required")
				}
				if a.Title == "" {
					return "", fmt.Errorf("title is required")
				}
				if a.Type < 1 || a.Type > 10 {
					return "", fmt.Errorf("type must be 1-10, got %d", a.Type)
				}
				source, contact, err := d.resolveIdentity(a.Source, a.Contact)
				if err != nil {
					return "", err
				}
				contributionFor := a.ContributionFor
				if contributionFor == "" {
					contributionFor = "rbForDiscussion"
				}
				contribID, uid, err := pc.TDocs().CreateTDoc(portal.TDocCreateInput{
					MeetingID:         a.MeetingID,
					TBID:              a.TBID,
					Type:              portal.ContributionType(a.Type),
					Title:             a.Title,
					LongName:          a.LongName,
					Source:            source,
					SourceType:        a.SourceType,
					MainContact:       contact,
					ContributionFor:   contributionFor,
					Abstract:          a.Abstract,
					WorkItem:          a.WKI,
					AdditionalContact: a.AdditionalContact,
				})
				if err != nil {
					return "", err
				}
				return fmt.Sprintf(`{"contribution_id":%d,"uid":%q}`, contribID, uid), nil
			}),
		},
		{
			Name:        "etsi_tdoc_edit",
			Description: "Edit the metadata of an existing TDoc/contribution. Only provided fields change; omitted fields stay as-is. Mutating; requires login and write permission for the contribution's meeting. The work-item identifier accepts the numeric WKI id, the full option text, the WI code, or the parent standard; --wi is an alias for --wki.",
			InputSchema: obj(map[string]any{
				"contribution_id":    prop("integer", true, "Numeric contribution ID."),
				"title":              prop("string", false, "New title."),
				"abstract":           prop("string", false, "New abstract."),
				"long_name":          prop("string", false, "New long name."),
				"source":             prop("string", false, "New source organisation."),
				"status":             prop("string", false, "New status value (e.g. Noted)."),
				"wki":                prop("string", false, "New work item code or id (see etsi_tdoc_create for accepted forms)."),
				"additional_contact": prop("string", false, "New free text for hidtxtAdditionalContactInfo."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					ContributionID    int    `json:"contribution_id"`
					Title             string `json:"title"`
					Abstract          string `json:"abstract"`
					LongName          string `json:"long_name"`
					Source            string `json:"source"`
					Status            string `json:"status"`
					WKI               string `json:"wki"`
					AdditionalContact string `json:"additional_contact"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				if a.ContributionID == 0 {
					return "", fmt.Errorf("contribution_id is required")
				}
				if a.Title == "" && a.Abstract == "" && a.LongName == "" && a.Source == "" && a.Status == "" &&
					a.WKI == "" && a.AdditionalContact == "" {
					return "", fmt.Errorf("at least one field to edit is required (title, abstract, long_name, source, status, wki, additional_contact)")
				}
				if err := pc.TDocs().EditTDocProperties(portal.TDocEditInput{
					ContributionID:    a.ContributionID,
					Title:             a.Title,
					Abstract:          a.Abstract,
					LongName:          a.LongName,
					Source:            a.Source,
					Status:            a.Status,
					WorkItem:          a.WKI,
					AdditionalContact: a.AdditionalContact,
				}); err != nil {
					return "", err
				}
				return fmt.Sprintf(`{"updated":true,"contribution_id":%d}`, a.ContributionID), nil
			}),
		},
		{
			Name:        "etsi_tdoc_upload",
			Description: "Upload a file to an existing TDoc/contribution. Mutating; requires login and write permission for the contribution's meeting. file_path is a path on the machine running this tool; the stored filename is its base name. slug_title names the published file <UID>_<slug>.<ext> (the portal slugs the title at upload time); the document's title is restored afterwards.",
			InputSchema: obj(map[string]any{
				"contribution_id": prop("integer", true, "Numeric contribution ID."),
				"file_path":       strReq("Server-side path to the file to upload."),
				"slug_title":      prop("string", false, "Names the published file from this text (portal slug rule; title restored afterwards)"),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					ContributionID int    `json:"contribution_id"`
					FilePath       string `json:"file_path"`
					SlugTitle      string `json:"slug_title"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				if a.ContributionID == 0 {
					return "", fmt.Errorf("contribution_id is required")
				}
				if a.FilePath == "" {
					return "", fmt.Errorf("file_path is required")
				}
				var filename string
				var err error
				if a.SlugTitle != "" {
					filename, err = pc.TDocs().UploadFilePathWithTitle(a.ContributionID, a.FilePath, a.SlugTitle)
				} else {
					filename, err = pc.TDocs().UploadFilePath(a.ContributionID, a.FilePath)
				}
				if err != nil {
					return "", err
				}
				return fmt.Sprintf(`{"uploaded":true,"contribution_id":%d,"filename":%q}`, a.ContributionID, filename), nil
			}),
		},
		{
			Name:        "etsi_tdoc_revise",
			Description: "Create a child revision (r1, r2, ...) of an existing TDoc/contribution and land on it. Mutating; requires login and write permission for the contribution's meeting. Carries no file bytes: the child starts with NO payload, so upload into it with etsi_tdoc_upload afterwards. Fails loudly when the portal refuses (e.g. a revision is already reserved for the contribution), when nothing changed, or when the child unexpectedly already carries a payload. When the target's meeting has ENDED the result additionally carries an advisory `warning` (never an error, the call still succeeds) naming the project's ended-meeting rule and which side of its 2-3 week window the target is on.",
			InputSchema: obj(map[string]any{
				"contribution_id": prop("integer", true, "Numeric contribution ID to revise."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					ContributionID int `json:"contribution_id"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				if a.ContributionID == 0 {
					return "", fmt.Errorf("contribution_id is required")
				}
				rev, err := pc.TDocs().CreateRevision(a.ContributionID)
				if err != nil {
					return "", err
				}
				return marshal(rev)
			}),
		},
		{
			Name:        "etsi_tdoc_show",
			Description: "Show an existing TDoc/contribution's metadata (curated subset: contribution ID, UID, title, source, status, meeting, main contact, ...). Requires login.",
			InputSchema: obj(map[string]any{
				"contribution_id": prop("integer", true, "Numeric contribution ID."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					ContributionID int `json:"contribution_id"`
				}
				if err := parseArgs(raw, &a); err != nil {
					return "", err
				}
				if a.ContributionID == 0 {
					return "", fmt.Errorf("contribution_id is required")
				}
				meta, err := pc.TDocs().GetTDocMetadata(a.ContributionID)
				if err != nil {
					return "", err
				}
				return marshal(meta)
			}),
		},
	}
}

// ---- schema helpers -------------------------------------------------------

// prop builds a JSON Schema property definition.
func prop(typ string, required bool, description string) map[string]interface{} {
	m := map[string]interface{}{"type": typ}
	if required {
		m["required"] = true
	}
	if description != "" {
		m["description"] = description
	}
	return m
}

// strReq is a required string property.
func strReq(description string) map[string]interface{} {
	return prop("string", true, description)
}

// obj builds an object input schema from properties produced by prop/strReq.
// Properties flagged required:true are hoisted into the schema-level
// "required" array (per JSON Schema, not per property).
func obj(props map[string]any) map[string]interface{} {
	if props == nil {
		props = map[string]any{}
	}
	out := map[string]any{}
	var required []string
	for name, p := range props {
		pm, ok := p.(map[string]interface{})
		if !ok {
			pm = map[string]interface{}{}
		}
		if r, _ := pm["required"].(bool); r {
			delete(pm, "required")
			required = append(required, name)
		}
		out[name] = pm
	}
	sort.Strings(required)
	schema := map[string]interface{}{"type": "object", "properties": out}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

// ---- arg helpers ----------------------------------------------------------

// isNumeric reports whether s consists entirely of digits (a portal numeric
// TDoc ID). Display UIDs like "STQ(26)082029" need resolution instead.
func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// parseArgs unmarshals tool arguments into dst. Empty or JSON-null arguments
// leave dst at its zero value (tools then validate required fields).
func parseArgs(raw json.RawMessage, dst any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}

func marshal(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// draftResult is the JSON shape of etsi_workitem_draft.
type draftResult struct {
	WKIID    string `json:"wki_id"`
	FilePath string `json:"file_path"`
	FileName string `json:"file_name"`
	FileSize int    `json:"file_size"`
	Cached   bool   `json:"cached"`
}

// defaultSearchLimit caps etsi_documents_search results when limit is unset.
const defaultSearchLimit = 50

// resolveCommitteeScopes turns the tool's committee argument into TBIDs. An
// empty list means "every top-level committee" and yields no TBIDs, which is
// what SearchOptions expects. Every entry must resolve: a mistyped code is an
// error, never a silently narrower search.
func resolveCommitteeScopes(names []string) (tbids []int, scopes []string, err error) {
	seen := map[int]bool{}
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		tbid := portal.LookupCommitteeByName(name)
		if tbid == 0 {
			if n, convErr := strconv.Atoi(name); convErr == nil && n > 0 {
				tbid = n
			} else {
				return nil, nil, fmt.Errorf("unknown committee %q (use a committee code or a numeric TBID)", name)
			}
		}
		if seen[tbid] {
			continue
		}
		seen[tbid] = true
		tbids = append(tbids, tbid)
		scopes = append(scopes, portal.CommitteeName(tbid))
	}
	return tbids, scopes, nil
}
