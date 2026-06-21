// Package cli — login command.
package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/jan-reimes/etsi-portal-tool/internal/auth"
	"github.com/spf13/cobra"
)

var (
	loginCookies string
	loginVerify  bool
)

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Authenticate against the ETSI portal",
	Long: `Authenticate against portal.etsi.org via the EOL endpoint.

Modes:

  1) Credentials (default): reads ETSI_USERNAME and ETSI_PASSWORD from env
     and POSTs to LoginEOL.ashx.

  2) Cookies (--cookies): import a Cookie header captured from a successful
     browser login (DevTools → Network → request → Headers → Cookie).
     Useful when programmatic login is rate-limited by ETSI.

  Add --verify to confirm the session is alive after authenticating.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := auth.NewClient()
		if err != nil {
			return err
		}

		switch {
		case loginCookies != "":
			if err := client.ImportCookies(loginCookies); err != nil {
				return fmt.Errorf("importing cookies: %w", err)
			}
			fmt.Println("✓ Cookies imported")
		default:
			u := os.Getenv("ETSI_USERNAME")
			p := os.Getenv("ETSI_PASSWORD")
			if u == "" || p == "" {
				return errors.New("ETSI_USERNAME and ETSI_PASSWORD must be set " +
					"(or use --cookies to import a browser session)")
			}
			if err := client.Login(u, p); err != nil {
				return fmt.Errorf("login: %w", err)
			}
			fmt.Printf("✓ Logged in as %s\n", client.Username)
		}

		// Print session cookies (truncated for safety).
		fmt.Println("Session cookies:")
		for _, ck := range client.Cookies() {
			val := ck.Value
			if len(val) > 16 {
				val = val[:12] + "…"
			}
			fmt.Printf("  %s=%s\n", ck.Name, val)
		}

		if loginVerify {
			if err := client.VerifySession(); err != nil {
				return fmt.Errorf("verify: %w", err)
			}
			fmt.Println("✓ Session verified against /tb.aspx")
		}
		return nil
	},
}

func init() {
	loginCmd.Flags().StringVar(&loginCookies, "cookies", "",
		"Import a browser Cookie header instead of using credentials")
	loginCmd.Flags().BoolVar(&loginVerify, "verify", false,
		"Verify the session against a protected page after login")
	RootCmd.AddCommand(loginCmd)
}
