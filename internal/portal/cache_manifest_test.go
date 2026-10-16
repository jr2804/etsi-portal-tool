package portal

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// The manifest is derived metadata: saving and loading it must round-trip, and
// a corrupt file must not break a download.
func TestCacheManifestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	m := &CacheManifest{
		Meeting: CacheMeeting{ID: 82821, TBID: 275, Title: "STQ#82-Plenary", StartDate: "2026-09-28 09:00:00", Directory: "2026-09-28-82821"},
		Documents: []CacheDocument{{
			UID: "STQ(26)083009", ID: "344976", Payload: "file", File: "STQ(26)083009.pdf",
			Download:  &CacheTransfer{Bytes: 24, SHA256: "deadbeef"},
			Cached:    &CacheCached{Path: "STQ(26)083009.pdf", Kind: "file", Size: 24, Present: true},
			PortalURL: ContributionViewerURL("344976"),
		}},
	}
	if err := saveCacheManifest(dir, m); err != nil {
		t.Fatalf("saveCacheManifest: %v", err)
	}
	if m.Updated == "" {
		t.Error("saveCacheManifest did not stamp Updated")
	}

	got := loadCacheManifest(dir)
	if got.Schema != cacheManifestSchema {
		t.Errorf("schema = %d, want %d", got.Schema, cacheManifestSchema)
	}
	if got.Meeting.ID != 82821 || got.Meeting.Directory != "2026-09-28-82821" {
		t.Errorf("meeting = %+v", got.Meeting)
	}
	if len(got.Documents) != 1 || got.Documents[0].Download == nil || got.Documents[0].Download.SHA256 != "deadbeef" {
		t.Errorf("documents = %+v", got.Documents)
	}

	// A corrupt manifest is metadata, not data: load must yield an empty one.
	if err := os.WriteFile(cacheManifestPath(dir), []byte("{not json"), 0644); err != nil {
		t.Fatal(err)
	}
	if broken := loadCacheManifest(dir); len(broken.Documents) != 0 {
		t.Errorf("corrupt manifest loaded %d documents, want 0", len(broken.Documents))
	}
}

// The cached block always describes what is on disk now: file size, folder
// total, and a mark when the artefact has gone.
func TestCacheManifestRefreshTracksDisk(t *testing.T) {
	dir := t.TempDir()

	// A file artefact.
	file := filepath.Join(dir, "STQ(26)083009.pdf")
	if err := os.WriteFile(file, []byte("0123456789"), 0644); err != nil {
		t.Fatal(err)
	}
	doc := CacheDocument{UID: "STQ(26)083009", ID: "344976", Payload: "file", File: "STQ(26)083009.pdf"}
	doc.refreshCached(dir)
	if doc.Cached == nil || doc.Cached.Kind != "file" || doc.Cached.Size != 10 || !doc.Cached.Present {
		t.Fatalf("file entry = %+v", doc.Cached)
	}

	// An extracted folder sums its children.
	sub := filepath.Join(dir, "STQ(26)083005")
	if err := os.MkdirAll(filepath.Join(sub, "inner"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{filepath.Join(sub, "a.docx"), filepath.Join(sub, "inner", "b.zip")} {
		if err := os.WriteFile(f, []byte("12345"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	folder := CacheDocument{UID: "STQ(26)083005", ID: "344431", Payload: "extracted", File: "STQ(26)083005"}
	folder.refreshCached(dir)
	if folder.Cached == nil || folder.Cached.Kind != "dir" || folder.Cached.Size != 10 || !folder.Cached.Present {
		t.Fatalf("folder entry = %+v", folder.Cached)
	}

	// Remove the file: the next refresh reports it as gone rather than dropping it.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	doc.refreshCached(dir)
	if doc.Cached == nil || doc.Cached.Present || doc.Cached.Kind != "missing" {
		t.Errorf("removed file entry = %+v", doc.Cached)
	}
}

func TestCacheEntryForPayloadStates(t *testing.T) {
	tdoc := ScrapedTDoc{UID: "STQ(26)083003", NumericID: "338669", Title: "Report", Type: "Report", Status: "Reserved"}

	cases := []struct {
		name        string
		res         *DownloadResult
		wantPayload string
		wantFile    string
		wantSHA     bool
	}{
		{"never attempted", nil, "unknown", "", false},
		{"no payload", &DownloadResult{UID: tdoc.UID, NumericID: tdoc.NumericID, Skipped: true}, "none", "", false},
		{"plain file", &DownloadResult{UID: tdoc.UID, NumericID: tdoc.NumericID, FilePath: "/cache/STQ(26)083003.doc", FileSize: 42, SHA256: "abc"}, "file", "STQ(26)083003.doc", true},
		{"extracted zip", &DownloadResult{UID: tdoc.UID, NumericID: tdoc.NumericID, FilePath: "/cache/STQ(26)083003.zip", Extracted: "/cache/STQ(26)083003", FileSize: 99, SHA256: "def"}, "extracted", "STQ(26)083003", true},
		{"cache hit keeps no transfer block", &DownloadResult{UID: tdoc.UID, NumericID: tdoc.NumericID, FilePath: "/cache/STQ(26)083003.doc", Cached: true}, "file", "STQ(26)083003.doc", false},
		{"failure", &DownloadResult{UID: tdoc.UID, NumericID: tdoc.NumericID, Error: "boom"}, "unknown", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := cacheEntryFor(tdoc, tc.res)
			if e.Payload != tc.wantPayload {
				t.Errorf("payload = %q, want %q", e.Payload, tc.wantPayload)
			}
			if e.File != tc.wantFile {
				t.Errorf("file = %q, want %q", e.File, tc.wantFile)
			}
			if (e.Download != nil) != tc.wantSHA {
				t.Errorf("download block present = %v, want %v", e.Download != nil, tc.wantSHA)
			}
			if e.ID != "338669" || e.PortalURL == "" {
				t.Errorf("entry lost its identity or portal URL: %+v", e)
			}
		})
	}
}

// A later run must not erase what an earlier one recorded: the transfer block of
// an extracted archive survives (the archive is gone) and new documents append.
func TestUpdateCacheManifestMergesRuns(t *testing.T) {
	dir := t.TempDir()
	meeting := CacheMeeting{ID: 82821, TBID: 275, StartDate: "2026-09-28 09:00:00", Directory: filepath.Base(dir)}

	if err := os.WriteFile(filepath.Join(dir, "STQ(26)083005.zip"), []byte("zipbytes"), 0644); err != nil {
		t.Fatal(err)
	}
	first := CacheDocument{
		UID: "STQ(26)083005", ID: "344431", Payload: "file", File: "STQ(26)083005.zip",
		Download: &CacheTransfer{Bytes: 8, SHA256: "keepme"},
	}
	if err := updateCacheManifest(dir, meeting, []CacheDocument{first}); err != nil {
		t.Fatalf("first updateCacheManifest: %v", err)
	}

	// Second run: the file is now a cache hit (no transfer facts) and a new
	// document appears.
	if err := os.WriteFile(filepath.Join(dir, "STQ(26)083006.doc"), []byte("docbytes"), 0644); err != nil {
		t.Fatal(err)
	}
	second := []CacheDocument{
		{UID: "STQ(26)083005", ID: "344431", Payload: "file", File: "STQ(26)083005.zip"},
		{UID: "STQ(26)083006", ID: "344432", Payload: "file", File: "STQ(26)083006.doc"},
	}
	if err := updateCacheManifest(dir, meeting, second); err != nil {
		t.Fatalf("second updateCacheManifest: %v", err)
	}

	m := loadCacheManifest(dir)
	if len(m.Documents) != 2 {
		t.Fatalf("documents = %d, want 2", len(m.Documents))
	}
	if m.Documents[0].Download == nil || m.Documents[0].Download.SHA256 != "keepme" {
		t.Errorf("transfer block was lost on merge: %+v", m.Documents[0].Download)
	}
	if m.Documents[0].Cached == nil || m.Documents[0].Cached.Size != 8 {
		t.Errorf("cached block not refreshed: %+v", m.Documents[0].Cached)
	}
	if m.Documents[1].UID != "STQ(26)083006" {
		t.Errorf("second document not appended: %+v", m.Documents[1])
	}
}

// A failed run must still report what is on disk: a reader has to be able to tell
// "nothing to download" from "cache damaged" regardless of how the run went.
func TestUpdateCacheManifestReportsDiskStateForUntouchedEntries(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "STQ(26)083004.doc"), []byte("0123456789"), 0644); err != nil {
		t.Fatal(err)
	}
	meeting := CacheMeeting{ID: 84544, TBID: 275, Directory: filepath.Base(dir)}

	// The run failed: no transfer facts at all, so the entry arrives without a File.
	err := updateCacheManifest(dir, meeting, []CacheDocument{
		{UID: "STQ(26)083004", ID: "342949", Payload: "unknown"},
		// A payload-less document has nothing to look for on disk.
		{UID: "STQ(26)083003", ID: "338669", Payload: "none"},
	})
	if err != nil {
		t.Fatalf("updateCacheManifest: %v", err)
	}

	m := loadCacheManifest(dir)
	if len(m.Documents) != 2 {
		t.Fatalf("documents = %d, want 2", len(m.Documents))
	}
	d := m.Documents[0]
	if d.File != "STQ(26)083004.doc" {
		t.Errorf("file = %q, want the artefact found on disk", d.File)
	}
	if d.Cached == nil || !d.Cached.Present || d.Cached.Size != 10 {
		t.Errorf("cached block = %+v, want the on-disk state", d.Cached)
	}
	if d.Payload != "unknown" {
		t.Errorf("payload = %q, want the run's honest \"unknown\"", d.Payload)
	}
	if none := m.Documents[1]; none.Cached != nil {
		t.Errorf("payload-less document reported a cached block: %+v", none.Cached)
	}
}

// End to end: a bulk cache run writes the manifest next to the documents, with
// the mapping a consumer cannot reconstruct (UID ↔ numeric ID ↔ file name), the
// fetched size and digest, and both URLs.
func TestBulkDownloadWritesCacheManifest(t *testing.T) {
	mux, _ := meetingDownloadStubs(t)
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"Id":84544,"TBId":275,"Title":"STQ#83-Plenary","StartDate":"2026-10-19 09:00:00"}]`)
	})
	client := newTestPortalClient(t, mux)
	root := t.TempDir()

	if _, err := client.Downloader().DownloadMeetingTDocs(275, "84544", &DownloadOptions{CacheRoot: root}); err != nil {
		t.Fatalf("DownloadMeetingTDocs: %v", err)
	}

	dir := filepath.Join(root, "meetings", "2026-10-19-84544")
	raw, err := os.ReadFile(cacheManifestPath(dir))
	if err != nil {
		t.Fatalf("manifest not written: %v", err)
	}
	var m CacheManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}
	if m.Schema != cacheManifestSchema || m.Meeting.ID != 84544 || m.Meeting.Title != "STQ#83-Plenary" {
		t.Errorf("meeting block = %+v (schema %d)", m.Meeting, m.Schema)
	}
	if len(m.Documents) != 1 {
		t.Fatalf("documents = %+v, want one entry", m.Documents)
	}
	d := m.Documents[0]
	if d.UID != "STQ(26)083009" || d.ID != "344976" || d.Payload != "file" || d.File != "STQ(26)083009.pdf" {
		t.Errorf("entry = %+v", d)
	}
	if d.Download == nil || d.Download.Bytes == 0 || d.Download.SHA256 == "" {
		t.Errorf("transfer facts missing: %+v", d.Download)
	}
	if d.Cached == nil || !d.Cached.Present || d.Cached.Kind != "file" {
		t.Errorf("cached facts missing: %+v", d.Cached)
	}
	if d.PortalURL == "" || d.DocboxURL == "" {
		t.Errorf("URLs missing: portal=%q docbox=%q", d.PortalURL, d.DocboxURL)
	}

	// A second run (all cache hits) keeps the manifest valid and refreshable.
	if _, err := client.Downloader().DownloadMeetingTDocs(275, "84544", &DownloadOptions{CacheRoot: root}); err != nil {
		t.Fatalf("second DownloadMeetingTDocs: %v", err)
	}
	second := loadCacheManifest(dir)
	if len(second.Documents) != 1 || second.Documents[0].Download == nil || second.Documents[0].Download.SHA256 == "" {
		t.Errorf("second run lost the transfer facts: %+v", second.Documents)
	}
}
