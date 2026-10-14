// Package version — single source of truth for the tool's release version.
package version

// Version is the current release version (CalVer YYYY.M.N, no "v" prefix).
// Bumped exclusively by the release task (`mise run release`); do not edit
// by hand. Consumed by the CLI (--version flag) and the MCP serverInfo.
const Version = "2026.10.26"
