// Package portal — TDoc (contribution) management operations.
package portal

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// TDocService provides access to TDoc/contribution operations on the ETSI portal.
// These use ASP.NET WebForms (ContributionCreation.aspx, ContributionUpload.aspx)
// for create/edit/upload operations.
type TDocService struct {
	client *Client
}

// TDocs returns the TDocService for this client.
func (c *Client) TDocs() *TDocService {
	return &TDocService{client: c}
}

// ContributionType represents the type of contribution to create.
type ContributionType int

const (
	ContributionMeetingAgenda ContributionType = 1
	ContributionMeetingReport ContributionType = 2
	ContributionChangeRequest ContributionType = 4
	ContributionLSIn          ContributionType = 5
	ContributionLSOut         ContributionType = 6
	ContributionNewDraft      ContributionType = 7
	ContributionNewWI         ContributionType = 8
	ContributionOther         ContributionType = 9
	ContributionBoard         ContributionType = 10
)

// TDocCreateInput holds the fields needed to create a new TDoc/contribution.
type TDocCreateInput struct {
	MeetingID         int              // Meeting ID
	TBID              int              // Technical committee TBID
	Type              ContributionType // Contribution type
	Title             string           // Document title
	LongName          string           // Long file name (auto-generated if empty)
	Source            string           // Source organisation
	SourceType        string           // Source type
	MainContact       string           // Main contact (full label, bare name, or both; resolved against the form's options)
	ContributionFor   string           // "rbForDecision", "rbForDiscussion", "rbForInformation"
	Abstract          string           // Abstract/description
	WorkItem          string           // Work item code or id (matches hidddlWIReference)
	AdditionalContact string           // Free text for hidtxtAdditionalContactInfo
}

// TDocEditInput holds the fields that can be edited on an existing TDoc.
type TDocEditInput struct {
	ContributionID    int    // Existing contribution ID
	Title             string // New title
	Abstract          string // New abstract
	LongName          string // New long name
	Source            string // New source
	Status            string // New status value
	MainContact       string // New main contact (full label)
	WorkItem          string // New work item code or id; bound via the popup chain
	ClearWorkItems    bool   // Remove the contribution's work-item binding
	AdditionalContact string // Free text for hidtxtAdditionalContactInfo
}

// fetchCreationForm loads the ContributionCreation form of an existing
// contribution (the edit view).
func (s *TDocService) fetchCreationForm(contributionID int) (*ASPXForm, error) {
	return s.client.Forms().FetchForm(fmt.Sprintf(
		"https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=%d", contributionID))
}

// meetingIDFromForm extracts the numeric meeting FK (hidFkMeeting) from a
// ContributionCreation form. It fails closed when the field is missing or
// non-numeric: an unknown meeting must not silently skip the permission gate.
func meetingIDFromForm(f *ASPXForm, contributionID int) (int, error) {
	v := strings.TrimSpace(f.GetRawField("hidFkMeeting"))
	if v == "" {
		return 0, fmt.Errorf("cannot determine meeting for contribution %d (no hidFkMeeting field)", contributionID)
	}
	id, err := strconv.Atoi(v)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid hidFkMeeting %q for contribution %d", v, contributionID)
	}
	return id, nil
}

// tbidFromForm extracts the committee TBID (hidddlCommitte) from a
// ContributionCreation form. Fails closed when missing or non-numeric: the
// upload form is per-committee, so a wrong/zero TBID would route the upload
// to the wrong scope.
func tbidFromForm(f *ASPXForm, contributionID int) (int, error) {
	v := strings.TrimSpace(f.GetRawField("hidddlCommitte"))
	if v == "" {
		return 0, fmt.Errorf("cannot determine TBID for contribution %d (no hidddlCommitte field)", contributionID)
	}
	id, err := strconv.Atoi(v)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid hidddlCommitte %q for contribution %d", v, contributionID)
	}
	return id, nil
}

// CreateTDoc creates a new TDoc/contribution via the ASPX form.
// Returns the contribution ID and TDoc UID (e.g. "STQ(26)082030").
//
// No client-side write-permission pre-check: GetPermissions exposes only
// account-scoped capability tokens and cannot express "may write to this
// meeting" (an account holding just CREATE_MEETING can still upload). The
// portal enforces the write when the form is submitted.
func (s *TDocService) CreateTDoc(input TDocCreateInput) (int, string, error) {
	// Fetch the creation form
	createURL := fmt.Sprintf("https://portal.etsi.org/ngppapp/ContributionCreation.aspx?selected=%d&primarykeys=&MEETING_ID=%d&Tbid=%d",
		input.Type, input.MeetingID, input.TBID)
	createForm, err := s.client.Forms().FetchForm(createURL)
	if err != nil {
		return 0, "", fmt.Errorf("fetching creation form: %w", err)
	}

	community := s.resolveCommunityName(input.TBID)
	meeting := s.resolveMeetingName(input.TBID, input.MeetingID)

	// Resolve the contact and work-item inputs against the form's options
	// (resolveContact, resolveWorkItem) so the form receives an exact
	// option value rather than a user-typed string that the portal would
	// silently mis-attribute. Empty inputs skip resolution so the form's
	// own defaults stay in place (existing tests with empty MainContact
	// must not regress).
	wiID := ""
	if input.WorkItem != "" {
		var err error
		wiID, _, err = resolveWorkItem(createForm, input.WorkItem, func(code string) (string, bool) {
			items, _ := s.client.WorkItems().ListWorkItems(input.TBID)
			for _, it := range items {
				if normaliseIDLabel(extractWICode(it.Code)) == normaliseIDLabel(code) {
					return it.WKIID, true
				}
			}
			return "", false
		})
		if err != nil {
			return 0, "", err
		}
	}
	if input.MainContact != "" {
		resolved, err := resolveContact(createForm, input.MainContact)
		if err != nil {
			return 0, "", err
		}
		input.MainContact = resolved
	}

	// Build the form fields for creation.
	// Start with the form's existing values, then override with our values.
	fields := make(map[string]string)
	for k, v := range createForm.RawFields {
		fields[k] = v
	}

	// The portal drops characters outside printable ASCII from titles and publishes
	// `<UID>_<filename>` from hidFileName (the manual flow fills that field with a
	// slug). Both are normalised here with the portal's own rules (tdoc_naming.go);
	// callers wanting to warn the user can call SanitiseTitle first.
	title, _ := SanitiseTitle(input.Title)
	if title == "" {
		return 0, "", fmt.Errorf("title is empty after removing characters the portal cannot store; use a title with letters or digits")
	}

	// Override with our values
	overrides := map[string]string{
		"hidAction":                  "SAVE",
		"hidIsanEditMode":            "Create",
		"hidIsanCreateMode":          "True",
		"hndCommunityName":           community,
		"hidContributionFor":         input.ContributionFor,
		"hidNewDraftORWI":            "0",
		"hidManualyEdit":             "0",
		"hidEditType":                "0",
		"hidTabIndex":                "0",
		"hidTabnumber":               "0",
		"hidReloadrid":               "0",
		"hidFkMeeting":               fmt.Sprintf("%d", input.MeetingID),
		"hidFklateflag":              "0",
		"hidIsLate":                  "false",
		"hidIsForced":                "false",
		"hidImageValue":              "0",
		"hidToggleValue":             "0",
		"hisIsFlagClicked":           "false",
		"hidNotifyOnRevise":          "0",
		"hidPrevContributionDetails": "0", "hidValueSaveContribMeeting": "0",
		"hidChkMeetingValSel":           "0",
		"hidProxiedUser":                "0",
		"hidIsProxy":                    "0",
		"hidchkCC":                      "0",
		"hidchkNotification":            "0",
		"hidMainContactCc":              "0",
		"hidMainContacttxtPersonalNote": "0",
		"hidMainContactNotification":    "0",
		"hidMainContactEdit":            "0",
		"hidPostponelbl":                "0",
		"hidMainContactPostpone":        "0",
		"hidSimilarWisCount":            "0",
		"hidCountSupportingComp":        "0",
		"hidCountKeywords":              "0",
		"hidRepeaterSupportingComp":     "0",
		"hidRepeaterKeywords":           "0",
		"hidClonedWiRef":                "0",
		"hidOldReleatedWIs":             "",
		"hidNewReleatedWIsNew":          "",
		"hidChangeRelatedContrib":       "",
		"hidReleatedContribution":       "",
		"hidReleatedContribution1":      "",
		"hidRWI":                        "",
		"hidRWIDetails":                 "",
		"hidWPMWKI":                     "",
		"hidRevisedPWI":                 "",
		"hidRevisedPWIReference":        "",
		"hidWorkItemIds":                "",
		"hidMeetingIds":                 "",
		"hidMeetingAllocationIds":       "",
		"hidAllocations":                "",
		"hidMeetings":                   "",
		"hidMeetingNotes":               "",
		"hidSource":                     input.Source,
		"hidSourceType":                 input.SourceType,
		"hidSourceSelected":             input.Source,
		"hidSourceSelectedText":         input.Source,
		"hidSelectedOption":             "",
		"hidNewSourceValue":             "0",
		"hidDraftBase":                  "http://portal.etsi.org/portal_latestdrafts/uploaddoc.asp?Big",
		"hidHasFile":                    "",
		"hidDateAvailable":              "",
		"hidLateDate":                   "",
		"hidLateContribId":              "0",
		"hidLateContribMeetingId":       "0",
		"hidJustificationMsg":           "",
		"hidTesting":                    "",
		"hidCheckforeditorialchanges":   "",
		"hidFilledAtMaxima":             "",
		"hidCheckForSupportingCompany":  "",
		"hidDesignAssessment":           "",
		"hidAvalStas":                   "True",
		"hidStatusValue":                "Noted",
		"hidSelectedMandate":            "",
		"hidContributionType":           "",
		"hidChkValues":                  "",
		"hidSetVersion":                 "",
		"hidTabNWI":                     "",
		"hidFinalNewWIStatus":           "",
		"hidSubmitMettingId":            "",
		"hidSubmitOldContributionId":    "",
		"hidContributionIdEdit":         "0",
		"hidContributionId":             "",
		"hidUID":                        "",
		"hidLongName":                   input.LongName,
		"hidTitle":                      title,
		"hidAbstract":                   input.Abstract,
		"hidlblSourcevalue":             input.Source,
		// Visible controls the server actually binds (the hidden shadows alone
		// are not enough -- a POST that omits them arrives with empty title,
		// unchecked contribution-for, unselected type/committee, and a raw
		// first-name main contact; the form's client- and server-side
		// validators then reject the save or store garbage).
		"Tabs$TabGeneral$txtTitle":                 title,
		"Tabs$TabGeneral$txtAbstract":              input.Abstract,
		"Tabs$TabGeneral$txtLongName":              input.LongName,
		"Tabs$TabGeneral$txtAdditionalContactInfo": input.AdditionalContact,
		"Tabs$TabGeneral$txtSource":                input.Source,
		"Tabs$TabGeneral$ddlType":                  fmt.Sprintf("%d", input.Type),
		"Tabs$TabGeneral$ddlCommitte":              fmt.Sprintf("%d", input.TBID),
		"Tabs$TabGeneral$ddlMainContact":           input.MainContact,
		"Tabs$TabGeneral$ContributionFor":          input.ContributionFor,
		"hidddlType":                               fmt.Sprintf("%d", input.Type),
		"hidddlMainContact":                        input.MainContact,
		"hidddlCommitte":                           fmt.Sprintf("%d", input.TBID),
		"hidddlVersion":                            "0",
		"hidddlRevisionOf":                         "",
		"hidddlStandardType":                       "0",

		"hidddlWIPProject":            "0",
		"hidrbNew":                    "0",
		"hidrbCreateWIP":              "0",
		"hidtxtVersion1":              "0",
		"hidtxtVersion2":              "0",
		"hidtxtVersion3":              "0",
		"hidtxtRequestedWiReference1": "0",
		"hidtxtRequestedWiReference2": "0",
		"hidtxtFormaltitle1":          "0",
		"hidtxtFormaltitle2":          "0",
		"hidtxtFormaltitle3":          "0",
		"hidtxtWorkingTitle":          "0",
		"hidtxtScopeOfWork":           "0",
		"hidtxtWIPProject":            "",
		"hidtxtWIPCommitee":           "",
		"hidtxtRevisionof":            "",
		"hidtxtProcedure":             "",
		"hidtxtAdditionalContactInfo": input.AdditionalContact,
		"hidtxtPersonalNote":          "0",
		"hidtxtRemarks":               "0",
		"hidtxtCommentsAspects":       "0",
		"hidlblRapporteurValue":       "0",
		"hidProcedureValue":           "0",
		"hidHarmonizedValue":          "0",
		"hiddpWIEndorsed":             "0",
		"hiddpTBVoteInitiated":        "0",
		"hiddpTBVoteClosed":           "0",
		"hiddpMatureDraft":            "0",
		"hiddpTBAdoption":             "0",
		"hiddpStartWork":              "0",
		"hiddpEarlyDraft":             "0",
		"hidpDraftForApproval":        "0",
		"hiddpStableDraft":            "0",
		"hiddpWgApproval":             "0",
		"hiddpTbApproval":             "0",
		"hidcbEnvironmentalAspects":   "0",
		"hidcbUsersConsumers":         "0",
		"hidcbWorkplaceAspects":       "0",
		"hidcbSMEAspects":             "0",
		"hidcbSecurityAspects":        "",
		"hidNewMeetingDetails":        fmt.Sprintf("<b>%s</b>", meeting),
		"hidMeetingAllocation":        fmt.Sprintf("<b>%s</b>", meeting),
	}

	for k, v := range overrides {
		fields[k] = v
	}

	// Submit the form
	// The save is triggered by the page's <input type="submit" name="hidSaveButton">:
	// clicking it posts "hidSaveButton=<value>" and ASP.NET raises the server save
	// handler. The visible "Save changes" control is a type=button whose onclick only
	// opens the change-notification dialog and then calls ProxySave(), which clears
	// hidIsanEditMode/hidIsanCreateMode (for non-NWI contributions) and clicks
	// hidSaveButton. Posting __EVENTTARGET=btnSaveContribution instead — as this used
	// to — never triggers a save at all: the portal re-renders the form and the
	// response then carries no contribution id (which the old code read as success).
	// Verified against the live page's ProxySave() (bd: silent create rejection).
	fields["hidSaveButton"] = ""
	if input.Type != ContributionNewWI {
		fields["hidIsanEditMode"] = ""
		fields["hidIsanCreateMode"] = ""
	}

	result, err := s.client.Forms().PostForm(createForm, fields, "")
	if err != nil {
		return 0, "", fmt.Errorf("submitting creation form: %w", err)
	}

	// Parse the result to extract contribution ID and UID. A rejected save is
	// NOT an error status: the portal re-renders the form with a message and no
	// ID. Treating "no ID" as success once reported a failed create as
	// "SUCCESS: TDoc created / Contribution ID: 0" (reported from the STQ#83
	// build; verified at the time — the document existed nowhere in the
	// committee), so the contract here is fail-loud: no ID means an error, with
	// the page's notices quoted so the actual complaint is visible.
	contribID := 0
	uid := ""
	if v, ok := result.RawFields["hidContributionId"]; ok {
		fmt.Sscanf(v, "%d", &contribID)
	}
	if v, ok := result.RawFields["hidUID"]; ok {
		uid = v
	}
	if contribID <= 0 {
		detail := "the portal returned the form without a contribution ID"
		if len(result.Notices) > 0 {
			detail += "; page said: " + strings.Join(result.Notices, " | ")
		}
		// The real complaint often sits in a script-rendered dialog the Notices
		// extraction cannot see, so hand the investigator the whole page.
		dump := filepath.Join(os.TempDir(), fmt.Sprintf("etsi-portal-tool-create-rejected-%d.html", time.Now().Unix()))
		if err := os.WriteFile(dump, []byte(result.RawHTML), 0o644); err == nil {
			detail += fmt.Sprintf("; full response saved to %s", dump)
		}
		return 0, "", fmt.Errorf("create rejected (%s) — the document was NOT created; check the fields (title, source, contact, for, work item) and retry", detail)
	}

	// Bind the work item through the browser-equivalent popup chain: the
	// create form's hidddlWIReference/hidRelatedWI fields are ignored by the
	// portal (verified live), so --wki is committed here instead.
	if wiID != "" {
		if err := s.SetWorkItems(contribID, []string{wiID}); err != nil {
			return contribID, uid, fmt.Errorf("created %s but binding work item %s failed: %w", uid, wiID, err)
		}
	}

	return contribID, uid, nil
}

// EditTDocProperties edits the metadata of an existing TDoc/contribution.
func (s *TDocService) EditTDocProperties(input TDocEditInput) error {
	// Fetch the existing contribution's edit form
	editForm, err := s.fetchCreationForm(input.ContributionID)
	if err != nil {
		return fmt.Errorf("fetching edit form for contribution %d: %w", input.ContributionID, err)
	}

	// Build the fields to update
	fields := make(map[string]string)
	for k, v := range editForm.RawFields {
		fields[k] = v
	}

	overrides := map[string]string{
		"hidAction":             "UPDATE",
		"hidIsanEditMode":       "Edit",
		"hidContributionId":     fmt.Sprintf("%d", input.ContributionID),
		"hidContributionIdEdit": fmt.Sprintf("%d", input.ContributionID),
	}

	if input.Title != "" {
		overrides["hidTitle"] = sanitiseTitleOrKeep(input.Title)
		overrides["Tabs$TabGeneral$txtTitle"] = sanitiseTitleOrKeep(input.Title)
	}
	if input.Abstract != "" {
		overrides["hidAbstract"] = input.Abstract
	}
	if input.LongName != "" {
		overrides["hidLongName"] = input.LongName
	}
	if input.Source != "" {
		overrides["hidSource"] = input.Source
		overrides["hidSourceSelected"] = input.Source
		overrides["hidSourceSelectedText"] = input.Source
	}
	if input.Status != "" {
		overrides["hidStatusValue"] = input.Status
	}
	wiID := ""
	if input.ClearWorkItems && input.WorkItem != "" {
		return fmt.Errorf("--wki and --clear-wki are mutually exclusive")
	}
	if input.WorkItem != "" {
		// Resolve against the form's hidddlWIReference options (same contract
		// as create: numeric id or text/leading-prefix on the option text).
		id, _, err := resolveWorkItem(editForm, input.WorkItem, func(code string) (string, bool) {
			tbid := 0
			if v := editForm.RawFields["hidddlCommitte"]; v != "" {
				if n, err := strconv.Atoi(v); err == nil {
					tbid = n
				}
			}
			if tbid == 0 {
				return "", false
			}
			items, _ := s.client.WorkItems().ListWorkItems(tbid)
			for _, it := range items {
				if normaliseIDLabel(extractWICode(it.Code)) == normaliseIDLabel(code) {
					return it.WKIID, true
				}
			}
			return "", false
		})
		if err != nil {
			return err
		}
		wiID = id
		overrides["hidddlWICommitte"] = editForm.RawFields["hidddlCommitte"]
	}
	if input.AdditionalContact != "" {
		overrides["hidtxtAdditionalContactInfo"] = input.AdditionalContact
	}
	if input.MainContact != "" {
		// NOTE: the portal commits a main-contact change through the
		// ContributionNotification popup, not a plain save. The fields
		// below match the popup's postback payload and the right confirm
		// flag; the server still requires the popup's viewstate to accept
		// the change, so on a plain edit the value is carried in the body
		// but reverts on the response. The CLI flag is kept so the path
		// is ready when a future change drives the popup, and so the value
		// in the body is correct for the chair's meeting-management bind.
		overrides["hidddlMainContact"] = input.MainContact
		overrides["Tabs$TabGeneral$ddlMainContact"] = input.MainContact
	}

	for k, v := range overrides {
		fields[k] = v
	}

	// Submit the form
	// Same save trigger as the create path: hidSaveButton, not a __EVENTTARGET for the
	// dialog-opening button (see CreateTDoc). The edit form's ProxySave() also clears
	// hidIsanEditMode/hidIsanCreateMode before clicking for non-NWI contributions.
	fields["hidSaveButton"] = ""
	fields["hidIsanEditMode"] = ""
	fields["hidIsanCreateMode"] = ""

	// A work-item-only edit skips this plain save: the portal ignores the
	// WI fields on it, and the binding chain below performs its own saves.
	otherFields := input.Title != "" || input.Abstract != "" || input.LongName != "" ||
		input.Source != "" || input.Status != "" || input.AdditionalContact != ""
	if otherFields {
		_, err = s.client.Forms().PostForm(editForm, fields, "")
		if err != nil {
			return fmt.Errorf("submitting edit form: %w", err)
		}
	}

	if wiID != "" {
		if err := s.SetWorkItems(input.ContributionID, []string{wiID}); err != nil {
			return fmt.Errorf("binding work item %s: %w", wiID, err)
		}
	}
	if input.ClearWorkItems {
		if err := s.SetWorkItems(input.ContributionID, nil); err != nil {
			return fmt.Errorf("clearing the work items: %w", err)
		}
	}

	return nil
}

// TDocMetadataFields is the curated, ordered metadata subset of a
// contribution surfaced by the show surfaces (CLI table, MCP etsi_tdoc_show).
// Field is the raw ASP.NET hidden field; Key the snake_case JSON key. Keep the
// list here as the single source — do not fork it per surface.
var TDocMetadataFields = []struct{ Field, Key string }{
	{"hidContributionId", "contribution_id"},
	{"hidUID", "uid"},
	{"hidTitle", "title"},
	{"hidLongName", "long_name"},
	{"hidAbstract", "abstract"},
	{"hidSource", "source"},
	{"hidSourceType", "source_type"},
	{"hidStatusValue", "status"},
	{"hidddlType", "type"},
	{"hndCommunityName", "committee"},
	{"hidNewMeetingDetails", "meeting"},
	{"hidddlMainContact", "main_contact"},
	{"hidContributionFor", "contribution_for"},
	{"hidAction", "action"},
	{"hidIsanEditMode", "edit_mode"},
}

// TDocMetadataValue returns the curated raw-field value, ok=false when the
// field is absent, empty or the placeholder "0" (the show-table filtering).
// tDocFieldFallbacks lists, per curated field, the alternative raw fields used when
// the primary one is empty. The source is the case that matters: the portal leaves
// `hidSource` empty on many contributions and renders the organisation it displays
// from `hidlblSourcevalue` instead (verified live on 344976, 344843 and 342949 — the
// report build read an empty Source even though the cover page named one).
var tDocFieldFallbacks = map[string][]string{
	"hidSource": {"hidlblSourcevalue"},
}

// TDocMetadataValue returns the curated raw-field value, ok=false when no candidate
// field carries anything (absent, empty or the placeholder "0" — the show-table
// filtering). Candidates come from tDocFieldFallbacks, primary field first.
func TDocMetadataValue(raw map[string]string, field string) (string, bool) {
	for _, candidate := range append([]string{field}, tDocFieldFallbacks[field]...) {
		v, ok := raw[candidate]
		if !ok || v == "" || v == "0" {
			continue
		}
		return v, true
	}
	return "", false
}

// GetTDocMetadata fetches a contribution's ContributionCreation form and
// returns the curated metadata subset as snake_case keys (see
// TDocMetadataFields). Requires an authenticated session.
func (s *TDocService) GetTDocMetadata(contributionID int) (map[string]string, error) {
	form, err := s.fetchCreationForm(contributionID)
	if err != nil {
		return nil, fmt.Errorf("fetching contribution %d: %w", contributionID, err)
	}
	meta := make(map[string]string)
	for _, f := range TDocMetadataFields {
		if v, ok := TDocMetadataValue(form.RawFields, f.Field); ok {
			meta[f.Key] = v
		}
	}
	return meta, nil
}

// UploadFile uploads a file to an existing TDoc/contribution.
//
// Two things about this page are invisible from the served HTML, and both were
// verified live (2026-10-16, bd etsi-5xy; written up in
// docs/architecture/portal-protocol.md):
//
//   - The contribution is bound by the QUERY STRING, exactly as the portal's own
//     openRadWinUpload() opens the page. Fetched with TBID alone the server
//     answers its "No contribution Id found. Please select a contribution before
//     uploading a file." page and renders no upload control at all.
//   - The bytes never travel in the form. RadAsyncUpload stages them through its
//     own handler first, and the postback carries only the staged file's
//     identity - a file posted in the form multipart is accepted and attached to
//     nothing.
//
// The chain is: fetch the bound page, stage the bytes, register the staged file
// with the page (the control's own callback, which mints the published name),
// submit the staged file's identity. The portal can accept every step and still
// not attach anything, so the contribution page is re-read afterwards and its
// file link required (bd etsi-bp6).
func (s *TDocService) UploadFile(contributionID int, filename string, fileContent io.Reader) error {
	// The contribution page carries the committee TBID the upload page is rendered
	// with, and its own record of the payload: a write the portal drops leaves that
	// record untouched, which is the signal the success check needs (bd etsi-hro).
	creationURL := ContributionViewerURL(strconv.Itoa(contributionID))
	creationHTML, err := s.client.doGetHTML(creationURL)
	if err != nil {
		return fmt.Errorf("fetching contribution %d: %w", contributionID, err)
	}
	form, err := parseForm(creationHTML, creationURL)
	if err != nil {
		return fmt.Errorf("parsing contribution %d: %w", contributionID, err)
	}
	before, err := s.publishedIdentity(contributionID, creationHTML)
	if err != nil {
		return fmt.Errorf("reading the published payload of contribution %d: %w", contributionID, err)
	}
	tbid, err := tbidFromForm(form, contributionID)
	if err != nil {
		return err
	}

	// Read the file content before any portal traffic, so a missing or
	// unreadable file cannot leave a half-finished upload behind.
	fileData, err := io.ReadAll(fileContent)
	if err != nil {
		return fmt.Errorf("reading file content: %w", err)
	}

	uploadURL := radUploadPageURL(contributionID, tbid)
	pageHTML, err := s.client.doGetHTML(uploadURL)
	if err != nil {
		return fmt.Errorf("fetching upload page: %w", err)
	}
	stageCfg, err := parseRadAsyncConfig(string(pageHTML))
	if err != nil {
		return fmt.Errorf("reading the upload control's configuration from %s: %w", uploadURL, err)
	}
	uploadForm, err := parseForm(pageHTML, uploadURL)
	if err != nil {
		return fmt.Errorf("parsing the upload form: %w", err)
	}
	// 1. Stage the bytes with the control's own handler. The postback cannot
	// carry them: it only names what the handler accepted.
	staged, err := s.stageUpload(stageCfg, filename, fileData, time.Now())
	if err != nil {
		return err
	}
	clientState, err := staged.clientState()
	if err != nil {
		return err
	}

	// 2. Register the staged file with the page: the control's own callback,
	// which mints the published file name and extension, and whose reply carries
	// the refreshed viewstate the submit then uses. The upload id the control
	// generates client-side names the progress poll, the registration and the
	// submit alike.
	_, scriptValue, ok := scriptManagerField(string(pageHTML), "btnReloadFileName")
	if !ok {
		return fmt.Errorf("the upload page carries no ScriptManager client configuration (_initialize)")
	}
	radUrid := newRadUrid()
	actionURL := uploadForm.Action
	if actionURL == "" {
		actionURL = uploadURL
	}
	pageURL, err := withRadUrid(actionURL, radUrid)
	if err != nil {
		return err
	}
	uploadForm.Action = pageURL
	// The control's JS polls the progress handler between staging and the submit;
	// without that poll the server refuses the submit (see pollUploadProgress).
	if err := s.pollUploadProgress(stageCfg, radUrid); err != nil {
		return err
	}
	if err := s.registerStagedUpload(uploadForm, pageURL, scriptValue); err != nil {
		return err
	}

	// 3. Submit the staged file's identity: the page's own trigger, the entry the
	// control just registered, and no file part at all. The page's own hidden
	// values are posted as they are - the contribution comes from the query
	// string, and the browser posts zeros for hidContributionId/hidAction. The two
	// event fields go out EMPTY and present, as the browser sends them: the
	// server's upload handler reads them, and a submit without them is answered
	// with the page's own "An Error occured during upload !" (verified live).
	if _, err := s.client.Forms().PostFormMultipartFields(uploadForm, map[string]string{
		"RadUploadContribution_ClientState": clientState,
		"hidFileName":                       filename,
		"hidUploadDoc":                      "",
		"__EVENTTARGET":                     "",
		"__EVENTARGUMENT":                   "",
	}); err != nil {
		return fmt.Errorf("uploading file: %w", err)
	}

	// Verify the write landed: re-read the contribution page and require both its
	// file link (bd etsi-bp6) and a change in the published OBJECT (bd etsi-hro,
	// bd etsi-0ql). The portal answers an upload it refuses with HTTP 200 and its
	// own "An error occured during upload" page, and it appends an "Uploaded"
	// history event whether or not it republishes - which is exactly why the
	// object's own identity, not the page's history, is the signal.
	afterHTML, err := s.client.doGetHTML(creationURL)
	if err != nil {
		return fmt.Errorf("uploaded, but verifying the contribution page failed: %w", err)
	}
	after, err := s.publishedIdentity(contributionID, afterHTML)
	if err != nil {
		return fmt.Errorf("uploaded, but verifying the published payload failed: %w", err)
	}
	if after.Link == "" {
		return fmt.Errorf("the portal accepted the upload POST but contribution %d carries no file - the upload was dropped; inspect the contribution page (ContributionCreation.aspx?primarykeys=%d) before retrying", contributionID, contributionID)
	}
	if !before.advanced(after) {
		return fmt.Errorf("the portal answered the upload but did not republish contribution %d: the published file is still %s, so the write was dropped; inspect the contribution page (ContributionCreation.aspx?primarykeys=%d) before retrying", contributionID, after.Object, contributionID)
	}

	return nil
}

// UploadFilePath uploads the file at a local (server-side) path to an
// existing TDoc/contribution; the stored filename is the path's base name
// (both / and \ separators, so Windows-style paths work on every platform).
// Shared by the CLI upload command and the MCP etsi_tdoc_upload tool.
// Returns the filename stored with the contribution.
func (s *TDocService) UploadFilePath(contributionID int, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("opening file %s: %w", path, err)
	}
	defer f.Close()

	filename := path
	if idx := strings.LastIndex(path, "/"); idx >= 0 {
		filename = path[idx+1:]
	}
	if idx := strings.LastIndex(path, "\\"); idx >= 0 {
		filename = path[idx+1:]
	}

	if err := s.UploadFile(contributionID, filename, f); err != nil {
		return "", err
	}
	return filename, nil
}

// UploadFileWithTitle uploads a file and controls the published file name.
//
// The portal mints `<UID>_<slug>.<ext>` from the TITLE at upload time and then
// freezes it (later title edits do not rename the file — verified live, see
// "Writing: the ASPX save trigger" in the protocol doc). Setting hidLongName or
// hidFileName on the forms is ignored, so the only working way to choose a
// published name is the title itself: this sets the title to slugTitle for the
// upload and restores the original afterwards, leaving the document's metadata
// untouched while the file is named from slugTitle. The title is restored even
// when the upload fails.
func (s *TDocService) UploadFileWithTitle(contributionID int, filename string, fileContent io.Reader, slugTitle string) error {
	if slugTitle == "" {
		return s.UploadFile(contributionID, filename, fileContent)
	}
	clean, _ := SanitiseTitle(slugTitle)
	if clean == "" {
		return fmt.Errorf("slug title is empty after removing characters the portal cannot store")
	}

	form, err := s.fetchCreationForm(contributionID)
	if err != nil {
		return fmt.Errorf("fetching contribution %d: %w", contributionID, err)
	}
	original := form.RawFields["hidTitle"]

	if err := s.EditTDocProperties(TDocEditInput{ContributionID: contributionID, Title: clean}); err != nil {
		return fmt.Errorf("setting the title for the file name: %w", err)
	}

	uploadErr := s.UploadFile(contributionID, filename, fileContent)

	if original != "" {
		if restoreErr := s.EditTDocProperties(TDocEditInput{ContributionID: contributionID, Title: original}); restoreErr != nil && uploadErr == nil {
			uploadErr = fmt.Errorf("uploading succeeded but restoring the original title failed: %w", restoreErr)
		}
	}
	return uploadErr
}

// UploadFilePathWithTitle is UploadFilePath with a slug title that names the
// published file (see UploadFileWithTitle).
func (s *TDocService) UploadFilePathWithTitle(contributionID int, path, slugTitle string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("opening file %s: %w", path, err)
	}
	defer f.Close()

	filename := path
	if idx := strings.LastIndex(path, "/"); idx >= 0 {
		filename = path[idx+1:]
	}
	if idx := strings.LastIndex(path, "\\"); idx >= 0 {
		filename = path[idx+1:]
	}

	if err := s.UploadFileWithTitle(contributionID, filename, f, slugTitle); err != nil {
		return "", err
	}
	return filename, nil
}

// resolveCommunityName returns the community name to fill hndCommunityName on
// creation. It derives from the committee registry (portal.CommitteeName):
// the registry's Name is the short code the portal expects. An unknown TBID
// falls back to "TB<tbid>" (the same fallback CommitteeName uses), so no
// committee is ever silently mislabelled "ETSI" or "STQ".
func (s *TDocService) resolveCommunityName(tbid int) string {
	return CommitteeName(tbid)
}

// resolveMeetingName returns the display label for hidNewMeetingDetails /
// hidMeetingAllocation. It looks the real meeting up via Meetings.svc (which
// is the same public endpoint the registry uses for committee names); on a
// lookup error it returns an empty string rather than fabricating a label,
// so a missing meeting never silently ends up in the form.
func (s *TDocService) resolveMeetingName(tbid, meetingID int) string {
	m, err := s.client.Meetings().GetMeeting(tbid, meetingID)
	if err != nil || m == nil {
		return ""
	}
	return m.Title
}
