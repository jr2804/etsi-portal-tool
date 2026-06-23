// Package cli — shared pterm styling helpers for consistent CLI output.
package cli

import (
	"os"
	"time"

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

// Style helpers — consistent look across all commands.

// Section prints a styled section header.
func Section(title string) {
	pterm.DefaultSection.Println(title)
}

// Header prints a styled header with a decorative line.
func Header(title string) {
	pterm.DefaultHeader.WithFullWidth().Println(title)
}

// Success prints a green checkmark message.
func Success(format string, args ...interface{}) {
	pterm.Success.Printfln(format, args...)
}

// Warning prints a yellow warning message.
func Warning(format string, args ...interface{}) {
	pterm.Warning.Printfln(format, args...)
}

// Error prints a red error message.
func Error(format string, args ...interface{}) {
	pterm.Error.Printfln(format, args...)
}

// Info prints a blue info message.
func Info(format string, args ...interface{}) {
	pterm.Info.Printfln(format, args...)
}

// Description prints a styled description line.
func Description(text string) {
	pterm.DefaultParagraph.Println(text)
}

// BulletList prints a bulleted list.
func BulletList(items []string) {
	list := pterm.DefaultBulletList.WithItems(ptermToBullets(items))
	list.Render()
}

func ptermToBullets(items []string) []pterm.BulletListItem {
	bullets := make([]pterm.BulletListItem, len(items))
	for i, item := range items {
		bullets[i] = pterm.BulletListItem{Text: item}
	}
	return bullets
}

// Table prints a styled table with headers and rows.
func Table(headers []string, rows [][]string) {
	data := pterm.TableData{headers}
	data = append(data, rows...)
	pterm.DefaultTable.WithHasHeader().WithBoxed().WithData(data).Render()
}

// KeyValue prints a styled key-value pair.
func KeyValue(key, value string) {
	pterm.Println(pterm.LightCyan(key) + ": " + pterm.White(value))
}

// Spinner creates and starts a spinner with the given text.
// Returns the spinner so the caller can call .Success() or .Fail().
func Spinner(text string) *pterm.SpinnerPrinter {
	s, _ := pterm.DefaultSpinner.WithRemoveWhenDone(false).Start(text)
	return s
}

// ProgressBar creates a progress bar for batch operations.
func ProgressBar(total int, title string) *pterm.ProgressbarPrinter {
	pb, _ := pterm.DefaultProgressbar.
		WithTotal(total).
		WithTitle(title).
		WithRemoveWhenDone(false).
		Start()
	return pb
}

// IncrementBar advances a progress bar by one step.
func IncrementBar(pb *pterm.ProgressbarPrinter) {
	pb.Increment()
	// Small delay to let the bar render — only when terminal is interactive.
	if isatty.IsTerminal(os.Stdout.Fd()) || isatty.IsCygwinTerminal(os.Stdout.Fd()) {
		time.Sleep(15 * time.Millisecond)
	}
}

// AddToBar adds n steps to a progress bar total.
func AddToBar(pb *pterm.ProgressbarPrinter, n int) {
	pb.Add(n)
}

// StopBar stops a progress bar.
func StopBar(pb *pterm.ProgressbarPrinter) {
	pb.Stop()
}
