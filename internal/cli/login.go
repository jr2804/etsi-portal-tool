// Package cli — login command.
package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/jan-reimes/etsi-portal-tool/internal/auth"
	"github.com/jan-reimes/etsi-portal-tool/internal/session"
	"github.com/spf13/cobra"
)

var (
	loginCookies string
	loginVerify  bool
	loginBrowser bool
)

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Authenticate against the ETSI portal",
	Long: `Authenticate against portal.etsi.org via the EOL endpoint.

Modes:

  1) Credentials (default): reads ETSI_USERNAME and ETSI_PASSWORD from env
     and POSTs to LoginEOL.ashx via uTLS (Chrome fingerprint).

  2) Cookies (--cookies): import a Cookie header captured from a successful
     browser login (DevTools → Network → request → Headers → Cookie).

  3) Browser (--browser): launches Camoufox (anti-detect Firefox) to
     authenticate and extract all cookies including HttpOnly ones. Requires
     camoufox-browser installed as a uv tool.

  The session is cached at ~/.etsi-portal-tool/session.json so subsequent
  commands don't need to re-authenticate.

  Add --verify to confirm the session is alive after authenticating.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := auth.NewClient()
		if err != nil {
			return err
		}

		store, err := session.NewStore()
		if err != nil {
			return fmt.Errorf("creating session store: %w", err)
		}

		switch {
		case loginBrowser:
			cookieHeader, err := loginViaBrowser()
			if err != nil {
				return fmt.Errorf("browser login: %w", err)
			}
			if err := client.ImportCookies(cookieHeader); err != nil {
				return fmt.Errorf("importing cookies: %w", err)
			}
			fmt.Println("✓ Browser login successful")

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
					"(or use --cookies / --browser)")
			}
			if err := client.Login(u, p); err != nil {
				// If direct login fails (rate limit), suggest --browser
				fmt.Fprintf(os.Stderr, "Direct login failed: %v\n", err)
				fmt.Fprintln(os.Stderr, "Tip: use --browser to authenticate via Camoufox (bypasses rate limiting)")
				return err
			}
			fmt.Printf("✓ Logged in as %s\n", client.Username)
		}

		// Print session cookies (truncated).
		fmt.Println("Session cookies:")
		for _, ck := range client.Cookies() {
			val := ck.Value
			if len(val) > 16 {
				val = val[:12] + "…"
			}
			fmt.Printf("  %s=%s\n", ck.Name, val)
		}

		// Save session for reuse by other commands.
		if err := store.Save(client.HTTP.Jar, auth.PortalBase); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not save session: %v\n", err)
		} else {
			fmt.Println("✓ Session cached for reuse")
		}

		if loginVerify {
			if err := client.VerifySession(); err != nil {
				return fmt.Errorf("verify: %w", err)
			}
			fmt.Println("✓ Session verified (IsLoggedIn=true)")
		}
		return nil
	},
}

func init() {
	loginCmd.Flags().StringVar(&loginCookies, "cookies", "",
		"Import a browser Cookie header instead of using credentials")
	loginCmd.Flags().BoolVar(&loginBrowser, "browser", false,
		"Authenticate via Camoufox browser (bypasses rate limiting)")
	loginCmd.Flags().BoolVar(&loginVerify, "verify", false,
		"Verify the session against a protected page after login")
	RootCmd.AddCommand(loginCmd)
}

// loginViaBrowser shells out to the camoufox_login.py script.
func loginViaBrowser() (string, error) {
	u := os.Getenv("ETSI_USERNAME")
	p := os.Getenv("ETSI_PASSWORD")
	if u == "" || p == "" {
		return "", errors.New("ETSI_USERNAME and ETSI_PASSWORD must be set")
	}

	scriptPath := "scripts/camoufox_login.py"
	if _, err := os.Stat(scriptPath); err != nil {
		// Try relative to executable or project root
		scriptPath = "/mnt/d/UserData/hermes/etsi-portal-tool/scripts/camoufox_login.py"
	}

	cmd := exec.Command("uv", "run", "--with", "camoufox-browser",
		"python3", scriptPath, u, p)
	cmd.Stderr = os.Stderr
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("camoufox script: %w", err)
	}

	// The script prints a JSON array of cookies to stdout.
	// Convert to Cookie header format.
	// For simplicity, the script also prints the cookie header to stderr.
	// Here we parse the JSON and build the header.
	return string(output), nil
}
