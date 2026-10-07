// Package cli — shared helpers for commands that use the portal client.
package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
		return tryLogin(pc, err)
	}
	return nil
}

// tryLogin attempts to authenticate using SecretSpec-resolved credentials,
// falling back to the encrypted vault. Pure ETSI_USERNAME/ETSI_PASSWORD
// env-var reads were removed when SecretSpec was adopted; provision those
// values via a SecretSpec provider (dotenv/env) instead.
//
// When every source fails it reports what each one said instead of a single
// opaque message: a stale cached session used to look identical to a missing
// credential, which sent users hunting for the wrong problem.
func tryLogin(pc *portal.Client, sessionErr error) error {
	var tried []string

	// Was there a cached session, and did the portal reject it?
	if dir, err := config.Dir(activeProfile); err == nil {
		if _, statErr := os.Stat(filepath.Join(dir, "session.json")); statErr == nil {
			tried = append(tried, fmt.Sprintf("cached session rejected (%v) — re-login to refresh it: %v", sessionErr, dir))
		} else {
			tried = append(tried, fmt.Sprintf("no cached session in %v", dir))
		}
	}

	// 1. SecretSpec.
	creds, ssErr := secretspec.LoadETSI()
	switch {
	case ssErr != nil:
		tried = append(tried, fmt.Sprintf("SecretSpec: %v", ssErr))
	default:
		if err := pc.Login(creds.Username, creds.Password); err != nil {
			tried = append(tried, fmt.Sprintf("SecretSpec login failed: %v", err))
		} else {
			_ = pc.SaveSession()
			return nil
		}
	}

	// 2. Encrypted vault fallback.
	configDir, err := config.Dir(activeProfile)
	if err != nil {
		tried = append(tried, fmt.Sprintf("profile directory: %v", err))
	} else {
		v, err := vault.Open(configDir)
		switch {
		case err != nil:
			tried = append(tried, fmt.Sprintf("vault: %v", err))
		case !v.Exists():
			tried = append(tried, fmt.Sprintf("no vault at %v", v.Path()))
		default:
			if err := v.Open(); err != nil {
				tried = append(tried, fmt.Sprintf("vault %v could not be unlocked: %v (set %s for headless use)",
					v.Path(), err, vault.EnvPassphrase))
				break
			}
			entry, err := v.Get()
			switch {
			case err != nil:
				tried = append(tried, fmt.Sprintf("vault %v: %v", v.Path(), err))
			case entry.IsZero():
				tried = append(tried, fmt.Sprintf("vault %v holds no credential — run `vault set <username>`", v.Path()))
			default:
				if err := pc.Login(entry.Username, entry.Password); err != nil {
					tried = append(tried, fmt.Sprintf("vault login failed: %v", err))
				} else {
					_ = pc.SaveSession()
					return nil
				}
			}
		}
	}

	return fmt.Errorf("cannot authenticate for profile %q — sources tried, in order:\n  - %s\n"+
		"Fix one of them, or log in explicitly: `auth login` (--vault, --browser or --cookies)",
		activeProfile, strings.Join(tried, "\n  - "))
}
