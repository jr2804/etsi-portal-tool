// Package cli — shared helpers for commands that use the portal client.
package cli

import (
	"fmt"
	"os"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/vault"
)

// newPortalClient creates a portal client, attempting to load a cached session.
func newPortalClient() (*portal.Client, error) {
	pc, err := portal.NewClient()
	if err != nil {
		return nil, fmt.Errorf("creating client: %w", err)
	}
	return pc, nil
}

// ensureSession verifies the session is active and attempts login if not.
func ensureSession(pc *portal.Client) error {
	if err := pc.VerifySession(); err != nil {
		return tryLogin(pc)
	}
	return nil
}

// tryLogin attempts to authenticate using vault credentials or env vars.
func tryLogin(pc *portal.Client) error {
	// Try vault first.
	configDir, err := vault.ConfigDir()
	if err == nil {
		v, err := vault.Open(configDir)
		if err == nil && v.Exists() {
			if err := v.Open(); err == nil {
				entry, err := v.Get("etsi")
				if err == nil && entry != nil {
					err = pc.Login(entry.Username, entry.Password)
					if err == nil {
						_ = pc.SaveSession()
						return nil
					}
					return fmt.Errorf("vault login failed: %w", err)
				}
			}
		}
	}

	// Fall back to env vars.
	username := os.Getenv("ETSI_USERNAME")
	password := os.Getenv("ETSI_PASSWORD")
	if username != "" && password != "" {
		err := pc.Login(username, password)
		if err == nil {
			_ = pc.SaveSession()
			return nil
		}
		return fmt.Errorf("env var login failed: %w", err)
	}

	return fmt.Errorf("no credentials available: use vault set or set ETSI_USERNAME/ETSI_PASSWORD")
}
