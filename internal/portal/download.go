// Package portal — meeting document download, ZIP extraction, and file access.
package portal

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/pterm/pterm"
)

// MeetingDownloader handles bulk download of meeting documents.
type MeetingDownloader struct {
	client *Client
}

// Meeting returns the MeetingDownloader service.
func (c *Client) Downloader() *MeetingDownloader {
	return &MeetingDownloader{client: c}
}

// DownloadOptions configures the download behaviour.
type DownloadOptions struct {
	// OutputDir is the directory to save files into (default: ./<meeting-id>_<tc>).
	// When CacheRoot is set and OutputDir is empty, the per-meeting cache
	// directory is used instead.
	OutputDir string
	// CacheRoot is the download cache root (config.CacheRoot). When set, files
	// are stored as <CacheRoot>/meetings/<YYYY-MM-DD>-<MeetingID>/<UID>.<ext>,
	// already-present documents are skipped without a network request, and
	// OutputDir (when given) overrides the cache location.
	CacheRoot string
	// ExtractZIP if true, automatically extracts ZIP archives after download
	// into a folder named after the archive, which is then removed. Callers
	// decide the default (the CLI extracts unless --no-extract is given).
	ExtractZIP bool
	// FilterType restricts to specific document types (Draft, Report, LSin, etc.)
	FilterType string
	// MaxDocs limits the number of documents to download (0 = unlimited).
	MaxDocs int
	// OpenAfter if true, opens the output directory after download.
	OpenAfter bool
	// Concurrency for parallel downloads (0 = sequential).
	Concurrency int
	// Overwrite existing files.
	Overwrite bool
}

// DownloadResult describes one downloaded document.
type DownloadResult struct {
	UID       string `json:"uid"`
	NumericID string `json:"numeric_id"`
	Title     string `json:"title"`
	FilePath  string `json:"file_path"`
	FileSize  int64  `json:"file_size"`
	IsZIP     bool   `json:"is_zip"`
	Extracted string `json:"extracted,omitempty"`
	// Cached marks a document that was already present (in the download cache or
	// an explicit output directory): no network request was made for it.
	Cached bool `json:"cached,omitempty"`
	// SHA256 is the digest of the payload fetched in this run (empty for cache
	// hits and for documents that were not fetched).
	SHA256 string `json:"sha256,omitempty"`
	// DocboxURL is the file URL the portal linked for this document. It is not
	// derivable from the ID (docbox names embed a truncated title slug), so it is
	// carried through and recorded in the cache manifest.
	DocboxURL string `json:"docbox_url,omitempty"`
	// Skipped marks a document that legitimately has no payload (e.g. a
	// Reserved report TDoc). It is not a failure and must not fail the run.
	Skipped    bool   `json:"skipped,omitempty"`
	SkipReason string `json:"skip_reason,omitempty"`
	Error      string `json:"error,omitempty"`
}

// DownloadMeetingTDocs downloads all TDocs for a given meeting.
// It first scrapes the TDoc list, then downloads each document with a progress bar.
func (d *MeetingDownloader) DownloadMeetingTDocs(tbid int, meetingID string, opts *DownloadOptions) ([]DownloadResult, error) {
	if opts == nil {
		opts = &DownloadOptions{}
	}

	// 1. Scrape the TDoc list for this meeting (meeting-scoped page: the
	// committee portlet ignores MeetingID and returns the whole committee).
	spinner := pterm.DefaultSpinner.WithRemoveWhenDone(false)
	spinner, _ = spinner.Start(fmt.Sprintf("Scraping TDoc list for meeting %s (TBID %d)...", meetingID, tbid))

	meetingIDInt, convErr := strconv.Atoi(meetingID)
	if convErr != nil {
		spinner.Fail(fmt.Sprintf("Invalid meeting ID: %v", convErr))
		return nil, fmt.Errorf("meeting ID must be a number, got %q", meetingID)
	}

	tdocs, err := d.client.Documents().ListTDocsForMeeting(meetingIDInt)
	if err != nil {
		spinner.Fail(fmt.Sprintf("Failed to list TDocs: %v", err))
		return nil, fmt.Errorf("listing TDocs for meeting %s: %w", meetingID, err)
	}

	if len(tdocs) == 0 {
		spinner.Warning("No TDocs found for this meeting.")
		return nil, nil
	}
	spinner.Success(fmt.Sprintf("Found %d TDocs for meeting %s (TBID %d)", len(tdocs), meetingID, tbid))

	// 2. Apply type filter.
	if opts.FilterType != "" {
		var filtered []ScrapedTDoc
		for _, t := range tdocs {
			if strings.EqualFold(t.Type, opts.FilterType) {
				filtered = append(filtered, t)
			}
		}
		tdocs = filtered
		pterm.Info.Printfln("Filtered to %d TDocs of type %q.", len(tdocs), opts.FilterType)
	}

	// 3. Apply max docs limit.
	if opts.MaxDocs > 0 && len(tdocs) > opts.MaxDocs {
		tdocs = tdocs[:opts.MaxDocs]
		pterm.Info.Printfln("Limited to %d TDocs.", len(tdocs))
	}

	// 4. Determine output directory.
	// Cache mode: no explicit output directory, so use the per-meeting cache
	// folder <root>/meetings/<YYYY-MM-DD>-<MeetingID>/.
	cacheMode := opts.CacheRoot != "" && opts.OutputDir == ""

	outDir := opts.OutputDir
	meetingTitle := ""
	meetingStartDate := ""
	switch {
	case cacheMode:
		startDate := ""
		if m, mErr := d.client.Meetings().GetMeeting(tbid, meetingIDInt); mErr == nil {
			startDate = m.StartDate
			meetingTitle = m.Title
		}
		meetingStartDate = startDate
		cached, cErr := cacheDirForMeeting(opts.CacheRoot, startDate, meetingIDInt)
		if cErr != nil {
			return nil, cErr
		}
		outDir = cached
		pterm.Info.Printfln("Cache: %s", outDir)
	case outDir == "":
		outDir = fmt.Sprintf("%s_%d", meetingID, tbid)
	}

	if err := os.MkdirAll(outDir, 0755); err != nil {
		return nil, fmt.Errorf("creating output directory %s: %w", outDir, err)
	}

	// 5. Download each document with a progress bar.
	results := make([]DownloadResult, 0, len(tdocs))

	// Count downloadable docs first.
	downloadable := 0
	for _, tdoc := range tdocs {
		if tdoc.NumericID != "" {
			downloadable++
		}
	}

	pb, _ := pterm.DefaultProgressbar.
		WithTotal(downloadable).
		WithTitle("Downloading documents").
		WithRemoveWhenDone(false).
		Start()

	for i, tdoc := range tdocs {
		if tdoc.NumericID == "" {
			pterm.Warning.Printfln("  [%d/%d] %s — no numeric ID, skipping", i+1, len(tdocs), tdoc.UID)
			continue
		}

		// Update progress bar title with current document.
		title := tdoc.Title
		if len(title) > 50 {
			title = title[:50] + "..."
		}
		pb.UpdateTitle(fmt.Sprintf("%s — %s", tdoc.UID, title))

		// Already-present check BEFORE any network request — in cache mode and in
		// an explicit output directory alike, so repeat runs (or -o runs into a
		// directory that already has the file) never re-download. The derived name
		// differs per mode: the cache uses the official UID, an -o directory keeps
		// the portal's tdoc_<id> naming.
		name := cacheNameFor(tdoc.UID, tdoc.NumericID)
		if !cacheMode {
			name = "tdoc_" + tdoc.NumericID
		}
		if !opts.Overwrite {
			if p, ok := findCachedArtifact(outDir, name); ok {
				results = append(results, DownloadResult{
					UID: tdoc.UID, NumericID: tdoc.NumericID, Title: tdoc.Title,
					FilePath: p, Cached: true,
				})
				pb.Increment()
				continue
			}
		}

		data, filename, docboxURL, err := d.client.Documents().DownloadTDocWithURL(tdoc.NumericID)
		if err != nil {
			// A contribution with no payload (e.g. a Reserved report TDoc) is a
			// normal outcome, not a failure: report it as skipped so scripts and
			// exit codes do not treat it as an error.
			if errors.Is(err, ErrNoPayload) {
				pterm.Info.Printfln("  [%d/%d] %s: skipped (no payload — %s)", i+1, len(tdocs), tdoc.UID, tdoc.Status)
				results = append(results, DownloadResult{
					UID: tdoc.UID, NumericID: tdoc.NumericID, Title: tdoc.Title,
					Skipped: true, SkipReason: "no payload",
				})
				pb.Increment()
				continue
			}
			pterm.Warning.Printfln("  [%d/%d] %s: FAILED — %v", i+1, len(tdocs), tdoc.UID, err)
			results = append(results, DownloadResult{
				UID: tdoc.UID, NumericID: tdoc.NumericID, Title: tdoc.Title,
				Error: err.Error(),
			})
			pb.Increment()
			continue
		}

		// Determine output file path: in cache mode name the file after the
		// official document number (<UID><ext>), otherwise keep the name the
		// server proposed.
		outPath := filepath.Join(outDir, filename)
		if cacheMode {
			ext := filepath.Ext(filename)
			if ext == "" {
				ext = sniffExt(data)
			}
			outPath = cachePathFor(outDir, name, ext)
		}

		// Avoid overwriting unless told otherwise (the pre-flight check above
		// normally catches this; this covers a name the check could not predict).
		if !opts.Overwrite {
			if _, err := os.Stat(outPath); err == nil {
				results = append(results, DownloadResult{
					UID: tdoc.UID, NumericID: tdoc.NumericID, Title: tdoc.Title,
					FilePath: outPath, FileSize: int64(len(data)), IsZIP: isZIPFile(outPath),
					Cached: true,
				})
				pb.Increment()
				continue
			}
		}

		if err := os.WriteFile(outPath, data, 0644); err != nil {
			pterm.Warning.Printfln("  [%d/%d] %s: WRITE ERROR — %v", i+1, len(tdocs), tdoc.UID, err)
			results = append(results, DownloadResult{
				UID: tdoc.UID, NumericID: tdoc.NumericID, Title: tdoc.Title,
				Error: err.Error(),
			})
			pb.Increment()
			continue
		}

		result := DownloadResult{
			UID: tdoc.UID, NumericID: tdoc.NumericID, Title: tdoc.Title,
			FilePath: outPath, FileSize: int64(len(data)), IsZIP: isZIPFile(filename),
			SHA256: sha256Of(data), DocboxURL: docboxURL,
		}

		// Extract ZIP files if requested; the archive is removed afterwards, so
		// a cached TDoc is either <UID>.<ext> or the extracted <UID>/ folder.
		if opts.ExtractZIP && isZIPFile(outPath) {
			extractDir := strings.TrimSuffix(outPath, filepath.Ext(outPath))
			if err := ExtractZIP(outPath, extractDir); err != nil {
				pterm.Warning.Printfln("  %s: EXTRACT ERROR — %v", filepath.Base(outPath), err)
				result.Error = fmt.Sprintf("extract: %v", err)
			} else {
				result.Extracted = extractDir
				if rmErr := os.Remove(outPath); rmErr != nil {
					pterm.Warning.Printfln("  %s: could not remove archive — %v", filepath.Base(outPath), rmErr)
				}
			}
		}

		results = append(results, result)
		pb.Increment()
	}

	// Stop progress bar.
	pb.Stop()

	// Cache mode keeps a derived manifest in the meeting folder: the complete
	// document set with the UID ↔ numeric ID ↔ file-name mapping, the transfer
	// facts of this run, and the current on-disk state. Failure to write it is
	// reported but never fails the download — it is metadata, the files are the
	// record.
	if cacheMode {
		entries := make([]CacheDocument, 0, len(tdocs))
		for _, tdoc := range tdocs {
			var res *DownloadResult
			for ri := range results {
				if results[ri].UID == tdoc.UID {
					res = &results[ri]
					break
				}
			}
			entries = append(entries, cacheEntryFor(tdoc, res))
		}
		meeting := CacheMeeting{
			ID: meetingIDInt, TBID: tbid, Title: meetingTitle,
			StartDate: meetingStartDate, Directory: filepath.Base(outDir),
		}
		if mErr := updateCacheManifest(outDir, meeting, entries); mErr != nil {
			pterm.Warning.Printfln("  cache manifest not written: %v", mErr)
		} else {
			pterm.Info.Printfln("Manifest: %s", cacheManifestPath(outDir))
		}
	}

	// Summary
	success := 0
	failed := 0
	skipped := 0
	cached := 0
	extracted := 0
	for _, r := range results {
		switch {
		case r.Error != "":
			failed++
		case r.Skipped:
			skipped++
		case r.Cached:
			cached++
		default:
			success++
		}
		if r.Extracted != "" {
			extracted++
		}
	}

	pterm.Success.Printfln("Downloaded %d documents (%d already cached), %d skipped (no payload), %d failed, %d archives extracted",
		success, cached, skipped, failed, extracted)
	pterm.Info.Printfln("Output: %s", outDir)

	// Open the output directory if requested.
	if opts.OpenAfter {
		if err := OpenDir(outDir); err != nil {
			pterm.Warning.Printfln("Could not open directory: %v", err)
		}
	}

	return results, nil
}

// ExtractZIP extracts a ZIP archive to the specified directory.
func ExtractZIP(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("opening ZIP: %w", err)
	}
	defer r.Close()

	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("creating destination: %w", err)
	}

	for _, f := range r.File {
		// Prevent path traversal.
		fpath := filepath.Join(destDir, f.Name)
		if !strings.HasPrefix(fpath, filepath.Clean(destDir)+string(os.PathSeparator)) {
			return fmt.Errorf("illegal file path: %s", fpath)
		}

		if f.FileInfo().IsDir() {
			os.MkdirAll(fpath, 0755)
			continue
		}

		// Create parent directories.
		if err := os.MkdirAll(filepath.Dir(fpath), 0755); err != nil {
			return fmt.Errorf("creating parent dir for %s: %w", fpath, err)
		}

		// Extract file.
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("opening %s in ZIP: %w", f.Name, err)
		}

		outFile, err := os.OpenFile(fpath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
		if err != nil {
			rc.Close()
			return fmt.Errorf("creating %s: %w", fpath, err)
		}

		_, err = io.Copy(outFile, rc)
		outFile.Close()
		rc.Close()
		if err != nil {
			return fmt.Errorf("writing %s: %w", fpath, err)
		}
	}

	return nil
}

// OpenDir opens a directory in the system's file manager.
func OpenDir(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", abs).Start()
	case "windows":
		// On Windows (WSL) we use cmd /c start or explorer.exe.
		return exec.Command("explorer.exe", abs).Start()
	default: // linux
		// Try xdg-open first.
		if err := exec.Command("xdg-open", abs).Start(); err == nil {
			return nil
		}
		// Fallback to just printing the path.
		fmt.Printf("Directory: %s\n", abs)
		return nil
	}
}

// OpenInBrowser opens a URL in the default browser.
func OpenInBrowser(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}

// isZIPFile checks if a filename has a .zip extension.
func isZIPFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".zip")
}

// WriteFileFromURL downloads a URL and saves it to a file.
func WriteFileFromURL(client *http.Client, url, destPath string, referer string) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	req.Header.Set("Accept", "application/pdf,application/*,*/*")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 50<<20))
	if err != nil {
		return err
	}

	return os.WriteFile(destPath, data, 0644)
}

// DefaultDownloadOptions returns sensible default options.
func DefaultDownloadOptions() *DownloadOptions {
	return &DownloadOptions{
		ExtractZIP:  false,
		MaxDocs:     0,
		Concurrency: 1,
		Overwrite:   false,
		OpenAfter:   false,
	}
}
