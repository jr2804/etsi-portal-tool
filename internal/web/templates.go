package web

import (
	"embed"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"strings"
)

// templates wraps a set of compiled html/templates keyed by page name.
//
// Layout convention: every full page is rendered by parsing layout.html + the
// page's own template into a fresh *template.Template. Partials (files starting
// with `_partial_`) are loaded as standalone templates with no layout.
type templates struct {
	pages    map[string]*template.Template
	partials map[string]*template.Template
}

// loadTemplates walks the embedded templates/ directory and parses each page.
func loadTemplates() (*templates, error) {
	t := &templates{
		pages:    make(map[string]*template.Template),
		partials: make(map[string]*template.Template),
	}

	layoutBytes, err := fs.ReadFile(templatesFS, "templates/layout.html")
	if err != nil {
		return nil, fmt.Errorf("reading layout.html: %w", err)
	}

	entries, err := fs.ReadDir(templatesFS, "templates")
	if err != nil {
		return nil, fmt.Errorf("listing templates: %w", err)
	}

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".html") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".html")
		if name == "layout" {
			continue
		}
		body, err := fs.ReadFile(templatesFS, "templates/"+e.Name())
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", e.Name(), err)
		}
		tpl := template.New(name).Funcs(funcMap())
		if strings.HasPrefix(name, "_partial_") {
			parsed, err := tpl.Parse(string(body))
			if err != nil {
				return nil, fmt.Errorf("parsing partial %s: %w", e.Name(), err)
			}
			t.partials[strings.TrimPrefix(name, "_partial_")] = parsed
			continue
		}
		// Full page: parse layout + page together. Layout's {{ template "content" . }}
		// resolves to the page's `{{ define "content" }}` block.
		parsed, err := tpl.Parse(string(layoutBytes))
		if err != nil {
			return nil, fmt.Errorf("parsing layout for %s: %w", e.Name(), err)
		}
		parsed, err = parsed.Parse(string(body))
		if err != nil {
			return nil, fmt.Errorf("parsing page %s: %w", e.Name(), err)
		}
		t.pages[name] = parsed
	}

	// Sanity check: required pages must all be present.
	for _, must := range []string{"login", "tc", "meetings", "meeting_detail", "tdoc_manage", "vault", "search", "standards", "about", "error", "offline"} {
		if _, ok := t.pages[must]; !ok {
			return nil, fmt.Errorf("missing required template page: %s", must)
		}
	}
	return t, nil
}

// funcMap is the default template function map.
func funcMap() template.FuncMap {
	return template.FuncMap{
		// (placeholder for future helpers; intentionally empty for now)
	}
}

// renderPage executes a full-page template (layout + named page) into w.
func (t *templates) renderPage(w http.ResponseWriter, name string, data any) error {
	tpl, ok := t.pages[name]
	if !ok {
		return fmt.Errorf("unknown page template: %s", name)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return tpl.ExecuteTemplate(w, "layout", data)
}

// renderPartial executes a partial (no layout) into w. Partial name is the
// suffix after the `_partial_` prefix, e.g. "meetings" for `_partial_meetings.html`.
func (t *templates) renderPartial(w http.ResponseWriter, name string, data any) error {
	tpl, ok := t.partials[name]
	if !ok {
		return fmt.Errorf("unknown partial template: %s", name)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// A partial defines a single top-level block; execute the first one found.
	for _, t := range tpl.Templates() {
		if t.Name() == name || strings.HasPrefix(t.Name(), name) {
			return t.Execute(w, data)
		}
	}
	return tpl.Execute(w, data)
}

// Touch keeps embed.FS imports in this file in case the build pruning gets clever.
var _ embed.FS = templatesFS

// Compile-time io check (we use io.Writer through http.ResponseWriter).
var _ io.Writer = (http.ResponseWriter)(nil)
