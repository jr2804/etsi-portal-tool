package portal

// Post-upload verification: the portal answers an upload it refuses with HTTP
// 200 and its own "An error occured during upload" page, and it appends an
// "Uploaded" history event whether or not it republishes - so neither the status
// code nor the page's history can tell success from a drop (bd etsi-bp6, bd
// etsi-0ql). The signal is the published object's own identity. These tests pin
// the outcomes of that check, plus the failure paths of the staging chain (bd
// etsi-5xy): a rejected stage must leave the contribution alone, and a rejected
// registration must not be followed by a submit.

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// contributionPage is the stub's view of a contribution: the payload link it
// publishes (empty = no payload), the identity of the object that link points
// at, how many upload events its history holds, and the committee/meeting fields
// the TBID read needs.
type contributionPage struct {
	link               string
	uploadRows         int
	objectLastModified string
	objectETag         string
	objectSize         int64
	committee          string // hidddlCommitte, default 275 (STQ)
	meeting            string // hidFkMeeting, default 84544
	extra              string // any further hidden inputs a test needs
	// dropWrite models the portal refusing the write: its history grows (the
	// portal appends an event anyway, bd etsi-0ql) but the published object stays
	// exactly as it was.
	dropWrite bool
}

// republished models the portal rewriting the published object: a new
// Last-Modified and ETag, which is what a real republish looks like.
func (p *contributionPage) republished() {
	p.objectLastModified = "Fri, 16 Oct 2026 10:00:00 GMT"
	p.objectETag = `"2"`
	p.objectSize = 79482
}

// html renders the contribution page.
func (p *contributionPage) html() string {
	link := ""
	if p.link != "" {
		link = fmt.Sprintf(`<a id="Tabs_TabGeneral_hlinkFile" href="%s">f</a>`, p.link)
	}
	rows := ""
	for range p.uploadRows {
		rows += `<tr><td>2026-10-16 09:00 GMT</td><td>Contribution <b>Uploaded</b></td><td>Someone</td></tr>`
	}
	committee, meeting := p.committee, p.meeting
	if committee == "" {
		committee = "275"
	}
	if meeting == "" {
		meeting = "84544"
	}
	return `<html><body><form action="ContributionCreation.aspx" method="post">` +
		`<input type="hidden" name="hidFkMeeting" value="` + meeting + `"/>` +
		`<input type="hidden" name="hidddlCommitte" value="` + committee + `"/>` +
		p.extra +
		`</form>` + link + `<table>` + rows + `</table></body></html>`
}

// installContributionPage serves the contribution page for the tbid/identity read
// and for the verification read, plus the published link's own HEAD. It appends
// an upload event when the chain's submit arrives, exactly as the portal does for
// a submit it refuses as well as one it takes - which is why a test that models a
// drop must leave the object identity alone. It returns the number of page reads.
func installContributionPage(mux *http.ServeMux, t *testing.T, chain *uploadChainStub, page *contributionPage) *int {
	t.Helper()
	reads := 0
	previous := chain.onSubmit
	chain.onSubmit = func() {
		if previous != nil {
			previous()
		}
		page.uploadRows++
		if !page.dropWrite {
			page.republished()
		}
	}
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("ContributionCreation.aspx %s, want GET only", r.Method)
		}
		reads++
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, page.html())
	})
	// docbox: the published object's identity (and a body for the download path).
	// One prefix pattern serves every link a test publishes, including a new name.
	// An unset identity still answers with a real one: a published object always
	// has one, and a test that wants it unreadable moves the link out of /docbox/.
	mux.HandleFunc("/docbox/", func(w http.ResponseWriter, r *http.Request) {
		lastModified, etag, size := page.objectLastModified, page.objectETag, page.objectSize
		if lastModified == "" && etag == "" && size == 0 {
			lastModified, etag, size = "Fri, 16 Oct 2026 08:32:14 GMT", `"1"`, 54810
		}
		w.Header().Set("Last-Modified", lastModified)
		w.Header().Set("ETag", etag)
		w.Header().Set("Content-Length", fmt.Sprint(size))
	})
	return &reads
}

// newUploadVerifyMux serves the whole upload flow: the contribution page plus the
// chain stub.
func newUploadVerifyMux(t *testing.T, chain *uploadChainStub, page *contributionPage) (*http.ServeMux, *int) {
	t.Helper()
	mux := http.NewServeMux()
	reads := installContributionPage(mux, t, chain, page)
	chain.install(mux)
	return mux, reads
}

// TestUploadFileSucceedsForFirstPayload: no payload before, one after - the link
// itself answers, because there was nothing there to compare an object with.
func TestUploadFileSucceedsForFirstPayload(t *testing.T) {
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	page := &contributionPage{}
	mux, reads := newUploadVerifyMux(t, chain, page)
	previous := chain.onSubmit
	chain.onSubmit = func() {
		if previous != nil {
			previous()
		}
		page.link = "https://docbox.etsi.org/docbox/report.docx"
		page.republished()
	}
	client := newTestPortalClient(t, mux)

	if err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x")); err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	chain.assertChain(t, "345607")
	// One read for the tbid/identity, one for the verification.
	if *reads != 2 {
		t.Errorf("contribution page GETs = %d, want 2", *reads)
	}
}

// TestUploadFileSucceedsForRepublishedObject: the payload already exists under the
// same name, and the portal rewrote the object - the replacement landed.
func TestUploadFileSucceedsForRepublishedObject(t *testing.T) {
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	page := &contributionPage{
		link:               "https://docbox.etsi.org/docbox/report.docx",
		uploadRows:         2,
		objectLastModified: "Fri, 16 Oct 2026 08:32:14 GMT",
		objectETag:         `"1"`,
		objectSize:         54810,
	}
	previous := chain.onSubmit
	chain.onSubmit = func() {
		if previous != nil {
			previous()
		}
		page.republished()
	}
	mux, _ := newUploadVerifyMux(t, chain, page)
	client := newTestPortalClient(t, mux)

	if err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x")); err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
}

// TestUploadFileFailsLoudlyWhenObjectNotRepublished is the case bd etsi-0ql
// found: the portal appended an "Uploaded" history event while leaving the
// published object exactly as it was. A history row is not payload evidence, so
// this must fail loudly instead of reporting success.
func TestUploadFileFailsLoudlyWhenObjectNotRepublished(t *testing.T) {
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	page := &contributionPage{
		link:               "https://docbox.etsi.org/docbox/report.docx",
		uploadRows:         2,
		objectLastModified: "Fri, 16 Oct 2026 08:32:14 GMT",
		objectETag:         `"1"`,
		objectSize:         54810,
	}
	// The portal appends the history event anyway, but never republishes.
	page.dropWrite = true
	mux, reads := newUploadVerifyMux(t, chain, page)
	client := newTestPortalClient(t, mux)

	err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x"))
	if err == nil {
		t.Fatal("expected the unrepublished write to fail loudly, got nil")
	}
	for _, want := range []string{"did not republish", "345607", "54810 bytes"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
	if *reads != 2 {
		t.Errorf("contribution page GETs = %d, want 2 (the check read the page after the write)", *reads)
	}
}

// TestUploadFileSucceedsWhenThePublishedNameChanges: a different minted name is a
// different published object, whatever its identity fields say.
func TestUploadFileSucceedsWhenThePublishedNameChanges(t *testing.T) {
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	page := &contributionPage{
		link:       "https://docbox.etsi.org/docbox/report.docx",
		uploadRows: 1,
		objectETag: `"1"`,
		objectSize: 54810,
	}
	previous := chain.onSubmit
	chain.onSubmit = func() {
		if previous != nil {
			previous()
		}
		page.link = "https://docbox.etsi.org/docbox/report-v2.docx"
	}
	mux, _ := newUploadVerifyMux(t, chain, page)
	client := newTestPortalClient(t, mux)

	if err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x")); err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
}

// A contribution that still carries no file at all keeps the older, more specific
// message.
func TestUploadFileFailsLoudlyWhenFileLinkMissing(t *testing.T) {
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	page := &contributionPage{}
	mux, _ := newUploadVerifyMux(t, chain, page)
	client := newTestPortalClient(t, mux)

	err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x"))
	if err == nil {
		t.Fatal("expected the silent drop to fail loudly, got nil")
	}
	for _, want := range []string{"carries no file", "dropped", "345607"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
}

// An object identity that cannot be read is not an unchanged payload: the write
// is unverifiable, which must be said rather than guessed.
func TestUploadFileFailsWhenTheObjectCannotBeRead(t *testing.T) {
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	page := &contributionPage{link: "https://docbox.etsi.org/gone/report.docx", objectETag: `"1"`}
	mux, _ := newUploadVerifyMux(t, chain, page)
	client := newTestPortalClient(t, mux)

	err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x"))
	if err == nil || !strings.Contains(err.Error(), "reading the published payload") {
		t.Fatalf("err = %v, want the unverifiable payload to be reported", err)
	}
}

func TestUploadFileVerificationErrorSurfaces(t *testing.T) {
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	page := &contributionPage{}
	reads := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		reads++
		if reads == 1 {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, page.html())
			return
		}
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	chain.install(mux)
	client := newTestPortalClient(t, mux)

	err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x"))
	if err == nil || !strings.Contains(err.Error(), "verifying the contribution page failed") {
		t.Fatalf("err = %v, want 'verifying the contribution page failed'", err)
	}
}

// A rejected submit is an error, never a success: the portal serves error pages
// as ordinary HTML, so the transport alone says nothing.
func TestUploadFileSubmitRejected(t *testing.T) {
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	chain.submitStatus = http.StatusInternalServerError
	page := &contributionPage{link: "https://docbox.etsi.org/docbox/report.docx", objectETag: `"1"`, uploadRows: 1}
	mux, _ := newUploadVerifyMux(t, chain, page)
	client := newTestPortalClient(t, mux)

	err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x"))
	if err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("err = %v, want HTTP 500 from the submit", err)
	}
}

// A rejected stage is reported as such and stops the chain before anything is
// submitted. The portal may still hold the bytes it wrote before failing, but
// nothing references them, so the contribution is untouched and the next attempt
// stages again rather than accumulating entries.
func TestUploadFileStageRejectedLeavesTheContributionAlone(t *testing.T) {
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	chain.stageStatus = http.StatusInternalServerError
	page := &contributionPage{link: "https://docbox.etsi.org/docbox/report.docx", objectETag: `"1"`, uploadRows: 1}
	mux, _ := newUploadVerifyMux(t, chain, page)
	client := newTestPortalClient(t, mux)

	err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x"))
	if err == nil || !strings.Contains(err.Error(), "staging the file") {
		t.Fatalf("err = %v, want 'staging the file'", err)
	}
	if len(chain.registerURLs) != 0 {
		t.Errorf("a registration postback ran after a failed stage (%v)", chain.registerURLs)
	}
	if len(chain.submitURLs) != 0 {
		t.Errorf("submit ran after a failed stage (%v)", chain.submitURLs)
	}
}

// A registration that fails after a successful stage stops the chain before the
// submit. The portal keeps the staged bytes in its own staging area unreferenced
// by the contribution - the state a later run has to recover from - so the tool
// must say which step stopped rather than report a bare failure.
func TestUploadFileRegistrationRejectedAfterStaging(t *testing.T) {
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	chain.registerStatus = http.StatusInternalServerError
	page := &contributionPage{link: "https://docbox.etsi.org/docbox/report.docx", objectETag: `"1"`, uploadRows: 1}
	mux, _ := newUploadVerifyMux(t, chain, page)
	client := newTestPortalClient(t, mux)

	err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x"))
	if err == nil || !strings.Contains(err.Error(), "registering the staged file") {
		t.Fatalf("err = %v, want 'registering the staged file'", err)
	}
	if len(chain.submitURLs) != 0 {
		t.Errorf("submit ran after a failed registration (%v)", chain.submitURLs)
	}
	if len(chain.stageParts) == 0 {
		t.Error("the bytes were not staged, so this is not the failure path it claims")
	}
}
