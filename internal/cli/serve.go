// Package cli — serve command (M4 web GUI).
package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/secretspec"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/vault"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/web"

	"github.com/spf13/cobra"
)

var (
	serveAddr        string
	serveAllowPublic bool
	serveNoAutoLogin bool
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Run the local web GUI (M4)",
	Long: `Start the M4 web GUI on the loopback interface.

The server wraps the existing CLI's portal client behind an HTTP UI built with
Chi + html/template + HTMX, served as an installable PWA. Defaults bind to
127.0.0.1:8080.

Authentication flow:

  1. The server reuses any cached session at ~/.config/etsi-portal-tool/<profile>/session.json
     and verifies it via IsLoggedIn. If valid, the web UI is pre-authenticated.

  2. Otherwise, the /login form prompts for a vault service name (default
     "etsi") and authenticates via the encrypted vault. ETSI_PORTAL_TOOL_VAULT_PASSPHRASE
     must be set in the environment (the server does not prompt interactively
     for the master passphrase once running, only at startup).

Security:

  --bind-public is required to bind to anything other than loopback. Do NOT
  expose this server to the LAN/internet without TLS termination and a real
  authentication layer in front of it.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

		// Build the portal client (reuses cached session if present).
		pc, err := portal.NewClient(activeProfile)
		if err != nil {
			return fmt.Errorf("creating portal client: %w", err)
		}

		// Build the web server.
		srv, err := web.New(pc, web.Options{
			Addr:        serveAddr,
			AllowPublic: serveAllowPublic,
			Logger:      logger,
		})
		if err != nil {
			return err
		}

		// Wire the vault-backed login callback (used by POST /login).
		srv.SetLoginFunc(buildWebLoginFunc(pc))
		srv.SetVaultCallbacks(buildVaultCallbacks())

		// Optionally promote a pre-existing portal session to web-authenticated.
		if !serveNoAutoLogin {
			if username, ok := tryPreAuth(pc); ok {
				srv.SetPreAuthenticated(username)
				logger.Info("reusing cached portal session", "user", username)
			} else {
				logger.Info("no valid cached session — /login required")
			}
		}

		// Graceful shutdown on SIGINT / SIGTERM.
		ctx, cancel := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer cancel()

		errCh := make(chan error, 1)
		go func() { errCh <- srv.ListenAndServe() }()

		fmt.Fprintf(cmd.OutOrStdout(),
			"\n  etsi-portal-tool web GUI running:  http://%s\n  Ctrl+C to stop.\n\n",
			serveAddr)

		select {
		case <-ctx.Done():
			logger.Info("shutdown signal received")
			// (No graceful shutdown wired into web.Server yet; the listener
			// will exit when the process does. Acceptable for M4.0 — file an
			// issue if needed.)
			return nil
		case err := <-errCh:
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		}
	},
}

// buildVaultCallbacks returns the callback bundle used by the /vault web UI.
// Each operation re-opens the vault using ETSI_PORTAL_TOOL_VAULT_PASSPHRASE so the web
// package never needs direct knowledge of the vault implementation.
//
// The vault stores exactly one ETSI credential pair (no per-service entries
// anymore). The web layer's callback signatures still take a `service`
// parameter for backwards compatibility with the web UI's form fields, but
// it is ignored — there is exactly one stored credential per profile.
func buildVaultCallbacks() web.VaultCallbacks {
	openVault := func() (*vault.Vault, error) {
		configDir, err := config.Dir(activeProfile)
		if err != nil {
			return nil, fmt.Errorf("finding config dir: %w", err)
		}
		v, err := vault.Open(configDir)
		if err != nil {
			return nil, fmt.Errorf("opening vault: %w", err)
		}
		if err := v.Open(); err != nil {
			return nil, fmt.Errorf("unlocking vault (set ETSI_PORTAL_TOOL_VAULT_PASSPHRASE): %w", err)
		}
		return v, nil
	}

	return web.VaultCallbacks{
		// List returns at most one entry (the single stored credential). If
		// nothing is set, returns an empty slice. The web layer's `Service`
		// field is hard-coded to "etsi" — the only service that exists.
		List: func() ([]web.VaultEntry, error) {
			v, err := openVault()
			if err != nil {
				return nil, err
			}
			entry, err := v.Get()
			if err != nil {
				if errors.Is(err, vault.ErrNotSet) {
					return nil, nil
				}
				return nil, err
			}
			return []web.VaultEntry{{
				Service:  "etsi",
				Username: entry.Username,
				Password: entry.Password,
			}}, nil
		},
		// Get ignores the service parameter — there is only one entry.
		Get: func(_ string) (web.VaultEntry, error) {
			v, err := openVault()
			if err != nil {
				return web.VaultEntry{}, err
			}
			entry, err := v.Get()
			if err != nil {
				return web.VaultEntry{}, err
			}
			return web.VaultEntry{Service: "etsi", Username: entry.Username, Password: entry.Password}, nil
		},
		// Upsert ignores the service parameter; stores the single entry.
		Upsert: func(_ string, username, password string) error {
			v, err := openVault()
			if err != nil {
				return err
			}
			return v.Set(username, password)
		},
		// Delete (clear) ignores the service parameter; clears the entry.
		Delete: func(_ string) error {
			v, err := openVault()
			if err != nil {
				return err
			}
			return v.Clear()
		},
		ChangePassphrase: func(newPassphrase string) error {
			v, err := openVault()
			if err != nil {
				return err
			}
			return v.ChangePassphrase(newPassphrase)
		},
	}
}

// buildWebLoginFunc returns the callback the web package uses for POST /login.
// It resolves credentials via SecretSpec first (the preferred source), then
// falls back to the encrypted vault. Returns the authenticated username on
// success.
func buildWebLoginFunc(pc *portal.Client) web.LoginFunc {
	return func(service string) (string, error) {
		// 1. SecretSpec (preferred).
		if creds, err := secretspec.LoadETSI(); err == nil {
			if err := pc.Login(creds.Username, creds.Password); err != nil {
				return "", fmt.Errorf("portal login (secretspec): %w", err)
			}
			if err := pc.SaveSession(); err != nil {
				slog.Warn("could not cache session after web login", "err", err)
			}
			return creds.Username, nil
		}

		// 2. Vault fallback.
		configDir, err := config.Dir(activeProfile)
		if err != nil {
			return "", fmt.Errorf("finding config dir: %w", err)
		}
		v, err := vault.Open(configDir)
		if err != nil {
			return "", fmt.Errorf("opening vault: %w", err)
		}
		if err := v.Open(); err != nil {
			return "", fmt.Errorf("unlocking vault (set ETSI_PORTAL_TOOL_VAULT_PASSPHRASE): %w", err)
		}
		entry, err := v.Get()
		if err != nil {
			return "", fmt.Errorf("no credential in vault: %w", err)
		}
		if err := pc.Login(entry.Username, entry.Password); err != nil {
			return "", fmt.Errorf("portal login (vault): %w", err)
		}
		if err := pc.SaveSession(); err != nil {
			// Non-fatal — login succeeded, just couldn't cache.
			slog.Warn("could not cache session after web login", "err", err)
		}
		return entry.Username, nil
	}
}

// tryPreAuth verifies the cached session against IsLoggedIn. Returns the
// username (when extractable) and true if the session is alive.
func tryPreAuth(pc *portal.Client) (string, bool) {
	// Use a short-lived context so a hanging portal doesn't stall startup.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = ctx // VerifySession doesn't take ctx today; placeholder for future API.

	if ok, err := pc.Meetings().IsLoggedIn(); err != nil || !ok {
		return "", false
	}
	// Username extraction is best-effort. The auth client tracks Username
	// when login is performed in-process; if we restored a cached cookie jar
	// without re-logging, this may be empty.
	if u := pc.AuthClient().Username; u != "" {
		return u, true
	}
	return "etsi (cached session)", true
}

func init() {
	serveCmd.Flags().StringVar(&serveAddr, "addr", "127.0.0.1:8080",
		"Bind address. Must be loopback unless --bind-public is set.")
	serveCmd.Flags().BoolVar(&serveAllowPublic, "bind-public", false,
		"Allow binding to a non-loopback address. DANGEROUS: there is no built-in auth for LAN/internet exposure.")
	serveCmd.Flags().BoolVar(&serveNoAutoLogin, "no-auto-login", false,
		"Skip the boot-time session reuse — always show /login first.")
	RootCmd.AddCommand(serveCmd)
}
