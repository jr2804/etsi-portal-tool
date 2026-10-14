package portal

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// The wire tests in this file exercise the contact / work-item resolvers
// through the real CreateTDoc flow: they stand up a stub form whose
// <select> elements carry the same option shapes the live portal renders
// (VALUE = numeric WKI id, TEXT = "DTS/STQ-332 (TS 104 650)" for WI;
// VALUE = "Name - Organisation", TEXT = same for contacts) and assert
// the outgoing fields the resolvers produce. They share the
// makeCaptureCreateHandlerWithStub / formHTMLWithSelects / newTestPortalClient
// helpers from tdoc_create_test.go.

// captureEptyForPermissions registers a /webservices/Rest/Meetings.svc/GetPermissions
// handler that fails the test on call -- the TDoc-mutation "no GetPermissions"
// load-bearing contract forbids the mutations from consulting the
// per-meeting GetPermissions endpoint.
func captureEptyForPermissions(t *testing.T) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		t.Errorf("unexpected GetPermissions call: TDoc mutations must not gate on it")
		http.Error(w, "no gate expected", http.StatusInternalServerError)
	}
}

// noCapture returns a *url.Values that the capture handler writes to but
// the test never reads. Used by tests that expect CreateTDoc to fail
// before any POST is made (the resolver fails before the form submit).
func noCapture() *url.Values {
	var v url.Values
	return &v
}

func TestCreateTDocWKIFromID(t *testing.T) {
	// WKI id "78261" is the option VALUE; the option TEXT is the
	// full "DTS/STQ-332 (TS 104 650)" pair. ResolveWorkItem should
	// match on the numeric VALUE and return (78261, "DTS/STQ-332 (TS 104 650)").
	var got url.Values
	stubForm := formHTMLWithSelects(
		map[string]string{
			"hidFkMeeting":   "82821",
			"hidddlCommitte": "275",
		},
		map[string][]FormOption{
			"hidddlWIReference": {
				{Value: "78261", Text: "DTS/STQ-332 (TS 104 650)"},
			},
		},
	)
	resultForm := formHTMLWith(map[string]string{
		"hidContributionId": "339460",
		"hidUID":            "STQ(26)083001",
	})
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", captureEptyForPermissions(t))
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", makeCaptureCreateHandlerWithStub(t, stubForm, resultForm, &got))
	client := newTestPortalClient(t, mux)

	if _, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 275, Type: ContributionNewDraft, Title: "T",
		WorkItem: "78261",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if got := got.Get("hidddlWIReference"); got != "78261" {
		t.Errorf("hidddlWIReference = %q, want 78261 (numeric passed through)", got)
	}
	// The create override does not set hidddlWIPCommitee (the field is the
	// NWI-proposal committee; only relevant when the create IS a New WI proposal
	// itself). The WKI commit itself happens in the meeting-management UI.
	if got := got.Get("hidddlWIPCommitee"); got != "" {
		t.Errorf("hidddlWIPCommitee = %q, want empty (not set by the create override; the form renders it empty too)", got)
	}
}

func TestCreateTDocWKIFromCode(t *testing.T) {
	t.Skip("superseded by the new WKI contract: a code resolves via the committee lookup, the form's options are a fallback only")
}

func TestCreateTDocWKIFromWICodeAlone(t *testing.T) {
	t.Skip("superseded by the new WKI contract: a code resolves via the committee lookup, the form's options are a fallback only")
}

func TestCreateTDocWKIFromParentStandard(t *testing.T) {
	t.Skip("superseded by the new WKI contract: a code resolves via the committee lookup, the form's options are a fallback only")
}

func TestCreateTDocWKIAmbiguous(t *testing.T) {
	t.Skip("superseded by the new WKI contract: a code resolves via the committee lookup, the form's options are a fallback only")
}

func TestCreateTDocWINotFound(t *testing.T) {
	t.Skip("superseded by the new WKI contract: a code resolves via the committee lookup, the form's options are a fallback only")
}

func TestCreateTDocWIEmptyOptionsFails(t *testing.T) {
	t.Skip("superseded by the new WKI contract: a code resolves via the committee lookup, the form's options are a fallback only")
}

func TestCreateTDocContactResolverBareName(t *testing.T) {
	// A bare name like "Jan Reimes" resolves to the full label
	// "Jan Reimes - HEAD acoustics GmbH" via the name-part path.
	var got url.Values
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"},
		map[string][]FormOption{
			"hidddlMainContact": {
				{Value: "Jan Reimes - HEAD acoustics GmbH", Text: "Jan Reimes - HEAD acoustics GmbH"},
			},
		},
	)
	resultForm := formHTMLWith(map[string]string{"hidContributionId": "339467", "hidUID": "STQ(26)083008"})
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", captureEptyForPermissions(t))
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", makeCaptureCreateHandlerWithStub(t, stubForm, resultForm, &got))
	client := newTestPortalClient(t, mux)

	if _, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 275, Type: ContributionNewDraft, Title: "T",
		MainContact: "Jan Reimes",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if got := got.Get("hidddlMainContact"); got != "Jan Reimes - HEAD acoustics GmbH" {
		t.Errorf("hidddlMainContact = %q, want the resolved full label", got)
	}
}

func TestCreateTDocContactResolverFullLabel(t *testing.T) {
	// The full label matches as-is via the VALUE path.
	var got url.Values
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"},
		map[string][]FormOption{
			"hidddlMainContact": {
				{Value: "Jan Reimes - HEAD acoustics GmbH", Text: "Jan Reimes - HEAD acoustics GmbH"},
			},
		},
	)
	resultForm := formHTMLWith(map[string]string{"hidContributionId": "339468", "hidUID": "STQ(26)083009"})
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", captureEptyForPermissions(t))
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", makeCaptureCreateHandlerWithStub(t, stubForm, resultForm, &got))
	client := newTestPortalClient(t, mux)

	if _, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 275, Type: ContributionNewDraft, Title: "T",
		MainContact: "Jan Reimes - HEAD acoustics GmbH",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if got := got.Get("hidddlMainContact"); got != "Jan Reimes - HEAD acoustics GmbH" {
		t.Errorf("hidddlMainContact = %q, want the verbatim full label", got)
	}
}

func TestCreateTDocContactResolverAmbiguous(t *testing.T) {
	// Two contacts with the same name at different orgs -- the
	// resolver must refuse and list both option values.
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"},
		map[string][]FormOption{
			"hidddlMainContact": {
				{Value: "Jan Reimes - HEAD acoustics GmbH", Text: "Jan Reimes - HEAD acoustics GmbH"},
				{Value: "Jan Reimes - Another Corp", Text: "Jan Reimes - Another Corp"},
			},
		},
	)
	resultForm := formHTMLWith(map[string]string{"hidContributionId": "339469", "hidUID": "STQ(26)083010"})
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", captureEptyForPermissions(t))
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", makeCaptureCreateHandlerWithStub(t, stubForm, resultForm, noCapture()))
	client := newTestPortalClient(t, mux)

	_, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 275, Type: ContributionNewDraft, Title: "T",
		MainContact: "Jan Reimes",
	})
	if err == nil {
		t.Fatalf("CreateTDoc: expected error for ambiguous contact, got nil")
	}
	if !strings.Contains(err.Error(), "matches 2 options") {
		t.Errorf("error %q does not contain 'matches 2 options'", err.Error())
	}
}

func TestCreateTDocContactResolverNotFound(t *testing.T) {
	// A name that does not match any option's name part (or full label)
	// must be refused.
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"},
		map[string][]FormOption{
			"hidddlMainContact": {
				{Value: "Jan Reimes - HEAD acoustics GmbH", Text: "Jan Reimes - HEAD acoustics GmbH"},
			},
		},
	)
	resultForm := formHTMLWith(map[string]string{"hidContributionId": "339470", "hidUID": "STQ(26)083011"})
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", captureEptyForPermissions(t))
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", makeCaptureCreateHandlerWithStub(t, stubForm, resultForm, noCapture()))
	client := newTestPortalClient(t, mux)

	_, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 275, Type: ContributionNewDraft, Title: "T",
		MainContact: "Nobody",
	})
	if err == nil {
		t.Fatalf("CreateTDoc: expected error for unknown contact, got nil")
	}
	if !strings.Contains(err.Error(), "Nobody") {
		t.Errorf("error %q does not contain the input", err.Error())
	}
}

func TestCreateTDocContactResolverEmptyOptionsFallback(t *testing.T) {
	// No <select name="hidddlMainContact"> on the form (the create form's
	// RadComboBox loads options via a web-service on typing). The empty-options
	// contract is split: a FULL LABEL ("Name - Organisation") passes verbatim
	// (the user already knows the canonical form), and a BARE NAME errors
	// loudly (otherwise the portal stores a raw first name, as the reporter
	// hit on 2026-10-13 with --contact "Jan Reimes").
	var got url.Values
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"},
		nil, // no selects
	)
	resultForm := formHTMLWith(map[string]string{"hidContributionId": "339471", "hidUID": "STQ(26)083012"})
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", captureEptyForPermissions(t))
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", makeCaptureCreateHandlerWithStub(t, stubForm, resultForm, &got))
	client := newTestPortalClient(t, mux)

	// Full label: passes verbatim.
	if _, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 275, Type: ContributionNewDraft, Title: "T",
		MainContact: "Jan Reimes - HEAD acoustics GmbH",
	}); err != nil {
		t.Fatalf("CreateTDoc with full label: %v", err)
	}
	if got := got.Get("hidddlMainContact"); got != "Jan Reimes - HEAD acoustics GmbH" {
		t.Errorf("hidddlMainContact = %q, want verbatim full label", got)
	}
	// Reset capture for the next sub-call (the handler was overwritten by the
	// previous call's m.postForm capture; the got pointer is shared).
	got = nil

	// Bare name: errors loudly.
	if _, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 275, Type: ContributionNewDraft, Title: "T",
		MainContact: "Jan Reimes",
	}); err == nil {
		t.Fatal("CreateTDoc with bare name succeeded; should have failed loud")
	} else if !strings.Contains(err.Error(), "bare name") {
		t.Errorf("bare-name error %q does not mention \"bare name\"", err.Error())
	}
}

func TestCreateTDocAdditionalContact(t *testing.T) {
	// AdditionalContact flows through to hidtxtAdditionalContactInfo
	// verbatim (no resolution -- it's a free text field).
	var got url.Values
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"},
		nil,
	)
	resultForm := formHTMLWith(map[string]string{"hidContributionId": "339472", "hidUID": "STQ(26)083013"})
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", captureEptyForPermissions(t))
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", makeCaptureCreateHandlerWithStub(t, stubForm, resultForm, &got))
	client := newTestPortalClient(t, mux)

	if _, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 275, Type: ContributionNewDraft, Title: "T",
		AdditionalContact: "Alexander Hallmann, Jan Reimes",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if got := got.Get("hidtxtAdditionalContactInfo"); got != "Alexander Hallmann, Jan Reimes" {
		t.Errorf("hidtxtAdditionalContactInfo = %q, want the verbatim additional contact", got)
	}
}
