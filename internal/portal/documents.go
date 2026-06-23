package portal

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/auth"
)

// ResolveUID resolves a display UID (e.g. "STQ(26)082029") to a ScrapedTDoc
// by searching the contribution portlet. No --meeting-id or --tc flags needed.
//
// It searches each top-level committee's contribution portlet with the UID
// as search text. The portlet returns results in a single HTTP request per
// committee (not per meeting), so this is fast even for old documents.
//
// This is a pure string search — it does NOT parse or interpret the UID format
// in any way. Different committees and sub-committees have their own numbering
// conventions, so the UID is treated as an opaque string throughout.
func (s *DocumentService) ResolveUID(uid string) (*ScrapedTDoc, error) {
	// Search all top-level committees via the contribution portlet search.
	for tbid, c := range KnownCommittees {
		if c.Parent > 0 {
			continue
		}

		doc, err := s.searchPortletByUID(tbid, uid)
		if err != nil {
			continue
		}
		if doc != nil {
			return doc, nil
		}
	}

	return nil, fmt.Errorf("UID %q not found in any committee (searched all)", uid)
}

// searchPortletByUID searches a single committee's contribution portlet for a UID.
// Returns the document if found, nil if not found, error if the request failed.
func (s *DocumentService) searchPortletByUID(tbid int, uid string) (*ScrapedTDoc, error) {
	baseURL := s.client.authURL("")
	searchURL := fmt.Sprintf("%s/ngppapp/ContributionPortlet.aspx?tbid=%d&searchText=%s",
		baseURL, tbid, url.QueryEscape(uid))

	html, err := s.fetchPage(searchURL)
	if err != nil {
		return nil, err
	}

	// Parse the HTML to find the document row.
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(html)))
	if err != nil {
		return nil, fmt.Errorf("parsing HTML: %w", err)
	}

	var result *ScrapedTDoc
	doc.Find("tr.oddrow, tr.evenrow").Each(func(_ int, row *goquery.Selection) {
		if result != nil {
			return
		}
		td := ScrapedTDoc{}

		// UID from the colUID cell.
		row.Find("td.colUID").Each(func(_ int, s *goquery.Selection) {
			td.UID = strings.TrimSpace(s.Text())
		})
		if td.UID == "" || !strings.EqualFold(td.UID, uid) {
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

		result = &td
	})

	return result, nil
}

// DocumentService provides access to ETSI meeting documents via HTML scraping.
type DocumentService struct {
	client *Client
}

// TDocInfo represents a technical document entry from a meeting page.
type TDocInfo struct {
	UID         string `json:"uid"`
	Title       string `json:"title"`
	Source      string `json:"source"`
	AgendaItem  string `json:"agenda_item"`
	Date        string `json:"date"`
	DownloadURL string `json:"download_url"`
}

// ListTDocs scrapes the TDoc list for a given meeting from the portal.
// The URL pattern is: /tb.aspx?tbid=275&SubTB=275,634&View=TDoc&MeetingID=<meetingID>
func (s *DocumentService) ListTDocs(tbid, subTB, meetingID int) ([]TDocInfo, error) {
	url := fmt.Sprintf("%s/tb.aspx?tbid=%d&SubTB=%d,%d&View=TDoc&MeetingID=%d",
		s.client.authURL(""), tbid, tbid, subTB, meetingID)

	html, err := s.client.doGetHTML(url)
	if err != nil {
		return nil, fmt.Errorf("fetching TDoc list for meeting %d: %w", meetingID, err)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(html)))
	if err != nil {
		return nil, fmt.Errorf("parsing TDoc HTML: %w", err)
	}

	var docs []TDocInfo
	uidRe := regexp.MustCompile(`^TDoc\((\d+)\)`)

	doc.Find("table.tdoc-list tr, table[id*=TDoc] tr, .tdoc-item").Each(func(i int, sel *goquery.Selection) {
		cells := sel.Find("td")
		if cells.Length() < 3 {
			return
		}

		var info TDocInfo

		// UID — often in the first cell, as a link with onclick TDoc(uid).
		uidLink := cells.First().Find("a")
		if uidLink.Length() > 0 {
			onclick, _ := uidLink.Attr("onclick")
			if matches := uidRe.FindStringSubmatch(onclick); len(matches) > 1 {
				info.UID = matches[1]
			}
			info.Title = strings.TrimSpace(uidLink.Text())
		}

		// Source / contributor.
		if cells.Length() > 1 {
			info.Source = strings.TrimSpace(cells.Eq(1).Text())
		}
		// Agenda item.
		if cells.Length() > 2 {
			info.AgendaItem = strings.TrimSpace(cells.Eq(2).Text())
		}
		// Date.
		if cells.Length() > 3 {
			info.Date = strings.TrimSpace(cells.Eq(3).Text())
		}

		if info.UID != "" {
			info.DownloadURL = ContributionViewerURL(info.UID)
			docs = append(docs, info)
		}
	})

	return docs, nil
}

// ContributionViewerURL returns the portal page URL for viewing a contribution.
// This is an authenticated page that shows metadata and the actual docbox download link.
func ContributionViewerURL(numericID string) string {
	return fmt.Sprintf("https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=%s", numericID)
}

// ResolveDocboxURL loads the contribution viewer page and extracts the
// actual document file URL on docbox.etsi.org.
// Requires an authenticated session (the page redirects to login otherwise).
func (s *DocumentService) ResolveDocboxURL(numericID string) (string, error) {
	pageURL := ContributionViewerURL(numericID)
	html, err := s.fetchPage(pageURL)
	if err != nil {
		return "", fmt.Errorf("loading contribution page for TDoc %s: %w", numericID, err)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(html)))
	if err != nil {
		return "", fmt.Errorf("parsing contribution page HTML: %w", err)
	}

	href, exists := doc.Find("#Tabs_TabGeneral_hlinkFile").Attr("href")
	if !exists || href == "" {
		return "", fmt.Errorf("no download link found on contribution page for TDoc %s", numericID)
	}

	return href, nil
}

// DownloadTDoc resolves the docbox URL from the contribution page and
// downloads the actual document file. Portal session cookies are forwarded
// to docbox.etsi.org so the request is authenticated.
func (s *DocumentService) DownloadTDoc(uid string) ([]byte, string, error) {
	// Step 1: resolve the docbox URL from the contribution viewer page.
	docboxURL, err := s.ResolveDocboxURL(uid)
	if err != nil {
		return nil, "", err
	}

	// Step 2: download the file from docbox.etsi.org.
	req, err := http.NewRequest(http.MethodGet, docboxURL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("creating download request for %s: %w", uid, err)
	}

	s.client.SetUserAgent(req)
	req.Header.Set("Accept", "application/pdf,application/*,*/*")
	req.Header.Set("Referer", ContributionViewerURL(uid))

	// Forward portal session cookies to docbox.etsi.org.
	// Go's cookie jar only serves cookies matching the request domain, so we
	// manually inject the portal cookies so docbox receives the auth tokens.
	portalU, _ := url.Parse(auth.PortalBase)
	for _, c := range s.client.auth.HTTP.Jar.Cookies(portalU) {
		req.AddCookie(c)
	}

	resp, err := s.client.auth.HTTP.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("downloading TDoc %s from docbox: %w", uid, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("downloading TDoc %s from docbox: HTTP %d", uid, resp.StatusCode)
	}

	filename := extractFilename(resp, uid)
	body, err := readResponse(resp)
	if err != nil {
		return nil, "", fmt.Errorf("reading TDoc %s response: %w", uid, err)
	}

	return body, filename, nil
}

// extractFilename tries to get the filename from Content-Disposition or falls back.
func extractFilename(resp *http.Response, uid string) string {
	// Try Content-Disposition header.
	cd := resp.Header.Get("Content-Disposition")
	if cd != "" {
		if _, after, ok := strings.Cut(cd, "filename="); ok {
			return strings.Trim(after, `" ;`)
		}
	}
	// Try Content-Type header for extension hint.
	// Order matters: check "doc" before "xml" because
	// application/vnd.openxmlformats-officedocument.wordprocessingml.document
	// contains "xml" (openxmlformats) before "doc" (document).
	ct := resp.Header.Get("Content-Type")
	ext := ".dat"
	switch {
	case strings.Contains(ct, "pdf"):
		ext = ".pdf"
	case strings.Contains(ct, "zip"):
		ext = ".zip"
	case strings.Contains(ct, "doc"):
		ext = ".doc"
	case strings.Contains(ct, "xml"):
		ext = ".xml"
	}
	return fmt.Sprintf("tdoc_%s%s", uid, ext)
}

// DownloadURL returns the contribution viewer page URL for a TDoc.
// This is the authenticated portal page where the actual docbox download link
// is shown. Use DownloadTDoc to fetch the file programmatically.
// Deprecated: use ContributionViewerURL instead.
func DownloadURL(uid string) string {
	return ContributionViewerURL(uid)
}

// DumpContributionHTML fetches the raw HTML of the contribution portlet
// for debugging purposes. Uses plain HTTP (no browser needed).
func (s *DocumentService) DumpContributionHTML(tbid int, meetingID string) (string, error) {
	baseURL := s.client.authURL("")
	pageURL := fmt.Sprintf("%s/ngppapp/ContributionPortlet.aspx?tbid=%d&MeetingID=%s&Alone=1",
		baseURL, tbid, meetingID)

	html, err := s.fetchPage(pageURL)
	if err != nil {
		return "", fmt.Errorf("fetching contribution page: %w", err)
	}

	// If there's a page-size dropdown, postback to "All" for complete data.
	if strings.Contains(string(html), `ddlNbItemsPerPage`) {
		html, err = s.postbackAll(pageURL, string(html))
		if err != nil {
			return "", fmt.Errorf("postback to select all items: %w", err)
		}
	}

	return string(html), nil
}
