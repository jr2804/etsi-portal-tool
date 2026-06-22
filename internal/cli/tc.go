// Package cli — technical committee (tc) commands.
package cli

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/jan-reimes/etsi-portal-tool/internal/portal"
	"github.com/spf13/cobra"
)

var tcCmd = &cobra.Command{
	Use:     "tc",
	Aliases: []string{"committee", "tb"},
	Short:   "List and inspect ETSI technical committees",
	Long: `Work with ETSI technical committees (TCs).

TCs can be referenced by numeric TBID (e.g. 275) or by short code
(e.g. STQ, stqm, STQ-Mobile — matching is case-insensitive and
ignores spaces/dashes). Multiple TCs can be comma-separated.

Some committees have sub-committees (e.g. STQ → STQ Mobile). Sub-committees
can be referenced independently by their own TBID or short code.

Subcommands:

  list    Show all known committees
  get     Show details for a specific committee (not yet implemented)
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var tcListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all known technical committees",
	Long: `List all ETSI technical committees known to this tool.

The registry is maintained manually — not all ETSI committees are listed.
Any numeric TBID can still be used with --tc even if it doesn't appear here.

Sub-committees are indented under their parent committee.

Examples:

  etsi-portal-tool tc list
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		committees := portal.AllCommittees()

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintf(w, "TBID\tCode\tDescription\tParent\n")
		fmt.Fprintf(w, "----\t----\t-----------\t------\n")
		for _, c := range committees {
			parent := ""
			if c.Parent > 0 {
				parent = portal.CommitteeName(c.Parent)
			}
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\n", c.TBID, c.Name, c.Desc, parent)
		}
		w.Flush()

		fmt.Fprintf(os.Stderr, "\n%d committee(s) registered.\n", len(committees))
		fmt.Fprintf(os.Stderr, "Note: any numeric TBID can be used with --tc even if not listed.\n")
		return nil
	},
}

func init() {
	tcCmd.AddCommand(tcListCmd)
	RootCmd.AddCommand(tcCmd)
}
