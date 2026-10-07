package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// The dump path used to be a hardcoded /tmp path, which does not exist on
// Windows.
func TestDefaultDumpPathIsUnderOSTempDir(t *testing.T) {
	want := filepath.Join(os.TempDir(), "etsi-contribution-dump.html")
	if got := defaultDumpPath(); got != want {
		t.Errorf("defaultDumpPath() = %q, want %q", got, want)
	}
}

// Guards etsi-5n6: the committee owning the meeting must be supplied by the
// caller and resolved through portal.ResolveTC, instead of the hardcoded STQ
// TBID 275 that used to live in the dump command.
func TestDumpContribRequiresCommitteeFlag(t *testing.T) {
	f := dumpContribCmd.Flags().Lookup("tc")
	if f == nil {
		t.Fatal("flag --tc missing: the committee must not be hardcoded")
	}
	if f.DefValue != "" {
		t.Errorf("--tc default = %q, want empty (no implicit committee)", f.DefValue)
	}
	if f.Shorthand != "t" {
		t.Errorf("--tc shorthand = %q, want \"t\"", f.Shorthand)
	}
	if m := dumpContribCmd.Flags().Lookup("meeting-id"); m == nil {
		t.Fatal("flag --meeting-id missing")
	}
}
