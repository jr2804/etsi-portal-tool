// Package cli — diagnose command.
package cli

import (
	"fmt"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/auth"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/secretspec"
	"github.com/spf13/cobra"
)

var diagnoseCmd = &cobra.Command{
	Use:   "diagnose",
	Short: "Full login + session diagnostic report",
	RunE: func(cmd *cobra.Command, args []string) error {
		creds, err := secretspec.LoadETSI()
		if err != nil {
			return fmt.Errorf("resolving credentials via SecretSpec: %w "+
				"(configure secretspec.toml; env-var fallback was removed)", err)
		}
		client, err := auth.NewClient()
		if err != nil {
			return err
		}
		report, err := client.DiagnoseSession(creds.Username, creds.Password)
		if err != nil {
			fmt.Print(report)
			return err
		}
		fmt.Println(report)
		return nil
	},
}

func init() {
	RootCmd.AddCommand(diagnoseCmd)
}
