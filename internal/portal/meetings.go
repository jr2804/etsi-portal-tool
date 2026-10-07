package portal

import (
	"encoding/json"
	"fmt"
	"time"
)

// MeetingsAPI path for the REST service.
const meetingsAPIPath = "/webservices/Rest/Meetings.svc"

// MeetingService provides access to ETSI meeting data via the Meetings.svc REST API.
type MeetingService struct {
	client *Client
}

// MeetingListItem is an item returned by GetMeetings.
//
// Field names and JSON tags match the actual Meetings.svc response (the portal
// returns a bare JSON array, not the {"d":[...]} WCF wrapper). Only fields the
// CLI uses are strongly typed; the full payload is far larger.
type MeetingListItem struct {
	ID            int    `json:"Id"`
	TBID          int    `json:"TBId"`
	TB            string `json:"TB"`
	Title         string `json:"Title"`
	ShortTitle    string `json:"ShortTitle"`
	Type          string `json:"Type"`          // e.g. "PL" (plenary)
	MeetingPeriod string `json:"MeetingPeriod"` // e.g. "ONGOING"
	Status        string `json:"Status"`
	Location      string `json:"Location"`
	Country       string `json:"Country"`
	StartDate     string `json:"StartDate"` // "2006-01-02 15:04:05"
	EndDate       string `json:"EndDate"`
	DocCount      int    `json:"DocCount"`
	Registered    bool   `json:"Registered"`
}

// ListMeetingsOptions controls a GetMeetings query.
type ListMeetingsOptions struct {
	// IncludeChildTbs requests meetings for the given bodies and all their
	// sub-committees (server-side; equivalent to the portal's recursive view).
	IncludeChildTbs bool
	// IncludePast expands the date window to the past. When false (default),
	// only upcoming/ongoing meetings are returned.
	IncludePast bool
	// ResultsPerPage is the page size; 0 defaults to 100. Paging is handled
	// automatically until a partial page is returned.
	ResultsPerPage int
	// StartDate limits results to meetings starting on or after this date.
	// Format: "2006-01-02". Empty means use the default (today for upcoming,
	// 2000-01-01 when IncludePast is true).
	StartDate string
	// EndDate limits results to meetings ending on or before this date.
	// Format: "2006-01-02". Empty means far future (2100-01-01).
	EndDate string
	// Limit caps the number of returned meetings. 0 means no limit.
	Limit int
}

// getMeetingsInput is the JSON body for GetMeetings. The outer wrapper key is
// "getMeetingsInput" (reverse-engineered from the portal SPA bundle at
// /webservices/client/Meetings/application.min.js). The committee is supplied
// as a Tbs array; pagination via StartRow/ResultsPerPage.
type getMeetingsInput struct {
	StartRow             int     `json:"StartRow"`
	ResultsPerPage       int     `json:"ResultsPerPage"`
	SortBy               string  `json:"SortBy"`
	SortAscending        bool    `json:"SortAscending"`
	StartDate            *string `json:"StartDate,omitempty"` // "2006-01-02 15:04:05"
	EndDate              *string `json:"EndDate,omitempty"`
	Tbs                  []int   `json:"Tbs"`
	IncludeChildTbs      bool    `json:"IncludeChildTbs"`
	IncludeNonTBMeetings bool    `json:"IncludeNonTBMeetings"`
}

type getMeetingsRequest struct {
	GetMeetingsInput getMeetingsInput `json:"getMeetingsInput"`
}

// maxMeetingsPages bounds automatic pagination to avoid runaway loops against
// unexpected portal responses.
const maxMeetingsPages = 200

// ListMeetings retrieves meetings for one or more committees (TBIDs).
//
// The endpoint is unauthenticated (public). With IncludeChildTbs the server
// expands each parent to its sub-committees, so callers should pass top-level
// TBIDs rather than pre-expanding them client-side.
func (s *MeetingService) ListMeetings(tbids []int, opts ListMeetingsOptions) ([]MeetingListItem, error) {
	if len(tbids) == 0 {
		return nil, fmt.Errorf("no TBIDs provided")
	}
	pageSize := opts.ResultsPerPage
	if pageSize <= 0 {
		pageSize = 100
	}

	// Default window: upcoming = start-of-today → far future. With IncludePast,
	// open the window to the distant past so all meetings are returned. (Null
	// dates return only currently-ongoing meetings, which is not what "upcoming"
	// means to a delegate.)
	const farFuture = "2100-01-01 00:00:00"
	now := time.Now()
	var startDate string
	if opts.StartDate != "" {
		// User explicitly provided a start date.
		t, err := time.Parse("2006-01-02", opts.StartDate)
		if err == nil {
			startDate = t.Format("2006-01-02 15:04:05")
		} else {
			// Fallback: try parsing as full datetime.
			startDate = opts.StartDate
		}
	} else if opts.IncludePast {
		startDate = "2000-01-01 00:00:00"
	} else {
		start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Format("2006-01-02 15:04:05")
		startDate = start
	}

	var endDate string
	if opts.EndDate != "" {
		t, err := time.Parse("2006-01-02", opts.EndDate)
		if err == nil {
			endDate = t.Format("2006-01-02 15:04:05")
		} else {
			endDate = opts.EndDate
		}
	} else {
		endDate = farFuture
	}

	reqURL := s.client.authURL(meetingsAPIPath + "/GetMeetings")
	var all []MeetingListItem
	for page := 0; page < maxMeetingsPages; page++ {
		// If limit is set, adjust page size to avoid over-fetching.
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

		payload := getMeetingsRequest{
			GetMeetingsInput: getMeetingsInput{
				StartRow:             page * pageSize,
				ResultsPerPage:       currentPageSize,
				SortBy:               "Date",
				SortAscending:        false,
				StartDate:            &startDate,
				EndDate:              &endDate,
				Tbs:                  tbids,
				IncludeChildTbs:      opts.IncludeChildTbs,
				IncludeNonTBMeetings: false,
			},
		}

		body, err := s.client.doPostJSON(reqURL, payload)
		if err != nil {
			return nil, fmt.Errorf("list meetings for TBID %v: %w", tbids, err)
		}

		// Response is a bare JSON array (not the {"d":[...]} WCF wrapper).
		var pageItems []MeetingListItem
		if err := json.Unmarshal(body, &pageItems); err != nil {
			return nil, fmt.Errorf("parsing meetings response: %w (body: %s)", err, truncate(string(body), 200))
		}
		all = append(all, pageItems...)

		if len(pageItems) < currentPageSize {
			break // partial page → done
		}

		// If we hit the limit, stop paginating.
		if opts.Limit > 0 && len(all) >= opts.Limit {
			all = all[:opts.Limit]
			break
		}
	}
	return all, nil
}

// GetMeeting retrieves a single meeting by ID for a given committee.
// Uses the ListMeetings API and filters client-side.
func (s *MeetingService) GetMeeting(tbid, meetingID int) (*MeetingListItem, error) {
	meetings, err := s.ListMeetings([]int{tbid}, ListMeetingsOptions{
		IncludePast: true,
	})
	if err != nil {
		return nil, fmt.Errorf("listing meetings to find ID %d: %w", meetingID, err)
	}

	for _, m := range meetings {
		if m.ID == meetingID {
			return &m, nil
		}
	}
	return nil, fmt.Errorf("meeting %d not found for TBID %d", meetingID, tbid)
}

// PermissionInfo describes one permission record reported by GetPermissions.
// NOTE: field names come from the original M2 reverse engineering and have not
// been verified against a non-empty response (this account currently receives
// an empty list), so treat them as provisional.
type PermissionInfo struct {
	ItemID                int    `json:"ItemID"`
	CanWrite              bool   `json:"CanWrite"`
	CanSharepointWrite    bool   `json:"CanSharepointWrite"`
	SharepointWriteStatus string `json:"SharepointWriteStatus"`
}

// GetPermissions retrieves user permissions for a meeting.
// GetPermissions returns the permission records the portal holds for the
// current user (Meetings.svc/GetPermissions).
//
// Contract (verified live 2026-10-07): the service takes NO request body — the
// portal's own SPA calls it bare — and answers with a bare JSON array (an empty
// array means the user has no permission records). Passing a meetingId body is
// ignored, so this is a user-scoped view, not a per-meeting query: callers that
// care about one meeting filter the records by ItemID themselves (see CanWrite).
func (s *MeetingService) GetPermissions() ([]PermissionInfo, error) {
	url := s.client.authURL(meetingsAPIPath + "/GetPermissions")

	body, err := s.client.doPostJSON(url, nil)
	if err != nil {
		return nil, fmt.Errorf("getting permissions: %w", err)
	}

	// Bare JSON array, not the {"d":[...]} WCF wrapper.
	var perms []PermissionInfo
	if err := json.Unmarshal(body, &perms); err != nil {
		return nil, fmt.Errorf("parsing permissions response: %w", err)
	}
	return perms, nil
}

// CanWrite reports whether the authenticated user may write to the given
// meeting, based on the permission records GetPermissions returns.
//
// The records are user-scoped, so the lookup is by ItemID:
//
//   - a record for this meeting is authoritative — its CanWrite decides;
//   - no record at all (the common case today: the portal returns an empty list)
//     means "not stated", NOT "denied": returning false there would block
//     legitimate writes for every user without explicit records, so it reports
//     true and lets the portal reject the write itself.
func (s *MeetingService) CanWrite(meetingID int) (bool, error) {
	perms, err := s.GetPermissions()
	if err != nil {
		return false, err
	}
	for _, p := range perms {
		if p.ItemID == meetingID {
			return p.CanWrite, nil
		}
	}
	return true, nil
}

// RegistrationInfo contains the full meeting registration state.
type RegistrationInfo struct {
	MeetingID            int    `json:"Id"`
	Title                string `json:"Title"`
	ShortTitle           string `json:"ShortTitle"`
	TB                   string `json:"TB"`
	TBID                 int    `json:"TBId"`
	Type                 string `json:"Type"`
	MeetingPeriod        string `json:"MeetingPeriod"`
	Location             string `json:"Location"`
	Country              string `json:"Country"`
	StartDate            string `json:"StartDate"`
	EndDate              string `json:"EndDate"`
	AllowedToRegister    bool   `json:"AllowedToRegister"`
	AllowedToDeregister  bool   `json:"AllowedToDeregister"`
	Registered           bool   `json:"Registered"`
	PresenceStatus       *int   `json:"PresenceStatus"`
	UserPresenceType     *int   `json:"UserPresenceType"`
	RecordOwnPresenceAllowed bool `json:"RecordOwnPresenceAllowed"`
	OnlineMeetingURL     string `json:"OnlineMeetingURL"`
	PersonalOnlineMeetingURL string `json:"PersonalOnlineMeetingURL,omitempty"`
	OnlineMeetingProvider string `json:"OnlineMeetingProvider"`
	RegistrationStartDate string `json:"RegistrationStartDate"`
	ContributionAllowed  bool   `json:"ContributionAllowed"`
	DocCount             int    `json:"DocCount"`
	AttendeesOnline      int    `json:"AttendeesOnline"`
	Attendeesf2f         int    `json:"Attendeesf2f"`
	CheckInDate          string `json:"CheckInDate"`
	Status               string `json:"Status"`
}

// getRegistrationResponse wraps the GetRegistration endpoint response.
type getRegistrationResponse struct {
	Meeting RegistrationInfo `json:"Meeting"`
}

// GetRegistration retrieves the full registration info for a meeting.
func (s *MeetingService) GetRegistration(meetingID int) (*RegistrationInfo, error) {
	url := s.client.authURL(meetingsAPIPath + "/GetRegistration")
	payload := map[string]int{"meetingId": meetingID}

	body, err := s.client.doPostJSON(url, payload)
	if err != nil {
		return nil, fmt.Errorf("get registration for meeting %d: %w", meetingID, err)
	}

	var resp getRegistrationResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing registration response: %w", err)
	}
	return &resp.Meeting, nil
}

// RegisterForMeeting registers the current user for a meeting.
// Uses the Register REST endpoint with the user's organisation and role.
// Returns the registration response (list of registration results).
func (s *MeetingService) RegisterForMeeting(meetingID int) (bool, error) {
	url := s.client.authURL(meetingsAPIPath + "/Register")

	// First get the person data to find the organisation ID.
	person, err := s.GetPersonData()
	if err != nil {
		return false, fmt.Errorf("get person data for registration: %w", err)
	}

	payload := map[string]interface{}{
		"registerInput": map[string]interface{}{
			"MeetingRegisterInputs": []map[string]interface{}{
				{
					"MeetingId":                    meetingID,
					"PresenceStatus":               1,
					"RepresentingOrganisationId":   person.OrgaID,
					"MembershipType":               nil,
					"OrgcCodeSelected":             nil,
					"Role":                        nil,
					"PresenceType":                2,
					"PaymentAccess":               nil,
					"NbDaysPayment":               nil,
					"AccessibilityRequirementsList": []interface{}{},
					"OtherAccessibilityRequirement": "",
					"HasAccessibilityNeeds":        false,
				},
			},
			"PersonId": person.PersonID,
		},
	}

	body, err := s.client.doPostJSON(url, payload)
	if err != nil {
		return false, fmt.Errorf("register for meeting %d: %w", meetingID, err)
	}

	// Response is an array of registration results.
	var results []struct {
		MeetingID int  `json:"MeetingId"`
		Registered bool `json:"Registered"`
	}
	if err := json.Unmarshal(body, &results); err != nil {
		return false, fmt.Errorf("parsing registration response: %w", err)
	}

	for _, r := range results {
		if r.MeetingID == meetingID {
			return r.Registered, nil
		}
	}
	return false, fmt.Errorf("meeting %d not found in registration response", meetingID)
}

// UnregisterFromMeeting deregisters from a meeting.
// meetingUserPresenceIDs lists which presence records to deregister.
// For simple deregistration, pass an empty slice.
func (s *MeetingService) UnregisterFromMeeting(meetingID int, presenceIDs []int) error {
	ids := ""
	for i, id := range presenceIDs {
		if i > 0 {
			ids += ","
		}
		ids += fmt.Sprintf("%d", id)
	}

	url := fmt.Sprintf("%s?MtgId=%d&token=&meetingUserPresenceIds=%s",
		s.client.authURL(meetingsAPIPath+"/Deregister"), meetingID, ids)
	_, err := s.client.doGet(url)
	if err != nil {
		return fmt.Errorf("deregister from meeting %d: %w", meetingID, err)
	}
	return nil
}

// GetPersonData returns the logged-in user's person data.
type PersonData struct {
	PersonID  int    `json:"PersonID"`
	Email     string `json:"Email"`
	Firstname string `json:"Firstname"`
	Lastname  string `json:"Lastname"`
	Title     string `json:"Title"`
	OrgaName  string `json:"OrgaName"`
	OrgaID    int    `json:"OrgaId"`
	Username  string `json:"Username"`
}

// GetPersonData retrieves the current user's person data.
func (s *MeetingService) GetPersonData() (*PersonData, error) {
	url := s.client.authURL(meetingsAPIPath + "/GetPersonData")

	body, err := s.client.doPostJSON(url, map[string]interface{}{})
	if err != nil {
		return nil, fmt.Errorf("get person data: %w", err)
	}

	var data PersonData
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, fmt.Errorf("parsing person data: %w", err)
	}
	return &data, nil
}

// IsLoggedIn checks whether the current session is authenticated.
// Delegates to auth.Client.VerifySession for reliable checking.
func (s *MeetingService) IsLoggedIn() (bool, error) {
	err := s.client.VerifySession()
	if err != nil {
		return false, nil // session not active — not an error in IsLoggedIn semantics
	}
	return true, nil
}

// Role represents a meeting role (Delegate, Chair, Vice Chair, Secretary, etc.).
type Role struct {
	Code     string `json:"Code"`
	Key      int    `json:"Key"`
	Name     string `json:"Name"`
	Selected bool   `json:"Selected"`
}

// GetRoles retrieves available roles for a meeting.
func (s *MeetingService) GetRoles(meetingID int) ([]Role, error) {
	url := s.client.authURL(meetingsAPIPath + "/GetRoles")
	payload := map[string]int{"meetingId": meetingID}

	body, err := s.client.doPostJSON(url, payload)
	if err != nil {
		return nil, fmt.Errorf("get roles for meeting %d: %w", meetingID, err)
	}

	var roles []Role
	if err := json.Unmarshal(body, &roles); err != nil {
		return nil, fmt.Errorf("parsing roles response: %w", err)
	}
	return roles, nil
}
