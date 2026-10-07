// Package portal — download cache layout.
//
// The cache is a plain directory tree the user can browse (owner
// specification):
//
//	<root>/meetings/<YYYY-MM-DD>-<MeetingID>/<display-UID>.<ext>
//
// <root> is resolved by internal/config (CacheRoot) and passed in, so this
// package stays free of config/environment knowledge. A .zip artifact is
// extracted into a folder named after it and the archive is then removed, so a
// cached TDoc is either a file (<UID>.<ext>) or a directory (<UID>/).
package portal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pterm/pterm"
)

// cacheMeetingsDir is the subdirectory of the cache root holding per-meeting
// folders.
const cacheMeetingsDir = "meetings"

// cacheSingleDir collects downloads whose meeting could not be determined.
const cacheSingleDir = "single"

// cacheDateRe extracts the date part of a portal timestamp
// ("2006-01-02 15:04:05").
var cacheDateRe = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})`)

// meetingDirName builds "<YYYY-MM-DD>-<MeetingID>", falling back to just the ID
// when the meeting date is unknown so a lookup failure never loses a download.
func meetingDirName(startDate string, meetingID int) string {
	id := strconv.Itoa(meetingID)
	if m := cacheDateRe.FindStringSubmatch(strings.TrimSpace(startDate)); m != nil {
		return m[1] + "-" + id
	}
	return id
}

// cacheDirForMeeting returns (creating it) the cache directory of one meeting.
func cacheDirForMeeting(root, startDate string, meetingID int) (string, error) {
	return ensureCacheDir(filepath.Join(root, cacheMeetingsDir, meetingDirName(startDate, meetingID)))
}

// cacheSingleDirFor returns (creating it) the fallback directory for a download
// whose meeting could not be determined.
func cacheSingleDirFor(root string) (string, error) {
	return ensureCacheDir(filepath.Join(root, cacheSingleDir))
}

func ensureCacheDir(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("creating cache directory %s: %w", dir, err)
	}
	return dir, nil
}

// cachePathFor returns the cache path of a document: <dir>/<name><ext>.
func cachePathFor(dir, name, ext string) string {
	return filepath.Join(dir, name+ext)
}

// cacheNameFor picks the file name (without extension) for a downloaded TDoc:
// the official display UID, or "tdoc_<numeric id>" when it could not be
// resolved.
func cacheNameFor(displayUID, numericID string) string {
	if strings.TrimSpace(displayUID) != "" {
		return displayUID
	}
	return "tdoc_" + numericID
}

// findCachedArtifact reports whether this document is already cached, returning
// its path. A hit is either a file <dir>/<name>.* or a directory <dir>/<name>
// (an extracted archive whose .zip was removed). This is deliberately a simple
// presence check — the cache is user-visible and never auto-validated.
func findCachedArtifact(dir, name string) (string, bool) {
	if name == "" {
		return "", false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	prefix := name + "."
	for _, e := range entries {
		if e.IsDir() {
			if e.Name() == name {
				return filepath.Join(dir, e.Name()), true
			}
			continue
		}
		if strings.HasPrefix(e.Name(), prefix) {
			return filepath.Join(dir, e.Name()), true
		}
	}
	return "", false
}

// cacheManifestName is the derived metadata file inside each meeting folder.
const cacheManifestName = "manifest.json"

// cacheManifestSchema versions the manifest layout.
const cacheManifestSchema = 1

// CacheManifest documents one meeting's document set as it sits in the cache.
//
// It is DERIVED metadata, refreshed on every run — the files on disk stay the
// source of truth for cache hits, so a deleted or stale manifest can never make
// a missing file look present. What it adds is the mapping a consumer cannot
// reconstruct: official UID ↔ numeric DL-ID ↔ cached file name, plus the sizes
// (and, for freshly fetched payloads, the SHA-256 of the fetched bytes) that
// make a download verifiable after the fact.
//
type CacheManifest struct {
	Schema    int             `json:"schema"`
	Meeting   CacheMeeting    `json:"meeting"`
	Updated   string          `json:"updated"`
	Documents []CacheDocument `json:"documents"`
}

// CacheMeeting identifies the folder's meeting.
type CacheMeeting struct {
	ID        int    `json:"id"`
	TBID      int    `json:"tbid,omitempty"`
	Title     string `json:"title,omitempty"`
	StartDate string `json:"start_date,omitempty"`
	Directory string `json:"directory"`
}

// CacheDocument is one document's entry. Payload states what the portal holds
// ("file", "extracted" for a ZIP that was unpacked, or "none" for a
// payload-less contribution such as a Reserved report TDoc); Cached states what
// is on disk right now.
type CacheDocument struct {
	UID       string         `json:"uid"`
	ID        string         `json:"id"`
	Title     string         `json:"title,omitempty"`
	Type      string         `json:"type,omitempty"`
	Status    string         `json:"status,omitempty"`
	Payload   string         `json:"payload"`
	File      string         `json:"file,omitempty"`
	Download  *CacheTransfer `json:"download,omitempty"`
	Cached    *CacheCached   `json:"cached,omitempty"`
	PortalURL string         `json:"portal_url,omitempty"`
	DocboxURL string         `json:"docbox_url,omitempty"`
}

// CacheTransfer records the payload as it was fetched. It is written once, at
// download time, and never recomputed — for an extracted ZIP the archive is
// gone afterwards, so these are the only surviving facts about it.
type CacheTransfer struct {
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// CacheCached records what is on disk now: the file size, or for an extracted
// archive the total size of the folder.
type CacheCached struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Size    int64  `json:"size"`
	Present bool   `json:"present"`
}

// cacheManifestPath is the manifest location for a meeting folder.
func cacheManifestPath(dir string) string {
	return filepath.Join(dir, cacheManifestName)
}

// loadCacheManifest reads a meeting folder's manifest, returning an empty one
// when the file does not exist yet.
func loadCacheManifest(dir string) *CacheManifest {
	m := &CacheManifest{Schema: cacheManifestSchema}
	data, err := os.ReadFile(cacheManifestPath(dir))
	if err != nil {
		return m
	}
	if err := json.Unmarshal(data, m); err != nil {
		// A corrupt manifest is metadata, not data: start over rather than fail.
		return &CacheManifest{Schema: cacheManifestSchema}
	}
	m.Schema = cacheManifestSchema
	return m
}

// saveCacheManifest writes the manifest atomically (temp file + rename).
func saveCacheManifest(dir string, m *CacheManifest) error {
	m.Schema = cacheManifestSchema
	m.Updated = time.Now().UTC().Format(time.RFC3339)
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding cache manifest: %w", err)
	}
	data = append(data, '\n')

	tmp := cacheManifestPath(dir) + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return fmt.Errorf("writing cache manifest: %w", err)
	}
	if err := os.Rename(tmp, cacheManifestPath(dir)); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replacing cache manifest: %w", err)
	}
	return nil
}

// upsert replaces the entry for a document (matched by UID, or by numeric ID
// when the UID is unknown) and keeps the list ordered as it was.
func (m *CacheManifest) upsert(doc CacheDocument) {
	for i := range m.Documents {
		match := doc.UID != "" && m.Documents[i].UID == doc.UID
		if !match && doc.UID == "" {
			match = m.Documents[i].ID == doc.ID
		}
		if match {
			// Keep facts already recorded for this document (the transfer block,
			// and any URL the portal gave us earlier).
			if doc.Download == nil {
				doc.Download = m.Documents[i].Download
			}
			if doc.PortalURL == "" {
				doc.PortalURL = m.Documents[i].PortalURL
			}
			if doc.DocboxURL == "" {
				doc.DocboxURL = m.Documents[i].DocboxURL
			}
			if doc.Payload == "" {
				doc.Payload = m.Documents[i].Payload
			}
			m.Documents[i] = doc
			return
		}
	}
	m.Documents = append(m.Documents, doc)
}

// refreshCached re-reads the on-disk state of an entry: the size of the file, or
// the total size of an extracted folder, and whether it is still there at all.
func (e *CacheDocument) refreshCached(dir string) {
	if e.File == "" {
		return
	}
	path := filepath.Join(dir, e.File)
	info, err := os.Stat(path)
	if err != nil {
		e.Cached = &CacheCached{Path: e.File, Kind: "missing"}
		return
	}
	if info.IsDir() {
		var total int64
		_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}
			if fi, fiErr := d.Info(); fiErr == nil {
				total += fi.Size()
			}
			return nil
		})
		e.Cached = &CacheCached{Path: e.File, Kind: "dir", Size: total, Present: true}
		return
	}
	e.Cached = &CacheCached{Path: e.File, Kind: "file", Size: info.Size(), Present: true}
}

// updateCacheManifest merges one run into a meeting folder's manifest: the
// meeting identity, an entry for every document in the set (payload-less ones
// included), the transfer facts of this run, and a refresh of the on-disk state
// for every entry.
func updateCacheManifest(dir string, meeting CacheMeeting, docs []CacheDocument) error {
	m := loadCacheManifest(dir)
	if meeting.ID != 0 {
		m.Meeting = meeting
	} else if m.Meeting.Directory == "" {
		m.Meeting.Directory = filepath.Base(dir)
	}
	for _, doc := range docs {
		m.upsert(doc)
	}
	// Derive the on-disk state for every entry, including documents whose download
	// failed or was never attempted in this run: a reader must be able to tell
	// "nothing to download" from "cache damaged" no matter how the run went.
	for i := range m.Documents {
		if m.Documents[i].File == "" && m.Documents[i].Payload != "none" {
			if p, ok := findCachedArtifact(dir, cacheNameFor(m.Documents[i].UID, m.Documents[i].ID)); ok {
				m.Documents[i].File = filepath.Base(p)
			}
		}
		m.Documents[i].refreshCached(dir)
	}
	return saveCacheManifest(dir, m)
}

// cacheEntryFor builds a manifest entry from a scraped document and its download
// result (nil when the document was never attempted). Payload records what the
// portal holds: "file", "extracted" for an unpacked ZIP, "none" for a
// payload-less contribution, and "unknown" when we could not find out.
func cacheEntryFor(tdoc ScrapedTDoc, res *DownloadResult) CacheDocument {
	e := CacheDocument{
		UID: tdoc.UID, ID: tdoc.NumericID, Title: tdoc.Title,
		Type: tdoc.Type, Status: tdoc.Status,
	}
	if tdoc.NumericID != "" {
		e.PortalURL = ContributionViewerURL(tdoc.NumericID)
	}

	switch {
	case res == nil:
		e.Payload = "unknown"
	case res.Skipped:
		e.Payload = "none"
	case res.Extracted != "":
		e.Payload = "extracted"
		e.File = filepath.Base(res.Extracted)
	case res.FilePath != "":
		e.Payload = "file"
		e.File = filepath.Base(res.FilePath)
	default:
		e.Payload = "unknown"
	}

	if res != nil {
		e.DocboxURL = res.DocboxURL
		if res.SHA256 != "" && !res.Cached {
			e.Download = &CacheTransfer{Bytes: res.FileSize, SHA256: res.SHA256}
		}
	}
	return e
}

// sha256Of returns the hex digest of a payload.
func sha256Of(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// sniffExt guesses a file extension from the payload when the server did not
// provide a usable file name.
func sniffExt(data []byte) string {
	switch {
	case len(data) >= 4 && string(data[:4]) == "%PDF":
		return ".pdf"
	case len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && (data[2] == 3 || data[2] == 5):
		return ".zip"
	case len(data) >= 2 && data[0] == 'P' && data[1] == 'K':
		return ".docx"
	}
	return ""
}

// DownloadTDocToPath downloads a single contribution to an explicit file path
// and leaves the download cache untouched (the -o/--output mode). An existing
// file is returned as-is with Cached set — no network request — unless refresh
// is set. uidRef may be a display UID or a numeric ID.
func (d *MeetingDownloader) DownloadTDocToPath(uidRef, path string, refresh bool) (DownloadResult, error) {
	if strings.TrimSpace(path) == "" {
		return DownloadResult{}, fmt.Errorf("output path is empty")
	}
	if !refresh {
		if fi, err := os.Stat(path); err == nil && !fi.IsDir() {
			return DownloadResult{FilePath: path, FileSize: fi.Size(), Cached: true}, nil
		}
	}

	numericID := strings.TrimSpace(uidRef)
	displayUID := ""
	if !isDigits(numericID) {
		doc, err := d.client.Documents().ResolveUID(numericID)
		if err != nil {
			return DownloadResult{}, fmt.Errorf("resolving %s: %w", uidRef, err)
		}
		displayUID = doc.UID
		numericID = doc.NumericID
	}
	if displayUID == "" {
		displayUID = numericID
	}

	data, _, err := d.client.Documents().DownloadTDoc(numericID)
	if err != nil {
		return DownloadResult{}, err
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return DownloadResult{}, fmt.Errorf("writing %s: %w", path, err)
	}
	return DownloadResult{
		UID: displayUID, NumericID: numericID, FilePath: path,
		FileSize: int64(len(data)), IsZIP: isZIPFile(path),
	}, nil
}

// DownloadTDocToCache downloads a single contribution into the per-user cache
// and returns the result; Cached is set when it was already present (no network
// request in that case).
//
// uidRef may be a display UID (STQ(26)083009) or a numeric ID. The cache folder
// is per meeting, resolved from the contribution's own form; when the meeting
// cannot be determined the file lands in <root>/single/ rather than being lost.
// extract controls ZIP extraction, after which the archive is removed; refresh
// forces a re-download even if the artifact is cached.
func (d *MeetingDownloader) DownloadTDocToCache(cacheRoot, uidRef string, extract, refresh bool) (DownloadResult, error) {
	numericID := strings.TrimSpace(uidRef)
	displayUID := ""
	if !isDigits(numericID) {
		doc, err := d.client.Documents().ResolveUID(numericID)
		if err != nil {
			return DownloadResult{}, fmt.Errorf("resolving %s: %w", uidRef, err)
		}
		displayUID = doc.UID
		numericID = doc.NumericID
	}

	// Meeting context for the cache folder: the contribution form carries the
	// meeting FK and the committee TBID, and usually the display UID too.
	dir := ""
	meeting := CacheMeeting{}
	if n, convErr := strconv.Atoi(numericID); convErr == nil {
		if form, fErr := d.client.TDocs().fetchCreationForm(n); fErr == nil {
			meetingID, _ := meetingIDFromForm(form, n)
			tbid, _ := tbidFromForm(form, n)
			if displayUID == "" {
				displayUID = strings.TrimSpace(form.GetRawField("hidUID"))
			}
			if meetingID > 0 {
				startDate, title := "", ""
				if m, mErr := d.client.Meetings().GetMeeting(tbid, meetingID); mErr == nil {
					startDate, title = m.StartDate, m.Title
				}
				c, cErr := cacheDirForMeeting(cacheRoot, startDate, meetingID)
				if cErr != nil {
					return DownloadResult{}, cErr
				}
				dir = c
				meeting = CacheMeeting{ID: meetingID, TBID: tbid, Title: title, StartDate: startDate, Directory: filepath.Base(dir)}
			}
		}
	}
	if dir == "" {
		c, cErr := cacheSingleDirFor(cacheRoot)
		if cErr != nil {
			return DownloadResult{}, cErr
		}
		dir = c
	}

	// record merges a single document into the folder's manifest (best effort:
	// the manifest is derived metadata and never fails the download).
	record := func(res DownloadResult) {
		doc := CacheDocument{
			UID: res.UID, ID: res.NumericID,
			Payload: "file", File: filepath.Base(res.FilePath),
			PortalURL: ContributionViewerURL(res.NumericID), DocboxURL: res.DocboxURL,
		}
		if res.Extracted != "" {
			doc.Payload, doc.File = "extracted", filepath.Base(res.Extracted)
		}
		if res.SHA256 != "" {
			doc.Download = &CacheTransfer{Bytes: res.FileSize, SHA256: res.SHA256}
		}
		if err := updateCacheManifest(dir, meeting, []CacheDocument{doc}); err != nil {
			pterm.Warning.Printfln("  cache manifest not written: %v", err)
		}
	}

	name := cacheNameFor(displayUID, numericID)
	if !refresh {
		if p, ok := findCachedArtifact(dir, name); ok {
			res := DownloadResult{UID: displayUID, NumericID: numericID, FilePath: p, Cached: true}
			record(res)
			return res, nil
		}
	}

	data, filename, docboxURL, err := d.client.Documents().DownloadTDocWithURL(numericID)
	if err != nil {
		return DownloadResult{}, err
	}
	ext := filepath.Ext(filename)
	if ext == "" {
		ext = sniffExt(data)
	}
	outPath := cachePathFor(dir, name, ext)
	if err := os.WriteFile(outPath, data, 0644); err != nil {
		return DownloadResult{}, fmt.Errorf("writing %s: %w", outPath, err)
	}

	result := DownloadResult{
		UID: displayUID, NumericID: numericID, FilePath: outPath,
		FileSize: int64(len(data)), IsZIP: isZIPFile(outPath),
		SHA256: sha256Of(data), DocboxURL: docboxURL,
	}
	if extract && result.IsZIP {
		extractDir := strings.TrimSuffix(outPath, filepath.Ext(outPath))
		if err := ExtractZIP(outPath, extractDir); err != nil {
			result.Error = fmt.Sprintf("extract: %v", err)
		} else {
			result.Extracted = extractDir
			_ = os.Remove(outPath)
		}
	}
	record(result)
	return result, nil
}
