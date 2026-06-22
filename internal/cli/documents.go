// Package cli — documents commands.
package cli

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/jan-reimes/etsi-portal-tool/internal/portal"
	"github.com/spf13/cobra"
)

var (
	docMeetingID int
	docTC        string
	docSubTB     int
	docUID       string
	docOutput    string
)

var documentsCmd = &cobra.Command{
	Use:     "documents",
	Aliases: []string{"document", "doc", "tdoc"},
	Short:   "List and download technical documents (TDocs)",
	Long: `List and download technical documents from ETSI meetings.

Subcommands:

  list        List TDocs for a meeting
  download    Download a TDoc by UID
  url         Print the download URL for a TDoc
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var documentsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List TDocs for a meeting",
	Long: `List all technical documents (TDocs) for a meeting.

Examples:

  etsi-portal-tool documents list --meeting-id 12345 --tc 275
  etsi-portal-tool documents list -m 12345 -t STQ --sub-tb 634
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		tbids, err := portal.ResolveTCs(docTC)
		if err != nil {
			return err
		}
		if len(tbids) != 1 {
			return fmt.Errorf("documents list requires exactly one TC, got %d from %q", len(tbids), docTC)
		}
		docTBID := tbids[0]

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		if docSubTB == 0 {
			docSubTB = docTBID
		}

		tdocs, err := pc.Documents().ListTDocs(docTBID, docSubTB, docMeetingID)
		if err != nil {
			return fmt.Errorf("listing TDocs: %w", err)
		}

		if len(tdocs) == 0 {
			fmt.Println("No documents found.")
			return nil
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintf(w, "UID\tTitle\tSource\tAgenda\tDate\n")
		fmt.Fprintf(w, "---\t-----\t------\t------\t----\n")
		for _, doc := range tdocs {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
				doc.UID, truncateString(doc.Title, 60), doc.Source, doc.AgendaItem, doc.Date)
		}
		w.Flush()

		fmt.Fprintf(os.Stderr, "\n%d document(s) found.\n", len(tdocs))
		return nil
	},
}

var documentsDownloadCmd = &cobra.Command{
	Use:   "download [uid]",
	Short: "Download a TDoc by UID",
	Long: `Download a technical document by its UID.

Examples:

  etsi-portal-tool documents download 12345
  etsi-portal-tool documents download 12345 --output report.pdf
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		uid := args[0]

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		data, filename, err := pc.Documents().DownloadTDoc(uid)
		if err != nil {
			return fmt.Errorf("downloading TDoc %s: %w", uid, err)
		}

		outPath := docOutput
		if outPath == "" {
			outPath = filename
		}

		if err := os.WriteFile(outPath, data, 0644); err != nil {
			return fmt.Errorf("writing %s: %w", outPath, err)
		}

		fmt.Fprintf(os.Stderr, "Downloaded TDoc %s → %s (%d bytes)\n", uid, outPath, len(data))
		return nil
	},
}

var documentsURLCmd = &cobra.Command{
	Use:   "url [uid]",
	Short: "Print the download URL for a TDoc",
	Long: `Print the portal download URL for a TDoc by UID.

Example:

  etsi-portal-tool documents url 12345
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println(portal.DownloadURL(args[0]))
		return nil
	},
}

func init() {
	// documents list flags
	documentsListCmd.Flags().IntVarP(&docMeetingID, "meeting-id", "m", 0, "Meeting ID (required)")
	documentsListCmd.MarkFlagRequired("meeting-id")
	documentsListCmd.Flags().StringVarP(&docTC, "tc", "t", "", "Committee: TBID, short code, or comma-separated (required)")
	documentsListCmd.MarkFlagRequired("tc")
	documentsListCmd.Flags().IntVarP(&docSubTB, "sub-tb", "s", 0, "Sub-TB ID (defaults to TC)")

	// documents download flags
	documentsDownloadCmd.Flags().StringVarP(&docOutput, "output", "o", "", "Output file path (default: auto)")

	documentsCmd.AddCommand(documentsListCmd)
	documentsCmd.AddCommand(documentsDownloadCmd)
	documentsCmd.AddCommand(documentsURLCmd)
	RootCmd.AddCommand(documentsCmd)
}

// truncateString shortens a string to max n runes.
func truncateString(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}
