package portal

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// permMux builds a test handler serving the GetPermissions endpoint with the
// given JSON response, plus counters for form GET/POST traffic.
func permMux(t *testing.T, permBody string, formHTML string) (*http.ServeMux, *int, *int) {
	t.Helper()
	posts := 0
	formGETs := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", func(w http.ResponseWriter, r *http.Request) {
		// Contract (verified live): the service ignores the request body and the
		// portal's own SPA calls it with none — so mustwe.
		if r.ContentLength > 0 {
			t.Errorf("GetPermissions must be sent without a body, got Content-Length %d", r.ContentLength)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, permBody)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts++
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, formHTML) // response page parsed as the result form
			return
		}
		formGETs++
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, formHTML)
	})
	mux.HandleFunc("/ngppapp/ContributionUpload.aspx", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts++
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, formHTML)
	})
	return mux, &posts, &formGETs
}

// formHTMLWith builds a minimal ASPX page whose form carries the given hidden
// fields.
func formHTMLWith(fields map[string]string) string {
	var b strings.Builder
	b.WriteString(`<html><body><form action="ContributionCreation.aspx" method="post">`)
	for k, v := range fields {
		fmt.Fprintf(&b, `<input type="hidden" name="%s" value="%s"/>`, k, v)
	}
	b.WriteString(`</form></body></html>`)
	return b.String()
}

func TestGetPermissionsParsesBareArray(t *testing.T) {
	mux, _, _ := permMux(t,
		`[{"ItemID":82821,"CanWrite":true,"CanSharepointWrite":false,"SharepointWriteStatus":"Pending"}]`,
		formHTMLWith(nil))
	client := newTestPortalClient(t, mux)
	perms, err := client.Meetings().GetPermissions()
	if err != nil {
		t.Fatalf("GetPermissions: %v", err)
	}
	if len(perms) != 1 {
		t.Fatalf("len(perms) = %d, want 1", len(perms))
	}
	if perms[0].ItemID != 82821 || !perms[0].CanWrite || perms[0].CanSharepointWrite || perms[0].SharepointWriteStatus != "Pending" {
		t.Errorf("parsed permission = %+v", perms[0])
	}
}

func TestCanWrite(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{"record for this meeting, writable", `[{"ItemID":82821,"CanWrite":true}]`, true},
		{"record for this meeting, not writable", `[{"ItemID":82821,"CanWrite":false}]`, false},
		{"records for other meetings only (not stated != denied)", `[{"ItemID":1,"CanWrite":false},{"ItemID":2,"CanWrite":true}]`, true},
		{"empty list (no records at all)", `[]`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mux, _, _ := permMux(t, tc.body, formHTMLWith(nil))
			client := newTestPortalClient(t, mux)
			got, err := client.Meetings().CanWrite(82821)
			if err != nil {
				t.Fatalf("CanWrite: %v", err)
			}
			if got != tc.want {
				t.Errorf("CanWrite = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestCreateTDocDeniedByPermissions(t *testing.T) {
	mux, posts, formGETs := permMux(t, `[{"ItemID":82821,"CanWrite":false}]`, formHTMLWith(nil))
	client := newTestPortalClient(t, mux)
	_, _, err := client.TDocs().CreateTDoc(TDocCreateInput{MeetingID: 82821, TBID: 275, Type: ContributionNewDraft, Title: "T"})
	if err == nil || !strings.Contains(err.Error(), "no write permission for meeting 82821") {
		t.Fatalf("err = %v, want 'no write permission for meeting 82821'", err)
	}
	if *posts != 0 {
		t.Errorf("form POSTs = %d, want 0 (mutation must not be attempted)", *posts)
	}
	if *formGETs != 0 {
		t.Errorf("form GETs = %d, want 0 (gate runs before form fetch)", *formGETs)
	}
}

func TestCreateTDocAllowedSubmitsForm(t *testing.T) {
	resultForm := formHTMLWith(map[string]string{
		"hidContributionId": "339999",
		"hidUID":            "STQ(26)082030",
	})
	mux, posts, _ := permMux(t, `[{"ItemID":82821,"CanWrite":true}]`, resultForm)
	client := newTestPortalClient(t, mux)
	contribID, uid, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 275, Type: ContributionNewDraft,
		Title: "Test Draft", Source: "Acme", MainContact: "Jane",
	})
	if err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if contribID != 339999 || uid != "STQ(26)082030" {
		t.Errorf("CreateTDoc = (%d, %q), want (339999, STQ(26)082030)", contribID, uid)
	}
	if *posts != 1 {
		t.Errorf("form POSTs = %d, want 1", *posts)
	}
}

func TestEditTDocPropertiesDeniedByPermissions(t *testing.T) {
	mux, posts, _ := permMux(t, `[{"ItemID":82821,"CanWrite":false}]`,
		formHTMLWith(map[string]string{"hidFkMeeting": "82821"}))
	client := newTestPortalClient(t, mux)
	err := client.TDocs().EditTDocProperties(TDocEditInput{ContributionID: 339999, Title: "New"})
	if err == nil || !strings.Contains(err.Error(), "no write permission for meeting 82821") {
		t.Fatalf("err = %v, want 'no write permission for meeting 82821'", err)
	}
	if *posts != 0 {
		t.Errorf("form POSTs = %d, want 0 (mutation must not be attempted)", *posts)
	}
}

func TestEditTDocMissingMeetingField(t *testing.T) {
	mux, _, _ := permMux(t, `[{"ItemID":82821,"CanWrite":true}]`, formHTMLWith(nil))
	client := newTestPortalClient(t, mux)
	err := client.TDocs().EditTDocProperties(TDocEditInput{ContributionID: 339999, Title: "New"})
	if err == nil || !strings.Contains(err.Error(), "cannot determine meeting for contribution 339999") {
		t.Fatalf("err = %v, want 'cannot determine meeting for contribution 339999'", err)
	}
}

func TestUploadFileDeniedByPermissions(t *testing.T) {
	mux, posts, _ := permMux(t, `[{"ItemID":82821,"CanWrite":false}]`,
		formHTMLWith(map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"}))
	client := newTestPortalClient(t, mux)
	err := client.TDocs().UploadFile(339999, "doc.docx", strings.NewReader("x"))
	if err == nil || !strings.Contains(err.Error(), "no write permission for meeting 82821") {
		t.Fatalf("err = %v, want 'no write permission for meeting 82821'", err)
	}
	if *posts != 0 {
		t.Errorf("form POSTs = %d, want 0 (mutation must not be attempted)", *posts)
	}
}
