// Package secretspec adapts the SecretSpec framework
// (https://secretspec.dev/) to the etsi-portal-tool credential model.
//
// SecretSpec separates secret *declaration* (in `secretspec.toml`, committed
// at the repo root) from secret *provisioning* (each user/CI/prod environment
// supplies values via their chosen provider: keyring, dotenv, 1Password,
// Vault, etc.). The Go SDK loads the native `libsecretspec_ffi` cdylib at
// runtime via purego (dlopen, **not** CGO), so the cgo toolchain is not
// required and the project's "no CGO" rule is honored.
//
// # Build modes
//
// The native library is resolved in this order at runtime:
//
//  1. SECRETSPEC_FFI_LIB env var (explicit path to the cdylib).
//  2. A library embedded at build time via `-tags embed_lib` (per-platform
//     cdylibs staged under lib/). The embedded lib is extracted to a
//     per-user, owner-only cache directory on first run.
//  3. A Cargo `target/` directory discovered by walking up from the working
//     directory (the development path).
//
// To produce a self-contained binary, stage the per-platform cdylib into
// `lib/` and build with `-tags embed_lib`. See ONBOARDING.md for the staging
// recipe.
//
// # Credential precedence
//
// Callers should call LoadETSI() at the point credentials are needed. It
// returns the resolved (username, password) pair, or a descriptive error if
// SecretSpec cannot resolve them. When SecretSpec is unavailable or the
// declared secrets are missing, callers fall back to the encrypted vault
// (internal/vault). Pure `ETSI_USERNAME`/`ETSI_PASSWORD` environment-variable
// reads have been removed in favor of SecretSpec; the vault remains for
// offline / no-SecretSpec use.
package secretspec

// This file holds the build-tag-independent public API surface and shared
// types. The actual SDK call lives in loader_embed_lib.go (gated to the
// `embed_lib` build tag). When the tag is absent, loader_stub.go provides a
// stub that always returns ErrNotConfigured, so the tree compiles even
// without the native cdylib staged.

import "errors"

// ErrNotConfigured is returned when SecretSpec cannot be used in the current
// build — either the `embed_lib` build tag was not set and no SECRETSPEC_FFI_LIB
// override applies, or the SDK failed to load the native library. Callers
// should treat this as "fall back to the vault".
var ErrNotConfigured = errors.New("secretspec: not configured (build without -tags embed_lib, or set SECRETSPEC_FFI_LIB)")

// ErrMissingSecret is returned when SecretSpec loaded successfully but one or
// more required ETSI secrets were not provisioned by the active provider.
var ErrMissingSecret = errors.New("secretspec: required ETSI secret not provisioned")

// Credentials is the resolved ETSI portal credential pair.
type Credentials struct {
	Username string
	Password string
}

// Profile returns the SecretSpec profile in effect for this run, or the
// empty string when SecretSpec is not active. It is safe to call at any time;
// a non-empty result indicates SecretSpec is wired up.
func Profile() string { return currentProfile() }
