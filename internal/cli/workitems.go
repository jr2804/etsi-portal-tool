// Package cli — work items commands.
package cli

import (
	"fmt"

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
