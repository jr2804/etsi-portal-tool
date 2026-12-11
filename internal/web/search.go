package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/jr2804/etsi-portal-tool/internal/portal"
)

// SearchFunc is the portal contribution search as the web handlers consume it.
// Server.SetSearchFunc overrides it (tests inject a stub); by default it is
// portal.DocumentService.SearchTDocs on the server's client.
type SearchFunc func(portal.SearchOptions) ([]portal.ScrapedTDoc, error)

// SetSearchFunc replaces the contribution search. Optional: without it the
// portal client that Server was built with is used.
func (s *Server) SetSearchFunc(fn SearchFunc) { s.searchFn = fn }

// searchOptionsFor reads the /search query parameters: q, one tb (a committee
// code, or empty for every top-level committee) and limit.
func searchOptionsFor(r *http.Request) (portal.SearchOptions, string, int, error) {
	q := r.URL.Query()
	query := strings.TrimSpace(q.Get("q"))
	tc := strings.TrimSpace(q.Get("tc"))
	limit := defaultSearchLimit
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return portal.SearchOptions{}, tc, limit, errBadLimit
		}
		limit = n
	}
	opts := portal.SearchOptions{Query: query, Committee: portal.CommitteeName}
	if tc != "" {
		tbid := portal.LookupCommitteeByName(tc)
		if tbid == 0 {
			return opts, tc, limit, errUnknownCommittee
		}
		opts.TBIDs = []int{tbid}
	}
	return opts, tc, limit, nil
}

type errString string

func (e errString) Error() string { return string(e) }

const (
	errBadLimit         = errString("limit must be a non-negative number")
	errUnknownCommittee = errString("unknown committee")
	defaultSearchLimit  = 50
	searchAllLabel      = "all committees"
)

// limitChoice is one entry of the "Show" selector: a row cap and its label
// ("All" for 0).
type limitChoice struct {
	N     int
	Label string
}

var searchLimitChoices = []limitChoice{{25, "25"}, {50, "50"}, {100, "100"}, {0, "All"}}

// searchViewData is what the page and the HTMX partial share.
type searchViewData struct {
	Query         string
	TCName        string
	Limit         int
	Scope         string
	Committees    []portal.Committee
	LimitChoices  []limitChoice
	Results       []portal.ScrapedTDoc
	Truncated     bool
	Searched      bool
	SearchFailure string
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	opts, tc, limit, perr := searchOptionsFor(r)
	data := searchViewData{
		Query:        opts.Query,
		TCName:       tc,
		Limit:        limit,
		Committees:   portal.AllCommittees(),
		LimitChoices: searchLimitChoices,
	}
	if perr != nil {
		s.renderError(w, r, http.StatusBadRequest, "Invalid search", perr)
		return
	}
	if opts.Query != "" {
		s.runSearch(&data, opts, limit)
	}
	page := struct {
		baseData
		searchViewData
	}{baseData: s.base(r, "Search documents", "search"), searchViewData: data}
	s.render(w, "search", page)
}

// handleSearchPartial returns only the result block for HTMX.
func (s *Server) handleSearchPartial(w http.ResponseWriter, r *http.Request) {
	opts, tc, limit, perr := searchOptionsFor(r)
	if perr != nil {
		http.Error(w, perr.Error(), http.StatusBadRequest)
		return
	}
	data := searchViewData{Query: opts.Query, TCName: tc, Limit: limit}
	if opts.Query == "" {
		http.Error(w, "enter a search term", http.StatusBadRequest)
		return
	}
	s.runSearch(&data, opts, limit)
	if err := s.templates.renderPartial(w, "search", data); err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "Render error", err)
	}
}

// runSearch fills Results from the portal search, or SearchFailure when the
// portal could not be searched. The limit is applied here so the view only
// ever carries rows it may show.
func (s *Server) runSearch(data *searchViewData, opts portal.SearchOptions, limit int) {
	data.Searched = true
	data.Scope = searchAllLabel
	if len(opts.TBIDs) == 1 {
		data.Scope = opts.Committee(opts.TBIDs[0])
	}
	search := s.searchFn
	if search == nil {
		search = s.portal.Documents().SearchTDocs
	}
	docs, err := search(opts)
	if err != nil {
		data.SearchFailure = err.Error()
		return
	}
	if limit >= 0 && len(docs) > limit {
		docs = docs[:limit]
		data.Truncated = true
	}
	data.Results = docs
}
