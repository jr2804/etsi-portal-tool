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
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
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
	if n, convErr := strconv.Atoi(numericID); convErr == nil {
		if form, fErr := d.client.TDocs().fetchCreationForm(n); fErr == nil {
			meetingID, _ := meetingIDFromForm(form, n)
			tbid, _ := tbidFromForm(form, n)
			if displayUID == "" {
				displayUID = strings.TrimSpace(form.GetRawField("hidUID"))
			}
			if meetingID > 0 {
				startDate := ""
				if m, mErr := d.client.Meetings().GetMeeting(tbid, meetingID); mErr == nil {
					startDate = m.StartDate
				}
				c, cErr := cacheDirForMeeting(cacheRoot, startDate, meetingID)
				if cErr != nil {
					return DownloadResult{}, cErr
				}
				dir = c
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

	name := cacheNameFor(displayUID, numericID)
	if !refresh {
		if p, ok := findCachedArtifact(dir, name); ok {
			return DownloadResult{UID: displayUID, NumericID: numericID, FilePath: p, Cached: true}, nil
		}
	}

	data, filename, err := d.client.Documents().DownloadTDoc(numericID)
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
	return result, nil
}
