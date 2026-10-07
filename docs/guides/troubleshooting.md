---
title: Troubleshooting
---

## Troubleshooting

A symptom → cause → fix table. For deeper auth flow details, see
[Authentication internals](../architecture/authentication-internals.md).

### Login and credentials

| Symptom | Likely cause | Fix |
|---------|--------------|-----|
| `opening vault: <err>` and the prompt cycles | Wrong master passphrase | Re-run and type the passphrase you used at `vault init` |
| `SecretSpec: <details> (falling back to vault)` on stderr | SecretSpec is configured but a required secret is missing | Either provision the secret through your provider, or set `ETSI_PORTAL_TOOL_VAULT_PASSPHRASE` to ensure the vault fallback succeeds |
| `opening vault (set ETSI_PORTAL_TOOL_VAULT_PASSPHRASE or use --browser/--cookies): ...` | No cached session and the vault master passphrase is not available non-interactively | For a headless / agent run, set `ETSI_PORTAL_TOOL_VAULT_PASSPHRASE`; for a one-off behind a WAF, use `auth login --browser` or `--cookies` |
| `Failed` from `LoginEOL.ashx` on a correct password | IP rate-limited (1–2 attempts, then a 5–15 minute block) | Reuse the cached session; from a different network use `--browser` or `--cookies` |
| `auth status` says the session is no longer authenticated | Portal session expired | `auth login --vault` (or `auth refresh` to reuse the same credential source) |
| `etsi-portal-tool diagnose` reports cookies but `auth status` says unauthenticated | Stale cookie jar (e.g. an old `.ASPXAUTH` mixed with a fresh session) | `auth logout` then `auth login --vault` to clear and rebuild |
| Every `auth login` re-prompts even though the master passphrase is in `ETSI_PORTAL_TOOL_VAULT_PASSPHRASE` | Profile mismatch — the env var is set but the wrong profile is selected | Check `ETSI_PORTAL_TOOL_PROFILE` and `-p` align; the vault lives at `~/.config/etsi-portal-tool/<profile>/vault.enc` |
| The `vault set` prompt asks for the same secret twice but the labels differ | The two prompts are intentionally distinct (ETSI account password vs vault master passphrase) | Read the label: "ETSI account password:" → portal password; "Vault master passphrase:" → key for the vault file |

### TDoc and registration

| Symptom | Likely cause | Fix |
|---------|--------------|-----|
| `tdoc create` errors with "source" or "contact" missing | None of `--source`/`--contact`, `ETSI_SOURCE`/`ETSI_CONTACT`, or `config.json` provided them | Set one of the three; the tool refuses to attribute silently. See the [Working with TDocs guide](tdocs.md) |
| `tdoc create` or `tdoc edit` returns an HTTP error from the portal submission | The portal rejected the form — most often insufficient write permission for the meeting, or an invalid `--for` value | Check `register permissions <meeting-id>` for advisory permissions; ensure `--for` is one of `rbForDecision` / `rbForDiscussion` / `rbForInformation` |
| `tdoc upload` returns an HTTP error | The portal rejected the upload; often a wrong meeting scope or missing file | Verify the file path exists, the contribution id is yours, and `register permissions <meeting-id>` reports the right capability |
| `tdoc upload` reports "cannot determine TBID for contribution N" | The contribution's form has no `hidddlCommitte` field (corrupt or non-standard entry) | Re-open the TDoc in the portal UI; if it looks broken there, file a bug |
| `register signup` reports the meeting is full or not open for registration | The portal's registration window has not opened, or the meeting is at capacity | Wait for the window to open; there is no client-side workaround for capacity |
| `register permissions` returns an empty list | The portal does not report per-item permissions for this account; or the meeting has no per-item workflow | Treat the empty list as "no portal-side check applies"; the actual write attempt is still validated on submit |

### Downloads

| Symptom | Likely cause | Fix |
|---------|--------------|-----|
| `download meeting` re-downloads everything | `--overwrite` was passed, or `-o` points to a different directory and the cache hits don't apply | Drop `--overwrite` for the standard "skip what we have" behaviour; remember `-o` is a one-off copy, not the cache |
| `download meeting` writes nothing to a target directory but the cache has files | The `-o` semantics: cache is left untouched, the target is checked separately | Re-run with `--overwrite` to force the copy, or copy from the cache directly with `rsync` / `cp` |
| A ZIP file is left next to the extracted folder | You passed `--no-extract` (or the archive contains a nested archive the one-level extraction kept as a file) | Run `download extract <zip>` to get a one-level extraction; for nested archives, extract manually |
| A Reserved TDoc is missing from the output and there is no error | Reserved entries have no payload — by design the bulk path skips them | See the [Downloads guide](downloads.md); this is not a failure |
| `documents download 339450` errors with "no document found" | The numeric ID is not yours, or the document is private to another committee | Use the display UID form (e.g. `STQ(26)082030`) for the search path; or look the contribution up with `tdoc show` |
| `download open` reports "cannot open <path>: ..." | The file or folder does not exist | Pass a real path; the tool does not search the cache for you |

### MCP server

| Symptom | Likely cause | Fix |
|---------|--------------|-----|
| The MCP client logs "no tools" or "no such tool" | The binary did not start, or the JSON-RPC handshake failed | Run `echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}' \| etsi-portal-tool mcp` manually and inspect the response |
| Tool calls return `isError: true` with "no credentials" | The cached session is gone, and SecretSpec/vault could not be reached from the agent's environment | Add `ETSI_PORTAL_TOOL_VAULT_PASSPHRASE` and `ETSI_PORTAL_TOOL_PROFILE` to the agent's `mise.local.toml`; restart the agent so it picks up the env |
| `etsi_tdoc_create` returns an HTTP error from the portal | Same as the CLI case — the portal rejected the form | See the TDoc and registration section above |
| A tool that should not need login (e.g. `etsi_meetings_list`) errors with "creating portal client" | The portal client construction failed; often a bad config dir | Check `~/.config/etsi-portal-tool/<profile>/` is writable; the `ETSIPORTALTOOL_HOME` env var is correctly spelled |

### When in doubt

`etsi-portal-tool diagnose` prints a full report: profile in use, vault
state, cached session age, `IsLoggedIn` probe, network reachability.
Run it before opening an issue.

For one-off errors, the strict message format is `context: <details>`,
e.g. `opening vault: <err>` or `downloading meeting docs: <err>`.
The context is the file or operation that failed; the details are
what the underlying Go or HTTP layer reported.
