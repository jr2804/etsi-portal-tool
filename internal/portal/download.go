// Package portal — meeting document download, ZIP extraction, and file access.
package portal

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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
	OutputDir string
	// ExtractZIP if true, automatically extracts ZIP archives after download.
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
	Error     string `json:"error,omitempty"`
}

// DownloadMeetingTDocs downloads all TDocs for a given meeting.
// It first scrapes the TDoc list, then downloads each document.
func (d *MeetingDownloader) DownloadMeetingTDocs(tbid int, meetingID string, opts *DownloadOptions) ([]DownloadResult, error) {
	if opts == nil {
		opts = &DownloadOptions{}
	}

	// 1. Scrape the TDoc list for this meeting.
	tdocs, err := d.client.Documents().ListTDocsHTTP(tbid, meetingID)
	if err != nil {
		return nil, fmt.Errorf("listing TDocs for meeting %s: %w", meetingID, err)
	}

	if len(tdocs) == 0 {
		fmt.Println("No TDocs found for this meeting.")
		return nil, nil
	}

	fmt.Printf("Found %d TDocs for meeting %s (TBID %d).\n", len(tdocs), meetingID, tbid)

	// 2. Apply type filter.
	if opts.FilterType != "" {
		var filtered []ScrapedTDoc
		for _, t := range tdocs {
			if strings.EqualFold(t.Type, opts.FilterType) {
				filtered = append(filtered, t)
			}
		}
		tdocs = filtered
		fmt.Printf("Filtered to %d TDocs of type %q.\n", len(tdocs), opts.FilterType)
	}

	// 3. Apply max docs limit.
	if opts.MaxDocs > 0 && len(tdocs) > opts.MaxDocs {
		tdocs = tdocs[:opts.MaxDocs]
		fmt.Printf("Limited to %d TDocs.\n", len(tdocs))
	}

	// 4. Determine output directory.
	outDir := opts.OutputDir
	if outDir == "" {
		outDir = fmt.Sprintf("%s_%d", meetingID, tbid)
	}

	if err := os.MkdirAll(outDir, 0755); err != nil {
		return nil, fmt.Errorf("creating output directory %s: %w", outDir, err)
	}

	// 5. Download each document.
	results := make([]DownloadResult, 0, len(tdocs))
	for i, tdoc := range tdocs {
		if tdoc.NumericID == "" {
			fmt.Printf("  [%d/%d] %s — no numeric ID, skipping\n", i+1, len(tdocs), tdoc.UID)
			continue
		}

		fmt.Printf("  [%d/%d] Downloading %s (%s)... ", i+1, len(tdocs), tdoc.UID, tdoc.Title[:min(len(tdoc.Title), 40)])
		data, filename, err := d.client.Documents().DownloadTDoc(tdoc.NumericID)
		if err != nil {
			fmt.Printf("FAILED: %v\n", err)
			results = append(results, DownloadResult{
				UID: tdoc.UID, NumericID: tdoc.NumericID, Title: tdoc.Title,
				Error: err.Error(),
			})
			continue
		}

		// Determine output file path.
		outPath := filepath.Join(outDir, filename)

		// Avoid overwriting unless told otherwise.
		if !opts.Overwrite {
			if _, err := os.Stat(outPath); err == nil {
				fmt.Printf("exists, skipping\n")
				results = append(results, DownloadResult{
					UID: tdoc.UID, NumericID: tdoc.NumericID, Title: tdoc.Title,
					FilePath: outPath, FileSize: int64(len(data)), IsZIP: isZIPFile(filename),
				})
				continue
			}
		}

		if err := os.WriteFile(outPath, data, 0644); err != nil {
			fmt.Printf("WRITE ERROR: %v\n", err)
			results = append(results, DownloadResult{
				UID: tdoc.UID, NumericID: tdoc.NumericID, Title: tdoc.Title,
				Error: err.Error(),
			})
			continue
		}

		result := DownloadResult{
			UID: tdoc.UID, NumericID: tdoc.NumericID, Title: tdoc.Title,
			FilePath: outPath, FileSize: int64(len(data)), IsZIP: isZIPFile(filename),
		}
		fmt.Printf("%d bytes\n", len(data))

		// Extract ZIP files if requested.
		if opts.ExtractZIP && isZIPFile(filename) {
			fmt.Printf("         Extracting %s... ", filename)
			extractDir := filepath.Join(outDir, strings.TrimSuffix(filename, ".zip"))
			if err := ExtractZIP(outPath, extractDir); err != nil {
				fmt.Printf("EXTRACT ERROR: %v\n", err)
				result.Error = fmt.Sprintf("extract: %v", err)
			} else {
				result.Extracted = extractDir
				fmt.Printf("→ %s\n", extractDir)
			}
		}

		results = append(results, result)
	}

	// Summary
	success := 0
	failed := 0
	extracted := 0
	for _, r := range results {
		if r.Error == "" {
			success++
		} else {
			failed++
		}
		if r.Extracted != "" {
			extracted++
		}
	}
	fmt.Printf("\nSummary: %d downloaded, %d failed, %d ZIPs extracted\n", success, failed, extracted)
	fmt.Printf("Output: %s\n", outDir)

	// Open the output directory if requested.
	if opts.OpenAfter {
		if err := OpenDir(outDir); err != nil {
			fmt.Printf("Warning: could not open directory: %v\n", err)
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
