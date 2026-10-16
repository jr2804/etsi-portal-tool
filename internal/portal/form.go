// Package portal — ASPX form handling for ASP.NET WebForms write operations.
package portal

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// postResponseSeq numbers the files dumpPostResponse writes within one
// process, so a multi-POST flow keeps every page in order.
var postResponseSeq int

// dumpPostResponse writes a POST response body when ETSI_DEBUG_POST_RESPONSE
// names a directory (development aid, env-gated like ETSI_DEBUG_POST_BODY so
// it never surprises a normal run). Every POST of a flow is kept - a save
// chain issues several GETs and POSTs, and the interesting page would
// otherwise be overwritten. The server's own message on a rejected write
// exists only in this body: an upload POST can answer 200 and attach nothing
// (bd etsi-bp6), and only the response page says why. Filenames carry a
// timestamp, a counter and the endpoint, with anything unusable as '_'.
func dumpPostResponse(action string, body []byte) {
	dir := os.Getenv("ETSI_DEBUG_POST_RESPONSE")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	postResponseSeq++
	label := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		default:
			return '_'
		}
	}, action)
	if len(label) > 80 {
		label = label[len(label)-80:]
	}
	name := fmt.Sprintf("%s-%s-%s.html", time.Now().Format("20060102-150405"), strconv.Itoa(postResponseSeq), label)
	_ = os.WriteFile(filepath.Join(dir, name), body, 0o600)
}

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

	// Fields is the page's visible (non-hidden) form controls with their current
	// values, as a browser would submit them. The portal reads many of these
	// directly (the title textbox, the committee select, the ContributionFor
	// radio, the contact text input…), so a POST that omits them arrives with
	// empty values and either the client- or server-side validators reject the
	// save — the browser submits the whole form, so must the tool. Button
	// elements are skipped (type=submit/button/image/file); radios contribute
	// only when checked; checkboxes contribute their value when checked and the
	// literal "on" when their value attribute is empty.
	Fields map[string]string

	// RawHTML is the page body the form was parsed from. Needed for
	// diagnostics: the portal reports a rejected save in a script-rendered dialog
	// whose text may not survive the Notices extraction, so the rejection path
	// can hand the investigator the full page.
	RawHTML string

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
		Fields:    make(map[string]string),
		RawHTML:   string(html),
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

	// Collect visible form controls: text/password inputs go in by their value,
	// radios and checkboxes only when checked (the value, or "on" if empty),
	// textareas by their text, selects by the selected option's value (or the
	// first option if none carries the selected attribute — that is what a
	// browser submits). Buttons (type=submit/button/image/reset/file) are
	// skipped; __EVENTTARGET carries the triggered action.
	form.Find("input").Each(func(_ int, el *goquery.Selection) {
		typ, _ := el.Attr("type")
		typ = strings.ToLower(typ)
		switch typ {
		case "hidden", "submit", "button", "image", "reset", "file":
			return
		case "radio":
			if _, checked := el.Attr("checked"); !checked {
				return
			}
		case "checkbox":
			if _, checked := el.Attr("checked"); !checked {
				return
			}
		}
		name, _ := el.Attr("name")
		if name == "" {
			return
		}
		value, _ := el.Attr("value")
		if typ == "checkbox" && value == "" {
			value = "on"
		}
		if f.Fields[name] == "" {
			f.Fields[name] = value
		}
	})
	form.Find("textarea").Each(func(_ int, el *goquery.Selection) {
		name, _ := el.Attr("name")
		if name == "" {
			return
		}
		if f.Fields[name] == "" {
			f.Fields[name] = el.Text()
		}
	})
	form.Find("select").Each(func(_ int, el *goquery.Selection) {
		name, _ := el.Attr("name")
		if name == "" || f.Fields[name] != "" {
			return
		}
		value := ""
		el.Find("option").EachWithBreak(func(_ int, opt *goquery.Selection) bool {
			if _, selected := opt.Attr("selected"); selected {
				v, _ := opt.Attr("value")
				value = v
				return false
			}
			return true
		})
		if value == "" {
			// No explicit "selected": take the first option (browser behaviour).
			if first := el.Find("option").First(); first.Length() > 0 {
				value, _ = first.Attr("value")
			}
		}
		f.Fields[name] = value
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

	// Include original raw fields and visible fields from the fetched form.
	for k, v := range form.RawFields {
		data.Set(k, v)
	}
	for k, v := range form.Fields {
		data.Set(k, v)
	}

	// Overlay extra fields (these take precedence).
	for k, v := range extraFields {
		data.Set(k, v)
	}

	bodyStr := data.Encode()

	// Development aid: dump the exact request body when asked. The portal's
	// server-side binding is invisible otherwise, and a rejected save gives no
	// clue which field it saw as blank (bd: the create flow's committee).
	// Env-gated so it never surprises a normal run; the body holds no secrets
	// beyond what the portal already has.
	if dumpPath := os.Getenv("ETSI_DEBUG_POST_BODY"); dumpPath != "" {
		_ = os.WriteFile(dumpPath, []byte(bodyStr), 0o600)
	}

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
	dumpPostResponse(action, respBody)

	// A non-200 answer is an error even when the transport succeeded: the
	// portal serves error pages as ordinary HTML, which would otherwise parse
	// as a form and look like success (seen live, bd etsi-bp6).
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("POST %s: HTTP %d (response: %s)", action, resp.StatusCode, truncate(string(respBody), 200))
	}

	return parseForm(respBody, action)
}

// PostFormRaw POSTs a raw field set to a URL as the RadAjax partial postback
// the page's own JS sends (adds __ASYNCPOST/RadAJAXControlID; the eventTarget
// becomes __EVENTTARGET). The response is the pipe protocol (text/plain), so
// the raw body is returned for the caller's hidden-field threading instead of
// being parsed as a form.
func (s *FormService) PostFormRaw(pageURL string, fields, extraFields map[string]string, eventTarget string) (string, error) {
	data := url.Values{}
	for k, v := range fields {
		data.Set(k, v)
	}
	for k, v := range radAjaxFields() {
		data.Set(k, v)
	}
	for k, v := range extraFields {
		data.Set(k, v)
	}
	data.Set("__EVENTTARGET", eventTarget)
	data.Set("__EVENTARGUMENT", "")
	return s.postURLEncoded(pageURL, data.Encode())
}

// PostFormFields POSTs a raw field set to a URL as a plain document postback
// and parses the HTML response as a form (used for the save step of chains
// whose field state was threaded from earlier RadAjax responses).
func (s *FormService) PostFormFields(pageURL string, fields map[string]string) (*ASPXForm, error) {
	data := url.Values{}
	for k, v := range fields {
		data.Set(k, v)
	}
	body, err := s.postURLEncoded(pageURL, data.Encode())
	if err != nil {
		return nil, err
	}
	return parseForm([]byte(body), pageURL)
}

// postURLEncoded sends an urlencoded POST through the authenticated client
// and returns the raw response body.
func (s *FormService) postURLEncoded(pageURL, bodyStr string) (string, error) {
	req, err := http.NewRequest(http.MethodPost, pageURL, strings.NewReader(bodyStr))
	if err != nil {
		return "", fmt.Errorf("creating POST request: %w", err)
	}
	s.client.SetUserAgent(req)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	if dumpPath := os.Getenv("ETSI_DEBUG_POST_BODY"); dumpPath != "" {
		_ = os.WriteFile(dumpPath, []byte(bodyStr), 0o600)
	}

	resp, err := s.client.auth.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("POST %s: %w", pageURL, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return "", fmt.Errorf("reading response: %w", err)
	}
	dumpPostResponse(pageURL, respBody)

	// The same non-200 guard the multipart path uses: this helper backs the
	// RadAjax chain and PostFormFields, where an error page would otherwise be
	// threaded onward as if it were the page the chain expects.
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("POST %s: HTTP %d (response: %s)", pageURL, resp.StatusCode, truncate(string(respBody), 200))
	}
	return string(respBody), nil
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

	// Write original raw fields, skipping any the caller overrides: ASP.NET
	// joins a repeated multipart field name with a comma, so writing both the
	// page's own hidden value and ours produced hidContributionId="0,345607"
	// and the upload page answered "No contribution Id found" (bd etsi-bp6).
	// PostForm and PostFormRaw already overlay with Set.
	for k, v := range form.RawFields {
		if _, overridden := extraFields[k]; overridden {
			continue
		}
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

	// Development aid, like the urlencoded path's: the exact multipart body a
	// rejected postback carried is the only way to see which field the server
	// read as wrong (a submit is answered with the page's own error alert, not a
	// status code).
	if dumpPath := os.Getenv("ETSI_DEBUG_POST_BODY"); dumpPath != "" {
		_ = os.WriteFile(dumpPath, buf.Bytes(), 0o600)
	}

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
	dumpPostResponse(action, respBody)

	// Same non-200 guard as PostForm: an error page parses as a form and
	// would silently look like success (bd etsi-bp6).
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("POST %s: HTTP %d (response: %s)", action, resp.StatusCode, truncate(string(respBody), 200))
	}

	return parseForm(respBody, action)
}

// MultipartPart is one part of a caller-built multipart body. The order is the
// caller's, because Telerik's upload handler expects its own parts by name in
// the body it is handed (bd etsi-5xy: it answers 500 "Index was outside the
// bounds of the array" when the serialized-configuration part is missing).
type MultipartPart struct {
	Name  string
	Value []byte
	// FileName marks the part as a file part; Go then writes
	// `filename="..."` and Content-Type: application/octet-stream, which is
	// what the control's own upload request carries.
	FileName string
}

// PostMultipartParts POSTs a caller-built multipart/form-data body to any URL
// and returns the raw response. Unlike PostFormMultipart it carries no ASP.NET
// state and no page fields: the upload handler is not a WebForms page.
func (s *FormService) PostMultipartParts(pageURL string, parts []MultipartPart) ([]byte, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, part := range parts {
		if part.FileName != "" {
			fw, err := w.CreateFormFile(part.Name, part.FileName)
			if err != nil {
				return nil, fmt.Errorf("creating file part %q: %w", part.Name, err)
			}
			if _, err := fw.Write(part.Value); err != nil {
				return nil, fmt.Errorf("writing file part %q: %w", part.Name, err)
			}
			continue
		}
		if err := w.WriteField(part.Name, string(part.Value)); err != nil {
			return nil, fmt.Errorf("writing part %q: %w", part.Name, err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("closing the multipart body: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, pageURL, &buf)
	if err != nil {
		return nil, fmt.Errorf("creating multipart POST request: %w", err)
	}
	s.client.SetUserAgent(req)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")

	resp, err := s.client.auth.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("POST %s: %w", pageURL, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}
	dumpPostResponse(pageURL, respBody)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("POST %s: HTTP %d (response: %s)", pageURL, resp.StatusCode, truncate(string(respBody), 200))
	}
	return respBody, nil
}

// PostFormMultipartFields submits the multipart postback the upload page itself
// makes once its file is staged: the same body a browser sends, without any
// file part - the bytes went through the staging handler instead, so the
// postback carries only the staged file's identity (bd etsi-5xy).
func (s *FormService) PostFormMultipartFields(form *ASPXForm, extraFields map[string]string) (*ASPXForm, error) {
	return s.PostFormMultipart(form, extraFields, "", "", nil)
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
