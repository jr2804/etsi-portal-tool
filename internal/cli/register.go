// Package cli — meeting registration and participation commands.
package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"text/tabwriter"

	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

// useJSON enables JSON output for applicable commands.
var useJSON bool

// meetingRegCmd is the parent for registration subcommands.
var meetingRegCmd = &cobra.Command{
	Use:   "register",
	Short: "Meeting registration and participation management",
	Long: `Manage meeting registration, deregistration, and presence recording.

Uses the Meetings.svc REST API for registration operations:

  - status — check your registration status for a meeting
  - signup — register for a meeting (GoToWebinar integration)
  - cancel — deregister from a meeting
  - person — show your person data
  - whoami — check session auth status
  - roles — list available meeting roles
  - permissions — show your write permissions for a meeting
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var meetingRegStatusCmd = &cobra.Command{
	Use:   "status [meeting-id]",
	Short: "Show your registration status for a meeting",
	Long: `Show detailed registration status for a meeting.

Displays whether you're registered, allowed to register/deregister,
presence status, and meeting details.

Examples:

  etsi-portal-tool register status 82821
  etsi-portal-tool register status 82821 --json
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		meetingID, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("meeting ID must be a number, got %q", args[0])
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		reg, err := pc.Meetings().GetRegistration(meetingID)
		if err != nil {
			return fmt.Errorf("getting registration: %w", err)
		}

		if useJSON {
			return printJSON(reg)
		}

		pterm.DefaultSection.Println("Registration Status")

		rows := [][]string{
			{"Meeting", fmt.Sprintf("%s (ID %d)", reg.Title, reg.MeetingID)},
			{"Committee", fmt.Sprintf("%s (TBID %d)", reg.TB, reg.TBID)},
			{"Period", fmt.Sprintf("%s — %s (%s)", reg.StartDate[:10], reg.EndDate[:10], reg.MeetingPeriod)},
			{"Location", fmt.Sprintf("%s, %s", reg.Location, reg.Country)},
			{"", ""},
			{"Registered", fmt.Sprintf("%v", reg.Registered)},
			{"Presence", fmt.Sprintf("%d (type %d)", derefInt(reg.PresenceStatus), derefInt(reg.UserPresenceType))},
			{"Allow register", fmt.Sprintf("%v", reg.AllowedToRegister)},
			{"Allow deregister", fmt.Sprintf("%v", reg.AllowedToDeregister)},
			{"Record presence", fmt.Sprintf("%v", reg.RecordOwnPresenceAllowed)},
			{"Online provider", reg.OnlineMeetingProvider},
			{"", ""},
			{"Attendees", fmt.Sprintf("%d online, %d f2f", reg.AttendeesOnline, reg.Attendeesf2f)},
			{"Documents", fmt.Sprintf("%d", reg.DocCount)},
			{"Check-in", reg.CheckInDate},
		}
		if reg.PersonalOnlineMeetingURL != "" {
			rows = append(rows, []string{"Personal URL", reg.PersonalOnlineMeetingURL})
		}

		pterm.DefaultTable.WithBoxed().WithData(append([][]string{{"Field", "Value"}}, rows...)).Render()

		return nil
	},
}

var meetingSignupCmd = &cobra.Command{
	Use:   "signup [meeting-id]",
	Short: "Register for a meeting (GoToWebinar)",
	Long: `Register for a meeting's GoToWebinar/online component.

This accepts the GoToWebinar invitation for the meeting. If successful,
it returns your personal online meeting URL.

NOTE: Only works for meetings where AllowedToRegister is true (registration
period open) and that use GoToWebinar. Many meetings use GoToMeeting
instead, for which this endpoint returns an appropriate error.

Examples:

  etsi-portal-tool register signup 82821
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		meetingID, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("meeting ID must be a number, got %q", args[0])
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		registered, err := pc.Meetings().RegisterForMeeting(meetingID)
		if err != nil {
			return fmt.Errorf("registration failed: %w", err)
		}

		if registered {
			pterm.Success.Printfln("Successfully registered for meeting %d", meetingID)
		} else {
			pterm.Warning.Printfln("Registration returned false for meeting %d", meetingID)
		}
		return nil
	},
}

var meetingCancelCmd = &cobra.Command{
	Use:   "cancel [meeting-id]",
	Short: "Deregister from a meeting",
	Long: `Cancel your registration for a meeting.

Deregisters from the meeting. Note: this only works for meetings where
AllowedToDeregister is true.

Examples:

  etsi-portal-tool register cancel 82821
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		meetingID, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("meeting ID must be a number, got %q", args[0])
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		if err := pc.Meetings().UnregisterFromMeeting(meetingID, nil); err != nil {
			return fmt.Errorf("deregistration failed: %w", err)
		}

		pterm.Success.Printfln("Successfully deregistered from meeting %d", meetingID)
		return nil
	},
}

var meetingPersonCmd = &cobra.Command{
	Use:   "person",
	Short: "Show your person data from the portal",
	Long: `Display your ETSI portal person profile (name, organisation, email).

Examples:

  etsi-portal-tool register person
  etsi-portal-tool register person --json
`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		data, err := pc.Meetings().GetPersonData()
		if err != nil {
			return fmt.Errorf("getting person data: %w", err)
		}

		if useJSON {
			return printJSON(data)
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintf(w, "Person ID:\t%d\n", data.PersonID)
		fmt.Fprintf(w, "Name:\t%s %s\n", data.Firstname, data.Lastname)
		fmt.Fprintf(w, "Title:\t%s\n", data.Title)
		fmt.Fprintf(w, "Email:\t%s\n", data.Email)
		fmt.Fprintf(w, "Org:\t%s (ID %d)\n", data.OrgaName, data.OrgaID)
		fmt.Fprintf(w, "Username:\t%s\n", data.Username)
		w.Flush()

		return nil
	},
}

var meetingWhoamiCmd = &cobra.Command{
	Use:   "whoami",
	Short: "Check if session is authenticated",
	Long: `Check if the current session is authenticated against the portal.
Returns true/false and the session status.

Examples:

  etsi-portal-tool register whoami
`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		loggedIn, err := pc.Meetings().IsLoggedIn()
		if err != nil {
			return fmt.Errorf("checking auth: %w", err)
		}

		if loggedIn {
			pterm.Success.Println("Authenticated")
		} else {
			pterm.Error.Println("Not authenticated")
		}
		return nil
	},
}

var meetingRolesCmd = &cobra.Command{
	Use:   "roles [meeting-id]",
	Short: "List available roles for a meeting",
	Long: `List the available roles (Delegate, Chair, Vice Chair, Secretary, etc.)
for a meeting.

Examples:

  etsi-portal-tool register roles 82821
  etsi-portal-tool register roles 82821 --json
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		meetingID, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("meeting ID must be a number, got %q", args[0])
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		roles, err := pc.Meetings().GetRoles(meetingID)
		if err != nil {
			return fmt.Errorf("getting roles: %w", err)
		}

		if useJSON {
			return printJSON(roles)
		}

		if len(roles) == 0 {
			fmt.Println("No roles found for this meeting.")
			return nil
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintf(w, "Role\tKey\tCode\n")
		fmt.Fprintf(w, "----\t---\t----\n")
		for _, r := range roles {
			fmt.Fprintf(w, "%s\t%d\t%s\n", r.Name, r.Key, r.Code)
		}
		w.Flush()
		return nil
	},
}

var meetingPermsCmd = &cobra.Command{
	Use:   "permissions [meeting-id]",
	Aliases: []string{"perms"},
	Short: "Show the portal permission records for your account",
	Long: `Show the permission records the portal holds for the current user
(Meetings.svc/GetPermissions).

The endpoint is account-scoped, not meeting-scoped: it returns every
permission record for you, and the service accepts no filter (a meetingId
body is ignored server-side — verified live 2026-10-07). Pass a meeting ID
to filter the records down to that ItemID locally.

tdoc create/edit/upload consult the record for their meeting: a matching
record decides, and no record means "not stated" (the portal enforces the
write itself).

Examples:

  etsi-portal-tool register permissions              # all records for you
  etsi-portal-tool register permissions 82821        # only this meeting
  etsi-portal-tool register permissions --json
`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		meetingID := 0
		if len(args) == 1 {
			id, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("meeting ID must be a number, got %q", args[0])
			}
			meetingID = id
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		perms, err := pc.Meetings().GetPermissions()
		if err != nil {
			return fmt.Errorf("getting permissions: %w", err)
		}
		if meetingID != 0 {
			// In-place filter (same slice type, no extra import).
			filtered := perms[:0]
			for _, p := range perms {
				if p.ItemID == meetingID {
					filtered = append(filtered, p)
				}
			}
			perms = filtered
		}

		if useJSON {
			return printJSON(perms)
		}

		if len(perms) == 0 {
			if meetingID != 0 {
				fmt.Printf("No permission record for meeting %d (the portal holds no record, which is not a denial).\n", meetingID)
			} else {
				fmt.Println("No permission records for this account.")
			}
			return nil
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintf(w, "Item ID\tCan Write\tSharePoint Write\tSP Status\n")
		fmt.Fprintf(w, "-------\t---------\t----------------\t---------\n")
		for _, p := range perms {
			fmt.Fprintf(w, "%d\t%t\t%t\t%s\n", p.ItemID, p.CanWrite, p.CanSharepointWrite, p.SharepointWriteStatus)
		}
		w.Flush()
		return nil
	},
}

func init() {
	// register roles
	meetingRolesCmd.Flags().BoolVarP(&useJSON, "json", "j", false, "Output JSON")
	meetingRegCmd.AddCommand(meetingRolesCmd)

	// register status
	meetingRegStatusCmd.Flags().BoolVarP(&useJSON, "json", "j", false, "Output JSON")
	meetingRegCmd.AddCommand(meetingRegStatusCmd)

	// register signup
	meetingRegCmd.AddCommand(meetingSignupCmd)

	// register cancel
	meetingRegCmd.AddCommand(meetingCancelCmd)

	// register person
	meetingPersonCmd.Flags().BoolVarP(&useJSON, "json", "j", false, "Output JSON")
	meetingRegCmd.AddCommand(meetingPersonCmd)

	// register whoami
	meetingRegCmd.AddCommand(meetingWhoamiCmd)

	// register permissions
	meetingPermsCmd.Flags().BoolVarP(&useJSON, "json", "j", false, "Output JSON")
	meetingRegCmd.AddCommand(meetingPermsCmd)

	// Add as root command
	RootCmd.AddCommand(meetingRegCmd)
}

// derefInt returns 0 if the pointer is nil, or the value.
func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// printJSON prints data as JSON.
func printJSON(v interface{}) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("JSON marshal: %w", err)
	}
	fmt.Println(string(data))
	return nil
}
