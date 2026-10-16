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
  revise   Create a child revision (r1, r2, ...) of an existing TDoc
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
    --for rbForDiscussion

Bind a work item and a free-text additional contact (both optional):

  etsi-portal-tool tdoc create \
    --meeting 82821 --tbid 275 --type 7 \
    --title "My New Draft" \
    --source "<your-org>" --for rbForDiscussion \
    --wki 78261                          # WKI id (the option VALUE)
  etsi-portal-tool tdoc create ... --wki "DTS/STQ-332 (TS 104 650)"  # full code
  etsi-portal-tool tdoc create ... --wi  "TS 104 650"               # parent standard
  etsi-portal-tool tdoc create ... --additional-contact "Alexander Samplemark, Jan Sample"

--wki and --wi are aliases; the resolver accepts the numeric WKI id, the
full option text, the WI code (e.g. "DTS/STQ-332"), or the parent
standard (e.g. "TS 104 650"). A non-match or an ambiguous match fails
loudly rather than silently mis-binding. Use the same flags on
"tdoc edit" to change the binding on an existing contribution.

The source organisation and main contact have no built-in default. Supply
them with --source/--contact, or set them once so they apply to every call:

  environment      ETSI_SOURCE, ETSI_CONTACT
  settings file    ~/.config/etsi-portal-tool/<profile>/config.json
                   {"source": "<your-org>", "contact": "<your-name>"}

Precedence: flag, then environment, then settings file. Creating a TDoc with
an unset source or contact is an error rather than a silent wrong attribution.
The main contact is resolved against the form's dropdown options -- a bare
name like "Jan Sample" matches the full option value
"Jan Sample - Example Systems GmbH" via the name part, but two contacts
with the same name at different orgs fail with both options listed. A
contact that does not appear in the form's options fails with the available
options listed, so mis-attribution is impossible.
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		meetingID, _ := cmd.Flags().GetInt("meeting")
		tbid, _ := cmd.Flags().GetInt("tbid")
		ctype, _ := cmd.Flags().GetInt("type")
		title, _ := cmd.Flags().GetString("title")
		longName, _ := cmd.Flags().GetString("long-name")
		source, _ := cmd.Flags().GetString("source")
		mainContact, _ := cmd.Flags().GetString("contact")
		sourceType, _ := cmd.Flags().GetString("source-type")
		contributionFor, _ := cmd.Flags().GetString("for")
		abstract, _ := cmd.Flags().GetString("abstract")
		workItem, _ := cmd.Flags().GetString("wki")
		if workItem == "" {
			workItem, _ = cmd.Flags().GetString("wi")
		}
		additionalContact, _ := cmd.Flags().GetString("additional-contact")

		if meetingID == 0 {
			return fmt.Errorf("--meeting is required")
		}
		if tbid == 0 {
			return fmt.Errorf("--tbid is required")
		}
		if title == "" {
			return fmt.Errorf("--title is required")
		}

		if clean, changes := portal.SanitiseTitle(title); title != "" && len(changes) > 0 {
			for _, c := range changes {
				pterm.Warning.Printfln("title adjusted for the portal (%s): %s", c.Kind, c.Detail)
			}
			pterm.Info.Printfln("submitting title: %q", clean)
		}
		if clean, _ := portal.SanitiseTitle(title); len(clean) > portal.SlugMaxLen {
			pterm.Warning.Printfln("title is %d characters; the published file name keeps the first %d and will read: %s.<ext>",
				len(clean), portal.SlugMaxLen, portal.SlugifyFileName(clean))
		}

		// No built-in defaults: an unset source/contact is an error, not
		// someone else's identity.
		source, mainContact, err := config.ResolveTDocIdentity(activeProfile, source, mainContact)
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
			MeetingID:         meetingID,
			TBID:              tbid,
			Type:              portal.ContributionType(ctype),
			Title:             title,
			LongName:          longName,
			Source:            source,
			SourceType:        sourceType,
			MainContact:       mainContact,
			ContributionFor:   contributionFor,
			Abstract:          abstract,
			WorkItem:          workItem,
			AdditionalContact: additionalContact,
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

You can change the title, abstract, long name, source, status, work item,
and/or additional contact. Only provided flags are changed; omitted fields
stay as-is.

Examples:

  etsi-portal-tool tdoc edit 339463 --title "New Title"
  etsi-portal-tool tdoc edit 339463 --abstract "Updated abstract"
  etsi-portal-tool tdoc edit 339463 --status "Noted"
  etsi-portal-tool tdoc edit 339463 --title "New" --abstract "Updated"
  etsi-portal-tool tdoc edit 339463 --wki 78261
  etsi-portal-tool tdoc edit 339463 --wki "DTS/STQ-332 (TS 104 650)"
  etsi-portal-tool tdoc edit 339463 --additional-contact "Jan Sample"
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
		mainContact, _ := cmd.Flags().GetString("contact")
		status, _ := cmd.Flags().GetString("status")
		// Edits are targeted: if the user didn't pass --source/--contact, we leave
		// them alone (the override won't touch those fields). Identity resolution
		// (which errors on either being empty) is a create-time contract; the edit
		// doesn't need it.
		workItem, _ := cmd.Flags().GetString("wki")
		if workItem == "" {
			workItem, _ = cmd.Flags().GetString("wi")
		}
		clearWI, _ := cmd.Flags().GetBool("clear-wki")
		if clearWI && workItem != "" {
			return fmt.Errorf("--wki and --clear-wki are mutually exclusive")
		}
		additionalContact, _ := cmd.Flags().GetString("additional-contact")

		if title == "" && abstract == "" && longName == "" && source == "" && status == "" &&
			workItem == "" && additionalContact == "" && mainContact == "" && !clearWI {
			return fmt.Errorf("at least one field to edit is required (--title, --abstract, --long-name, --source, --status, --wki, --clear-wki, --additional-contact, --contact)")
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		if clean, changes := portal.SanitiseTitle(title); title != "" && len(changes) > 0 {
			for _, c := range changes {
				pterm.Warning.Printfln("title adjusted for the portal (%s): %s", c.Kind, c.Detail)
			}
			pterm.Info.Printfln("submitting title: %q", clean)
		}
		if clean, _ := portal.SanitiseTitle(title); len(clean) > portal.SlugMaxLen {
			pterm.Warning.Printfln("title is %d characters; the published file name keeps the first %d and will read: %s.<ext>",
				len(clean), portal.SlugMaxLen, portal.SlugifyFileName(clean))
		}

		input := portal.TDocEditInput{
			ContributionID:    contribID,
			Title:             title,
			MainContact:       mainContact,
			Abstract:          abstract,
			LongName:          longName,
			Source:            source,
			Status:            status,
			WorkItem:          workItem,
			ClearWorkItems:    clearWI,
			AdditionalContact: additionalContact,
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
		if workItem != "" {
			changed = append(changed, "wki")
		}
		if clearWI {
			changed = append(changed, "wi (cleared)")
		}
		if additionalContact != "" {
			changed = append(changed, "additional-contact")
		}
		if mainContact != "" {
			changed = append(changed, "contact")
		}
		pterm.Info.Printfln("Changed: %s", strings.Join(changed, ", "))
		return nil
	},
}

// tdocReviseCmd creates a child revision of an existing TDoc.
var tdocReviseCmd = &cobra.Command{
	Use:   "revise [contribution-id]",
	Short: "Create a child revision (r1, r2, ...) of an existing TDoc",
	Long: `Create a child revision of an existing TDoc/contribution.

A revision is the portal's way to republish a contribution: the portal refuses
(not silently) to re-point a contribution that already carries a payload, and a
revision is the standard route before a meeting. The child starts with NO payload,
so upload the file into it afterwards.

This is the same mechanism as an edit — the page's own revise view plus the
ordinary save — and it carries no file bytes anywhere. The command fails loudly
when the portal refuses (its own message is "there is already a revision ... for
this contribution"), when nothing changed, or when the new revision unexpectedly
carries a payload.

The portal's ended-meeting boundary applies to this write (.agents/POLICIES.md →
Boundaries): adding to an ended meeting's documents is agreed only within 2-3 weeks
of the meeting, and otherwise needs explicit authorization for that change. So this
command WARNS — it never blocks, and the exit code is unaffected — saying which side
of that window the target is on, and saying so plainly when the meeting's age cannot
be determined.

Examples:

  etsi-portal-tool tdoc revise 345607
  etsi-portal-tool tdoc revise 345607 --json
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		contribID, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("contribution ID must be a number, got %q", args[0])
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		if err := ensureSession(pc); err != nil {
			return err
		}

		rev, err := pc.TDocs().CreateRevision(contribID)
		if err != nil {
			return fmt.Errorf("revising TDoc %d: %w", contribID, err)
		}

		// The ended-meeting boundary is advice, never a gate (POLICIES → Boundaries):
		// it goes to stderr so stdout stays machine-readable for --json, and it does
		// not touch the exit code.
		if rev.Warning != "" {
			fmt.Fprintf(os.Stderr, "Warning: %s\n", rev.Warning)
		}

		if useJSON, _ := cmd.Flags().GetBool("json"); useJSON {
			return printJSON(rev)
		}
		pterm.Success.Printfln("Created revision %s (contribution %d)", rev.UID, rev.ID)
		pterm.Info.Printfln("revised %s (%d); the revision has no payload yet — publish into it with: tdoc upload %d <file>",
			rev.PreviousUID, rev.PreviousID, rev.ID)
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

		slugTitle, _ := cmd.Flags().GetString("slug-title")
		var filename string
		if slugTitle == "" {
			filename, err = pc.TDocs().UploadFilePath(contribID, filePath)
		} else {
			clean, changes := portal.SanitiseTitle(slugTitle)
			if clean == "" {
				return fmt.Errorf("--slug-title is empty after removing characters the portal cannot store")
			}
			for _, c := range changes {
				pterm.Warning.Printfln("slug title adjusted for the portal (%s): %s", c.Kind, c.Detail)
			}
			if len(clean) > portal.SlugMaxLen {
				pterm.Warning.Printfln("slug title is %d characters; the published file name keeps the first %d",
					len(clean), portal.SlugMaxLen)
			}
			ext := ""
			if i := strings.LastIndex(filePath, "."); i >= 0 && len(filePath)-i <= 6 {
				ext = filePath[i:]
			}
			pterm.Info.Printfln("published file name will be: <UID>_%s%s", portal.SlugifyFileName(clean), ext)
			filename, err = pc.TDocs().UploadFilePathWithTitle(contribID, filePath, slugTitle)
		}
		if err != nil {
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

		// Display key metadata fields (curated subset owned by the portal
		// package; labels are presentation-only).
		metaLabels := map[string]string{
			"contribution_id":  "Contribution ID",
			"uid":              "UID",
			"title":            "Title",
			"long_name":        "Long Name",
			"abstract":         "Abstract",
			"source":           "Source",
			"source_type":      "Source Type",
			"status":           "Status",
			"type":             "Type",
			"committee":        "Committee",
			"meeting":          "Meeting",
			"main_contact":     "Main Contact",
			"contribution_for": "Contribution For",
			"action":           "Action",
			"edit_mode":        "Edit Mode",
		}

		rows := make([][]string, 0)
		for _, mf := range portal.TDocMetadataFields {
			if v, ok := portal.TDocMetadataValue(form.RawFields, mf.Field); ok {
				rows = append(rows, []string{metaLabels[mf.Key], v})
			}
		}
		// The published file name: for a document that already carries a file the
		// portal reports it in hidLongName; before the upload it does not exist, and
		// what the portal UI shows is a projection it computes from the title on
		// every render. This mirrors that projection (verified byte-identical on
		// live data, see internal/portal/tdoc_slug_portal_test.go), so the URL is
		// knowable before the file goes up.
		if longName := form.RawFields["hidLongName"]; longName != "" {
			rows = append(rows, []string{"File name", longName})
		} else if uid, title := form.RawFields["hidUID"], form.RawFields["hidTitle"]; uid != "" && title != "" {
			rows = append(rows, []string{"File name (once uploaded)",
				uid + "_" + portal.SlugifyFileName(title) + ".<ext>"})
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
	tdocCreateCmd.Flags().String("wki", "", "Work item code or id (resolves against hidddlWIReference; alias --wi also accepted)")
	tdocCreateCmd.Flags().String("wi", "", "Alias of --wki (use either name)")
	tdocCreateCmd.Flags().String("additional-contact", "", "Free text for hidtxtAdditionalContactInfo (e.g. \"Alexander Samplemark, Jan Sample\")")
	tdocCmd.AddCommand(tdocCreateCmd)

	// tdoc edit flags
	tdocEditCmd.Flags().String("title", "", "New title")
	tdocEditCmd.Flags().String("abstract", "", "New abstract")
	tdocEditCmd.Flags().String("long-name", "", "New long name")
	tdocEditCmd.Flags().String("source", "", "New source")
	tdocEditCmd.Flags().String("contact", "", `New main contact (full label, e.g. 'Maximilian Sampleton - Example Systems GmbH')`)
	tdocEditCmd.Flags().String("status", "", "New status value")
	tdocEditCmd.Flags().String("wki", "", "New work item code or id (alias --wi also accepted)")
	tdocEditCmd.Flags().String("wi", "", "Alias of --wki")
	tdocEditCmd.Flags().String("additional-contact", "", "New free text for hidtxtAdditionalContactInfo")
	tdocEditCmd.Flags().Bool("clear-wki", false, "Remove the work-item binding (mutually exclusive with --wki)")
	tdocCmd.AddCommand(tdocEditCmd)

	// tdoc revise
	tdocReviseCmd.Flags().BoolP("json", "j", false, "Output JSON")
	tdocCmd.AddCommand(tdocReviseCmd)

	// tdoc upload
	tdocUploadCmd.Flags().String("slug-title", "", "Name the published file from this text (the portal slugs the title at upload time); the document title is restored afterwards")
	tdocCmd.AddCommand(tdocUploadCmd)

	// tdoc show
	tdocShowCmd.Flags().BoolP("json", "j", false, "Output JSON")
	tdocShowCmd.Flags().BoolP("all", "a", false, "Show all hidden fields")
	tdocCmd.AddCommand(tdocShowCmd)

	// Add as root command
	RootCmd.AddCommand(tdocCmd)
}
