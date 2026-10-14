package portal

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
)

// Work-item binding on a contribution, implemented from the browser's own
// request chain (owner-captured DevTools HARs, 2026-10-14; digested with
// scripts/parse_har.py, recipe on bead etsi-myb).
//
// The portal commits a related-work-item change only through this exact
// WebForms chain — a plain save with hidWorkItemIds or hidddlWIReference set
// is silently ignored (every earlier attempt died on one of these):
//
//	1. GET  parent ContributionCreation.aspx?primarykeys=<id>   (view mode)
//	2. POST parent btnEdit=Edit       -> full HTML, EDIT-mode page (new __VIEWSTATE)
//	3. GET  popup  ManageRelatedWI.aspx -> the picker's own form
//	4. XHR  popup  btnViewDetails (tbFilter, lstWI=<wki>)  -> RadAjax pipe response
//	5. XHR  popup  btnOK         (lstWI, hndWiId)          -> RadAjax pipe response
//	6. XHR  parent ChangeRWI      (edit-mode fields + RadAjax fields)
//	7. XHR  popup  hidDone        (selectedWIs echoes, hidAddButtonClick)
//	8. POST parent save           (hidSaveButton, no ajax fields)
//
// Wire facts baked in below (all verified against the captured bytes):
//   - Tabs_ClientState: the page RENDERS TabState with 7 booleans, but
//     Telerik's JS trims it to 3 before every submit; posting the rendered 7
//     makes the server's deserializer throw ("':' or '}' expected").
//   - __VIEWSTATE changes at every step; the RadAjax pipe responses carry the
//     next one as `|<len>|hiddenField|__VIEWSTATE|<value>|`.
//   - hidWorkItemIds stays EMPTY on the wire; the ids travel only in the
//     popup's own postbacks plus the server-side popup session.
//   - The final save drops the RadAjax fields and the visible committee
//     control, and carries hidSaveButton with an EMPTY value (like the create
//     save trigger).

// radAjaxHiddenRe extracts updated hidden fields from a RadAjax pipe response.
var radAjaxHiddenRe = regexp.MustCompile(`hiddenField\|([^|]+)\|([^|]*)`)

func radAjaxHiddenFields(body string) map[string]string {
	out := map[string]string{}
	for _, m := range radAjaxHiddenRe.FindAllStringSubmatch(body, -1) {
		out[m[1]] = m[2]
	}
	return out
}

var pipeInputRe = regexp.MustCompile(`(?s)<input\b[^>]*>`)
var attrNameRe = regexp.MustCompile(`(?i)\bname="([^"]*)"`)
var attrValueRe2 = regexp.MustCompile(`(?i)\bvalue="([^"]*)"`)

// pipeInputFields collects name/value pairs of <input> elements rendered in a
// RadAjax pipe response's updatePanel fragments (e.g. the selectedWIs
// repeater's hidden ids, which the hidDone postback echoes).
func pipeInputFields(body string) map[string]string {
	out := map[string]string{}
	for _, tag := range pipeInputRe.FindAllString(body, -1) {
		m := attrNameRe.FindStringSubmatch(tag)
		if m == nil {
			continue
		}
		val := ""
		if v := attrValueRe2.FindStringSubmatch(tag); v != nil {
			val = html.UnescapeString(v[1])
		}
		out[m[1]] = val
	}
	return out
}

// submitTabState rewrites the rendered RadTabStrip client state the way the
// browser's Telerik JS does before submitting: TabState trimmed to its first
// three entries. Verified against the owner's HAR: the page renders
// {"ActiveTabIndex":0,"TabState":[true×7]}, every browser postback carries
// [true,true,true]. If the rendered value cannot be parsed it is returned
// unchanged (the postback then fails loudly server-side instead of silently).
func submitTabState(rendered string) string {
	var st struct {
		ActiveTabIndex int    `json:"ActiveTabIndex"`
		TabState       []bool `json:"TabState"`
	}
	if err := json.Unmarshal([]byte(rendered), &st); err != nil || len(st.TabState) <= 3 {
		return rendered
	}
	st.TabState = st.TabState[:3]
	b, err := json.Marshal(st)
	if err != nil {
		return rendered
	}
	return string(b)
}

// radAjaxFields are the fields that turn a plain form POST into the RadAjax
// partial postback the page's own JS sends. (ScriptManager1 is a parent-page
// field only — the popup XHRs do not carry it.)
func radAjaxFields() map[string]string {
	return map[string]string{
		"__ASYNCPOST":      "true",
		"RadAJAXControlID": "RadAjaxManager1",
	}
}

// applyHidden merges a RadAjax pipe response's hidden-field updates into the
// working field set for the next postback.
func applyHidden(fields map[string]string, hidden map[string]string) {
	for k, v := range hidden {
		switch k {
		case "__VIEWSTATE", "__EVENTVALIDATION", "__LASTFOCUS", "__EVENTTARGET", "__EVENTARGUMENT":
			fields[k] = v
		}
	}
}

// formFields renders an ASPXForm into the field set a browser would post
// (hidden RawFields plus visible Fields plus the ASP.NET state tokens, which
// parseForm keeps as struct fields rather than RawFields), with the
// submit-mode Tabs_ClientState.
func formFields(form *ASPXForm) map[string]string {
	fields := map[string]string{}
	if form.ViewState != "" {
		fields["__VIEWSTATE"] = form.ViewState
	}
	if form.ViewStateGenerator != "" {
		fields["__VIEWSTATEGENERATOR"] = form.ViewStateGenerator
	}
	if form.EventValidation != "" {
		fields["__EVENTVALIDATION"] = form.EventValidation
	}
	for k, v := range form.RawFields {
		fields[k] = v
	}
	for k, v := range form.Fields {
		fields[k] = v
	}
	if v, ok := fields["Tabs_ClientState"]; ok {
		fields["Tabs_ClientState"] = submitTabState(v)
	}
	return fields
}

// SetWorkItems binds exactly the given work items (WKI ids as strings) to a
// contribution, replacing any existing binding; an empty list clears it.
// The change is committed by the browser-equivalent 8-step chain documented
// above. Idempotent: if the binding already matches, nothing is sent.
func (s *TDocService) SetWorkItems(contributionID int, wkiIDs []string) error {
	parent := fmt.Sprintf("%s/ngppapp/ContributionCreation.aspx?primarykeys=%d", BaseURL, contributionID)

	// 1. View-mode page.
	viewForm, err := s.client.Forms().FetchForm(parent)
	if err != nil {
		return fmt.Errorf("fetching contribution %d: %w", contributionID, err)
	}
	tbid := viewForm.RawFields["hidddlCommitte"]

	// 2. The work-item picker popup — fetched before entering edit mode so an
	// already-correct binding costs two GETs and mutates nothing.
	popupURL := fmt.Sprintf("%s/ngppapp/ManageRelatedWI.aspx?primarykeys=%d&WIIDs=&Creation=Creation&Tbid=%s&TbName=%s",
		BaseURL, contributionID, tbid, s.committeeName(viewForm, tbid))
	popupForm, err := s.client.Forms().FetchForm(popupURL)
	if err != nil {
		return fmt.Errorf("fetching the work-item picker: %w", err)
	}

	// Current binding = the popup's selectedWIs repeater entries.
	current := popupSelection(popupForm.RawHTML)
	wanted := map[string]bool{}
	for _, id := range wkiIDs {
		wanted[id] = true
	}
	if sameSelection(current, wanted) {
		return nil
	}

	// 3. Enter edit mode (submit button btnEdit, empty event target). The
	// browser's Telerik JS rewrites Tabs_ClientState before every submit —
	// PostForm posts the rendered value verbatim, so the override carries it.
	editExtras := map[string]string{"btnEdit": "Edit"}
	if v, ok := viewForm.RawFields["Tabs_ClientState"]; ok {
		editExtras["Tabs_ClientState"] = submitTabState(v)
	}
	editForm, err := s.client.Forms().PostForm(viewForm, editExtras, "")
	if err != nil {
		return fmt.Errorf("entering edit mode: %w", err)
	}
	if strings.Contains(editForm.RawHTML, "GeneralError") {
		return fmt.Errorf("entering edit mode: the portal returned an error page")
	}
	popupFields := formFields(popupForm)

	changed := false

	// 4. Remove selected-but-unwanted work items: the repeater's delete
	// ImageButton posts .x/.y coordinates with an empty event target.
	for id := range current {
		if wanted[id] {
			continue
		}
		body, err := s.postRadAjax(popupURL, popupFields, map[string]string{
			"selectedWIs$ctl01$LinkButton1.x": "5",
			"selectedWIs$ctl01$LinkButton1.y": "5",
		}, "")
		if err != nil {
			return fmt.Errorf("removing work item %s: %w", id, err)
		}
		applyHidden(popupFields, radAjaxHiddenFields(body))
		changed = true
	}

	// 5. Add wanted-but-unselected work items: filter, pick, add.
	for _, id := range wkiIDs {
		if current[id] {
			continue
		}
		filter := s.wiFilterPrefix(id, parseTBID(tbid))
		viewBody, err := s.postRadAjax(popupURL, popupFields, map[string]string{
			"tbFilter": filter,
			"lstWI":    id,
		}, "btnViewDetails")
		if err != nil {
			return fmt.Errorf("selecting work item %s: %w", id, err)
		}
		applyHidden(popupFields, radAjaxHiddenFields(viewBody))
		body, err := s.postRadAjax(popupURL, popupFields, map[string]string{
			"tbFilter": filter,
			"lstWI":    id,
			"hndWiId":  id,
		}, "btnOK")
		if err != nil {
			return fmt.Errorf("adding work item %s: %w", id, err)
		}
		applyHidden(popupFields, radAjaxHiddenFields(body))
		for k, v := range pipeInputFields(body) {
			if strings.Contains(k, "selectedWIs$") || k == "hidRepeaterKeywordsCount" || k == "hndWorkingTitle" {
				popupFields[k] = v
			}
		}
		// The page's JS flags that an Add happened; the hidDone postback carries it.
		popupFields["hidAddButtonClick"] = "True"
		changed = true
	}

	if !changed {
		return nil // binding already matches; nothing to commit
	}

	// 6. Parent refresh (ChangeRWI) so the page state includes the new work
	// items before the save. ScriptManager1 names the triggering control —
	// parent-page postbacks only.
	parentFields := formFields(editForm)
	changeBody, err := s.postRadAjax(parent, parentFields, map[string]string{
		"ScriptManager1": "ScriptManager1|ChangeRWI",
	}, "ChangeRWI")
	if err != nil {
		return fmt.Errorf("refreshing the contribution page: %w", err)
	}
	applyHidden(parentFields, radAjaxHiddenFields(string(changeBody)))

	// 7. Close the picker (commits the popup session); echo the wanted ids.
	doneExtras := map[string]string{}
	for _, id := range wkiIDs {
		doneExtras["selectedWIs$ctl01$hndfkContribution"] = id
	}
	if _, err := s.postRadAjax(popupURL, popupFields, doneExtras, "hidDone"); err != nil {
		return fmt.Errorf("closing the work-item picker: %w", err)
	}

	// 8. The save that persists everything (document postback).
	delete(parentFields, "ScriptManager1")
	delete(parentFields, "__ASYNCPOST")
	delete(parentFields, "RadAJAXControlID")
	delete(parentFields, "Tabs$TabGeneral$ddlCommitte")
	parentFields["hidSaveButton"] = ""

	saveForm, err := s.client.Forms().PostFormFields(parent, parentFields)
	if err != nil {
		return fmt.Errorf("saving the contribution: %w", err)
	}
	if strings.Contains(saveForm.RawHTML, "GeneralError") {
		return fmt.Errorf("saving the contribution: the portal returned an error page")
	}
	return nil
}

// postRadAjax POSTs a field set as the RadAjax partial postback the browser
// sends and returns the raw response body (the pipe protocol, text/plain) so
// the caller can thread its hidden-field updates into the next request.
func (s *TDocService) postRadAjax(pageURL string, fields, extra map[string]string, eventTarget string) (string, error) {
	return s.client.Forms().PostFormRaw(pageURL, fields, extra, eventTarget)
}

// sameSelection reports whether the current binding already equals the
// wanted one (both directions).
func sameSelection(current, wanted map[string]bool) bool {
	if len(current) != len(wanted) {
		return false
	}
	for id := range current {
		if !wanted[id] {
			return false
		}
	}
	return true
}

// popupSelection reads the currently selected work items from the picker page
// (the selectedWIs repeater's hidden hndfkContribution inputs).
func popupSelection(pageHTML string) map[string]bool {
	out := map[string]bool{}
	for k, v := range pipeInputFields(pageHTML) {
		if strings.Contains(k, "hndfkContribution") && v != "" && v != "0" {
			out[v] = true
		}
	}
	return out
}

// wiFilterPrefix derives the picker's filter text for a work item: the
// committee part of its code (DTS/STQ-332 -> "STQ-"), matching what the
// captured browser flow sent.
func (s *TDocService) wiFilterPrefix(wkiID string, tbid int) string {
	if items, err := s.client.WorkItems().ListWorkItems(tbid); err == nil {
		for _, it := range items {
			if it.WKIID == wkiID {
				code := it.Code
				if i := strings.Index(code, "/"); i >= 0 {
					prefix := strings.TrimSpace(code[i+1:])
					if j := strings.IndexAny(prefix, "0123456789"); j > 0 {
						prefix = prefix[:j]
					}
					return prefix
				}
			}
		}
	}
	return "STQ-"
}

// committeeName returns the popup URL's TbName: the committee dropdown's
// selected option text with spaces removed (that is exactly how the page JS
// builds it), falling back to the offline registry's short code.
func (s *TDocService) committeeName(form *ASPXForm, tbid string) string {
	const sel = "Tabs$TabGeneral$ddlCommitte"
	if val, ok := form.Fields[sel]; ok {
		for _, opt := range form.Selects[sel] {
			if opt.Value == val {
				return strings.ReplaceAll(opt.Text, " ", "")
			}
		}
	}
	if tb, ok := KnownCommittees[parseTBID(tbid)]; ok && len(tb.Aliases) > 0 {
		return strings.ToUpper(tb.Aliases[0])
	}
	return tbid
}

func parseTBID(s string) int {
	var id int
	if _, err := fmt.Sscanf(s, "%d", &id); err != nil {
		return 0
	}
	return id
}
