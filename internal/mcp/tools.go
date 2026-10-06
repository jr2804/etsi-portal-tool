// Package mcp — tool registry. Tools are thin, typed wrappers over the
// existing internal/portal client; session/credential wiring is injected by
// the CLI package via Deps so this package stays free of secretspec/vault
// concerns.
package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/version"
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
			Name:        "etsi_tdoc_list",
			Description: "List TDoc contributions for a meeting (HTML scraping). tc: TBID or short code; meeting_id: numeric meeting ID. Public.",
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
				tdocs, err := pc.Documents().ListTDocsHTTP(tbid, fmt.Sprintf("%d", a.MeetingID))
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
			Description: "Download a TDoc document file (PDF/zip/doc) by UID and write it to disk. The file is written to output (default: the portal-provided filename in the current working directory); the binary is never embedded in the tool result — it returns {path, filename, bytes}. Requires login.",
			InputSchema: obj(map[string]any{
				"uid":    prop("string", true, "TDoc UID: numeric ID (\"339450\") or display UID (\"STQ(26)082029\")."),
				"output": prop("string", false, "Output file path (default: portal-provided filename in the working directory)."),
			}),
			Handler: withClient(true, func(raw json.RawMessage, pc *portal.Client) (string, error) {
				var a struct {
					UID    string `json:"uid"`
					Output string `json:"output"`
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
				data, filename, err := pc.Documents().DownloadTDoc(numeric)
				if err != nil {
					return "", err
				}
				outPath := a.Output
				if outPath == "" {
					outPath = filename
				}
				if err := os.WriteFile(outPath, data, 0644); err != nil {
					return "", fmt.Errorf("writing %s: %w", outPath, err)
				}
				return marshal(struct {
					Path     string `json:"path"`
					Filename string `json:"filename"`
					Bytes    int    `json:"bytes"`
				}{Path: outPath, Filename: filename, Bytes: len(data)})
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
			Name:        "etsi_meeting_permissions",
			Description: "Show the write-permission flags the portal reports for the current user for a meeting (CanWrite, CanSharepointWrite, SharepointWriteStatus per item). These flags gate tdoc create/edit/upload. Requires login.",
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
				perms, err := pc.Meetings().GetPermissions(a.MeetingID)
				if err != nil {
					return "", err
				}
				return marshal(perms)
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
