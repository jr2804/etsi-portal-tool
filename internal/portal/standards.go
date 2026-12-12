package portal

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Standards site endpoints. The public search page https://www.etsi.org/standards
// is a WordPress page whose script fetches its rows from this JSON endpoint
// (verified live 2026-12-12); no login is needed.
const (
	StandardsDataURL     = "https://www.etsi.org/custom/standardssearch/data.php"
	StandardsFiltersURL  = "https://www.etsi.org/custom/standardssearch/standardssearch.php"
	StandardsPageURL     = "https://www.etsi.org/standards/"
	StandardsDeliverBase = "https://www.etsi.org/deliver/"
	standardsPageSize    = 50
)

// Spec is one published or draft ETSI deliverable as the standards search
// lists it. The server delivers every field as a string (or null).
type Spec struct {
	WKIID       string `json:"wki_id"`
	Deliverable string `json:"deliverable"`
	Title       string `json:"title"`
	Reference   string `json:"reference,omitempty"`
	Body        string `json:"body,omitempty"`
	Type        string `json:"type,omitempty"`
	StatusCode  string `json:"status_code,omitempty"`
	Status      string `json:"status"`
	Current     bool   `json:"current"`
	Superseded  bool   `json:"superseded"`
	NewVersions string `json:"new_versions,omitempty"`
	Keywords    string `json:"keywords,omitempty"`
	PDFURL      string `json:"pdf_url,omitempty"`
	ArchiveURL  string `json:"archive_url,omitempty"`
	// WordURL is the member-only editable source behind the portal login
	// (LogonRedirection.asp?wki_id=N); see WorkItemService.DownloadWordSource.
	WordURL string `json:"word_url,omitempty"`
}

// SpecPage is one page of a standards search.
type SpecPage struct {
	Specs       []Spec `json:"specs"`
	Total       int    `json:"total"`
	Page        int    `json:"page"`
	Pages       int    `json:"pages"`
	NextPageURL string `json:"next_page_url,omitempty"`
}

// SpecOptions scopes SpecService.Search. The empty value searches everything.
type SpecOptions struct {
	// Query is matched by the server against the title and the ETSI number.
	Query string
	// TBID restricts to one technical body (its numeric id; names are not
	// accepted by the endpoint — resolve them with Bodies).
	TBID int
	// Type is a deliverable type code such as TS, EN, EG, ES, TR, GS, SR, OET.
	Type string
	// Keyword is one of the controlled vocabulary terms (see Filters).
	Keyword string
	// Statuses keeps only these statuses: "published", "on-approval",
	// "withdrawn", "historical". Empty keeps all four.
	Statuses []string
	// CurrentOnly keeps only the current version of each deliverable.
	CurrentOnly bool
	// Page is 1-based.
	Page int
}

var specStatusFlags = map[string]string{
	"published":   "published",
	"on-approval": "onApproval",
	"onapproval":  "onApproval",
	"withdrawn":   "withdrawn",
	"historical":  "historical",
}

// SpecService searches published standards and drafts on approval.
type SpecService struct {
	client *Client
}

// Specs returns the SpecService for this client.
func (c *Client) Specs() *SpecService { return &SpecService{client: c} }

// specFilters is the shape of the endpoint's query string, with every flag on.
func (o SpecOptions) specFilters() (url.Values, error) {
	f := url.Values{}
	f.Set("format", "json")
	f.Set("title", "1")
	f.Set("etsiNumber", "1")
	f.Set("content", "0")
	f.Set("superseded", "0")
	f.Set("startDate", "1988-01-15")
	f.Set("endDate", "")
	f.Set("TB", "")
	f.Set("stdType", "")
	f.Set("frequency", "")
	f.Set("mandate", "")
	f.Set("collection", "")
	f.Set("harmonized", "0")
	f.Set("keyword", "")
	f.Set("search", o.Query)
	f.Set("page", strconv.Itoa(max(o.Page, 1)))
	if o.TBID > 0 {
		f.Set("TB", strconv.Itoa(o.TBID))
	}
	if o.Type != "" {
		f.Set("stdType", strings.ToUpper(o.Type))
	}
	f.Set("keyword", o.Keyword)
	for _, s := range []string{"onApproval", "published", "withdrawn", "historical"} {
		f.Set(s, "0")
	}
	if len(o.Statuses) == 0 {
		o.Statuses = []string{"published", "on-approval", "withdrawn", "historical"}
	}
	for _, s := range o.Statuses {
		flag, ok := specStatusFlags[strings.ToLower(strings.TrimSpace(s))]
		if !ok {
			return nil, fmt.Errorf("unknown status %q: want published, on-approval, withdrawn or historical", s)
		}
		f.Set(flag, "1")
	}
	if o.CurrentOnly {
		f.Set("isCurrent", "1")
	} else {
		f.Set("isCurrent", "0")
	}
	return f, nil
}

// SearchSpecs runs the standards search and returns one page. The endpoint
// serves 50 rows per page whatever the caller asks for, so Results does not
// page internally: read Total and Page to fetch more.
func (s *SpecService) SearchSpecs(opts SpecOptions) (*SpecPage, error) {
	f, err := opts.specFilters()
	if err != nil {
		return nil, err
	}
	body, err := s.client.doGet(StandardsDataURL + "?" + f.Encode())
	if err != nil {
		return nil, fmt.Errorf("standards search: %w", err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("standards search: decoding response: %w", err)
	}
	page := max(opts.Page, 1)
	specs := make([]Spec, 0, len(rows))
	total := 0
	for i, r := range rows {
		spec := Spec{
			WKIID:       specString(r["wki_id"]),
			Deliverable: specString(r["ETSI_DELIVERABLE"]),
			Title:       specString(r["TITLE"]),
			Reference:   specString(r["WKI_REFERENCE"]),
			Body:        specString(r["TB"]),
			Type:        specDeliverableType(specString(r["ETSI_DELIVERABLE"])),
			StatusCode:  specString(r["STATUS_CODE"]),
			Status:      specStatus(specString(r["STATUS_CODE"]), specString(r["ACTION_TYPE"])),
			Current:     specString(r["IsCurrent"]) == "1",
			Superseded:  specString(r["superseded"]) == "1",
			NewVersions: specString(r["new_versions"]),
			Keywords:    specString(r["Keywords"]),
		}
		path := specString(r["EDSpathname"])
		if pdf := specString(r["EDSPDFfilename"]); path != "" && pdf != "" {
			spec.PDFURL = StandardsDeliverBase + path + pdf
		}
		if arc := specString(r["EDSARCfilename"]); path != "" && arc != "" {
			spec.ArchiveURL = StandardsDeliverBase + path + arc
		}
		if spec.WKIID != "" {
			spec.WordURL = WorkItemWordURL(spec.WKIID)
		}
		specs = append(specs, spec)
		if i == 0 {
			total, _ = strconv.Atoi(specString(r["total_count"]))
		}
	}
	result := &SpecPage{Specs: specs, Total: total, Page: page}
	if total > 0 {
		result.Pages = (total + standardsPageSize - 1) / standardsPageSize
	}
	if page*standardsPageSize < total {
		next := page + 1
		result.NextPageURL = fmt.Sprintf("%s?%s", StandardsPageURL, specPageLink(opts.Query, next))
	}
	return result, nil
}

// specPageLink builds the public page link for a query (the site keeps its
// filters in the fragment-less query string `search` and `page`).
func specPageLink(query string, page int) string {
	return url.Values{"search": {query}, "page": {strconv.Itoa(page)}}.Encode()
}

func specString(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case nil:
		return ""
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

// specDeliverableType reads the type out of "ETSI TS 103 683 V2.1.1 (2023-02)".
func specDeliverableType(deliverable string) string {
	fields := strings.Fields(deliverable)
	if len(fields) > 1 && strings.EqualFold(fields[0], "ETSI") {
		return fields[1]
	}
	if len(fields) > 0 {
		return fields[0]
	}
	return ""
}

// specStatus mirrors the site's own rendering: withdrawn by ACTION_TYPE,
// on approval for a status code below 12, historical for 13, else published.
func specStatus(code, action string) string {
	if action == "WD" {
		return "Withdrawn"
	}
	n, err := strconv.Atoi(code)
	switch {
	case err != nil:
		return "Unknown"
	case n < 12:
		return "On Approval"
	case n == 13:
		return "Historical"
	default:
		return "Published"
	}
}

// ErrBodyAmbiguous reports that a body term matched more than one body.
type ErrBodyAmbiguous struct {
	Term    string
	Matches []SpecBody
}

func (e ErrBodyAmbiguous) Error() string {
	list := make([]string, 0, min(len(e.Matches), 8))
	for _, b := range e.Matches[:min(len(e.Matches), 8)] {
		list = append(list, fmt.Sprintf("%d %s", b.ID, b.Name))
	}
	return fmt.Sprintf("%q matches %d bodies, name one by id: %s", e.Term, len(e.Matches), strings.Join(list, "; "))
}

// ResolveBody turns --tc style input into one technical body: a number as is,
// otherwise a case-insensitive match on the body name. The vocabulary names
// bodies "CODE - long name", so the whole name is tried first, then the code,
// then any substring; the first level that matches exactly one body wins. A
// term that matches nothing or several bodies is an error.
func (s *SpecService) ResolveBody(term string) (SpecBody, error) {
	term = strings.TrimSpace(term)
	if n, err := strconv.Atoi(term); err == nil && n > 0 {
		return SpecBody{ID: n}, nil
	}
	if term == "" {
		return SpecBody{}, fmt.Errorf("technical body must not be empty")
	}
	filters, err := s.Filters()
	if err != nil {
		return SpecBody{}, err
	}
	for _, level := range []func(name, term string) bool{
		strings.EqualFold,
		func(name, term string) bool {
			code, _, _ := strings.Cut(name, " - ")
			return strings.EqualFold(strings.TrimSpace(code), term)
		},
		func(name, term string) bool { return strings.Contains(strings.ToLower(name), strings.ToLower(term)) },
	} {
		var hits []SpecBody
		for _, b := range filters.Bodies {
			if level(b.Name, term) {
				hits = append(hits, b)
			}
		}
		if len(hits) == 1 {
			return hits[0], nil
		}
		if len(hits) > 1 {
			return SpecBody{}, ErrBodyAmbiguous{Term: term, Matches: hits}
		}
	}
	return SpecBody{}, fmt.Errorf("no technical body matches %q", term)
}

// SpecBody is a technical body of the standards search's filter vocabulary.
type SpecBody struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// SpecType is a deliverable type of the standards search's filter vocabulary.
type SpecType struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// SpecFilters is the controlled vocabulary of the standards search filters.
type SpecFilters struct {
	Bodies   []SpecBody `json:"bodies"`
	Types    []SpecType `json:"types"`
	Keywords []string   `json:"keywords"`
}

// Filters fetches the filter vocabularies (bodies, types, keywords).
func (s *SpecService) Filters() (*SpecFilters, error) {
	body, err := s.client.doGet(StandardsFiltersURL)
	if err != nil {
		return nil, fmt.Errorf("standards filters: %w", err)
	}
	var raw struct {
		Keywords []struct {
			Code string `json:"KEYWORD_CODE"`
		} `json:"keywords"`
		Types []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"stdTypes"`
		Bodies []struct {
			Title string `json:"tb_title"`
			ID    string `json:"tb_id"`
		} `json:"tbs"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("standards filters: decoding response: %w", err)
	}
	f := &SpecFilters{}
	for _, b := range raw.Bodies {
		id, _ := strconv.Atoi(strings.TrimSpace(b.ID))
		f.Bodies = append(f.Bodies, SpecBody{ID: id, Name: strings.TrimSpace(b.Title)})
	}
	for _, t := range raw.Types {
		f.Types = append(f.Types, SpecType{Code: strings.TrimSpace(t.Type), Name: strings.TrimSpace(t.Name)})
	}
	for _, k := range raw.Keywords {
		f.Keywords = append(f.Keywords, strings.TrimSpace(k.Code))
	}
	return f, nil
}
