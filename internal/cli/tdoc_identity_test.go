package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
)

// writeSettings points the config dir at a temp dir and optionally seeds
// config.json. It also sets activeProfile to a fixed test name (mirroring
// what -p would do at runtime — there is no implicit default profile
// anymore, so tests that touch the filesystem must set one explicitly).
func writeSettings(t *testing.T, body string) {
	t.Helper()
	t.Setenv(config.EnvHome, t.TempDir())
	activeProfile = "test"
	if body != "" {
		path := config.SettingsPath(activeProfile)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatalf("seeding %s: %v", path, err)
		}
	}
}

func TestResolveTDocIdentityFlagWins(t *testing.T) {
	writeSettings(t, `{"source":"cfg-org","contact":"cfg-person"}`)
	t.Setenv(envTDocSource, "env-org")
	t.Setenv(envTDocContact, "env-person")

	source, contact, err := resolveTDocIdentity("flag-org", "flag-person")
	if err != nil {
		t.Fatalf("resolveTDocIdentity: %v", err)
	}
	if source != "flag-org" || contact != "flag-person" {
		t.Errorf("got %q/%q, want the flag values", source, contact)
	}
}

func TestResolveTDocIdentityEnvBeatsSettings(t *testing.T) {
	writeSettings(t, `{"source":"cfg-org","contact":"cfg-person"}`)
	t.Setenv(envTDocSource, "env-org")
	t.Setenv(envTDocContact, "env-person")

	source, contact, err := resolveTDocIdentity("", "")
	if err != nil {
		t.Fatalf("resolveTDocIdentity: %v", err)
	}
	if source != "env-org" || contact != "env-person" {
		t.Errorf("got %q/%q, want the environment values", source, contact)
	}
}

func TestResolveTDocIdentitySettingsFallback(t *testing.T) {
	writeSettings(t, `{"source":"cfg-org","contact":"cfg-person"}`)
	t.Setenv(envTDocSource, "")
	t.Setenv(envTDocContact, "")

	source, contact, err := resolveTDocIdentity("", "")
	if err != nil {
		t.Fatalf("resolveTDocIdentity: %v", err)
	}
	if source != "cfg-org" || contact != "cfg-person" {
		t.Errorf("got %q/%q, want the settings values", source, contact)
	}
}

// The regression this guards: no hardcoded organisation or person may be
// attributed when nothing is configured.
func TestResolveTDocIdentityErrorsWithoutAnySource(t *testing.T) {
	writeSettings(t, "")
	t.Setenv(envTDocSource, "")
	t.Setenv(envTDocContact, "")

	source, contact, err := resolveTDocIdentity("", "")
	if err == nil {
		t.Fatalf("want an error, got %q/%q", source, contact)
	}
	if !strings.Contains(err.Error(), "--source") || !strings.Contains(err.Error(), envTDocSource) {
		t.Errorf("error %q should name the flag and %s", err, envTDocSource)
	}
}

func TestResolveTDocIdentityErrorsOnlyForMissingContact(t *testing.T) {
	writeSettings(t, `{"source":"cfg-org"}`)
	t.Setenv(envTDocSource, "")
	t.Setenv(envTDocContact, "")

	_, _, err := resolveTDocIdentity("", "")
	if err == nil {
		t.Fatal("want an error for the missing contact")
	}
	if !strings.Contains(err.Error(), "--contact") || !strings.Contains(err.Error(), envTDocContact) {
		t.Errorf("error %q should name the flag and %s", err, envTDocContact)
	}
}

// Guards against the removed hardcoded defaults coming back through the flags.
func TestTDocCreateFlagsHaveNoPersonalDefaults(t *testing.T) {
	for _, name := range []string{"source", "contact"} {
		f := tdocCreateCmd.Flags().Lookup(name)
		if f == nil {
			t.Fatalf("flag --%s missing", name)
		}
		if f.DefValue != "" {
			t.Errorf("--%s default = %q, want empty", name, f.DefValue)
		}
	}
	t.Setenv(config.EnvHome, "")
	t.Setenv("XDG_CONFIG_HOME", "")
	activeProfile = "test"
	if path := config.SettingsPath(activeProfile); !strings.HasSuffix(path, filepath.Join(".config", config.DirName, activeProfile, config.SettingsFile)) {
		t.Errorf("SettingsPath = %q, want it under ~/.config/%s/%s", path, config.DirName, activeProfile)
	}
}
