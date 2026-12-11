package portal

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
)

// SearchConcurrency bounds how many committee searches run at once. Each
// committee costs up to two requests (the search page plus the "All items"
// postback), so a fan-out over every top-level body must not hit the portal
// as one burst.
const SearchConcurrency = 6

// SearchOptions scopes DocumentService.SearchTDocs.
type SearchOptions struct {
	// Query is the portal's own searchText. An empty string lists every
	// contribution of the selected committees.
	Query string
	// TBIDs are the committees to search. Empty means all top-level
	// committees (KnownCommittees entries with no parent).
	TBIDs []int
	// Committee names each hit's body, e.g. "STQ". Empty disables it.
	Committee func(tbid int) string
}

// SearchTDocs runs the portal's contribution search
// (ContributionPortlet.aspx?tbid=N&searchText=Q) over the given committees and
// returns every hit. Verified live 2026-12-11: the term is matched by the
// portal itself, case-insensitively, against the UID and the title; the page
// serves 50 rows unless the page-size dropdown is posted back as "All", and
// that postback keeps the filter. A committee with no hits contributes no
// error, one that fails to answer is skipped while another answers, and an
// empty result overall is not an error either. No login needed.
func (s *DocumentService) SearchTDocs(opts SearchOptions) ([]ScrapedTDoc, error) {
	tbids := opts.TBIDs
	if len(tbids) == 0 {
		for tbid, c := range KnownCommittees {
			if c.Parent == 0 {
				tbids = append(tbids, tbid)
			}
		}
	}
	if len(tbids) == 0 {
		return nil, fmt.Errorf("no committees to search")
	}
	sort.Ints(tbids)

	results := make([][]ScrapedTDoc, len(tbids))
	errs := make([]error, len(tbids))
	sem := make(chan struct{}, SearchConcurrency)
	var wg sync.WaitGroup
	for i, tbid := range tbids {
		wg.Add(1)
		go func(i, tbid int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i], errs[i] = s.searchCommittee(tbid, opts.Query, opts.Committee)
		}(i, tbid)
	}
	wg.Wait()

	var docs []ScrapedTDoc
	// A committee that could not be searched is dropped, not fatal, as long as
	// at least one committee answered: a partial answer beats none. Only when
	// every committee fails is the search an error (then listing each cause).
	failed := 0
	var failures []string
	for i, tbid := range tbids {
		if errs[i] != nil {
			failed++
			failures = append(failures, fmt.Sprintf("tbid %d: %v", tbid, errs[i]))
			continue
		}
		docs = append(docs, results[i]...)
	}
	if failed == len(tbids) {
		return nil, fmt.Errorf("search failed for all %d committee(s): %s", len(tbids), strings.Join(failures, "; "))
	}
	return docs, nil
}

// searchCommittee searches one committee and expands the result page to all
// rows before parsing.
func (s *DocumentService) searchCommittee(tbid int, query string, name func(int) string) ([]ScrapedTDoc, error) {
	pageURL := fmt.Sprintf("%s/ngppapp/ContributionPortlet.aspx?tbid=%d&searchText=%s",
		s.client.authURL(""), tbid, url.QueryEscape(query))
	html, err := s.fetchPage(pageURL)
	if err != nil {
		return nil, err
	}
	if strings.Contains(string(html), `ddlNbItemsPerPage`) {
		html, err = s.postbackAllFields(pageURL, string(html))
		if err != nil {
			return nil, err
		}
	}
	docs, err := parsePortletRows(string(html))
	if err != nil {
		return nil, err
	}
	code := ""
	if name != nil {
		code = name(tbid)
	}
	for i := range docs {
		docs[i].TBID = tbid
		docs[i].Committee = code
	}
	return docs, nil
}

// postbackAllFields asks the portlet for every row: an ASP.NET postback with
// ddlNbItemsPerPage=0. The portlet validates the WHOLE form - posting only the
// three standard hidden fields answers HTTP 400 (verified live 2026-12-11),
// unlike ContributionSearchForm - so every hidden and text input of the page
// is echoed back with its current value.
func (s *DocumentService) postbackAllFields(pageURL, pageHTML string) ([]byte, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(pageHTML))
	if err != nil {
		return nil, fmt.Errorf("parsing HTML: %w", err)
	}
	form := url.Values{}
	doc.Find("input[type=hidden], input[type=text]").Each(func(_ int, inp *goquery.Selection) {
		name, _ := inp.Attr("name")
		if name == "" {
			return
		}
		value, _ := inp.Attr("value")
		form.Set(name, value)
	})
	for _, must := range []string{"__VIEWSTATE", "__EVENTVALIDATION"} {
		if form.Get(must) == "" {
			return nil, fmt.Errorf("page has no %s field: not an ASP.NET form", must)
		}
	}
	form.Set("__EVENTTARGET", "ddlNbItemsPerPage")
	form.Set("__EVENTARGUMENT", "")
	form.Set("ddlNbItemsPerPage", "0") // 0 = All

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

// parsePortletRows extracts every result row of a contribution-portlet page,
// in page order. Unlike parsePortletResults it applies no UID filter.
func parsePortletRows(html string) ([]ScrapedTDoc, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("parsing HTML: %w", err)
	}
	var docs []ScrapedTDoc
	doc.Find("tr.oddrow, tr.evenrow").Each(func(_ int, row *goquery.Selection) {
		td := ScrapedTDoc{}
		row.Find("td.colUID").Each(func(_ int, s *goquery.Selection) { td.UID = strings.TrimSpace(s.Text()) })
		if td.UID == "" {
			return
		}
		row.Find("img, a, span").Each(func(_ int, s *goquery.Selection) {
			if td.NumericID != "" {
				return
			}
			onclick, _ := s.Attr("onclick")
			if m := contributionIDRe.FindStringSubmatch(onclick); len(m) > 1 {
				td.NumericID = m[1]
			}
		})
		row.Find("td.colTYPE").Each(func(_ int, s *goquery.Selection) { td.Type = strings.TrimSpace(s.Text()) })
		row.Find("td.colTITLE").Each(func(_ int, s *goquery.Selection) { td.Title = cleanTitle(s.Text()) })
		row.Find("td.colSTATUS").Each(func(_ int, s *goquery.Selection) { td.Status = strings.TrimSpace(s.Text()) })
		row.Find("td.colFOR").Each(func(_ int, s *goquery.Selection) { td.For = strings.TrimSpace(s.Text()) })
		row.Find("td.colMTG").Each(func(_ int, s *goquery.Selection) { td.Meeting = strings.TrimSpace(s.Text()) })
		docs = append(docs, td)
	})
	return docs, nil
}
