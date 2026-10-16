// Package cli — meetings commands.
package cli

import (
	"fmt"
	"strings"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

var (
	meetingsTC        string
	meetingsListAll   bool
	meetingsRecursive bool
	meetingsStartDate string
	meetingsEndDate   string
	meetingsLimit     int
	meetingsJSON      bool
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
  find    Find a meeting by title, number or id across the whole history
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

	if meetingsJSON {
		return printJSON(meetings)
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
		pterm.Warning.Printfln("No meetings found for %s.", label)
		return
	}

	headers := []string{"ID", "Title", "Date", "Location", "Status"}
	rows := make([][]string, 0, len(meetings))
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
		rows = append(rows, []string{
			fmt.Sprintf("%d", m.ID),
			m.Title,
			date,
			m.Location,
			status,
		})
	}
	pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(append([][]string{headers}, rows...)).Render()

	pterm.Info.Printfln("%d meeting(s) found for %s.", len(meetings), label)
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

		if meetingsJSON {
			return printJSON(meeting)
		}
		printMeetingDetail(meeting)
		return nil
	},
}

var meetingsFindCmd = &cobra.Command{
	Use:   "find [query]",
	Short: "Find a meeting by title, number or id — across the whole history",
	Long: `Find meetings by title, short title or id, searching the FULL history.

Unlike 'meetings list', which hides past meetings unless you pass --all, this
searches everything: resolving a meeting from last year should not require
knowing that a date window exists.

Every match is printed, never one record: "STQ#82" matches both STQ#82-Plenary
and STQMOBILE#82 (the latter only with --recursive), and collapsing that to a
single answer would be silently wrong for one of them.

Matching is case-insensitive; every alphanumeric part of the query must appear in
the meeting's title, short title, committee or id, with a punctuation-stripped pass
as a fallback. A number matches an id, a number fragment matches a title, so all of
these reach STQ#82-Plenary:

  meetings find 82821 --tc STQ
  meetings find "STQ#82" --tc STQ
  meetings find stq82 --tc STQ

Examples:

  etsi-portal-tool meetings find "STQ#82" --tc STQ -r
  etsi-portal-tool meetings find "STQ#78" --tc STQ
  etsi-portal-tool meetings find plenary --tc STQ --json
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		tbids, err := portal.ResolveTCs(meetingsTC)
		if err != nil {
			return err
		}
		return findMeetingsAPI(tbids, args[0], meetingsRecursive)
	},
}

func findMeetingsAPI(tbids []int, query string, recursive bool) error {
	pc, err := newPortalClient()
	if err != nil {
		return fmt.Errorf("creating portal client: %w", err)
	}
	defer pc.Close()

	// GetMeetings is a public (unauthenticated) endpoint, so a search needs no session.
	matches, err := pc.Meetings().FindMeetings(tbids, query, recursive)
	if err != nil {
		return fmt.Errorf("searching meetings: %w", err)
	}
	if len(matches) == 0 {
		// Deliberately an error, not an empty table: a search that silently finds
		// nothing looks like a broken command rather than a wrong query.
		return fmt.Errorf("no meeting matches %q for %s — searched the whole history; "+
			"--tc takes a TBID or short code, -r adds sub-committees", query, committeeLabel(tbids))
	}
	if meetingsJSON {
		return printJSON(matches)
	}
	printMeetings(matches, tbids)
	return nil
}

func printMeetingDetail(m *portal.MeetingListItem) {
	pterm.DefaultSection.Println("Meeting Details")

	rows := [][]string{
		{"ID", fmt.Sprintf("%d", m.ID)},
		{"Committee", fmt.Sprintf("%s (TBID %d)", m.TB, m.TBID)},
		{"Title", m.Title},
	}
	if m.ShortTitle != "" {
		rows = append(rows, []string{"Short Title", m.ShortTitle})
	}
	rows = append(rows, []string{"Type", m.Type})
	rows = append(rows, []string{"Period", m.MeetingPeriod})
	rows = append(rows, []string{"Status", m.Status})
	rows = append(rows, []string{"Location", m.Location})
	if m.Country != "" {
		rows = append(rows, []string{"Country", m.Country})
	}
	rows = append(rows, []string{"Start Date", m.StartDate})
	rows = append(rows, []string{"End Date", m.EndDate})
	rows = append(rows, []string{"Documents", fmt.Sprintf("%d", m.DocCount)})
	if m.Registered {
		rows = append(rows, []string{"Registered", "Yes"})
	}
	url := fmt.Sprintf("https://portal.etsi.org/meetings/meeting?id=%d", m.ID)
	rows = append(rows, []string{"Portal URL", url})

	pterm.DefaultTable.WithBoxed().WithData(append([][]string{{"Field", "Value"}}, rows...)).Render()
}

func init() {
	meetingsListCmd.Flags().StringVarP(&meetingsTC, "tc", "t", "", "Technical committee: TBID, short code, or comma-separated list (required)")
	meetingsListCmd.MarkFlagRequired("tc")
	meetingsListCmd.Flags().BoolVarP(&meetingsListAll, "all", "a", false, "Show past meetings too")
	meetingsListCmd.Flags().BoolVarP(&meetingsRecursive, "recursive", "r", false, "Include all sub-committees (e.g. STQ -r → STQ + STQ Mobile)")
	meetingsListCmd.Flags().StringVarP(&meetingsStartDate, "start-date", "s", "", "Earliest start date (YYYY-MM-DD, default: today)")
	meetingsListCmd.Flags().StringVarP(&meetingsEndDate, "end-date", "e", "", "Latest end date (YYYY-MM-DD, default: unlimited)")
	meetingsListCmd.Flags().IntVarP(&meetingsLimit, "limit", "l", 0, "Max meetings to show (default: unlimited)")
	meetingsListCmd.Flags().BoolVar(&meetingsJSON, "json", false, "Print the meetings as JSON")
	meetingsGetCmd.Flags().BoolVar(&meetingsJSON, "json", false, "Print the meeting as JSON")

	meetingsCmd.AddCommand(meetingsListCmd)
	meetingsCmd.AddCommand(meetingsGetCmd)
	meetingsGetCmd.Flags().StringVarP(&meetingsTC, "tc", "t", "", "Technical committee: TBID or short code (required)")
	meetingsGetCmd.MarkFlagRequired("tc")
	meetingsFindCmd.Flags().StringVarP(&meetingsTC, "tc", "t", "", "Technical committee: TBID, short code, or comma-separated list (required)")
	meetingsFindCmd.MarkFlagRequired("tc")
	meetingsFindCmd.Flags().BoolVarP(&meetingsRecursive, "recursive", "r", false, "Include all sub-committees (e.g. STQ -r → STQ + STQ Mobile)")
	meetingsFindCmd.Flags().BoolVar(&meetingsJSON, "json", false, "Print the matches as JSON")
	meetingsCmd.AddCommand(meetingsFindCmd)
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
