package portal

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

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
			info.DownloadURL = fmt.Sprintf("%s/TDocOutput/TDoc.aspx?uid=%s",
				s.client.authURL(""), info.UID)
			docs = append(docs, info)
		}
	})

	return docs, nil
}

// DownloadTDoc downloads a TDoc by UID and returns the raw file content and filename.
func (s *DocumentService) DownloadTDoc(uid string) ([]byte, string, error) {
	url := fmt.Sprintf("%s/TDocOutput/TDoc.aspx?uid=%s",
		s.client.authURL(""), uid)

	req, err := s.client.newGetRequest(url)
	if err != nil {
		return nil, "", fmt.Errorf("creating download request for TDoc %s: %w", uid, err)
	}

	s.client.SetUserAgent(req)
	req.Header.Set("Accept", "application/pdf,application/*,*/*")

	resp, err := s.client.auth.HTTP.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("downloading TDoc %s: %w", uid, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("downloading TDoc %s: HTTP %d", uid, resp.StatusCode)
	}

	filename := extractFilename(resp, uid)
	body, err := readResponse(resp)
	if err != nil {
		return nil, "", fmt.Errorf("reading TDoc %s: %w", uid, err)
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
	ct := resp.Header.Get("Content-Type")
	ext := ".dat"
	switch {
	case strings.Contains(ct, "pdf"):
		ext = ".pdf"
	case strings.Contains(ct, "zip"):
		ext = ".zip"
	case strings.Contains(ct, "xml"):
		ext = ".xml"
	case strings.Contains(ct, "doc"):
		ext = ".doc"
	}
	return fmt.Sprintf("tdoc_%s%s", uid, ext)
}

// DownloadURL returns the download URL for a TDoc by UID.
func DownloadURL(uid string) string {
	return fmt.Sprintf("https://portal.etsi.org/TDocOutput/TDoc.aspx?uid=%s", uid)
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
