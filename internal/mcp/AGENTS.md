# DOX — internal/mcp

## Purpose

Minimal MCP (Model Context Protocol) server over stdio, exposing the portal
client to AI agents. Newline-delimited JSON-RPC 2.0, zero external
dependencies — deliberately hand-rolled per the repo's low-dep policy.

## Ownership

| Responsibility                     | Owned by      |
|------------------------------------|---------------|
| JSON-RPC framing + method dispatch | `server.go`   |
| Tool registry + schema helpers     | `tools.go`    |

## Local Contracts

- **Protocol surface:** `initialize`, `ping`, `tools/list`, `tools/call`
  only. `notifications/initialized` is tracked and gates `tools/call`
  (error -32002 before init). No resources/prompts support — add only if a
  real client need appears.
- **Version negotiation:** echo the client's requested protocolVersion when
  listed in `protocolVersions`, else `defaultProtocolVersion`.
- **Tool errors are results, not RPC errors:** handler failures return
  `isError: true` tool results; JSON-RPC errors are reserved for protocol
  misuse (-32700/-32601/-32602).
- **No secretspec/vault imports here.** Client construction and session
  handling are injected via `Deps` from `internal/cli` (`newPortalClient`,
  `ensureSession`); TDoc identity resolution is likewise injected
  (`ResolveIdentity`, backed by `config.ResolveTDocIdentity` with the active
  profile) to avoid an import cycle and keep this package pure.
- **Tools are thin wrappers over `internal/portal`.** Do not duplicate CLI
  flag logic; call the portal service methods directly. Each tool call gets
  a fresh client (cached session on disk makes this cheap). Mutating tools
  state "Mutating" in their description; TDoc mutations rely on the
  service-layer write-permission gate — its error flows to the agent
  instead of a tool-side pre-check.
- **Public vs authenticated:** portal endpoints that need no login (meetings,
  committees, TDoc list/resolve) must pass `auth=false` to `withClient`.
- **Deliberately not exposed as tools** (surface-alignment deviations, see
  `.agents/POLICIES.md`): bulk/local-filesystem operations (`download
  meeting|extract|open|list`), vault and auth-session lifecycle (`vault *`,
  `auth login|logout|refresh`) and debug/admin commands (`form test|submit`,
  `contrib`, `diagnose`). Agents can run those through the CLI when needed;
  wrapping local-FS or interactive flows adds no typed value here.
- **stdout is protocol-only.** Never print to stdout; logs go to stderr.

## When Touching This

- New tool: add to `Tools()` in `tools.go` with an `obj(...)` schema; follow
  the `parseArgs(raw, &a)` + `marshal(v)` pattern. Add a server test — use
  the `stubDeps` harness in `tools_test.go` (path-routed stub portal with
  canned endpoints, client/session counters) and register the tool in
  `knownTools` + the auth-gating tables.
- Tool schemas: required fields are hoisted into the schema-level `required`
  array by `obj()`; never leave a `required` key inside a property.
  `TestToolRegistryShape` enforces this generically for every tool.
