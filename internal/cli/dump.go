// Package cli — debug dump command.
package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var outputPath string

var dumpContribMeetingID string

var dumpContribCmd = &cobra.Command{
	Use:   "contrib",
	Short: "Dump contribution/TDoc page HTML for debugging",
	Long: `Dumps the server-rendered HTML of the contribution portlet to a file.
Uses plain HTTP (no browser needed).

The HTML is saved to /tmp/etsi-contribution-dump.html by default.

Examples:
  etsi-portal-tool dump contrib -m 82821
  etsi-portal-tool dump contrib -m 82821 -o /tmp/contrib.html
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if dumpContribMeetingID == "" {
			return fmt.Errorf("--meeting-id/-m is required")
		}
		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		path := "/tmp/etsi-contribution-dump.html"
		if outputPath != "" {
			path = outputPath
		}

		html, err := pc.Documents().DumpContributionHTML(275, dumpContribMeetingID)
		if err != nil {
			return fmt.Errorf("fetching contribution page: %w", err)
		}

		if err := os.WriteFile(path, []byte(html), 0644); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}

		fmt.Fprintf(os.Stderr, "Contribution HTML dumped to %s (%d bytes)\n", path, len(html))
		return nil
	},
}

func init() {
	dumpContribCmd.Flags().StringVarP(&dumpContribMeetingID, "meeting-id", "m", "", "Meeting ID (required)")
	dumpContribCmd.Flags().StringVarP(&outputPath, "output", "o", "", "Output path")
	RootCmd.AddCommand(dumpContribCmd)
}
