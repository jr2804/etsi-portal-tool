// Package portal provides the high-level ETSI portal API.
//
// It wraps the authenticated HTTP client from internal/auth and exposes
// structured methods for meetings, documents, and committee operations
// via the ETSI REST APIs (Meetings.svc, etc.).
package portal

import (
	"time"
)

// Meeting represents an ETSI meeting.
type Meeting struct {
	ID          int       `json:"id"`
	Tbid        int       `json:"tbid"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Location    string    `json:"location,omitempty"`
	StartDate   time.Time `json:"start_date"`
	EndDate     time.Time `json:"end_date"`
	Status      string    `json:"status,omitempty"`
}

// TDoc represents a technical document (contribution) on the ETSI portal.
type TDoc struct {
	UID       string `json:"uid"`
	Title     string `json:"title"`
	Source    string `json:"source,omitempty"`
	AgendaID  string `json:"agenda_id,omitempty"`
	Filename  string `json:"filename,omitempty"`
	FileSize  string `json:"file_size,omitempty"`
}

// IsLoggedInResponse is the response from the IsLoggedIn endpoint.
type IsLoggedInResponse struct {
	IsLoggedIn bool `json:"d"`
}

// GetMeetingsResponse is the response from the GetMeetings endpoint.
type GetMeetingsResponse struct {
	Data []Meeting `json:"d"`
}

// Committee types and resolution logic live in committee.go.
// (KnownCommittees, CommitteeName, ResolveTC, ResolveTCs)
