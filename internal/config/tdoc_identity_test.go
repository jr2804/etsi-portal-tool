package config

import (
	"os"
	"strings"
	"testing"
)

// testProfile is the fixed profile name used by the identity tests (mirroring
// what -p would do at runtime — there is no implicit default profile, so
// tests that touch the filesystem must choose one explicitly).
const testProfile = "test"

// writeSettings points the config dir at a temp dir and optionally seeds
// config.json for testProfile.
func writeSettings(t *testing.T, body string) {
	t.Helper()
	t.Setenv(EnvHome, t.TempDir())
	if body != "" {
		path := SettingsPath(testProfile)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatalf("seeding %s: %v", path, err)
		}
	}
}

func TestResolveTDocIdentityFlagWins(t *testing.T) {
	writeSettings(t, `{"source":"cfg-org","contact":"cfg-person"}`)
	t.Setenv(EnvTDocSource, "env-org")
	t.Setenv(EnvTDocContact, "env-person")

	source, contact, err := ResolveTDocIdentity(testProfile, "flag-org", "flag-person")
	if err != nil {
		t.Fatalf("ResolveTDocIdentity: %v", err)
	}
	if source != "flag-org" || contact != "flag-person" {
		t.Errorf("got %q/%q, want the flag values", source, contact)
	}
}

func TestResolveTDocIdentityEnvBeatsSettings(t *testing.T) {
	writeSettings(t, `{"source":"cfg-org","contact":"cfg-person"}`)
	t.Setenv(EnvTDocSource, "env-org")
	t.Setenv(EnvTDocContact, "env-person")

	source, contact, err := ResolveTDocIdentity(testProfile, "", "")
	if err != nil {
		t.Fatalf("ResolveTDocIdentity: %v", err)
	}
	if source != "env-org" || contact != "env-person" {
		t.Errorf("got %q/%q, want the environment values", source, contact)
	}
}

func TestResolveTDocIdentitySettingsFallback(t *testing.T) {
	writeSettings(t, `{"source":"cfg-org","contact":"cfg-person"}`)
	t.Setenv(EnvTDocSource, "")
	t.Setenv(EnvTDocContact, "")

	source, contact, err := ResolveTDocIdentity(testProfile, "", "")
	if err != nil {
		t.Fatalf("ResolveTDocIdentity: %v", err)
	}
	if source != "cfg-org" || contact != "cfg-person" {
		t.Errorf("got %q/%q, want the settings values", source, contact)
	}
}

// The regression this guards: no hardcoded organisation or person may be
// attributed when nothing is configured.
func TestResolveTDocIdentityErrorsWithoutAnySource(t *testing.T) {
	writeSettings(t, "")
	t.Setenv(EnvTDocSource, "")
	t.Setenv(EnvTDocContact, "")

	source, contact, err := ResolveTDocIdentity(testProfile, "", "")
	if err == nil {
		t.Fatalf("want an error, got %q/%q", source, contact)
	}
	if !strings.Contains(err.Error(), "--source") || !strings.Contains(err.Error(), EnvTDocSource) {
		t.Errorf("error %q should name the flag and %s", err, EnvTDocSource)
	}
}

func TestResolveTDocIdentityErrorsOnlyForMissingContact(t *testing.T) {
	writeSettings(t, `{"source":"cfg-org"}`)
	t.Setenv(EnvTDocSource, "")
	t.Setenv(EnvTDocContact, "")

	_, _, err := ResolveTDocIdentity(testProfile, "", "")
	if err == nil {
		t.Fatal("want an error for the missing contact")
	}
	if !strings.Contains(err.Error(), "--contact") || !strings.Contains(err.Error(), EnvTDocContact) {
		t.Errorf("error %q should name the flag and %s", err, EnvTDocContact)
	}
}

// Whitespace-only values must not count as set (firstNonEmpty trims).
func TestResolveTDocIdentityTrimsValues(t *testing.T) {
	writeSettings(t, "")
	t.Setenv(EnvTDocSource, "  env-org  ")
	t.Setenv(EnvTDocContact, " env-person ")

	source, contact, err := ResolveTDocIdentity(testProfile, " flag-org ", "")
	if err != nil {
		t.Fatalf("ResolveTDocIdentity: %v", err)
	}
	if source != "flag-org" {
		t.Errorf("source = %q, want trimmed %q", source, "flag-org")
	}
	if contact != "env-person" {
		t.Errorf("contact = %q, want trimmed %q", contact, "env-person")
	}
}
