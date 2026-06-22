// Package cli — debug dump command.
package cli

import (
	"fmt"
	"os"
	"time"

	"github.com/jan-reimes/etsi-portal-tool/internal/portal"
	"github.com/jan-reimes/etsi-portal-tool/internal/scraper"
	"github.com/spf13/cobra"
)

var dumpTC string

var dumpCmd = &cobra.Command{
	Use:   "dump [flags]",
	Short: "Dump page HTML for debugging the scraper",
	Long: `Dumps the SPA-rendered HTML of the meetings page to a file.
Use this to inspect the DOM structure when the scraper extractor
isn't producing correct output.

The HTML is saved to /tmp/etsi-page-dump.html by default.

Examples:
  etsi-portal-tool dump --tc 275
  etsi-portal-tool dump --tc STQ --output /tmp/meetings.html
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		tbids, err := portal.ResolveTCs(dumpTC)
		if err != nil {
			return err
		}
		if len(tbids) != 1 {
			return fmt.Errorf("dump requires exactly one TC, got %d from %q", len(tbids), dumpTC)
		}
		return dumpHTML(tbids[0])
	},
}

var outputPath string

func dumpHTML(tbid int) error {
	b, err := scraper.NewBrowser()
	if err != nil {
		return fmt.Errorf("creating browser: %w", err)
	}
	defer b.Close()

	ctx, cancel := b.NewContext(45 * time.Second)
	defer cancel()

	fmt.Fprintf(os.Stderr, "Loading page for %s (%d)...\n", portal.CommitteeName(tbid), tbid)
	fmt.Fprintf(os.Stderr, "Chrome binary: %s\n", b.ChromeBinary())

	path := "/tmp/etsi-page-dump.html"
	if outputPath != "" {
		path = outputPath
	}

	if err := scraper.DumpPageHTML(ctx, tbid, path); err != nil {
		return fmt.Errorf("dumping page: %w", err)
	}

	fmt.Fprintf(os.Stderr, "HTML dumped to %s\n", path)
	return nil
}

func init() {
	dumpCmd.Flags().StringVarP(&dumpTC, "tc", "t", "275", "Technical committee: TBID or short code")
	dumpCmd.Flags().StringVarP(&outputPath, "output", "o", "", "Output path (default: /tmp/etsi-page-dump.html)")
	RootCmd.AddCommand(dumpCmd)
}

var dumpContribMeetingID string

var dumpContribCmd = &cobra.Command{
	Use:   "contrib",
	Short: "Dump contribution/TDoc page HTML for debugging",
	RunE: func(cmd *cobra.Command, args []string) error {
		b, err := scraper.NewBrowser()
		if err != nil {
			return err
		}
		defer b.Close()
		ctx, cancel := b.NewContext(30 * time.Second)
		defer cancel()
		return scraper.DumpContributionPage(ctx, dumpContribMeetingID, outputPath)
	},
}

func init() {
	dumpContribCmd.Flags().StringVarP(&dumpContribMeetingID, "meeting-id", "m", "82821", "Meeting ID")
	dumpContribCmd.Flags().StringVarP(&outputPath, "output", "o", "", "Output path")
	dumpCmd.AddCommand(dumpContribCmd)
}
