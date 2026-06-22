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
  get     Show details for a committee, including parent and children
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

var tcGetCmd = &cobra.Command{
	Use:   "get [tc]",
	Short: "Show details for a committee, including parent and sub-committees",
	Long: `Show details for a specific technical committee.

Displays the committee name, TBID, description, aliases, parent
committee (if any), and any sub-committees (children).

Examples:

  etsi-portal-tool tc get STQ
  etsi-portal-tool tc get stqm
  etsi-portal-tool tc get 275
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		tbid, err := portal.ResolveTC(args[0])
		if err != nil {
			return err
		}

		c, ok := portal.KnownCommittees[tbid]
		if !ok {
			// Unknown numeric TBID — show minimal info.
			fmt.Printf("TBID:   %d\n", tbid)
			fmt.Printf("Code:   %s\n", portal.CommitteeName(tbid))
			fmt.Printf("Status: Not in registry (numeric TBID works, but no metadata available)\n")
			return nil
		}

		// Committee details.
		fmt.Printf("TBID:       %d\n", c.TBID)
		fmt.Printf("Code:       %s\n", c.Name)
		fmt.Printf("Description:%s\n", c.Desc)
		if len(c.Aliases) > 0 {
			fmt.Printf("Aliases:    %v\n", c.Aliases)
		}

		// Parent.
		if c.Parent > 0 {
			if parent := portal.ParentCommittee(c.TBID); parent != nil {
				fmt.Printf("Parent:     %s (%d)\n", parent.Name, parent.TBID)
			}
		} else {
			fmt.Printf("Parent:     — (top-level committee)\n")
		}

		// Children.
		subs := portal.SubCommittees(c.TBID)
		if len(subs) > 0 {
			fmt.Printf("Children:   %d sub-committee(s)\n", len(subs))
			for _, sub := range subs {
				aliases := ""
				if len(sub.Aliases) > 0 {
					aliases = fmt.Sprintf(" (aliases: %v)", sub.Aliases)
				}
				fmt.Printf("  → %s (%d)%s — %s\n", sub.Name, sub.TBID, aliases, sub.Desc)
			}
		} else {
			fmt.Printf("Children:   none\n")
		}

		return nil
	},
}

func init() {
	tcCmd.AddCommand(tcListCmd)
	tcCmd.AddCommand(tcGetCmd)
	RootCmd.AddCommand(tcCmd)
}
