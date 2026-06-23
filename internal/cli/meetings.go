// Package cli — meetings commands.
package cli

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
	"github.com/spf13/cobra"
)

var (
	meetingsTC          string
	meetingsListAll     bool
	meetingsRecursive   bool
	meetingsStartDate   string
	meetingsEndDate     string
	meetingsLimit       int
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
  get     Show meeting details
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

Use --recursive (-r) to include each committee's sub-committees server-side
(e.g. --tc STQ -r returns STQ + STQ Mobile). Use --all (-a) to also show past
meetings; by default only upcoming/ongoing meetings are listed.

Date filtering (combinable):
  -s, --start-date YYYY-MM-DD    Earliest start date (default: today)
  -e, --end-date   YYYY-MM-DD    Latest end date (default: unlimited)
  -l, --limit      N             Max meetings to show (default: unlimited)

When --start-date is provided it overrides the default date window, so you
can see past meetings without --all (e.g. --start-date 2025-01-01 shows
meetings from Jan 2025 onward). To narrow to a specific range combine
--start-date with --end-date.

Examples:

  etsi-portal-tool meetings list --tc 275
  etsi-portal-tool meetings list --tc STQ
  etsi-portal-tool meetings list --tc stq,erm
  etsi-portal-tool meetings list --tc 275 --all
  etsi-portal-tool meetings list --tc STQ -s 2026-01-01
  etsi-portal-tool meetings list --tc STQ -s 2026-06-01 -e 2026-12-31
  etsi-portal-tool meetings list --tc STQ -s 2026-06-01 -l 5
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		tbids, err := portal.ResolveTCs(meetingsTC)
		if err != nil {
			return err
		}
		return listMeetingsAPI(tbids, meetingsRecursive, meetingsListAll)
	},
}

func listMeetingsAPI(tbids []int, recursive, all bool) error {
	pc, err := newPortalClient()
	if err != nil {
		return fmt.Errorf("creating portal client: %w", err)
	}
	defer pc.Close()

	// GetMeetings is a public (unauthenticated) endpoint, so no session is
	// required to list meetings.
	meetings, err := pc.Meetings().ListMeetings(tbids, portal.ListMeetingsOptions{
		IncludeChildTbs: recursive,
		IncludePast:     all,
		StartDate:       meetingsStartDate,
		EndDate:         meetingsEndDate,
		Limit:           meetingsLimit,
	})
	if err != nil {
		return fmt.Errorf("listing meetings: %w", err)
	}

	printMeetings(meetings, tbids)
	return nil
}

func committeeLabel(tbids []int) string {
	names := make([]string, len(tbids))
	for i, t := range tbids {
		names[i] = portal.CommitteeName(t)
	}
	return strings.Join(names, ", ")
}

func printMeetings(meetings []portal.MeetingListItem, tbids []int) {
	label := committeeLabel(tbids)
	if len(meetings) == 0 {
		fmt.Printf("No meetings found for %s.\n", label)
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintf(w, "ID\tTitle\tDate\tLocation\tStatus\n")
	fmt.Fprintf(w, "--\t-----\t----\t--------\t------\n")
	for _, m := range meetings {
		date := m.StartDate
		if len(date) > 10 {
			date = date[:10]
		}
		status := m.MeetingPeriod
		if status == "" {
			status = m.Status
		}
		if status == "" {
			status = "upcoming"
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n", m.ID, m.Title, date, m.Location, status)
	}
	w.Flush()

	fmt.Fprintf(os.Stderr, "\n%d meeting(s) found for %s.\n", len(meetings), label)
}

var meetingsGetCmd = &cobra.Command{
	Use:   "get [meeting-id]",
	Short: "Show meeting details",
	Long: `Show full details for a single meeting.

Requires the meeting ID (from 'meetings list') and the committee code.

Examples:

  etsi-portal-tool meetings get 82821 --tc STQ
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		meetingID := args[0]
		if !isNumeric(meetingID) {
			return fmt.Errorf("meeting ID must be numeric, got %q", meetingID)
		}
		tbids, err := portal.ResolveTCs(meetingsTC)
		if err != nil {
			return err
		}
		if len(tbids) != 1 {
			return fmt.Errorf("meetings get requires exactly one TC, got %d from %q", len(tbids), meetingsTC)
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		meeting, err := pc.Meetings().GetMeeting(tbids[0], mustAtoi(meetingID))
		if err != nil {
			return err
		}

		printMeetingDetail(meeting)
		return nil
	},
}

func printMeetingDetail(m *portal.MeetingListItem) {
	fmt.Printf("ID:            %d\n", m.ID)
	fmt.Printf("Committee:     %s (TBID %d)\n", m.TB, m.TBID)
	fmt.Printf("Title:         %s\n", m.Title)
	if m.ShortTitle != "" {
		fmt.Printf("Short Title:   %s\n", m.ShortTitle)
	}
	fmt.Printf("Type:          %s\n", m.Type)
	fmt.Printf("Period:        %s\n", m.MeetingPeriod)
	fmt.Printf("Status:        %s\n", m.Status)
	fmt.Printf("Location:      %s\n", m.Location)
	if m.Country != "" {
		fmt.Printf("Country:       %s\n", m.Country)
	}
	fmt.Printf("Start Date:    %s\n", m.StartDate)
	fmt.Printf("End Date:      %s\n", m.EndDate)
	fmt.Printf("Documents:     %d\n", m.DocCount)
	if m.Registered {
		fmt.Printf("Registered:    Yes\n")
	}
	url := fmt.Sprintf("https://portal.etsi.org/meetings/meeting?id=%d", m.ID)
	fmt.Printf("Portal URL:    %s\n", url)
}

func init() {
	meetingsListCmd.Flags().StringVarP(&meetingsTC, "tc", "t", "", "Technical committee: TBID, short code, or comma-separated list (required)")
	meetingsListCmd.MarkFlagRequired("tc")
	meetingsListCmd.Flags().BoolVarP(&meetingsListAll, "all", "a", false, "Show past meetings too")
	meetingsListCmd.Flags().BoolVarP(&meetingsRecursive, "recursive", "r", false, "Include all sub-committees (e.g. STQ -r → STQ + STQ Mobile)")
	meetingsListCmd.Flags().StringVarP(&meetingsStartDate, "start-date", "s", "", "Earliest start date (YYYY-MM-DD, default: today)")
	meetingsListCmd.Flags().StringVarP(&meetingsEndDate, "end-date", "e", "", "Latest end date (YYYY-MM-DD, default: unlimited)")
	meetingsListCmd.Flags().IntVarP(&meetingsLimit, "limit", "l", 0, "Max meetings to show (default: unlimited)")

	meetingsCmd.AddCommand(meetingsListCmd)
	meetingsCmd.AddCommand(meetingsGetCmd)
	meetingsGetCmd.Flags().StringVarP(&meetingsTC, "tc", "t", "", "Technical committee: TBID or short code (required)")
	meetingsGetCmd.MarkFlagRequired("tc")
	RootCmd.AddCommand(meetingsCmd)
}

// mustAtoi converts a string to int, panicking on failure.
// Use only when the input has been validated (e.g. by isNumeric).
func mustAtoi(s string) int {
	var n int
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}
