package portal

// The contribution page's payload identity: the success check for an upload
// (bd etsi-hro, bd etsi-0ql).
//
// The portal answers an upload it refuses with HTTP 200 and its own "An error
// occured during upload" page, so the transport says nothing (verified live
// 2026-10-16). Neither does the page's history: the portal appends a
// "Contribution Uploaded" event for a submit that never republishes, so a
// history row is not payload evidence (that mistake made a dropped write report
// success again, bd etsi-0ql). And the file link alone cannot tell either,
// because a same-name replacement legitimately keeps it identical.
//
// What does tell is the published OBJECT's own identity - its Last-Modified,
// ETag and size, read with a HEAD on the link (DocboxObject) - compared before
// and after the write. A first payload is the one case the link answers by
// itself: absent before, present after.

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// uploadIdentity is what a contribution publishes: the file link, and the
// identity of the object it points at.
type uploadIdentity struct {
	// Link is the published file (#Tabs_TabGeneral_hlinkFile); empty when the
	// contribution carries no payload at all.
	Link string
	// Object is the identity of the file the link points at; zero when there is
	// no link.
	Object DocboxObject
}

// advanced reports whether the published payload changed, which is the only
// evidence a write is allowed to claim:
//   - no link before and one after: a first payload;
//   - a different link: a different published file;
//   - the same link: the object behind it must have changed.
//
// Anything else means the portal did not republish, whatever its history says.
func (before uploadIdentity) advanced(after uploadIdentity) bool {
	switch {
	case before.Link == "":
		return after.Link != ""
	case after.Link == "":
		return false
	case after.Link != before.Link:
		return true
	default:
		return before.Object.Changed(after.Object)
	}
}

// uploadIdentityFromHTML reads the published link out of a contribution page. The
// object identity needs a HEAD on that link, so it is filled in separately.
func uploadIdentityFromHTML(pageHTML []byte) (uploadIdentity, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(pageHTML)))
	if err != nil {
		return uploadIdentity{}, fmt.Errorf("parsing contribution page HTML: %w", err)
	}
	identity := uploadIdentity{}
	if href, exists := doc.Find("#Tabs_TabGeneral_hlinkFile").Attr("href"); exists {
		identity.Link = href
	}
	return identity, nil
}

// publishedIdentity reads the payload identity from an already-fetched
// contribution page: the link, plus the identity of the object behind it when
// there is one. A link whose object cannot be read is an error rather than an
// unchanged payload, so an unverifiable write never looks like a drop.
func (s *TDocService) publishedIdentity(contributionID int, pageHTML []byte) (uploadIdentity, error) {
	identity, err := uploadIdentityFromHTML(pageHTML)
	if err != nil {
		return identity, err
	}
	if identity.Link == "" {
		return identity, nil
	}
	object, err := s.client.Documents().HeadDocboxObject(strconv.Itoa(contributionID), identity.Link)
	if err != nil {
		return identity, err
	}
	identity.Object = object
	return identity, nil
}
