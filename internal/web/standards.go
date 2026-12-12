package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/jr2804/etsi-portal-tool/internal/portal"
	"github.com/jr2804/etsi-portal-tool/internal/tlsclient"
)

// SpecSearchFunc is the standards search as the web handlers consume it.
// Server.SetSpecSearchFunc overrides it (tests inject a stub); by default it is
// portal.SpecService.SearchSpecs on the server's client.
type SpecSearchFunc func(portal.SpecOptions) (*portal.SpecPage, error)

// SetSpecSearchFunc replaces the standards search. Optional: without it the
// portal client that Server was built with is used.
func (s *Server) SetSpecSearchFunc(fn SpecSearchFunc) { s.specFn = fn }

// SpecFiltersFunc returns the standards search's filter vocabulary (the
// bodies and deliverable types the form offers). Server.SetSpecFiltersFunc
// overrides it (tests inject a stub, since the test server has no portal
// client); by default it is portal.SpecService.Filters.
type SpecFiltersFunc func() (*portal.SpecFilters, error)

// SetSpecFiltersFunc replaces the vocabulary lookup. Optional.
func (s *Server) SetSpecFiltersFunc(fn SpecFiltersFunc) { s.specFiltersFn = fn }

// specFilters returns the vocabulary, or nil when it cannot be loaded.
func (s *Server) specFilters() *portal.SpecFilters {
	fn := s.specFiltersFn
	if fn == nil {
		fn = s.portal.Specs().Filters
	}
	filters, err := fn()
	if err != nil {
		s.log.Warn("standards filter vocabulary unavailable", "err", err)
		return nil
	}
	return filters
}

// specOptionsFor reads the /standards query parameters: q, one tb (a body id
// or name, or empty for every body), the deliverable type, one status and the
// page. A body name is resolved through the search's own vocabulary, so a
// mistyped name is an error rather than a silently unfiltered search. An
// unknown status is rejected by the portal layer and surfaces as its error.
func (s *Server) specOptionsFor(r *http.Request) (portal.SpecOptions, string, string, string, error) {
	q := r.URL.Query()
	opts := portal.SpecOptions{
		Query:       strings.TrimSpace(q.Get("q")),
		Type:        strings.ToUpper(strings.TrimSpace(q.Get("type"))),
		Page:        1,
		CurrentOnly: strings.TrimSpace(q.Get("current")) == "1",
	}
	tb, status := strings.TrimSpace(q.Get("tb")), strings.TrimSpace(q.Get("status"))
	if status != "" {
		opts.Statuses = []string{status}
	}
	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return opts, tb, status, "", errBadPage
		}
		opts.Page = n
	}
	if tb != "" {
		body, err := s.portal.Specs().ResolveBody(tb)
		if err != nil {
			return opts, tb, status, "", err
		}
		opts.TBID, tb = body.ID, body.Name
	}
	return opts, tb, status, strconv.Itoa(opts.Page), nil
}

const errBadPage = errString("page must be 1 or greater")

// specStatuses lists the statuses the form offers, in the site's order.
var specStatusChoices = []struct{ Value, Label string }{
	{"", "All statuses"},
	{"published", "Published"},
	{"on-approval", "On approval"},
	{"withdrawn", "Withdrawn"},
	{"historical", "Historical"},
}

// specViewData is what the page and the HTMX partial share.
type specViewData struct {
	Query         string
	TB            string
	Type          string
	Status        string
	Page          string
	Bodies        []portal.SpecBody
	StatusChoices []struct{ Value, Label string }
	Types         []portal.SpecType
	Result        *portal.SpecPage
	Searched      bool
	SearchFailure string
}

func (s *Server) specViewData(r *http.Request, full bool) (specViewData, portal.SpecOptions, error) {
	opts, tb, status, page, err := s.specOptionsFor(r)
	data := specViewData{Query: opts.Query, TB: tb, Type: opts.Type, Status: status, Page: page, StatusChoices: specStatusChoices}
	if err != nil || !full {
		return data, opts, err
	}
	// The form's selectors are vocabulary only: a failure to load them must
	// not take the page down, it just leaves the selectors short.
	if filters := s.specFilters(); filters != nil {
		data.Bodies, data.Types = filters.Bodies, filters.Types
	}
	return data, opts, nil
}

func (s *Server) handleStandards(w http.ResponseWriter, r *http.Request) {
	data, opts, err := s.specViewData(r, true)
	if err != nil {
		s.renderError(w, r, http.StatusBadRequest, "Invalid search", err)
		return
	}
	if opts.Query != "" {
		s.runSpecSearch(&data, opts)
	}
	page := struct {
		baseData
		specViewData
	}{baseData: s.base(r, "Search standards", "standards"), specViewData: data}
	s.render(w, "standards", page)
}

// handleStandardsPartial returns only the result block for HTMX.
func (s *Server) handleStandardsPartial(w http.ResponseWriter, r *http.Request) {
	data, opts, err := s.specViewData(r, false)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if opts.Query == "" {
		http.Error(w, "enter a search term", http.StatusBadRequest)
		return
	}
	s.runSpecSearch(&data, opts)
	if err := s.templates.renderPartial(w, "standards", data); err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "Render error", err)
	}
}

func (s *Server) runSpecSearch(data *specViewData, opts portal.SpecOptions) {
	data.Searched = true
	search := s.specFn
	if search == nil {
		search = s.portal.Specs().SearchSpecs
	}
	result, err := search(opts)
	if err != nil {
		data.SearchFailure = err.Error()
		return
	}
	data.Result = result
}

// DraftFunc fetches the Word source of a work item. Server.SetDraftFunc
// overrides it (tests inject a stub); by default it is
// portal.WorkItemService.DownloadWordSource.
type DraftFunc func(wkiID string) ([]byte, string, error)

// SetDraftFunc replaces the draft download. Optional.
func (s *Server) SetDraftFunc(fn DraftFunc) { s.draftFn = fn }

// handleWorkItemDraft streams the member-only Word source of a work item to
// the browser, like /download/{uid} does for a TDoc.
func (s *Server) handleWorkItemDraft(w http.ResponseWriter, r *http.Request) {
	wkiID := strings.TrimSpace(chi.URLParam(r, "wki"))
	fetch := s.draftFn
	if fetch == nil {
		fetch = s.portal.WorkItems().DownloadWordSource
	}
	body, name, err := fetch(wkiID)
	if err != nil {
		code, title := http.StatusBadGateway, "Download failed"
		switch {
		case errors.Is(err, portal.ErrNoWordSource):
			code, title = http.StatusNotFound, "No Word source"
		case errors.Is(err, tlsclient.ErrLoginRedirect):
			code, title = http.StatusUnauthorized, "Members only"
		}
		s.renderError(w, r, code, title, err)
		return
	}
	if name == "" {
		name = "wki-" + wkiID + ".docx"
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+sanitizeFilename(name)+`"`)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}
