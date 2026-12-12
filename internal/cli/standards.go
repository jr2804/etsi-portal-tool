// Package cli — standards commands: the public standards search and the
// member-only Word source of a work item.
package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jr2804/etsi-portal-tool/internal/portal"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

var (
	specTC       string
	specType     string
	specStatuses string
	specCurrent  bool
	specPage     int
	specLimit    int
	specJSON     bool
	draftOut     string
	draftOverwr  bool
)

var standardsCmd = &cobra.Command{
	Use:     "standards",
	Aliases: []string{"standard", "spec", "specs"},
	Short:   "Search ETSI published standards and drafts on approval",
	Long: `Search the ETSI standards catalogue - the same data as
https://www.etsi.org/standards - and download the member-only Word source of a
work item.

The search is public and needs no login. Each hit carries the work item's WKI
id, which is the key to the editable Word draft ('standards draft', members
only).

Examples:

  etsi-portal-tool standards search eCall
  etsi-portal-tool standards search "eCall" --tc 520 --type TS --current
  etsi-portal-tool standards search 103683 --json
  etsi-portal-tool standards bodies msg
  etsi-portal-tool standards draft 63498
`,
}

// resolveSpecTC turns --tc into the numeric body id the standards endpoint
// expects: a number as is, otherwise a case-insensitive name match.
func resolveSpecTC(pc *portal.Client, tc string) (int, error) {
	if strings.TrimSpace(tc) == "" {
		return 0, nil
	}
	body, err := pc.Specs().ResolveBody(tc)
	if err != nil {
		return 0, fmt.Errorf("%w - list them with 'standards bodies'", err)
	}
	pterm.Info.Printfln("Body %q is %d.", body.Name, body.ID)
	return body.ID, nil
}

var standardsSearchCmd = &cobra.Command{
	Use:   "search <query>",
	Short: "Search the standards catalogue by title or number",
	Long: `Search published ETSI deliverables and drafts on approval. The query is
matched by the ETSI server against the title and the ETSI number. Results come
50 to a page; --page selects another one. Every status is searched unless
--status narrows it (published, on-approval, withdrawn, historical).

Examples:

  etsi-portal-tool standards search "mobile edge computing"
  etsi-portal-tool standards search 103683 --current
  etsi-portal-tool standards search emergency --type EN --status on-approval
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		query := strings.TrimSpace(args[0])
		if query == "" {
			return fmt.Errorf("search query must not be empty")
		}
		if specPage < 1 {
			return fmt.Errorf("--page must be 1 or greater")
		}
		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		tbid, err := resolveSpecTC(pc, specTC)
		if err != nil {
			return err
		}
		page, err := pc.Specs().SearchSpecs(portal.SpecOptions{
			Query:       query,
			TBID:        tbid,
			Type:        specType,
			Statuses:    splitList(specStatuses),
			CurrentOnly: specCurrent,
			Page:        specPage,
		})
		if err != nil {
			return err
		}
		truncated := false
		if specLimit > 0 && len(page.Specs) > specLimit {
			page.Specs, truncated = page.Specs[:specLimit], true
		}
		if len(page.Specs) == 0 {
			pterm.Warning.Printfln("No standards match %q.", query)
			return nil
		}
		if specJSON {
			type result struct {
				*portal.SpecPage
				Truncated bool `json:"truncated"`
			}
			return printJSON(result{page, truncated})
		}
		rows := make([][]string, 0, len(page.Specs))
		for _, s := range page.Specs {
			rows = append(rows, []string{
				s.Deliverable, s.Status, s.Body, truncateString(s.Title, 60), s.Reference, s.WKIID,
			})
		}
		headers := []string{"Deliverable", "Status", "Body", "Title", "WI reference", "WKI-ID"}
		pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(append([][]string{headers}, rows...)).Render()
		more := ""
		if truncated {
			more = " Raise --limit for the rest of this page."
		}
		pterm.Info.Printfln("%d of %d match(es) for %q (page %d of %d).%s",
			len(page.Specs), page.Total, query, page.Page, max(page.Pages, 1), more)
		return nil
	},
}

var standardsBodiesCmd = &cobra.Command{
	Use:   "bodies [term]",
	Short: "List the technical bodies the standards search can filter by",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()
		filters, err := pc.Specs().Filters()
		if err != nil {
			return err
		}
		term := ""
		if len(args) == 1 {
			term = strings.ToLower(args[0])
		}
		rows := [][]string{{"TBID", "Name"}}
		for _, b := range filters.Bodies {
			if term == "" || strings.Contains(strings.ToLower(b.Name), term) {
				rows = append(rows, []string{strconv.Itoa(b.ID), b.Name})
			}
		}
		if len(rows) == 1 {
			pterm.Warning.Printfln("No technical body matches %q.", args[0])
			return nil
		}
		if specJSON {
			return printJSON(filters.Bodies)
		}
		pterm.DefaultTable.WithHasHeader().WithData(rows).Render()
		return nil
	},
}

// draftJSON is the JSON shape of the draft commands.
type draftJSON struct {
	WKIID  string `json:"wki_id"`
	URL    string `json:"url"`
	Path   string `json:"path"`
	Bytes  int    `json:"bytes"`
	Cached bool   `json:"cached"`
}

// runDraft downloads the Word source of a work item into outDir. An existing
// file is kept unless overwrite is set.
func runDraft(wkiID string) error {
	wkiID = strings.TrimSpace(wkiID)
	if outDir, err := filepath.Abs(draftOut); err == nil {
		draftOut = outDir
	}
	if err := os.MkdirAll(draftOut, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", draftOut, err)
	}
	pc, err := newPortalClient()
	if err != nil {
		return fmt.Errorf("creating portal client: %w", err)
	}
	defer pc.Close()
	if err := ensureSession(pc); err != nil {
		return err
	}
	body, name, err := pc.WorkItems().DownloadWordSource(wkiID)
	if err != nil {
		if errors.Is(err, portal.ErrNoWordSource) {
			pterm.Warning.Printfln("Work item %s publishes no Word source.", wkiID)
			return nil
		}
		return err
	}
	dest := filepath.Join(draftOut, name)
	cached := false
	if _, err := os.Stat(dest); err == nil && !draftOverwr {
		cached = true
	} else if err := os.WriteFile(dest, body, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", dest, err)
	}
	if specJSON || wiJSON {
		return printJSON(draftJSON{WKIID: wkiID, URL: portal.WorkItemWordURL(wkiID), Path: dest, Bytes: len(body), Cached: cached})
	}
	if cached {
		pterm.Info.Printfln("Already there: %s (use --overwrite to fetch again)", dest)
	} else {
		pterm.Success.Printfln("Saved %s (%s)", dest, humanBytes(len(body)))
	}
	return nil
}

var standardsDraftCmd = &cobra.Command{
	Use:   "draft <WKI-ID>",
	Short: "Download the member-only Word source of a work item",
	Long: `Download the editable Word source (the draft) of a work item.

The source sits behind the ETSI portal login - members, NSOs, STF members,
rapporteurs and ETSI staff only - so a session is required ('auth login').
Take the WKI id from 'standards search' or 'workitems list'.

Examples:

  etsi-portal-tool standards draft 63498
  etsi-portal-tool standards draft 63498 --out ./drafts --overwrite
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error { return runDraft(args[0]) },
}

var workitemsDraftCmd = &cobra.Command{
	Use:     "draft <WKI-ID>",
	Aliases: []string{"word", "source"},
	Short:   "Download the member-only Word source of a work item",
	Long: `Download the editable Word source (the draft) of a work item.

The source sits behind the ETSI portal login, so a session is required
('auth login'). Take the id from the WKI-ID column of 'workitems list'.

Examples:

  etsi-portal-tool workitems draft 78260
  etsi-portal-tool workitems draft 78260 --out ./drafts --overwrite
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error { return runDraft(args[0]) },
}

// humanBytes renders a size the way the download commands do.
func humanBytes(n int) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := unit, 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}

func init() {
	standardsSearchCmd.Flags().StringVarP(&specTC, "tc", "t", "", "Technical body: TBID or name (see 'standards bodies')")
	standardsSearchCmd.Flags().StringVar(&specType, "type", "", "Deliverable type: TS, TR, EN, EG, ES, GS, …")
	standardsSearchCmd.Flags().StringVar(&specStatuses, "status", "", "Comma-separated statuses (published, on-approval, withdrawn, historical); default: all")
	standardsSearchCmd.Flags().BoolVar(&specCurrent, "current", false, "Only the current version of each deliverable")
	standardsSearchCmd.Flags().IntVar(&specPage, "page", 1, "Result page (50 results per page)")
	standardsSearchCmd.Flags().IntVar(&specLimit, "limit", 50, "Show at most N results of the page (0 = all)")
	standardsSearchCmd.Flags().BoolVar(&specJSON, "json", false, "Print the results as JSON")
	standardsBodiesCmd.Flags().BoolVar(&specJSON, "json", false, "Print the bodies as JSON")
	for _, c := range []*cobra.Command{standardsDraftCmd, workitemsDraftCmd} {
		c.Flags().StringVarP(&draftOut, "out", "o", ".", "Directory to save the file in")
		c.Flags().BoolVar(&draftOverwr, "overwrite", false, "Fetch again when the file is already there")
		c.Flags().BoolVar(&specJSON, "json", false, "Print the saved path as JSON")
	}
	standardsCmd.AddCommand(standardsSearchCmd, standardsBodiesCmd, standardsDraftCmd)
	RootCmd.AddCommand(standardsCmd)
	workitemsCmd.AddCommand(workitemsDraftCmd)
}

// splitList splits a comma-separated flag value and drops empty items.
func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
