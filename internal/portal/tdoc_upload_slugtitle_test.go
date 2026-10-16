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
	var uploadFilename, uploadSelected, uploadPrimaryKeys string

	mux := http.NewServeMux()
	formFor := func(title string) string {
		return `<html><body><form action="ContributionCreation.aspx" method="post">` +
			`<input type="hidden" name="hidTitle" value="` + title + `"/>` +
			`<input type="hidden" name="hidFkMeeting" value="84544"/>` +
			`<input type="hidden" name="hidddlCommitte" value="275"/>` +
			`</form><a id="Tabs_TabGeneral_hlinkFile" href="https://docbox.etsi.org/report.pdf">f</a></body></html>`
	}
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
	mux.HandleFunc("/ngppapp/ContributionUpload.aspx", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("ParseMultipartForm: %v", err)
			} else if fh, ok := r.MultipartForm.File["RadUploadContributionfile0"]; ok && len(fh) > 0 {
				uploadFilename = fh[0].Filename
			}
			order = append(order, "upload")
			fmt.Fprint(w, `<html><body><form action="ContributionUpload.aspx" method="post"></form></body></html>`)
			return
		}
		uploadSelected = r.URL.Query().Get("selected")
		uploadPrimaryKeys = r.URL.Query().Get("primarykeys")
		fmt.Fprint(w, `<html><body><form action="ContributionUpload.aspx" method="post" enctype="multipart/form-data"></form></body></html>`)
	})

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
	// The bytes must ride in the RadAsyncUpload control's own file part, and the
	// page must be fetched with the contribution bound in its query string.
	if uploadFilename != "report.docx" {
		t.Errorf("multipart file part filename = %q, want report.docx", uploadFilename)
	}
	if uploadSelected != "345607" || uploadPrimaryKeys != "345607" {
		t.Errorf("upload page query selected=%q primarykeys=%q, want both 345607", uploadSelected, uploadPrimaryKeys)
	}
}

// An empty-after-sanitising slug title is refused before anything is sent.
func TestUploadFileWithTitleRefusesEmptySlugTitle(t *testing.T) {
	client := newTestPortalClient(t, http.NewServeMux())
	err := client.TDocs().UploadFileWithTitle(345607, "x.docx", strings.NewReader("x"), "\u2122\u00ae")
	if err == nil || !strings.Contains(err.Error(), "slug title") {
		t.Fatalf("expected a slug-title error, got %v", err)
	}
}
