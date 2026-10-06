package cli

import (
	"testing"
)

// Guards against the removed hardcoded defaults coming back through the flags.
// Identity resolution itself lives in config.ResolveTDocIdentity (covered by
// internal/config/tdoc_identity_test.go).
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
}
