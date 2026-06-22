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
	meetingsTBID      int
	meetingsListAll   bool
	meetingsUseBrowser bool
)

var meetingsCmd = &cobra.Command{
	Use:     "meetings",
	Aliases: []string{"meeting", "mtg"},
	Short:   "List and manage ETSI meetings",
	Long: `Inspect meetings for committees on the ETSI portal.

Subcommands:

  list    List meetings for a committee (use --tbid)
  get     Show meeting details (not yet implemented)

Use --browser to use headless Chrome (chromedp) scraping instead of the
REST API. This is useful when the GetMeetings WCF payload is unknown.
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var meetingsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List meetings for a committee",
	Long: `List all meetings for a given TBID (technical committee).

Uses the Meetings.svc/GetMeetings REST API by default. Falls back
to the --browser flag for headless Chrome scraping.

Examples:

  etsi-portal-tool meetings list --tbid 275       # STQ (REST API)
  etsi-portal-tool meetings list --tbid 275 --all  # past and future
  etsi-portal-tool meetings list --tbid 275 --browser  # use chromedp
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if meetingsUseBrowser {
			return listMeetingsBrowser(meetingsTBID)
		}
		return listMeetingsAPI(meetingsTBID)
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
	fmt.Fprintf(w, "TB	Title	Start	End	Location	Participants	Docs\n")
	fmt.Fprintf(w, "--	-----	-----	---	--------	------------	----\n")
	for _, m := range meetings {
		part := ""
		if m.F2FParticipants > 0 || m.OnlineParticipants > 0 {
			part = fmt.Sprintf("%d f2f / %d online", m.F2FParticipants, m.OnlineParticipants)
		}
		docs := ""
		if m.DocCount > 0 {
			docs = fmt.Sprintf("%d", m.DocCount)
		}
		fmt.Fprintf(w, "%s	%s	%s	%s	%s	%s	%s\n",
			m.TB, m.Title, m.StartDate, m.EndDate, m.Location, part, docs)
	}
	w.Flush()

	fmt.Fprintf(os.Stderr, "\n%d meeting(s) found for TBID %d (%s) via browser scrape.\n",
		len(meetings), tbid, portal.CommitteeName(tbid))
	return nil
}

func printMeetings(meetings []portal.MeetingListItem, tbid int) {
	if len(meetings) == 0 {
		fmt.Println("No meetings found.")
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintf(w, "ID	Title	Date	Venue	Status\n")
	fmt.Fprintf(w, "--	-----	----	-----	------\n")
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
		fmt.Fprintf(w, "%d	%s	%s	%s	%s\n", m.ID, m.Title, date, m.Venue, status)
	}
	w.Flush()

	fmt.Fprintf(os.Stderr, "\n%d meeting(s) found for TBID %d (%s).\n",
		len(meetings), tbid, portal.CommitteeName(tbid))
}

func init() {
	meetingsListCmd.Flags().IntVarP(&meetingsTBID, "tbid", "t", 0, "Technical committee TBID (required)")
	meetingsListCmd.MarkFlagRequired("tbid")
	meetingsListCmd.Flags().BoolVarP(&meetingsListAll, "all", "a", false, "Show past meetings too")
	meetingsListCmd.Flags().BoolVarP(&meetingsUseBrowser, "browser", "b", false, "Use headless browser scraping instead of REST API")

	meetingsCmd.AddCommand(meetingsListCmd)
	RootCmd.AddCommand(meetingsCmd)
}
