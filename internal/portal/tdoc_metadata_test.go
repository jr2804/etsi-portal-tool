package portal

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGetTDocMetadataCuratedSubset(t *testing.T) {
	form := formHTMLWith(map[string]string{
		"hidContributionId": "339450",
		"hidUID":            "STQ(26)082029",
		"hidTitle":          "Existing Title",
		"hidStatusValue":    "Noted",
		"hidEmpty":          "",
		"hidZero":           "0",
		"hidUnlisted":       "not part of the curated subset",
	})
	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, form)
	})
	client := newTestPortalClient(t, mux)

	meta, err := client.TDocs().GetTDocMetadata(339450)
	if err != nil {
		t.Fatalf("GetTDocMetadata: %v", err)
	}
	if len(meta) != 4 {
		t.Fatalf("len(meta) = %d, want 4 (empty/\"0\"/unlisted fields filtered): %v", len(meta), meta)
	}
	want := map[string]string{
		"contribution_id": "339450",
		"uid":             "STQ(26)082029",
		"title":           "Existing Title",
		"status":          "Noted",
	}
	for k, v := range want {
		if meta[k] != v {
			t.Errorf("meta[%q] = %q, want %q", k, meta[k], v)
		}
	}
}

// TestUploadFilePathUsesBaseName: the stored filename is the path's base name
// (both separators), the upload page is fetched with the contribution bound in
// the query string, and the bytes themselves go to the control's staging handler
// with that base name - the submit carries no file part (bd etsi-5xy). The file
// is opened before any portal traffic, so a missing file makes no HTTP calls.
func TestUploadFilePathUsesBaseName(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "report.docx")
	if err := writeTestFile(path); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// No client-side write gate any more: TDoc mutations must not consult
		// GetPermissions (its tokens are account-scoped, not per-meeting).
		t.Errorf("unexpected GetPermissions call: TDoc mutations must not gate on it")
		http.Error(w, "no gate expected", http.StatusInternalServerError)
	})
	chain := newUploadChainStub(t, map[string]string{"hidContributionId": "0"})
	page := &contributionPage{link: "https://docbox.etsi.org/docbox/report.pdf"}
	installContributionPage(mux, t, chain, page)
	chain.install(mux)
	client := newTestPortalClient(t, mux)

	filename, err := client.TDocs().UploadFilePath(339450, path)
	if err != nil {
		t.Fatalf("UploadFilePath: %v", err)
	}
	if filename != "report.docx" {
		t.Errorf("filename = %q, want report.docx", filename)
	}
	chain.assertChain(t, "339450")
	if got := chain.pageQueries[0].Get("TBID"); got != "275" {
		t.Errorf("upload page TBID = %q, want 275 (derived from contribution form)", got)
	}
	for _, part := range chain.stageParts {
		if part.Name == "file" {
			if part.Size != len("hello") {
				t.Errorf("staged bytes = %d, want %d (the file's own content)", part.Size, len("hello"))
			}
			return
		}
	}
	t.Error("no file part was staged")
}

func TestUploadFilePathMissingFileNoTraffic(t *testing.T) {
	posts := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		posts++
	})
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", func(w http.ResponseWriter, r *http.Request) {
		posts++
	})
	client := newTestPortalClient(t, mux)

	_, err := client.TDocs().UploadFilePath(339450, filepath.Join(t.TempDir(), "nope.docx"))
	if err == nil || !strings.Contains(err.Error(), "opening file") {
		t.Fatalf("err = %v, want 'opening file'", err)
	}
	if posts != 0 {
		t.Errorf("HTTP calls = %d, want 0 (file opened before any portal traffic)", posts)
	}
}

func writeTestFile(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte("hello"), 0o600)
}
