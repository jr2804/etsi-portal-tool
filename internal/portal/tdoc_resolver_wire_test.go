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
			"hidFkMeeting": "82821",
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
		t.Errorf("hidddlWIReference = %q, want 78261 (resolved from numeric WKI id)", got)
	}
	if got := got.Get("hidRelatedWI"); got != "DTS/STQ-332 (TS 104 650)" {
		t.Errorf("hidRelatedWI = %q, want the option TEXT (DTS/STQ-332 (TS 104 650))", got)
	}
}

func TestCreateTDocWKIFromCode(t *testing.T) {
	// The full option TEXT "DTS/STQ-332 (TS 104 650)" matches the
	// normalised input identically (path 4: full text).
	var got url.Values
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"},
		map[string][]FormOption{
			"hidddlWIReference": {{Value: "78261", Text: "DTS/STQ-332 (TS 104 650)"}},
		},
	)
	resultForm := formHTMLWith(map[string]string{"hidContributionId": "339461", "hidUID": "STQ(26)083002"})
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
		WorkItem: "DTS/STQ-332 (TS 104 650)",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if got := got.Get("hidddlWIReference"); got != "78261" {
		t.Errorf("hidddlWIReference = %q, want 78261", got)
	}
	if got := got.Get("hidRelatedWI"); got != "DTS/STQ-332 (TS 104 650)" {
		t.Errorf("hidRelatedWI = %q, want the option TEXT", got)
	}
}

func TestCreateTDocWKIFromWICodeAlone(t *testing.T) {
	// The WI code "DTS/STQ-332" alone (without the parent standard)
	// matches path 2: the text up to the canonical " (".
	var got url.Values
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"},
		map[string][]FormOption{
			"hidddlWIReference": {{Value: "78261", Text: "DTS/STQ-332 (TS 104 650)"}},
		},
	)
	resultForm := formHTMLWith(map[string]string{"hidContributionId": "339462", "hidUID": "STQ(26)083003"})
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
		WorkItem: "DTS/STQ-332",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if got := got.Get("hidddlWIReference"); got != "78261" {
		t.Errorf("hidddlWIReference = %q, want 78261", got)
	}
}

func TestCreateTDocWKIFromParentStandard(t *testing.T) {
	// The parent standard "TS 104 650" alone matches path 3: the
	// text inside "()".
	var got url.Values
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"},
		map[string][]FormOption{
			"hidddlWIReference": {{Value: "78261", Text: "DTS/STQ-332 (TS 104 650)"}},
		},
	)
	resultForm := formHTMLWith(map[string]string{"hidContributionId": "339463", "hidUID": "STQ(26)083004"})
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
		WorkItem: "TS 104 650",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if got := got.Get("hidddlWIReference"); got != "78261" {
		t.Errorf("hidddlWIReference = %q, want 78261", got)
	}
}

func TestCreateTDocWKIAmbiguous(t *testing.T) {
	// Two options share the parent standard "TS 104 650" -- the
	// resolver must refuse (a wrong attribution is worse than an error).
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"},
		map[string][]FormOption{
			"hidddlWIReference": {
				{Value: "78261", Text: "DTS/STQ-332 (TS 104 650)"},
				{Value: "99999", Text: "DTS/STQ-999 (TS 104 650)"},
			},
		},
	)
	resultForm := formHTMLWith(map[string]string{"hidContributionId": "339464", "hidUID": "STQ(26)083005"})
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
		WorkItem: "TS 104 650",
	})
	if err == nil {
		t.Fatalf("CreateTDoc: expected error for ambiguous parent standard, got nil")
	}
	if !strings.Contains(err.Error(), "matches 2 options") {
		t.Errorf("error %q does not contain 'matches 2 options'", err.Error())
	}
}

func TestCreateTDocWINotFound(t *testing.T) {
	// A WKI code that doesn't match any canonical form of any option
	// must be refused (no submit, no fallback).
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"},
		map[string][]FormOption{
			"hidddlWIReference": {{Value: "78261", Text: "DTS/STQ-332 (TS 104 650)"}},
		},
	)
	resultForm := formHTMLWith(map[string]string{"hidContributionId": "339465", "hidUID": "STQ(26)083006"})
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
		WorkItem: "DTS/STQ-Nope",
	})
	if err == nil {
		t.Fatalf("CreateTDoc: expected error for unknown WKI, got nil")
	}
	if !strings.Contains(err.Error(), "DTS/STQ-Nope") {
		t.Errorf("error %q does not contain the input", err.Error())
	}
}

func TestCreateTDocWIEmptyOptionsFails(t *testing.T) {
	// No <select name="hidddlWIReference"> on the form. A non-empty
	// WorkItem must fail loudly -- the user is explicitly binding a
	// WKI, and silently passing an unbound WKI is the failure mode
	// this resolver exists to prevent.
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"},
		nil, // no selects
	)
	resultForm := formHTMLWith(map[string]string{"hidContributionId": "339466", "hidUID": "STQ(26)083007"})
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
		WorkItem: "78261",
	})
	if err == nil {
		t.Fatalf("CreateTDoc: expected error for empty WKI options, got nil")
	}
	if !strings.Contains(err.Error(), "no work-item options") {
		t.Errorf("error %q does not contain 'no work-item options'", err.Error())
	}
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
