package cli

import (
	"testing"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
)

func TestResolveProfilePrecedence(t *testing.T) {
	const loginName = "jan.reimes"

	t.Run("flag wins over env", func(t *testing.T) {
		t.Setenv(config.EnvProfile, "from-env")
		if got := resolveProfile(true, "from-flag"); got != "from-flag" {
			t.Errorf("got %q, want the flag value", got)
		}
	})

	t.Run("env wins over login name", func(t *testing.T) {
		t.Setenv(config.EnvProfile, "from-env")
		if got := resolveProfile(false, loginName); got != "from-env" {
			t.Errorf("got %q, want the env value", got)
		}
	})

	t.Run("login name is the fallback", func(t *testing.T) {
		t.Setenv(config.EnvProfile, "")
		if got := resolveProfile(false, loginName); got != loginName {
			t.Errorf("got %q, want %q", got, loginName)
		}
	})

	t.Run("blank env is ignored", func(t *testing.T) {
		t.Setenv(config.EnvProfile, "   ")
		if got := resolveProfile(false, loginName); got != loginName {
			t.Errorf("got %q, want %q", got, loginName)
		}
	})
}

// The resolved default must always be usable as a directory component.
func TestDefaultProfileIsLoginNameAndValid(t *testing.T) {
	if got := config.DefaultProfileName(); got != config.ProfileNameFromLogin(config.CurrentLoginName()) {
		t.Errorf("DefaultProfileName = %q, want it derived from the login name", got)
	}
	if err := config.ValidateProfile(config.DefaultProfileName()); err != nil {
		t.Errorf("default profile %q is invalid: %v", config.DefaultProfileName(), err)
	}
}
