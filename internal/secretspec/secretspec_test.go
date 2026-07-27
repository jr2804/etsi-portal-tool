package secretspec

import (
	"errors"
	"strings"
	"testing"
)

// This file tests the stub loader (compiled when the embed_lib build tag is
// absent — the default). The stub always returns ErrNotConfigured so the tree
// compiles without the native libsecretspec_ffi cdylib staged.

// TestLoadETSIStub verifies that LoadETSI returns ErrNotConfigured when the
// embed_lib tag is not set (the default build mode).
func TestLoadETSIStub(t *testing.T) {
	creds, err := LoadETSI()
	if creds != nil {
		t.Errorf("LoadETSI returned non-nil credentials %+v, want nil", creds)
	}
	if err == nil {
		t.Fatal("LoadETSI should return an error in stub mode")
	}
	if !errors.Is(err, ErrNotConfigured) {
		t.Errorf("LoadETSI error = %v, want ErrNotConfigured", err)
	}
}

// TestProfileStub verifies that Profile returns empty string in stub mode.
func TestProfileStub(t *testing.T) {
	profile := Profile()
	if profile != "" {
		t.Errorf("Profile() = %q, want empty string in stub mode", profile)
	}
}

// TestErrNotConfiguredMessage verifies the error message is descriptive.
func TestErrNotConfiguredMessage(t *testing.T) {
	msg := ErrNotConfigured.Error()
	if msg == "" {
		t.Fatal("ErrNotConfigured has empty message")
	}
	if !strings.Contains(msg, "secretspec") {
		t.Errorf("ErrNotConfigured message %q should mention 'secretspec'", msg)
	}
}

// TestErrMissingSecretMessage verifies the error message is descriptive.
func TestErrMissingSecretMessage(t *testing.T) {
	msg := ErrMissingSecret.Error()
	if msg == "" {
		t.Fatal("ErrMissingSecret has empty message")
	}
	if !strings.Contains(msg, "secretspec") {
		t.Errorf("ErrMissingSecret message %q should mention 'secretspec'", msg)
	}
}

// TestErrorsAreDistinct verifies the two sentinel errors are not the same.
func TestErrorsAreDistinct(t *testing.T) {
	if ErrNotConfigured == ErrMissingSecret {
		t.Fatal("ErrNotConfigured and ErrMissingSecret should be distinct errors")
	}
}

// TestLoadETSIErrorWrapping verifies that LoadETSI in stub mode wraps
// ErrNotConfigured (so callers can use errors.Is to detect the mode).
func TestLoadETSIErrorWrapping(t *testing.T) {
	_, err := LoadETSI()
	if err == nil {
		t.Fatal("expected error from LoadETSI stub")
	}
	if !errors.Is(err, ErrNotConfigured) {
		t.Errorf("errors.Is(err, ErrNotConfigured) = false, err = %v", err)
	}
}

// TestCredentialsType verifies Credentials struct fields.
func TestCredentialsType(t *testing.T) {
	c := &Credentials{
		Username: "testuser",
		Password: "testpass",
	}
	if c.Username != "testuser" {
		t.Errorf("Username = %q, want %q", c.Username, "testuser")
	}
	if c.Password != "testpass" {
		t.Errorf("Password = %q, want %q", c.Password, "testpass")
	}
}
