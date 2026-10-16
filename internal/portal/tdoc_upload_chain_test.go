package portal

// The upload is a four-request chain (fetch the bound page, stage the bytes with
// RadAsyncUpload's handler, register the staged file, submit its identity), so
// the stubs here serve all four and record each - a test then asserts the chain
// instead of one request inside it (bd etsi-5xy).

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Stub values the page renders for the control's configuration. The upload code
// only reads them, so any non-empty value pins the behaviour under test.
const (
	stubSerializedConfig     = "c2VyaWFsaXplZC1jb25maWc="
	stubSerializedConfigType = "dHlwZS1ibG9i"
	stubStageToken           = "stub-staged-token"
	stubRefreshedViewState   = "refreshed-viewstate"
	stubRefreshedValidation  = "refreshed-event-validation"
)

// recordedPart is one part of a multipart body, in the order it was written.
type recordedPart struct {
	Name     string
	FileName string
	Size     int
	Value    string
}

// recordParts walks a raw multipart body in order. A map (multipart.Form.Value)
// would lose the order the control's handler sees.
func recordParts(t *testing.T, raw []byte, contentType string) []recordedPart {
	t.Helper()
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		t.Errorf("parsing the multipart content type %q: %v", contentType, err)
		return nil
	}
	reader := multipart.NewReader(bytes.NewReader(raw), params["boundary"])
	var parts []recordedPart
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Errorf("reading the multipart body: %v", err)
			return parts
		}
		body, err := io.ReadAll(part)
		if err != nil {
			t.Errorf("reading part %q: %v", part.FormName(), err)
			return parts
		}
		value := string(body)
		// The client state and the viewstate are the values worth asserting, so the
		// recorded value keeps room for them (a 700-800 character client state is
		// normal); only the document bytes are dropped.
		if len(value) > 4096 {
			value = value[:4096]
		}
		parts = append(parts, recordedPart{
			Name:     part.FormName(),
			FileName: part.FileName(),
			Size:     len(body),
			Value:    value,
		})
	}
	return parts
}

// partNames lists the recorded part names in order.
func partNames(parts []recordedPart) []string {
	names := make([]string, 0, len(parts))
	for _, part := range parts {
		names = append(names, part.Name)
	}
	return names
}

// uploadChainStub serves the four requests of an upload and records every one.
type uploadChainStub struct {
	t          *testing.T
	pageFields map[string]string

	// Injected failures, by HTTP status (0 = the real answer).
	stageStatus    int
	registerStatus int
	submitStatus   int

	// onSubmit, when set, runs as the submit arrives (a chain step in a test's
	// own request-order record).
	onSubmit func()

	// Recorded. registerURLs/registerForm are the control's own callback between
	// staging and the submit, and progressURLs is the progress poll its JS makes
	// just before it (assertChain).
	pageQueries  []url.Values
	stageURLs    []string
	stageParts   []recordedPart
	progressURLs []string
	registerURLs []string
	registerForm url.Values
	submitURLs   []string
	submitForm   url.Values
	submitParts  []recordedPart
}

func newUploadChainStub(t *testing.T, pageFields map[string]string) *uploadChainStub {
	t.Helper()
	return &uploadChainStub{t: t, pageFields: pageFields}
}

// install registers the chain's handlers on a stub mux.
func (s *uploadChainStub) install(mux *http.ServeMux) {
	mux.HandleFunc("/ngppapp/ContributionUpload.aspx", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet:
			s.pageQueries = append(s.pageQueries, r.URL.Query())
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, uploadFormHTMLWith(s.pageFields))
		case strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data"):
			s.submitURLs = append(s.submitURLs, r.URL.String())
			if s.onSubmit != nil {
				s.onSubmit()
			}
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				s.t.Errorf("reading the submit body: %v", err)
				return
			}
			s.submitParts = recordParts(s.t, raw, r.Header.Get("Content-Type"))
			s.submitForm = fieldsOf(s.submitParts)
			if s.submitStatus != 0 {
				http.Error(w, "submit rejected", s.submitStatus)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, uploadFormHTMLWith(s.pageFields))
		default:
			// The control's own registration postback (a RadAjax pipe response
			// carrying the refreshed viewstate the submit then uses).
			s.registerURLs = append(s.registerURLs, r.URL.String())
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				s.t.Errorf("reading the registration body: %v", err)
				return
			}
			s.registerForm, _ = url.ParseQuery(string(raw))
			if s.registerStatus != 0 {
				http.Error(w, "registration rejected", s.registerStatus)
				return
			}
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprint(w, pipeResponse(
				`<div id="divReloadFileName"><span id="lblFileName">report.docx</span></div>`,
				map[string]string{
					"__VIEWSTATE":       stubRefreshedViewState,
					"__EVENTVALIDATION": stubRefreshedValidation,
				}))
		}
	})
	mux.HandleFunc("/ngppapp/Telerik.RadUploadProgressHandler.ashx", func(w http.ResponseWriter, r *http.Request) {
		s.progressURLs = append(s.progressURLs, r.URL.String())
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, "var rawProgressData = {InProgress:false,ProgressCounters:false};")
	})
	mux.HandleFunc("/ngppapp/Telerik.Web.UI.WebResource.axd", func(w http.ResponseWriter, r *http.Request) {
		s.stageURLs = append(s.stageURLs, r.URL.String())
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			s.t.Errorf("reading the staging body: %v", err)
			return
		}
		s.stageParts = recordParts(s.t, raw, r.Header.Get("Content-Type"))
		if s.stageStatus != 0 {
			http.Error(w, "staging rejected", s.stageStatus)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"fileInfo":{"FileName":"report.docx","ContentType":"application/octet-stream",`+
			`"ContentLength":5,"DateJson":"2026-10-16T00:00:00.000Z","Index":0}, "metaData":"`+stubStageToken+`"}`)
	})
}

// stageField returns the value of a field-staging part (the file part carries
// bytes, so it is checked by size instead).
func (s *uploadChainStub) stageField(name string) string {
	for _, part := range s.stageParts {
		if part.Name == name {
			return part.Value
		}
	}
	return ""
}

// fieldsOf turns recorded parts into a single-value field lookup.
func fieldsOf(parts []recordedPart) url.Values {
	out := url.Values{}
	for _, part := range parts {
		if part.FileName == "" {
			out.Set(part.Name, part.Value)
		}
	}
	return out
}

// assertChain checks the request order and the shapes that make the chain work:
// the page is fetched with the contribution bound, the bytes go to the control's
// handler under its own six parts, the staged file is registered with the page
// (with the ScriptManager field no page HTML carries), and the submit carries
// that token plus the refreshed viewstate and no file part at all.
func (s *uploadChainStub) assertChain(t *testing.T, wantContribution string) {
	t.Helper()
	if len(s.pageQueries) == 0 {
		t.Fatal("the upload page was never fetched")
	}
	query := s.pageQueries[0]
	if query.Get("selected") != wantContribution || query.Get("primarykeys") != wantContribution {
		t.Errorf("upload page query selected=%q primarykeys=%q, want both %q",
			query.Get("selected"), query.Get("primarykeys"), wantContribution)
	}

	if got, want := partNames(s.stageParts), []string{
		"rauPostData", "file", "fileName", "contentType", "lastModifiedDate", "metadata",
	}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("staging parts = %v, want %v (the handler reads this fixed set, in order)", got, want)
	}
	if got, want := s.stageField("rauPostData"), stubSerializedConfig+"&"+stubSerializedConfigType; got != want {
		t.Errorf("rauPostData = %q, want the page's configuration and its type joined by & (%q)", got, want)
	}
	if got := s.stageField("fileName"); got != "report.docx" {
		t.Errorf("staging fileName = %q, want report.docx", got)
	}
	if !strings.Contains(s.stageField("metadata"), `"TotalChunks":1`) {
		t.Errorf("staging metadata = %q, want the chunk envelope", s.stageField("metadata"))
	}
	var staged recordedPart
	for _, part := range s.stageParts {
		if part.Name == "file" {
			staged = part
		}
	}
	if staged.FileName != "blob" {
		t.Errorf("staging file part filename = %q, want blob (what the control's own request uses)", staged.FileName)
	}
	if staged.Size == 0 {
		t.Error("staging file part carried no bytes")
	}

	// The progress poll its JS makes between staging and the submit: the server
	// tracks the staged upload under the id the poll names, and a submit without
	// it is refused with the page's "An Error occured during upload !" (live).
	if len(s.progressURLs) != 1 {
		t.Fatalf("progress polls = %d (%v), want exactly 1", len(s.progressURLs), s.progressURLs)
	}
	radUrid := s.progressURLs[0][strings.Index(s.progressURLs[0], "RadUrid=")+len("RadUrid="):]
	radUrid = radUrid[:strings.IndexAny(radUrid, "&")]
	if radUrid == "" {
		t.Error("the progress poll names no upload id")
	}

	if len(s.registerURLs) != 1 {
		t.Fatalf("registration postbacks = %d (%v), want exactly 1: it is what mints the published name", len(s.registerURLs), s.registerURLs)
	}
	if got := s.registerForm.Get("__EVENTTARGET"); got != "btnReloadFileName" {
		t.Errorf("registration __EVENTTARGET = %q, want btnReloadFileName", got)
	}
	if got := s.registerForm.Get("__ASYNCPOST"); got != "true" {
		t.Errorf("registration __ASYNCPOST = %q, want true", got)
	}
	// The registration posts the PAGE's own client state, not the staged file's
	// identity: the browser's own registration does the same, and the identity
	// belongs to the submit.
	if got := s.registerForm.Get("RadUploadContribution_ClientState"); strings.Contains(got, stubStageToken) {
		t.Errorf("registration client state = %q, want the page's own value, not the staged identity", got)
	}
	// The ScriptManager's hidden field is written by the page's JS, so it is in
	// no page HTML; without it the server answers its GeneralError page (live).
	if got := s.registerForm.Get("SearchFormScriptManager1"); got != "SearchFormScriptManager1|btnReloadFileName" {
		t.Errorf("registration SearchFormScriptManager1 = %q, want the ScriptManager id and the triggering control", got)
	}
	if !strings.Contains(s.registerURLs[0], "RadUrid="+radUrid) {
		t.Errorf("registration URL = %q, want the progress poll's upload id (%s)", s.registerURLs[0], radUrid)
	}

	if len(s.submitURLs) == 0 {
		t.Fatal("no submit was sent")
	}
	if !strings.Contains(s.submitURLs[0], "RadUrid="+radUrid) {
		t.Errorf("submit URL = %q, want the same upload id (%s) as the poll and the registration", s.submitURLs[0], radUrid)
	}
	if got := s.submitForm.Get("RadUploadContribution_ClientState"); !strings.Contains(got, stubStageToken) {
		t.Errorf("submit client state = %q, want the staging token in it", got)
	}
	if _, ok := s.submitForm["hidUploadDoc"]; !ok {
		t.Error("submit omits hidUploadDoc, the page's own upload trigger")
	}
	// The submit must carry the viewstate the registration handed back, not the
	// one the page was fetched with.
	if got := s.submitForm.Get("__VIEWSTATE"); got != stubRefreshedViewState {
		t.Errorf("submit viewstate = %q, want the refreshed one (%q)", got, stubRefreshedViewState)
	}
	for _, part := range s.submitParts {
		if part.FileName != "" {
			t.Errorf("submit carries a file part (%q): the bytes belong to the staging request alone", part.Name)
		}
	}
}
