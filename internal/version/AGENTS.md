# DOX — internal/version

## Purpose

Single source of truth for the release version string. One constant,
nothing else.

## Local Contracts

- **Bumped only by `mise run release`** (sed on the const line, then a
  `chore(release): vYYYY.M.N` commit + annotated tag, CalVer). Never edit by hand;
  never wire it to ldflags — the release task keeps it in-tree so any
  checkout reports its own version.
- Consumers: `internal/cli/root.go` (cobra `--version`) and
  `internal/mcp/server.go` (`initialize.serverInfo`). Do not duplicate the
  constant elsewhere.
