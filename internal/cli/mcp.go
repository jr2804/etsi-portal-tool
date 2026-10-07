// Package cli — mcp command (MCP server over stdio for agents).
package cli

import (
	"fmt"
	"os"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/mcp"
	"github.com/spf13/cobra"
)

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Run as an MCP server over stdio (for AI agents)",
	Long: `Run etsi-portal-tool as a Model Context Protocol (MCP) server.

Speaks newline-delimited JSON-RPC 2.0 on stdin/stdout (the MCP stdio
transport). Exposes the portal operations (committees, meetings, TDocs,
registration, session status) as typed MCP tools so AI agents can call them
directly instead of shelling out to the CLI.

Credentials/sessions follow the same rules as the CLI: cached session at
~/.config/etsi-portal-tool/<profile>/session.json, auto-login via SecretSpec or the encrypted
vault for tools that require authentication. All logging goes to stderr;
stdout carries only protocol traffic (do not attach a TUI).

Register with an MCP client, e.g. Hermes:

  hermes mcp add etsi-portal-tool --command <path-to-binary> --args mcp`,
	RunE: func(cmd *cobra.Command, args []string) error {
		tools := mcp.Tools(mcp.Deps{
			NewClient:     newPortalClient,
			EnsureSession: ensureSession,
			ResolveIdentity: func(source, contact string) (string, string, error) {
				return config.ResolveTDocIdentity(activeProfile, source, contact)
			},
			CacheRoot: config.CacheRoot,
		})
		if err := mcp.Serve(os.Stdin, os.Stdout, tools); err != nil {
			return fmt.Errorf("mcp server: %w", err)
		}
		return nil
	},
}

func init() {
	RootCmd.AddCommand(mcpCmd)
}
