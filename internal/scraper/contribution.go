package scraper

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/chromedp/chromedp"
)

// DumpContributionPage loads the contribution portlet for a meeting
// and dumps the rendered HTML for debugging.
func DumpContributionPage(ctx context.Context, meetingID string, outputPath string) error {
	url := fmt.Sprintf("%s/ngppapp/ContributionPortlet.aspx?tbid=275&MeetingID=%s&Alone=1", PortalBase, meetingID)

	var pageHTML string

	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.WaitReady("body"),
		chromedp.Sleep(3*time.Second),
		chromedp.OuterHTML("body", &pageHTML, chromedp.ByQuery),
	)
	if err != nil {
		return fmt.Errorf("loading contribution page: %w", err)
	}

	if outputPath == "" {
		outputPath = "/tmp/etsi-contribution-dump.html"
	}
	return os.WriteFile(outputPath, []byte(pageHTML), 0644)
}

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

// contributionIDRe matches viewContribution(339450) in onclick handlers.
var contributionIDRe = regexp.MustCompile(`viewContribution\((\d+)\)`)

// ListTDocs loads the contribution portlet for a meeting and extracts
// the TDoc list from the server-rendered table.
//
// By default, selects "All" items per page (overriding the default 50)
// to get the complete list in a single request.
//
// No authentication required — contributions are publicly visible.
func (s *Scraper) ListTDocs(ctx context.Context, tbid int, meetingID string) ([]ScrapedTDoc, error) {
	url := fmt.Sprintf("%s/ngppapp/ContributionPortlet.aspx?tbid=%d&MeetingID=%s&Alone=1",
		PortalBase, tbid, meetingID)

	var bodyHTML string

	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.WaitReady("body"),
		chromedp.Sleep(2*time.Second),

		// Select "All" in the page-size dropdown to avoid pagination.
		// The dropdown ID is ddlNbItemsPerPage, value "0" = All.
		chromedp.ActionFunc(func(ctx context.Context) error {
			var exists bool
			chromedp.Evaluate(`document.getElementById('ddlNbItemsPerPage') !== null`, &exists).Do(ctx)
			if !exists {
				return nil
			}
			// Set value and fire a real 'change' event to trigger ASP.NET postback.
			return chromedp.Evaluate(`
				(() => {
					const sel = document.getElementById('ddlNbItemsPerPage');
					sel.value = '0';
					sel.dispatchEvent(new Event('change', { bubbles: true }));
				})()
			`, nil).Do(ctx)
		}),

		// Wait for postback to complete and page to re-render.
		chromedp.Sleep(5*time.Second),

		chromedp.OuterHTML("body", &bodyHTML, chromedp.ByQuery),
	)
	if err != nil {
		return nil, fmt.Errorf("loading contribution page: %w", err)
	}

	if bodyHTML == "" {
		return nil, fmt.Errorf("contribution page returned empty content")
	}

	return parseContributionHTML(bodyHTML)
}

// parseContributionHTML extracts TDoc entries from the server-rendered HTML.
// Each data row has class "oddrow" (or "evenrow") with cells tagged by CSS class:
// colUID, colTYPE, colTITLE, colSTATUS, colFOR, colMTG.
// The numeric contribution ID is in the viewContribution(N) onclick handler.
func parseContributionHTML(html string) ([]ScrapedTDoc, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("parsing contribution HTML: %w", err)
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
