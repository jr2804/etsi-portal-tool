// Package cli — meetings commands.
package cli

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/jan-reimes/etsi-portal-tool/internal/portal"
	"github.com/spf13/cobra"
)

var (
	meetingsTBID    int
	meetingsListAll bool
)

var meetingsCmd = &cobra.Command{
	Use:     "meetings",
	Aliases: []string{"meeting", "mtg"},
	Short:   "List and manage ETSI meetings",
	Long: `Inspect meetings for committees on the ETSI portal.

Subcommands:

  list    List meetings for a committee (use --tbid)
  get     Show meeting details (not yet implemented)
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var meetingsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List meetings for a committee",
	Long: `List all meetings for a given TBID (technical committee).

Examples:

  etsi-portal-tool meetings list --tbid 275       # STQ
  etsi-portal-tool meetings list --tbid 275 --all  # past and future
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		meetings, err := pc.Meetings().ListMeetings(meetingsTBID)
		if err != nil {
			return fmt.Errorf("listing meetings: %w", err)
		}

		if len(meetings) == 0 {
			fmt.Println("No meetings found.")
			return nil
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintf(w, "ID\tTitle\tDate\tVenue\tStatus\n")
		fmt.Fprintf(w, "--\t-----\t----\t-----\t------\n")
		for _, m := range meetings {
			date := m.StartDate
			if len(date) > 10 {
				date = date[:10]
			}
			status := m.StatusDescription
			if status == "" {
				if m.IsPastEvent {
					status = "past"
				} else {
					status = "upcoming"
				}
			}
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n", m.ID, m.Title, date, m.Venue, status)
		}
		w.Flush()

		fmt.Fprintf(os.Stderr, "\n%d meeting(s) found for TBID %d (%s).\n",
			len(meetings), meetingsTBID, portal.CommitteeName(meetingsTBID))
		return nil
	},
}

func init() {
	meetingsListCmd.Flags().IntVarP(&meetingsTBID, "tbid", "t", 0, "Technical committee TBID (required)")
	meetingsListCmd.MarkFlagRequired("tbid")
	meetingsListCmd.Flags().BoolVarP(&meetingsListAll, "all", "a", false, "Show past meetings too")

	meetingsCmd.AddCommand(meetingsListCmd)
	RootCmd.AddCommand(meetingsCmd)
}
