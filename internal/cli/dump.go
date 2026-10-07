// Package cli — debug dump command.
package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
)

var outputPath string

var dumpContribMeetingID string

var dumpContribTC string

// defaultDumpPath is where `contrib` writes its dump when -o is not given.
// It lives under the OS temp directory: this used to be a hardcoded /tmp path,
// which does not exist on Windows.
func defaultDumpPath() string {
	return filepath.Join(os.TempDir(), "etsi-contribution-dump.html")
}

var dumpContribCmd = &cobra.Command{
	Use:   "contrib",
	Short: "Dump contribution/TDoc page HTML for debugging",
	Long: `Dumps the server-rendered HTML of the contribution portlet to a file.
Uses plain HTTP (no browser needed).

The portlet URL is /ngppapp/ContributionPortlet.aspx?tbid=<tbid>&MeetingID=<meeting>,
so the owning committee is required as well: pass it with -t (short code or
TBID).

The HTML is saved to the OS temp directory (etsi-contribution-dump.html) by
default; pass -o to choose another file.

Examples:
  etsi-portal-tool contrib -t STQ -m 82821
  etsi-portal-tool contrib -t 275 -m 82821 -o ./contrib.html
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if dumpContribMeetingID == "" {
			return fmt.Errorf("--meeting-id/-m is required")
		}
		if dumpContribTC == "" {
			return fmt.Errorf("--tc/-t is required")
		}
		tbid, err := portal.ResolveTC(dumpContribTC)
		if err != nil {
			return err
		}
		pc, err := newPortalClient()
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}
		defer pc.Close()

		path := defaultDumpPath()
		if outputPath != "" {
			path = outputPath
		}

		html, err := pc.Documents().DumpContributionHTML(tbid, dumpContribMeetingID)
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
	dumpContribCmd.Flags().StringVarP(&dumpContribTC, "tc", "t", "", "Committee owning the meeting: TBID or short code (required)")
	dumpContribCmd.Flags().StringVarP(&outputPath, "output", "o", "", "Output path")
	RootCmd.AddCommand(dumpContribCmd)
}
