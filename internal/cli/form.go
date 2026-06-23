// Package cli — form commands for ASPX form operations.
package cli

import (
	"fmt"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
	"github.com/spf13/cobra"
)

var (
	formPageURL string
)

var formCmd = &cobra.Command{
	Use:   "form",
	Short: "ASPX form utilities for write operations",
	Long: `Utilities to test and debug ASP.NET WebForms form handling.

Subcommands:

  test    Fetch an ASPX page and display its form state
  submit  Submit an ASPX form with field values
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var formTestCmd = &cobra.Command{
	Use:   "test",
	Short: "Fetch an ASPX page and display its form state",
	Long: `Fetch an ASP.NET WebForms page and display its __VIEWSTATE,
__EVENTVALIDATION, and hidden field values.

Examples:

  etsi-portal-tool form test --url "https://portal.etsi.org/ngppapp/ContributionUpload.aspx?TBID=275"
  etsi-portal-tool form test --url "https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=339463"
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if formPageURL == "" {
			return fmt.Errorf("--url is required")
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		form, err := pc.Forms().FetchForm(formPageURL)
		if err != nil {
			return fmt.Errorf("fetching form: %w", err)
		}

		printForm(form)
		return nil
	},
}

var formSubmitCmd = &cobra.Command{
	Use:   "submit",
	Short: "Submit an ASPX form with field values",
	Long: `Submit an ASP.NET WebForms POST with __VIEWSTATE / __EVENTVALIDATION
tokens and field values.

Examples:

  etsi-portal-tool form submit --url "<form-url>" --field "hidAction=RESERVE" --trigger "btnSave"
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if formPageURL == "" {
			return fmt.Errorf("--url is required")
		}

		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		// Fetch the form first.
		form, err := pc.Forms().FetchForm(formPageURL)
		if err != nil {
			return fmt.Errorf("fetching form: %w", err)
		}

		// Parse extra fields from --field flags.
		extraFields := make(map[string]string)
		for _, f := range formSubmitFields {
			if k, v, ok := splitField(f); ok {
				extraFields[k] = v
			}
		}

		// Submit the form.
		result, err := pc.Forms().PostForm(form, extraFields, formSubmitTrigger)
		if err != nil {
			return fmt.Errorf("submitting form: %w", err)
		}

		fmt.Println("=== Result form state ===")
		printForm(result)
		return nil
	},
}

var formSubmitFields []string
var formSubmitTrigger string

func printForm(f *portal.ASPXForm) {
	fmt.Printf("Action:           %s\n", f.Action)
	fmt.Printf("__VIEWSTATE:      %s\n", truncateStr(f.ViewState, 80))
	fmt.Printf("__VIEWSTATEGENERATOR: %s\n", f.ViewStateGenerator)
	fmt.Printf("__EVENTVALIDATION: %s\n", truncateStr(f.EventValidation, 80))
	fmt.Printf("__EVENTTARGET:     %s\n", f.EventTarget)
	fmt.Printf("__EVENTARGUMENT:   %s\n", f.EventArgument)
	fmt.Println("\nHidden fields:")
	if len(f.RawFields) == 0 {
		fmt.Println("  (none)")
	} else {
		for k, v := range f.RawFields {
			fmt.Printf("  %-40s = %s\n", k, truncateStr(v, 60))
		}
	}
}

func splitField(s string) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == '=' {
			return s[:i], s[i+1:], true
		}
	}
	return "", "", false
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func init() {
	formTestCmd.Flags().StringVar(&formPageURL, "url", "", "ASPX page URL to fetch (required)")
	formTestCmd.MarkFlagRequired("url")
	formCmd.AddCommand(formTestCmd)

	formSubmitCmd.Flags().StringVar(&formPageURL, "url", "", "ASPX page URL (required)")
	formSubmitCmd.MarkFlagRequired("url")
	formSubmitCmd.Flags().StringArrayVar(&formSubmitFields, "field", nil, "Form field in key=value format (repeatable)")
	formSubmitCmd.Flags().StringVar(&formSubmitTrigger, "trigger", "", "__EVENTTARGET value (submit button name)")
	formCmd.AddCommand(formSubmitCmd)

	RootCmd.AddCommand(formCmd)
}
