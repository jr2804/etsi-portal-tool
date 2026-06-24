// Package cli — work items commands.
package cli

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

var (
	wiTC string
)

var workitemsCmd = &cobra.Command{
	Use:     "workitems",
	Aliases: []string{"wi", "workitem", "work-item"},
	Short:   "List work items for a committee",
	Long: `List active work items (WIs) for a committee from the ETSI Work Programme.

Scrapes the server-rendered HTML table at Portal_WI/form1.asp.
Shows WI code, title, version, current status, next status, and rapporteur.

Examples:

  etsi-portal-tool workitems list --tc STQ
  etsi-portal-tool wi list -t STQ
  etsi-portal-tool wi list -t 275
`,
}

var workitemsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List work items for a committee",
	RunE: func(cmd *cobra.Command, args []string) error {
		tbids, err := portal.ResolveTCs(wiTC)
		if err != nil {
			return err
		}
		if len(tbids) != 1 {
			return fmt.Errorf("workitems list requires exactly one TC, got %d from %q", len(tbids), wiTC)
		}
		tbid := tbids[0]

		// Create portal client for authenticated HTTP.
		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		// Fetch the work items page using the authenticated client.
		url := fmt.Sprintf("https://portal.etsi.org/Portal_WI/form1.asp?tbid=%d&SubTB=%d,634&Alone=1", tbid, tbid)
		html, err := pc.Documents().FetchPage(url)
		if err != nil {
			return fmt.Errorf("fetching work items: %w", err)
		}

		doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(html)))
		if err != nil {
			return fmt.Errorf("parsing HTML: %w", err)
		}

		type WorkItem struct {
			Code         string
			Title        string
			Version      string
			Status       string
			NextStatus   string
			Rapporteur   string
			SubCommittee string
		}

		var items []WorkItem
		var currentSub string

		// The page has a simple table with summary="Results".
		// - <TR class="BANNER"><TH colspan="7">STQ</TH></TR> = sub-committee header
		// - <TR class="ODD"> or <TR class="EVEN"> = data rows
		//   Cells: [0] WI code+title link, [1] changed flag, [2] download, [3] version,
		//          [4] status, [5] next status, [6] rapporteur
		doc.Find("table[summary='Results'] tr").Each(func(i int, row *goquery.Selection) {
			// Check for sub-committee banner
			if row.HasClass("BANNER") {
				th := row.Find("th")
				if th.Length() > 0 {
					currentSub = strings.TrimSpace(th.Text())
				}
				return
			}

			// Only process ODD/EVEN rows (data rows)
			if !row.HasClass("ODD") && !row.HasClass("EVEN") {
				return
			}

			// First cell should contain a link with WI code
			firstCell := row.Find("td").First()
			firstLink := firstCell.Find("a").First()
			if firstLink.Length() == 0 {
				return
			}
			linkText := strings.TrimSpace(firstLink.Text())
			if linkText == "" {
				return
			}

			wi := WorkItem{SubCommittee: currentSub}

			// The first cell contains: <a>WI-CODE</a> <BR> Title text
			// e.g. "DEG/STQ-318 (EG 204 110)" with title "Unified test methods and requirements"
			wi.Code = linkText
			// Title is the text after the link in the first cell
			fullText := strings.TrimSpace(firstCell.Text())
			if strings.HasPrefix(fullText, linkText) {
				wi.Title = strings.TrimSpace(fullText[len(linkText):])
			}

			// Get all cells
			cells := row.Find("td")
			if cells.Length() >= 7 {
				wi.Version = strings.TrimSpace(cells.Eq(3).Text())
				wi.Status = strings.TrimSpace(cells.Eq(4).Text())
				wi.NextStatus = strings.TrimSpace(cells.Eq(5).Text())
				wi.Rapporteur = strings.TrimSpace(cells.Eq(6).Text())
			}

			// Clean up status text (remove "Status has changed within the last N days" prefix)
			statusRe := regexp.MustCompile(`Status has changed within the last \d+ days\s*`)
			wi.Status = statusRe.ReplaceAllString(wi.Status, "")
			wi.Status = strings.TrimSpace(wi.Status)

			items = append(items, wi)
		})

		if len(items) == 0 {
			pterm.Warning.Println("No work items found.")
			return nil
		}

		// Display as table
		headers := []string{"WI Code", "Title", "Version", "Status", "Next", "Rapporteur", "Sub-TC"}
		rows := make([][]string, 0, len(items))
		for _, wi := range items {
			rows = append(rows, []string{
				wi.Code,
				truncateString(wi.Title, 50),
				wi.Version,
				truncateString(wi.Status, 40),
				wi.NextStatus,
				wi.Rapporteur,
				wi.SubCommittee,
			})
		}
		pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(append([][]string{headers}, rows...)).Render()
		pterm.Info.Printfln("%d work item(s) found for %s.", len(items), portal.CommitteeName(tbid))
		return nil
	},
}

func init() {
	workitemsListCmd.Flags().StringVarP(&wiTC, "tc", "t", "", "Committee: TBID or short code (required)")
	workitemsListCmd.MarkFlagRequired("tc")

	workitemsCmd.AddCommand(workitemsListCmd)
	RootCmd.AddCommand(workitemsCmd)
}
