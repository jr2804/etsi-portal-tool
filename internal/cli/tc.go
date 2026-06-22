// Package cli — technical committee (tc) commands.
package cli

import (
	"fmt"
	"os"
	"text/tabwriter"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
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
	Long: `List all ETSI technical committees.

By default the list is fetched live from the portal's TB selector
(portal.etsi.org/tb.aspx), so it always reflects the current set of bodies.
If the portal is unreachable, the built-in offline registry is used instead.

Examples:

  etsi-portal-tool tc list
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		committees, src := loadCommittees()

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintf(w, "TBID\tCode\tType\tDescription\tParent\n")
		fmt.Fprintf(w, "----\t----\t----\t-----------\t------\n")
		for _, c := range committees {
			if c.Parent > 0 {
				continue // show top-level bodies only in the list
			}
			parent := ""
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n", c.TBID, c.Name, c.Type, c.Desc, parent)
		}
		w.Flush()

		topLevel := 0
		for _, c := range committees {
			if c.Parent == 0 {
				topLevel++
			}
		}
		fmt.Fprintf(os.Stderr, "\n%d committee(s) listed (%d total with sub-committees). Source: %s.\n",
			topLevel, len(committees), src)
		fmt.Fprintf(os.Stderr, "Any numeric TBID can be used with --tc even if not listed.\n")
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

		// Prefer live hierarchy; fall back to the offline registry.
		c, ok := committeeByTBID(tbid)
		if !ok {
			// Unknown numeric TBID — show minimal info.
			fmt.Printf("TBID:   %d\n", tbid)
			fmt.Printf("Code:   %s\n", portal.CommitteeName(tbid))
			fmt.Printf("Status: Not in registry (numeric TBID works, but no metadata available)\n")
			return nil
		}

		// Committee details.
		fmt.Printf("TBID:        %d\n", c.TBID)
		fmt.Printf("Code:        %s\n", c.Name)
		fmt.Printf("Description: %s\n", c.Desc)
		if c.Type != "" {
			fmt.Printf("Type:        %s\n", c.Type)
		}
		if len(c.Aliases) > 0 {
			fmt.Printf("Aliases:     %v\n", c.Aliases)
		}

		// Parent.
		if c.Parent > 0 {
			fmt.Printf("Parent:      %s (%d)\n", portal.CommitteeName(c.Parent), c.Parent)
		} else {
			fmt.Printf("Parent:      — (top-level committee)\n")
		}

		// Children (from live SubTBs when available, else offline registry).
		subs := childrenOf(c)
		if len(subs) > 0 {
			fmt.Printf("Children:    %d sub-committee(s)\n", len(subs))
			for _, sub := range subs {
				aliases := ""
				if len(sub.Aliases) > 0 {
					aliases = fmt.Sprintf(" (aliases: %v)", sub.Aliases)
				}
				fmt.Printf("  → %s (%d)%s — %s\n", sub.Name, sub.TBID, aliases, sub.Desc)
			}
		} else {
			fmt.Printf("Children:    none\n")
		}

		return nil
	},
}

// loadCommittees returns the committee list to display, preferring a live fetch
// from the portal and falling back to the offline registry. The returned src
// string describes where the data came from (for the footer).
func loadCommittees() ([]portal.Committee, string) {
	pc, err := newPortalClient()
	if err == nil {
		defer pc.Close()
		if live, err := pc.FetchCommittees(); err == nil {
			return live, "live (portal.etsi.org/tb.aspx)"
		}
	}
	return portal.AllCommittees(), "offline registry (portal unreachable)"
}

// committeeIndex builds a TBID→Committee lookup from the live/fallback list.
func committeeIndex() map[int]portal.Committee {
	list, _ := loadCommittees()
	idx := make(map[int]portal.Committee, len(list))
	for _, c := range list {
		idx[c.TBID] = c
	}
	return idx
}

func committeeByTBID(tbid int) (portal.Committee, bool) {
	c, ok := committeeIndex()[tbid]
	return c, ok
}

// childrenOf returns the sub-committees of c, preferring live SubTBs and
// resolving their metadata from the current index.
func childrenOf(c portal.Committee) []portal.Committee {
	idx := committeeIndex()
	var childTBIDs []int
	if len(c.SubTBs) > 1 {
		childTBIDs = c.SubTBs[1:] // SubTBs[0] is the body itself
	}
	if len(childTBIDs) == 0 {
		return portal.SubCommittees(c.TBID) // offline fallback
	}
	var result []portal.Committee
	for _, id := range childTBIDs {
		if child, ok := idx[id]; ok {
			result = append(result, child)
		} else {
			result = append(result, portal.Committee{TBID: id, Parent: c.TBID, Name: portal.CommitteeName(id)})
		}
	}
	return result
}

func init() {
	tcCmd.AddCommand(tcListCmd)
	tcCmd.AddCommand(tcGetCmd)
	RootCmd.AddCommand(tcCmd)
}
