package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/jr2804/etsi-portal-tool/internal/config"
	"github.com/jr2804/etsi-portal-tool/internal/portal"
)

// jsonPathSubstr renders a path the way encoding/json does, so a path
// expectation matches the handler's JSON output on every platform: Windows
// escapes the separator as \\, POSIX keeps /.
func jsonPathSubstr(elems ...string) string {
	b, _ := json.Marshal(filepath.Join(elems...))
	return strings.Trim(string(b), `"`)
}

// rewriteTransport points every portal request at a test server while keeping
// the original URL intact (mirrors the helper in internal/portal tests).
type rewriteTransport struct {
	target *url.URL
	parent http.RoundTripper
}

func (rt *rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	saved := req.URL
	rewritten := *saved
	rewritten.Scheme = rt.target.Scheme
	rewritten.Host = rt.target.Host
	req.URL = &rewritten
	resp, err := rt.parent.RoundTrip(req)
	req.URL = saved
	return resp, err
}

// stubPortal routes by URL path only, so tests can override individual portal
// endpoints without ServeMux's duplicate-path panics.
type stubPortal struct {
	handlers map[string]http.HandlerFunc
}

// stubPortalUploaded flips when the upload chain submits, so the contribution
// page records the write the way the portal does - the upload check needs an
// observable change to accept (bd etsi-hro).
var stubPortalUploaded bool

func (sp *stubPortal) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h, ok := sp.handlers[r.URL.Path]
	if !ok {
		http.Error(w, fmt.Sprintf("no stub for path %s", r.URL.Path), http.StatusNotFound)
		return
	}
	h(w, r)
}

// stubDeps wires Deps at a stubPortal server and counts client construction
// and session-ensure invocations. ETSI_PORTAL_TOOL_HOME is sandboxed so
// portal.NewClient never touches the real config dir.
type stubDeps struct {
	newClientCalls     int
	ensureCalls        int
	ensureErr          error
	newClientErr       error
	resolveIdentityErr error
	portal             *stubPortal
	deps               Deps
}

const meetingsSvc = "/webservices/Rest/Meetings.svc"

// uploadPageHTML is the upload page as the portal serves it, carrying the
// RadAsyncUpload control's own configuration: the staging request is built from
// it, and a page without it is not an upload page (bd etsi-5xy).
func uploadPageHTML() string {
	return `<html><body><form name="form1" method="post" action="./ContributionUpload.aspx?TBID=275" id="form1" enctype="multipart/form-data">` +
		`<input type="hidden" name="hidContributionId" value="0"/>` +
		`<input type="hidden" name="hidFileName" value=""/>` +
		`</form><script type="text/javascript">` +
		`Sys.WebForms.PageRequestManager._initialize('SearchFormScriptManager1', 'form1', ['tdivReloadFileNamePanel','','tRadAjaxManager1SU','']);` +
		`$create(Telerik.Web.UI.RadAsyncUpload, {"_handlerUrl":"/ngppapp/Telerik.Web.UI.WebResource.axd?type=rau",` +
		`"_serializedConfiguration":"stub-config","_serializedConfigurationType":"stub-config-type"});` +
		`</script></body></html>`
}

// rauStageReply is what the staging handler answers with: the staged file's
// identity plus the token the postback carries back.
const rauStageReply = `{"fileInfo":{"FileName":"report.docx","ContentType":"application/octet-stream",` +
	`"ContentLength":5,"DateJson":"2026-10-16T00:00:00.000Z","Index":0}, "metaData":"mcp-stub-token"}`

// newStubDeps builds Deps whose portal client is redirected to a stub server.
// The stub serves canned success responses for every endpoint the tools use.
// The contribution portlet branches by query: searchText requests (UID
// resolution) get a one-row result table; MeetingID requests (tdoc list,
// which needs an ASP.NET postback flow) get a 404 so those handlers keep
// their error-path coverage. Individual tests may override d.portal.handlers
// entries before invoking tools.
func newStubDeps(t *testing.T) *stubDeps {
	stubPortalUploaded = false
	t.Helper()
	t.Setenv(config.EnvHome, t.TempDir())

	// portletResultHTML is a contribution-portlet result table resolving the
	// display UID STQ(26)082029 to numeric ID 339450 (viewContribution regex).
	portletResultHTML := `<table><tr class="oddrow">` +
		`<td class="colUID">STQ(26)082029</td>` +
		`<td class="colTYPE">Report</td>` +
		`<td class="colTITLE">Test contribution title</td>` +
		`<td class="colSTATUS">Available</td>` +
		`<td><span onclick="viewContribution(339450);">view</span></td>` +
		`</tr></table>`

	d := &stubDeps{portal: &stubPortal{handlers: map[string]http.HandlerFunc{
		meetingsSvc + "/GetMeetings": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `[]`)
		},
		meetingsSvc + "/GetPersonData": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"PersonID":7,"Email":"j@example.org","Firstname":"Jan","Lastname":"Doe","OrgaName":"Example","OrgaId":42,"Username":"jdoe"}`)
		},
		meetingsSvc + "/GetRegistration": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"Meeting":{"Id":1,"Title":"STQ Plenary","TB":"STQ","TBId":275,"Registered":true}}`)
		},
		meetingsSvc + "/Register": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `[{"MeetingId":1,"Registered":true}]`)
		},
		meetingsSvc + "/Deregister": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `[]`)
		},
		meetingsSvc + "/IsLoggedIn": func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `true`)
		},
		meetingsSvc + "/GetPermissions": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `["CREATE_MEETING"]`)
		},
		"/custom/standardssearch/data.php": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `[{"total_count":"1","wki_id":"63498","TITLE":"eCall test","WKI_REFERENCE":"RTS/MSG-001132",
				"EDSpathname":"etsi_ts/103600_103699/103683/02.01.01_60/","EDSPDFfilename":"ts_103683v020101p.pdf","EDSARCfilename":"",
				"ETSI_DELIVERABLE":"ETSI TS 103 683 V2.1.1 (2023-02)","STATUS_CODE":"12","ACTION_TYPE":"PU","IsCurrent":"1","superseded":"0","TB":"MSG"}]`)
		},
		"/custom/standardssearch/standardssearch.php": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"keywords":[],"stdTypes":[{"name":"ETSI Standard","type":"ES"}],"tbs":[{"tb_title":"MSG - Mobile Standards Group","tb_id":"520"}]}`)
		},
		"/webapp/workprogram/LogonRedirection.asp": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="ts_103683v020101a.docx"`)
			fmt.Fprint(w, "PK\x03\x04draft")
		},
		"/ngppapp/ContributionUpload.aspx": func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet:
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, uploadPageHTML())
			case strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data"):
				// The submit: the staged file's identity, never the bytes. The
				// portal records the write on the contribution page.
				stubPortalUploaded = true
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, uploadPageHTML())
			default:
				// The control's own registration postback (RadAjax pipe response).
				w.Header().Set("Content-Type", "text/plain")
				fmt.Fprint(w, "1|#||4|0|hiddenField|__VIEWSTATE|refreshed-vs|0|hiddenField|__EVENTVALIDATION|refreshed-ev|")
			}
		},
		"/ngppapp/Telerik.Web.UI.WebResource.axd": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, rauStageReply)
		},
		"/ngppapp/Telerik.RadUploadProgressHandler.ashx": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprint(w, "var rawProgressData = {InProgress:false,ProgressCounters:false};")
		},
		meetingsSvc + "/GetRoles": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `[{"Code":"D","Key":1,"Name":"Delegate","Selected":false},{"Code":"CH","Key":2,"Name":"Chair","Selected":false}]`)
		},
		meetingsSvc + "/GetParticipants": func(w http.ResponseWriter, r *http.Request) {
			// Synthetic roster: one delegate, one online chair. Never paste a
			// real participant record here (see .agents/POLICIES.md, Boundaries).
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			fmt.Fprint(w, `[`+
				`{"ActiveUser":false,"EOL":null,"Email":"a.sample@example.org","Firstname":"Alex",`+
				`"FreeText":null,"HiringOrganisation":{"Country":{"Code":"XX","Name":"EXAMPLAND"},"Id":4242,`+
				`"Name":"Example Research Institute","ShortName":"Example Institute","Statuses":[{"Category":"ADMIN",`+
				`"Code":"MEMBER","Description":"ETSI Full member","Order":10}]},"JobTitle":null,`+
				`"LastPresenceConfirmationBy":null,"LastPresenceConfirmationDate":null,"Lastname":"Sample",`+
				`"MobilePhone":"+15550100","ParticipantId":1000001,"PersonId":100002,"PresenceStatus":0,`+
				`"PresenceType":1,"RegistrantKey":null,"RegistrationDate":"\/Date(1700000000000+0200)\/",`+
				`"RepresentingOrganisation":{"Country":{"Code":"XX","Name":"EXAMPLAND"},"Id":4242,`+
				`"Name":"Example Research Institute","ShortName":"Example Institute","Statuses":[]},`+
				`"Role":{"BadgeName":"Delegate","Code":"Delegate","Colour":"#4472c4","Key":null,"Name":"Delegate"},`+
				`"Title":"Dr.","Token":"00000000-0000-0000-0000-000000000000"},`+
				`{"ActiveUser":false,"EOL":null,"Email":"b.sample@example.org","Firstname":"Bea",`+
				`"FreeText":null,"HiringOrganisation":{"Country":{"Code":"XX","Name":"EXAMPLAND"},"Id":4242,`+
				`"Name":"Example Research Institute","ShortName":"Example Institute","Statuses":[]},"JobTitle":null,`+
				`"LastPresenceConfirmationBy":null,"LastPresenceConfirmationDate":null,"Lastname":"Sample",`+
				`"MobilePhone":"+15550101","ParticipantId":1000002,"PersonId":100003,"PresenceStatus":0,`+
				`"PresenceType":2,"RegistrantKey":null,"RegistrationDate":"\/Date(1700003600000+0200)\/",`+
				`"RepresentingOrganisation":{"Country":{"Code":"XX","Name":"EXAMPLAND"},"Id":4242,`+
				`"Name":"Example Research Institute","ShortName":"Example Institute","Statuses":[]},`+
				`"Role":{"BadgeName":"Chair","Code":"Chairman","Colour":"#c00000","Key":null,"Name":"Chair"},`+
				`"Title":"Ms.","Token":"11111111-1111-1111-1111-111111111111"}]`)
		},
		"/Portal_WI/form1.asp": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<html><body><table summary="Results">`+
				`<tr class="BANNER"><th colspan="7">STQ</th></tr>`+
				`<tr class="ODD"><td><a>DEG/STQ-0001</a><br>Portable test methods</td><td></td><td></td>`+
				`<td>1.0.0</td><td>Published</td><td></td><td>Doe, John</td></tr>`+
				`</table></body></html>`)
		},
		"/webapp/WorkProgram/Report_WorkItem.asp": func(w http.ResponseWriter, r *http.Request) {
			// Public work-item report page: a label row with its values beneath it,
			// plus a same-row Title pair (the portal mixes both layouts).
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<html><body><b>Details of 'DTS/STQ-0001' Work Item</b><table>`+
				`<tr><td class="RowHead">&nbsp;</td><td class="RowHead"><b>Work Item Reference</b></td>`+
				`<td class="RowHead"><b>Rapporteur</b></td></tr>`+
				`<tr><td class="Head1">&nbsp;</td><td class="Table">DTS/STQ-0001</td>`+
				`<td class="Table">Andre Sampleman</td></tr>`+
				`<tr><td class="Head1">Title</td><td class="Table" colspan="2">Test methods and objectives</td></tr>`+
				`</table></body></html>`)
		},
		"/ngppapp/ContributionSearchForm.aspx": func(w http.ResponseWriter, r *http.Request) {
			// Portal's genuinely meeting-scoped page (RadGrid markup, no colUID
			// classes): numeric id and status in attributes, text columns last.
			if r.URL.Query().Get("MeetingId") == "999999" {
				// Sentinal used by the error-path table to keep an HTTP failure reachable.
				http.Error(w, "meeting not found", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<html><body><table><tr class="rgRow">`+
				`<td class="rgResizeCol">&nbsp;</td>`+
				`<td><span class="gridChkBox" contribStatus="Available" pk="345068"></span>`+
				`<input type="hidden" name="ResultRadGrid$ctl00$ctl04$ctl00" value="345068" /></td>`+
				`<td><a>STQ(26)083009</a></td>`+
				`<td>Draft - M-Measure framework</td><td>Available</td>`+
				`<td>Example Systems GmbH</td><td>Draft</td></tr></table></body></html>`)
		},
		"/ngppapp/ContributionPortlet.aspx": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Has("MeetingID") {
				// tdoc list flow (ASP.NET postback) stays on its error path.
				http.Error(w, "list flow not stubbed", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, portletResultHTML)
		},
		"/ngppapp/ContributionCreation.aspx": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			if r.Method == http.MethodPost {
				// Result form: parsed by tdoc create/edit for the new IDs.
				fmt.Fprint(w, `<html><body><form action="ContributionCreation.aspx" method="post">`+
					`<input type="hidden" name="hidContributionId" value="339450"/>`+
					`<input type="hidden" name="hidUID" value="STQ(26)082029"/>`+
					`</form></body></html>`)
				return
			}
			// GET serves both consumers: the docbox viewer link
			// (etsi_documents_url/download) and the ASPX edit-view form
			// (tdoc create/edit/show; hidFkMeeting drives the permission gate).
			uploadRow := ""
			if stubPortalUploaded {
				uploadRow = `<table><tr><td>2026-10-16 09:00 GMT</td><td>Contribution <b>Uploaded</b></td></tr></table>`
			}
			fmt.Fprint(w, `<html><body>`+
				`<a id="Tabs_TabGeneral_hlinkFile" href="https://docbox.etsi.org/docbox/tdoc-339450.pdf">file</a>`+
				uploadRow+
				`<form action="ContributionCreation.aspx" method="post">`+
				`<input type="hidden" name="hidFkMeeting" value="1"/>`+
				`<input type="hidden" name="hidddlCommitte" value="275"/>`+
				`<input type="hidden" name="hidContributionId" value="339450"/>`+
				`<input type="hidden" name="hidUID" value="STQ(26)082029"/>`+
				`<input type="hidden" name="hidTitle" value="Existing Title"/>`+
				`<input type="hidden" name="hidSource" value="Acme"/>`+
				`<input type="hidden" name="hidStatusValue" value="Noted"/>`+
				`<select name="hidddlMainContact"><option selected="selected" value="env-person - Test Org">env-person - Test Org</option><option value="flag-person - Some Org">flag-person - Some Org</option></select>`+
				`</form></body></html>`)
		},
		"/docbox/tdoc-339450.pdf": func(w http.ResponseWriter, r *http.Request) {
			docboxBody := "%PDF-1.4 fake tdoc bytes"
			// The published object's identity, which moves when the portal takes an
			// upload: the upload check reads it with a HEAD (bd etsi-0ql). The size
			// stays the body's own, so a GET is not truncated.
			etag := `"1"`
			if stubPortalUploaded {
				etag = `"2"`
			}
			w.Header().Set("Last-Modified", "Fri, 16 Oct 2026 08:32:14 GMT")
			w.Header().Set("ETag", etag)
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("Content-Disposition", `attachment; filename="STQ-26-082029.pdf"`)
			fmt.Fprint(w, docboxBody)
		},
	}}}

	srv := httptest.NewServer(d.portal)
	t.Cleanup(srv.Close)
	srvURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parsing test server URL: %v", err)
	}

	d.deps = Deps{
		NewClient: func() (*portal.Client, error) {
			d.newClientCalls++
			if d.newClientErr != nil {
				return nil, d.newClientErr
			}
			pc, err := portal.NewClient("mcp-test")
			if err != nil {
				return nil, err
			}
			pc.AuthClient().HTTP.Transport = &rewriteTransport{target: srvURL, parent: http.DefaultTransport}
			return pc, nil
		},
		EnsureSession: func(*portal.Client) error {
			d.ensureCalls++
			return d.ensureErr
		},
		ResolveIdentity: func(flagSource, flagContact string) (string, string, error) {
			if d.resolveIdentityErr != nil {
				return "", "", d.resolveIdentityErr
			}
			if flagSource == "" {
				flagSource = "env-org"
			}
			if flagContact == "" {
				flagContact = "env-person - Test Org"
			}
			return flagSource, flagContact, nil
		},
		CacheRoot: func() (string, error) {
			return filepath.Join(t.TempDir(), "cache"), nil
		},
	}
	return d
}

// registry builds the full tool registry against the stub deps.
func (d *stubDeps) registry() []Tool { return Tools(d.deps) }

// toolByName finds a tool in the registry by name.
func toolByName(t *testing.T, tools []Tool, name string) Tool {
	t.Helper()
	for _, tl := range tools {
		if tl.Name == name {
			return tl
		}
	}
	t.Fatalf("tool %q not found in registry", name)
	return Tool{}
}

// ---- registry shape ---------------------------------------------------------

// knownTools lists the tools that must exist. Deliberately an existence check,
// not an exhaustive one: new tools may be added to the registry without
// breaking this suite (their behavior gets its own tests).
var knownTools = []string{
	"etsi_committees",
	"etsi_meetings_list",
	"etsi_meeting_get",
	"etsi_meeting_find",
	"etsi_tdoc_list",
	"etsi_tdoc_get",
	"etsi_documents_search",
	"etsi_auth_status",
	"etsi_whoami",
	"etsi_registration_status",
	"etsi_registration_signup",
	"etsi_registration_cancel",
	"etsi_permissions",
	"etsi_documents_url",
	"etsi_documents_download",
	"etsi_meeting_roles",
	"etsi_tdoc_create",
	"etsi_tdoc_edit",
	"etsi_tdoc_upload",
	"etsi_tdoc_revise",
	"etsi_tdoc_show",
	"etsi_workitems",
	"etsi_workitem_show",
	"etsi_standards_search",
	"etsi_standards_bodies",
	"etsi_workitem_draft",
	"etsi_register_list",
}

func TestKnownToolsPresent(t *testing.T) {
	tools := newStubDeps(t).registry()
	for _, name := range knownTools {
		toolByName(t, tools, name)
	}
}

// TestToolRegistryShape validates every registered tool: non-empty name,
// description and handler, and a well-formed object schema — required
// properties hoisted into the schema-level sorted "required" array (never a
// "required" key inside a property), every required name backed by a declared
// property, and every property carrying a type.
func TestToolRegistryShape(t *testing.T) {
	for _, tl := range newStubDeps(t).registry() {
		if tl.Name == "" {
			t.Error("tool with empty name")
			continue
		}
		if tl.Description == "" {
			t.Errorf("tool %s: empty description", tl.Name)
		}
		if tl.Handler == nil {
			t.Errorf("tool %s: nil handler", tl.Name)
			continue
		}
		if got := tl.InputSchema["type"]; got != "object" {
			t.Errorf("tool %s: schema type = %v, want object", tl.Name, got)
		}
		props, ok := tl.InputSchema["properties"].(map[string]any)
		if !ok {
			t.Errorf("tool %s: schema properties missing or not an object", tl.Name)
			continue
		}
		for propName, p := range props {
			pm, ok := p.(map[string]any)
			if !ok {
				t.Errorf("tool %s: property %s is not an object", tl.Name, propName)
				continue
			}
			if _, has := pm["required"]; has {
				t.Errorf("tool %s: property %s keeps a nested required key; obj() must hoist it", tl.Name, propName)
			}
			if _, has := pm["type"]; !has {
				t.Errorf("tool %s: property %s has no type", tl.Name, propName)
			}
		}
		if reqAny, has := tl.InputSchema["required"]; has {
			req, ok := reqAny.([]string)
			if !ok {
				t.Errorf("tool %s: schema required is %T, want []string", tl.Name, reqAny)
				continue
			}
			if !sort.StringsAreSorted(req) {
				t.Errorf("tool %s: schema required %v is not sorted", tl.Name, req)
			}
			for _, name := range req {
				if _, ok := props[name]; !ok {
					t.Errorf("tool %s: required entry %q has no property", tl.Name, name)
				}
			}
		}
	}
}

// ---- auth gating ------------------------------------------------------------

// TestPublicToolsDoNotEnsureSession: portal endpoints that need no login must
// pass auth=false to withClient — EnsureSession must never run. etsi_committees
// is fully offline and must not construct a client at all.
func TestPublicToolsDoNotEnsureSession(t *testing.T) {
	tests := []struct {
		name      string
		args      string
		wantError bool // committees/list/get succeed; tdoc stubs return 404
	}{
		{"etsi_committees", `{}`, false},
		{"etsi_meetings_list", `{"tc":"STQ"}`, false},
		{"etsi_meeting_get", `{"tc":"STQ","meeting_id":82821}`, true}, // GetMeetings stub returns [] → not found
		{"etsi_meeting_find", `{"tc":"STQ","query":"STQ#82"}`, true},  // stub list is empty → no match (and it must need no session to say so)
		{"etsi_tdoc_list", `{"meeting_id":1}`, false},
		{"etsi_tdoc_get", `{"uid":"S4-260123"}`, true}, // stub row is STQ(26)082029 → UID mismatch
		{"etsi_documents_search", `{"query":"title","committees":["STQ"]}`, false},
		{"etsi_workitem_show", `{"wki_id":"78260"}`, false},   // report page is public: no session needed
		{"etsi_standards_search", `{"query":"eCall"}`, false}, // public standards catalogue
		{"etsi_standards_bodies", `{}`, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newStubDeps(t)
			tool := toolByName(t, d.registry(), tc.name)
			_, err := tool.Handler(json.RawMessage(tc.args))
			if gotErr := err != nil; gotErr != tc.wantError {
				t.Fatalf("handler error = %v, want error: %v", err, tc.wantError)
			}
			if d.ensureCalls != 0 {
				t.Errorf("EnsureSession ran %d time(s) for public tool; want 0", d.ensureCalls)
			}
			if tc.name == "etsi_committees" && d.newClientCalls != 0 {
				t.Errorf("etsi_committees built %d portal client(s); want 0 (offline registry)", d.newClientCalls)
			}
		})
	}
}

// TestAuthToolsEnsureSessionThenSucceed: login-required tools must invoke
// EnsureSession exactly once per call (before the portal call) and return
// their documented JSON results against the stub portal.
func TestAuthToolsEnsureSessionThenSucceed(t *testing.T) {
	const viewerURL = `"url":"https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=339450"`
	tests := []struct {
		name       string
		args       string
		wantSubstr string
		chdir      bool // chdir to a temp dir first (tools writing default-path files)
		// setup, if set, is called before the handler. The returned string
		// replaces args (use it to materialise temp files referenced by args).
		setup func(t *testing.T) string
	}{
		{"etsi_auth_status", `{}`, `"logged_in":true`, false, nil},
		{"etsi_whoami", `null`, `"PersonID":7`, false, nil},
		{"etsi_registration_status", `{"meeting_id":1}`, `"Registered":true`, false, nil},
		{"etsi_registration_signup", `{"meeting_id":1}`, `"registered":true`, false, nil},
		{"etsi_registration_cancel", `{"meeting_id":1}`, `"cancelled":true`, false, nil},
		{"etsi_permissions", `{}`, `"CREATE_MEETING"`, false, nil},
		{"etsi_meeting_roles", `{"meeting_id":1}`, `"Name":"Delegate"`, false, nil},
		{"etsi_register_list", `{"meeting_id":12345}`, `"Firstname":"Alex"`, false, nil},
		{"etsi_register_list", `{"meeting_id":12345,"presence":"online"}`, `"Firstname":"Alex"`, false, nil},
		{"etsi_register_list", `{"meeting_id":12345,"presence":"f2f"}`, `"Firstname":"Bea"`, false, nil},
		{"etsi_workitems", `{"tc":"STQ"}`, `"DEG/STQ-0001"`, false, nil},
		{"etsi_documents_url", `{"uid":"339450"}`, viewerURL, false, nil},
		{"etsi_documents_url", `{"uid":"STQ(26)082029"}`, viewerURL, false, nil},
		{"etsi_documents_download", `{"uid":"STQ(26)082029"}`, jsonPathSubstr("meetings", "1", "STQ(26)082029.pdf"), true, nil},
		{"etsi_tdoc_create", `{"meeting_id":1,"tbid":275,"type":7,"title":"My Draft"}`, `"contribution_id":339450`, false, nil},
		// additional_contact is a passthrough (no resolver); the resolver
		// paths are tested in the portal package. Harness only verifies
		// the schema accepts the new arg and the value flows through.
		{"etsi_tdoc_create", `{"meeting_id":1,"tbid":275,"type":7,"title":"My Draft","additional_contact":"Alexander Samplemark, Jan Sample"}`, `"contribution_id":339450`, false, nil},
		{"etsi_tdoc_edit", `{"contribution_id":339450,"title":"New"}`, `"updated":true`, false, nil},
		{"etsi_tdoc_show", `{"contribution_id":339450}`, `"uid":"STQ(26)082029"`, false, nil},
		{"etsi_tdoc_upload", `{}`, `"uploaded":true`, false, func(t *testing.T) string {
			path := filepath.Join(t.TempDir(), "report.docx")
			if err := os.WriteFile(path, []byte("hi"), 0o600); err != nil {
				t.Fatal(err)
			}
			return fmt.Sprintf(`{"contribution_id":339450,"file_path":%q}`, path)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name+" "+tc.args, func(t *testing.T) {
			if tc.chdir {
				t.Chdir(t.TempDir())
			}
			d := newStubDeps(t)
			tool := toolByName(t, d.registry(), tc.name)
			args := tc.args
			if tc.setup != nil {
				args = tc.setup(t)
			}
			out, err := tool.Handler(json.RawMessage(args))
			if err != nil {
				t.Fatalf("handler: %v", err)
			}
			if !strings.Contains(out, tc.wantSubstr) {
				t.Errorf("output %q does not contain %q", out, tc.wantSubstr)
			}
			if d.ensureCalls != 1 {
				t.Errorf("EnsureSession calls = %d, want 1", d.ensureCalls)
			}
			if d.newClientCalls != 1 {
				t.Errorf("NewClient calls = %d, want 1", d.newClientCalls)
			}
		})
	}
}

// TestEnsureSessionFailureBlocksTool: when EnsureSession fails on an auth
// tool, the handler must fail before any portal call is made.
func TestEnsureSessionFailureBlocksTool(t *testing.T) {
	d := newStubDeps(t)
	d.ensureErr = fmt.Errorf("no credentials")
	tool := toolByName(t, d.registry(), "etsi_whoami")
	_, err := tool.Handler(json.RawMessage(`{}`))
	if err == nil || !strings.Contains(err.Error(), "session") {
		t.Fatalf("expected session error, got %v", err)
	}
}

// TestNewClientFailureIsToolError: client construction failures surface as
// handler errors mentioning the construction step.
func TestNewClientFailureIsToolError(t *testing.T) {
	d := newStubDeps(t)
	d.newClientErr = fmt.Errorf("boom")
	tool := toolByName(t, d.registry(), "etsi_meetings_list")
	_, err := tool.Handler(json.RawMessage(`{"tc":"STQ"}`))
	if err == nil || !strings.Contains(err.Error(), "creating portal client") {
		t.Fatalf("expected client-construction error, got %v", err)
	}
}

// ---- handler error paths ----------------------------------------------------

// TestHandlerErrorPaths exercises argument and portal failure paths through
// the real handlers. wantSubstr "" asserts only that the handler fails.
func TestHandlerErrorPaths(t *testing.T) {
	tests := []struct {
		name       string
		tool       string
		args       string
		wantSubstr string
	}{
		{"meetings_list malformed JSON", "etsi_meetings_list", `{"tc":`, "invalid arguments"},
		{"meetings_list wrong type", "etsi_meetings_list", `{"tc":123}`, "invalid arguments"},
		{"meetings_list null args (no tc)", "etsi_meetings_list", `null`, "empty TC specifier"},
		{"meetings_list unknown tc", "etsi_meetings_list", `{"tc":"NOPE"}`, "unknown TC"},
		{"meeting_get unknown tc", "etsi_meeting_get", `{"tc":"NOPE","meeting_id":1}`, "unknown TC"},
		{"tdoc_list unknown meeting id", "etsi_tdoc_list", `{"meeting_id":999999}`, "HTTP 404"},
		{"tdoc_get empty uid", "etsi_tdoc_get", `{"uid":""}`, "not found"},
		{"tdoc_get null args", "etsi_tdoc_get", `null`, "not found"},
		{"register_list missing meeting_id", "etsi_register_list", `{}`, "meeting_id is required"},
		{"register_list bad presence", "etsi_register_list", `{"meeting_id":12345,"presence":"car"}`, "unknown presence"},
		{"register_list wrong type", "etsi_register_list", `{"meeting_id":"x"}`, "invalid arguments"},
		{"documents_url empty uid", "etsi_documents_url", `null`, "uid is required"},
		{"documents_url unresolvable uid", "etsi_documents_url", `{"uid":"STQ(26)999999"}`, "not found"},
		{"documents_download empty uid", "etsi_documents_download", `null`, "uid is required"},
		{"documents_download unresolvable uid", "etsi_documents_download", `{"uid":"STQ(26)999999"}`, "not found"},
		{"tdoc_create null args", "etsi_tdoc_create", `null`, "meeting_id is required"},
		{"tdoc_create missing title", "etsi_tdoc_create", `{"meeting_id":1,"tbid":275,"type":7}`, "title is required"},
		{"tdoc_create type out of range", "etsi_tdoc_create", `{"meeting_id":1,"tbid":275,"type":11,"title":"T"}`, "type must be 1-10"},
		{"tdoc_edit null args", "etsi_tdoc_edit", `null`, "contribution_id is required"},
		{"tdoc_edit no fields", "etsi_tdoc_edit", `{"contribution_id":339450}`, "at least one field"},
		{"tdoc_upload null args", "etsi_tdoc_upload", `null`, "contribution_id is required"},
		{"tdoc_upload missing file", "etsi_tdoc_upload", `{"contribution_id":339450,"file_path":"no-such-dir/nope.docx"}`, "opening file"},
		{"tdoc_show null args", "etsi_tdoc_show", `null`, "contribution_id is required"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newStubDeps(t)
			tool := toolByName(t, d.registry(), tc.tool)
			_, err := tool.Handler(json.RawMessage(tc.args))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantSubstr)
			}
			if tc.wantSubstr != "" && !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Fatalf("expected error containing %q, got %q", tc.wantSubstr, err)
			}
		})
	}
}

// TestTDocGetIncludesDownloadURL: etsi_tdoc_get output embeds the scraped
// metadata plus a download_url derived from the resolved numeric ID.
func TestTDocGetIncludesDownloadURL(t *testing.T) {
	d := newStubDeps(t)
	tool := toolByName(t, d.registry(), "etsi_tdoc_get")
	out, err := tool.Handler(json.RawMessage(`{"uid":"STQ(26)082029"}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	for _, want := range []string{
		`"uid":"STQ(26)082029"`,
		`"numeric_id":"339450"`,
		`"download_url":"https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=339450"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q missing %q", out, want)
		}
	}
}

// TestDocumentsDownloadExplicitOutput: an explicit output path is honoured
// and the file content on disk matches the downloaded bytes.
func TestDocumentsDownloadExplicitOutput(t *testing.T) {
	d := newStubDeps(t)
	outPath := filepath.Join(t.TempDir(), "custom-name.pdf")
	tool := toolByName(t, d.registry(), "etsi_documents_download")
	out, err := tool.Handler(json.RawMessage(fmt.Sprintf(`{"uid":"339450","output":%q}`, outPath)))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	for _, want := range []string{
		fmt.Sprintf(`"file_path":%q`, outPath),
		`"uid":"339450"`,
		`"file_size":24`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q missing %q", out, want)
		}
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("reading downloaded file: %v", err)
	}
	if want := "%PDF-1.4 fake tdoc bytes"; string(data) != want {
		t.Errorf("file content = %q, want %q", data, want)
	}
}

// TestDocumentsDownloadWriteFailure: a non-writable output path surfaces as
// a handler error mentioning the write.
func TestDocumentsDownloadWriteFailure(t *testing.T) {
	d := newStubDeps(t)
	badPath := filepath.Join(t.TempDir(), "missing-dir", "x.pdf")
	tool := toolByName(t, d.registry(), "etsi_documents_download")
	_, err := tool.Handler(json.RawMessage(fmt.Sprintf(`{"uid":"339450","output":%q}`, badPath)))
	if err == nil || !strings.Contains(err.Error(), "writing") {
		t.Fatalf("expected write error, got %v", err)
	}
}

// TestMeetingGetNotFound: GetMeetings succeeding with no matching meeting is
// a handler error, not a silent success.
func TestMeetingGetNotFound(t *testing.T) {
	d := newStubDeps(t)
	tool := toolByName(t, d.registry(), "etsi_meeting_get")
	_, err := tool.Handler(json.RawMessage(`{"tc":"STQ","meeting_id":82821}`))
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected not-found error, got %v", err)
	}
}

// TestPortalHTTPFailureIsToolError: a failing portal endpoint surfaces as a
// handler error for a public tool.
func TestPortalHTTPFailureIsToolError(t *testing.T) {
	d := newStubDeps(t)
	d.portal.handlers[meetingsSvc+"/GetMeetings"] = func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "portal down", http.StatusInternalServerError)
	}
	tool := toolByName(t, d.registry(), "etsi_meetings_list")
	_, err := tool.Handler(json.RawMessage(`{"tc":"STQ"}`))
	if err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("expected HTTP 500 error, got %v", err)
	}
}

// ---- etsi-cxy regression ----------------------------------------------------

// TestMeetingsListSendsTopLevelTbids regression-tests etsi-cxy: the handler
// must resolve tc to top-level TBIDs only and let the server expand
// sub-committees via IncludeChildTbs. Pre-expanding client-side (STQ →
// [275, 634]) alongside IncludeChildTbs double-expanded sub-committees and
// relied on the stale offline registry.
func TestMeetingsListSendsTopLevelTbids(t *testing.T) {
	tests := []struct {
		name         string
		args         string
		wantTbs      []int
		wantChildren bool
	}{
		{
			name:         "recursive true sends parent only with server-side expansion",
			args:         `{"tc":"STQ","recursive":true}`,
			wantTbs:      []int{275},
			wantChildren: true,
		},
		{
			name:         "recursive false sends parent only without expansion",
			args:         `{"tc":"STQ","recursive":false}`,
			wantTbs:      []int{275},
			wantChildren: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newStubDeps(t)
			var capTbs []int
			var capChildren bool
			d.portal.handlers[meetingsSvc+"/GetMeetings"] = func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Input struct {
						Tbs             []int `json:"Tbs"`
						IncludeChildTbs bool  `json:"IncludeChildTbs"`
					} `json:"getMeetingsInput"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Errorf("decoding getMeetingsInput: %v", err)
					http.Error(w, "bad request", http.StatusBadRequest)
					return
				}
				capTbs = req.Input.Tbs
				capChildren = req.Input.IncludeChildTbs
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `[]`)
			}
			tool := toolByName(t, d.registry(), "etsi_meetings_list")

			out, err := tool.Handler(json.RawMessage(tc.args))
			if err != nil {
				t.Fatalf("handler: %v", err)
			}
			if out != "null" {
				t.Fatalf("handler output = %q, want %q (nil slice for zero meetings)", out, "null")
			}
			if !reflect.DeepEqual(capTbs, tc.wantTbs) {
				t.Errorf("request Tbs = %v, want %v (client-side pre-expansion must not happen)", capTbs, tc.wantTbs)
			}
			if capChildren != tc.wantChildren {
				t.Errorf("request IncludeChildTbs = %v, want %v", capChildren, tc.wantChildren)
			}
		})
	}
}

// ---- tool errors over the wire ----------------------------------------------

// TestToolErrorIsResultNotRPCError: over tools/call, a failing handler must
// produce an isError result, not a JSON-RPC error (per internal/mcp contract).
func TestToolErrorIsResultNotRPCError(t *testing.T) {
	d := newStubDeps(t)
	resps := runRPC(t, d.registry(),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"etsi_meetings_list","arguments":{"tc":"NOPE"}}}`)
	r := mustJSON(t, resps[1])
	res := r["result"].(map[string]interface{})
	if res["isError"] != true {
		t.Fatalf("expected isError true, got %v", res)
	}
	if _, has := r["error"]; has {
		t.Fatal("tool failure must not surface as a JSON-RPC error")
	}
}

// ---- tdoc management tools --------------------------------------------------

// TestTDocCreateSendsResolvedIdentity: source/contact must flow through the
// injected identity resolver (config.ResolveTDocIdentity in production) —
// resolver defaults when omitted, explicit arguments win.
func TestTDocCreateSendsResolvedIdentity(t *testing.T) {
	const resultForm = `<html><body><form action="ContributionCreation.aspx" method="post">` +
		`<input type="hidden" name="hidContributionId" value="339450"/>` +
		`<input type="hidden" name="hidUID" value="STQ(26)082029"/>` +
		`</form></body></html>`
	const editForm = `<html><body><form action="ContributionCreation.aspx" method="post">` +
		`<input type="hidden" name="hidFkMeeting" value="1"/>` +
		`<input type="hidden" name="hidddlCommitte" value="275"/>` +
		`</form></body></html>`

	for _, tc := range []struct {
		name        string
		args        string
		wantSource  string
		wantContact string
	}{
		{"flag default flows through", `{"meeting_id":1,"tbid":275,"type":7,"title":"T"}`, "env-org", "env-person - Test Org"},
		{"explicit args win", `{"meeting_id":1,"tbid":275,"type":7,"title":"T","source":"flag-org","contact":"env-person - Some Org"}`, "flag-org", "env-person - Some Org"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newStubDeps(t)
			var gotSource, gotContact string
			d.portal.handlers["/ngppapp/ContributionCreation.aspx"] = func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				if r.Method == http.MethodPost {
					if err := r.ParseForm(); err != nil {
						t.Errorf("ParseForm: %v", err)
					}
					gotSource = r.PostForm.Get("hidSource")
					gotContact = r.PostForm.Get("hidddlMainContact")
					fmt.Fprint(w, resultForm)
					return
				}
				fmt.Fprint(w, editForm)
			}
			tool := toolByName(t, d.registry(), "etsi_tdoc_create")
			out, err := tool.Handler(json.RawMessage(tc.args))
			if err != nil {
				t.Fatalf("handler: %v", err)
			}
			if !strings.Contains(out, `"contribution_id":339450`) {
				t.Errorf("output %q lacks contribution_id", out)
			}
			if gotSource != tc.wantSource {
				t.Errorf("submitted hidSource = %q, want %q", gotSource, tc.wantSource)
			}
			if gotContact != tc.wantContact {
				t.Errorf("submitted hidddlMainContact = %q, want %q", gotContact, tc.wantContact)
			}
		})
	}
}

// TestMeetingFindReturnsMatches: the tool hands the portal's matches through as JSON, so
// an agent sees every candidate rather than one guessed answer. (That the tool needs no
// session is asserted in TestPublicToolsDoNotEnsureSession.)
func TestMeetingFindReturnsMatches(t *testing.T) {
	d := newStubDeps(t)
	d.portal.handlers[meetingsSvc+"/GetMeetings"] = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"Id":82821,"TBId":275,"TB":"STQ","Title":"STQ#82-Plenary","MeetingPeriod":"ENDED"},`+
			`{"Id":82986,"TBId":634,"TB":"STQ MOBILE","Title":"STQMOBILE#82","MeetingPeriod":"ENDED"}]`)
	}
	out, err := toolByName(t, d.registry(), "etsi_meeting_find").Handler(
		json.RawMessage(`{"tc":"STQ","query":"STQ#82","recursive":true}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	for _, want := range []string{`"Id":82821`, `"Id":82986`} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q lacks %s (both matches must survive)", out, want)
		}
	}
}

// TestTDocReviseLandsOnTheChildRevision: the revise flow is two GETs (the edit
// view, then the view the page's own Revise() builds) plus the ordinary save, and
// the tool must report the CHILD. It carries its own handler instead of the shared
// stub: that one answers a save with the contribution's own id, which is exactly a
// refused revise, and this tool must never accept that.
func TestTDocReviseLandsOnTheChildRevision(t *testing.T) {
	const editForm = `<html><body><form action="ContributionCreation.aspx" method="post">` +
		`<input type="hidden" name="hidUID" value="STQ(26)083013"/>` +
		`<input type="hidden" name="hidContributionId" value="345607"/>` +
		`<input type="hidden" name="hidSource" value="HEAD acoustics GmbH"/>` +
		`</form></body></html>`
	const reviseForm = `<html><head><title>Revising : STQ(26)083013</title></head><body>` +
		`<form action="ContributionCreation.aspx" method="post">` +
		`<input type="hidden" name="hidUID" value="STQ(26)083013"/>` +
		`<input type="hidden" name="hidContributionId" value="345607"/>` +
		`</form></body></html>`
	const resultForm = `<html><body><form action="ContributionCreation.aspx" method="post">` +
		`<input type="hidden" name="hidUID" value="STQ(26)083013r1"/>` +
		`<input type="hidden" name="hidContributionId" value="345922"/>` +
		`</form></body></html>`

	d := newStubDeps(t)
	var sawSaveTrigger bool
	d.portal.handlers["/ngppapp/ContributionCreation.aspx"] = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch {
		case r.Method == http.MethodPost:
			if err := r.ParseForm(); err != nil {
				t.Errorf("ParseForm: %v", err)
			}
			sawSaveTrigger = r.PostForm.Has("hidSaveButton")
			fmt.Fprint(w, resultForm)
		case r.URL.Query().Get("revise") == "true":
			fmt.Fprint(w, reviseForm)
		default:
			fmt.Fprint(w, editForm)
		}
	}

	out, err := toolByName(t, d.registry(), "etsi_tdoc_revise").Handler(json.RawMessage(`{"contribution_id":345607}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	for _, want := range []string{`"uid":"STQ(26)083013r1"`, `"contribution_id":345922`, `"previous_uid":"STQ(26)083013"`} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q lacks %s", out, want)
		}
	}
	if !sawSaveTrigger {
		t.Error("the save must post hidSaveButton, the page's own save trigger")
	}
	// The ended-meeting advisory rides in the result: the MCP surface has no stderr, so
	// this is the only place an agent can see it. The stub's meeting list is empty, so the
	// age is unknown here — which must still be said rather than guessed.
	if !strings.Contains(out, `"warning":"could not determine`) {
		t.Errorf("output %q should carry the ended-meeting advisory", out)
	}
	if d.ensureCalls != 1 || d.newClientCalls != 1 {
		t.Errorf("EnsureSession=%d NewClient=%d, want 1 and 1", d.ensureCalls, d.newClientCalls)
	}
}

// TestTDocCreateIdentityErrorPropagates: an unresolved identity is a handler
// error with the resolver's message (same wording as the CLI), and no form
// POST is attempted.
func TestTDocCreateIdentityErrorPropagates(t *testing.T) {
	d := newStubDeps(t)
	d.resolveIdentityErr = fmt.Errorf(`no source organisation: pass --source, set ETSI_SOURCE, or add "source" to config.json`)
	posts := 0
	d.portal.handlers["/ngppapp/ContributionCreation.aspx"] = func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts++
		}
	}
	tool := toolByName(t, d.registry(), "etsi_tdoc_create")
	_, err := tool.Handler(json.RawMessage(`{"meeting_id":1,"tbid":275,"type":7,"title":"T"}`))
	if err == nil || !strings.Contains(err.Error(), "no source organisation") {
		t.Fatalf("expected identity error, got %v", err)
	}
	if posts != 0 {
		t.Errorf("form POSTs = %d, want 0 (no mutation without an identity)", posts)
	}
}

// TestTDocUploadSendsFileAsMultipart: the MCP upload runs the same staged chain
// as the CLI - the bytes go to RadAsyncUpload's handler under its own parts, and
// the submit carries the staged file's identity with no file part at all.
func TestTDocUploadSendsFileAsMultipart(t *testing.T) {
	d := newStubDeps(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "report.docx")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	var gotFilename, gotSelected, gotPrimaryKeys, gotClientState string
	var stagedBytes int
	var submitHasFile bool
	d.portal.handlers["/ngppapp/Telerik.Web.UI.WebResource.axd"] = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("ParseMultipartForm: %v", err)
		} else {
			gotFilename = r.FormValue("fileName")
			if fh, ok := r.MultipartForm.File["file"]; ok && len(fh) > 0 {
				stagedBytes = int(fh[0].Size)
			}
		}
		fmt.Fprint(w, rauStageReply)
	}
	d.portal.handlers["/ngppapp/ContributionUpload.aspx"] = func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet:
			gotSelected = r.URL.Query().Get("selected")
			gotPrimaryKeys = r.URL.Query().Get("primarykeys")
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, uploadPageHTML())
		case strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data"):
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("ParseMultipartForm: %v", err)
			} else {
				gotClientState = r.PostForm.Get("RadUploadContribution_ClientState")
				submitHasFile = len(r.MultipartForm.File) > 0
			}
			// The portal records the write on the contribution page.
			stubPortalUploaded = true
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, uploadPageHTML())
		default:
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprint(w, "1|#||4|0|hiddenField|__VIEWSTATE|refreshed-vs|0|hiddenField|__EVENTVALIDATION|refreshed-ev|")
		}
	}

	tool := toolByName(t, d.registry(), "etsi_tdoc_upload")
	out, err := tool.Handler(json.RawMessage(fmt.Sprintf(`{"contribution_id":339450,"file_path":%q}`, path)))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if !strings.Contains(out, `"uploaded":true`) || !strings.Contains(out, `"filename":"report.docx"`) {
		t.Errorf("output = %q, want uploaded:true and filename report.docx", out)
	}
	// The upload page binds its contribution from the query string; without
	// selected/primarykeys the server renders its "No contribution Id found"
	// page with no upload control and the file can never attach.
	if gotSelected != "339450" || gotPrimaryKeys != "339450" {
		t.Errorf("upload page query selected=%q primarykeys=%q, want both 339450", gotSelected, gotPrimaryKeys)
	}
	if gotFilename != "report.docx" {
		t.Errorf("staging fileName = %q, want report.docx", gotFilename)
	}
	if stagedBytes != len("hello") {
		t.Errorf("staged bytes = %d, want %d", stagedBytes, len("hello"))
	}
	if !strings.Contains(gotClientState, "mcp-stub-token") {
		t.Errorf("submit client state = %q, want the staging token in it", gotClientState)
	}
	if submitHasFile {
		t.Error("the submit carries a file part; the bytes belong to the staging request alone")
	}
	if d.ensureCalls != 1 {
		t.Errorf("EnsureSession calls = %d, want 1", d.ensureCalls)
	}
}

// TestTDocShowCuratedSubsetOnly: show returns the curated snake_case subset
// (portal.TDocMetadataFields), not raw ASP.NET field names or "0" placeholders.
func TestTDocShowCuratedSubsetOnly(t *testing.T) {
	d := newStubDeps(t)
	tool := toolByName(t, d.registry(), "etsi_tdoc_show")
	out, err := tool.Handler(json.RawMessage(`{"contribution_id":339450}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	meta := mustJSON(t, out)
	var keys []string
	for k := range meta {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"contribution_id", "source", "status", "title", "uid"}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("keys = %v, want %v", keys, want)
	}
	if meta["uid"] != "STQ(26)082029" || meta["title"] != "Existing Title" {
		t.Errorf("meta = %v", meta)
	}
}

func TestDocumentsSearchReturnsTaggedHits(t *testing.T) {
	d := newStubDeps(t)
	tool := toolByName(t, d.registry(), "etsi_documents_search")
	out, err := tool.Handler(json.RawMessage(`{"query":"contribution","committees":["STQ","275"]}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	var got struct {
		Query      string `json:"query"`
		Committees []string
		Count      int
		Truncated  bool
		Results    []map[string]any
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	// "STQ" and its TBID 275 are the same body: one request, one scope.
	if got.Query != "contribution" || len(got.Committees) != 1 || got.Committees[0] != "STQ" {
		t.Fatalf("query/committees = %q/%v", got.Query, got.Committees)
	}
	if got.Count != 1 || len(got.Results) != 1 || got.Truncated {
		t.Fatalf("count=%d results=%d truncated=%v", got.Count, len(got.Results), got.Truncated)
	}
	hit := got.Results[0]
	if hit["uid"] != "STQ(26)082029" || hit["numeric_id"] != "339450" || hit["committee"] != "STQ" {
		t.Fatalf("hit = %v", hit)
	}
	if hit["url"] != "https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=339450" {
		t.Fatalf("url = %v", hit["url"])
	}
}

func TestDocumentsSearchRejectsBadArguments(t *testing.T) {
	d := newStubDeps(t)
	tool := toolByName(t, d.registry(), "etsi_documents_search")
	for _, args := range []string{`{"query":"  "}`, `{"query":"x","committees":["NOSUCH"]}`, `not json`} {
		if _, err := tool.Handler(json.RawMessage(args)); err == nil {
			t.Errorf("args %s: want an error", args)
		}
	}
}

func TestStandardsSearchResolvesBodyAndTruncates(t *testing.T) {
	d := newStubDeps(t)
	tool := toolByName(t, d.registry(), "etsi_standards_search")
	out, err := tool.Handler(json.RawMessage(`{"query":"eCall","tb":"MSG","type":"ts","status":["published"],"limit":0}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	var got struct {
		Total     int              `json:"total"`
		Specs     []map[string]any `json:"specs"`
		Truncated bool             `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if got.Total != 1 || len(got.Specs) != 1 || got.Truncated {
		t.Fatalf("total=%d specs=%d truncated=%v", got.Total, len(got.Specs), got.Truncated)
	}
	if got.Specs[0]["wki_id"] != "63498" || got.Specs[0]["status"] != "Published" || got.Specs[0]["type"] != "TS" {
		t.Fatalf("spec = %v", got.Specs[0])
	}
	if got.Specs[0]["pdf_url"] != "https://www.etsi.org/deliver/etsi_ts/103600_103699/103683/02.01.01_60/ts_103683v020101p.pdf" {
		t.Fatalf("pdf_url = %v", got.Specs[0]["pdf_url"])
	}
	for _, args := range []string{`{"query":"x","tb":"NOSUCH"}`, `{"query":"x","status":["draft"]}`, `not json`} {
		if _, err := tool.Handler(json.RawMessage(args)); err == nil {
			t.Errorf("args %s: want an error", args)
		}
	}
}

func TestStandardsBodiesFilter(t *testing.T) {
	d := newStubDeps(t)
	tool := toolByName(t, d.registry(), "etsi_standards_bodies")
	out, err := tool.Handler(json.RawMessage(`{"term":"mobile"}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if !strings.Contains(out, `"id":520`) {
		t.Fatalf("bodies = %s", out)
	}
}

func TestWorkitemDraftSavesToCacheAndKeepsExisting(t *testing.T) {
	d := newStubDeps(t)
	tool := toolByName(t, d.registry(), "etsi_workitem_draft")
	out, err := tool.Handler(json.RawMessage(`{"wki_id":"63498"}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	var res struct {
		FilePath string `json:"file_path"`
		Cached   bool   `json:"cached"`
		Bytes    int    `json:"file_size"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if d.ensureCalls != 1 || res.Cached || !strings.HasSuffix(res.FilePath, "/drafts/ts_103683v020101a.docx") {
		t.Fatalf("ensureCalls=%d res=%+v", d.ensureCalls, res)
	}
	if _, err := os.Stat(res.FilePath); err != nil {
		t.Fatalf("draft not written: %v", err)
	}
	// The stub hands out a fresh cache root per client, so the hit is proven
	// with an explicit output path: the file is there, so it is kept.
	dest := filepath.Join(t.TempDir(), "out.docx")
	_ = os.WriteFile(dest, []byte("old"), 0o644)
	out, _ = tool.Handler(json.RawMessage(`{"wki_id":"63498","output":` + strconv.Quote(dest) + `}`))
	if !strings.Contains(out, `"cached":true`) || !strings.Contains(out, `"file_size":3`) {
		t.Fatalf("existing file = %s", out)
	}
	out, _ = tool.Handler(json.RawMessage(`{"wki_id":"63498","output":` + strconv.Quote(dest) + `,"refresh":true}`))
	if !strings.Contains(out, `"cached":false`) || !strings.Contains(out, `"file_size":9`) {
		t.Fatalf("refresh = %s", out)
	}
}
