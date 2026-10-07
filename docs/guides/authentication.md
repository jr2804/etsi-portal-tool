---
title: Authentication and profiles
---

## Authentication and profiles

Everything in the tool starts with a session. The session is cached on
disk, so an interactive user only logs in once; an agent stays logged
in for days until the portal's session expires.

### The two secrets

Authentication involves two different secrets and they are easy to mix up:

| Secret | Where it lives | What it unlocks |
|--------|----------------|-----------------|
| **ETSI account password** | Inside the encrypted vault (or SecretSpec) | The portal — `LoginEOL.ashx` |
| **Vault master passphrase** | Your head, or `ETSI_PORTAL_TOOL_VAULT_PASSPHRASE` env var | The vault file on disk |

The CLI prints prompt labels that name which secret is being asked for;
never paste one into the other's prompt.

### Where credentials come from

`auth login` (default mode) resolves the username/password pair in this
order:

1. **SecretSpec** — declared in `secretspec.toml`, provisioned by your
   chosen provider (keyring, dotenv, 1Password, Vault, ...) via
   `SECRETSPEC_PROVIDER` / `SECRETSPEC_PROFILE`. Compiled in only when
   building with `-tags embed_lib` **and** the native
   `libsecretspec_ffi` cdylib is staged under `lib/`.
2. **Encrypted vault** —
   `~/.config/etsi-portal-tool/<profile>/vault.enc`, encrypted with
   Argon2id + AES-256-GCM. This is the credential source available in
   the standard pre-built binary.

`ETSI_USERNAME` and `ETSI_PASSWORD` are **not** read from the
environment by the tool. The only *credential* environment variables it reads are
`ETSI_PORTAL_TOOL_VAULT_PASSPHRASE` (the vault master passphrase) and the
`SECRETSPEC_*` pair; everything else is tool configuration
(`ETSI_PORTAL_TOOL_PROFILE`, `ETSI_PORTAL_TOOL_HOME`) or your TDoc identity
(`ETSI_SOURCE`, `ETSI_CONTACT`) — see the
[configuration reference](../reference/configuration.md#environment-variables).

!!! note "SecretSpec is inert in released binaries"
    The pre-built binary on the forge release page is **not** built with
    the `embed_lib` tag, so the SecretSpec path always fails. The
    misconfiguration warning below then fires and the login falls back
    to the vault. SecretSpec only takes over when you build the binary
    yourself with the secret FFI library present.

#### What a misconfiguration looks like

If SecretSpec is wired up but a required secret is missing, the CLI
prints a warning on stderr and falls back to the vault:

```text
SecretSpec: <details> (falling back to vault)
```

This is by design — a misconfigured declaration should not block a
login that the vault can still serve. Verify the credential source you
actually used with `auth status` after a fresh login.

### Configuration directory

Everything per-user lives under `~/.config/etsi-portal-tool/` on every
platform (Windows included — no `%AppData%` dig), in one directory per
profile:

```text
~/.config/etsi-portal-tool/
├── mywork/             # the profile you chose (required; no implicit default)
│   ├── vault.enc        # encrypted credentials (Argon2id + AES-256-GCM)
│   ├── session.json     # cached login session
│   └── config.json      # optional non-secret settings
└── acct2/               # another profile, fully isolated
    └── ...
```

- Set `ETSI_PORTAL_TOOL_HOME` to relocate the whole tree.
- Set `XDG_CONFIG_HOME` to follow the XDG convention.
- The cache (downloaded documents) lives under `~/.cache/etsi-portal-tool/`
  on every platform — see the [Downloads guide](downloads.md).

### Profiles

A profile is a complete, isolated identity: its own vault, cached
session and settings. Use one per account so two logins coexist without
logging out.

| Priority | Source |
|----------|--------|
| 1 | `-p, --profile <name>` |
| 2 | `ETSI_PORTAL_TOOL_PROFILE` environment variable |

Names are limited to letters, digits, `.`, `_` and `-`, starting with a
letter or digit (the profile name becomes a directory component, so
separators and `..` are rejected before anything touches disk).

```bash
# Account 1 — profile "mywork"
etsi-portal-tool -p mywork vault init
etsi-portal-tool -p mywork vault set <your-username>
etsi-portal-tool -p mywork auth login --vault

# Account 2 — separate vault and session, same binary
etsi-portal-tool -p acct2 vault init
etsi-portal-tool -p acct2 vault set <other-username>
etsi-portal-tool -p acct2 auth login --vault

etsi-portal-tool -p acct2 meetings list --tc STQ -r   # as bob
etsi-portal-tool -p mywork meetings list --tc STQ -r   # as alice
```

### Settings file

`config.json` holds non-secret per-profile defaults. Currently the TDoc
source organisation and main contact, which have **no built-in default**:

```json title="~/.config/etsi-portal-tool/<profile>/config.json"
{ "source": "<your-org>", "contact": "<your-name>" }
```

`tdoc create` resolves each in order: the `--source`/`--contact` flag,
then `ETSI_SOURCE`/`ETSI_CONTACT`, then `config.json`. If none is set
the command errors out rather than attributing the contribution to
someone else.

### Login modes

Pick exactly one mode per `auth login` call. (The CLI's default mode
also exists — it's the "use whatever resolves first" mode that tries
SecretSpec then the vault; pass `--vault`, `--cookies`, or `--browser`
to force a specific path.)

| Mode | Flag | Use when |
|------|------|----------|
| Vault | `--vault` | Read credentials from the encrypted vault |
| Cookies | `--cookies "<header>"` | Your network's WAF blocks programmatic login — paste a `Cookie:` header from a working browser session |
| Browser | `--browser` | Same problem, automated: launches Camoufox (anti-detect Firefox) to log in and harvest all cookies, including HttpOnly |

Add `--verify` to probe `IsLoggedIn` after authenticating.

```bash
etsi-portal-tool -p mywork auth login --vault --verify
etsi-portal-tool -p mywork auth login --cookies "GItbid=275; ASPSESSIONID...=...; .ASPXAUTH=..."
etsi-portal-tool -p mywork auth login --browser
```

The Camoufox path is interactive — your username and password are typed
into the browser and never stored on disk by this tool. The
anti-detect fingerprint (HTTP/2 settings, TLS ClientHello) is what lets
the login succeed on corporate networks that block Go's default
`crypto/tls`.

### Managing the vault

The vault stores exactly one ETSI credential pair (username + password)
— there are no per-service entries. Use the secret the tool prompts
for:

```bash
etsi-portal-tool -p mywork vault init            # create vault.enc; prompts for the master passphrase twice
etsi-portal-tool -p mywork vault set <username>  # prompts for the ETSI account password, then the master passphrase
etsi-portal-tool -p mywork vault get             # show the stored username (--show-password to reveal)
etsi-portal-tool -p mywork vault rm              # remove the stored credential pair
etsi-portal-tool -p mywork vault passwd          # change the master passphrase
```

For headless or agent use, set the master passphrase in the environment
so nothing prompts:

```bash
export ETSI_PORTAL_TOOL_VAULT_PASSPHRASE="your-master-passphrase"
etsi-portal-tool -p mywork auth login --vault
```

!!! note "The variable was renamed (`ETSI_VAULT_PASSPHRASE`)"
    The vault passphrase used to sit outside the tool's namespace. The old name
    still works for one release and prints a deprecation warning on stderr; after
    that it is ignored — move it now (mise config, shell profile, CI secret).

### Headless / agent auto-login

The recommended agent setup keeps the master passphrase in a
gitignored `mise.local.toml` and uses `mise exec` to launch the binary.
`mise` re-reads the file per invocation, so a long-running agent picks
up a passphrase change without a restart:

```toml title="mise.local.toml (gitignored)"
[env]
ETSI_PORTAL_TOOL_VAULT_PASSPHRASE = "your-master-passphrase"
# Plus, for TDoc write operations:
ETSI_SOURCE = "<your-org>"
ETSI_CONTACT = "<your-name>"
```

```bash
mise exec -- etsi-portal-tool -p agent meetings list --tc STQ -r
```

Caveats:

- `mise env` prints env values in the clear; the file is gitignored for
  a reason.
- If a profile is not pinned, set `ETSI_PORTAL_TOOL_PROFILE=agent` in
  the same `[env]` block so the agent never has to remember it.
- Combine with the agent / MCP wiring described in the
  [MCP integration guide](mcp.md).

### Session management

- Session is cached at
  `~/.config/etsi-portal-tool/<profile>/session.json` and reused by
  every later command.
- Session expires after some hours; re-run `auth login` (or
  `auth refresh` to reuse the same credential source) to restore it.
- `etsi-portal-tool auth status` reports whether the cached session is
  still valid.
- The portal rate-limits EOL logins per source IP — log in once, prefer
  `auth status` over `auth refresh`.

### Web GUI

```bash
export ETSI_PORTAL_TOOL_VAULT_PASSPHRASE="your-master-passphrase"   # so the server can read the vault
etsi-portal-tool serve                                  # http://127.0.0.1:8080
```

The server reuses the cached session if there is one; otherwise the
`/login` form prompts for the vault service name. The site is a PWA:
install it on Android (Chrome/Edge *Install app* / *Add to Home Screen*)
or iOS (Safari share menu *Add to Home Screen*).

> **Security:** `serve` binds to `127.0.0.1:8080` by default. `--bind-public`
> allows other interfaces, but there is no built-in authentication for
> LAN/internet exposure — put a reverse proxy with real auth in front of
> it.

### What's next

- [Downloads guide](downloads.md) — the per-user cache layout, `-o`,
  `--overwrite`, `--no-extract`.
- [MCP integration](mcp.md) — wiring the typed MCP server into an
  AI agent (the same headless recipe works for MCP).
- [Architecture: Authentication internals](../architecture/authentication-internals.md)
  for the EOL protocol and cookie flow (background, not required for
  everyday use).
- [Troubleshooting](troubleshooting.md) for the symptom → fix table.
