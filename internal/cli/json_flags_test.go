package cli

import (
	"testing"

	"github.com/spf13/cobra"
)

// commandByPath walks the command tree, e.g. ("meetings", "list").
func commandByPath(t *testing.T, path ...string) *cobra.Command {
	t.Helper()
	cmd := RootCmd
	for _, name := range path {
		var next *cobra.Command
		for _, sub := range cmd.Commands() {
			if sub.Name() == name {
				next = sub
				break
			}
		}
		if next == nil {
			t.Fatalf("command %v not found (missing %q under %q)", path, name, cmd.Name())
		}
		cmd = next
	}
	return cmd
}

// Every command that reports data must answer --json, so a caller never has to
// parse a table. This is a class-level guard: the report workflow has already been
// bitten twice by one command having the flag and its sibling not (documents get
// vs tdoc show, workitems list vs documents list).
func TestReadCommandsSupportJSON(t *testing.T) {
	paths := [][]string{
		{"meetings", "list"},
		{"meetings", "get"},
		{"documents", "list"},
		{"documents", "get"},
		{"documents", "url"},
		{"workitems", "list"},
		{"workitems", "show"},
		{"tdoc", "show"},
		{"register", "status"},
		{"register", "person"},
		{"register", "roles"},
		{"register", "permissions"},
	}
	for _, path := range paths {
		cmd := commandByPath(t, path...)
		if cmd.Flags().Lookup("json") == nil {
			t.Errorf("%s: --json missing (read commands must be scriptable)", cmd.CommandPath())
		}
	}
}
