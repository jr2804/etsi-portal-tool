package portal

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// The three pages of a revision: the edit view the client fetches first (for the
// contribution's source and UID), the revise view the page's own Revise() would
// open, and the answer to the save. Shapes follow the live artefacts
// (tmp/revision-083013r1): the revise view's title is "Revising : <uid>", a created
// child answers with the new id and an rN UID.
const (
	reviseEditFormHTML = `<html><body><!-- edit view --><form action="ContributionCreation.aspx" method="post">` +
		`<input type="hidden" name="__VIEWSTATE" value="VS-EDIT"/>` +
		`<input type="hidden" name="hidUID" value="STQ(26)083013"/>` +
		`<input type="hidden" name="hidContributionId" value="345607"/>` +
		`<input type="hidden" name="hidSource" value="HEAD acoustics GmbH"/>` +
		`<input type="hidden" name="hidddlType" value="9"/>` +
		`</form></body></html>`
	reviseViewFormHTML = `<html><head><title>Revising : STQ(26)083013</title></head><body>` +
		`<form action="ContributionCreation.aspx" method="post">` +
		`<input type="hidden" name="__VIEWSTATE" value="VS-REVISE"/>` +
		`<input type="hidden" name="hidUID" value="STQ(26)083013"/>` +
		`<input type="hidden" name="hidContributionId" value="345607"/>` +
		`<input type="hidden" name="hidFkMeeting" value="82821"/>` +
		`<input type="hidden" name="hidddlCommitte" value="275"/>` +
		`</form></body></html>`
	reviseCreatedFormHTML = `<html><head><title>View Details of : STQ(26)083013r1</title></head><body>` +
		`<form action="ContributionCreation.aspx" method="post">` +
		`<input type="hidden" name="hidUID" value="STQ(26)083013r1"/>` +
		`<input type="hidden" name="hidContributionId" value="345922"/>` +
		`</form></body></html>`
)

// stubRevisionFlow serves the edit view, the revise view (when the query carries
// revise=true) and a canned answer to the POST. The POST body and the revise query
// are handed back through the returned pointers.
func stubRevisionFlow(t *testing.T, saveAnswer string) (http.HandlerFunc, *url.Values, *string) {
	t.Helper()
	var posted url.Values
	var reviseQuery string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch {
		case r.Method == http.MethodPost:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read POST body: %v", err)
				return
			}
			parsed, err := url.ParseQuery(string(body))
			if err != nil {
				t.Errorf("parse POST body: %v", err)
				return
			}
			posted = parsed
			fmt.Fprint(w, saveAnswer)
		case r.URL.Query().Get("revise") == "true":
			reviseQuery = r.URL.RawQuery
			fmt.Fprint(w, reviseViewFormHTML)
		default:
			fmt.Fprint(w, reviseEditFormHTML)
		}
	})
	return handler, &posted, &reviseQuery
}

// A revision is: fetch the edit view, open the revise view the page's own Revise()
// builds, and post the page's fields with the ordinary save trigger. The answer is
// the child revision, and the call must land on it — new id, rN UID.
func TestCreateRevisionLandsOnTheChildRevision(t *testing.T) {
	handler, posted, reviseQuery := stubRevisionFlow(t, reviseCreatedFormHTML)
	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", handler)
	client := newTestPortalClient(t, mux)

	rev, err := client.TDocs().CreateRevision(345607)
	if err != nil {
		t.Fatalf("CreateRevision: %v", err)
	}
	if rev.ID != 345922 || rev.UID != "STQ(26)083013r1" {
		t.Errorf("landed on %s (%d), want STQ(26)083013r1 (345922)", rev.UID, rev.ID)
	}
	if rev.PreviousID != 345607 || rev.PreviousUID != "STQ(26)083013" {
		t.Errorf("previous = %s (%d), want STQ(26)083013 (345607)", rev.PreviousUID, rev.PreviousID)
	}
	// The page's own Revise() builds exactly this URL, source included.
	if want := "source=HEAD%20acoustics%20GmbH"; !strings.Contains(*reviseQuery, want) {
		t.Errorf("revise query = %q, want it to carry %q", *reviseQuery, want)
	}
	// The save is the documented trigger, with no dialog target, and it must carry
	// the REVISE view's state rather than the edit view's.
	if _, ok := (*posted)["hidSaveButton"]; !ok {
		t.Errorf("the save must post hidSaveButton (the page's own save trigger); body keys: %v", keysOf(*posted))
	}
	if got := posted.Get("__VIEWSTATE"); got != "VS-REVISE" {
		t.Errorf("posted __VIEWSTATE = %q, want the revise view's", got)
	}
	if got := posted.Get("__EVENTTARGET"); got != "" {
		t.Errorf("posted __EVENTTARGET = %q, want empty (the save is not a dialog target)", got)
	}
}

// A refused revise is not an HTTP error: the portal re-renders the same form, so
// "no new id" must be an error rather than a success with id 0 — the trap the
// create path documents (bd: silent create rejection). The portal's own refusal
// path is DisplayAlertRevising().
func TestCreateRevisionRefusedIsAnErrorNotSilentSuccess(t *testing.T) {
	refused := `<html><head><title>Revising : STQ(26)083013</title>` +
		`<script>function DisplayAlertRevising(){alert('There is already a revision in status &quot;reserved&quot; for this contribution.');}</script>` +
		`</head><body><form action="ContributionCreation.aspx" method="post">` +
		`<input type="hidden" name="hidUID" value="STQ(26)083013"/>` +
		`<input type="hidden" name="hidContributionId" value="345607"/>` +
		`<span id="lblErrorRevise" class="errorMessage">This contribution cannot be revised.</span>` +
		`</form></body></html>`
	handler, _, _ := stubRevisionFlow(t, refused)
	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", handler)
	client := newTestPortalClient(t, mux)

	rev, err := client.TDocs().CreateRevision(345607)
	if err == nil {
		t.Fatalf("CreateRevision reported success on a refused revise (landed on %s/%d)", rev.UID, rev.ID)
	}
	for _, want := range []string{"no revision was created", "cannot be revised", "already a revision"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q — the refusal must be visible", err.Error(), want)
		}
	}
}

// The whole point of a revision is a clean child to publish into: if the portal
// hands one back that already carries a payload, the caller must hear it before
// uploading into it.
func TestCreateRevisionFailsWhenTheChildAlreadyCarriesAPayload(t *testing.T) {
	withPayload := strings.Replace(
		reviseCreatedFormHTML,
		`<input type="hidden" name="hidContributionId" value="345922"/>`,
		`<input type="hidden" name="hidContributionId" value="345922"/>`+
			`<input type="hidden" name="hidLongName" value="STQ(26)083013r1_corrected.bin"/>`,
		1)
	handler, _, _ := stubRevisionFlow(t, withPayload)
	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", handler)
	client := newTestPortalClient(t, mux)

	rev, err := client.TDocs().CreateRevision(345607)
	if err == nil {
		t.Fatalf("CreateRevision accepted a child that already carries a payload (%s)", rev.UID)
	}
	if !strings.Contains(err.Error(), "already carries a payload") {
		t.Errorf("error %q should say the revision already carries a payload", err.Error())
	}
}

// keysOf lists a form body's field names, for failure messages.
func keysOf(v url.Values) []string {
	names := make([]string, 0, len(v))
	for name := range v {
		names = append(names, name)
	}
	return names
}

// meetingListJSON is the Meetings.svc answer the age check reads: one meeting with the
// dates a test wants it to have.
func meetingListJSON(meetingID int, start, end string) string {
	return fmt.Sprintf(`[{"Id":%d,"TBId":275,"Title":"Stub meeting","StartDate":%q,"EndDate":%q}]`,
		meetingID, start, end)
}

// The owner's boundary is a WINDOW, not a wall: adding to an ended meeting's documents
// is agreed within 2-3 weeks of it. The command has to say which side of that window the
// target is on — and must never fail because of it, since the rule advises rather than
// forbids.
func TestCreateRevisionWarnsAboutTheEndedMeetingWindow(t *testing.T) {
	const layout = "2006-01-02 15:04:05"
	now := time.Now()
	for _, tc := range []struct {
		name      string
		end       time.Time
		wantIn    string
		wantEmpty bool
	}{
		{"inside the window", now.AddDate(0, 0, -5), "within 2-3 weeks is acceptable", false},
		{"outside the window", now.AddDate(0, 0, -60), "not to touch old documents without explicit authorization", false},
		{"ended today", now, "", true},
		{"still running", now.AddDate(0, 0, 7), "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, _, _ := stubRevisionFlow(t, reviseCreatedFormHTML)
			mux := http.NewServeMux()
			mux.HandleFunc("/ngppapp/ContributionCreation.aspx", handler)
			mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, meetingListJSON(82821, tc.end.AddDate(0, 0, -2).Format(layout), tc.end.Format(layout)))
			})
			client := newTestPortalClient(t, mux)

			rev, err := client.TDocs().CreateRevision(345607)
			if err != nil {
				t.Fatalf("the advisory must never fail the revision: %v", err)
			}
			if tc.wantEmpty {
				if rev.Warning != "" {
					t.Errorf("warning = %q, want none for a meeting that has not ended", rev.Warning)
				}
				return
			}
			if !strings.Contains(rev.Warning, tc.wantIn) {
				t.Errorf("warning = %q, want it to contain %q", rev.Warning, tc.wantIn)
			}
			if !strings.Contains(rev.Warning, "POLICIES.md") {
				t.Errorf("warning %q must name the rule it enforces", rev.Warning)
			}
		})
	}
}

// An age that cannot be established is said out loud — never guessed, never an error.
func TestCreateRevisionWarnsWhenTheMeetingAgeIsUnknown(t *testing.T) {
	handler, _, _ := stubRevisionFlow(t, reviseCreatedFormHTML)
	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", handler)
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "the meeting list is unavailable", http.StatusInternalServerError)
	})
	client := newTestPortalClient(t, mux)

	rev, err := client.TDocs().CreateRevision(345607)
	if err != nil {
		t.Fatalf("a failed age lookup must not fail the revision: %v", err)
	}
	if !strings.Contains(rev.Warning, "could not determine") {
		t.Errorf("warning = %q, want it to say the age could not be determined", rev.Warning)
	}
	if !strings.Contains(rev.Warning, "POLICIES.md") {
		t.Errorf("warning %q must quote the rule", rev.Warning)
	}
}
