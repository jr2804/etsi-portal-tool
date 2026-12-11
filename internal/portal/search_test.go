package portal

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

// portletSearchPage renders a contribution-portlet search result page in the
// shape the live portal serves (verified 2026-12-11): a page-size dropdown and
// oddrow/evenrow rows tagged by CSS class, the numeric ID in viewContribution.
func portletSearchPage(uid, title string, id int) string {
	row := func(uid, title string, id int) string {
		return fmt.Sprintf(`<tr class="oddrow"><td class="colUID">%s</td><td class="colTYPE">Report</td>`+
			`<td class="colTITLE">%s</td><td class="colSTATUS">Available</td><td class="colMTG">STQ#83</td>`+
			`<td><span onclick="viewContribution(%d);">view</span></td></tr>`, uid, title, id)
	}
	return `<html><body><select name="ddlNbItemsPerPage"><option value="50">50</option><option value="0">All</option></select>` +
		`<input type="hidden" name="__VIEWSTATE" id="__VIEWSTATE" value="vs1" />` +
		`<input type="hidden" name="__EVENTVALIDATION" id="__EVENTVALIDATION" value="ev1" />` +
		`<input type="hidden" name="__VIEWSTATEGENERATOR" id="__VIEWSTATEGENERATOR" value="gen1" />` +
		`<table>` + row(uid, title, id) + `</table></body></html>`
}

func TestSearchTDocsExpandsToAllRowsAndTagsCommittee(t *testing.T) {
	const page = `<html><body><select name="ddlNbItemsPerPage"></select>
	<input type="hidden" name="__VIEWSTATE" value="vs" /><input type="hidden" name="__EVENTVALIDATION" value="ev" />
	<input type="hidden" name="__VIEWSTATEGENERATOR" value="g" /><input type="hidden" name="hidTbId" value="275" /><table>
	<tr class="oddrow"><td class="colUID">S4-260123</td><td class="colTYPE">Draft</td><td class="colTITLE">eCall
	  test   report</td><td class="colSTATUS">Available</td><td class="colMTG">S4#146</td><td><span onclick="viewContribution(4242);">v</span></td></tr>
	<tr class="evenrow"><td class="colUID">S4-260124</td><td class="colTYPE">Report</td><td class="colTITLE">Report on eCall</td><td class="colSTATUS">Accepted</td><td><span onclick="viewContribution(4243);">v</span></td></tr>
	</table></body></html>`
	var gets, posts int32
	var gotQuery, gotForm, gotEchoed string
	c := newTestPortalClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			atomic.AddInt32(&gets, 1)
			gotQuery = r.URL.Query().Get("searchText")
			fmt.Fprint(w, page)
		case http.MethodPost:
			atomic.AddInt32(&posts, 1)
			_ = r.ParseForm()
			gotForm = r.Form.Get("ddlNbItemsPerPage")
			// The page's own fields must come back: the portlet rejects a bare
			// three-field postback with HTTP 400.
			gotEchoed = r.Form.Get("__VIEWSTATE") + "/" + r.Form.Get("hidTbId") + "/" + r.Form.Get("__EVENTTARGET")
			fmt.Fprint(w, page)
		}
	}))
	docs, err := c.Documents().SearchTDocs(SearchOptions{
		Query:     "eCall",
		TBIDs:     []int{281},
		Committee: func(int) string { return "S4" },
	})
	if err != nil {
		t.Fatalf("SearchTDocs: %v", err)
	}
	if gets != 1 || posts != 1 {
		t.Fatalf("requests: %d GET, %d POST; want 1 each (page, then the All postback)", gets, posts)
	}
	if gotEchoed != "vs/275/ddlNbItemsPerPage" {
		t.Errorf("postback echoed %q, want the page's VIEWSTATE, hidTbId and the event target", gotEchoed)
	}
	if gotQuery != "eCall" || gotForm != "0" {
		t.Fatalf("searchText=%q ddlNbItemsPerPage=%q; want eCall and 0", gotQuery, gotForm)
	}
	if len(docs) != 2 {
		t.Fatalf("got %d docs, want 2", len(docs))
	}
	first := docs[0]
	if first.UID != "S4-260123" || first.NumericID != "4242" || first.Title != "eCall test report" {
		t.Errorf("first row parsed as %+v", first)
	}
	if first.Committee != "S4" || first.TBID != 281 {
		t.Errorf("committee context = %q/%d, want S4/281", first.Committee, first.TBID)
	}
	if docs[1].Meeting != "" {
		t.Errorf("missing colMTG must stay empty, got %q", docs[1].Meeting)
	}
}

func TestSearchTDocsNoHitsAndPartialFailure(t *testing.T) {
	// tbid 1 answers with an empty table, tbid 2 is unreachable, tbid 3 has
	// one hit: the hit is returned, the failure is not fatal.
	var hits int32
	c := newTestPortalClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("tbid") {
		case "1":
			fmt.Fprint(w, `<table></table>`)
		case "2":
			http.Error(w, "boom", http.StatusInternalServerError)
		default:
			atomic.AddInt32(&hits, 1)
			fmt.Fprint(w, portletSearchPage("S4-260123", "Report on eCall", 4242))
		}
	}))
	docs, err := c.Documents().SearchTDocs(SearchOptions{Query: "eCall", TBIDs: []int{1, 2, 3}})
	if err != nil {
		t.Fatalf("partial failure must not fail the search: %v", err)
	}
	if len(docs) != 1 {
		t.Fatalf("got %d docs, want the 1 hit", len(docs))
	}

	_, err = c.Documents().SearchTDocs(SearchOptions{Query: "eCall", TBIDs: []int{2}})
	if err == nil || !strings.Contains(err.Error(), "all 1 committee") {
		t.Fatalf("every committee failing must be an error naming the count, got %v", err)
	}
}

func TestParsePortletRowsSkipsRowsWithoutUID(t *testing.T) {
	docs, err := parsePortletRows(`<table><tr class="oddrow"><td class="colTITLE">no uid</td></tr>` +
		`<tr class="evenrow"><td class="colUID"> S4-1 </td><td class="colTITLE">A
		B</td></tr></table>`)
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 1 || docs[0].UID != "S4-1" || docs[0].Title != "A B" {
		t.Fatalf("got %+v", docs)
	}
}
