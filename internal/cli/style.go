// Package cli — shared pterm styling helpers for consistent CLI output.
package cli

import (
	"os"

	"github.com/mattn/go-isatty"
	"github.com/pterm/pterm"
)

// init configures pterm for non-interactive (piped) output.
func init() {
	// Disable styling when output is piped or redirected.
	if !isatty.IsTerminal(os.Stdout.Fd()) && !isatty.IsCygwinTerminal(os.Stdout.Fd()) {
		pterm.DisableStyling()
	}
}

// Warning prints a yellow warning message.
func Warning(format string, args ...interface{}) {
	pterm.Warning.Printfln(format, args...)
}
