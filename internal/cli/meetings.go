// Package cli — meetings commands.
package cli

import (
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/jan-reimes/etsi-portal-tool/internal/portal"
	"github.com/jan-reimes/etsi-portal-tool/internal/scraper"
	"github.com/spf13/cobra"
)

var (
	meetingsTC         string
	meetingsListAll    bool
	meetingsUseBrowser bool
	meetingsRecursive  bool
)

var meetingsCmd = &cobra.Command{
	Use:     "meetings",
	Aliases: []string{"meeting", "mtg"},
	Short:   "List and manage ETSI meetings",
	Long: `Inspect meetings for committees on the ETSI portal.

The --tc flag accepts a numeric TBID, a short code (case-insensitive),
or a comma-separated list of either. Use 'tc list' to see known codes.

Subcommands:

  list    List meetings for one or more committees
  get     Show meeting details (not yet implemented)

Use --browser to use headless Chrome (chromedp) scraping instead of the
REST API. This is needed while the GetMeetings WCF payload is unknown.
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var meetingsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List meetings for one or more committees",
	Long: `List upcoming meetings for the given technical committee(s).

The --tc flag accepts:
  - Numeric TBID:   275
  - Short code:     STQ, stq, Stq (case-insensitive)
  - Comma-separated: 275,276  or  STQ,ERM

Use --recursive (-r) to auto-include all sub-committees (e.g.
--tc STQ -r expands to STQ + STQ Mobile).

Examples:

  etsi-portal-tool meetings list --tc 275
  etsi-portal-tool meetings list --tc STQ
  etsi-portal-tool meetings list --tc stq,erm
  etsi-portal-tool meetings list --tc STQ -r --browser
  etsi-portal-tool meetings list --tc 275 --all
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		tbids, err := portal.ResolveTCsWithChildren(meetingsTC, meetingsRecursive)
		if err != nil {
			return err
		}

		for i, tbid := range tbids {
			if i > 0 {
				fmt.Println()
			}
			if meetingsUseBrowser {
				if err := listMeetingsBrowser(tbid); err != nil {
					return err
				}
			} else {
				if err := listMeetingsAPI(tbid); err != nil {
					return err
				}
			}
		}
		return nil
	},
}

func listMeetingsAPI(tbid int) error {
	pc, err := newPortalClient()
	if err != nil {
		return fmt.Errorf("creating portal client: %w", err)
	}
	defer pc.Close()

	if err := ensureSession(pc); err != nil {
		return err
	}

	meetings, err := pc.Meetings().ListMeetings(tbid)
	if err != nil {
		return fmt.Errorf("listing meetings: %w", err)
	}

	printMeetings(meetings, tbid)
	return nil
}

func listMeetingsBrowser(tbid int) error {
	b, err := scraper.NewBrowser()
	if err != nil {
		return fmt.Errorf("creating browser: %w", err)
	}
	defer b.Close()

	s := scraper.New(b)
	ctx, cancel := b.NewContext(45 * time.Second)
	defer cancel()

	// Filter by committee name for the given TBID.
	tbName := portal.CommitteeName(tbid)

	meetings, err := s.ListMeetings(ctx, tbid, tbName)
	if err != nil {
		return fmt.Errorf("scraping meetings: %w", err)
	}

	if len(meetings) == 0 {
		fmt.Println("No meetings found.")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintf(w, "ID	TB	Title	Start	End	Location	Participants	Docs\n")
	fmt.Fprintf(w, "--	--	-----	-----	---	--------	------------	----\n")
	for _, m := range meetings {
		part := ""
		if m.F2FParticipants > 0 || m.OnlineParticipants > 0 {
			part = fmt.Sprintf("%d f2f / %d online", m.F2FParticipants, m.OnlineParticipants)
		}
		docs := ""
		if m.DocCount > 0 {
			docs = fmt.Sprintf("%d", m.DocCount)
		}
		fmt.Fprintf(w, "%s	%s	%s	%s	%s	%s	%s	%s\n",
			m.MeetingID, m.TB, m.Title, m.StartDate, m.EndDate, m.Location, part, docs)
	}
	w.Flush()

	fmt.Fprintf(os.Stderr, "\n%d meeting(s) found for %s (%d) via browser scrape.\n",
		len(meetings), portal.CommitteeName(tbid), tbid)
	return nil
}

func printMeetings(meetings []portal.MeetingListItem, tbid int) {
	if len(meetings) == 0 {
		fmt.Println("No meetings found.")
		return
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

	fmt.Fprintf(os.Stderr, "\n%d meeting(s) found for %s (%d).\n",
		len(meetings), portal.CommitteeName(tbid), tbid)
}

func init() {
	meetingsListCmd.Flags().StringVarP(&meetingsTC, "tc", "t", "", "Technical committee: TBID, short code, or comma-separated list (required)")
	meetingsListCmd.MarkFlagRequired("tc")
	meetingsListCmd.Flags().BoolVarP(&meetingsListAll, "all", "a", false, "Show past meetings too")
	meetingsListCmd.Flags().BoolVarP(&meetingsUseBrowser, "browser", "b", false, "Use headless browser scraping instead of REST API")
	meetingsListCmd.Flags().BoolVarP(&meetingsRecursive, "recursive", "r", false, "Include all sub-committees (e.g. STQ -r → STQ + STQ Mobile)")

	meetingsCmd.AddCommand(meetingsListCmd)
	RootCmd.AddCommand(meetingsCmd)
}
