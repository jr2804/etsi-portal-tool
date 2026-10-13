package portal

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestSanitiseTitle(t *testing.T) {
	tests := []struct {
		name        string
		in          string
		want        string
		wantRemoved bool
	}{
		{"clean title untouched", "Draft - DTS/STQ-326 v0.3.1", "Draft - DTS/STQ-326 v0.3.1", false},
		{"trademark removed", "ETSI Plugtests\u2122 event for Bluetooth\u00ae LE Audio", "ETSI Plugtests event for Bluetooth LE Audio", true},
		{"double blanks collapsed", "Considerations  on   a possible", "Considerations on a possible", false},
		{"tabs and newlines collapsed", "A\tB\nC", "A B C", false},
		{"leading/trailing whitespace trimmed", "   Padded Title   ", "Padded Title", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, changes := SanitiseTitle(tc.in)
			if got != tc.want {
				t.Errorf("SanitiseTitle(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if tc.wantRemoved && len(changes) == 0 {
				t.Errorf("expected a removal notice for %q", tc.in)
			}
		})
	}
}

func TestSlugifyFileName(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Considerations on a possible ETSI Plugtests event for Bluetooth LE Audio", "Considerations_on_a_possible_ETSI_Plugtests_event_for_Bluetooth_LE_Audio"},
		{"ETSI Plugtests\u2122 event for Bluetooth\u00ae LE Audio", "ETSI_Plugtests_event_for_Bluetooth_LE_Audio"},
		{"Draft - DTS/STQ-326 v0.3.1 (TS 104 234)", "Draft_DTS_STQ_326_v0_3_1_TS_104_234"},
		{"  Multiple   spaces  ", "Multiple_spaces"},
		{"report.docx", "report.docx"},
		{"My Report (final).zip", "My_Report_final.zip"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := SlugifyFileName(tc.in); got != tc.want {
			t.Errorf("SlugifyFileName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// createWithForm runs CreateTDoc against a stub that records the posted fields.
func createWithForm(t *testing.T, input TDocCreateInput) (url.Values, error) {
	t.Helper()
	var got url.Values
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "84544", "hidddlCommitte": "275"},
		nil,
	)
	resultForm := formHTMLWith(map[string]string{"hidContributionId": "345700", "hidUID": "STQ(26)083014"})
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected GetPermissions call: TDoc mutations must not gate on it")
		http.Error(w, "no gate expected", http.StatusInternalServerError)
	})
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", makeCaptureCreateHandlerWithStub(t, stubForm, resultForm, &got))
	client := newTestPortalClient(t, mux)
	_, _, err := client.TDocs().CreateTDoc(input)
	return got, err
}

// The create body must carry the filename slug and the trademark-free title: the
// portal drops non-ASCII from titles itself and publishes `<UID>_<filename>`, so
// an unslugged or empty filename leaves the document showing as "STQ(26)083013_".
func TestCreateTDocSendsSlugFilenameAndCleanTitle(t *testing.T) {
	got, err := createWithForm(t, TDocCreateInput{
		MeetingID: 84544, TBID: 275, Type: ContributionOther,
		Title: "ETSI Plugtests\u2122 event  for Bluetooth\u00ae LE Audio",
	})
	if err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if v := got.Get("Tabs$TabGeneral$txtTitle"); v != "ETSI Plugtests event for Bluetooth LE Audio" {
		t.Errorf("posted title = %q, want the trademark-free title", v)
	}
	if v := got.Get("hidFileName"); v != "ETSI_Plugtests_event_for_Bluetooth_LE_Audio" {
		t.Errorf("posted hidFileName = %q, want the title slug", v)
	}
}

// An explicit FileName wins over the title slug, itself slugified.
func TestCreateTDocExplicitFilenameWins(t *testing.T) {
	got, err := createWithForm(t, TDocCreateInput{
		MeetingID: 84544, TBID: 275, Type: ContributionOther, Title: "A Title", FileName: "Custom Name (v2)",
	})
	if err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if v := got.Get("hidFileName"); v != "Custom_Name_v2" {
		t.Errorf("posted hidFileName = %q, want the slugified explicit name", v)
	}
}

// A title that sanitises to nothing is refused rather than sent empty.
func TestCreateTDocTitleThatVanishesIsRefused(t *testing.T) {
	_, err := createWithForm(t, TDocCreateInput{
		MeetingID: 84544, TBID: 275, Type: ContributionOther, Title: "\u2122\u00ae  ",
	})
	if err == nil || !strings.Contains(err.Error(), "title") {
		t.Fatalf("expected a title error, got %v", err)
	}
}
