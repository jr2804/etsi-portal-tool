// Package cli — documents commands.
package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jr2804/etsi-portal-tool/internal/config"
	"github.com/jr2804/etsi-portal-tool/internal/portal"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

var (
	docMeetingID   string
	docTC          string
	docOutput      string
	docNoExtract   bool
	docOverwrite   bool
	docURLJSON     bool
	docFilterType  string
	docFilterText  string
	docListJSON    bool
	docGetJSON     bool
	docSearchTC    string
	docSearchLimit int
	docHead        int
	docTail        int
	docNbr         int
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
  search      Search TDocs by UID or title across committees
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

		if docListJSON {
			return printJSON(tdocs)
		}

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

Looks up the TDoc by its display UID (e.g. STQ(26)082029) or numeric ID.
No --meeting-id or --tc flags needed — the UID alone is sufficient.

The two forms read different pages and therefore show different fields:

  numeric ID   the contribution form (behind the portal login) — includes Source
  display UID  the contribution list (public, no login) — no Source; use
               'documents list -m <meeting> -t <tc>' for a whole meeting's sources

Examples:

  etsi-portal-tool documents get STQ(26)082029
  etsi-portal-tool documents get 339450
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		uid := args[0]

		// If numeric, show directly from the contribution page.
		if isNumeric(uid) {
			pc, err := newPortalClient()
			if err != nil {
				return fmt.Errorf("creating portal client: %w", err)
			}
			defer pc.Close()

			if err := ensureSession(pc); err != nil {
				return err
			}

			// Use tdoc show for numeric IDs
			editURL := fmt.Sprintf("https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=%s", uid)
			form, err := pc.Forms().FetchForm(editURL)
			if err != nil {
				return fmt.Errorf("fetching TDoc %s: %w", uid, err)
			}

			pterm.DefaultSection.Println(fmt.Sprintf("TDoc %s", uid))
			if docGetJSON {
				return printJSON(form.RawFields)
			}
			rows := [][]string{
				{"UID", form.RawFields["hidUID"]},
				{"Numeric ID", uid},
				{"Title", form.RawFields["hidTitle"]},
				{"Status", form.RawFields["hidStatusValue"]},
				{"Source", sourceValue(form.RawFields)},
				{"Type", form.RawFields["hidddlType"]},
				{"Meeting", form.RawFields["hidNewMeetingDetails"]},
			}
			pterm.DefaultTable.WithBoxed().WithData(append([][]string{{"Field", "Value"}}, rows...)).Render()
			return nil
		}

		// Resolve display UID by searching all committees' meetings.
		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		// No ensureSession here: the contribution portlet search this resolves through
		// answers without a session (verified anonymously), so requiring a login only
		// stopped it from working. The numeric-ID branch above needs no session either —
		// the contribution form it reads is behind the portal login, so it fails on its
		// own when the session is stale.
		spinner := pterm.DefaultSpinner.WithRemoveWhenDone(false)
		spinner, _ = spinner.Start(fmt.Sprintf("Resolving %s...", uid))

		found, err := pc.Documents().ResolveUID(uid)
		if err != nil {
			spinner.Fail(fmt.Sprintf("Could not resolve %s", uid))
			return fmt.Errorf("resolving %s: %w", uid, err)
		}
		if docGetJSON {
			// Machine-readable output: stop the spinner without a status line, so the
			// caller can pipe the JSON straight into a parser.
			spinner.Stop()
			return printJSON(*found)
		}
		spinner.Success(fmt.Sprintf("Found %s in %s", uid, found.Meeting))

		pterm.DefaultSection.Println(fmt.Sprintf("TDoc %s", found.UID))
		pterm.DefaultTable.WithBoxed().WithData(tdocLookupRows(*found)).Render()
		return nil
	},
}

// documentsSearchCmd runs the portal's own contribution search over one or
// more committees (every top-level committee when --tc is omitted).
var documentsSearchCmd = &cobra.Command{
	Use:   "search <query>",
	Short: "Search TDocs by UID or title across committees",
	Long: `Search technical documents (contributions) with the portal's own search.

The query is matched case-insensitively against the UID and the title, over
each committee's whole history (not one meeting). Without --tc every
top-level committee is searched in parallel; name committees to narrow it.
Scrapes the contribution portlet via plain HTTP. No authentication
required - contributions are publicly visible.

Examples:

  etsi-portal-tool documents search agenda
  etsi-portal-tool documents search "eCall" --tc stq,erm
  etsi-portal-tool documents search S4-260123 --limit 5 --json
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		query := strings.TrimSpace(args[0])
		if query == "" {
			return fmt.Errorf("search query must not be empty")
		}
		var tbids []int
		if docSearchTC != "" {
			var err error
			if tbids, err = portal.ResolveTCs(docSearchTC); err != nil {
				return err
			}
		}
		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		docs, err := pc.Documents().SearchTDocs(portal.SearchOptions{
			Query:     query,
			TBIDs:     tbids,
			Committee: portal.CommitteeName,
		})
		if err != nil {
			return err
		}
		if docSearchLimit > 0 && len(docs) > docSearchLimit {
			docs = docs[:docSearchLimit]
		}
		if len(docs) == 0 {
			pterm.Warning.Printfln("No documents match %q.", query)
			return nil
		}
		if docListJSON {
			return printJSON(docs)
		}
		rows := make([][]string, 0, len(docs))
		for _, doc := range docs {
			rows = append(rows, []string{
				doc.UID, doc.Committee, doc.Type, doc.Status, truncateString(doc.Title, 60), doc.Meeting, doc.NumericID,
			})
		}
		headers := []string{"UID", "Committee", "Type", "Status", "Title", "Meeting", "DL-ID"}
		pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(append([][]string{headers}, rows...)).Render()
		pterm.Info.Printfln("%d document(s) match %q.", len(docs), query)
		return nil
	},
}

// tdocURL is the JSON shape of `documents url`: the same two identifiers the
// command accepts, plus the link they resolve to.
type tdocURL struct {
	UID       string `json:"uid"`
	NumericID string `json:"numeric_id"`
	URL       string `json:"url"`
}

// sourceValue reads the contribution's source through the curated-field rule, so
// the hidlblSourcevalue fallback applies (the portal leaves hidSource empty on many
// contributions while still displaying the organisation).
func sourceValue(raw map[string]string) string {
	if v, ok := portal.TDocMetadataValue(raw, "hidSource"); ok {
		return v
	}
	return ""
}

// tdocLookupRows builds the `documents get <display-UID>` table from the list
// row. It includes Source because the contribution list carries the submitting
// organisation — the field a report needs for a TDoc's cover — and the
// numeric-ID branch of the same command already shows it from the edit form;
// omitting it here made the two branches disagree about one document.
func tdocLookupRows(d portal.ScrapedTDoc) [][]string {
	rows := [][]string{
		{"Field", "Value"},
		{"UID", d.UID},
		{"Numeric ID", d.NumericID},
		{"Type", d.Type},
		{"Title", d.Title},
		{"Status", d.Status},
	}
	if d.Source != "" {
		rows = append(rows, []string{"Source", d.Source})
	}
	if d.For != "" {
		rows = append(rows, []string{"For", d.For})
	}
	if d.Meeting != "" {
		rows = append(rows, []string{"Meeting", d.Meeting})
	}
	if d.NumericID != "" {
		rows = append(rows, []string{"Download", portal.ContributionViewerURL(d.NumericID)})
	}
	return rows
}

var documentsDownloadCmd = &cobra.Command{
	Use:   "download [uid]",
	Short: "Download a TDoc by UID",
	Long: `Download a technical document.

The UID can be the display UID (e.g. STQ(26)082029) or the numeric ID
(e.g. 339450). No --meeting-id or --tc flags needed — the UID alone
is sufficient; the tool searches all committees' meetings to find it.

Without -o/--output the document is stored in the per-user download cache:

  ~/.cache/etsi-portal-tool/meetings/<YYYY-MM-DD>-<MeetingID>/<UID>.<ext>

A document already in the cache is not downloaded again (--overwrite forces
a fresh copy). ZIP archives are extracted into a folder named after the
archive, which is then removed; pass --no-extract to keep the archive.

-o/--output writes a one-off copy to that path instead and leaves the cache
alone (the old "download into the working directory" behaviour).

The -m/--meeting-id and -t/--tc flags are accepted (parity with
'documents list') but ignored: the UID resolution searches all
committees, so passing them is harmless. They are kept so muscle
memory from 'documents list -m <id> -t <tc>' works here too.

Examples:

  etsi-portal-tool documents download 339450
  etsi-portal-tool documents download STQ(26)082029
  etsi-portal-tool documents download 339450 -m 82821 -t stq   # -m/-t ignored
  etsi-portal-tool download 339450 --output report.pdf
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		uidArg := args[0]

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		// Without -o/--output the document goes into the per-user download cache
		// (<root>/meetings/<date>-<meeting>/<UID>.<ext>), which also means a
		// second request is served from the cache instead of the portal.
		if docOutput == "" {
			cacheRoot, err := config.CacheRoot()
			if err != nil {
				return fmt.Errorf("resolving cache directory: %w", err)
			}
			res, err := pc.Downloader().DownloadTDocToCache(cacheRoot, uidArg, !docNoExtract, docOverwrite)
			if err != nil {
				return fmt.Errorf("downloading TDoc %s: %w", uidArg, err)
			}
			if res.Cached {
				pterm.Success.Printfln("Already cached: %s", res.FilePath)
			} else {
				pterm.Success.Printfln("Downloaded TDoc %s → %s (%d bytes)", uidArg, res.FilePath, res.FileSize)
				if res.Extracted != "" {
					pterm.Info.Printfln("Extracted to %s (archive removed)", res.Extracted)
				}
			}
			return nil
		}

		// -o/--output: a one-off copy at an explicit path, cache untouched. An
		// existing file is left alone (no network request) unless --overwrite.
		res, err := pc.Downloader().DownloadTDocToPath(uidArg, docOutput, docOverwrite)
		if err != nil {
			return fmt.Errorf("downloading TDoc %s: %w", uidArg, err)
		}
		if res.Cached {
			pterm.Success.Printfln("Already present: %s (use --overwrite to download again)", res.FilePath)
		} else {
			pterm.Success.Printfln("Downloaded TDoc %s → %s (%d bytes)", uidArg, res.FilePath, res.FileSize)
		}
		return nil
	},
}

var documentsURLCmd = &cobra.Command{
	Use:   "url [uid]",
	Short: "Print the download URL for a TDoc",
	Long: `Print the portal download URL for a TDoc.

Accepts a numeric ID or display UID (e.g. STQ(26)082029).
No --meeting-id or --tc flags needed.

Examples:

  etsi-portal-tool documents url 339450
  etsi-portal-tool documents url STQ(26)082029
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		uidArg := args[0]

		// If numeric, use directly.
		if isNumeric(uidArg) {
			if docURLJSON {
				return printJSON(tdocURL{UID: uidArg, NumericID: uidArg, URL: portal.ContributionViewerURL(uidArg)})
			}
			fmt.Printf("%s\n", portal.ContributionViewerURL(uidArg))
			return nil
		}

		// Resolve display UID by searching all committees' meetings.
		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		doc, err := pc.Documents().ResolveUID(uidArg)
		if err != nil {
			return fmt.Errorf("resolving %s: %w", uidArg, err)
		}

		if docURLJSON {
			return printJSON(tdocURL{UID: doc.UID, NumericID: doc.NumericID, URL: portal.ContributionViewerURL(doc.NumericID)})
		}
		fmt.Printf("%s\n", portal.ContributionViewerURL(doc.NumericID))
		return nil
	},
}

// scrapeTDocs is a shared helper that loads TDocs via plain HTTP (no browser
// needed). With a meeting ID it uses the portal's meeting-scoped page; without
// one it lists the whole committee.
func scrapeTDocs(tbid int, meetingID string) ([]portal.ScrapedTDoc, error) {
	pc, err := newPortalClient()
	if err != nil {
		return nil, fmt.Errorf("creating portal client: %w", err)
	}
	defer pc.Close()

	if meetingID != "" {
		id, err := strconv.Atoi(meetingID)
		if err != nil {
			return nil, fmt.Errorf("meeting ID must be a number, got %q", meetingID)
		}
		return pc.Documents().ListTDocsForMeeting(id)
	}
	return pc.Documents().ListTDocsHTTP(tbid, "")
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
	// documents search flags
	documentsSearchCmd.Flags().StringVarP(&docSearchTC, "tc", "t", "", "Committees to search: comma-separated TBIDs or short codes (default: every top-level committee)")
	documentsSearchCmd.Flags().IntVar(&docSearchLimit, "limit", 50, "Show at most N results (0 = all)")
	documentsSearchCmd.Flags().BoolVar(&docListJSON, "json", false, "Print the results as JSON")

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
	documentsListCmd.Flags().BoolVar(&docListJSON, "json", false, "Print the documents as JSON (includes each row's source, which the table omits)")

	// documents download flags
	documentsDownloadCmd.Flags().StringVarP(&docOutput, "output", "o", "", "Write a one-off copy to this file instead of the cache (cache untouched)")
	documentsDownloadCmd.Flags().BoolVar(&docNoExtract, "no-extract", false, "Keep ZIP archives instead of extracting them (default: extract and remove the archive)")
	documentsDownloadCmd.Flags().BoolVar(&docOverwrite, "overwrite", false, "Ignore the cache and download again")
	// -m/--meeting-id and -t/--tc are accepted but ignored on download
	// (the UID resolution searches all committees). Kept for muscle-memory
	// parity with `documents list -m <id> -t <tc>`.
	documentsDownloadCmd.Flags().StringVarP(&docMeetingID, "meeting-id", "m", "", "Ignored — UID alone is sufficient (kept for parity with `documents list`)")

	documentsGetCmd.Flags().BoolVar(&docGetJSON, "json", false, "Print JSON: the raw contribution form fields (numeric ID) or the contribution-list row (display UID)")
	documentsURLCmd.Flags().BoolVar(&docURLJSON, "json", false, "Print uid, numeric id and url as JSON")
	documentsDownloadCmd.Flags().StringVarP(&docTC, "tc", "t", "", "Ignored — UID alone is sufficient (kept for parity with `documents list`)")
	documentsDownloadCmd.Flags().MarkHidden("meeting-id")

	documentsCmd.AddCommand(documentsListCmd)
	documentsCmd.AddCommand(documentsSearchCmd)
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
