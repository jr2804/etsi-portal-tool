package portal

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// The chain stub implements the contribution page and the ManageRelatedWI
// picker as the live portal behaves for the work-item binding chain (protocol
// verified against the owner's DevTools HARs, 2026-10-14): document postbacks
// return full HTML, RadAjax postbacks (btnViewDetails/btnOK/ChangeRWI/hidDone)
// return the pipe protocol with hiddenField viewstate updates, and the popup's
// btnOK response renders the selectedWIs repeater the hidDone postback echoes.

type chainLog struct {
	mu     sync.Mutex
	events []string              // request sequence: "GET parent", "POST btnEdit", ...
	bodies map[string]url.Values // event -> captured body
}

func (l *chainLog) record(event string, r *http.Request) url.Values {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.bodies == nil {
		l.bodies = map[string]url.Values{}
	}
	if r != nil && r.Method == http.MethodPost {
		_ = r.ParseForm()
		l.bodies[event] = r.PostForm
	}
	l.events = append(l.events, event)
	return nil
}

func (l *chainLog) sequence() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.events...)
}

func (l *chainLog) body(event string) url.Values {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.bodies[event]
}

const (
	vsView   = "VS-VIEW-0001"
	vsEdit   = "VS-EDIT-0002"
	vsChange = "VS-CHANGE-0003"
	vsSave   = "VS-SAVE-0004"
	vsPopup1 = "VS-POP-0005"
	vsPopup2 = "VS-POP-0006"
	vsPopup3 = "VS-POP-0007"
	vsPopup4 = "VS-POP-0008"
)

const tabStateRendered = `{"ActiveTabIndex":0,"TabState":[true,true,true,true,true,true,true]}`
const tabStateSubmit = `{"ActiveTabIndex":0,"TabState":[true,true,true]}`

func hidden(fields map[string]string) string {
	var b strings.Builder
	b.WriteString(`<html><body><form action="./ContributionCreation.aspx?primarykeys=345630" method="post">`)
	for k, v := range fields {
		fmt.Fprintf(&b, `<input type="hidden" name="%s" value="%s" />`, html.EscapeString(k), html.EscapeString(v))
	}
	b.WriteString(`<select name="Tabs$TabGeneral$ddlCommitte"><option selected="selected" value="275">STQ</option></select>`)
	b.WriteString(`<input type="text" name="Tabs$TabGeneral$txtTitle" value="Reproduction Validation" />`)
	b.WriteString(`<input type="submit" name="btnEdit" value="Edit" />`)
	b.WriteString(`</form></body></html>`)
	return b.String()
}

func pipeResponse(panelHTML string, fields map[string]string) string {
	var b strings.Builder
	b.WriteString("1|#||4|")
	fmt.Fprintf(&b, "%d", len(panelHTML))
	b.WriteString("|updatePanel|MainPanelPanel|")
	b.WriteString(panelHTML)
	b.WriteString("||")
	for k, v := range fields {
		fmt.Fprintf(&b, "%d|hiddenField|%s|%s|", len(v), k, v)
	}
	return b.String()
}

// newWorkItemChainStub stands up the full 8-step protocol. initialSelected
// seeds the popup's selectedWIs repeater (for idempotency tests).
func newWorkItemChainStub(t *testing.T, initialSelected string) (*chainLog, *http.ServeMux) {
	t.Helper()
	log := &chainLog{}

	parentFields := func(mode string) map[string]string {
		f := map[string]string{
			"__VIEWSTATE":      vsView,
			"hidddlCommitte":   "275",
			"Tabs_ClientState": tabStateRendered,
			"hidUID":           "STQ(26)083015",
			"hidEditType":      "0",
		}
		if mode == "edit" {
			f["__VIEWSTATE"] = vsEdit
			f["hidEditType"] = "True"
			f["hidvalidateSave"] = "1"
		}
		return f
	}

	selected := initialSelected
	mux := http.NewServeMux()

	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet:
			if r.URL.Query().Get("primarykeys") == "" {
				log.record("GET create-form", r)
				fmt.Fprint(w, formHTMLWithSelects(
					map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"}, nil))
				return
			}
			log.record("GET parent", r)
			fmt.Fprint(w, hidden(parentFields("view")))
		case r.Method == http.MethodPost:
			_ = r.ParseForm()
			switch {
			case r.PostForm.Get("btnEdit") != "":
				log.record("POST btnEdit", r)
				fmt.Fprint(w, hidden(parentFields("edit")))
			case r.PostForm.Get("__EVENTTARGET") == "ChangeRWI":
				log.record("POST ChangeRWI", r)
				fmt.Fprint(w, pipeResponse(`<div id="MainPanel">refreshed</div>`, map[string]string{
					"__VIEWSTATE":   vsChange,
					"__EVENTTARGET": "",
				}))
			case r.PostForm.Has("hidSaveButton") && r.URL.Query().Get("primarykeys") != "":
				log.record("POST save", r)
				f := parentFields("view")
				f["__VIEWSTATE"] = vsSave
				fmt.Fprint(w, hidden(f))
			case r.PostForm.Has("hidSaveButton"):
				// The create save: no primarykeys in the action URL.
				log.record("POST create", r)
				fmt.Fprint(w, formHTMLWith(map[string]string{
					"hidContributionId": "339460",
					"hidUID":            "STQ(26)083001",
				}))
			default:
				log.record("POST parent-other", r)
				fmt.Fprint(w, hidden(parentFields("view")))
			}
		}
	})

	mux.HandleFunc("/ngppapp/ManageRelatedWI.aspx", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet:
			log.record("GET popup", r)
			popup := `<html><body><form action="./ManageRelatedWI.aspx?primarykeys=345630" method="post">` +
				`<input type="hidden" name="__VIEWSTATE" value="` + vsPopup1 + `" />` +
				`<input type="hidden" name="__EVENTVALIDATION" value="EV1" />` +
				`<input type="hidden" name="hidPopupEventName" value="ManageRelatedWI" />` +
				`<input type="hidden" name="hidAddButtonClick" value="0" />` +
				`<input type="hidden" name="hndWiId" value="0" />` +
				`<input type="text" name="tbFilter" value="" />` +
				`<select name="lstWI" multiple="multiple"><option value="78261">DTS/STQ-332 - Immersive</option></select>`
			if selected != "" {
				popup += `<input type="hidden" name="selectedWIs$ctl01$hndfkContribution" value="` + selected + `" />`
			}
			popup += `</form></body></html>`
			fmt.Fprint(w, popup)
		case r.Method == http.MethodPost:
			_ = r.ParseForm()
			switch r.PostForm.Get("__EVENTTARGET") {
			case "btnViewDetails":
				log.record("POST btnViewDetails", r)
				fmt.Fprint(w, pipeResponse(`<div>details</div>`, map[string]string{"__VIEWSTATE": vsPopup2}))
			case "btnOK":
				log.record("POST btnOK", r)
				selected = r.PostForm.Get("lstWI")
				fmt.Fprint(w, pipeResponse(
					`<input type="hidden" name="selectedWIs$ctl01$hndfkContribution" value="`+selected+`" />`+
						`<input type="hidden" name="hidRepeaterKeywordsCount" value="DTS/STQ-332," />`,
					map[string]string{"__VIEWSTATE": vsPopup3, "__EVENTVALIDATION": "EV2"}))
			case "hidDone":
				log.record("POST hidDone", r)
				fmt.Fprint(w, pipeResponse(`<div>done</div>`, map[string]string{"__VIEWSTATE": vsPopup4}))
			default:
				if strings.Contains(r.PostForm.Encode(), "LinkButton1.x") {
					log.record("POST delete", r)
					selected = ""
					fmt.Fprint(w, pipeResponse(`<div>deleted</div>`, map[string]string{"__VIEWSTATE": vsPopup4}))
					return
				}
				log.record("POST popup-other", r)
				fmt.Fprint(w, pipeResponse(`<div>?</div>`, map[string]string{"__VIEWSTATE": vsPopup4}))
			}
		}
	})

	return log, mux
}

// TestSetWorkItemsChain pins the full request sequence and the field-level
// contract of every postback (verified field values from the owner's HARs).
func TestSetWorkItemsChain(t *testing.T) {
	log, mux := newWorkItemChainStub(t, "")
	client := newTestPortalClient(t, mux)

	if err := client.TDocs().SetWorkItems(345630, []string{"78261"}); err != nil {
		t.Fatalf("SetWorkItems: %v", err)
	}

	want := []string{
		"GET parent", "GET popup", "POST btnEdit",
		"POST btnViewDetails", "POST btnOK",
		"POST ChangeRWI", "POST hidDone", "POST save",
	}
	if got := log.sequence(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("sequence = %v\nwant %v", got, want)
	}

	if b := log.body("POST btnEdit"); b != nil {
		if got := b.Get("btnEdit"); got != "Edit" {
			t.Errorf("btnEdit = %q, want Edit", got)
		}
		if got := b.Get("__EVENTTARGET"); got != "" {
			t.Errorf("btnEdit __EVENTTARGET = %q, want empty", got)
		}
		if got := b.Get("Tabs_ClientState"); got != tabStateSubmit {
			t.Errorf("btnEdit Tabs_ClientState = %q, want the trimmed %q", got, tabStateSubmit)
		}
	}

	if b := log.body("POST btnViewDetails"); b != nil {
		if got := b.Get("lstWI"); got != "78261" {
			t.Errorf("btnViewDetails lstWI = %q, want 78261", got)
		}
		if got := b.Get("__ASYNCPOST"); got != "true" {
			t.Errorf("btnViewDetails __ASYNCPOST = %q, want true", got)
		}
		if got := b.Get("ScriptManager1"); got != "" {
			t.Errorf("btnViewDetails ScriptManager1 = %q, want empty (popup XHRs carry none)", got)
		}
	}

	if b := log.body("POST btnOK"); b != nil {
		if got := b.Get("hndWiId"); got != "78261" {
			t.Errorf("btnOK hndWiId = %q, want 78261", got)
		}
		if got := b.Get("__VIEWSTATE"); got != vsPopup2 {
			t.Errorf("btnOK __VIEWSTATE = %q, want %q (threaded from btnViewDetails response)", got, vsPopup2)
		}
	}

	if b := log.body("POST ChangeRWI"); b != nil {
		if got := b.Get("ScriptManager1"); got != "ScriptManager1|ChangeRWI" {
			t.Errorf("ChangeRWI ScriptManager1 = %q, want ScriptManager1|ChangeRWI", got)
		}
		if got := b.Get("__VIEWSTATE"); got != vsEdit {
			t.Errorf("ChangeRWI __VIEWSTATE = %q, want %q (threaded from the btnEdit response)", got, vsEdit)
		}
		if got := b.Get("Tabs_ClientState"); got != tabStateSubmit {
			t.Errorf("ChangeRWI Tabs_ClientState = %q, want the trimmed state", got)
		}
	}

	if b := log.body("POST hidDone"); b != nil {
		if got := b.Get("selectedWIs$ctl01$hndfkContribution"); got != "78261" {
			t.Errorf("hidDone selectedWIs echo = %q, want 78261 (from the btnOK response's repeater)", got)
		}
		if got := b.Get("hidAddButtonClick"); got != "True" {
			t.Errorf("hidDone hidAddButtonClick = %q, want True", got)
		}
	}

	if b := log.body("POST save"); b != nil {
		if got := b.Get("hidSaveButton"); got != "" {
			t.Errorf("save hidSaveButton = %q, want empty value (present as the trigger)", got)
		}
		for _, k := range []string{"__ASYNCPOST", "RadAJAXControlID", "ScriptManager1", "Tabs$TabGeneral$ddlCommitte"} {
			if _, ok := b[k]; ok {
				t.Errorf("save body carries %q, want it dropped (HAR field diff)", k)
			}
		}
		if got := b.Get("__VIEWSTATE"); got != vsChange {
			t.Errorf("save __VIEWSTATE = %q, want %q (threaded from the ChangeRWI response)", got, vsChange)
		}
	}
}

// An already-correct binding sends nothing at all.
func TestSetWorkItemsIdempotent(t *testing.T) {
	log, mux := newWorkItemChainStub(t, "78261")
	client := newTestPortalClient(t, mux)

	if err := client.TDocs().SetWorkItems(345630, []string{"78261"}); err != nil {
		t.Fatalf("SetWorkItems: %v", err)
	}
	if seq := log.sequence(); len(seq) != 2 { // GET parent + GET popup only
		t.Fatalf("sequence = %v, want only the two GETs", seq)
	}
}

// Clearing: the repeater delete ImageButton post, then the same commit chain.
func TestSetWorkItemsClear(t *testing.T) {
	log, mux := newWorkItemChainStub(t, "78261")
	client := newTestPortalClient(t, mux)

	if err := client.TDocs().SetWorkItems(345630, nil); err != nil {
		t.Fatalf("SetWorkItems: %v", err)
	}
	want := []string{"GET parent", "GET popup", "POST btnEdit", "POST delete", "POST ChangeRWI", "POST hidDone", "POST save"}
	if got := log.sequence(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("sequence = %v\nwant %v", got, want)
	}
	if b := log.body("POST delete"); b != nil {
		if got := b.Get("selectedWIs$ctl01$LinkButton1.x"); got != "5" {
			t.Errorf("delete .x = %q, want 5", got)
		}
		if got := b.Get("__EVENTTARGET"); got != "" {
			t.Errorf("delete __EVENTTARGET = %q, want empty (image-button submit)", got)
		}
	}
}

func TestSubmitTabStateTrims(t *testing.T) {
	if got := submitTabState(tabStateRendered); got != tabStateSubmit {
		t.Errorf("submitTabState = %q, want %q", got, tabStateSubmit)
	}
	if got := submitTabState("garbage"); got != "garbage" {
		t.Errorf("unparseable state must pass through unchanged, got %q", got)
	}
}

func TestRadAjaxHiddenFieldsAndPipeInputs(t *testing.T) {
	pipe := pipeResponse(`<input type="hidden" name="selectedWIs$ctl01$hndfkContribution" value="78261" />`,
		map[string]string{"__VIEWSTATE": "ABC", "__EVENTTARGET": ""})
	h := radAjaxHiddenFields(pipe)
	if h["__VIEWSTATE"] != "ABC" {
		t.Errorf("__VIEWSTATE = %q, want ABC", h["__VIEWSTATE"])
	}
	in := pipeInputFields(pipe)
	if in["selectedWIs$ctl01$hndfkContribution"] != "78261" {
		t.Errorf("repeater id = %q, want 78261", in["selectedWIs$ctl01$hndfkContribution"])
	}
}
