package portal

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// meetingDownloadStubs serves the meeting-scoped contribution list (one row),
// the contribution viewer page carrying the docbox link, and the payload.
// It returns the mux and the number of payload fetches.
func meetingDownloadStubs(t *testing.T) (*http.ServeMux, *int) {
	t.Helper()
	payloadHits := 0

	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionSearchForm.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<table><tr class="rgRow">`+
			`<td><span class="gridChkBox" contribStatus="Available" pk="344976"></span></td>`+
			`<td><a>STQ(26)083009</a></td>`+
			`<td>Draft - M-Measure framework</td><td>Available</td><td>Acme</td><td>Draft</td></tr></table>`)
	})
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body><a id="Tabs_TabGeneral_hlinkFile" href="https://docbox.etsi.org/STQ/STQ/83/report.pdf">file</a></body></html>`)
	})
	mux.HandleFunc("/STQ/STQ/83/report.pdf", func(w http.ResponseWriter, r *http.Request) {
		payloadHits++
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("%PDF-1.7 payload"))
	})
	return mux, &payloadHits
}

// With -o/--output the cache is untouched and an existing file in that
// directory is skipped unless --overwrite is given — the behaviour users
// expect from the pre-cache tool.
func TestDownloadMeetingTDocsOutputDirSkipsExistingUnlessOverwrite(t *testing.T) {
	mux, payloadHits := meetingDownloadStubs(t)
	client := newTestPortalClient(t, mux)
	dir := t.TempDir()

	// The name the downloader derives in --output mode (server file name).
	existing := filepath.Join(dir, "tdoc_344976.pdf")
	if err := os.WriteFile(existing, []byte("%PDF old"), 0644); err != nil {
		t.Fatal(err)
	}

	res, err := client.Downloader().DownloadMeetingTDocs(275, "84544", &DownloadOptions{OutputDir: dir})
	if err != nil {
		t.Fatalf("DownloadMeetingTDocs: %v", err)
	}
	if *payloadHits != 0 {
		t.Errorf("payload fetches = %d, want 0 (existing file must be skipped)", *payloadHits)
	}
	if len(res) != 1 || res[0].FilePath != existing {
		t.Errorf("results = %+v, want the existing file untouched", res)
	}
	if data, rErr := os.ReadFile(existing); rErr != nil || string(data) != "%PDF old" {
		t.Errorf("existing file was modified: %v %q", rErr, data)
	}

	// --overwrite re-downloads into that directory.
	res, err = client.Downloader().DownloadMeetingTDocs(275, "84544", &DownloadOptions{OutputDir: dir, Overwrite: true})
	if err != nil {
		t.Fatalf("DownloadMeetingTDocs --overwrite: %v", err)
	}
	if *payloadHits != 1 {
		t.Errorf("payload fetches = %d after --overwrite, want 1", *payloadHits)
	}
	if len(res) != 1 || res[0].Cached {
		t.Errorf("results = %+v, want a fresh download", res)
	}
}
