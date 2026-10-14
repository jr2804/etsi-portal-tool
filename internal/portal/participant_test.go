package portal

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// minimalParticipant is a SYNTHETIC one-row fixture shaped exactly like the
// live GetParticipants payload (reverse-engineered 2026-10-14, HAR kept
// gitignored under tmp/). Every value here is invented: example.org mail,
// the 555 phone range, synthetic portal IDs, a synthetic org. Never paste a
// real participant record into this file - portal rosters contain personal
// data (names, e-mail, mobile, registration dates) and must not land in the
// repository. See .agents/POLICIES.md (Boundaries) for the rule.
//
// The date values keep the portal's escaped-slash wire form
// (\/Date(ms+HHMM)\/) verbatim: the live portal emits that form and a
// decoded-text fixture would hide the parsing bug found live on 2026-10-14
// ('cannot parse "\\/Date(...)\\/"').
const minimalParticipant = `{
  "ActiveUser": false,
  "EOL": null,
  "Email": "a.sample@example.org",
  "Firstname": "Alex",
  "FreeText": null,
  "HiringOrganisation": {
    "Country": {"Code": "XX", "Name": "EXAMPLAND"},
    "Id": 4242,
    "Name": "Example Research Institute",
    "ShortName": "Example Institute",
    "Statuses": [
      {"Category": "ADMIN", "Code": "MEMBER", "Description": "ETSI Full member", "Order": 10}
    ]
  },
  "JobTitle": null,
  "LastPresenceConfirmationBy": "asample",
  "LastPresenceConfirmationDate": "\/Date(1700086400000+0200)\/",
  "Lastname": "Sample",
  "MobilePhone": "+15550100",
  "ParticipantId": 1000001,
  "PersonId": 100002,
  "PresenceStatus": 0,
  "PresenceType": 2,
  "RegistrantKey": null,
  "RegistrationDate": "\/Date(1700000000000+0200)\/",
  "RepresentingOrganisation": {
    "Country": {"Code": "XX", "Name": "EXAMPLAND"},
    "Id": 4242,
    "Name": "Example Research Institute",
    "ShortName": "Example Institute",
    "Statuses": [
      {"Category": "ADMIN", "Code": "MEMBER", "Description": "ETSI Full member", "Order": 10}
    ]
  },
  "Role": {
    "BadgeName": "Delegate",
    "Code": "Delegate",
    "Colour": "#4472c4",
    "Key": null,
    "Name": "Delegate"
  },
  "Title": "Dr.",
  "Token": "00000000-0000-0000-0000-000000000000"
}`

// stubPortal returns *http.Client, *httptest.Server, and a teardown. The
// server echoes the wire request URL + body into the test logger so the
// caller can assert the payload shape after the test runs.
func stubPortal(t *testing.T, handler http.HandlerFunc) (*http.Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv.Client(), srv
}

// authBaseRewriter rewrites requests targeting the production portal base
// (https://portal.etsi.org) onto the httptest server. Mirrors the test
// pattern used in internal/mcp/tools_test.go.
type authBaseRewriter struct{ target *url.URL }

func (a authBaseRewriter) RoundTrip(req *http.Request) (*http.Response, error) {
	out := *req
	u := *req.URL
	u.Scheme = a.target.Scheme
	u.Host = a.target.Host
	out.URL = &u
	return http.DefaultTransport.RoundTrip(&out)
}

func TestDotNetDateUnmarshal(t *testing.T) {
	cases := []struct {
		in         string
		wantYear   int
		wantMonth  time.Month
		wantDay    int
		wantOffset int // seconds east of UTC, derived from the +HHMM suffix
	}{
		// 1700000000000 ms = 2023-11-14T22:13:20Z. The local day depends on
		// the offset, which is why each row states it explicitly.
		{`"/Date(1700000000000+0200)/"`, 2023, time.November, 15, 2 * 3600},
		// The live portal escapes the slashes (valid JSON). Regression guard
		// for the 2026-10-14 live failure.
		{`"\/Date(1700000000000+0200)\/"`, 2023, time.November, 15, 2 * 3600},
		{`"/Date(1700000000000-0500)/"`, 2023, time.November, 14, -5 * 3600},
		{`"/Date(1700000000000)/"`, 2023, time.November, 14, 0},
		{`"/Date(0)/"`, 1970, time.January, 1, 0},
	}
	for _, c := range cases {
		var d DotNetDate
		if err := d.UnmarshalJSON([]byte(c.in)); err != nil {
			t.Fatalf("UnmarshalJSON(%s): %v", c.in, err)
		}
		if d.Year() != c.wantYear || d.Month() != c.wantMonth || d.Day() != c.wantDay {
			t.Errorf("date for %s: got %04d-%02d-%02d, want %04d-%02d-%02d",
				c.in, d.Year(), d.Month(), d.Day(), c.wantYear, c.wantMonth, c.wantDay)
		}
		if _, offset := d.Zone(); offset != c.wantOffset {
			t.Errorf("date for %s: tz offset = %d, want %d", c.in, offset, c.wantOffset)
		}
	}
}

func TestDotNetDateUnmarshalNull(t *testing.T) {
	var d DotNetDate
	if err := d.UnmarshalJSON([]byte("null")); err != nil {
		t.Fatalf("null unmarshal: %v", err)
	}
	if !d.IsZero() {
		t.Errorf("null should yield zero time, got %v", d.Time)
	}
}

func TestParticipantUnmarshalMinimal(t *testing.T) {
	var p Participant
	if err := json.Unmarshal([]byte(minimalParticipant), &p); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if p.Firstname != "Alex" || p.Lastname != "Sample" {
		t.Errorf("name: %q %q", p.Firstname, p.Lastname)
	}
	if p.Email != "a.sample@example.org" {
		t.Errorf("email: %q", p.Email)
	}
	if p.Title != "Dr." {
		t.Errorf("title: %q", p.Title)
	}
	if p.PresenceType != PresenceTypeFaceToFace {
		t.Errorf("presence type: %d (want f2f=%d)", p.PresenceType, PresenceTypeFaceToFace)
	}
	if p.PresenceStatus != PresenceStatusNotAttended {
		t.Errorf("presence status: %d (want not attended=%d)", p.PresenceStatus, PresenceStatusNotAttended)
	}
	if p.Role == nil || p.Role.Code != "Delegate" || p.Role.Colour != "#4472c4" {
		t.Errorf("role: %+v", p.Role)
	}
	if p.HiringOrganisation == nil || p.HiringOrganisation.Name != "Example Research Institute" {
		t.Errorf("hiring org: %+v", p.HiringOrganisation)
	}
	if p.HiringOrganisation == nil || p.HiringOrganisation.Country == nil || p.HiringOrganisation.Country.Code != "XX" {
		t.Errorf("country: %+v", p.HiringOrganisation)
	}
	if len(p.HiringOrganisation.Statuses) != 1 || p.HiringOrganisation.Statuses[0].Code != "MEMBER" {
		t.Errorf("org statuses: %+v", p.HiringOrganisation.Statuses)
	}
	if p.FreeText != nil {
		t.Errorf("FreeText should be nil, got %q", *p.FreeText)
	}
	if p.JobTitle != nil {
		t.Errorf("JobTitle should be nil, got %q", *p.JobTitle)
	}
	if p.RegistrantKey != nil {
		t.Errorf("RegistrantKey should be nil, got %q", *p.RegistrantKey)
	}
	// RegistrationDate is the .NET /Date(1700000000000+0200)/ = 2023-11-15 local.
	if p.RegistrationDate.Year() != 2023 || p.RegistrationDate.Month() != time.November || p.RegistrationDate.Day() != 15 {
		t.Errorf("RegistrationDate: %v", p.RegistrationDate.Time)
	}
}

func TestParticipantListRequests(t *testing.T) {
	var (
		gotURL   string
		gotBody  string
		gotCalls int
	)
	body := `[` + minimalParticipant + `,` + minimalParticipant + `]`
	_, srv := stubPortal(t, func(w http.ResponseWriter, r *http.Request) {
		gotCalls++
		gotURL = r.URL.String()
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		// Plain JSON response; the portal ships gzipped but the test
		// doesn't exercise the gzip path.
		_, _ = w.Write([]byte(body))
	})
	ps := newTestClient(t, srv).Participants()
	all, err := ps.List(12345, &ListParticipantsOptions{PresenceType: PresenceTypeFaceToFace})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if gotCalls != 1 {
		t.Fatalf("expected 1 call, got %d", gotCalls)
	}
	if !strings.HasSuffix(gotURL, "/webservices/Rest/Meetings.svc/GetParticipants") {
		t.Errorf("URL: %s", gotURL)
	}
	if !strings.Contains(gotBody, `"getParticipantsInput"`) {
		t.Errorf("body should wrap input under getParticipantsInput: %s", gotBody)
	}
	if !strings.Contains(gotBody, `"MeetingId":12345`) {
		t.Errorf("body should set MeetingId: %s", gotBody)
	}
	if !strings.Contains(gotBody, `"PresenceType":2`) {
		t.Errorf("body should set PresenceType when filtered: %s", gotBody)
	}
	if len(all) != 2 {
		t.Fatalf("got %d participants, want 2", len(all))
	}
}

func TestParticipantListNoFilters(t *testing.T) {
	var gotBody string
	_, srv := stubPortal(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`[]`))
	})
	all, err := newTestClient(t, srv).Participants().List(12345, nil)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(all) != 0 {
		t.Errorf("want 0, got %d", len(all))
	}
	// No filters → all three optional fields must be null in the JSON.
	if !strings.Contains(gotBody, `"PresenceType":null`) {
		t.Errorf("PresenceType should be null when not filtered: %s", gotBody)
	}
	if !strings.Contains(gotBody, `"PresenceStatus":null`) {
		t.Errorf("PresenceStatus should be null when not filtered: %s", gotBody)
	}
	if !strings.Contains(gotBody, `"Role":null`) {
		t.Errorf("Role should be null when not filtered: %s", gotBody)
	}
}

// TestParticipantListClientFilter proves the presence-type filter is
// applied client-side after the portal returns the full roster (the
// portal ignores the input filter field; verified live 2026-10-15 on
// STQ#83, see bd etsi-oht). The stub returns one online + one f2f
// record; each filter call must return exactly the matching record.
func TestParticipantListClientFilter(t *testing.T) {
	f2f := `{"ActiveUser":false,"EOL":null,"Email":"a@example.org","Firstname":"Alex","Lastname":"F2F","HiringOrganisation":null,"JobTitle":null,"LastPresenceConfirmationBy":null,"LastPresenceConfirmationDate":null,"MobilePhone":null,"ParticipantId":1,"PersonId":1,"PresenceStatus":0,"PresenceType":2,"RegistrantKey":null,"RegistrationDate":null,"RepresentingOrganisation":null,"Role":null,"Title":null,"Token":""}`
	online := `{"ActiveUser":false,"EOL":null,"Email":"b@example.org","Firstname":"Bea","Lastname":"Online","HiringOrganisation":null,"JobTitle":null,"LastPresenceConfirmationBy":null,"LastPresenceConfirmationDate":null,"MobilePhone":null,"ParticipantId":2,"PersonId":2,"PresenceStatus":0,"PresenceType":1,"RegistrantKey":null,"RegistrationDate":null,"RepresentingOrganisation":null,"Role":null,"Title":null,"Token":""}`
	_, srv := stubPortal(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`[` + f2f + `,` + online + `]`))
	})
	ps := newTestClient(t, srv).Participants()

	all, err := ps.List(99, &ListParticipantsOptions{})
	if err != nil {
		t.Fatalf("List (no filter): %v", err)
	}
	if len(all) != 2 {
		t.Errorf("baseline: want 2, got %d", len(all))
	}

	onlyF2F, err := ps.List(99, &ListParticipantsOptions{PresenceType: PresenceTypeFaceToFace})
	if err != nil {
		t.Fatalf("List (f2f): %v", err)
	}
	if len(onlyF2F) != 1 || onlyF2F[0].Firstname != "Alex" {
		t.Errorf("f2f filter: want only Alex, got %+v", onlyF2F)
	}

	onlyOnline, err := ps.List(99, &ListParticipantsOptions{PresenceType: PresenceTypeOnline})
	if err != nil {
		t.Fatalf("List (online): %v", err)
	}
	if len(onlyOnline) != 1 || onlyOnline[0].Firstname != "Bea" {
		t.Errorf("online filter: want only Bea, got %+v", onlyOnline)
	}
}

func TestParticipantListHTTPError(t *testing.T) {
	_, srv := stubPortal(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("forbidden"))
	})
	_, err := newTestClient(t, srv).Participants().List(12345, nil)
	if err == nil {
		t.Fatal("expected error on 403")
	}
	if !strings.Contains(err.Error(), "HTTP 403") {
		t.Errorf("error should mention HTTP 403: %v", err)
	}
}

func TestParticipantListInvalidMeetingID(t *testing.T) {
	// newTestClient with a junk URL is fine: invalid meetingID should fail
	// before any HTTP call.
	_, srv := stubPortal(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("server should not be hit for invalid meetingID")
	})
	_, err := newTestClient(t, srv).Participants().List(0, nil)
	if err == nil {
		t.Fatal("expected error on meetingID <= 0")
	}
}

// newTestClient builds a real *Client whose auth transport is redirected
// to the httptest server. The session store is pointed at t.TempDir() so the
// test never touches the user's real profile config.
func newTestClient(t *testing.T, srv *httptest.Server) *Client {
	t.Helper()
	// Build the client via NewClient so it picks up the right transport,
	// then swap the Transport to point at srv.
	t.Setenv("ETSI_PORTAL_TOOL_HOME", t.TempDir())
	c, err := NewClient("test-participant")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}
	c.auth.HTTP.Transport = authBaseRewriter{target: u}
	return c
}
