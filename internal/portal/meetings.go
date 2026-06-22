package portal

import (
	"encoding/json"
	"fmt"
)

// MeetingsAPI path for the REST service.
const meetingsAPIPath = "/webservices/Rest/Meetings.svc"

// MeetingService provides access to ETSI meeting data via the Meetings.svc REST API.
type MeetingService struct {
	client *Client
}

// MeetingListItem is an item returned by GetMeetings.\n// The "d\"/"Data" wrapper is stripped by the JSON response parser.
type MeetingListItem struct {
	ID                  int    `json:"ID"`
	ParentID            int    `json:"ParentID"`
	Tbid                int    `json:"TBID"`
	Title               string `json:"Title"`
	Description         string `json:"Description"`
	Venue               string `json:"Venue"`
	Location            string `json:"Location"`
	StartDate           string `json:"StartDate"`
	EndDate             string `json:"EndDate"`
	CreationDate        string `json:"CreationDate"`
	IsPrivate           bool   `json:"isPrivate"`
	SharepointID        int    `json:"SharepointID"`
	Status              int    `json:"Status"`
	StatusDescription   string `json:"StatusDescription"`
	IsPastEvent         bool   `json:"isPastEvent"`
	MeetingType         string `json:"MeetingType"`
	ShowDocUserList     bool   `json:"showDocUserList"`
	WPStatus            string `json:"WPStatus"`
	InitialStatusName   string `json:"InitialStatusName"`
}

// getMeetingsRequest is the JSON body for GetMeetings.
type getMeetingsRequest struct {
	Tbid int `json:"tbid"`
}

// GetMeetingsResponse is the raw JSON response wrapper from Meetings.svc/GetMeetings.
type getMeetingsResponse struct {
	Data []MeetingListItem `json:"d"`
}

// ListMeetings retrieves all meetings for a given committee (TBID).
func (s *MeetingService) ListMeetings(tbid int) ([]MeetingListItem, error) {
	url := s.client.authURL(meetingsAPIPath + "/GetMeetings")
	payload := getMeetingsRequest{Tbid: tbid}

	body, err := s.client.doPostJSON(url, payload)
	if err != nil {
		return nil, fmt.Errorf("list meetings for TBID %d: %w", tbid, err)
	}

	var resp getMeetingsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing meetings response: %w", err)
	}
	return resp.Data, nil
}

// GetPermissions returns the user's permissions for a meeting.
type GetPermissionsRequest struct {
	MeetingID int `json:"meetingId"`
	ItemID    int `json:"itemId,omitempty"`
}

type PermissionInfo struct {
	ItemID                int    `json:"ItemID"`
	CanWrite              bool   `json:"CanWrite"`
	CanSharepointWrite    bool   `json:"CanSharepointWrite"`
	SharepointWriteStatus string `json:"SharepointWriteStatus"`
}

type getPermissionsResponse struct {
	Data []PermissionInfo `json:"d"`
}

// GetPermissions retrieves user permissions for a meeting.
func (s *MeetingService) GetPermissions(meetingID int) ([]PermissionInfo, error) {
	url := s.client.authURL(meetingsAPIPath + "/GetPermissions")
	payload := GetPermissionsRequest{MeetingID: meetingID}

	body, err := s.client.doPostJSON(url, payload)
	if err != nil {
		return nil, fmt.Errorf("get permissions for meeting %d: %w", meetingID, err)
	}

	var resp getPermissionsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing permissions response: %w", err)
	}
	return resp.Data, nil
}
