// Package cli — Cobra CLI root command for etsi-portal-tool.
package cli

import (
	"os"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/version"
	"github.com/mattn/go-isatty"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

// RootCmd is the root command for etsi-portal-tool.
var RootCmd = &cobra.Command{
	Use:     "etsi-portal-tool",
	Version: version.Version,
	Short: "ETSI Portal management tool",
	Long: `A CLI + Web GUI for managing ETSI portal operations across all technical committees.

Single-binary, cross-platform tool for ETSI members.`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		// Disable pterm styling when output is piped.
		if !isatty.IsTerminal(os.Stdout.Fd()) && !isatty.IsCygwinTerminal(os.Stdout.Fd()) {
			pterm.DisableStyling()
		}
		return nil
	},
}

func init() {
	// Persistent flags
	RootCmd.PersistentFlags().StringP("profile", "p", "default", "Profile name for credentials and config")
}
