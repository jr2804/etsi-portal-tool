# Documentation

Reference material for the ETSI portal's protocol and how this tool was built
on top of it. For *how to use the tool*, see the top-level
[README](../README.md); for the contributor/agent work contract, see
[AGENTS.md](../AGENTS.md).

## Index

| Document | When to read |
|----------|--------------|
| [AUTHENTICATION.md](AUTHENTICATION.md) | Implementing or debugging login — EOL flow, cookies, WAF rate-limits, multi-portal (ETSI + 3GPP) |
| [reverse-engineering-api.md](reverse-engineering-api.md) | Discovering or extending an endpoint — REST payloads, ASPX form posts, where the original SPA bundle was dissected |

## Conventions

- All facts are dated in the document's `## Changelog` section. Older entries
  are kept for traceability.
- Code blocks use the actual URL, header name, or JSON shape — no pseudocode.
- Cookie and header names are literal, with `*` as a wildcard only where
  documented behaviour covers a whole family (e.g. `ASPSESSIONID*`).

## Contributing

See [AGENTS.md](AGENTS.md) for the local contracts (no secrets, append-only
changelog, single source of truth) and the cross-link policy with
`README.md` and `internal/`.
