// Package portal: participants discovery.
//
// Source of truth: a DevTools HAR captured live on 2026-10-14 from an
// authenticated chair session (the capture lives gitignored under tmp/, and
// its contents must never be pasted into tracked files - rosters carry
// personal data). The portal loads the chair's roster in a single POST to
// /webservices/Rest/Meetings.svc/GetParticipants on the page
// https://portal.etsi.org/Meetings.aspx#/meeting?MtgId=<N> . The response is a
// bare JSON array (not the WCF {"d":[...]} wrapper). The CLI and the MCP tool
// call the same endpoint; no browser is involved at runtime.
package portal

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// PresenceType enumerates the portal's PresenceType integer codes. The
// portal returns 1 for online and 2 for face-to-face (live-verified on
// STQ#83 = 84544, 2026-10-15: 5 online / 10 f2f; the earlier comment had
// these inverted, see the live probe behind bd etsi-oht). The portal's
// GetParticipants endpoint IGNORES the PresenceType field in the request
// body (returns the full roster for any value 0..5), so the filter is
// applied client-side after the call.
const (
	PresenceTypeOnline     = 1
	PresenceTypeFaceToFace = 2
)

// PresenceStatus enumerates the portal's PresenceStatus integer codes. 0 =
// registered but not checked in; 1 = checked in / attended. The chair's page
// shows the registered-vs-attended split as separate counters.
const (
	PresenceStatusNotAttended = 0
	PresenceStatusAttended    = 1
)

// ParticipantService provides access to the per-meeting participants roster
// via the Meetings.svc REST API.
type ParticipantService struct {
	client *Client
}

// Organisation is the nested payload for both HiringOrganisation and
// RepresentingOrganisation on a Participant. Both fields are independently
// nullable (a delegate may have a hiring org but no representing org, or
// vice versa). The struct covers every field the portal emits; the Statuses
// array is preserved verbatim (the CLI's --json output should not mangle it).
type Organisation struct {
	ID        int         `json:"Id"`
	Name      string      `json:"Name"`
	ShortName string      `json:"ShortName"`
	Country   *Country    `json:"Country"`
	Statuses  []OrgStatus `json:"Statuses"`
}

// Country is a two-field ISO country descriptor.
type Country struct {
	Code string `json:"Code"` // ISO-3166-1 alpha-2, e.g. "GR"
	Name string `json:"Name"` // "GREECE"
}

// OrgStatus is the membership status a TB-Official organisation holds in
// this committee. A delegate's representing org typically has one entry.
type OrgStatus struct {
	Category    string `json:"Category"` // "ADMIN" | "OBSERVER" | "HONORARY" | ...
	Code        string `json:"Code"`     // "MEMBER" | "OBSERVER" | "HONORARY" | ...
	Description string `json:"Description"`
	Order       int    `json:"Order"`
}

// RoleInfo describes the meeting role the participant holds. Key is a
// server-side numeric handle used for filtering; it is null on the wire for
// the current portal build, so it is a pointer.
type RoleInfo struct {
	Code      string `json:"Code"` // "Delegate" | "Chairman" | "ViceChairman" | "Staff"
	Name      string `json:"Name"` // human-readable label
	BadgeName string `json:"BadgeName"`
	Colour    string `json:"Colour"` // hex colour used by the chair's UI
	Key       *int   `json:"Key"`
}

// DotNetDate is a time.Time that round-trips the portal's
// /Date(<unixMs><signHHMM>)/ JSON format. Used for RegistrationDate and
// LastPresenceConfirmationDate. The portal uses unix milliseconds plus a
// numeric timezone offset (no colon). MarshalJSON emits RFC3339 for clean
// MCP and CLI --json output.
type DotNetDate struct {
	time.Time
}

// UnmarshalJSON accepts the portal's /Date(<ms><signHHMM>)/ payload. The
// portal emits it as a JSON string with escaped slashes
// ("\/Date(1790578397917+0200)\/"), which is valid JSON; json.Unmarshal
// passes those raw bytes through, so decode the JSON string first to resolve
// the \/ escapes, then parse the .NET date form.
//
// An empty string or literal null yields the zero time. RFC3339 strings are
// also accepted (forward-compat with future portal responses).
func (d *DotNetDate) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		d.Time = time.Time{}
		return nil
	}
	// Decode the JSON string value, resolving escapes (\/ -> /, \uXXXX, ...).
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("dotnetdate: not a JSON string (%s): %w", raw, err)
	}
	s = strings.TrimSpace(s)
	if s == "" {
		d.Time = time.Time{}
		return nil
	}
	const prefix, suffix = "/Date(", ")/"
	if !strings.HasPrefix(s, prefix) || !strings.HasSuffix(s, suffix) {
		// Try plain RFC3339 as a fallback.
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return fmt.Errorf("dotnetdate: cannot parse %q", s)
		}
		d.Time = t
		return nil
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(s, prefix), suffix)
	// inner looks like "1790578397917+0200" or "1790578397917".
	digits := inner
	tz := ""
	for i, r := range inner {
		if r == '+' || r == '-' {
			if i == 0 {
				break
			}
			ms, err := strconv.ParseInt(inner[:i], 10, 64)
			if err != nil {
				return fmt.Errorf("dotnetdate: bad ms in %q: %w", s, err)
			}
			tz = inner[i:]
			d.Time = time.UnixMilli(ms).In(parsePortalTZ(tz))
			return nil
		}
	}
	// No timezone suffix: treat as UTC.
	ms, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return fmt.Errorf("dotnetdate: bad ms in %q: %w", s, err)
	}
	d.Time = time.UnixMilli(ms).UTC()
	return nil
}

// MarshalJSON emits RFC3339; the zero time is null.
func (d DotNetDate) MarshalJSON() ([]byte, error) {
	if d.Time.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(d.Time.UTC().Format(time.RFC3339))
}

// parsePortalTZ parses the portal's numeric offset "+0200" or "-0500" into a
// fixed time.Location. Falls back to UTC on parse error.
func parsePortalTZ(s string) *time.Location {
	if len(s) != 5 {
		return time.UTC
	}
	sign := 1
	switch s[0] {
	case '+':
		sign = 1
	case '-':
		sign = -1
	default:
		return time.UTC
	}
	h, err1 := strconv.Atoi(s[1:3])
	m, err2 := strconv.Atoi(s[3:5])
	if err1 != nil || err2 != nil {
		return time.UTC
	}
	return time.FixedZone("Portal", sign*(h*3600+m*60))
}

// Participant is one row in the chair's per-meeting roster. The field set
// matches the wire payload verbatim (the chair's UI is the source of truth;
// the CLI/MCP tool exposes the same fields so the operator can filter /
// re-export without re-hitting the portal).
//
// This type is a data contract, not a place for fixtures: never embed a real
// participant record in a doc comment or a test (see participant_test.go and
// .agents/POLICIES.md).
type Participant struct {
	// Identity.
	ParticipantID int     `json:"ParticipantId"`
	PersonID      int     `json:"PersonId"`
	Firstname     string  `json:"Firstname"`
	Lastname      string  `json:"Lastname"`
	Title         string  `json:"Title"` // "Dr." | "" | ...
	Email         string  `json:"Email"`
	MobilePhone   string  `json:"MobilePhone"`
	EOL           *string `json:"EOL"`
	ActiveUser    bool    `json:"ActiveUser"`

	// FreeText is the per-meeting note the participant entered during
	// registration (dietary needs, comments, ...). Nullable.
	FreeText *string `json:"FreeText"`

	// JobTitle is the participant's role title at their organisation.
	// Nullable.
	JobTitle *string `json:"JobTitle"`

	// Organisations. Both are nullable. For a standard delegate, the two
	// are equal; for ETSI Staff or invited guests they may differ.
	HiringOrganisation       *Organisation `json:"HiringOrganisation"`
	RepresentingOrganisation *Organisation `json:"RepresentingOrganisation"`

	// Role. Always present (null only for unregistered placeholders, which
	// never appear in GetParticipants output).
	Role *RoleInfo `json:"Role"`

	// Presence. PresenceType is the registration mode (1 = f2f, 2 = online).
	// PresenceStatus is the check-in state (0 = not attended, 1 = attended).
	PresenceType   int `json:"PresenceType"`
	PresenceStatus int `json:"PresenceStatus"`

	// Registration metadata. RegistrantKey is the portal's join token;
	// null for direct registrants (non-invitation flow). Token is the
	// per-record management token used by chair tools.
	RegistrantKey    *string    `json:"RegistrantKey"`
	RegistrationDate DotNetDate `json:"RegistrationDate"`
	Token            string     `json:"Token"`

	// LastPresenceConfirmation* are populated once the participant confirms
	// their presence via the link in the chair's email. Both nullable in the
	// sense of zero DotNetDate.
	LastPresenceConfirmationBy   *string     `json:"LastPresenceConfirmationBy"`
	LastPresenceConfirmationDate *DotNetDate `json:"LastPresenceConfirmationDate"`
}

// ListParticipantsOptions filters the participants query. Nil / zero values
// mean "no filter" — the portal returns the full roster for the meeting.
// PresenceType and Role match the integer / string codes in the wire
// payload; see PresenceType* and RoleInfo.Code constants.
type ListParticipantsOptions struct {
	// ResultsPerPage is the page size; 0 defaults to 50 (matches the SPA).
	ResultsPerPage int
	// StartRow is the pagination offset; 0 is the first row.
	StartRow int
	// PresenceType filters by registration mode (PresenceTypeFaceToFace or
	// PresenceTypeOnline). 0 means "all".
	PresenceType int
	// PresenceStatus filters by check-in state (PresenceStatusNotAttended /
	// PresenceStatusAttended). 0 means "all".
	PresenceStatus int
	// Role filters by role code ("Delegate" | "Chairman" | "ViceChairman" |
	// "Staff" | ...). Empty means "all".
	Role string
	// Limit caps the total returned count. 0 means no cap. Pagination is
	// automatic when Limit exceeds ResultsPerPage.
	Limit int
}

// getParticipantsInput is the wire body for the GetParticipants POST. The
// outer key (getParticipantsInput) is the portal's convention; see the
// GetMeetings / GetRegistration implementations for the same pattern.
type getParticipantsInput struct {
	MeetingID      int     `json:"MeetingId"`
	ResultsPerPage int     `json:"ResultsPerPage"`
	StartRow       int     `json:"StartRow"`
	PresenceType   *int    `json:"PresenceType"`   // null = no filter
	PresenceStatus *int    `json:"PresenceStatus"` // null = no filter
	Role           *string `json:"Role"`           // null = no filter
}

// getParticipantsRequest wraps getParticipantsInput under the portal's
// expected top-level key.
type getParticipantsRequest struct {
	GetParticipantsInput getParticipantsInput `json:"getParticipantsInput"`
}

// maxParticipantsPages bounds automatic pagination. The portal paginates at
// ResultsPerPage; a large plenary meeting can exceed a thousand regitrations,
// which still fits well inside maxParticipantsPages * 50.
const maxParticipantsPages = 100

// List returns the per-meeting roster for meetingID. The endpoint is
// authenticated (the chair / vice-chair must be logged in); ensureSession
// must have been called first via the standard login flow.
//
// With no options (nil), returns the full roster of the first 50 participants.
// Use opts to page, filter by role / presence, or cap the result size.
func (s *ParticipantService) List(meetingID int, opts *ListParticipantsOptions) ([]Participant, error) {
	if meetingID <= 0 {
		return nil, fmt.Errorf("meeting ID must be positive, got %d", meetingID)
	}

	if opts == nil {
		opts = &ListParticipantsOptions{}
	}
	pageSize := opts.ResultsPerPage
	if pageSize <= 0 {
		pageSize = 50 // matches the SPA's default for the chair's view
	}

	reqURL := s.client.authURL(meetingsAPIPath + "/GetParticipants")
	var all []Participant
	for page := 0; page < maxParticipantsPages; page++ {
		currentPageSize := pageSize
		if opts.Limit > 0 {
			remaining := opts.Limit - len(all)
			if remaining <= 0 {
				break
			}
			if remaining < currentPageSize {
				currentPageSize = remaining
			}
		}

		payload := getParticipantsRequest{
			GetParticipantsInput: getParticipantsInput{
				MeetingID:      meetingID,
				ResultsPerPage: currentPageSize,
				StartRow:       opts.StartRow + page*pageSize,
				// Portal's "no filter" sentinel is JSON null, not empty string / 0.
				PresenceType:   nullIfZero(opts.PresenceType),
				PresenceStatus: nullIfZero(opts.PresenceStatus),
				Role:           nullIfEmpty(opts.Role),
			},
		}

		body, err := s.client.doPostJSON(reqURL, payload)
		if err != nil {
			return nil, fmt.Errorf("list participants for meeting %d: %w", meetingID, err)
		}

		// Response is a bare JSON array (not the WCF wrapper).
		var pageItems []Participant
		if err := json.Unmarshal(body, &pageItems); err != nil {
			return nil, fmt.Errorf("parsing participants response: %w (body: %s)", err, truncate(string(body), 200))
		}
		// Client-side filter: the portal ignores our PresenceType (verified live
		// 2026-10-15), so apply it here. Cheap: a meeting roster is bounded.
		if opts.PresenceType != 0 {
			filtered := pageItems[:0]
			for _, p := range pageItems {
				if p.PresenceType == opts.PresenceType {
					filtered = append(filtered, p)
				}
			}
			pageItems = filtered
		}
		all = append(all, pageItems...)

		// Partial page → done. (The portal returns fewer than ResultsPerPage
		// rows when the list is exhausted.)
		if len(pageItems) < currentPageSize {
			break
		}
		// Respect an explicit Limit.
		if opts.Limit > 0 && len(all) >= opts.Limit {
			all = all[:opts.Limit]
			break
		}
	}
	return all, nil
}

// nullIfZero returns a pointer to n only when n != 0 (otherwise nil so the
// JSON marshal produces null, which is the portal's "no filter" sentinel).
func nullIfZero(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

// nullIfEmpty is the string counterpart of nullIfZero.
func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
