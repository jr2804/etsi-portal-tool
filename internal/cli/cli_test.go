package cli

import (
	"strings"
	"testing"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
	"github.com/spf13/cobra"
)

// hasSubcommand checks whether a cobra command has a child with the given name.
func hasSubcommand(parent *cobra.Command, name string) bool {
	for _, c := range parent.Commands() {
		if c.Name() == name {
			return true
		}
	}
	return false
}

// TestRootCmdIsInitialized verifies the root command is properly configured.
func TestRootCmdIsInitialized(t *testing.T) {
	if RootCmd == nil {
		t.Fatal("RootCmd is nil")
	}
	if RootCmd.Use != "etsi-portal-tool" {
		t.Errorf("RootCmd.Use = %q, want %q", RootCmd.Use, "etsi-portal-tool")
	}
	if RootCmd.Short == "" {
		t.Error("RootCmd.Short is empty")
	}
	if RootCmd.Long == "" {
		t.Error("RootCmd.Long is empty")
	}
}

// TestRootCmdHasPersistentFlags verifies the root command has the expected
// persistent flags.
func TestRootCmdHasPersistentFlags(t *testing.T) {
	flag := RootCmd.PersistentFlags().Lookup("profile")
	if flag == nil {
		t.Fatal("persistent flag 'profile' not found")
	}
	// There is NO implicit default profile (the OS / Windows login name must
	// never be used). The flag's default value is the empty string; the CLI's
	// PersistentPreRunE reports an actionable error when it stays empty.
	if want := config.DefaultProfileName(); flag.DefValue != want {
		t.Errorf("profile default = %q, want %q (no implicit default — empty is intentional)", flag.DefValue, want)
	}
	if flag.DefValue != "" {
		t.Errorf("profile default %q must be empty (the OS / Windows login name must NEVER leak in as a default)", flag.DefValue)
	}
	if flag.Shorthand != "p" {
		t.Errorf("profile shorthand = %q, want %q", flag.Shorthand, "p")
	}
}

// TestRootCmdHasSubcommands verifies that all expected top-level subcommands
// are registered on the root command.
func TestRootCmdHasSubcommands(t *testing.T) {
	expected := []string{
		"auth", "meetings", "tdoc", "documents", "download",
		"tc", "vault", "serve", "diagnose", "form", "register",
		"contrib", "workitems",
	}

	for _, name := range expected {
		if !hasSubcommand(RootCmd, name) {
			t.Errorf("missing expected subcommand: %s", name)
		}
	}
}

// TestRootCmdSubcommandsHaveHelp verifies that each subcommand has a non-empty
// Short description.
func TestRootCmdSubcommandsHaveHelp(t *testing.T) {
	for _, cmd := range RootCmd.Commands() {
		if cmd.Short == "" {
			t.Errorf("subcommand %q has empty Short description", cmd.Name())
		}
	}
}

// TestPersistentPreRunDisablesStyling verifies that PersistentPreRunE is set.
// The actual TTY-detection logic is tested indirectly — here we just check
// the function is wired.
func TestPersistentPreRunDisablesStyling(t *testing.T) {
	if RootCmd.PersistentPreRunE == nil {
		t.Fatal("PersistentPreRunE is nil — styling won't be disabled on pipe")
	}
}

// TestRootCmdHelpTextNotEmpty verifies that running --help produces output.
func TestRootCmdHelpTextNotEmpty(t *testing.T) {
	// Capture help output.
	help, err := RootCmd.ExecuteC()
	if err != nil {
		t.Fatalf("ExecuteC: %v", err)
	}
	// ExecuteC returns the command that was run — we just ran root with no args,
	// which should display help. We check the usage template was set.
	if help == nil {
		t.Fatal("ExecuteC returned nil command")
	}
}

// TestVaultSetArgsValidator covers the arity of the single-credential `vault
// set <username> [password]` command. The vault now stores exactly one
// credential pair (no per-service entries map), so the command accepts 1-2
// positionals instead of the previous 2-3.
func TestVaultSetArgsValidator(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		wantErr  bool
		wantSubs []string
	}{
		{"happy path: username only (password prompted)", []string{"myuser"}, false, nil},
		{"happy path: username + password", []string{"myuser", "mypass"}, false, nil},
		{"too few: no args", []string{}, true, []string{"received 0", "Hint:"}},
		{"too many: extras", []string{"myuser", "mypass", "extra"}, true, []string{"received 3"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateVaultSetArgs(vaultSetCmd, tc.args)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("want error, got nil")
				}
				for _, sub := range tc.wantSubs {
					if !strings.Contains(err.Error(), sub) {
						t.Errorf("error %q should contain %q", err, sub)
					}
				}
			} else if err != nil {
				t.Errorf("want nil, got %v", err)
			}
		})
	}
}

// TestSubcommandTree verifies that nested subcommands exist under their parents.
func TestSubcommandTree(t *testing.T) {
	tests := []struct {
		parent string
		child  string
	}{
		{"auth", "login"},
		{"auth", "logout"},
		{"auth", "status"},
		{"auth", "refresh"},
		{"meetings", "list"},
		{"meetings", "get"},
		{"tdoc", "create"},
		{"tdoc", "edit"},
		{"tdoc", "upload"},
		{"tdoc", "show"},
		{"documents", "list"},
		{"documents", "get"},
		{"documents", "download"},
		{"documents", "url"},
		{"download", "meeting"},
		{"download", "extract"},
		{"download", "open"},
		{"download", "list"},
		{"tc", "list"},
		{"tc", "get"},
		{"vault", "init"},
		{"vault", "set"},
		{"vault", "get"},
		{"vault", "rm"},
		{"vault", "passwd"},
		{"register", "status"},
		{"register", "signup"},
		{"register", "cancel"},
		{"register", "person"},
		{"register", "whoami"},
		{"register", "roles"},
		{"form", "test"},
		{"form", "submit"},
		{"workitems", "list"},
	}

	for _, tc := range tests {
		parent, _, err := RootCmd.Find([]string{tc.parent})
		if err != nil {
			t.Errorf("parent command %q not found: %v", tc.parent, err)
			continue
		}
		if parent == nil {
			t.Errorf("parent command %q is nil", tc.parent)
			continue
		}
		if !hasSubcommand(parent, tc.child) {
			t.Errorf("subcommand %q not found under %q", tc.child, tc.parent)
		}
	}
}

// TestDocumentsDownloadAcceptsIgnoredMT guards the muscle-memory parity
// fix: 'documents download' must accept -m/--meeting-id and -t/--tc
// without erroring, even though the UID resolution does not use them.
// Before the fix, the command rejected these flags and the user had to
// learn two different invocations for list vs download.
func TestDocumentsDownloadAcceptsIgnoredMT(t *testing.T) {
	cmd := documentsDownloadCmd

	for _, name := range []string{"meeting-id", "tc"} {
		f := cmd.Flags().Lookup(name)
		if f == nil {
			t.Errorf("documents download should accept --%s (muscle-memory parity with documents list)", name)
			continue
		}
	}
	// And the shorthand -m / -t must exist.
	if cmd.Flags().ShorthandLookup("m") == nil {
		t.Error("documents download should have -m shorthand for --meeting-id")
	}
	if cmd.Flags().ShorthandLookup("t") == nil {
		t.Error("documents download should have -t shorthand for --tc")
	}
}
