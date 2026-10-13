package portal

import (
	"net/http"
	"os"
	"strings"
	"testing"
)

// loadWorkItemsFixture reads the golden Portal_WI/form1.asp capture.
func loadWorkItemsFixture(t *testing.T) []byte {
	t.Helper()
	html, err := os.ReadFile("testdata/workitems_form1.html")
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	return html
}

func TestParseWorkItemsHTMLGolden(t *testing.T) {
	items, err := parseWorkItemsHTML(loadWorkItemsFixture(t))
	if err != nil {
		t.Fatalf("parseWorkItemsHTML: %v", err)
	}

	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}

	// Row 1: plain ODD row under the STQ banner. Code and the ETSI document
	// number are separate fields now (the caption used to be kept raw), and the
	// link's WKI id is carried so the report page can be opened without guessing.
	w0 := items[0]
	if w0.Code != "DEG/STQ-00318" {
		t.Errorf("Code = %q, want the code without the number caption", w0.Code)
	}
	if w0.Number != "EG 204 110" || !w0.NumberSlot {
		t.Errorf("Number = %q, slot = %v, want %q/true", w0.Number, w0.NumberSlot, "EG 204 110")
	}
	if w0.WKIID != "73685" {
		t.Errorf("WKIID = %q, want %q", w0.WKIID, "73685")
	}
	if !strings.Contains(w0.ReportURL, "Report_WorkItem.asp?WKI_ID=73685") {
		t.Errorf("ReportURL = %q, want the portal report page", w0.ReportURL)
	}
	if w0.Title != "Unified test methods and requirements for parts of DECT" {
		t.Errorf("Title = %q, want %q", w0.Title, "Unified test methods and requirements for parts of DECT")
	}
	if w0.Version != "1.1.2" {
		t.Errorf("Version = %q, want %q", w0.Version, "1.1.2")
	}
	if w0.Status != "Published" {
		t.Errorf("Status = %q, want %q", w0.Status, "Published")
	}
	if w0.NextStatus != "" {
		t.Errorf("NextStatus = %q, want empty", w0.NextStatus)
	}
	if w0.Rapporteur != "Smith, John" {
		t.Errorf("Rapporteur = %q, want %q", w0.Rapporteur, "Smith, John")
	}
	if w0.SubCommittee != "STQ" {
		t.Errorf("SubCommittee = %q, want %q", w0.SubCommittee, "STQ")
	}

	// Row 2: EVEN row with "Status has changed within the last N days" prefix.
	// The fixture's caption carries no number slot at all, so nothing may claim
	// the number is unassigned.
	w1 := items[1]
	if w1.Code != "DTS/STQ-00342" {
		t.Errorf("Code = %q, want %q", w1.Code, "DTS/STQ-00342")
	}
	if w1.Number != "" || w1.NumberSlot {
		t.Errorf("Number = %q slot = %v, want empty/false (no parenthesis in the caption)", w1.Number, w1.NumberSlot)
	}
	if w1.Status != "Under Approval" {
		t.Errorf("Status = %q, want %q (prefix must be stripped)", w1.Status, "Under Approval")
	}
	if w1.NextStatus != "Approval" {
		t.Errorf("NextStatus = %q, want %q", w1.NextStatus, "Approval")
	}
	if w1.Rapporteur != "Doe, Jane" {
		t.Errorf("Rapporteur = %q, want %q", w1.Rapporteur, "Doe, Jane")
	}
	if w1.SubCommittee != "STQ" {
		t.Errorf("SubCommittee = %q, want %q", w1.SubCommittee, "STQ")
	}

	// Row 3: ODD row under the second (STQMOBILE) banner.
	w2 := items[2]
	if w2.Code != "DTS/STQMOBILE-00012" {
		t.Errorf("Code = %q, want %q", w2.Code, "DTS/STQMOBILE-00012")
	}
	if w2.Status != "Under Revision" {
		t.Errorf("Status = %q, want %q", w2.Status, "Under Revision")
	}
	if w2.SubCommittee != "STQMOBILE" {
		t.Errorf("SubCommittee = %q, want %q", w2.SubCommittee, "STQMOBILE")
	}
}

func TestParseWorkItemsHTMLEmpty(t *testing.T) {
	items, err := parseWorkItemsHTML([]byte("<html><body><table summary='Results'></table></body></html>"))
	if err != nil {
		t.Fatalf("parseWorkItemsHTML empty: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected 0 items, got %d", len(items))
	}
}

func TestParseWorkItemsHTMLSkipsNonDataRows(t *testing.T) {
	html := `<table summary="Results">
<tr class="ODD"><td>no link, no code</td><td></td><td></td><td>1.0.0</td><td>X</td><td>Y</td><td>Z</td></tr>
<tr class="OTHER"><td><a href="#">DTS/X-0001</a></td><td></td><td></td><td>1.0.0</td><td>X</td><td>Y</td><td>Z</td></tr>
<tr class="ODD"><td><a href="#"></a> empty link text</td><td></td><td></td><td>1.0.0</td><td>X</td><td>Y</td><td>Z</td></tr>
</table>`
	items, err := parseWorkItemsHTML([]byte(html))
	if err != nil {
		t.Fatalf("parseWorkItemsHTML: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected 0 items (no usable data rows), got %d", len(items))
	}
}

func TestParseWorkItemsHTMLShortRow(t *testing.T) {
	// Fewer than 7 cells: code/title still captured, columns stay empty.
	html := `<table summary="Results">
<tr class="BANNER"><th colspan="7">STQ</th></tr>
<tr class="ODD"><td><a href="#">DTS/STQ-00001</a><br>Short row title</td><td></td></tr>
</table>`
	items, err := parseWorkItemsHTML([]byte(html))
	if err != nil {
		t.Fatalf("parseWorkItemsHTML: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	w := items[0]
	if w.Code != "DTS/STQ-00001" {
		t.Errorf("Code = %q, want %q", w.Code, "DTS/STQ-00001")
	}
	if w.Title != "Short row title" {
		t.Errorf("Title = %q, want %q", w.Title, "Short row title")
	}
	if w.Version != "" || w.Status != "" || w.NextStatus != "" || w.Rapporteur != "" {
		t.Errorf("short row columns should be empty, got %+v", w)
	}
}

func TestListWorkItemsInvalidTBID(t *testing.T) {
	client := newTestPortalClient(t, http.NewServeMux())
	_, err := client.WorkItems().ListWorkItems(0)
	if err == nil {
		t.Fatal("expected error for invalid TBID")
	}
	if !strings.Contains(err.Error(), "invalid TBID") {
		t.Errorf("error = %q, want it to contain 'invalid TBID'", err.Error())
	}
}

func TestListWorkItemsSuccess(t *testing.T) {
	golden := loadWorkItemsFixture(t)

	mux := http.NewServeMux()
	mux.HandleFunc("/Portal_WI/form1.asp", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		q := r.URL.Query()
		if q.Get("tbid") != "275" {
			t.Errorf("tbid = %q, want 275", q.Get("tbid"))
		}
		if q.Get("SubTB") != "275,634" {
			t.Errorf("SubTB = %q, want 275,634", q.Get("SubTB"))
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write(golden)
	})

	client := newTestPortalClient(t, mux)
	items, err := client.WorkItems().ListWorkItems(275)
	if err != nil {
		t.Fatalf("ListWorkItems: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	if items[0].Code != "DEG/STQ-00318" || items[0].Number != "EG 204 110" || items[0].WKIID != "73685" {
		t.Errorf("items[0] = %q / %q / %q, want the code, its ETSI number and the WKI id",
			items[0].Code, items[0].Number, items[0].WKIID)
	}
}

func TestListWorkItemsServerError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/Portal_WI/form1.asp", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	client := newTestPortalClient(t, mux)
	_, err := client.WorkItems().ListWorkItems(275)
	if err == nil {
		t.Fatal("expected error for server error")
	}
	if !strings.Contains(err.Error(), "fetching work items") {
		t.Errorf("error = %q, want it to contain 'fetching work items'", err.Error())
	}
}
