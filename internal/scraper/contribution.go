package scraper

import (
	"context"
	"fmt"
	"os"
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
	UID       string `json:"uid"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	For       string `json:"for,omitempty"`
	Meeting   string `json:"meeting,omitempty"`
	Source    string `json:"source,omitempty"`
}

// ListTDocs loads the contribution portlet for a meeting and extracts
// the TDoc list from the server-rendered Telerik RadGrid.
//
// The contribution page at /ngppapp/ContributionPortlet.aspx renders
// an HTML table with columns: UID, Type, Title, Status, For, MTG.
// No authentication required — contributions are publicly visible.
func (s *Scraper) ListTDocs(ctx context.Context, tbid int, meetingID string) ([]ScrapedTDoc, error) {
	url := fmt.Sprintf("%s/ngppapp/ContributionPortlet.aspx?tbid=%d&MeetingID=%s&Alone=1",
		PortalBase, tbid, meetingID)

	var bodyHTML string

	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.WaitReady("body"),
		chromedp.Sleep(3*time.Second),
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
// Each data row has class "oddrow" with cells tagged by CSS class:
// colUID, colTYPE, colTITLE, colSTATUS, colFOR, colMTG.
func parseContributionHTML(html string) ([]ScrapedTDoc, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("parsing contribution HTML: %w", err)
	}

	var docs []ScrapedTDoc

	// Data rows have class "oddrow" (and possibly "evenrow").
	doc.Find("tr.oddrow, tr.evenrow").Each(func(_ int, row *goquery.Selection) {
		td := ScrapedTDoc{}

		// UID from the colUID cell.
		row.Find("td.colUID").Each(func(_ int, s *goquery.Selection) {
			td.UID = strings.TrimSpace(s.Text())
		})
		if td.UID == "" {
			return
		}

		// Type, Title, Status, For, Meeting — by CSS class.
		row.Find("td.colTYPE").Each(func(_ int, s *goquery.Selection) {
			td.Type = strings.TrimSpace(s.Text())
		})
		row.Find("td.colTITLE").Each(func(_ int, s *goquery.Selection) {
			td.Title = cleanTitle(s.Text())
		})
		row.Find("td.colSTATUS").Each(func(_ int, s *goquery.Selection) {
			td.Status = strings.TrimSpace(s.Text())
		})
		row.Find("td.colFOR").Each(func(_ int, s *goquery.Selection) {
			td.For = strings.TrimSpace(s.Text())
		})
		row.Find("td.colMTG").Each(func(_ int, s *goquery.Selection) {
			td.Meeting = strings.TrimSpace(s.Text())
		})

		docs = append(docs, td)
	})

	return docs, nil
}

// isTDocUID checks if a string looks like an ETSI TDoc UID.
// UIDs follow patterns like: STQ(26)082029, 3GPP-SA4(25)S4-123456.
func isTDocUID(s string) bool {
	if len(s) < 5 {
		return false
	}
	// Must contain a parenthesised year-like segment and a trailing number.
	return strings.Contains(s, "(") && strings.Contains(s, ")")
}

// cleanTitle removes HTML artifacts and collapses whitespace.
func cleanTitle(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Join(strings.Fields(s), " ")
	return s
}

// extractSourceFromTitle tries to extract a source reference from a title.
// ETSI titles often contain source info in quotes or parentheses.
func extractSourceFromTitle(title string) string {
	// Look for "Draft - DTS/STQ-332" type patterns
	// or "LS from ITU-T SG12" type patterns
	if strings.HasPrefix(title, "LS from ") {
		return strings.TrimSpace(title[8:])
	}
	return ""
}
