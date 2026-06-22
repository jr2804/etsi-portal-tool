package cli

import (
	"fmt"
	"os"
	"time"

	"github.com/jan-reimes/etsi-portal-tool/internal/scraper"
	"github.com/spf13/cobra"
)

var dumpTBID int

var dumpCmd = &cobra.Command{
	Use:   "dump [flags]",
	Short: "Dump page HTML for debugging the scraper",
	Long: `Dumps the SPA-rendered HTML of the meetings page to a file.
Use this to inspect the DOM structure when the scraper extractor
isn't producing correct output.

The HTML is saved to /tmp/etsi-page-dump.html by default.

Examples:
  etsi-portal-tool dump --tbid 275
  etsi-portal-tool dump --tbid 275 --output /tmp/meetings.html
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return dumpHTML(dumpTBID)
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

	fmt.Fprintf(os.Stderr, "Loading page for tbid=%d...\n", tbid)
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
	dumpCmd.Flags().IntVarP(&dumpTBID, "tbid", "t", 275, "Technical committee TBID")
	dumpCmd.Flags().StringVarP(&outputPath, "output", "o", "", "Output path (default: /tmp/etsi-page-dump.html)")
	RootCmd.AddCommand(dumpCmd)
}