// Package cli — documents commands.
package cli

import (
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/jan-reimes/etsi-portal-tool/internal/portal"
	"github.com/jan-reimes/etsi-portal-tool/internal/scraper"
	"github.com/spf13/cobra"
)

var (
	docMeetingID   string
	docTC          string
	docSubTB       int
	docUID         string
	docOutput      string
	docUseBrowser  bool
)

var documentsCmd = &cobra.Command{
	Use:     "documents",
	Aliases: []string{"document", "doc", "tdoc"},
	Short:   "List and download technical documents (TDocs)",
	Long: `List and download technical documents from ETSI meetings.

The --tc flag accepts a TBID or short code (e.g. STQ, stq).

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
	Long: `List technical documents (TDocs/contributions) for a meeting.

Requires a meeting ID (from 'meetings list --tc STQ --browser') and
the committee code.

Use --browser for headless Chrome scraping (works without authentication).
Without --browser, uses the authenticated REST API.

Examples:

  etsi-portal-tool documents list --meeting-id 82821 --tc STQ --browser
  etsi-portal-tool documents list -m 82821 -t 275 -b
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		tbids, err := portal.ResolveTCs(docTC)
		if err != nil {
			return err
		}
		if len(tbids) != 1 {
			return fmt.Errorf("documents list requires exactly one TC, got %d from %q", len(tbids), docTC)
		}
		tbid := tbids[0]

		if docUseBrowser {
			return listTDocsBrowser(tbid, docMeetingID)
		}
		return listTDocsAPI(tbid, docMeetingID)
	},
}

func listTDocsBrowser(tbid int, meetingID string) error {
	b, err := scraper.NewBrowser()
	if err != nil {
		return fmt.Errorf("creating browser: %w", err)
	}
	defer b.Close()

	s := scraper.New(b)
	ctx, cancel := b.NewContext(45 * time.Second)
	defer cancel()

	tdocs, err := s.ListTDocs(ctx, tbid, meetingID)
	if err != nil {
		return fmt.Errorf("scraping TDocs: %w", err)
	}

	if len(tdocs) == 0 {
		fmt.Println("No documents found.")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintf(w, "UID\tType\tTitle\tStatus\tMeeting\n")
	fmt.Fprintf(w, "---\t----\t-----\t------\t-------\n")
	for _, doc := range tdocs {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
			doc.UID, doc.Type, truncateString(doc.Title, 60), doc.Status, doc.Meeting)
	}
	w.Flush()

	fmt.Fprintf(os.Stderr, "\n%d document(s) found for meeting %s (%s).\n",
		len(tdocs), meetingID, portal.CommitteeName(tbid))
	return nil
}

func listTDocsAPI(tbid int, meetingID string) error {
	pc, err := newPortalClient()
	if err != nil {
		return fmt.Errorf("creating portal client: %w", err)
	}
	defer pc.Close()

	if err := ensureSession(pc); err != nil {
		return err
	}

	subTB := docSubTB
	if subTB == 0 {
		subTB = tbid
	}

	tdocs, err := pc.Documents().ListTDocs(tbid, subTB, mustAtoi(meetingID))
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
}

func mustAtoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

var documentsDownloadCmd = &cobra.Command{
	Use:   "download [uid]",
	Short: "Download a TDoc by UID",
	Long: `Download a technical document by its UID.

Examples:

  etsi-portal-tool documents download STQ(26)082029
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
	documentsListCmd.Flags().StringVarP(&docMeetingID, "meeting-id", "m", "", "Meeting ID (from meetings list)")
	documentsListCmd.MarkFlagRequired("meeting-id")
	documentsListCmd.Flags().StringVarP(&docTC, "tc", "t", "", "Committee: TBID or short code (required)")
	documentsListCmd.MarkFlagRequired("tc")
	documentsListCmd.Flags().IntVarP(&docSubTB, "sub-tb", "s", 0, "Sub-TB ID (defaults to TC)")
	documentsListCmd.Flags().BoolVarP(&docUseBrowser, "browser", "b", false, "Use headless browser scraping")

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
