package web

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/jr2804/etsi-portal-tool/internal/portal"
	"github.com/jr2804/etsi-portal-tool/internal/tlsclient"
)

func TestStandardsSearchPageAndPartial(t *testing.T) {
	s := testServer(t)
	s.log = slog.New(slog.NewTextHandler(io.Discard, nil))
	s.SetPreAuthenticated("admin")
	var got portal.SpecOptions
	s.SetSpecFiltersFunc(func() (*portal.SpecFilters, error) {
		return &portal.SpecFilters{Bodies: []portal.SpecBody{{ID: 520, Name: "MSG"}}, Types: []portal.SpecType{{Code: "TS", Name: "Technical Specification"}}}, nil
	})
	s.SetSpecSearchFunc(func(o portal.SpecOptions) (*portal.SpecPage, error) {
		got = o
		if o.Query == "zzz" {
			return &portal.SpecPage{}, nil
		}
		return &portal.SpecPage{Total: 102, Page: 2, Pages: 3, Specs: []portal.Spec{{
			WKIID: "63498", Deliverable: "ETSI TS 103 683 V2.1.1 (2023-02)", Title: "Next Generation <eCall>",
			Status: "Published", Body: "Mobile Standards Group", Reference: "RTS/MSG-001132",
			PDFURL: "https://www.etsi.org/deliver/x/ts.pdf", WordURL: portal.WorkItemWordURL("63498"),
		}}}, nil
	})
	get := authedClient(t, s)

	status, body := get("/standards?q=eCall&type=ts&status=published&page=2")
	if status != http.StatusOK {
		t.Fatalf("status = %d\n%s", status, body)
	}
	if got.Query != "eCall" || got.Type != "TS" || got.Page != 2 || len(got.Statuses) != 1 || got.Statuses[0] != "published" {
		t.Fatalf("options = %+v", got)
	}
	for _, want := range []string{
		`id="standards-results"`, `</strong> matches for`, `page 2 of 3`, `Next Generation &lt;eCall&gt;`,
		`href="https://www.etsi.org/deliver/x/ts.pdf"`, `href="/standards/draft/63498"`,
		`value="published" selected`, `value="TS" selected`, `aria-current="page"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}

	status, body = get("/standards/partials/results?q=zzz")
	if status != http.StatusOK || !strings.HasPrefix(strings.TrimSpace(body), `<div id="standards-results">`) {
		t.Fatalf("partial status = %d\n%s", status, body)
	}
	if !strings.Contains(body, "No standards match") {
		t.Errorf("empty result = %s", body)
	}

	for path, want := range map[string]int{
		"/standards/partials/results?q=a&page=0": http.StatusBadRequest,
		"/standards/partials/results":            http.StatusBadRequest,
		"/standards?q=a&page=-1":                 http.StatusBadRequest,
	} {
		if status, _ := get(path); status != want {
			t.Errorf("GET %s = %d, want %d", path, status, want)
		}
	}

	s.SetSpecSearchFunc(func(portal.SpecOptions) (*portal.SpecPage, error) {
		return nil, errors.New("boom 503")
	})
	_, body = get("/standards/partials/results?q=a")
	if !strings.Contains(body, "boom 503") || !strings.Contains(body, "search failed") {
		t.Errorf("failure must be reported in the partial:\n%s", body)
	}
}

func TestStandardsDraftRoutesErrors(t *testing.T) {
	s := testServer(t)
	var wki string
	s.SetDraftFunc(func(id string) ([]byte, string, error) {
		wki = id
		switch id {
		case "1":
			return nil, "", portal.ErrNoWordSource
		case "2":
			return nil, "", tlsclient.ErrLoginRedirect
		}
		return nil, "", errors.New("down")
	})
	s.SetPreAuthenticated("admin")
	get := authedClient(t, s)
	for _, tc := range []struct {
		wki, wantTitle string
		want           int
	}{
		{"1", "No Word source", http.StatusNotFound},
		{"2", "Members only", http.StatusUnauthorized},
		{"3", "Download failed", http.StatusBadGateway},
	} {
		status, body := get("/standards/draft/" + tc.wki)
		if wki != tc.wki || status != tc.want || !strings.Contains(body, tc.wantTitle) {
			t.Errorf("draft %s = %d, want %d %q\n%.200s", tc.wki, status, tc.want, tc.wantTitle, body)
		}
	}
}

func TestStandardsUnauthenticatedRedirects(t *testing.T) {
	status, _ := authedClient(t, testServer(t))("/standards")
	if status != http.StatusSeeOther {
		t.Fatalf("unauthenticated /standards = %d, want redirect to /login", status)
	}
}

func TestStandardsDraftStreamsTheFile(t *testing.T) {
	s := testServer(t)
	s.log = slog.New(slog.NewTextHandler(io.Discard, nil))
	s.SetPreAuthenticated("admin")
	s.SetDraftFunc(func(string) ([]byte, string, error) { return []byte("PK\x03\x04doc"), `a/b "ts x".docx`, nil })
	get := authedClient(t, s)
	status, body := get("/standards/draft/9")
	if status != http.StatusOK || body != "PK\x03\x04doc" {
		t.Fatalf("status %d body %q", status, body)
	}
}
