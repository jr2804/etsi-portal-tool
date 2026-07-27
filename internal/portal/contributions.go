package portal

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// ScrapedTDoc holds a technical document entry from the contribution portlet.
type ScrapedTDoc struct {
	UID       string `json:"uid"`        // Display UID: STQ(26)082029
	NumericID string `json:"numeric_id"` // Internal portal ID: 339450 (for downloads)
	Type      string `json:"type"`       // Agenda, Draft, Report, LSin, LSout, etc.
	Title     string `json:"title"`
	Status    string `json:"status"`     // Available, Accepted, Revised, Noted, etc.
	For       string `json:"for,omitempty"`
	Meeting   string `json:"meeting,omitempty"`
	Source    string `json:"source,omitempty"`
}

// contributionIDRe matches viewContribution(N) in onclick handlers.
var contributionIDRe = regexp.MustCompile(`viewContribution\((\d+)\)`)

// ListTDocsHTTP loads the contribution portlet for a meeting via plain HTTP
// (no browser needed) and extracts the TDoc list from the server-rendered table.
//
// The contribution portlet is server-rendered ASP.NET with a RadGrid.
// By default it shows 50 items; this method performs an ASP.NET postback
// to select "All" items per page, getting the complete list in one request.
//
// No authentication required — contributions are publicly visible.
func (s *DocumentService) ListTDocsHTTP(tbid int, meetingID string) ([]ScrapedTDoc, error) {
	baseURL := s.client.authURL("")
	pageURL := fmt.Sprintf("%s/ngppapp/ContributionPortlet.aspx?tbid=%d&MeetingID=%s&Alone=1",
		baseURL, tbid, meetingID)

	// Step 1: Fetch the initial page to get ASP.NET form fields.
	html, err := s.fetchPage(pageURL)
	if err != nil {
		return nil, fmt.Errorf("fetching contribution page: %w", err)
	}

	// Step 2: Check if we need to paginate to "All".
	// The dropdown ddlNbItemsPerPage with value "0" = All.
	if strings.Contains(string(html), `ddlNbItemsPerPage`) {
		html, err = s.postbackAll(pageURL, string(html))
		if err != nil {
			return nil, fmt.Errorf("postback to select all items: %w", err)
		}
	}

	// Step 3: Parse the HTML.
	return parseContributionHTML(string(html))
}

// fetchPage does a plain GET and returns the body.
func (s *DocumentService) fetchPage(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	s.client.SetUserAgent(req)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := s.client.auth.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)
	}

	return readResponse(resp)
}

// postbackAll performs an ASP.NET postback to set the page size dropdown to "All".
func (s *DocumentService) postbackAll(pageURL, html string) ([]byte, error) {
	viewState := extractFormField(html, "__VIEWSTATE")
	eventValidation := extractFormField(html, "__EVENTVALIDATION")
	viewStateGen := extractFormField(html, "__VIEWSTATEGENERATOR")

	form := url.Values{
		"__VIEWSTATE":          {viewState},
		"__EVENTVALIDATION":    {eventValidation},
		"__VIEWSTATEGENERATOR": {viewStateGen},
		"__EVENTTARGET":        {"ddlNbItemsPerPage"},
		"__EVENTARGUMENT":      {""},
		"ddlNbItemsPerPage":    {"0"}, // 0 = All
	}

	req, err := http.NewRequest(http.MethodPost, pageURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	s.client.SetUserAgent(req)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := s.client.auth.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("POST postback: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("POST postback: HTTP %d", resp.StatusCode)
	}

	return readResponse(resp)
}

// extractFormField extracts the value of a hidden ASP.NET form field.
// ASP.NET hidden inputs carry both a name and an id attribute with the same
// value, so we match either to be robust to which one is present.
func extractFormField(html, fieldName string) string {
	re := regexp.MustCompile(`(?:name|id)="` + regexp.QuoteMeta(fieldName) + `" value="([^"]*)"`)
	if m := re.FindStringSubmatch(html); len(m) > 1 {
		return m[1]
	}
	return ""
}

// parseContributionHTML extracts TDoc entries from the server-rendered HTML.
// Each data row has class "oddrow" (or "evenrow") with cells tagged by CSS class:
// colUID, colTYPE, colTITLE, colSTATUS, colFOR, colMTG.
// The numeric contribution ID is in the viewContribution(N) onclick handler.
func parseContributionHTML(html string) ([]ScrapedTDoc, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("parsing HTML: %w", err)
	}

	var docs []ScrapedTDoc

	doc.Find("tr.oddrow, tr.evenrow").Each(func(_ int, row *goquery.Selection) {
		td := ScrapedTDoc{}

		// UID from the colUID cell.
		row.Find("td.colUID").Each(func(_ int, s *goquery.Selection) {
			td.UID = strings.TrimSpace(s.Text())
		})
		if td.UID == "" {
			return
		}

		// Numeric ID from viewContribution(N) onclick handler.
		row.Find("img, a, span").Each(func(_ int, s *goquery.Selection) {
			if td.NumericID != "" {
				return
			}
			onclick, _ := s.Attr("onclick")
			if m := contributionIDRe.FindStringSubmatch(onclick); len(m) > 1 {
				td.NumericID = m[1]
			}
		})

		// Type, Title, Status, For, Meeting — by CSS class.
		row.Find("td.colTYPE").Each(func(_ int, s *goquery.Selection) { td.Type = strings.TrimSpace(s.Text()) })
		row.Find("td.colTITLE").Each(func(_ int, s *goquery.Selection) { td.Title = cleanTitle(s.Text()) })
		row.Find("td.colSTATUS").Each(func(_ int, s *goquery.Selection) { td.Status = strings.TrimSpace(s.Text()) })
		row.Find("td.colFOR").Each(func(_ int, s *goquery.Selection) { td.For = strings.TrimSpace(s.Text()) })
		row.Find("td.colMTG").Each(func(_ int, s *goquery.Selection) { td.Meeting = strings.TrimSpace(s.Text()) })

		docs = append(docs, td)
	})

	return docs, nil
}

// cleanTitle removes HTML artifacts and collapses whitespace.
func cleanTitle(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Join(strings.Fields(s), " ")
	return s
}
