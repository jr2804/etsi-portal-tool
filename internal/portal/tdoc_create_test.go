package portal

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// capturePOST reads the POST body and POSTs a fixed result form back so the
// create path completes. The body is returned to the caller via out. handler
// also returns the same canned result for every call (sufficient for the
// single createTDoc call each test makes).
func makeCaptureCreateHandler(t *testing.T, resultForm string, fields *url.Values) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.Method == http.MethodPost {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read POST body: %v", err)
				return
			}
			parsed, err := url.ParseQuery(string(body))
			if err != nil {
				t.Errorf("parse POST body: %v", err)
			}
			*fields = parsed
			fmt.Fprint(w, resultForm)
			return
		}
		// GET (initial form fetch) — return a minimal form so CreateTDoc's
		// fetch succeeds. The overrides rebuild the field map anyway.
		fmt.Fprint(w, `<html><body><form action="ContributionCreation.aspx" method="post"></form></body></html>`)
	}
}

// formHTMLWithSelects builds a stub ASPX form with both hidden inputs and
// <select> elements (with <option>s). Used by the resolver wire tests so
// the contact / work-item resolvers see a real form shape. The select
// keys are the form field names (e.g. "hidddlMainContact",
// "hidddlWIReference"); each option's Value/Text are emitted verbatim.
func formHTMLWithSelects(hidden map[string]string, selects map[string][]FormOption) string {
	var b strings.Builder
	b.WriteString(`<html><body><form action="ContributionCreation.aspx" method="post">`)
	for k, v := range hidden {
		fmt.Fprintf(&b, `<input type="hidden" name="%s" value="%s"/>`, k, v)
	}
	for name, opts := range selects {
		fmt.Fprintf(&b, `<select name="%s">`, name)
		for _, opt := range opts {
			fmt.Fprintf(&b, `<option value="%s">%s</option>`, opt.Value, opt.Text)
		}
		b.WriteString(`</select>`)
	}
	b.WriteString(`</form></body></html>`)
	return b.String()
}

// makeCaptureCreateHandlerWithStub serves stubForm on GET and the
// captured result form on POST (for the create call). The POST body is
// captured into fields for the caller to assert.
func makeCaptureCreateHandlerWithStub(t *testing.T, stubForm, resultForm string, fields *url.Values) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.Method == http.MethodPost {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read POST body: %v", err)
				return
			}
			parsed, err := url.ParseQuery(string(body))
			if err != nil {
				t.Errorf("parse POST body: %v", err)
			}
			*fields = parsed
			fmt.Fprint(w, resultForm)
			return
		}
		fmt.Fprint(w, stubForm)
	}
}

// A rejected create is NOT an HTTP error: the portal re-renders the form with a
// message and no contribution ID. That state once surfaced as "SUCCESS: TDoc
// created / Contribution ID: 0" while the document existed nowhere (verified on
// the live portal during the STQ#83 build) — so no ID must mean an error, quoting
// the page's notice so the actual complaint is visible.
func TestCreateTDocRejectedIsAnErrorNotSilentSuccess(t *testing.T) {
	rejectedForm := `<html><head><title>Contribution Creation</title></head><body>` +
		`<form action="ContributionCreation.aspx" method="post">` +
		`<span id="lblErrorMessage" class="errorMessage">Please select a valid main contact.</span>` +
		`</form></body></html>`
	var got url.Values
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", makeCaptureCreateHandler(t, rejectedForm, &got))
	client := newTestPortalClient(t, mux)

	_, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 275, Type: ContributionOther, Title: "T",
	})
	if err == nil {
		t.Fatal("CreateTDoc reported success on a rejected create (no contribution ID in the response)")
	}
	for _, want := range []string{"rejected", "NOT created", "valid main contact"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q — the portal's complaint must be visible", err.Error(), want)
		}
	}
}

func TestCreateTDocCommunityNameComesFromRegistry(t *testing.T) {
	// Non-STQ committee (286 = 'ERM' in the offline registry). The hardcoded
	// switch would have produced "ETSI"; the registry produces "ERM".
	const want = "ERM"
	var got url.Values
	resultForm := formHTMLWith(map[string]string{
		"hidContributionId": "339500",
		"hidUID":            "ERM(26)999",
	})
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// No client-side write gate any more: TDoc mutations must not consult
		// GetPermissions (its tokens are account-scoped, not per-meeting).
		t.Errorf("unexpected GetPermissions call: TDoc mutations must not gate on it")
		http.Error(w, "no gate expected", http.StatusInternalServerError)
	})
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`) // no meeting resolution needed for the community test
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", makeCaptureCreateHandler(t, resultForm, &got))
	client := newTestPortalClient(t, mux)

	if _, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 286, Type: ContributionNewDraft, Title: "T",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if got.Get("hndCommunityName") != want {
		t.Errorf("hndCommunityName = %q, want %q (must come from the committee registry, not a hardcoded switch)", got.Get("hndCommunityName"), want)
	}
}

func TestCreateTDocUnknownTbidFallsBackToRegistryDefault(t *testing.T) {
	// TBID 99999 is not in the registry: the documented fallback is "TB99999",
	// NOT a fabricated "ETSI" or "STQ".
	var got url.Values
	resultForm := formHTMLWith(map[string]string{
		"hidContributionId": "339501",
		"hidUID":            "TB99999(1)001",
	})
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// No client-side write gate any more: TDoc mutations must not consult
		// GetPermissions (its tokens are account-scoped, not per-meeting).
		t.Errorf("unexpected GetPermissions call: TDoc mutations must not gate on it")
		http.Error(w, "no gate expected", http.StatusInternalServerError)
	})
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", makeCaptureCreateHandler(t, resultForm, &got))
	client := newTestPortalClient(t, mux)

	if _, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 99999, Type: ContributionOther, Title: "T",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if got.Get("hndCommunityName") != "TB99999" {
		t.Errorf("hndCommunityName = %q, want %q (CommitteeName fallback)", got.Get("hndCommunityName"), "TB99999")
	}
}

func TestCreateTDocMeetingLabelFromRealLookup(t *testing.T) {
	// The hardcoded switch produced "STQ#82-Plenary" for meeting 82821; the real
	// GetMeetings lookup must take over and put the actual Title in the form.
	var got url.Values
	resultForm := formHTMLWith(map[string]string{
		"hidContributionId": "339502",
		"hidUID":            "ERM(26)998",
	})
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// No client-side write gate any more: TDoc mutations must not consult
		// GetPermissions (its tokens are account-scoped, not per-meeting).
		t.Errorf("unexpected GetPermissions call: TDoc mutations must not gate on it")
		http.Error(w, "no gate expected", http.StatusInternalServerError)
	})
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"Id":82821,"TBId":286,"TB":"ERM","Title":"ERM#42-Plenary","StartDate":"2025-01-01 09:00:00","EndDate":"2025-01-01 17:00:00"}]`)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", makeCaptureCreateHandler(t, resultForm, &got))
	client := newTestPortalClient(t, mux)

	if _, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 286, Type: ContributionNewDraft, Title: "T",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	want := "<b>ERM#42-Plenary</b>"
	if got.Get("hidNewMeetingDetails") != want {
		t.Errorf("hidNewMeetingDetails = %q, want %q (from real meeting Title)", got.Get("hidNewMeetingDetails"), want)
	}
	if got.Get("hidMeetingAllocation") != want {
		t.Errorf("hidMeetingAllocation = %q, want %q (from real meeting Title)", got.Get("hidMeetingAllocation"), want)
	}
}

func TestCreateTDocMeetingLookupFailureEmptyLabel(t *testing.T) {
	// No meetings returned (and no STQ/82821 special case) — the label must be
	// empty, NOT a fabricated "Meeting 82821".
	var got url.Values
	resultForm := formHTMLWith(map[string]string{
		"hidContributionId": "339503",
		"hidUID":            "ERM(26)997",
	})
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// No client-side write gate any more: TDoc mutations must not consult
		// GetPermissions (its tokens are account-scoped, not per-meeting).
		t.Errorf("unexpected GetPermissions call: TDoc mutations must not gate on it")
		http.Error(w, "no gate expected", http.StatusInternalServerError)
	})
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", makeCaptureCreateHandler(t, resultForm, &got))
	client := newTestPortalClient(t, mux)

	if _, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 286, Type: ContributionOther, Title: "T",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if got.Get("hidNewMeetingDetails") != "<b></b>" {
		t.Errorf("hidNewMeetingDetails = %q, want %q (no fabrication on lookup failure)", got.Get("hidNewMeetingDetails"), "<b></b>")
	}
}

func TestUploadFileURLBindsContributionAndCommitteeTBID(t *testing.T) {
	// The upload URL must carry the contribution in the query string
	// (selected/primarykeys — what actually binds it) with the TBID read from
	// the contribution's ContributionCreation form, NOT a hardcoded 275.
	var gotUploadTBID, gotSelected, gotPrimaryKeys string
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// No client-side write gate any more: TDoc mutations must not consult
		// GetPermissions (its tokens are account-scoped, not per-meeting).
		t.Errorf("unexpected GetPermissions call: TDoc mutations must not gate on it")
		http.Error(w, "no gate expected", http.StatusInternalServerError)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		// ERM committee (260), not STQ (275).
		fmt.Fprint(w, formHTMLWith(map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "260"})+
			`<a id="Tabs_TabGeneral_hlinkFile" href="https://docbox.etsi.org/report.pdf">f</a>`)
	})
	mux.HandleFunc("/ngppapp/ContributionUpload.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.Method == http.MethodGet {
			gotUploadTBID = r.URL.Query().Get("TBID")
			gotSelected = r.URL.Query().Get("selected")
			gotPrimaryKeys = r.URL.Query().Get("primarykeys")
		}
		fmt.Fprint(w, `<html><body><form action="ContributionUpload.aspx" method="post"></form></body></html>`)
	})
	client := newTestPortalClient(t, mux)

	if err := client.TDocs().UploadFile(339460, "report.docx", strings.NewReader("x")); err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	if gotUploadTBID != "260" {
		t.Errorf("upload GET TBID = %q, want 260 (derived from contribution form)", gotUploadTBID)
	}
	if gotSelected != "339460" || gotPrimaryKeys != "339460" {
		t.Errorf("upload GET selected=%q primarykeys=%q, want both 339460 (the query string binds the contribution)", gotSelected, gotPrimaryKeys)
	}
}
