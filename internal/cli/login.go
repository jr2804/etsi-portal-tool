// Package cli — login command.
package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/auth"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/session"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/vault"
	"github.com/spf13/cobra"
)

var (
	loginCookies string
	loginVerify  bool
	loginBrowser bool
	loginVault   bool
	loginService string
)

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Authenticate against the ETSI portal",
	Long: `Authenticate against portal.etsi.org via the EOL endpoint.

Modes:

  1) Credentials (default): reads ETSI_USERNAME and ETSI_PASSWORD from env
     and POSTs to LoginEOL.ashx via SURF (Chrome fingerprint).

  2) Vault (--vault): reads credentials from the encrypted credential vault
     at ~/.etsi-portal-tool/vault.enc. Defaults to service name "etsi";
     override with --service.

  3) Cookies (--cookies): import a Cookie header captured from a successful
     browser login (DevTools → Network → request → Headers → Cookie).

  4) Browser (--browser): launches Camoufox (anti-detect Firefox) to
     authenticate and extract all cookies including HttpOnly ones. Requires
     uv; the camoufox dependency is declared inline in the bridge script.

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

		case loginVault:
			if err := loginFromVault(client); err != nil {
				return err
			}

		default:
			// Default: try env vars first, then fall back to vault.
			u := os.Getenv("ETSI_USERNAME")
			p := os.Getenv("ETSI_PASSWORD")
			if u != "" && p != "" {
				if err := client.Login(u, p); err != nil {
					fmt.Fprintf(os.Stderr, "Direct login failed: %v\n", err)
					fmt.Fprintln(os.Stderr, "Tip: use --vault or --browser for alternative auth methods")
					return err
				}
				fmt.Printf("✓ Logged in as %s\n", client.Username)
			} else if err := loginFromVault(client); err != nil {
				return errors.New("ETSI_USERNAME and ETSI_PASSWORD must be set " +
					"(or use --vault / --cookies / --browser)")
			}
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

// loginFromVault reads credentials from the vault and authenticates.
func loginFromVault(client *auth.Client) error {
	service := loginService
	if service == "" {
		service = "etsi"
	}

	configDir, err := vault.ConfigDir()
	if err != nil {
		return fmt.Errorf("finding config dir: %w", err)
	}

	v, err := vault.Open(configDir)
	if err != nil {
		return fmt.Errorf("opening vault: %w", err)
	}

	// Try ETSI_VAULT_PASSPHRASE env var first, then prompt.
	if err := v.Open(); err != nil {
		return fmt.Errorf("opening vault (set ETSI_VAULT_PASSPHRASE or use --browser/--cookies): %w", err)
	}

	entry, err := v.Get(service)
	if err != nil {
		return fmt.Errorf("no credentials for service %q in vault; use 'vault set %s <username>'", service, service)
	}

	if err := client.Login(entry.Username, entry.Password); err != nil {
		fmt.Fprintf(os.Stderr, "Login with vault credentials failed: %v\n", err)
		fmt.Fprintln(os.Stderr, "Tip: update your vault credentials with 'vault set' or try --browser")
		return err
	}
	fmt.Printf("✓ Logged in as %s (from vault)\n", client.Username)
	return nil
}

func init() {
	loginCmd.Flags().StringVar(&loginCookies, "cookies", "",
		"Import a browser Cookie header instead of using credentials")
	loginCmd.Flags().BoolVar(&loginBrowser, "browser", false,
		"Authenticate via Camoufox browser (bypasses rate limiting)")
	loginCmd.Flags().BoolVar(&loginVault, "vault", false,
		"Read credentials from encrypted vault")
	loginCmd.Flags().StringVar(&loginService, "service", "etsi",
		"Vault service name to use (default: etsi)")
	loginCmd.Flags().BoolVar(&loginVerify, "verify", false,
		"Verify the session against a protected page after login")
	RootCmd.AddCommand(loginCmd)
}

// loginViaBrowser shells out to the camoufox_login.py script.
func loginViaBrowser() (string, error) {
	u := os.Getenv("ETSI_USERNAME")
	p := os.Getenv("ETSI_PASSWORD")
	if u == "" || p == "" {
		// Try reading from vault first.
		service := loginService
		if service == "" {
			service = "etsi"
		}
		configDir, _ := vault.ConfigDir()
		v, err := vault.Open(configDir)
		if err == nil {
			if err := v.Open(); err == nil {
				entry, err := v.Get(service)
				if err == nil {
					u = entry.Username
					p = entry.Password
				}
			}
		}
	}
	if u == "" || p == "" {
		return "", errors.New("ETSI_USERNAME and ETSI_PASSWORD must be set " +
			"(or store credentials in vault with 'vault set etsi <username>')")
	}

	scriptPath, err := resolveScript("scripts/camoufox_login.py")
	if err != nil {
		return "", fmt.Errorf("locating camoufox bridge script: %w", err)
	}

	// `uv run <script>` reads PEP 723 inline dependencies from the script
	// header, so the camoufox package version lives in one place (the script)
	// and uv provides its own interpreter — no reliance on a system python3.
	cmd := exec.Command("uv", "run", scriptPath, u, p)
	cmd.Stderr = os.Stderr
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("camoufox script: %w", err)
	}

	return string(output), nil
}

// resolveScript locates a repo-relative path such as "scripts/foo.py" by
// walking up from the current working directory and the executable's
// directory. It returns the first existing match, or an error if none found.
func resolveScript(rel string) (string, error) {
	var roots []string
	if cwd, err := os.Getwd(); err == nil {
		roots = append(roots, cwd)
	}
	if exe, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(exe))
	}
	for _, root := range roots {
		for dir := root; ; {
			cand := filepath.Join(dir, rel)
			if _, err := os.Stat(cand); err == nil {
				return cand, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "", fmt.Errorf("%s not found (run from the project root, or place scripts/ next to the binary)", rel)
}
