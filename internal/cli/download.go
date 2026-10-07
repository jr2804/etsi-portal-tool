// Package cli — meeting document download commands.
package cli

import (
	"fmt"
	"os"
	"strings"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

var (
	dlMeetingID string
	dlTC        string
	dlOutput    string
	dlNoExtract bool
	dlFilter    string
	dlMax       int
	dlOpen      bool
	dlOverwrite bool
)

var downloadCmd = &cobra.Command{
	Use:   "download",
	Short: "Download meeting documents and contributions",
	Long: `Download meeting documents and contributions in bulk.

Provides convenient access to meeting documents:
  - Download all TDocs for a meeting
  - Auto-extract ZIP archives (--extract)
  - Open the output folder after download (--open)
  - Filter by document type (--type)

Also extracts ZIP archives and opens documents/files.
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var downloadMeetingCmd = &cobra.Command{
	Use:   "meeting",
	Short: "Download all TDocs for a meeting",
	Long: `Download all technical documents (TDocs) for a meeting.

Scrapes the contribution list for the meeting and downloads each document.
By default everything is stored in the per-user download cache:

  ~/.cache/etsi-portal-tool/meetings/<YYYY-MM-DD>-<MeetingID>/<UID>.<ext>

Documents already in the cache are not downloaded again; ZIP archives are
extracted into a folder named after the archive, which is then removed.

-o/--output writes a one-off copy into that directory instead: the cache is
left untouched and files already present there are skipped unless --overwrite
is given.

Examples:

  # Download all TDocs for STQ#82-Plenary into the cache
  etsi-portal-tool download meeting -m 82821 -t STQ

  # Only Draft documents, keep the archives unextracted
  etsi-portal-tool download meeting -m 82821 -t STQ --type Draft --no-extract

  # Download to a custom directory instead of the cache
  etsi-portal-tool download meeting -m 82821 -t STQ -o ./stq82_docs

  # Re-download everything, ignoring the cache
  etsi-portal-tool download meeting -m 82821 -t STQ --overwrite

  # Limit to first 10 documents and open the folder afterwards
  etsi-portal-tool download meeting -m 82821 -t STQ --max 10 --open
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if dlMeetingID == "" || dlTC == "" {
			return fmt.Errorf("--meeting-id (-m) and --tc (-t) are required")
		}

		tbids, err := portal.ResolveTCs(dlTC)
		if err != nil {
			return err
		}
		if len(tbids) != 1 {
			return fmt.Errorf("exactly one TC required, got %d from %q", len(tbids), dlTC)
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		// Cache root: used unless an explicit output directory is given.
		cacheRoot := ""
		if dlOutput == "" {
			root, err := config.CacheRoot()
			if err != nil {
				return fmt.Errorf("resolving cache directory: %w", err)
			}
			cacheRoot = root
		}

		opts := &portal.DownloadOptions{
			OutputDir:  dlOutput,
			CacheRoot:  cacheRoot,
			ExtractZIP: !dlNoExtract,
			FilterType: dlFilter,
			MaxDocs:    dlMax,
			OpenAfter:  dlOpen,
			Overwrite:  dlOverwrite,
		}

		results, err := pc.Downloader().DownloadMeetingTDocs(tbids[0], dlMeetingID, opts)
		if err != nil {
			return fmt.Errorf("downloading meeting docs: %w", err)
		}

		if len(results) == 0 {
			Warning("No documents downloaded.")
			return nil
		}
		return nil
	},
}

var downloadExtractCmd = &cobra.Command{
	Use:   "extract [path]",
	Short: "Extract a downloaded ZIP archive",
	Long: `Extract a ZIP archive of meeting documents.

Examples:

  etsi-portal-tool download extract stq82_docs/tdoc_339450.zip
  etsi-portal-tool download extract stq82_docs/tdoc_339450.zip -o ./extracted
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		zipPath := args[0]
		destDir := dlOutput
		if destDir == "" {
			destDir = strings.TrimSuffix(zipPath, ".zip")
		}

		if err := portal.ExtractZIP(zipPath, destDir); err != nil {
			return fmt.Errorf("extracting %s: %w", zipPath, err)
		}
		pterm.Success.Printfln("Extracted %s → %s", zipPath, destDir)
		return nil
	},
}

var downloadOpenCmd = &cobra.Command{
	Use:   "open [path]",
	Short: "Open a downloaded file or folder",
	Long: `Open a downloaded document or folder in the default application.

On Windows, opens with the associated program (PDF reader, ZIP tool, etc.)
or opens the folder in Explorer.

Examples:

  etsi-portal-tool download open ./stq82_docs               # Open folder
  etsi-portal-tool download open ./stq82_docs/tdoc_339450    # Open file
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := args[0]

		// Check if path exists.
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("cannot open %s: %w", path, err)
		}

		if info.IsDir() {
			if err := portal.OpenDir(path); err != nil {
				return fmt.Errorf("opening directory: %w", err)
			}
			pterm.Success.Printfln("Opened folder: %s", path)
		} else {
			// Open file with system default.
			absPath, _ := filepathAbs(path)
			pterm.Info.Printfln("Opening: %s", absPath)
			portal.OpenInBrowser("file:///" + strings.ReplaceAll(absPath, `\`, `/`))
		}
		return nil
	},
}

var downloadListCmd = &cobra.Command{
	Use:   "list [directory]",
	Short: "List downloaded documents in a directory",
	Long: `List all downloaded meeting documents in a directory.
Shows file sizes, types, and extract status.

Examples:

  etsi-portal-tool download list ./stq82_docs
`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		// Default to the download cache, which is where this tool stores
		// documents; an explicit argument still wins.
		dir := "."
		if len(args) > 0 {
			dir = args[0]
		} else if root, err := config.CacheRoot(); err == nil {
			dir = root
		}

		entries, err := os.ReadDir(dir)
		if err != nil {
			return fmt.Errorf("reading directory %s: %w", dir, err)
		}

		pterm.DefaultSection.Println(fmt.Sprintf("Contents of %s", dir))

		headers := []string{"Name", "Size", "Type"}
		rows := make([][]string, 0, len(entries))
		for _, e := range entries {
			info, err := e.Info()
			if err != nil {
				continue
			}
			size := fmt.Sprintf("%d", info.Size())
			if info.Size() < 1024 {
				size = fmt.Sprintf("%dB", info.Size())
			} else if info.Size() < 1024*1024 {
				size = fmt.Sprintf("%.1fKB", float64(info.Size())/1024)
			} else {
				size = fmt.Sprintf("%.1fMB", float64(info.Size())/(1024*1024))
			}
			fType := "file"
			if e.IsDir() {
				fType = "dir"
			} else if strings.HasSuffix(strings.ToLower(e.Name()), ".zip") {
				fType = "zip"
			} else if strings.HasSuffix(strings.ToLower(e.Name()), ".pdf") {
				fType = "pdf"
			}
			rows = append(rows, []string{e.Name(), size, fType})
		}
		pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(append([][]string{headers}, rows...)).Render()
		return nil
	},
}

// filepathAbs is a helper that returns the absolute path while avoiding
// import cycle with filepath.
func filepathAbs(path string) (string, error) {
	// Use the absolute path from the current working directory.
	cwd, err := os.Getwd()
	if err != nil {
		return path, nil
	}
	if strings.HasPrefix(path, "/") || strings.Contains(path, ":\\") {
		return path, nil
	}
	return cwd + "/" + path, nil
}

func init() {
	// download meeting flags
	downloadMeetingCmd.Flags().StringVarP(&dlMeetingID, "meeting-id", "m", "", "Meeting ID (from meetings list, required)")
	downloadMeetingCmd.MarkFlagRequired("meeting-id")
	downloadMeetingCmd.Flags().StringVarP(&dlTC, "tc", "t", "", "Committee code or TBID (required)")
	downloadMeetingCmd.MarkFlagRequired("tc")
	downloadMeetingCmd.Flags().StringVarP(&dlOutput, "output", "o", "", "Write a one-off copy here instead of the cache (cache untouched; existing files skipped unless --overwrite)")
	downloadMeetingCmd.Flags().BoolVar(&dlNoExtract, "no-extract", false, "Keep ZIP archives instead of extracting them (default: extract and remove the archive)")
	downloadMeetingCmd.Flags().StringVar(&dlFilter, "type", "", "Filter by document type (Draft, Report, LSin, etc.)")
	downloadMeetingCmd.Flags().IntVar(&dlMax, "max", 0, "Max documents to download (0 = unlimited)")
	downloadMeetingCmd.Flags().BoolVar(&dlOpen, "open", false, "Open the output folder after download")
	downloadMeetingCmd.Flags().BoolVar(&dlOverwrite, "overwrite", false, "Ignore the cache and download again")
	downloadCmd.AddCommand(downloadMeetingCmd)

	// download extract flags
	downloadExtractCmd.Flags().StringVarP(&dlOutput, "output", "o", "", "Extraction directory (default: ZIP filename without .zip)")
	downloadCmd.AddCommand(downloadExtractCmd)

	// download open
	downloadCmd.AddCommand(downloadOpenCmd)

	// download list
	downloadCmd.AddCommand(downloadListCmd)

	RootCmd.AddCommand(downloadCmd)
}
