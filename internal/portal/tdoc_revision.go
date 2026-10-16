// Package portal — TDoc revisions (child contributions).
package portal

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// TDocRevision is where a revision landed: the contribution that was revised and
// the child the portal created for it.
type TDocRevision struct {
	PreviousID  int    `json:"previous_contribution_id"`
	PreviousUID string `json:"previous_uid"`
	ID          int    `json:"contribution_id"`
	UID         string `json:"uid"`
}

// CreateRevision creates the child revision of an existing contribution.
//
// A revision is the portal's way to republish a contribution: it refuses to
// re-point one that already carries a payload at a corrected file, and it is the
// normal route before a meeting (live: contribution 083013 was revised into
// 083013r1 = 345922, then published into).
//
// The portal's own Revise() does not post anything: it navigates to the SAME page
// with &revise=true&source=<hidSource> appended, and saving in that view creates the
// child and leaves you on it — hidUID gains the rN suffix and hidContributionId
// becomes the new numeric id. The save is the ordinary one (ProxySave() clicks
// <input type=submit name="hidSaveButton">, the trigger the client already posts
// with an empty __EVENTTARGET — see CreateTDoc), so this is: fetch the edit view,
// fetch the revise view, post the page's own fields.
//
// Nothing here carries file bytes: two GETs and one urlencoded form POST, no
// multipart part and no staging call. The new revision deliberately has no payload
// until a file is uploaded into it.
func (s *TDocService) CreateRevision(contributionID int) (TDocRevision, error) {
	base, err := s.fetchCreationForm(contributionID)
	if err != nil {
		return TDocRevision{}, fmt.Errorf("fetching contribution %d: %w", contributionID, err)
	}
	parentUID := strings.TrimSpace(base.GetRawField("hidUID"))
	if parentUID == "" {
		return TDocRevision{}, fmt.Errorf(
			"contribution %d carries no hidUID, so a revision cannot be told apart from the original",
			contributionID)
	}

	reviseForm, err := s.client.Forms().FetchForm(revisionViewURL(contributionID, base.GetRawField("hidSource")))
	if err != nil {
		return TDocRevision{}, fmt.Errorf("opening the revise view for %d: %w", contributionID, err)
	}

	fields := make(map[string]string)
	for k, v := range reviseForm.RawFields {
		fields[k] = v
	}
	// The browser submits the page's own fields verbatim; the only deliberate
	// additions are the save trigger and the two mode flags ProxySave() clears
	// before clicking it for a non-NWI contribution (same rule as CreateTDoc).
	fields["hidSaveButton"] = ""
	if typeFromForm(reviseForm) != ContributionNewWI {
		fields["hidIsanEditMode"] = ""
		fields["hidIsanCreateMode"] = ""
	}

	result, err := s.client.Forms().PostForm(reviseForm, fields, "")
	if err != nil {
		return TDocRevision{}, fmt.Errorf("submitting the revision form for %d: %w", contributionID, err)
	}
	return revisionFrom(contributionID, parentUID, result)
}

// revisionViewURL is the URL the portal's own Revise() builds from the current
// page: the contribution id, the revise flag, and the contribution's source. The
// page escapes the source with encodeURIComponent, so a space travels as %20
// rather than the "+" url.QueryEscape produces.
func revisionViewURL(contributionID int, source string) string {
	escaped := strings.ReplaceAll(url.QueryEscape(strings.TrimSpace(source)), "+", "%20")
	return fmt.Sprintf(
		"https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=%d&revise=true&source=%s",
		contributionID, escaped)
}

// typeFromForm reads the contribution type (hidddlType) off a fetched form; 0 when
// the field is absent or not numeric, which is not ContributionNewWI and therefore
// takes the same branch ProxySave() would.
func typeFromForm(f *ASPXForm) ContributionType {
	n, err := strconv.Atoi(strings.TrimSpace(f.GetRawField("hidddlType")))
	if err != nil {
		return 0
	}
	return ContributionType(n)
}

// revisionFrom turns a save response into a TDocRevision, or fails loudly.
//
// A refused revise is not an HTTP error: the portal re-renders the same form, so
// "no new id" has to be an error rather than a success with id 0 — the same trap
// the create path documents. Nothing changed and "changed to something else
// entirely" are both failures here.
func revisionFrom(contributionID int, parentUID string, result *ASPXForm) (TDocRevision, error) {
	newID, _ := strconv.Atoi(strings.TrimSpace(result.GetRawField("hidContributionId")))
	newUID := strings.TrimSpace(result.GetRawField("hidUID"))
	if newID <= 0 || newID == contributionID || !revisionUIDPattern(parentUID).MatchString(newUID) {
		return TDocRevision{}, fmt.Errorf(
			"no revision was created for %s (%d) — %s", parentUID, contributionID, refusalDetail(result))
	}
	// A freshly created revision carries no payload: hidLongName is the published
	// file name the show surfaces read as the payload indicator, hidFileName the
	// staged file. Either one being set means the portal attached something, and the
	// caller has to know before uploading into the revision.
	for _, field := range []string{"hidLongName", "hidFileName"} {
		if v := strings.TrimSpace(result.GetRawField(field)); v != "" {
			return TDocRevision{}, fmt.Errorf(
				"revision %s (%d) already carries a payload (%s=%q); inspect it before uploading",
				newUID, newID, field, v)
		}
	}
	return TDocRevision{
		PreviousID:  contributionID,
		PreviousUID: parentUID,
		ID:          newID,
		UID:         newUID,
	}, nil
}

// revisionUIDPattern is the shape a child revision's UID must have: the parent's
// UID with an rN suffix, e.g. STQ(26)083013 -> STQ(26)083013r1.
func revisionUIDPattern(parentUID string) *regexp.Regexp {
	return regexp.MustCompile(`^` + regexp.QuoteMeta(parentUID) + `r(\d+)$`)
}

// refusalDetail explains a save that produced no revision: the page's own notices,
// plus the portal's revise refusal when the page carries it. The phrase only ever
// enriches a failure the structural check has already decided, so it cannot turn a
// success into an error — the portal ships DisplayAlertRevising()'s source on every
// revise page, whether or not it fires.
func refusalDetail(f *ASPXForm) string {
	detail := "the portal returned the form without a new contribution id"
	if len(f.Notices) > 0 {
		detail += "; page said: " + strings.Join(f.Notices, " | ")
	}
	if strings.Contains(f.RawHTML, "already a revision") {
		detail += `; the page carries the portal's own revise refusal ("there is already a revision … for this contribution")`
	}
	return detail
}
