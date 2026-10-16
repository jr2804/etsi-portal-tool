package portal

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The slug-title dance must run in the portal's own order — set the title, upload,
// restore the title — with the title values the protocol requires (sanitised slug
// source for the upload, the ORIGINAL raw title for the restore), so the published
// name is minted from the slug title while the document's metadata ends unchanged.
func TestUploadFileWithTitleSetsUploadsRestores(t *testing.T) {
	var order []string
	edits := []map[string]string{}
	var uploaded bool

	mux := http.NewServeMux()
	formFor := func(title string) string {
		row := ""
		if uploaded {
			row = `<table><tr><td>2026-10-16 09:00 GMT</td><td>Contribution <b>Uploaded</b></td></tr></table>`
		}
		return `<html><body><form action="ContributionCreation.aspx" method="post">` +
			`<input type="hidden" name="hidTitle" value="` + title + `"/>` +
			`<input type="hidden" name="hidFkMeeting" value="84544"/>` +
			`<input type="hidden" name="hidddlCommitte" value="275"/>` +
			`</form><a id="Tabs_TabGeneral_hlinkFile" href="https://docbox.etsi.org/docbox/report.pdf">f</a>` + row +
			`</body></html>`
	}
	// The published object's identity, which moves when the portal republishes.
	mux.HandleFunc("/docbox/", func(w http.ResponseWriter, r *http.Request) {
		etag, size := `"1"`, "54810"
		if uploaded {
			etag, size = `"2"`, "79482"
		}
		w.Header().Set("Last-Modified", "Fri, 16 Oct 2026 08:32:14 GMT")
		w.Header().Set("ETag", etag)
		w.Header().Set("Content-Length", size)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil {
				t.Errorf("ParseForm: %v", err)
			}
			order = append(order, "edit")
			edits = append(edits, map[string]string{
				"hidTitle": r.PostForm.Get("hidTitle"),
			})
			fmt.Fprint(w, formFor(r.PostForm.Get("hidTitle")))
			return
		}
		// GET: the first fetch returns the ORIGINAL title; later fetches return
		// whatever was last set (as the portal would).
		title := "Considerations on a possible ETSI Plugtests event for Bluetooth LE Audio"
		if n := len(edits); n > 0 {
			title = edits[n-1]["hidTitle"]
		}
		fmt.Fprint(w, formFor(title))
	})
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[]`)
	})
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0"})
	chain.onSubmit = func() {
		order = append(order, "upload")
		uploaded = true
	}
	chain.install(mux)

	client := newTestPortalClient(t, mux)

	dir := t.TempDir()
	file := filepath.Join(dir, "report.docx")
	if err := os.WriteFile(file, []byte("docx bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	const slugTitle = "ETSI Plugtests Bluetooth LE Audio"
	if _, err := client.TDocs().UploadFilePathWithTitle(345607, file, slugTitle); err != nil {
		t.Fatalf("UploadFilePathWithTitle: %v", err)
	}

	if strings.Join(order, ",") != "edit,upload,edit" {
		t.Fatalf("request order = %v, want edit,upload,edit", order)
	}
	if len(edits) != 2 {
		t.Fatalf("edits = %d, want 2", len(edits))
	}
	if edits[0]["hidTitle"] != slugTitle {
		t.Errorf("upload-time title = %q, want the slug title %q", edits[0]["hidTitle"], slugTitle)
	}
	if edits[1]["hidTitle"] != "Considerations on a possible ETSI Plugtests event for Bluetooth LE Audio" {
		t.Errorf("restored title = %q, want the original", edits[1]["hidTitle"])
	}
	chain.assertChain(t, "345607")
}

// An empty-after-sanitising slug title is refused before anything is sent.
func TestUploadFileWithTitleRefusesEmptySlugTitle(t *testing.T) {
	client := newTestPortalClient(t, http.NewServeMux())
	err := client.TDocs().UploadFileWithTitle(345607, "x.docx", strings.NewReader("x"), "\u2122\u00ae")
	if err == nil || !strings.Contains(err.Error(), "slug title") {
		t.Fatalf("expected a slug-title error, got %v", err)
	}
}
