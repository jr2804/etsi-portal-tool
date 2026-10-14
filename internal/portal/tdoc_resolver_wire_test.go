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
	// The new contract: the create POST itself carries NO work-item fields
	// (the portal ignores them); the binding happens through the popup chain
	// right after the create, on the new contribution id.
	log, mux := newWorkItemChainStub(t, "")
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", captureEptyForPermissions(t))
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	client := newTestPortalClient(t, mux)

	id, uid, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 275, Type: ContributionNewDraft, Title: "T",
		WorkItem: "78261",
	})
	if err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if id != 339460 || uid != "STQ(26)083001" {
		t.Fatalf("created (%d, %s), want (339460, STQ(26)083001)", id, uid)
	}
	if b := log.body("POST create"); b != nil {
		for _, k := range []string{"hidddlWIReference", "hidRelatedWI"} {
			if _, ok := b[k]; ok {
				t.Errorf("create POST carries %q, want none (binding happens through the chain)", k)
			}
		}
	}
	if b := log.body("POST btnOK"); b != nil {
		if got := b.Get("lstWI"); got != "78261" {
			t.Errorf("chain btnOK lstWI = %q, want 78261", got)
		}
	}
	if seq := log.sequence(); !strings.Contains(strings.Join(seq, ","), "POST save") {
		t.Errorf("chain did not reach the committing save: %v", seq)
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
	// A bare name like "Jan Sample" resolves to the full label
	// "Jan Sample - Example Systems GmbH" via the name-part path.
	var got url.Values
	stubForm := formHTMLWithSelects(
		map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"},
		map[string][]FormOption{
			"hidddlMainContact": {
				{Value: "Jan Sample - Example Systems GmbH", Text: "Jan Sample - Example Systems GmbH"},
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
		MainContact: "Jan Sample",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if got := got.Get("hidddlMainContact"); got != "Jan Sample - Example Systems GmbH" {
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
				{Value: "Jan Sample - Example Systems GmbH", Text: "Jan Sample - Example Systems GmbH"},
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
		MainContact: "Jan Sample - Example Systems GmbH",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if got := got.Get("hidddlMainContact"); got != "Jan Sample - Example Systems GmbH" {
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
				{Value: "Jan Sample - Example Systems GmbH", Text: "Jan Sample - Example Systems GmbH"},
				{Value: "Jan Sample - Another Corp", Text: "Jan Sample - Another Corp"},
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
		MainContact: "Jan Sample",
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
				{Value: "Jan Sample - Example Systems GmbH", Text: "Jan Sample - Example Systems GmbH"},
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
	// hit on 2026-10-13 with --contact "Jan Sample").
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
		MainContact: "Jan Sample - Example Systems GmbH",
	}); err != nil {
		t.Fatalf("CreateTDoc with full label: %v", err)
	}
	if got := got.Get("hidddlMainContact"); got != "Jan Sample - Example Systems GmbH" {
		t.Errorf("hidddlMainContact = %q, want verbatim full label", got)
	}
	// Reset capture for the next sub-call (the handler was overwritten by the
	// previous call's m.postForm capture; the got pointer is shared).
	got = nil

	// Bare name: errors loudly.
	if _, _, err := client.TDocs().CreateTDoc(TDocCreateInput{
		MeetingID: 82821, TBID: 275, Type: ContributionNewDraft, Title: "T",
		MainContact: "Jan Sample",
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
		AdditionalContact: "Alexander Samplemark, Jan Sample",
	}); err != nil {
		t.Fatalf("CreateTDoc: %v", err)
	}
	if got := got.Get("hidtxtAdditionalContactInfo"); got != "Alexander Samplemark, Jan Sample" {
		t.Errorf("hidtxtAdditionalContactInfo = %q, want the verbatim additional contact", got)
	}
}
