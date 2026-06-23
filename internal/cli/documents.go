// Package cli — documents commands.
package cli

import (
	"fmt"
	"os"
	"strings"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

var (
	docMeetingID    string
	docTC           string
	docOutput       string
	docFilterType   string
	docFilterText   string
	docHead         int
	docTail         int
	docNbr          int
)

var documentsCmd = &cobra.Command{
	Use:     "documents",
	Aliases: []string{"document", "doc"},
	Short:   "List, inspect, and download technical documents (TDocs)",
	Long: `List, inspect, and download technical documents (TDocs).
The 'list' subcommand scrapes the contribution portlet via plain HTTP
(no browser needed). No authentication required — contributions are
publicly visible.

Subcommands:

  list        List all TDocs for a meeting
  get         Show details for a single TDoc
  download    Download a TDoc by UID or numeric ID
  url         Print the download URL for a TDoc
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var documentsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all TDocs for a meeting",
	Long: `List all technical documents (contributions) for a meeting.

Requires a meeting ID (from 'meetings list --tc STQ') and
the committee code. Scrapes the contribution portlet via plain HTTP
(no browser needed).

Use --type to filter by document type (Agenda, Draft, Report, LSin, etc.).
Use --search to filter by title text.

Examples:

  etsi-portal-tool documents list -m 82821 -t stq
  etsi-portal-tool documents list -m 82821 -t stq --type Draft
  etsi-portal-tool documents list -m 82821 -t stq --search "agenda"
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

		tdocs, err := scrapeTDocs(tbid, docMeetingID)
		if err != nil {
			return err
		}

		// Apply filters.
		if docFilterType != "" {
			tdocs = filterTDocs(tdocs, func(d portal.ScrapedTDoc) bool {
				return strings.EqualFold(d.Type, docFilterType)
			})
		}
		if docFilterText != "" {
			search := strings.ToLower(docFilterText)
			tdocs = filterTDocs(tdocs, func(d portal.ScrapedTDoc) bool {
				return strings.Contains(strings.ToLower(d.Title), search) ||
					strings.Contains(strings.ToLower(d.UID), search)
			})
		}

		if len(tdocs) == 0 {
			pterm.Warning.Println("No documents found.")
			return nil
		}

		// Apply custom pagination: --head, --tail, --nbr.
		tdocs = applyPagination(tdocs)

		headers := []string{"UID", "Type", "Status", "Title", "DL-ID"}
		rows := make([][]string, 0, len(tdocs))
		for _, doc := range tdocs {
			rows = append(rows, []string{
				doc.UID, doc.Type, doc.Status, truncateString(doc.Title, 60), doc.NumericID,
			})
		}
		pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(append([][]string{headers}, rows...)).Render()

		pterm.Info.Printfln("%d document(s) found for meeting %s (%s).",
			len(tdocs), docMeetingID, portal.CommitteeName(tbid))
		return nil
	},
}

var documentsGetCmd = &cobra.Command{
	Use:   "get [uid]",
	Short: "Show details for a single TDoc",
	Long: `Show full metadata for a technical document.

Looks up the TDoc by its display UID (e.g. STQ(26)082029) within
the specified meeting, then shows all available fields including
the numeric download ID.

Requires --meeting-id and --tc to identify which meeting's contribution
list to search.

Examples:

  etsi-portal-tool documents get STQ(26)082029 -m 82821 -t stq
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		uid := args[0]

		tbids, err := portal.ResolveTCs(docTC)
		if err != nil {
			return err
		}
		if len(tbids) != 1 {
			return fmt.Errorf("documents get requires exactly one TC")
		}
		tbid := tbids[0]

		tdocs, err := scrapeTDocs(tbid, docMeetingID)
		if err != nil {
			return err
		}

		// Find the document by UID (case-insensitive).
		var found *portal.ScrapedTDoc
		for i := range tdocs {
			if strings.EqualFold(tdocs[i].UID, uid) {
				found = &tdocs[i]
				break
			}
		}
		if found == nil {
			return fmt.Errorf("TDoc %q not found in meeting %s", uid, docMeetingID)
		}

		pterm.DefaultSection.Println(fmt.Sprintf("TDoc %s", found.UID))

		rows := [][]string{
			{"UID", found.UID},
			{"Numeric ID", found.NumericID},
			{"Type", found.Type},
			{"Title", found.Title},
			{"Status", found.Status},
		}
		if found.For != "" {
			rows = append(rows, []string{"For", found.For})
		}
		if found.Meeting != "" {
			rows = append(rows, []string{"Meeting", found.Meeting})
		}
		if found.NumericID != "" {
			rows = append(rows, []string{"Download", portal.ContributionViewerURL(found.NumericID)})
		}
		pterm.DefaultTable.WithBoxed().WithData(append([][]string{{"Field", "Value"}}, rows...)).Render()
		return nil
	},
}

var documentsDownloadCmd = &cobra.Command{
	Use:   "download [uid]",
	Short: "Download a TDoc by UID",
	Long: `Download a technical document.

The UID can be the display UID (e.g. STQ(26)082029) or the numeric ID
(e.g. 339450). When using a display UID, provide --meeting-id and --tc
so the tool can look up the numeric ID.

When using a numeric ID directly, no meeting context is needed.

Examples:

  etsi-portal-tool documents download 339450
  etsi-portal-tool documents download STQ(26)082029 -m 82821 -t stq
  etsi-portal-tool download 339450 --output report.pdf
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		uidArg := args[0]

		// Resolve display UID to numeric ID if needed.
		numericID := uidArg
		if !isNumeric(uidArg) {
			if docMeetingID == "" || docTC == "" {
				return fmt.Errorf("display UID %q requires --meeting-id and --tc to resolve; or use the numeric ID directly", uidArg)
			}
			tbids, err := portal.ResolveTCs(docTC)
			if err != nil {
				return err
			}
			if len(tbids) != 1 {
				return fmt.Errorf("documents download requires exactly one TC")
			}

			tdocs, err := scrapeTDocs(tbids[0], docMeetingID)
			if err != nil {
				return err
			}

			var found *portal.ScrapedTDoc
			for i := range tdocs {
				if strings.EqualFold(tdocs[i].UID, uidArg) {
					found = &tdocs[i]
					break
				}
			}
			if found == nil {
				return fmt.Errorf("TDoc %q not found in meeting %s", uidArg, docMeetingID)
			}
			if found.NumericID == "" {
				return fmt.Errorf("TDoc %q has no numeric ID — cannot download", uidArg)
			}
			numericID = found.NumericID
			pterm.Info.Printfln("Resolved %s → numeric ID %s", uidArg, numericID)
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		data, filename, err := pc.Documents().DownloadTDoc(numericID)
		if err != nil {
			return fmt.Errorf("downloading TDoc %s: %w", numericID, err)
		}

		outPath := docOutput
		if outPath == "" {
			outPath = filename
		}

		if err := os.WriteFile(outPath, data, 0644); err != nil {
			return fmt.Errorf("writing %s: %w", outPath, err)
		}

		pterm.Success.Printfln("Downloaded TDoc %s → %s (%d bytes)", uidArg, outPath, len(data))
		return nil
	},
}

var documentsURLCmd = &cobra.Command{
	Use:   "url [uid]",
	Short: "Print the download URL for a TDoc",
	Long: `Print the portal download URL for a TDoc.

Accepts a numeric ID directly. For display UIDs (e.g. STQ(26)082029),
provide --meeting-id and --tc to resolve.

Examples:

  etsi-portal-tool documents url 339450
  etsi-portal-tool documents url STQ(26)082029 -m 82821 -t stq
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		uidArg := args[0]

		// If numeric, use directly.
		if isNumeric(uidArg) {
			fmt.Printf("%s\n", portal.ContributionViewerURL(uidArg))
			return nil
		}

		// Resolve display UID.
		if docMeetingID == "" || docTC == "" {
			return fmt.Errorf("display UID %q requires --meeting-id and --tc; or use the numeric ID", uidArg)
		}
		tbids, err := portal.ResolveTCs(docTC)
		if err != nil {
			return err
		}
		tdocs, err := scrapeTDocs(tbids[0], docMeetingID)
		if err != nil {
			return err
		}
		for _, d := range tdocs {
			if strings.EqualFold(d.UID, uidArg) {
				fmt.Printf("%s\n", portal.ContributionViewerURL(d.NumericID))
				return nil
			}
		}
		return fmt.Errorf("TDoc %q not found in meeting %s", uidArg, docMeetingID)
	},
}

// scrapeTDocs is a shared helper that loads TDocs via plain HTTP (no browser needed).
func scrapeTDocs(tbid int, meetingID string) ([]portal.ScrapedTDoc, error) {
	pc, err := newPortalClient()
	if err != nil {
		return nil, fmt.Errorf("creating portal client: %w", err)
	}
	defer pc.Close()

	return pc.Documents().ListTDocsHTTP(tbid, meetingID)
}

// filterTDocs applies a predicate filter to the TDoc list.
func filterTDocs(docs []portal.ScrapedTDoc, pred func(portal.ScrapedTDoc) bool) []portal.ScrapedTDoc {
	var result []portal.ScrapedTDoc
	for _, d := range docs {
		if pred(d) {
			result = append(result, d)
		}
	}
	return result
}

// isNumeric checks if a string consists entirely of digits.
func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func init() {
	// documents list flags
	documentsListCmd.Flags().StringVarP(&docMeetingID, "meeting-id", "m", "", "Meeting ID (from meetings list)")
	documentsListCmd.MarkFlagRequired("meeting-id")
	documentsListCmd.Flags().StringVarP(&docTC, "tc", "t", "", "Committee: TBID or short code (required)")
	documentsListCmd.MarkFlagRequired("tc")
	documentsListCmd.Flags().StringVar(&docFilterType, "type", "", "Filter by document type (Agenda, Draft, Report, etc.)")
	documentsListCmd.Flags().StringVar(&docFilterText, "search", "", "Filter by title/UID text")
	documentsListCmd.Flags().IntVar(&docHead, "head", 0, "Show only the first N documents")
	documentsListCmd.Flags().IntVar(&docTail, "tail", 0, "Show only the last N documents")
	documentsListCmd.Flags().IntVar(&docNbr, "nbr", 0, "Show every Nth document (e.g. --nbr 10 for one per 10)")

	// documents get flags
	documentsGetCmd.Flags().StringVarP(&docMeetingID, "meeting-id", "m", "", "Meeting ID (required)")
	documentsGetCmd.MarkFlagRequired("meeting-id")
	documentsGetCmd.Flags().StringVarP(&docTC, "tc", "t", "", "Committee (required)")
	documentsGetCmd.MarkFlagRequired("tc")

	// documents download flags (meeting-id and tc optional for numeric IDs)
	documentsDownloadCmd.Flags().StringVarP(&docMeetingID, "meeting-id", "m", "", "Meeting ID (needed for display UIDs)")
	documentsDownloadCmd.Flags().StringVarP(&docTC, "tc", "t", "", "Committee (needed for display UIDs)")
	documentsDownloadCmd.Flags().StringVarP(&docOutput, "output", "o", "", "Output file path (default: auto)")

	// documents url flags
	documentsURLCmd.Flags().StringVarP(&docMeetingID, "meeting-id", "m", "", "Meeting ID (needed for display UIDs)")
	documentsURLCmd.Flags().StringVarP(&docTC, "tc", "t", "", "Committee (needed for display UIDs)")

	documentsCmd.AddCommand(documentsListCmd)
	documentsCmd.AddCommand(documentsGetCmd)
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

// applyPagination applies --head/--tail/--nbr pagination to a slice.
// Only one flag is honoured at a time, with priority: head > tail > nbr.
func applyPagination(docs []portal.ScrapedTDoc) []portal.ScrapedTDoc {
	n := len(docs)
	if n == 0 {
		return docs
	}
	switch {
	case docHead > 0:
		if docHead > n {
			docHead = n
		}
		return docs[:docHead]
	case docTail > 0:
		if docTail > n {
			docTail = n
		}
		return docs[n-docTail:]
	case docNbr > 0:
		if docNbr > n {
			docNbr = n
		}
		// Show every Nth item.
		var result []portal.ScrapedTDoc
		for i := 0; i < n; i += docNbr {
			result = append(result, docs[i])
		}
		return result
	}
	return docs
}
