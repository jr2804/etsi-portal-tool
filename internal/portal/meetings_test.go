package portal

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/auth"
)

// testPortalTransport rewrites request URLs to point at a test server
// while preserving the original URL for the cookie jar.
type testPortalTransport struct {
	target *url.URL
	parent http.RoundTripper
}

func (t *testPortalTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	saved := req.URL
	rewritten := *saved
	rewritten.Scheme = t.target.Scheme
	rewritten.Host = t.target.Host
	req.URL = &rewritten

	resp, err := t.parent.RoundTrip(req)

	req.URL = saved // restore for the cookie jar
	return resp, err
}

// newTestPortalClient creates a portal.Client wired to a test server.
// The handler should serve the portal API endpoints.
func newTestPortalClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	srvURL, _ := url.Parse(srv.URL)
	jar, _ := cookiejar.New(nil)

	return &Client{
		auth: &auth.Client{
			HTTP: &http.Client{
				Transport: &testPortalTransport{
					target: srvURL,
					parent: http.DefaultTransport,
				},
				Jar: jar,
			},
		},
		sess: nil, // no session store for tests
	}
}

// authClient is a minimal interface used by portal.Client.
// We declare it here to avoid import cycle; in real code it's *auth.Client.
// The actual portal.Client has auth embedded as *auth.Client, so we just
// create a minimal equivalent.

func TestListMeetingsEmptyTBIDs(t *testing.T) {
	client := newTestPortalClient(t, http.NewServeMux())
	_, err := client.Meetings().ListMeetings([]int{}, ListMeetingsOptions{})
	if err == nil {
		t.Fatal("expected error for empty TBIDs")
	}
	if !strings.Contains(err.Error(), "no TBIDs") {
		t.Errorf("error = %q, want it to contain 'no TBIDs'", err.Error())
	}
}

func TestListMeetingsSuccess(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		// Verify the request body contains expected fields.
		var reqBody map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
			t.Fatalf("decoding request: %v", err)
		}

		input, ok := reqBody["getMeetingsInput"].(map[string]interface{})
		if !ok {
			t.Fatal("missing getMeetingsInput")
		}

		// Verify TBIDs were passed.
		tbs, ok := input["Tbs"].([]interface{})
		if !ok || len(tbs) == 0 {
			t.Error("Tbs should be a non-empty array")
		}

		// Return a simple JSON array of meetings.
		meetings := []MeetingListItem{
			{
				ID:        1,
				TBID:      275,
				TB:        "STQ",
				Title:     "STQ Plenary #26",
				StartDate: "2025-06-01 09:00:00",
				EndDate:   "2025-06-03 17:00:00",
				Type:      "PL",
				Status:    "ONGOING",
			},
			{
				ID:        2,
				TBID:      275,
				TB:        "STQ",
				Title:     "STQ Plenary #27",
				StartDate: "2025-09-15 09:00:00",
				EndDate:   "2025-09-17 17:00:00",
				Type:      "PL",
				Status:    "PLANNED",
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(meetings)
	})

	client := newTestPortalClient(t, mux)
	meetings, err := client.Meetings().ListMeetings([]int{275}, ListMeetingsOptions{})
	if err != nil {
		t.Fatalf("ListMeetings: %v", err)
	}
	if len(meetings) != 2 {
		t.Fatalf("expected 2 meetings, got %d", len(meetings))
	}
	if meetings[0].ID != 1 || meetings[0].TBID != 275 {
		t.Errorf("meeting[0] = %+v, want ID=1, TBID=275", meetings[0])
	}
	if meetings[1].ID != 2 {
		t.Errorf("meeting[1].ID = %d, want 2", meetings[1].ID)
	}
}

func TestListMeetingsIncludePast(t *testing.T) {
	var capturedStartDate string
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		var reqBody map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
			t.Fatalf("decoding request: %v", err)
		}
		input := reqBody["getMeetingsInput"].(map[string]interface{})
		if sd, ok := input["StartDate"].(string); ok {
			capturedStartDate = sd
		}

		// Return empty list to avoid pagination.
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("[]"))
	})

	client := newTestPortalClient(t, mux)
	_, err := client.Meetings().ListMeetings([]int{275}, ListMeetingsOptions{
		IncludePast: true,
	})
	if err != nil {
		t.Fatalf("ListMeetings with IncludePast: %v", err)
	}
	// With IncludePast, StartDate should be "2000-01-01 00:00:00".
	if capturedStartDate != "2000-01-01 00:00:00" {
		t.Errorf("IncludePast StartDate = %q, want %q", capturedStartDate, "2000-01-01 00:00:00")
	}
}

func TestListMeetingsCustomDateRange(t *testing.T) {
	var capturedStartDate, capturedEndDate string
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		var reqBody map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
			t.Fatalf("decoding request: %v", err)
		}
		input := reqBody["getMeetingsInput"].(map[string]interface{})
		if sd, ok := input["StartDate"].(string); ok {
			capturedStartDate = sd
		}
		if ed, ok := input["EndDate"].(string); ok {
			capturedEndDate = ed
		}

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("[]"))
	})

	client := newTestPortalClient(t, mux)
	_, err := client.Meetings().ListMeetings([]int{275}, ListMeetingsOptions{
		StartDate: "2025-01-01",
		EndDate:   "2025-12-31",
	})
	if err != nil {
		t.Fatalf("ListMeetings with custom dates: %v", err)
	}
	if capturedStartDate != "2025-01-01 00:00:00" {
		t.Errorf("StartDate = %q, want %q", capturedStartDate, "2025-01-01 00:00:00")
	}
	if capturedEndDate != "2025-12-31 00:00:00" {
		t.Errorf("EndDate = %q, want %q", capturedEndDate, "2025-12-31 00:00:00")
	}
}

func TestListMeetingsPagination(t *testing.T) {
	callCount := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		callCount++

		// First call returns a full page, second returns empty → stop.
		w.Header().Set("Content-Type", "application/json")
		if callCount == 1 {
			meetings := make([]MeetingListItem, 100)
			for i := range meetings {
				meetings[i] = MeetingListItem{
					ID:   i + 1,
					TBID: 275,
				}
			}
			json.NewEncoder(w).Encode(meetings)
		} else {
			w.Write([]byte("[]"))
		}
	})

	client := newTestPortalClient(t, mux)
	meetings, err := client.Meetings().ListMeetings([]int{275}, ListMeetingsOptions{})
	if err != nil {
		t.Fatalf("ListMeetings: %v", err)
	}
	if len(meetings) != 100 {
		t.Errorf("expected 100 meetings, got %d", len(meetings))
	}
	if callCount != 2 {
		t.Errorf("expected 2 API calls (full page + empty), got %d", callCount)
	}
}

func TestListMeetingsLimit(t *testing.T) {
	// Realistic mock: honors StartRow + ResultsPerPage and returns a short
	// page only when the pool is exhausted (the canonical end-of-data signal).
	const poolSize = 200
	callCount := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		callCount++
		var req getMeetingsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decoding request: %v", err)
		}
		input := req.GetMeetingsInput
		start := input.StartRow
		n := input.ResultsPerPage
		if start >= poolSize {
			n = 0
		} else if start+n > poolSize {
			n = poolSize - start
		}
		meetings := make([]MeetingListItem, n)
		for i := range meetings {
			meetings[i] = MeetingListItem{ID: start + i + 1, TBID: 275}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(meetings)
	})

	client := newTestPortalClient(t, mux)

	// Limit spans two pages (page size 100): call 1 returns 100, call 2
	// returns the remaining 50, then the loop caps at the limit.
	meetings, err := client.Meetings().ListMeetings([]int{275}, ListMeetingsOptions{
		Limit: 150,
	})
	if err != nil {
		t.Fatalf("ListMeetings with limit: %v", err)
	}
	if len(meetings) != 150 {
		t.Errorf("expected 150 meetings (capped by limit), got %d", len(meetings))
	}
	if callCount != 2 {
		t.Errorf("expected 2 API calls, got %d", callCount)
	}
}

func TestListMeetingsServerError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("Internal error"))
	})

	client := newTestPortalClient(t, mux)
	_, err := client.Meetings().ListMeetings([]int{275}, ListMeetingsOptions{})
	if err == nil {
		t.Fatal("expected error for server error")
	}
}

func TestGetMeetingFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		meetings := []MeetingListItem{
			{ID: 10, TBID: 275, Title: "Meeting A", StartDate: "2025-06-01 00:00:00"},
			{ID: 20, TBID: 275, Title: "Meeting B", StartDate: "2025-07-01 00:00:00"},
		}
		json.NewEncoder(w).Encode(meetings)
	})

	client := newTestPortalClient(t, mux)
	meeting, err := client.Meetings().GetMeeting(275, 20)
	if err != nil {
		t.Fatalf("GetMeeting: %v", err)
	}
	if meeting.ID != 20 {
		t.Errorf("meeting.ID = %d, want 20", meeting.ID)
	}
	if meeting.Title != "Meeting B" {
		t.Errorf("meeting.Title = %q, want %q", meeting.Title, "Meeting B")
	}
}

func TestGetMeetingNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		meetings := []MeetingListItem{
			{ID: 10, TBID: 275},
			{ID: 20, TBID: 275},
		}
		json.NewEncoder(w).Encode(meetings)
	})

	client := newTestPortalClient(t, mux)
	_, err := client.Meetings().GetMeeting(275, 999)
	if err == nil {
		t.Fatal("expected error for meeting not found")
	}
}
