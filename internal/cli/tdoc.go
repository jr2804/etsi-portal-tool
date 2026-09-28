// Package cli — TDoc/contribution management commands.
package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

// tdocCmd is the parent for TDoc subcommands.
var tdocCmd = &cobra.Command{
	Use:   "tdoc",
	Short: "TDoc/contribution management",
	Long: `Create, edit, and manage TDoc contributions on the ETSI portal.

Subcommands:

  create   Create a new TDoc/contribution
  edit     Edit TDoc properties (title, abstract, source, status)
  upload   Upload a file to an existing TDoc
  show     Show TDoc metadata from the portal
  list     List TDocs for a meeting
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

// tdocCreateCmd creates a new TDoc.
var tdocCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new TDoc/contribution",
	Long: `Create a new TDoc/contribution for a meeting.

Contribution types:
  1  Meeting Agenda
  2  Meeting Report
  4  Change Request
  5  Liaison Statement IN
  6  Liaison Statement OUT
  7  New Draft
  8  New WI Proposal / Description
  9  Other Contribution (default)
  10 Board Contribution (Test)

Examples:

  etsi-portal-tool tdoc create \
    --meeting 82821 --tbid 275 --type 7 \
    --title "My New Draft" \
    --source "<your-org>" \
    --for discussion

The source organisation and main contact have no built-in default. Supply
them with --source/--contact, or set them once so they apply to every call:

  environment      ETSI_SOURCE, ETSI_CONTACT
  settings file    ~/.config/etsi-portal-tool/<profile>/config.json
                   {"source": "<your-org>", "contact": "<your-name>"}

Precedence: flag, then environment, then settings file. Creating a TDoc with
an unset source or contact is an error rather than a silent wrong attribution.
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		meetingID, _ := cmd.Flags().GetInt("meeting")
		tbid, _ := cmd.Flags().GetInt("tbid")
		ctype, _ := cmd.Flags().GetInt("type")
		title, _ := cmd.Flags().GetString("title")
		longName, _ := cmd.Flags().GetString("long-name")
		source, _ := cmd.Flags().GetString("source")
		sourceType, _ := cmd.Flags().GetString("source-type")
		mainContact, _ := cmd.Flags().GetString("contact")
		contributionFor, _ := cmd.Flags().GetString("for")
		abstract, _ := cmd.Flags().GetString("abstract")

		if meetingID == 0 {
			return fmt.Errorf("--meeting is required")
		}
		if tbid == 0 {
			return fmt.Errorf("--tbid is required")
		}
		if title == "" {
			return fmt.Errorf("--title is required")
		}

		// No built-in defaults: an unset source/contact is an error, not
		// someone else's identity.
		source, mainContact, err := resolveTDocIdentity(source, mainContact)
		if err != nil {
			return err
		}
		if contributionFor == "" {
			contributionFor = "rbForDiscussion"
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		input := portal.TDocCreateInput{
			MeetingID:       meetingID,
			TBID:            tbid,
			Type:            portal.ContributionType(ctype),
			Title:           title,
			LongName:        longName,
			Source:          source,
			SourceType:      sourceType,
			MainContact:     mainContact,
			ContributionFor: contributionFor,
			Abstract:        abstract,
		}

		contribID, uid, err := pc.TDocs().CreateTDoc(input)
		if err != nil {
			return fmt.Errorf("creating TDoc: %w", err)
		}

		pterm.Success.Printfln("TDoc created")
		pterm.Info.Printfln("  Contribution ID: %d", contribID)
		pterm.Info.Printfln("  UID:             %s", uid)
		return nil
	},
}

// tdocEditCmd edits an existing TDoc's properties.
var tdocEditCmd = &cobra.Command{
	Use:   "edit [contribution-id]",
	Short: "Edit TDoc properties",
	Long: `Edit the metadata of an existing TDoc/contribution.

You can change the title, abstract, long name, source, and/or status.
Only provided flags are changed; omitted fields stay as-is.

Examples:

  etsi-portal-tool tdoc edit 339463 --title "New Title"
  etsi-portal-tool tdoc edit 339463 --abstract "Updated abstract"
  etsi-portal-tool tdoc edit 339463 --status "Noted"
  etsi-portal-tool tdoc edit 339463 --title "New" --abstract "Updated"
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		contribID, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("contribution ID must be a number, got %q", args[0])
		}

		title, _ := cmd.Flags().GetString("title")
		abstract, _ := cmd.Flags().GetString("abstract")
		longName, _ := cmd.Flags().GetString("long-name")
		source, _ := cmd.Flags().GetString("source")
		status, _ := cmd.Flags().GetString("status")

		if title == "" && abstract == "" && longName == "" && source == "" && status == "" {
			return fmt.Errorf("at least one field to edit is required (--title, --abstract, --long-name, --source, --status)")
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		input := portal.TDocEditInput{
			ContributionID: contribID,
			Title:          title,
			Abstract:       abstract,
			LongName:       longName,
			Source:         source,
			Status:         status,
		}

		if err := pc.TDocs().EditTDocProperties(input); err != nil {
			return fmt.Errorf("editing TDoc %d: %w", contribID, err)
		}

		pterm.Success.Printfln("TDoc %d updated", contribID)
		changed := []string{}
		if title != "" {
			changed = append(changed, "title")
		}
		if abstract != "" {
			changed = append(changed, "abstract")
		}
		if longName != "" {
			changed = append(changed, "long-name")
		}
		if source != "" {
			changed = append(changed, "source")
		}
		if status != "" {
			changed = append(changed, "status")
		}
		pterm.Info.Printfln("Changed: %s", strings.Join(changed, ", "))
		return nil
	},
}

// tdocUploadCmd uploads a file to an existing TDoc.
var tdocUploadCmd = &cobra.Command{
	Use:   "upload [contribution-id] [file]",
	Short: "Upload a file to an existing TDoc",
	Long: `Upload a file to an existing TDoc/contribution.

The file is uploaded via the ContributionUpload.aspx page.

Examples:

  etsi-portal-tool tdoc upload 339463 /path/to/document.docx
`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		contribID, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("contribution ID must be a number, got %q", args[0])
		}

		filePath := args[1]

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		f, err := os.Open(filePath)
		if err != nil {
			return fmt.Errorf("opening file %s: %w", filePath, err)
		}
		defer f.Close()

		// Extract filename from path
		filename := filePath
		if idx := strings.LastIndex(filePath, "/"); idx >= 0 {
			filename = filePath[idx+1:]
		}
		if idx := strings.LastIndex(filePath, "\\"); idx >= 0 {
			filename = filePath[idx+1:]
		}

		if err := pc.TDocs().UploadFile(contribID, filename, f); err != nil {
			return fmt.Errorf("uploading file to TDoc %d: %w", contribID, err)
		}

		pterm.Success.Printfln("File %q uploaded to TDoc %d", filename, contribID)
		return nil
	},
}

// tdocShowCmd shows TDoc metadata.
var tdocShowCmd = &cobra.Command{
	Use:   "show [contribution-id]",
	Short: "Show TDoc metadata from the portal",
	Long: `Fetch and display the metadata of a TDoc/contribution from the
portal's ContributionCreation.aspx page.

Examples:

  etsi-portal-tool tdoc show 339463
  etsi-portal-tool tdoc show 339463 --json
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		contribID, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("contribution ID must be a number, got %q", args[0])
		}

		useJSON, _ := cmd.Flags().GetBool("json")

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		// Fetch the edit form to get metadata
		editURL := fmt.Sprintf("https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=%d", contribID)
		form, err := pc.Forms().FetchForm(editURL)
		if err != nil {
			return fmt.Errorf("fetching TDoc %d: %w", contribID, err)
		}

		if useJSON {
			return printJSON(form.RawFields)
		}

		pterm.DefaultSection.Println(fmt.Sprintf("TDoc %d", contribID))

		// Display key metadata fields
		fieldLabels := []struct{ label, field string }{
			{"Contribution ID", "hidContributionId"},
			{"UID", "hidUID"},
			{"Title", "hidTitle"},
			{"Long Name", "hidLongName"},
			{"Abstract", "hidAbstract"},
			{"Source", "hidSource"},
			{"Source Type", "hidSourceType"},
			{"Status", "hidStatusValue"},
			{"Type", "hidddlType"},
			{"Committee", "hndCommunityName"},
			{"Meeting", "hidNewMeetingDetails"},
			{"Main Contact", "hidddlMainContact"},
			{"Contribution For", "hidContributionFor"},
			{"Action", "hidAction"},
			{"Edit Mode", "hidIsanEditMode"},
		}

		rows := make([][]string, 0)
		for _, fl := range fieldLabels {
			if v, ok := form.RawFields[fl.field]; ok && v != "" && v != "0" {
				rows = append(rows, []string{fl.label, v})
			}
		}
		pterm.DefaultTable.WithBoxed().WithData(append([][]string{{"Field", "Value"}}, rows...)).Render()

		// Show all hidden fields if --all flag
		if all, _ := cmd.Flags().GetBool("all"); all {
			pterm.DefaultSection.Println("All Hidden Fields")
			allRows := make([][]string, 0)
			for k, v := range form.RawFields {
				if v != "" {
					allRows = append(allRows, []string{k, v})
				}
			}
			pterm.DefaultTable.WithBoxed().WithData(append([][]string{{"Field", "Value"}}, allRows...)).Render()
		}

		return nil
	},
}

func init() {
	// tdoc create flags
	tdocCreateCmd.Flags().Int("meeting", 0, "Meeting ID (required)")
	tdocCreateCmd.Flags().Int("tbid", 0, "TBID (required)")
	tdocCreateCmd.Flags().Int("type", 9, "Contribution type (1-10, default: 9=Other)")
	tdocCreateCmd.Flags().String("title", "", "Document title (required)")
	tdocCreateCmd.Flags().String("long-name", "", "Long file name (auto-generated if empty)")
	tdocCreateCmd.Flags().String("source", "", "Source organisation (default: $ETSI_SOURCE or config.json)")
	tdocCreateCmd.Flags().String("source-type", "", "Source type")
	tdocCreateCmd.Flags().String("contact", "", "Main contact (default: $ETSI_CONTACT or config.json)")
	tdocCreateCmd.Flags().String("for", "rbForDiscussion", "Contribution for (rbForDecision|rbForDiscussion|rbForInformation)")
	tdocCreateCmd.Flags().String("abstract", "", "Abstract/description")
	tdocCmd.AddCommand(tdocCreateCmd)

	// tdoc edit flags
	tdocEditCmd.Flags().String("title", "", "New title")
	tdocEditCmd.Flags().String("abstract", "", "New abstract")
	tdocEditCmd.Flags().String("long-name", "", "New long name")
	tdocEditCmd.Flags().String("source", "", "New source")
	tdocEditCmd.Flags().String("status", "", "New status value")
	tdocCmd.AddCommand(tdocEditCmd)

	// tdoc upload
	tdocCmd.AddCommand(tdocUploadCmd)

	// tdoc show
	tdocShowCmd.Flags().BoolP("json", "j", false, "Output JSON")
	tdocShowCmd.Flags().BoolP("all", "a", false, "Show all hidden fields")
	tdocCmd.AddCommand(tdocShowCmd)

	// Add as root command
	RootCmd.AddCommand(tdocCmd)
}

// Environment variables that supply the TDoc source/contact when the matching
// flag is omitted.
const (
	envTDocSource  = "ETSI_SOURCE"
	envTDocContact = "ETSI_CONTACT"
)

// resolveTDocIdentity resolves the source organisation and main contact for a
// new TDoc, in order: the explicit flag, the environment variable, then the
// settings file (config.SettingsFile).
//
// There is deliberately no built-in default — falling back to a hardcoded
// organisation or person would attribute a contribution to whoever wrote the
// binary. An unresolved value is an error.
func resolveTDocIdentity(flagSource, flagContact string) (string, string, error) {
	settings, err := config.Load(activeProfile)
	if err != nil {
		return "", "", err
	}

	source := firstNonEmpty(flagSource, os.Getenv(envTDocSource), settings.Source)
	contact := firstNonEmpty(flagContact, os.Getenv(envTDocContact), settings.Contact)

	switch {
	case source == "":
		return "", "", fmt.Errorf(
			"no source organisation: pass --source, set %s, or add \"source\" to %s",
			envTDocSource, config.SettingsPath(activeProfile))
	case contact == "":
		return "", "", fmt.Errorf(
			"no main contact: pass --contact, set %s, or add \"contact\" to %s",
			envTDocContact, config.SettingsPath(activeProfile))
	}
	return source, contact, nil
}

// firstNonEmpty returns the first non-blank argument, or "".
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
