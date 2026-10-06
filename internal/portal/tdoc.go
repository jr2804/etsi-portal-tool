// Package portal — TDoc (contribution) management operations.
package portal

import (
	"fmt"
	"io"
	"strconv"
	"strings"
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
	MeetingID       int              // Meeting ID
	TBID            int              // Technical committee TBID
	Type            ContributionType // Contribution type
	Title           string           // Document title
	LongName        string           // Long file name (auto-generated if empty)
	Source          string           // Source organisation
	SourceType      string           // Source type
	MainContact     string           // Main contact person name
	ContributionFor string           // "rbForDecision", "rbForDiscussion", "rbForInformation"
	Abstract        string           // Abstract/description
}

// TDocEditInput holds the fields that can be edited on an existing TDoc.
type TDocEditInput struct {
	ContributionID int    // Existing contribution ID
	Title          string // New title
	Abstract       string // New abstract
	LongName       string // New long name
	Source         string // New source
	Status         string // New status value
}

// requireWritePermission fails unless the authenticated user holds write
// permission for the meeting (Meetings.svc/GetPermissions). It gates all TDoc
// mutations so every surface (CLI, web GUI, MCP) enforces the same check
// without duplicating it.
func (s *TDocService) requireWritePermission(meetingID int) error {
	ok, err := s.client.Meetings().CanWrite(meetingID)
	if err != nil {
		return fmt.Errorf("checking write permission for meeting %d: %w", meetingID, err)
	}
	if !ok {
		return fmt.Errorf("no write permission for meeting %d", meetingID)
	}
	return nil
}

// meetingIDForContribution resolves the meeting a contribution belongs to by
// reading hidFkMeeting from its ContributionCreation form.
func (s *TDocService) meetingIDForContribution(contributionID int) (int, error) {
	form, err := s.client.Forms().FetchForm(fmt.Sprintf(
		"https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=%d", contributionID))
	if err != nil {
		return 0, fmt.Errorf("fetching contribution %d: %w", contributionID, err)
	}
	return meetingIDFromForm(form, contributionID)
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

// CreateTDoc creates a new TDoc/contribution via the ASPX form.
// Returns the contribution ID and TDoc UID (e.g. "STQ(26)082030").
func (s *TDocService) CreateTDoc(input TDocCreateInput) (int, string, error) {
	if err := s.requireWritePermission(input.MeetingID); err != nil {
		return 0, "", err
	}

	// Fetch the creation form
	createURL := fmt.Sprintf("https://portal.etsi.org/ngppapp/ContributionCreation.aspx?selected=%d&primarykeys=&MEETING_ID=%d&Tbid=%d",
		input.Type, input.MeetingID, input.TBID)
	createForm, err := s.client.Forms().FetchForm(createURL)
	if err != nil {
		return 0, "", fmt.Errorf("fetching creation form: %w", err)
	}

	// Build the form fields for creation.
	// Start with the form's existing values, then override with our values.
	fields := make(map[string]string)
	for k, v := range createForm.RawFields {
		fields[k] = v
	}

	// Override with our values
	overrides := map[string]string{
		"hidAction":       "SAVE",
		"hidIsanEditMode": "Create",
		"hidIsanCreateMode": "True",
		"hndCommunityName": resolveCommunityName(input.TBID),
		"hidContributionFor": input.ContributionFor,
		"hidNewDraftORWI": "0",
		"hidManualyEdit":  "0",
		"hidEditType":     "0",
		"hidTabIndex":     "0",
		"hidTabnumber":    "0",
		"hidReloadrid":    "0",
		"hidFkMeeting":    fmt.Sprintf("%d", input.MeetingID),
		"hidFklateflag":   "0",
		"hidIsLate":       "false",
		"hidIsForced":     "false",
		"hidImageValue":   "0",
		"hidToggleValue":  "0",
		"hisIsFlagClicked": "false",
		"hidNotifyOnRevise": "0",
		"hidPrevContributionDetails": "0",
		"hidValueSaveContribMeeting": "0",
		"hidChkMeetingValSel": "0",
		"hidProxiedUser":  "0",
		"hidIsProxy":      "0",
		"hidchkCC":        "0",
		"hidchkNotification": "0",
		"hidMainContactCc": "0",
		"hidMainContacttxtPersonalNote": "0",
		"hidMainContactNotification": "0",
		"hidMainContactEdit": "0",
		"hidPostponelbl":  "0",
		"hidMainContactPostpone": "0",
		"hidSimilarWisCount": "0",
		"hidCountSupportingComp": "0",
		"hidCountKeywords": "0",
		"hidRepeaterSupportingComp": "0",
		"hidRepeaterKeywords": "0",
		"hidClonedWiRef":  "0",
		"hidOldReleatedWIs": "",
		"hidNewReleatedWIsNew": "",
		"hidChangeRelatedContrib": "",
		"hidReleatedContribution": "",
		"hidReleatedContribution1": "",
		"hidRelatedWI":    "",
		"hidRWI":          "",
		"hidRWIDetails":   "",
		"hidWPMWKI":       "",
		"hidRevisedPWI":   "",
		"hidRevisedPWIReference": "",
		"hidWorkItemIds":  "",
		"hidMeetingIds":   "",
		"hidMeetingAllocationIds": "",
		"hidAllocations":  "",
		"hidMeetings":     "",
		"hidMeetingNotes": "",
		"hidSource":       input.Source,
		"hidSourceType":   input.SourceType,
		"hidSourceSelected": input.Source,
		"hidSourceSelectedText": input.Source,
		"hidSelectedOption": "",
		"hidNewSourceValue": "0",
		"hidDraftBase":    "http://portal.etsi.org/portal_latestdrafts/uploaddoc.asp?Big",
		"hidHasFile":      "",
		"hidDateAvailable": "",
		"hidLateDate":     "",
		"hidLateContribId": "0",
		"hidLateContribMeetingId": "0",
		"hidJustificationMsg": "",
		"hidTesting":      "",
		"hidCheckforeditorialchanges": "",
		"hidFilledAtMaxima": "",
		"hidCheckForSupportingCompany": "",
		"hidDesignAssessment": "",
		"hidAvalStas":     "True",
		"hidStatusValue":  "Noted",
		"hidSelectedMandate": "",
		"hidContributionType": "",
		"hidChkValues":    "",
		"hidSetVersion":   "",
		"hidTabNWI":       "",
		"hidFinalNewWIStatus": "",
		"hidSubmitMettingId": "",
		"hidSubmitOldContributionId": "",
		"hidContributionIdEdit": "0",
		"hidContributionId": "",
		"hidUID":          "",
		"hidLongName":     input.LongName,
		"hidTitle":        input.Title,
		"hidAbstract":     input.Abstract,
		"hidlblSourcevalue": input.Source,
		"hidddlType":      fmt.Sprintf("%d", input.Type),
		"hidddlMainContact": input.MainContact,
		"hidddlCommitte":  fmt.Sprintf("%d", input.TBID),
		"hidddlWICommitte": "0",
		"hidddlWIReference": "0",
		"hidddlVersion":   "0",
		"hidddlRevisionOf": "",
		"hidddlStandardType": "0",
		"hidddlWIPCommitee": "0",
		"hidddlWIPProject": "0",
		"hidrbNew":        "0",
		"hidrbCreateWIP":  "0",
		"hidtxtVersion1":  "0",
		"hidtxtVersion2":  "0",
		"hidtxtVersion3":  "0",
		"hidtxtRequestedWiReference1": "0",
		"hidtxtRequestedWiReference2": "0",
		"hidtxtFormaltitle1": "0",
		"hidtxtFormaltitle2": "0",
		"hidtxtFormaltitle3": "0",
		"hidtxtWorkingTitle": "0",
		"hidtxtScopeOfWork": "0",
		"hidtxtWIPProject": "",
		"hidtxtWIPCommitee": "",
		"hidtxtRevisionof": "",
		"hidtxtProcedure": "",
		"hidtxtAdditionalContactInfo": "",
		"hidtxtPersonalNote": "0",
		"hidtxtRemarks":   "0",
		"hidtxtCommentsAspects": "0",
		"hidlblRapporteurValue": "0",
		"hidProcedureValue": "0",
		"hidHarmonizedValue": "0",
		"hiddpWIEndorsed": "0",
		"hiddpTBVoteInitiated": "0",
		"hiddpTBVoteClosed": "0",
		"hiddpMatureDraft": "0",
		"hiddpTBAdoption": "0",
		"hiddpStartWork":  "0",
		"hiddpEarlyDraft": "0",
		"hidpDraftForApproval": "0",
		"hiddpStableDraft": "0",
		"hiddpWgApproval": "0",
		"hiddpTbApproval": "0",
		"hidcbEnvironmentalAspects": "0",
		"hidcbUsersConsumers": "0",
		"hidcbWorkplaceAspects": "0",
		"hidcbSMEAspects": "0",
		"hidcbSecurityAspects": "",
		"hidNewMeetingDetails": fmt.Sprintf("<b>%s</b>", resolveMeetingName(input.MeetingID)),
		"hidMeetingAllocation": fmt.Sprintf("<b>%s</b>", resolveMeetingName(input.MeetingID)),
	}

	for k, v := range overrides {
		fields[k] = v
	}

	// Submit the form
	result, err := s.client.Forms().PostForm(createForm, fields, "btnSaveContribution")
	if err != nil {
		return 0, "", fmt.Errorf("submitting creation form: %w", err)
	}

	// Parse the result to extract contribution ID and UID
	contribID := 0
	uid := ""
	if v, ok := result.RawFields["hidContributionId"]; ok && v != "" {
		fmt.Sscanf(v, "%d", &contribID)
	}
	if v, ok := result.RawFields["hidUID"]; ok {
		uid = v
	}

	return contribID, uid, nil
}

// EditTDocProperties edits the metadata of an existing TDoc/contribution.
func (s *TDocService) EditTDocProperties(input TDocEditInput) error {
	// Fetch the existing contribution's edit form
	editURL := fmt.Sprintf("https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=%d",
		input.ContributionID)
	editForm, err := s.client.Forms().FetchForm(editURL)
	if err != nil {
		return fmt.Errorf("fetching edit form for contribution %d: %w", input.ContributionID, err)
	}

	// Gate the mutation on write permission for the contribution's meeting.
	meetingID, err := meetingIDFromForm(editForm, input.ContributionID)
	if err != nil {
		return err
	}
	if err := s.requireWritePermission(meetingID); err != nil {
		return err
	}

	// Build the fields to update
	fields := make(map[string]string)
	for k, v := range editForm.RawFields {
		fields[k] = v
	}

	overrides := map[string]string{
		"hidAction":       "UPDATE",
		"hidIsanEditMode": "Edit",
		"hidContributionId": fmt.Sprintf("%d", input.ContributionID),
		"hidContributionIdEdit": fmt.Sprintf("%d", input.ContributionID),
	}

	if input.Title != "" {
		overrides["hidTitle"] = input.Title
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

	for k, v := range overrides {
		fields[k] = v
	}

	// Submit the form
	_, err = s.client.Forms().PostForm(editForm, fields, "btnSaveContribution")
	if err != nil {
		return fmt.Errorf("submitting edit form: %w", err)
	}

	return nil
}

// UploadFile uploads a file to an existing TDoc/contribution.
// Uses the existing form engine's UploadFile method.
func (s *TDocService) UploadFile(contributionID int, filename string, fileContent io.Reader) error {
	// Gate the mutation on write permission for the contribution's meeting.
	// The upload form itself carries no meeting reference, so the meeting is
	// resolved from the contribution's ContributionCreation form.
	meetingID, err := s.meetingIDForContribution(contributionID)
	if err != nil {
		return err
	}
	if err := s.requireWritePermission(meetingID); err != nil {
		return err
	}

	// Fetch the upload form
	uploadURL := fmt.Sprintf("https://portal.etsi.org/ngppapp/ContributionUpload.aspx?TBID=275")
	uploadForm, err := s.client.Forms().FetchForm(uploadURL)
	if err != nil {
		return fmt.Errorf("fetching upload form: %w", err)
	}

	// Build extra fields
	extraFields := map[string]string{
		"hidContributionId": fmt.Sprintf("%d", contributionID),
		"hidAction":         "UPLOAD",
		"hidFileName":       filename,
		"hidIsForced":       "0",
		"hidIsLate":         "0",
		"hidToggleValue":    "0",
		"hisIsFlagClicked":  "0",
		"hidImageValue":     "0",
		"hidNotifyOnUpload": "0",
		"hidCurrentUserId":  "0",
		"hidOldMainContact": "0",
		"hidTbId":           "0",
		"hidContributionUID": "0",
		"hidMainContactCc":  "0",
		"hidMainContacttxtPersonalNote": "0",
		"hidMainContactNotification": "0",
		"hidMainContactEdit": "0",
		"hidLateContribId":  "0",
		"hidLateContribMeetingId": "0",
	}

	// Read the file content
	fileData, err := io.ReadAll(fileContent)
	if err != nil {
		return fmt.Errorf("reading file content: %w", err)
	}

	// Use the form engine's PostFormMultipart method
	_, err = s.client.Forms().PostFormMultipart(uploadForm, extraFields, "RadUploadContribution", filename, fileData)
	if err != nil {
		return fmt.Errorf("uploading file: %w", err)
	}

	return nil
}

// resolveCommunityName returns the community name for a TBID.
func resolveCommunityName(tbid int) string {
	switch tbid {
	case 275:
		return "STQ"
	default:
		return "ETSI"
	}
}

// resolveMeetingName returns a display name for a meeting ID.
func resolveMeetingName(meetingID int) string {
	switch meetingID {
	case 82821:
		return "STQ#82-Plenary"
	case 84544:
		return "STQ#83-Plenary"
	default:
		return fmt.Sprintf("Meeting %d", meetingID)
	}
}
