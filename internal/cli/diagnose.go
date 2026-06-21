// Package cli — diagnose command.
package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/jan-reimes/etsi-portal-tool/internal/auth"
	"github.com/spf13/cobra"
)

var diagnoseCmd = &cobra.Command{
	Use:   "diagnose",
	Short: "Full login + session diagnostic report",
	RunE: func(cmd *cobra.Command, args []string) error {
		u := os.Getenv("ETSI_USERNAME")
		p := os.Getenv("ETSI_PASSWORD")
		if u == "" || p == "" {
			return errors.New("ETSI_USERNAME and ETSI_PASSWORD must be set")
		}
		client, err := auth.NewClient()
		if err != nil {
			return err
		}
		report, err := client.DiagnoseSession(u, p)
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
