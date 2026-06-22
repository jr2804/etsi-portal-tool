// Package portal provides the high-level ETSI portal API.
//
// It wraps the authenticated HTTP client from internal/auth and exposes
// structured methods for meetings, documents, and committee operations
// via the ETSI REST APIs (Meetings.svc, etc.).
package portal

import (
	"fmt"
	"time"
)

// Committee represents an ETSI technical committee or sub-group.
type Committee struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Tbid  int    `json:"tbid"`
	SubTB int    `json:"sub_tb,omitempty"`
}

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

// Common committees (tbid values).
const (
	TbidSTQ = 275 // STQ — STQ
)

// Known committees by TBID.
var KnownCommittees = map[int]string{
	TbidSTQ: "STQ",
}

// CommitteeName returns the short name for a TBID, or "TB{tbid}" if unknown.
func CommitteeName(tbid int) string {
	if name, ok := KnownCommittees[tbid]; ok {
		return name
	}
	return fmt.Sprintf("TB%d", tbid)
}
