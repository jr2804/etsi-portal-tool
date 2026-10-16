package portal

// The contribution page's payload identity (bd etsi-hro).
//
// An upload the portal drops leaves the page exactly as it was, and the portal
// answers HTTP 200 either way, so the transport says nothing: a refused submit
// renders the server's own `alert('An Error occured during upload !')` page
// (verified live 2026-10-16, 345607). What a success check can rely on is the
// page's own record of the payload - the file link it publishes (absent until a
// payload exists) and the upload events in its history table, which only a real
// attach appends. Reading that before and after the write is what stops a
// dropped replacement from being reported as success.

import (
	"fmt"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// uploadIdentity is what a contribution page says about its payload.
type uploadIdentity struct {
	// Link is the published file (#Tabs_TabGeneral_hlinkFile); empty when the
	// contribution carries no payload at all.
	Link string
	// UploadRows counts the history table's "Contribution Uploaded" events.
	UploadRows int
}

// advanced reports whether the portal recorded anything: a first payload, a
// different published file, or a new upload event. Anything else means the write
// was dropped.
func (before uploadIdentity) advanced(after uploadIdentity) bool {
	return after.Link != before.Link || after.UploadRows > before.UploadRows
}

// uploadIdentityFromHTML reads the identity out of a contribution page.
func uploadIdentityFromHTML(pageHTML []byte) (uploadIdentity, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(pageHTML)))
	if err != nil {
		return uploadIdentity{}, fmt.Errorf("parsing contribution page HTML: %w", err)
	}
	identity := uploadIdentity{}
	if href, exists := doc.Find("#Tabs_TabGeneral_hlinkFile").Attr("href"); exists {
		identity.Link = href
	}
	doc.Find("td").Each(func(_ int, cell *goquery.Selection) {
		if strings.Contains(cell.Text(), "Contribution Uploaded") {
			identity.UploadRows++
		}
	})
	return identity, nil
}
