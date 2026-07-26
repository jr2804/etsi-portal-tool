// Package secretspec — real SecretSpec SDK loader.
//
// Compiled only when the `embed_lib` build tag is set. The native
// libsecretspec_ffi cdylib must be staged under lib/ (per GOOS/GOARCH) or
// pointed at by SECRETSPEC_FFI_LIB. See package docs and ONBOARDING.md.

//go:build embed_lib

package secretspec

import (
	"fmt"
	"log/slog"
	"os"

	secretspec "github.com/cachix/secretspec/secretspec-go"
)

// secretKeyUsername / secretKeyPassword are the keys declared in
// secretspec.toml at the repo root. They are intentionally string literals
// here so this package has no dependency on a TOML parser; the file is the
// source of truth for the *declaration*, these are the *read* keys.
const (
	secretKeyUsername = "ETSI_USERNAME"
	secretKeyPassword = "ETSI_PASSWORD"
)

// currentProfile returns the SecretSpec profile for this run, resolved from
// SECRETSPEC_PROFILE (set by `devenv` / `secretspec run`) or defaulting to
// "default". Returns "" only if reading the env var fails, which is treated
// as "not active".
func currentProfile() string {
	// We do a lightweight env read here to avoid a full Load() just to report
	// the profile. The real profile in effect is reflected after LoadETSI().
	if p := os.Getenv("SECRETSPEC_PROFILE"); p != "" {
		return p
	}
	return "default"
}

// LoadETSI resolves the ETSI portal credentials via the SecretSpec Go SDK.
//
// Resolution honors SECRETSPEC_PROVIDER and SECRETSPEC_PROFILE (or falls back
// to the secretspec.toml defaults). A missing required secret is surfaced as
// ErrMissingSecret; native-library load failures bubble up wrapped in
// ErrNotConfigured so callers can fall back to the vault cleanly.
func LoadETSI() (*Credentials, error) {
	resolved, err := secretspec.New().
		WithReason("etsi-portal-tool credential load").
		Load()
	if err != nil {
		// Distinguish "library not loadable" (fall back to vault) from
		// "declared secret missing" (caller should report, not silently
		// fall back, since the user explicitly declared it as required).
		if mre, ok := err.(*secretspec.MissingRequiredError); ok {
			slog.Debug("secretspec: missing required secret",
				"missing", mre.Missing)
			return nil, fmt.Errorf("%w: %v", ErrMissingSecret, mre.Missing)
		}
		return nil, fmt.Errorf("%w: sdk load failed: %v", ErrNotConfigured, err)
	}

	userEntry, ok := resolved.Secrets[secretKeyUsername]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrMissingSecret, secretKeyUsername)
	}
	passEntry, ok := resolved.Secrets[secretKeyPassword]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrMissingSecret, secretKeyPassword)
	}

	username, uerr := userEntry.Get()
	password, perr := passEntry.Get()
	if uerr != nil {
		return nil, fmt.Errorf("%w: reading %s: %v", ErrMissingSecret, secretKeyUsername, uerr)
	}
	if perr != nil {
		return nil, fmt.Errorf("%w: reading %s: %v", ErrMissingSecret, secretKeyPassword, perr)
	}
	if username == "" || password == "" {
		return nil, fmt.Errorf("%w: %s and %s must be non-empty", ErrMissingSecret, secretKeyUsername, secretKeyPassword)
	}

	return &Credentials{Username: username, Password: password}, nil
}
