package portal

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cacheStubs builds a portal test server for the single-document cache path:
// the contribution form (which also carries the docbox link), the meeting
// lookup that provides the cache folder's date, and the docbox payload.
//
// It returns the mux, a counter of docbox hits (the number of real downloads)
// and the payload served.
func cacheStubs(t *testing.T, contentType string, payload []byte) (*http.ServeMux, *int, []byte) {
	t.Helper()
	hits := 0
	zipPayload := payload

	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body><form>`+
			`<input type="hidden" name="hidFkMeeting" value="82821" />`+
			`<input type="hidden" name="hidddlCommitte" value="275" />`+
			`<input type="hidden" name="hidUID" value="STQ(26)083009" />`+
			`<a id="Tabs_TabGeneral_hlinkFile" href="https://docbox.etsi.org/STQ/STQ/83/STQ-326v031.zip">file</a>`+
			`</form></body></html>`)
	})
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"Id":82821,"TBId":275,"Title":"STQ#82-Plenary","StartDate":"2026-09-28 09:00:00"}]`)
	})
	mux.HandleFunc("/STQ/STQ/83/STQ-326v031.zip", func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(zipPayload)
	})
	return mux, &hits, zipPayload
}

// A single-document download lands in the per-meeting cache folder, named after
// the official document number, and a second request is served from the cache
// without touching docbox again.
func TestDownloadTDocToCacheHitsOnSecondRun(t *testing.T) {
	mux, hits, _ := cacheStubs(t, "application/pdf", []byte("%PDF-1.7 fake"))
	client := newTestPortalClient(t, mux)
	root := t.TempDir()

	first, err := client.Downloader().DownloadTDocToCache(root, "344976", false, false)
	if err != nil {
		t.Fatalf("DownloadTDocToCache: %v", err)
	}
	wantPath := filepath.Join(root, "meetings", "2026-09-28-82821", "STQ(26)083009.pdf")
	if first.FilePath != wantPath {
		t.Errorf("path = %q, want %q", first.FilePath, wantPath)
	}
	if first.Cached {
		t.Error("first download reported Cached")
	}
	if *hits != 1 {
		t.Errorf("docbox hits = %d, want 1", *hits)
	}

	second, err := client.Downloader().DownloadTDocToCache(root, "344976", false, false)
	if err != nil {
		t.Fatalf("second DownloadTDocToCache: %v", err)
	}
	if !second.Cached {
		t.Error("second run did not report a cache hit")
	}
	if *hits != 1 {
		t.Errorf("docbox hits = %d after a cache hit, want still 1", *hits)
	}

	// refresh forces a fresh download.
	if _, err := client.Downloader().DownloadTDocToCache(root, "344976", false, true); err != nil {
		t.Fatalf("refresh DownloadTDocToCache: %v", err)
	}
	if *hits != 2 {
		t.Errorf("docbox hits = %d after --refresh, want 2", *hits)
	}
}

// ZIP payloads are extracted into a folder named after the archive, which is
// then removed; the extracted folder itself then counts as a cache hit.
func TestDownloadTDocToCacheExtractsAndRemovesArchive(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, err := zw.Create("STQ-326v031.docx")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("docx bytes")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	mux, hits, _ := cacheStubs(t, "application/zip", buf.Bytes())
	client := newTestPortalClient(t, mux)
	root := t.TempDir()

	res, err := client.Downloader().DownloadTDocToCache(root, "344976", true, false)
	if err != nil {
		t.Fatalf("DownloadTDocToCache: %v", err)
	}
	extractDir := filepath.Join(root, "meetings", "2026-09-28-82821", "STQ(26)083009")
	if res.Extracted != extractDir {
		t.Errorf("extracted = %q, want %q", res.Extracted, extractDir)
	}
	if _, err := os.Stat(filepath.Join(extractDir, "STQ-326v031.docx")); err != nil {
		t.Errorf("extracted file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "meetings", "2026-09-28-82821", "STQ(26)083009.zip")); !os.IsNotExist(err) {
		t.Errorf("archive still present after extraction (err=%v)", err)
	}

	again, err := client.Downloader().DownloadTDocToCache(root, "344976", true, false)
	if err != nil {
		t.Fatalf("second DownloadTDocToCache: %v", err)
	}
	if !again.Cached {
		t.Error("extracted folder was not treated as a cache hit")
	}
	if *hits != 1 {
		t.Errorf("docbox hits = %d, want 1 (extraction must not re-download)", *hits)
	}
}

// With -o/--output the cache stays untouched, and an existing target file is
// left alone (no network request) unless refresh is set — the behaviour the
// report workflow expects from the pre-cache tool.
func TestDownloadTDocToPathSkipsExisting(t *testing.T) {
	mux, hits, _ := cacheStubs(t, "application/pdf", []byte("%PDF-1.7 fake"))
	client := newTestPortalClient(t, mux)
	path := filepath.Join(t.TempDir(), "oneoff-083009.pdf")

	if err := os.WriteFile(path, []byte("previous copy"), 0644); err != nil {
		t.Fatal(err)
	}
	res, err := client.Downloader().DownloadTDocToPath("344976", path, false)
	if err != nil {
		t.Fatalf("DownloadTDocToPath: %v", err)
	}
	if !res.Cached {
		t.Error("existing file was not reported as already present")
	}
	if *hits != 0 {
		t.Errorf("payload fetches = %d, want 0 (no request for an existing file)", *hits)
	}
	if data, rErr := os.ReadFile(path); rErr != nil || string(data) != "previous copy" {
		t.Errorf("existing file changed: %v %q", rErr, data)
	}

	// refresh re-downloads over it.
	res, err = client.Downloader().DownloadTDocToPath("344976", path, true)
	if err != nil {
		t.Fatalf("DownloadTDocToPath refresh: %v", err)
	}
	if res.Cached {
		t.Error("refresh reported a cache hit")
	}
	if *hits != 1 {
		t.Errorf("payload fetches = %d after refresh, want 1", *hits)
	}
	if data, rErr := os.ReadFile(path); rErr != nil || !strings.HasPrefix(string(data), "%PDF") {
		t.Errorf("file not refreshed: %v %q", rErr, data)
	}
}

// With --no-extract the archive is kept as-is (still named after the UID).
func TestDownloadTDocToCacheKeepsArchiveWithoutExtract(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if _, err := zw.Create("inner.docx"); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	mux, _, _ := cacheStubs(t, "application/zip", buf.Bytes())
	client := newTestPortalClient(t, mux)
	root := t.TempDir()

	res, err := client.Downloader().DownloadTDocToCache(root, "344976", false, false)
	if err != nil {
		t.Fatalf("DownloadTDocToCache: %v", err)
	}
	if !strings.HasSuffix(res.FilePath, "STQ(26)083009.zip") {
		t.Errorf("path = %q, want a .zip artifact", res.FilePath)
	}
	if res.Extracted != "" {
		t.Errorf("extracted = %q, want none with extract=false", res.Extracted)
	}
	if _, err := os.Stat(res.FilePath); err != nil {
		t.Errorf("archive missing: %v", err)
	}
}
