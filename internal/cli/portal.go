// Package cli — shared helpers for commands that use the portal client.
package cli

import (
	"fmt"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/secretspec"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/vault"
)

// newPortalClient creates a portal client, attempting to load a cached session.
func newPortalClient() (*portal.Client, error) {
	pc, err := portal.NewClient(activeProfile)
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

// tryLogin attempts to authenticate using SecretSpec-resolved credentials,
// falling back to the encrypted vault. Pure ETSI_USERNAME/ETSI_PASSWORD
// env-var reads were removed when SecretSpec was adopted; provision those
// values via a SecretSpec provider (dotenv/env) instead.
func tryLogin(pc *portal.Client) error {
	// 1. SecretSpec.
	if creds, err := secretspec.LoadETSI(); err == nil {
		if err := pc.Login(creds.Username, creds.Password); err == nil {
			_ = pc.SaveSession()
			return nil
		} else {
			return fmt.Errorf("secretspec login failed: %w", err)
		}
	}

	// 2. Encrypted vault fallback.
	configDir, err := config.Dir(activeProfile)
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

	return fmt.Errorf("no credentials available: configure SecretSpec " +
		"(secretspec.toml) or use 'vault set etsi <username>'")
}
