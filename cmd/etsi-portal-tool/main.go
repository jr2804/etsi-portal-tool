// Package main — ETSI Portal Tool entry point.
package main

import (
	"fmt"
	"os"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/cli"
)

func main() {
	if err := cli.RootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
