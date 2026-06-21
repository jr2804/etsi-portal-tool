// Package cli — Cobra CLI root command for etsi-portal-tool.
package cli

import (
	"github.com/spf13/cobra"
)

// RootCmd is the root command for etsi-portal-tool.
var RootCmd = &cobra.Command{
	Use:   "etsi-portal-tool",
	Short: "ETSI Portal management tool",
	Long: `A CLI + Web GUI for managing ETSI portal operations across all technical committees.

Single-binary, cross-platform tool for ETSI members.`,
	// Persistent flags available to all subcommands.
}

func init() {
	// Persistent flags
	RootCmd.PersistentFlags().StringP("profile", "p", "default", "Profile name for credentials and config")
}
