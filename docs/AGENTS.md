# DOX — docs/

## Purpose

User- and contributor-facing prose for the ETSI portal protocol and its
reverse-engineering. These documents explain *how the portal works* and *how
that knowledge was obtained*; the README explains *how to use the tool*.

## Ownership

| Document                      | Owns                                                              |
|-------------------------------|-------------------------------------------------------------------|
| `README.md`                   | Index of this subtree; which doc answers which question           |
| `AUTHENTICATION.md`           | EOL login flow, cookies, session verification, WAF workarounds    |
| `reverse-engineering-api.md`  | Discovery of the REST/ASPX endpoints the tool calls               |

## Local Contracts

- **Traceable claims.** Every statement about the portal (endpoint, payload
  shape, header, cookie) must be backed by live observation, the portal's own
  JS/HTML, or the Go code that implements it. Mark anything unverified as
  such — do not present guesses as fact.
- **Explain, don't instruct.** This subtree is Diátaxis *explanation*. Usage
  instructions belong in `README.md`; do not duplicate them here.
- **No secrets.** Never put real credentials, passphrases, session cookies, or
  auth tickets in a doc. Use placeholders (`<username>`, `ASPSESSIONIDxxx=...`).
- **Append, don't rewrite history.** Each document ends with a dated
  `## Changelog`. Add an entry when you change facts; keep the earlier ones.
- **Cross-link, don't copy.** Link to `README.md` for CLI usage and to
  `../internal/...` for implementation. One fact, one home.
- **Index stays current.** Adding or renaming a document means updating
  `docs/README.md` and the table above.

## Verification

- `rumdl fmt --config .config/rumdl.toml docs/` — formatting.
- Relative links must resolve (rumdl `MD057` checks this). Fixes to a moved
  file include its inbound links from `README.md`.

## When Touching This

- Portal behaviour changed → update the affected doc's tables and its
  Changelog; if the change came from code, cite the `internal/` file.
- New discovery → add it to the matching document, not a new file, unless it
  is a genuinely new subsystem (then add it to the index and this table).
