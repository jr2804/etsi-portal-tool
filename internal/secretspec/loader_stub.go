// Package secretspec — stub loader.
//
// This file is compiled when the `embed_lib` build tag is NOT set (the
// default). It keeps the tree buildable without the native libsecretspec_ffi
// cdylib staged under lib/. Callers receive ErrNotConfigured and should fall
// back to the encrypted vault.

//go:build !embed_lib

package secretspec

import "fmt"

func currentProfile() string { return "" }

// LoadETSI resolves the ETSI portal credentials via SecretSpec. When the
// `embed_lib` build tag is absent (the default build), it always returns
// ErrNotConfigured. Build with `-tags embed_lib` (and stage libsecretspec_ffi
// under lib/) to enable real resolution.
func LoadETSI() (*Credentials, error) {
	return nil, fmt.Errorf("%w (build with -tags embed_lib and stage libsecretspec_ffi under lib/)", ErrNotConfigured)
}
