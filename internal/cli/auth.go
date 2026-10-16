// Package cli — auth command group.
//
// Inspired by `gh auth` / `fj auth`: a single parent command with explicit
// subcommands for the four operations we support (login, logout, status,
// refresh). Mirrors `gh auth login` mode flags (--web → --browser,
// --with-token → --cookies) where the analogue fits.
//
//	login    authenticate against the ETSI portal
//	logout   clear the cached session
//	status   show whether a session is currently active
//	refresh  re-authenticate using the same creds source
//
// Note: ETSI's auth backend is EOL (not OAuth), so there is no token to
// print/revoke; `logout` only clears local state. The server-side auth
// ticket expires on its own.
package cli

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/auth"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/secretspec"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/session"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/vault"
	"github.com/spf13/cobra"
)

var (
	// auth login flags.
	authLoginCookies string
	authLoginBrowser bool
	authLoginVault   bool

	// auth login + refresh.
	authVerify bool

	// auth status flags.
	authStatusShowCookies bool
)

var authCmd = &cobra.Command{
	Use:   "auth",
	Short: "Authenticate against the ETSI portal and manage the session",
	Long: `Authenticate against portal.etsi.org and manage the cached session.

Subcommands:

  login    authenticate (creds / vault / cookies / browser)
  logout   clear the cached session
  status   show whether a session is active
  refresh  re-authenticate using the same creds source

This is a single-host tool (portal.etsi.org); there is no per-host switch.
Sessions are cached at ~/.config/etsi-portal-tool/<profile>/session.json — subsequent
commands reuse them. ETSI throttles logins per source IP, so prefer
` + "`auth status`" + ` over ` + "`auth refresh`" + ` when possible.`,
}

func init() {
	authCmd.AddCommand(authLoginCmd)
	authCmd.AddCommand(authLogoutCmd)
	authCmd.AddCommand(authStatusCmd)
	authCmd.AddCommand(authRefreshCmd)
	RootCmd.AddCommand(authCmd)
}

// --- auth login -------------------------------------------------------------

var authLoginCmd = &cobra.Command{
	Use:   "login",
	Short: "Authenticate against the ETSI portal",
	Long: `Authenticate against portal.etsi.org via the EOL endpoint.

Modes (pick exactly one):

  --with-creds (default): resolve ETSI_USERNAME / ETSI_PASSWORD via
     SecretSpec (secretspec.toml + provider), falling back to the encrypted
     vault, then POST to LoginEOL.ashx via SURF (Chrome fingerprint).

  --vault: read credentials from the encrypted vault at
     ~/.config/etsi-portal-tool/<profile>/vault.enc.

  --cookies "<header>": import a Cookie header captured from a successful
     browser login (DevTools → Network → request → Headers → Cookie).

  --browser: launch Camoufox (anti-detect Firefox) to authenticate and
     extract all cookies including HttpOnly. Requires uv; the camoufox
     dependency is declared inline in the bridge script.

The resulting session is cached at ~/.config/etsi-portal-tool/<profile>/session.json so
subsequent commands don't need to re-authenticate.

Add --verify to probe IsLoggedIn after authenticating.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		mode, err := authLoginResolveMode()
		if err != nil {
			return err
		}

		client, err := auth.NewClient()
		if err != nil {
			return err
		}

		store, err := session.NewStore(activeProfile)
		if err != nil {
			return fmt.Errorf("creating session store: %w", err)
		}

		switch mode {
		case authModeBrowser:
			cookieHeader, err := authLoginViaBrowser()
			if err != nil {
				return fmt.Errorf("browser login: %w", err)
			}
			if err := client.ImportCookies(cookieHeader); err != nil {
				return fmt.Errorf("importing cookies: %w", err)
			}
			fmt.Println("✓ Browser login successful")

		case authModeCookies:
			if err := client.ImportCookies(authLoginCookies); err != nil {
				return fmt.Errorf("importing cookies: %w", err)
			}
			fmt.Println("✓ Cookies imported")

		case authModeVault:
			if err := authLoginFromVault(client); err != nil {
				return err
			}

		case authModeCreds:
			creds, err := resolveCredentials()
			if err != nil {
				// Surface the underlying error (e.g. "no credential stored in
				// vault — run `vault set <username>`") rather than a canned
				// generic string that hides the real reason.
				return fmt.Errorf("resolving credentials: %w "+
					"(configure SecretSpec or use --cookies / --browser)", err)
			}
			if err := client.Login(creds.Username, creds.Password); err != nil {
				fmt.Fprintf(os.Stderr, "Direct login failed: %v\n", err)
				fmt.Fprintln(os.Stderr, "Tip: use --vault or --browser for alternative auth methods")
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

		if authVerify {
			if err := client.VerifySession(); err != nil {
				return fmt.Errorf("verify: %w", err)
			}
			fmt.Println("✓ Session verified (IsLoggedIn=true)")
		}
		return nil
	},
}

// authMode identifies which credential source an `auth login` invocation
// selected. Exactly one is set per command.
type authMode int

const (
	authModeCreds   authMode = iota // SecretSpec → vault fallback, POST to EOL
	authModeVault                   // explicit vault read
	authModeCookies                 // import a pasted Cookie header
	authModeBrowser                 // Camoufox-driven EOL login
)

// authLoginResolveMode validates the login flags and returns the chosen mode.
// The credential POST is the default when no mode flag is given.
func authLoginResolveMode() (authMode, error) {
	// Order matters: any explicit mode wins over the default.
	switch {
	case authLoginBrowser:
		if authLoginCookies != "" || authLoginVault {
			return 0, errors.New("--browser is mutually exclusive with --cookies and --vault")
		}
		return authModeBrowser, nil
	case authLoginCookies != "":
		if authLoginVault {
			return 0, errors.New("--cookies is mutually exclusive with --vault")
		}
		return authModeCookies, nil
	case authLoginVault:
		return authModeVault, nil
	default:
		return authModeCreds, nil
	}
}

func init() {
	authLoginCmd.Flags().StringVar(&authLoginCookies, "cookies", "",
		"Import a browser Cookie header instead of using credentials")
	authLoginCmd.Flags().BoolVar(&authLoginBrowser, "browser", false,
		"Authenticate via Camoufox browser (bypasses rate limiting)")
	authLoginCmd.Flags().BoolVar(&authLoginVault, "vault", false,
		"Read credentials from encrypted vault")
	authLoginCmd.Flags().BoolVar(&authVerify, "verify", false,
		"Verify the session against a protected page after login")
}

// --- auth logout ------------------------------------------------------------

var authLogoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Clear the cached ETSI portal session",
	Long: `Remove the cached session file at ~/.config/etsi-portal-tool/<profile>/session.json.

This is a local operation — it does not revoke the server-side auth ticket.
The ETSI portal expires the ticket on its own after a few hours; until
then the server would still accept the old cookies if reused from another
tool. (Same caveat as 'gh auth logout', which also does not revoke.)`,
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := session.NewStore(activeProfile)
		if err != nil {
			return fmt.Errorf("creating session store: %w", err)
		}
		if !store.Exists() {
			fmt.Println("No cached session.")
			return nil
		}
		if err := store.Clear(); err != nil {
			return fmt.Errorf("clearing session: %w", err)
		}
		fmt.Println("✓ Session cleared")
		return nil
	},
}

// --- auth status ------------------------------------------------------------

var authStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show the current authentication state",
	Long: `Show whether a cached session exists and (with --verify) whether the
server still considers it valid.

Default output is a single summary line. Pass --show-cookies to also dump
the cached cookie jar (debug aid; values are truncated).`,
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := session.NewStore(activeProfile)
		if err != nil {
			return fmt.Errorf("creating session store: %w", err)
		}
		if !store.Exists() {
			fmt.Println("✗ No cached session. Run `auth login` to authenticate.")
			return nil
		}

		fmt.Println("✓ Cached session present")

		// Load the cookies so we can show them and check who we are.
		jar, err := newEmptyCookieJar()
		if err != nil {
			return fmt.Errorf("creating cookie jar: %w", err)
		}
		if err := store.Load(jar, auth.PortalBase); err != nil {
			return fmt.Errorf("loading session: %w", err)
		}

		cookies := jar.Cookies(mustParseURL(auth.PortalBase))
		fmt.Printf("  %d cookie(s) for %s\n", len(cookies), auth.PortalBase)

		if authStatusShowCookies {
			fmt.Println("Cookies:")
			for _, ck := range cookies {
				val := ck.Value
				if len(val) > 24 {
					val = val[:20] + "…"
				}
				flags := ""
				if ck.HttpOnly {
					flags += " HttpOnly"
				}
				if ck.Secure {
					flags += " Secure"
				}
				fmt.Printf("  %s=%s%s\n", ck.Name, val, flags)
			}
		}

		if authVerify {
			client, err := auth.NewClient()
			if err != nil {
				return err
			}
			// Apply the cached cookies into the client's jar before probing.
			client.HTTP.Jar.SetCookies(mustParseURL(auth.PortalBase), cookies)
			if err := client.VerifySession(); err != nil {
				fmt.Fprintf(os.Stderr, "✗ Session invalid: %v\n", err)
				return err
			}
			fmt.Println("✓ Session verified (IsLoggedIn=true)")
			if client.Username != "" {
				fmt.Printf("  as %s\n", client.Username)
			}
		}
		return nil
	},
}

func init() {
	authStatusCmd.Flags().BoolVar(&authStatusShowCookies, "show-cookies", false,
		"Dump the cached cookie jar (truncated values)")
	authStatusCmd.Flags().BoolVar(&authVerify, "verify", false,
		"Probe IsLoggedIn against the portal")
}

// --- auth refresh -----------------------------------------------------------

var authRefreshCmd = &cobra.Command{
	Use:   "refresh",
	Short: "Re-authenticate using the same credential source",
	Long: `Re-run the credential resolution and authentication flow. Useful after
'auth status' (with --verify) reports a dead session.

The credential source is selected in the same order as 'auth login': the
env / SecretSpec / vault path is the default; pass --vault, --cookies, or
--browser to pick an alternative.

If the session was created via --cookies, refresh is a no-op (nothing to
re-resolve) and the command exits with an informational message.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		mode, err := authLoginResolveMode()
		if err != nil {
			return err
		}

		client, err := auth.NewClient()
		if err != nil {
			return err
		}

		store, err := session.NewStore(activeProfile)
		if err != nil {
			return fmt.Errorf("creating session store: %w", err)
		}

		if mode == authModeCookies {
			// Nothing to re-resolve — the cookie header was a one-shot paste.
			fmt.Println("(no refresh needed for --cookies mode; re-run 'auth login --cookies' if the session expired)")
			return nil
		}

		switch mode {
		case authModeBrowser:
			cookieHeader, err := authLoginViaBrowser()
			if err != nil {
				return fmt.Errorf("browser login: %w", err)
			}
			if err := client.ImportCookies(cookieHeader); err != nil {
				return fmt.Errorf("importing cookies: %w", err)
			}

		case authModeVault:
			if err := authLoginFromVault(client); err != nil {
				return err
			}

		case authModeCreds:
			creds, err := resolveCredentials()
			if err != nil {
				// Surface the underlying error so SecretSpec-misconfiguration
				// and vault-not-initialized diagnostics both reach the user.
				return fmt.Errorf("resolving credentials: %w "+
					"(configure SecretSpec or use --cookies / --browser)", err)
			}
			if err := client.Login(creds.Username, creds.Password); err != nil {
				return err
			}
		}

		if err := store.Save(client.HTTP.Jar, auth.PortalBase); err != nil {
			return fmt.Errorf("saving session: %w", err)
		}
		fmt.Println("✓ Session refreshed")

		if authVerify {
			if err := client.VerifySession(); err != nil {
				return fmt.Errorf("verify: %w", err)
			}
			fmt.Println("✓ Session verified (IsLoggedIn=true)")
		}
		return nil
	},
}

func init() {
	authRefreshCmd.Flags().StringVar(&authLoginCookies, "cookies", "",
		"Re-import a browser Cookie header instead of using credentials")
	authRefreshCmd.Flags().BoolVar(&authLoginBrowser, "browser", false,
		"Refresh via Camoufox browser (bypasses rate limiting)")
	authRefreshCmd.Flags().BoolVar(&authLoginVault, "vault", false,
		"Refresh using credentials from the encrypted vault")
	authRefreshCmd.Flags().BoolVar(&authVerify, "verify", false,
		"Verify the session against a protected page after refresh")
}

// --- shared helpers (auth login + auth refresh) ----------------------------

// resolveCredentials resolves the ETSI credential pair using the established
// precedence: SecretSpec first (when built with -tags embed_lib and the
// secretspec.toml provider has values), then the encrypted vault as fallback.
// Returns an error if neither source can supply both username and password.
//
// The pure ETSI_USERNAME/ETSI_PASSWORD env-var path was removed when SecretSpec
// was adopted; users who previously relied on env vars should provision them
// through a SecretSpec provider (e.g. dotenv or env) instead.
func resolveCredentials() (*secretspec.Credentials, error) {
	// 1. SecretSpec.
	if creds, err := secretspec.LoadETSI(); err == nil {
		return creds, nil
	} else if !errors.Is(err, secretspec.ErrNotConfigured) {
		// SecretSpec is wired up but a required secret is missing — surface
		// it so the user knows the declaration vs. provisioning mismatch,
		// rather than silently falling through to the vault.
		fmt.Fprintf(os.Stderr, "SecretSpec: %v (falling back to vault)\n", err)
	}

	// 2. Encrypted vault fallback.
	configDir, err := config.Dir(activeProfile)
	if err != nil {
		return nil, fmt.Errorf("finding config dir: %w", err)
	}
	v, err := vault.Open(configDir)
	if err != nil {
		return nil, fmt.Errorf("opening vault: %w", err)
	}
	if !v.Exists() {
		return nil, fmt.Errorf("vault not initialized for profile %q — run `vault init -p %s` then `vault set <username>`",
			activeProfile, activeProfile)
	}
	if err := v.Open(); err != nil {
		return nil, fmt.Errorf("opening vault: %w", err)
	}
	entry, err := v.Get()
	if err != nil {
		if errors.Is(err, vault.ErrNotSet) {
			return nil, fmt.Errorf("no credential stored in vault (run `vault set <username>`)")
		}
		if errors.Is(err, vault.ErrOutdatedFormat) {
			return nil, fmt.Errorf("vault is in the outdated version 1 format — run `vault init --force -p %s` to recreate it", activeProfile)
		}
		return nil, fmt.Errorf("reading vault: %w", err)
	}
	return &secretspec.Credentials{Username: entry.Username, Password: entry.Password}, nil
}

// authLoginFromVault reads credentials from the vault and authenticates.
func authLoginFromVault(client *auth.Client) error {
	configDir, err := config.Dir(activeProfile)
	if err != nil {
		return fmt.Errorf("finding config dir: %w", err)
	}

	v, err := vault.Open(configDir)
	if err != nil {
		return fmt.Errorf("opening vault: %w", err)
	}

	if !v.Exists() {
		return fmt.Errorf("vault not initialized for profile %q — run `vault init -p %s` then `vault set <username>`",
			activeProfile, activeProfile)
	}

	// Try ETSI_PORTAL_TOOL_VAULT_PASSPHRASE env var first, then prompt.
	if err := v.Open(); err != nil {
		return fmt.Errorf("opening vault (set ETSI_PORTAL_TOOL_VAULT_PASSPHRASE or use --browser/--cookies): %w", err)
	}

	entry, err := v.Get()
	if err != nil {
		if errors.Is(err, vault.ErrNotSet) {
			return fmt.Errorf("no credential stored in vault (run `vault set <username>`)")
		}
		if errors.Is(err, vault.ErrOutdatedFormat) {
			return fmt.Errorf("vault is in the outdated version 1 format — run `vault init --force -p %s` to recreate it", activeProfile)
		}
		return err
	}

	if err := client.Login(entry.Username, entry.Password); err != nil {
		fmt.Fprintf(os.Stderr, "Login with vault credentials failed: %v\n", err)
		fmt.Fprintln(os.Stderr, "Tip: update your vault credentials with 'vault set' or try --browser")
		return err
	}
	fmt.Printf("✓ Logged in as %s (from vault)\n", client.Username)
	return nil
}

// authLoginViaBrowser shells out to the camoufox_login.py script.
func authLoginViaBrowser() (string, error) {
	creds, err := resolveCredentials()
	if err != nil {
		return "", fmt.Errorf("resolving credentials for browser login: %w "+
			"(configure SecretSpec or store credentials in the vault with "+
			"'vault set <username>')", err)
	}
	u, p := creds.Username, creds.Password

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

// newEmptyCookieJar returns an empty in-memory cookie jar
// (cookiejar.New(nil) is the canonical empty implementation).
func newEmptyCookieJar() (http.CookieJar, error) {
	return cookiejar.New(nil)
}

// mustParseURL parses the hard-coded portal URL; it panics on parse error
// because the URL is a compile-time constant in this package.
func mustParseURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		panic(fmt.Sprintf("auth: hard-coded portal URL %q failed to parse: %v", raw, err))
	}
	return u
}
