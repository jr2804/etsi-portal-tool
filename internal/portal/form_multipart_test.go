package portal

// The multipart builder must not send a field name twice. ASP.NET joins a
// repeated name with a comma, so writing both the page's own hidden value and
// the caller's produced hidContributionId="0,345607" and the upload page
// answered "No contribution Id found. Please select a contribution before
// uploading a file." (live, bd etsi-bp6). The fixtures here therefore carry
// the page's OWN defaults, which is what the real page does and what the
// earlier upload tests were missing - without them no duplicate could occur
// in a test, so the bug passed the suite.

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// uploadFormHTMLWith renders an upload page like the portal's: the form posts
// back to ContributionUpload.aspx?TBID=... with multipart encoding (the real
// page carries that action, which is why the tool uses form.Action).
func uploadFormHTMLWith(fields map[string]string) string {
	var b strings.Builder
	b.WriteString(`<html><body><form name="form1" method="post" action="./ContributionUpload.aspx?TBID=275" id="form1" enctype="multipart/form-data">`)
	for k, v := range fields {
		fmt.Fprintf(&b, `<input type="hidden" name="%s" value="%s"/>`, k, v)
	}
	b.WriteString(`</form></body></html>`)
	return b.String()
}

func TestPostFormMultipartOverridesRawFieldsWithCallerValues(t *testing.T) {
	// The fixture mirrors the real upload page: it ships its own
	// hidContributionId="0" and hidAction="0" that the caller must override.
	formHTML := uploadFormHTMLWith(map[string]string{
		"hidContributionId": "0",
		"hidAction":         "0",
		"hidFileName":       "",
		"hidTbId":           "0",
	})
	var values map[string][]string
	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionUpload.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.Method == http.MethodGet {
			fmt.Fprint(w, formHTML)
			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("ParseMultipartForm: %v", err)
			return
		}
		values = r.MultipartForm.Value
		// The real upload page re-renders its form in the response; parseForm
		// requires one.
		fmt.Fprint(w, `<html><body><form action="./ContributionUpload.aspx?TBID=275" method="post" enctype="multipart/form-data"></form></body></html>`)
	})
	client := newTestPortalClient(t, mux)

	uploadForm, err := client.Forms().FetchForm("https://portal.etsi.org/ngppapp/ContributionUpload.aspx?TBID=275")
	if err != nil {
		t.Fatalf("FetchForm: %v", err)
	}
	_, err = client.Forms().PostFormMultipart(uploadForm, map[string]string{
		"hidContributionId": "345607",
		"hidAction":         "UPLOAD",
		"hidFileName":       "report.docx",
		"hidUploadDoc":      "",
	}, "RadUploadContributionfile0", "report.docx", []byte("x"))
	if err != nil {
		t.Fatalf("PostFormMultipart: %v", err)
	}
	if values == nil {
		t.Fatal("no multipart values captured")
	}

	// No field name may appear twice: a repeat is comma-joined by the server.
	for name, v := range values {
		if len(v) != 1 {
			t.Errorf("field %q sent %d times (%q) - repeated multipart names are comma-joined", name, len(v), v)
		}
	}
	// The caller's value must win over the page's own default.
	for name, want := range map[string]string{
		"hidContributionId": "345607",
		"hidAction":         "UPLOAD",
		"hidFileName":       "report.docx",
	} {
		if got := values[name]; len(got) != 1 || got[0] != want {
			t.Errorf("%s = %q, want exactly [%q]", name, got, want)
		}
	}
	// The page's own field survives when the caller does not override it.
	if got := values["hidTbId"]; len(got) != 1 || got[0] != "0" {
		t.Errorf("hidTbId = %q, want [\"0\"] (page value kept when not overridden)", got)
	}
}

// TestUploadFilePostsTheUploadTrigger pins the submit button the page needs:
// WebForms runs hidUploadDoc's handler only when the button is posted.
func TestUploadFilePostsTheUploadTrigger(t *testing.T) {
	var uploadValues map[string][]string
	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, formHTMLWith(map[string]string{"hidFkMeeting": "82821", "hidddlCommitte": "275"})+
			`<a id="Tabs_TabGeneral_hlinkFile" href="https://docbox.etsi.org/report.pdf">f</a>`)
	})
	mux.HandleFunc("/ngppapp/ContributionUpload.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.Method == http.MethodGet {
			fmt.Fprint(w, uploadFormHTMLWith(map[string]string{
				"hidContributionId": "0", "hidAction": "0", "hidFileName": "",
			}))
			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("ParseMultipartForm: %v", err)
			return
		}
		uploadValues = r.MultipartForm.Value
		fmt.Fprint(w, `<html><body><form action="./ContributionUpload.aspx?TBID=275" method="post" enctype="multipart/form-data"></form></body></html>`)
	})
	client := newTestPortalClient(t, mux)

	if err := client.TDocs().UploadFile(339450, "report.docx", strings.NewReader("x")); err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	if _, ok := uploadValues["hidUploadDoc"]; !ok {
		t.Error("upload POST omits hidUploadDoc - the page's submit button that triggers the handler")
	}
	if got := uploadValues["hidContributionId"]; len(got) != 1 || got[0] != "339450" {
		t.Errorf("hidContributionId = %q, want exactly [\"339450\"]", got)
	}
}
