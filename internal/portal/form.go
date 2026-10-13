// Package portal — ASPX form handling for ASP.NET WebForms write operations.
package portal

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// ASPXForm represents an ASP.NET WebForms page with its state tokens.
// These are required for any POST that triggers a server-side event.
type ASPXForm struct {
	// Action is the form action URL (relative or absolute).
	Action string
	// ViewState is the __VIEWSTATE hidden field value.
	ViewState string
	// ViewStateGenerator is the __VIEWSTATEGENERATOR hidden field value.
	ViewStateGenerator string
	// EventValidation is the __EVENTVALIDATION hidden field value.
	EventValidation string
	// EventTarget is the __EVENTTARGET for __doPostBack triggers.
	EventTarget string
	// EventArgument is the __EVENTARGUMENT for __doPostBack triggers.
	EventArgument string
	// RawFields contains all non-state hidden field values.
	RawFields map[string]string

	// Selects contains the options of every <select> in the form, keyed by the
	// select's name. The portal stores dropdown-backed values (main contact, work
	// item) as the chosen option's value and displays its text, so writing those
	// fields needs both.
	Selects map[string][]FormOption

	// Notices carries the page's visible status text — anything rendered by an
	// element whose id or class says error/message/validation/alert/warning, plus
	// the page title. The portal answers a rejected save by re-rendering the form
	// with a message instead of returning an HTTP error, so this is the only way a
	// silent zero-ID "success" can be told apart from a real one.
	Notices []string
}

// FormOption is one <option> of a form <select>.
type FormOption struct {
	Value string
	Text  string
}

// FormService provides access to ASP.NET WebForms operations on the ETSI portal.
type FormService struct {
	client *Client
}

// Forms returns the FormService for this client.
func (c *Client) Forms() *FormService {
	return &FormService{client: c}
}

// FetchForm fetches an ASPX page and extracts its form state (__VIEWSTATE etc.).
func (s *FormService) FetchForm(pageURL string) (*ASPXForm, error) {
	body, err := s.client.doGetHTML(pageURL)
	if err != nil {
		return nil, fmt.Errorf("fetching form %s: %w", pageURL, err)
	}

	return parseForm(body, pageURL)
}

// parseForm extracts ASP.NET WebForms state from HTML.
func parseForm(html []byte, pageURL string) (*ASPXForm, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("parsing HTML: %w", err)
	}

	f := &ASPXForm{
		RawFields: make(map[string]string),
		Selects:   make(map[string][]FormOption),
	}

	// Find the first <form> element.
	form := doc.Find("form").First()
	if form.Length() == 0 {
		return nil, fmt.Errorf("no <form> found in page")
	}

	// Extract form action (resolve relative URLs).
	action, exists := form.Attr("action")
	if exists {
		f.Action = resolveURL(pageURL, action)
	} else {
		f.Action = pageURL
	}

	// Extract hidden input fields.
	form.Find("input[type='hidden']").Each(func(i int, sel *goquery.Selection) {
		name, _ := sel.Attr("name")
		value, _ := sel.Attr("value")

		switch name {
		case "__VIEWSTATE":
			f.ViewState = value
		case "__VIEWSTATEGENERATOR":
			f.ViewStateGenerator = value
		case "__EVENTVALIDATION":
			f.EventValidation = value
		case "__EVENTTARGET":
			f.EventTarget = value
		case "__EVENTARGUMENT":
			f.EventArgument = value
		default:
			if name != "" {
				f.RawFields[name] = value
			}
		}
	})

	// Collect dropdown options: the contribution form's selects (main contact,
	// work item) are written as value+text pairs, and callers must resolve a
	// user-supplied name against the options the portal actually offers.
	form.Find("select").Each(func(_ int, sel *goquery.Selection) {
		name, _ := sel.Attr("name")
		if name == "" {
			return
		}
		sel.Find("option").Each(func(_ int, opt *goquery.Selection) {
			value, _ := opt.Attr("value")
			text := strings.Join(strings.Fields(opt.Text()), " ")
			f.Selects[name] = append(f.Selects[name], FormOption{Value: value, Text: text})
		})
	})

	// Collect the page's visible status text: the portal reports a rejected save
	// as a message element on the re-rendered form, not as an HTTP error status.
	doc.Find("span, div, label, td").Each(func(_ int, el *goquery.Selection) {
		id, _ := el.Attr("id")
		class, _ := el.Attr("class")
		hay := strings.ToLower(id + " " + class)
		if !strings.Contains(hay, "error") && !strings.Contains(hay, "message") &&
			!strings.Contains(hay, "validation") && !strings.Contains(hay, "alert") &&
			!strings.Contains(hay, "warning") {
			return
		}
		text := strings.Join(strings.Fields(el.Text()), " ")
		if text != "" && len(f.Notices) < 8 {
			f.Notices = append(f.Notices, text)
		}
	})
	if title := strings.Join(strings.Fields(doc.Find("title").Text()), " "); title != "" {
		f.Notices = append(f.Notices, "page title: "+title)
	}

	return f, nil
}

// PostForm submits a POST request with the ASPX form state plus extra fields.
// The optional trigger parameter specifies a control's name to simulate a click/submit.
// Returns the response page as a new ASPXForm (for chained operations).
func (s *FormService) PostForm(form *ASPXForm, extraFields map[string]string, trigger string) (*ASPXForm, error) {
	action := form.Action
	if action == "" {
		action = "./ContributionUpload.aspx"
	}

	// Build form data.
	data := url.Values{}

	// Always include the core ASP.NET state tokens.
	if form.ViewState != "" {
		data.Set("__VIEWSTATE", form.ViewState)
	}
	if form.ViewStateGenerator != "" {
		data.Set("__VIEWSTATEGENERATOR", form.ViewStateGenerator)
	}
	if form.EventValidation != "" {
		data.Set("__EVENTVALIDATION", form.EventValidation)
	}
	if form.EventTarget != "" {
		data.Set("__EVENTTARGET", form.EventTarget)
	}
	if form.EventArgument != "" {
		data.Set("__EVENTARGUMENT", form.EventArgument)
	}
	if trigger != "" {
		data.Set("__EVENTTARGET", trigger)
	}

	// Include original raw fields from the fetched form.
	for k, v := range form.RawFields {
		data.Set(k, v)
	}

	// Overlay extra fields (these take precedence).
	for k, v := range extraFields {
		data.Set(k, v)
	}

	bodyStr := data.Encode()

	req, err := http.NewRequest(http.MethodPost, action, strings.NewReader(bodyStr))
	if err != nil {
		return nil, fmt.Errorf("creating POST request: %w", err)
	}

	s.client.SetUserAgent(req)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := s.client.auth.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("POST %s: %w", action, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	return parseForm(respBody, action)
}

// PostFormMultipart submits a POST request with multipart/form-data encoding
// (for file uploads). Includes ASPX state tokens plus extra fields.
func (s *FormService) PostFormMultipart(form *ASPXForm, extraFields map[string]string,
	fileField, fileName string, fileData []byte) (*ASPXForm, error) {

	action := form.Action
	if action == "" {
		action = "./ContributionUpload.aspx"
	}

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)

	// Write state tokens.
	writeField := func(name, value string) {
		if value != "" {
			w.WriteField(name, value)
		}
	}
	writeField("__VIEWSTATE", form.ViewState)
	writeField("__VIEWSTATEGENERATOR", form.ViewStateGenerator)
	writeField("__EVENTVALIDATION", form.EventValidation)
	writeField("__EVENTTARGET", form.EventTarget)
	writeField("__EVENTARGUMENT", form.EventArgument)

	// Write original raw fields.
	for k, v := range form.RawFields {
		w.WriteField(k, v)
	}

	// Write extra fields.
	for k, v := range extraFields {
		w.WriteField(k, v)
	}

	// Write the file.
	if fileData != nil {
		part, err := w.CreateFormFile(fileField, fileName)
		if err != nil {
			return nil, fmt.Errorf("creating form file: %w", err)
		}
		part.Write(fileData)
	}

	w.Close()

	req, err := http.NewRequest(http.MethodPost, action, &buf)
	if err != nil {
		return nil, fmt.Errorf("creating multipart POST request: %w", err)
	}

	s.client.SetUserAgent(req)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := s.client.auth.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("POST %s: %w", action, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	return parseForm(respBody, action)
}

// GetRawField retrieves a raw hidden field value from the form.
func (f *ASPXForm) GetRawField(name string) string {
	return f.RawFields[name]
}

// resolveURL resolves a relative URL against a base URL.
func resolveURL(base, rel string) string {
	if strings.HasPrefix(rel, "http://") || strings.HasPrefix(rel, "https://") {
		return rel
	}
	if strings.HasPrefix(rel, "//") {
		return "https:" + rel
	}

	baseURL, err := url.Parse(base)
	if err != nil {
		return rel
	}

	relURL, err := url.Parse(rel)
	if err != nil {
		return rel
	}

	return baseURL.ResolveReference(relURL).String()
}
