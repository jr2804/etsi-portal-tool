package portal

// Post-upload verification: the portal answers an upload it refuses with HTTP
// 200 and its own "An error occured during upload" page, so the transport says
// nothing. These tests pin the outcomes of the check - a first payload, a
// replacement the portal recorded, a replacement it dropped (bd etsi-bp6, bd
// etsi-hro) - plus the failure paths of the staging chain itself (bd etsi-5xy):
// a rejected stage must leave the contribution alone, and a rejected
// registration must not be followed by a submit.

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// contributionPage is the stub's view of a contribution: the payload link it
// publishes (empty = no payload), how many upload events its history holds, and
// the committee/meeting fields the TBID read needs.
type contributionPage struct {
	link       string
	uploadRows int
	committee  string // hidddlCommitte, default 275 (STQ)
	meeting    string // hidFkMeeting, default 84544
	extra      string // any further hidden inputs a test needs
}

// html renders the page.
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
// and for the verification read, and records an upload event when the chain's
// submit arrives - the portal's own record of a write it took. It returns the
// number of page reads, so a test can pin how many an upload makes.
func installContributionPage(mux *http.ServeMux, t *testing.T, chain *uploadChainStub, page *contributionPage) *int {
	t.Helper()
	reads := 0
	previous := chain.onSubmit
	chain.onSubmit = func() {
		if previous != nil {
			previous()
		}
		page.uploadRows++
	}
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("ContributionCreation.aspx %s, want GET only", r.Method)
		}
		reads++
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, page.html())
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

// TestUploadFileSucceedsForFirstPayload: no payload before, one after - the
// portal recorded the upload.
func TestUploadFileSucceedsForFirstPayload(t *testing.T) {
	var chain *uploadChainStub
	page := &contributionPage{link: "https://docbox.etsi.org/report.pdf", extra: `<input type="hidden" name="hidContributionId" value="0"/>`}
	mux := http.NewServeMux()
	chain = newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	reads := installContributionPage(mux, t, chain, page)
	// The portal both appends the history row and publishes the file.
	previous := chain.onSubmit
	chain.onSubmit = func() {
		previous()
		page.link = "https://docbox.etsi.org/report.docx"
	}
	chain.install(mux)
	client := newTestPortalClient(t, mux)

	if err := client.TDocs().UploadFile(339450, "report.docx", strings.NewReader("x")); err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	chain.assertChain(t, "339450")
	if *reads != 2 {
		t.Errorf("contribution page GETs = %d, want 2", *reads)
	}
	if got := chain.submitForm.Get("hidContributionId"); got != "0" {
		t.Errorf("submit hidContributionId = %q, want the page's own value (the query string binds the contribution)", got)
	}
}

// TestUploadFileSucceedsForRecordedReplacement: the payload already exists, and
// the portal appends an upload event - the replacement landed.
func TestUploadFileSucceedsForRecordedReplacement(t *testing.T) {
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	page := &contributionPage{link: "https://docbox.etsi.org/report.docx", uploadRows: 2}
	mux, _ := newUploadVerifyMux(t, chain, page)
	client := newTestPortalClient(t, mux)

	if err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x")); err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
}

// TestUploadFileFailsLoudlyWhenReplacementDropped: the payload exists and the
// portal changed nothing - the write was ignored, and calling that success is the
// bug this check exists for. The portal's own refusal page answers 200, so
// nothing else in the exchange can tell.
func TestUploadFileFailsLoudlyWhenReplacementDropped(t *testing.T) {
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	page := &contributionPage{link: "https://docbox.etsi.org/report.pdf", uploadRows: 2}
	mux, reads := newUploadVerifyMux(t, chain, page)
	// Undo the history row the helper would append: this portal drops the write.
	chain.onSubmit = nil
	client := newTestPortalClient(t, mux)

	err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x"))
	if err == nil {
		t.Fatal("expected the dropped replacement to fail loudly, got nil")
	}
	for _, want := range []string{"unchanged", "ignored the write", "345607"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
	if *reads != 2 {
		t.Errorf("contribution page GETs = %d, want 2 (the check read the page after the write)", *reads)
	}
}

// A contribution that still carries no file at all keeps the older, more
// specific message.
func TestUploadFileFailsLoudlyWhenFileLinkMissing(t *testing.T) {
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0", "hidAction": "0"})
	page := &contributionPage{}
	mux, _ := newUploadVerifyMux(t, chain, page)
	chain.onSubmit = nil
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
	page := &contributionPage{link: "https://docbox.etsi.org/report.docx", uploadRows: 1}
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
	page := &contributionPage{link: "https://docbox.etsi.org/report.docx", uploadRows: 1}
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
	page := &contributionPage{link: "https://docbox.etsi.org/report.docx", uploadRows: 1}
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
