// Package cli — Cobra CLI root command for etsi-portal-tool.
package cli

import (
	"os"
	"strings"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/version"
	"github.com/mattn/go-isatty"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

// activeProfile is the profile selected by -p/--profile, $ETSI_PORTAL_TOOL_PROFILE,
// or (by default) the OS login name. Resolved (and validated) once in
// PersistentPreRunE, then read by every command: the profile selects the config
// directory, so the vault, the cached session and the settings file are all
// per-profile.
var activeProfile = config.DefaultProfileName()

// RootCmd is the root command for etsi-portal-tool.
var RootCmd = &cobra.Command{
	Use:     "etsi-portal-tool",
	Version: version.Version,
	Short:   "ETSI Portal management tool",
	Long: `A CLI + Web GUI for managing ETSI portal operations across all technical committees.

Single-binary, cross-platform tool for ETSI members.

Each profile (-p, --profile) keeps its own vault, cached session and settings
under ~/.config/etsi-portal-tool/<profile>/, so several accounts can be used
without logging in and out. The default profile is your OS login name (override
with --profile or ETSI_PORTAL_TOOL_PROFILE).`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		// Disable pterm styling when output is piped.
		if !isatty.IsTerminal(os.Stdout.Fd()) && !isatty.IsCygwinTerminal(os.Stdout.Fd()) {
			pterm.DisableStyling()
		}
		activeProfile = resolveProfile(cmd.Flags().Changed("profile"), activeProfile)
		// The profile becomes a path component; reject anything unsafe before
		// any command touches the filesystem.
		if err := config.ValidateProfile(activeProfile); err != nil {
			return err
		}
		return nil
	},
}

// resolveProfile applies the profile precedence: the -p/--profile flag, then
// $ETSI_PORTAL_TOOL_PROFILE, then loginName (the flag's default, i.e. the OS
// login name).
func resolveProfile(flagChanged bool, loginName string) string {
	if flagChanged {
		return loginName
	}
	if env := strings.TrimSpace(os.Getenv(config.EnvProfile)); env != "" {
		return env
	}
	return loginName
}

func init() {
	// Persistent flags
	RootCmd.PersistentFlags().StringVarP(&activeProfile, "profile", "p", config.DefaultProfileName(),
		"Profile name: separate vault, session and settings (default: OS login name; env: "+config.EnvProfile+")")
}
