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
// page carries that action, which is why the tool uses form.Action), and the
// page renders the RadAsyncUpload control's own configuration - the two fields
// the staging request is built from (bd etsi-5xy).
func uploadFormHTMLWith(fields map[string]string) string {
	var b strings.Builder
	b.WriteString(`<html><body><form name="form1" method="post" action="./ContributionUpload.aspx?TBID=275" id="form1" enctype="multipart/form-data">`)
	for k, v := range fields {
		fmt.Fprintf(&b, `<input type="hidden" name="%s" value="%s"/>`, k, v)
	}
	b.WriteString(`</form><script type="text/javascript">`)
	b.WriteString(`Sys.WebForms.PageRequestManager._initialize('SearchFormScriptManager1', 'form1', ['tdivReloadFileNamePanel','','tRadAjaxManager1SU','']);`)
	b.WriteString(`$create(Telerik.Web.UI.RadAsyncUpload, {"_accessKey":"","_chunkSize":2097152,`)
	fmt.Fprintf(&b, `"_handlerUrl":"/ngppapp/Telerik.Web.UI.WebResource.axd?type=rau","_pageGUID":"11111111-2222-3333-4444-555555555555",`+
		`"_serializedConfiguration":"%s","_serializedConfigurationType":"%s"});`, stubSerializedConfig, stubSerializedConfigType)
	b.WriteString(`</script></body></html>`)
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

// TestUploadFilePostsTheUploadTrigger pins the submit the upload page needs:
// WebForms runs hidUploadDoc's handler only when that button is posted, and the
// submit carries the staged file's identity rather than the bytes - the page's
// own hidden values go as they are, because the contribution is bound by the
// query string (bd etsi-5xy).
func TestUploadFilePostsTheUploadTrigger(t *testing.T) {
	mux := http.NewServeMux()
	chain := newUploadChainStub(t, map[string]string{
		"hidContributionId": "0", "hidAction": "0", "hidFileName": "",
	})
	// The portal records the write: its page gains an upload event.
	page := &contributionPage{link: "https://docbox.etsi.org/docbox/report.pdf"}
	installContributionPage(mux, t, chain, page)
	chain.install(mux)
	client := newTestPortalClient(t, mux)

	if err := client.TDocs().UploadFile(339450, "report.docx", strings.NewReader("x")); err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	chain.assertChain(t, "339450")
	if got := chain.submitForm.Get("hidContributionId"); got != "0" {
		t.Errorf("submit hidContributionId = %q, want the page's own value (the query string binds the contribution)", got)
	}
}
