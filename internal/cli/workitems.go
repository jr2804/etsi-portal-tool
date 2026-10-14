// Package cli — work items commands.
package cli

import (
	"fmt"
	"strings"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

var (
	wiTC   string
	wiJSON bool
)

var workitemsCmd = &cobra.Command{
	Use:     "workitems",
	Aliases: []string{"wi", "workitem", "work-item"},
	Short:   "List work items for a committee",
	Long: `List active work items (WIs) for a committee from the ETSI Work Programme.

Scrapes the server-rendered HTML table at Portal_WI/form1.asp.
Shows WI code, ETSI number, title, version, current status, next status, rapporteur,
WKI-ID and sub-committee. An ETSI number the portal has not assigned yet is shown as
"number not yet assigned".

The rapporteur is listed exactly as this page publishes it — surname first
("Sampleman Andre"). The report page renders the same person given first, so use
'workitems show <WKI-ID>' when the name order matters. The table truncates long
cells to your terminal width; '--json' returns the full records.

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

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		items, err := pc.WorkItems().ListWorkItems(tbid)
		if err != nil {
			return err
		}

		if len(items) == 0 {
			pterm.Warning.Println("No work items found.")
			return nil
		}

		headers := []string{"WI Code", "Title", "Version", "Status", "Next", "Rapporteur", "WKI-ID", "Sub-TC"}
		rows := make([][]string, 0, len(items))
		for _, wi := range items {
			rows = append(rows, []string{
				wiCodeLabel(wi),
				// No truncation: the portal's titles are needed in full (they are
				// long by nature), and pterm fits the table to the terminal anyway.
				wi.Title,
				wi.Version,
				wi.Status,
				wi.NextStatus,
				wi.Rapporteur,
				wi.WKIID,
				wi.SubCommittee,
			})
		}
		if wiJSON {
			return printJSON(items)
		}

		pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(append([][]string{headers}, rows...)).Render()
		pterm.Info.Printfln("%d work item(s) found for %s.", len(items), portal.CommitteeName(tbid))
		return nil
	},
}

// wiCodeLabel renders a work item's code with its ETSI number, or says so when
// the portal published the slot but has not assigned a number yet: it renders
// those as "(TS )", an empty parenthesis pair that reads like a rendering error
// (reported from the STQ#83 report build).
func wiCodeLabel(wi portal.WorkItem) string {
	switch {
	case wi.Number != "":
		return wi.Code + " (" + wi.Number + ")"
	case wi.NumberSlot:
		return wi.Code + " (number not yet assigned)"
	default:
		return wi.Code
	}
}

var workitemsShowCmd = &cobra.Command{
	Use:   "show <WKI-ID>",
	Short: "Show one work item's full record from the portal",
	Long: `Fetch the portal's work-item report page (webapp/WorkProgram/Report_WorkItem.asp)
and show what the list cannot carry: the given-first rapporteur, the Technical
Officer, the creation date, the supporting organisations, the keywords, the full
title and the scope.

Take the id from the WKI-ID column of 'workitems list' (or its --json output).
The report page is public, so this needs no session.

Examples:

  etsi-portal-tool workitems show 78260
  etsi-portal-tool wi show 78260 --json
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		d, err := pc.WorkItems().WorkItemDetails(args[0])
		if err != nil {
			return err
		}
		if wiJSON {
			return printJSON(d)
		}

		rows := [][]string{{"Field", "Value"}}
		for _, f := range []struct{ label, value string }{
			{"Reference", d.Reference},
			{"ETSI number", d.Number},
			{"Technical body", d.TechnicalBody},
			{"Status", d.CurrentStatus},
			{"Creation date", d.CreationDate},
			{"Rapporteur", d.Rapporteur},
			{"Technical officer", d.TechnicalOfficer},
			{"Harmonised", d.HarmonisedStandard},
			{"Title", d.Title},
			{"Scope", d.Scope},
			{"Supporting organisations", strings.Join(d.SupportingOrganizations, "; ")},
			{"Keywords", strings.Join(d.Keywords, "; ")},
			{"Report page", d.ReportURL},
		} {
			if f.value != "" {
				rows = append(rows, []string{f.label, f.value})
			}
		}
		pterm.DefaultSection.Println(fmt.Sprintf("Work item %s", d.Reference))
		pterm.DefaultTable.WithBoxed().WithData(rows).Render()
		return nil
	},
}

func init() {
	workitemsListCmd.Flags().StringVarP(&wiTC, "tc", "t", "", "Committee: TBID or short code (required)")
	workitemsListCmd.Flags().BoolVar(&wiJSON, "json", false, "Print the work items as JSON (full titles, WKI ids, ETSI numbers)")
	workitemsListCmd.MarkFlagRequired("tc")

	workitemsShowCmd.Flags().BoolVar(&wiJSON, "json", false, "Print the work item as JSON")

	workitemsCmd.AddCommand(workitemsShowCmd)

	workitemsCmd.AddCommand(workitemsListCmd)
	RootCmd.AddCommand(workitemsCmd)
}
