package portal

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// The meeting-scoped page is a Telerik RadGrid: no colUID/colTYPE classes, so
// the parser reads the numeric id and status from ATTRIBUTES and indexes the
// text columns from the END (stable when leading cells vary).
func TestParseContributionSearchHTML(t *testing.T) {
	html := `<html><body><table>` +
		`<tr class="rgRow">` +
		`<td class="rgResizeCol">&nbsp;</td>` +
		`<td><span class="gridChkBox" contribStatus="Available" pk="345068"></span>` +
		`<input type="hidden" name="ResultRadGrid$ctl00$ctl04$ctl00" value="345068" /></td>` +
		`<td><a>STQ(26)083008a1</a></td>` +
		`<td>Other - Invitation</td><td>Available</td><td>Acme GmbH</td><td>Other</td></tr>` +
		// Second row deliberately omits the leading resize cell.
		`<tr class="rgAltRow">` +
		`<td><span class="gridChkBox" contribStatus="Reserved" pk="338669"></span></td>` +
		`<td><a>STQ(26)083003</a></td>` +
		`<td>Report - RESERVED</td><td>Reserved</td><td>Acme GmbH</td><td>Report</td></tr>` +
		`</table></body></html>`

	docs, err := parseContributionSearchHTML([]byte(html))
	if err != nil {
		t.Fatalf("parseContributionSearchHTML: %v", err)
	}
	if len(docs) != 2 {
		t.Fatalf("len(docs) = %d, want 2", len(docs))
	}

	first := docs[0]
	if first.UID != "STQ(26)083008a1" || first.NumericID != "345068" || first.Status != "Available" ||
		first.Type != "Other" || first.Source != "Acme GmbH" || first.Title != "Other - Invitation" {
		t.Errorf("first row = %+v", first)
	}
	second := docs[1]
	if second.UID != "STQ(26)083003" || second.NumericID != "338669" || second.Status != "Reserved" || second.Type != "Report" {
		t.Errorf("second row (no resize cell) = %+v", second)
	}
}

// A row without a recognisable display UID (e.g. a header or a totals row) is
// skipped rather than emitted as an empty document.
func TestParseContributionSearchHTMLSkipsUidlessRows(t *testing.T) {
	html := `<table><tr class="rgRow"><td><span class="gridChkBox" pk="1"></span></td><td>Summary</td>` +
		`</tr></table>`
	docs, err := parseContributionSearchHTML([]byte(html))
	if err != nil {
		t.Fatalf("parseContributionSearchHTML: %v", err)
	}
	if len(docs) != 0 {
		t.Errorf("docs = %+v, want none", docs)
	}
}

// ListTDocsForMeeting must use the portal's meeting-scoped page — the
// committee portlet ignores MeetingID and answers with the whole committee
// (etsi-7sa).
func TestListTDocsForMeetingUsesMeetingScopedPage(t *testing.T) {
	var gotPath, gotQuery string
	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionSearchForm.aspx", func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<table><tr class="rgRow">`+
			`<td><span class="gridChkBox" contribStatus="Available" pk="338667"></span></td>`+
			`<td><a>STQ(26)083001</a></td>`+
			`<td>Other - Invitation</td><td>Available</td><td>Acme</td><td>Other</td></tr></table>`)
	})
	mux.HandleFunc("/ngppapp/ContributionPortlet.aspx", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("meeting listing must not use the committee-wide portlet")
	})

	client := newTestPortalClient(t, mux)
	docs, err := client.Documents().ListTDocsForMeeting(84544)
	if err != nil {
		t.Fatalf("ListTDocsForMeeting: %v", err)
	}
	if gotPath != "/ngppapp/ContributionSearchForm.aspx" {
		t.Errorf("path = %q, want /ngppapp/ContributionSearchForm.aspx", gotPath)
	}
	if !strings.Contains(gotQuery, "MeetingId=84544") {
		t.Errorf("query = %q, want it to carry MeetingId=84544", gotQuery)
	}
	if len(docs) != 1 || docs[0].UID != "STQ(26)083001" || docs[0].NumericID != "338667" {
		t.Errorf("docs = %+v, want the single stubbed row", docs)
	}
}
