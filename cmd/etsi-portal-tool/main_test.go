package main

import (
	"bytes"
	"strings"
	"testing"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/cli"
)

// TestMainHelpSmoke verifies the binary's entry point (main() → cli.RootCmd)
// is wired correctly: running `--help` must succeed and render the program
// name. This exercises the exact command main() executes, without touching the
// network or calling os.Exit.
func TestMainHelpSmoke(t *testing.T) {
	var out bytes.Buffer
	cli.RootCmd.SetOut(&out)
	cli.RootCmd.SetErr(&out)
	cli.RootCmd.SetArgs([]string{"--help"})

	if err := cli.RootCmd.Execute(); err != nil {
		t.Fatalf("RootCmd.Execute(--help) returned error: %v", err)
	}

	if got := out.String(); !strings.Contains(got, "etsi-portal-tool") {
		t.Errorf("--help output did not contain program name; got:\n%s", got)
	}
}

// TestMainUnknownCommandFails verifies that dispatching an unknown subcommand
// surfaces a non-nil error (cobra's unknown-command path), confirming the
// command tree is wired for real dispatch and not silently swallowed.
func TestMainUnknownCommandFails(t *testing.T) {
	var out bytes.Buffer
	cli.RootCmd.SetOut(&out)
	cli.RootCmd.SetErr(&out)
	cli.RootCmd.SetArgs([]string{"definitely-not-a-real-subcommand"})

	if err := cli.RootCmd.Execute(); err == nil {
		t.Error("Execute with unknown subcommand returned nil error, want error")
	}
}
