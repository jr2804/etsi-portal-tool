package portal

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jr2804/etsi-portal-tool/internal/tlsclient"
)

// specRows renders the JSON the standards endpoint serves: every value a string
// (or null), 50 rows per page, total_count repeated on each row.
func specRows(total int, rows ...string) string {
	return "[" + strings.Join(rows, ",") + fmt.Sprintf(`,{"RowNum":"2","total_count":"%d","wki_id":"75081","TITLE":"t","WKI_REFERENCE":"RTS/MSG-001132","EDSpathname":null,"EDSPDFfilename":null,"EDSARCfilename":null,"ETSI_DELIVERABLE":"ETSI TS 103 683 V1.1.1 (2020-09)","STATUS_CODE":"12","ACTION_TYPE":"PU","IsCurrent":"0","superseded":"1","TB":"Mobile Standards Group","Keywords":null}]`, total)
}

const specRowPublished = `{"RowNum":"1","total_count":"102","wki_id":"63498","TITLE":"Next Generation eCall","WKI_REFERENCE":"RTS/MSG-001132","EDSpathname":"etsi_ts/103600_103699/103683/02.01.01_60/","EDSPDFfilename":"ts_103683v020101p.pdf","EDSARCfilename":"ts_103683v020101p0.zip","ETSI_DELIVERABLE":"ETSI TS 103 683 V2.1.1 (2023-02)","STATUS_CODE":"12","ACTION_TYPE":"PU","IsCurrent":"1","superseded":"0","TB":"Mobile Standards Group","Keywords":"ecall,TESTING"}`

func TestSearchSpecsParsesRowsAndSendsFilters(t *testing.T) {
	var got url.URL
	c := newTestPortalClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r.URL
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, specRows(102, specRowPublished))
	}))
	page, err := c.Specs().SearchSpecs(SpecOptions{Query: "eCall", TBID: 520, Type: "ts", Statuses: []string{"Published"}})
	if err != nil {
		t.Fatalf("SearchSpecs: %v", err)
	}
	q := got.Query()
	if got.Path != "/custom/standardssearch/data.php" {
		t.Fatalf("path %q", got.Path)
	}
	for param, want := range map[string]string{
		"format": "json", "search": "eCall", "page": "1", "TB": "520", "stdType": "TS",
		"published": "1", "onApproval": "0", "withdrawn": "0", "historical": "0", "isCurrent": "0",
	} {
		if q.Get(param) != want {
			t.Errorf("%s = %q, want %q", param, q.Get(param), want)
		}
	}
	if len(page.Specs) != 2 || page.Total != 102 || page.Pages != 3 || page.Page != 1 {
		t.Fatalf("page = %+v, %d specs", page, len(page.Specs))
	}
	s := page.Specs[0]
	if s.WKIID != "63498" || s.Type != "TS" || s.Status != "Published" || !s.Current || s.Reference != "RTS/MSG-001132" {
		t.Errorf("spec 0 = %+v", s)
	}
	if s.PDFURL != StandardsDeliverBase+"etsi_ts/103600_103699/103683/02.01.01_60/ts_103683v020101p.pdf" {
		t.Errorf("PDFURL = %q", s.PDFURL)
	}
	if s.WordURL != WorkItemWordURL("63498") {
		t.Errorf("WordURL = %q", s.WordURL)
	}
	// A superseded older version has no files: no URLs must be invented for it.
	old := page.Specs[1]
	if old.PDFURL != "" || old.ArchiveURL != "" || old.WordURL != WorkItemWordURL("75081") || !old.Superseded || old.Current {
		t.Errorf("spec 1 = %+v", old)
	}
}

func TestSearchSpecsEmptyResultAndBadStatus(t *testing.T) {
	c := newTestPortalClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `[]`)
	}))
	page, err := c.Specs().SearchSpecs(SpecOptions{Query: "zzqqxxyy", Page: 3})
	if err != nil {
		t.Fatalf("SearchSpecs: %v", err)
	}
	if len(page.Specs) != 0 || page.Total != 0 || page.Pages != 0 || page.Page != 3 {
		t.Fatalf("page = %+v", page)
	}
	if _, err := c.Specs().SearchSpecs(SpecOptions{Statuses: []string{"draft"}}); err == nil {
		t.Fatal("unknown status must be rejected before any request")
	}
}

func TestSpecStatusMirrorsTheSite(t *testing.T) {
	for _, tc := range []struct{ code, action, want string }{
		{"12", "WD", "Withdrawn"}, {"9", "AP", "On Approval"}, {"13", "PU", "Historical"},
		{"12", "PU", "Published"}, {"", "", "Unknown"},
	} {
		if got := specStatus(tc.code, tc.action); got != tc.want {
			t.Errorf("specStatus(%q,%q) = %q, want %q", tc.code, tc.action, got, tc.want)
		}
	}
}

func TestSpecsFiltersVocabulary(t *testing.T) {
	c := newTestPortalClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"keywords":[{"KEYWORD_CODE":"eCall"}],"stdTypes":[{"name":"ETSI Standard","type":"ES"}],`+
			`"tbs":[{"tb_title":"MSG","tb_id":"520"}],"mandates":[],"frequencies":[]}`)
	}))
	f, err := c.Specs().Filters()
	if err != nil {
		t.Fatalf("Filters: %v", err)
	}
	if len(f.Bodies) != 1 || f.Bodies[0].ID != 520 || f.Bodies[0].Name != "MSG" || len(f.Types) != 1 || f.Types[0].Code != "ES" || len(f.Keywords) != 1 {
		t.Fatalf("filters = %+v", f)
	}
}

const docxMagic = "PK\x03\x04\x14\x00\x06\x00"

func TestDownloadWordSourceFollowsToTheDocument(t *testing.T) {
	c := newTestPortalClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/webapp/workprogram/LogonRedirection.asp":
			http.Redirect(w, r, "/webapp/WorkProgram/Word/63498.docx", http.StatusFound)
		case "/webapp/WorkProgram/Word/63498.docx":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="en_301683v010201a.docx"`)
			fmt.Fprint(w, docxMagic+"payload")
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	}))
	body, name, err := c.WorkItems().DownloadWordSource("63498")
	if err != nil {
		t.Fatalf("DownloadWordSource: %v", err)
	}
	if name != "en_301683v010201a.docx" || !strings.HasSuffix(string(body), "payload") {
		t.Fatalf("name %q, body %q", name, body)
	}
}

func TestDownloadWordSourceLoginWall(t *testing.T) {
	c := newTestPortalClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/webapp/workprogram/LogonRedirection.asp" {
			http.Redirect(w, r, "/webapp/protect/NTaccount.asp?Wki_Id=63498", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html>Please log in</html>")
	}))
	_, _, err := c.WorkItems().DownloadWordSource("63498")
	if !errors.Is(err, tlsclient.ErrLoginRedirect) {
		t.Fatalf("login wall = %v, want ErrLoginRedirect", err)
	}
}

func TestDownloadWordSourceWithoutADocument(t *testing.T) {
	c := newTestPortalClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html>Not ready for download</html>")
	}))
	_, _, err := c.WorkItems().DownloadWordSource("63498")
	if !errors.Is(err, ErrNoWordSource) {
		t.Fatalf("html answer = %v, want ErrNoWordSource", err)
	}
	if _, _, err := c.WorkItems().DownloadWordSource("abc"); err == nil {
		t.Fatal("non-numeric WKI id must be rejected")
	}
}

func TestWordSourceNameFromMagic(t *testing.T) {
	for _, tc := range []struct {
		disposition, contentType, body, wantName string
		wantEmpty                                bool
	}{
		{`attachment; filename="d.doc"`, "", "D0CF11E0abc", "d.doc", false},
		{"", "application/msword", "x", "wki-7.doc", false},
		{"", "", docxMagic, "wki-7.docx", false},
		{"", "text/html", "<html>", "", true},
		{`attachment; filename="12"`, "", docxMagic, "wki-7.docx", false},
	} {
		name, _ := wordSourceName("7", tc.disposition, tc.contentType, []byte(tc.body))
		if name != tc.wantName {
			t.Errorf("wordSourceName(%q,%q,%q) = %q, want %q", tc.disposition, tc.contentType, tc.body, name, tc.wantName)
		}
	}
}

// TestSpecsLiveFixtureDecodes replays a recorded answer of the live endpoint
// (2026-12-12, first three rows of the "eCall" search, titles replaced).
func TestSpecsLiveFixtureDecodes(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "standards_search.json"))
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	c := newTestPortalClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write(raw)
	}))
	page, err := c.Specs().SearchSpecs(SpecOptions{Query: "eCall"})
	if err != nil {
		t.Fatalf("SearchSpecs: %v", err)
	}
	if len(page.Specs) != 3 || page.Total != 102 {
		t.Fatalf("page = %d specs, total %d", len(page.Specs), page.Total)
	}
	for _, s := range page.Specs {
		if s.WKIID == "" || s.Deliverable == "" || s.Type == "" || s.PDFURL == "" || s.WordURL == "" {
			t.Errorf("incomplete spec %+v", s)
		}
	}
}
