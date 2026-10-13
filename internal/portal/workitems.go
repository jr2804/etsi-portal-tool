package portal

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/auth"
	"github.com/PuerkitoBio/goquery"
)

// WorkItem represents an entry in the ETSI Work Programme for a committee.
//
// WKIID is the portal's own handle for the work item: it is the parameter of the
// detailed report page (`/webapp/WorkProgram/Report_WorkItem.asp?WKI_ID=<id>`),
// which is the only stable way to open that page — see also ReportURL. Code keeps
// the portal's rendering (`DTS/STQ-328 (TS )`) while Number carries the ETSI
// document number separately, empty until the portal assigns one.
type WorkItem struct {
	WKIID        string `json:"wki_id,omitempty"`
	ReportURL    string `json:"report_url,omitempty"`
	Code         string `json:"code"`
	Number       string `json:"number,omitempty"`
	// NumberSlot reports that the portal published a parenthesis pair for the
	// document number, even when it is still empty — the difference between
	// "not yet assigned" and "no such field", which the CLI renders accordingly.
	NumberSlot bool   `json:"number_slot,omitempty"`
	Title        string `json:"title"`
	Version      string `json:"version"`
	Status       string `json:"status"`
	NextStatus   string `json:"next_status"`
	Rapporteur   string `json:"rapporteur"`
	SubCommittee string `json:"sub_committee"`
}

// wiIDRe extracts the work-item id from a report-page href.
var wiIDRe = regexp.MustCompile(`(?i)WKI_ID=(\d+)`)

// wiCodeRe splits the portal's WI cell caption into the code and the
// parenthesised ETSI document number, e.g. "DTS/STQ-328 (TS )" or
// "DEG/STQ-318 (EG 204 110)".
var wiCodeRe = regexp.MustCompile(`^(.+?)\s*\(([^()]*)\)\s*$`)

// splitWiCode separates the WI code from its ETSI document number and reports
// whether the portal published a number slot at all. A slot without a digit is
// not a number: the portal renders not-yet-assigned documents as "(TS )", which
// must not reach the user as an empty parenthesis pair.
func splitWiCode(s string) (code, number string, slot bool) {
	s = strings.TrimSpace(s)
	m := wiCodeRe.FindStringSubmatch(s)
	if m == nil {
		return s, "", false
	}
	code, number = strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
	if !strings.ContainsAny(number, "0123456789") {
		return code, "", true
	}
	return code, number, true
}

// wiStatusChangedRe strips the "Status has changed within the last N days"
// prefix the portal prepends to the status cell of recently changed WIs.
var wiStatusChangedRe = regexp.MustCompile(`Status has changed within the last \d+ days\s*`)

// subTBsFor returns the SubTB parameter for a committee: the committee itself
// followed by its child bodies, ascending — matching the shape the portal's
// selector uses (e.g. "275,634" for STQ + STQMOBILE). The hierarchy comes from
// the embedded committee registry instead of the previous hardcoded
// STQMOBILE (634) value, which was sent for every committee.
func subTBsFor(tbid int) string {
	children := make([]int, 0, 4)
	for id, c := range KnownCommittees {
		if c.Parent == tbid {
			children = append(children, id)
		}
	}
	sort.Ints(children)

	parts := make([]string, 0, len(children)+1)
	parts = append(parts, strconv.Itoa(tbid))
	for _, id := range children {
		parts = append(parts, strconv.Itoa(id))
	}
	return strings.Join(parts, ",")
}

// WorkItemService provides access to the ETSI Work Programme (work items)
// via the Portal_WI pages. Requires an authenticated session.
type WorkItemService struct {
	client *Client
}

// ListWorkItems fetches the work items of a committee from the server-rendered
// work-programme table at Portal_WI/form1.asp. Requires an active session
// (the page is behind the ETSI portal login).
func (s *WorkItemService) ListWorkItems(tbid int) ([]WorkItem, error) {
	if tbid <= 0 {
		return nil, fmt.Errorf("ListWorkItems: invalid TBID %d", tbid)
	}

	url := fmt.Sprintf("%s/Portal_WI/form1.asp?tbid=%d&SubTB=%s&Alone=1",
		s.client.authURL(""), tbid, subTBsFor(tbid))

	html, err := s.client.doGetHTML(url)
	if err != nil {
		return nil, fmt.Errorf("fetching work items: %w", err)
	}

	return parseWorkItemsHTML(html)
}

// parseWorkItemsHTML parses the work-programme table from Portal_WI/form1.asp.
//
// The page has a table with summary="Results":
//   - <TR class="BANNER"><TH colspan="7">NAME</TH></TR> — sub-committee
//     header; applies to all data rows that follow it
//   - <TR class="ODD"> / <TR class="EVEN"> — data rows with cells:
//     [0] WI code link + title, [1] changed flag, [2] download, [3] version,
//     [4] status, [5] next status, [6] rapporteur
func parseWorkItemsHTML(html []byte) ([]WorkItem, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(html)))
	if err != nil {
		return nil, fmt.Errorf("parsing HTML: %w", err)
	}

	var items []WorkItem
	var currentSub string

	doc.Find("table[summary='Results'] tr").Each(func(_ int, row *goquery.Selection) {
		// Sub-committee banner row.
		if row.HasClass("BANNER") {
			th := row.Find("th")
			if th.Length() > 0 {
				currentSub = strings.TrimSpace(th.Text())
			}
			return
		}

		// Only process ODD/EVEN rows (data rows).
		if !row.HasClass("ODD") && !row.HasClass("EVEN") {
			return
		}

		// First cell should contain a link with the WI code.
		firstCell := row.Find("td").First()
		firstLink := firstCell.Find("a").First()
		if firstLink.Length() == 0 {
			return
		}
		linkText := strings.TrimSpace(firstLink.Text())
		if linkText == "" {
			return
		}

		wi := WorkItem{SubCommittee: currentSub}

		// The first cell contains: <a href="…/Report_WorkItem.asp?WKI_ID=N">WI-CODE</a> <BR> Title.
		// The href is the only place the portal exposes the work-item id, and the
		// text after the link is the FULL title (the CLI table used to truncate it).
		wi.Code = linkText
		if href, ok := firstLink.Attr("href"); ok {
			if m := wiIDRe.FindStringSubmatch(href); m != nil {
				wi.WKIID = m[1]
				wi.ReportURL = auth.PortalBase + href
			}
		}
		wi.Code, wi.Number, wi.NumberSlot = splitWiCode(linkText)
		// Title is the text after the link in the first cell.
		fullText := strings.TrimSpace(firstCell.Text())
		if strings.HasPrefix(fullText, linkText) {
			wi.Title = strings.TrimSpace(fullText[len(linkText):])
		}

		// Remaining columns: version, status, next status, rapporteur.
		cells := row.Find("td")
		if cells.Length() >= 7 {
			wi.Version = strings.TrimSpace(cells.Eq(3).Text())
			wi.Status = strings.TrimSpace(cells.Eq(4).Text())
			wi.NextStatus = strings.TrimSpace(cells.Eq(5).Text())
			wi.Rapporteur = strings.TrimSpace(cells.Eq(6).Text())
		}

		// Clean up status text (remove "Status has changed within the last N days" prefix).
		wi.Status = strings.TrimSpace(wiStatusChangedRe.ReplaceAllString(wi.Status, ""))

		items = append(items, wi)
	})

	return items, nil
}
