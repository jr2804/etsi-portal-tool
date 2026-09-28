package cli

import (
	"testing"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
)

func TestResolveProfilePrecedence(t *testing.T) {
	// Stub activeProfile via the package var. resolveProfile reads it when
	// the flag has changed, so set it directly to simulate the cobra binding
	// having populated the value from the -p/--profile flag.
	setProfile := func(s string) { activeProfile = s }

	t.Run("flag wins over env", func(t *testing.T) {
		setProfile("from-flag")
		t.Setenv(config.EnvProfile, "from-env")
		if got := resolveProfile(true); got != "from-flag" {
			t.Errorf("got %q, want the flag value", got)
		}
	})

	t.Run("env wins when flag not set", func(t *testing.T) {
		setProfile("")
		t.Setenv(config.EnvProfile, "from-env")
		if got := resolveProfile(false); got != "from-env" {
			t.Errorf("got %q, want the env value", got)
		}
	})

	t.Run("neither flag nor env yields empty (no implicit default)", func(t *testing.T) {
		setProfile("")
		t.Setenv(config.EnvProfile, "")
		if got := resolveProfile(false); got != "" {
			t.Errorf("got %q, want empty (the OS / Windows login name must NEVER be used as an implicit profile default)", got)
		}
	})

	t.Run("blank env is treated as unset", func(t *testing.T) {
		setProfile("")
		t.Setenv(config.EnvProfile, "   ")
		if got := resolveProfile(false); got != "" {
			t.Errorf("got %q, want empty (blank env must not be treated as a value)", got)
		}
	})
}

// The default-profile hook must be empty: there is no implicit default. The
// CLI's PersistentPreRunE reports an actionable error when this stays empty.
func TestDefaultProfileNameIsEmpty(t *testing.T) {
	if got := config.DefaultProfileName(); got != "" {
		t.Errorf("DefaultProfileName = %q, want \"\" (no implicit default — the OS login name must never leak in)", got)
	}
}
