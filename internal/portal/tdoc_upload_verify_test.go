package portal

// Post-upload verification (bd etsi-bp6): the portal accepted the upload
// multipart POST for a Reserved contribution with an ordinary 200 form and
// never attached the file, so the POST alone must not be reported as success.
// These tests pin the three outcomes of the verification read: file link
// present (success), file link absent (loud "dropped" error), and the
// verification read itself failing ("uploaded but could not verify"), plus
// the non-200 upload response guard in PostFormMultipart.

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// uploadVerifyFormHTML renders a contribution page with the hidden fields the
// upload path needs; fileLink selects whether the page carries the payload
// link (present exactly when the portal linked a file).
func uploadVerifyFormHTML(fileLink bool) string {
	link := ""
	if fileLink {
		link = `<a id="Tabs_TabGeneral_hlinkFile" href="https://docbox.etsi.org/STQ/STQ/05-CONTRIBUTIONS/2026/report.pdf">f</a>`
	}
	return `<html><body><form action="ContributionCreation.aspx" method="post">` +
		`<input type="hidden" name="hidFkMeeting" value="84544"/>` +
		`<input type="hidden" name="hidddlCommitte" value="275"/>` +
		`</form>` + link + `</body></html>`
}

// newUploadVerifyMux serves the upload flow. creationGET is called for every
// GET of the contribution page (the tbid fetch and the post-upload
// verification); uploadPOSTStatus is the HTTP status the upload POST answers
// with (200 in every real observed case).
func newUploadVerifyMux(t *testing.T, creationGET func(call int, w http.ResponseWriter), uploadPOSTStatus int) (*http.ServeMux, *int) {
	creationGETs := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("ContributionCreation.aspx %s, want GET only", r.Method)
		}
		creationGETs++
		creationGET(creationGETs, w)
	})
	mux.HandleFunc("/ngppapp/ContributionUpload.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.Method == http.MethodPost && uploadPOSTStatus != http.StatusOK {
			http.Error(w, "upload rejected", uploadPOSTStatus)
			return
		}
		fmt.Fprint(w, `<html><body><form action="ContributionUpload.aspx" method="post"></form></body></html>`)
	})
	return mux, &creationGETs
}

func TestUploadFileSucceedsWhenFileLinkPresent(t *testing.T) {
	mux, creationGETs := newUploadVerifyMux(t, func(call int, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, uploadVerifyFormHTML(true))
	}, http.StatusOK)
	client := newTestPortalClient(t, mux)

	if err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x")); err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	// One GET for the TBID fetch, one for the post-upload verification.
	if *creationGETs != 2 {
		t.Errorf("contribution page GETs = %d, want 2 (tbid + verification)", *creationGETs)
	}
}

func TestUploadFileFailsLoudlyWhenFileLinkMissing(t *testing.T) {
	mux, _ := newUploadVerifyMux(t, func(call int, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, uploadVerifyFormHTML(false))
	}, http.StatusOK)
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
	// First GET (TBID fetch) succeeds; the verification GET blows up.
	mux, _ := newUploadVerifyMux(t, func(call int, w http.ResponseWriter) {
		if call == 1 {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, uploadVerifyFormHTML(false))
			return
		}
		http.Error(w, "boom", http.StatusInternalServerError)
	}, http.StatusOK)
	client := newTestPortalClient(t, mux)

	err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x"))
	if err == nil || !strings.Contains(err.Error(), "verifying the contribution page failed") {
		t.Fatalf("err = %v, want 'verifying the contribution page failed'", err)
	}
}

func TestUploadFileUploadResponseNon200(t *testing.T) {
	mux, _ := newUploadVerifyMux(t, func(call int, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, uploadVerifyFormHTML(true))
	}, http.StatusInternalServerError)
	client := newTestPortalClient(t, mux)

	err := client.TDocs().UploadFile(345607, "report.docx", strings.NewReader("x"))
	if err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("err = %v, want HTTP 500 from the upload POST", err)
	}
}
