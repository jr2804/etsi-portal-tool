# etsi-portal-tool

A cross-platform CLI and web GUI for working with the **ETSI portal**
(`portal.etsi.org`) and its 3GPP counterpart (`portal.3gpp.org`): browse
committees, meetings and TDocs, download documents in bulk, register for
meetings, and upload contributions — from the terminal, an installable web
app, or an AI agent over MCP.

Ships as a single static Go binary with no runtime dependencies.

![Go](https://img.shields.io/badge/Go-1.26-blue)
[![forge.etsi.org](https://img.shields.io/badge/hosted-forge.etsi.org-blueviolet)](https://forge.etsi.org/rep/reimes/etsi-portal-tool)
![License](https://img.shields.io/badge/license-MIT-green)

## Quickstart

The fastest way to log in: store your ETSI credentials in the encrypted
vault, then log in with `--vault`. All commands require `-p <profile>` (or
`ETSI_PORTAL_TOOL_PROFILE`); there is no implicit default.

```bash
# 1. Pick a profile name and create the vault
etsi-portal-tool -p mywork vault init
# (prompts for a master passphrase twice — remember it)

# 2. Store your ETSI login. Two prompts, two different secrets:
#    "ETSI account password:"     -> your portal.etsi.org password (stored in the vault)
#    "Vault master passphrase:"   -> the passphrase chosen in step 1 (key to the vault)
etsi-portal-tool -p mywork vault set <your-username>

# 3. Log in (master passphrase is prompted)
etsi-portal-tool -p mywork auth login --vault
# Session is cached at ~/.config/etsi-portal-tool/mywork/session.json —
# subsequent commands reuse it without re-authenticating.
```

If you'd rather not store credentials anywhere, log in interactively via
Camoufox (anti-detect Firefox). Your username and password are typed into
the browser and never stored on disk:

```bash
etsi-portal-tool -p mywork auth login --browser
```

Headless / CI variant: set `ETSI_VAULT_PASSPHRASE` (and
`ETSI_SOURCE`/`ETSI_CONTACT` for TDoc writes) to skip the prompts.

## Why

The ETSI portal is a hybrid ASP.NET (DotNetNuke) + Classic ASP site with no
public API for a delegate's routine tasks. This tool wraps the discovered REST
endpoints, ASPX form posts, and HTML surfaces behind one command set, so
meeting discovery, document download, registration, and TDoc upload can be
scripted instead of clicked.

## What you can do

| Area | Commands |
|------|----------|
| Authentication | `auth login`, `auth logout`, `auth status`, `auth refresh`, `diagnose` |
| Credentials | `vault init`, `vault set <username> [password]`, `vault get`, `vault rm`, `vault passwd` |
| Committees | `tc list`, `tc get` |
| Meetings | `meetings list` (date range, limit, recursive), `meetings get` |
| Documents | `documents list`, `documents get`, `documents download`, `documents url` |
| Bulk download | `download meeting`, `download list`, `download extract`, `download open` |
| Registration | `register status`, `register signup`, `register cancel`, `register person`, `register roles`, `register whoami` |
| TDoc write ops | `tdoc create`, `tdoc edit`, `tdoc show`, `tdoc upload` |
| Work items | `workitems list` (committee agenda items) |
| Web GUI | `serve` — PWA-installable on Android/iOS |
| AI agents | `mcp` — typed MCP tools over stdio |

Run `etsi-portal-tool <command> --help` for the flags of any command.

## Requirements

- An ETSI (EOL) account — ETSI and 3GPP share the same login.
- To build from source: Go 1.26+.

## Install

### Pre-built binary (recommended)

Download the build for your platform from the
[releases page](https://forge.etsi.org/rep/reimes/etsi-portal-tool/-/releases)
(versions are CalVer, `vYYYY.M.N`) — `linux-amd64`, `linux-arm64`,
`darwin-amd64`, `darwin-arm64`, `windows-amd64`.

```bash
# Linux / macOS: after downloading the binary for your platform
chmod +x etsi-portal-tool-linux-amd64
./etsi-portal-tool-linux-amd64 --help

# Windows: run etsi-portal-tool-windows-amd64.exe
```

### Build from source

```bash
git clone https://forge.etsi.org/rep/reimes/etsi-portal-tool.git
cd etsi-portal-tool
go build -o bin/etsi-portal-tool ./cmd/etsi-portal-tool/
```

## Quick start

```bash
# 1. Create the encrypted vault and store your ETSI credentials.
#    A profile is required: -p <name> (or ETSI_PORTAL_TOOL_PROFILE).
etsi-portal-tool -p mywork vault init
etsi-portal-tool -p mywork vault set <your-username>   # "Password:" = ETSI account password

# 2. Log in and verify (caches the session)
etsi-portal-tool -p mywork auth login --vault --verify

# 3. Use it
etsi-portal-tool -p mywork tc list
etsi-portal-tool -p mywork meetings list --tc STQ -r
```

The session is cached at `~/.config/etsi-portal-tool/<profile>/session.json` and reused by every
later command. ETSI throttles logins per source IP, so log in once — prefer
`auth status` over `auth refresh`.

## Authentication

### Where credentials come from

`auth login` (default mode) resolves the username/password pair in this order:

1. **SecretSpec** — declared in `secretspec.toml`, provisioned by your chosen
   provider (keyring, dotenv, 1Password, Vault, …) via `SECRETSPEC_PROVIDER` /
   `SECRETSPEC_PROFILE`. Compiled in only when building with `-tags
   embed_lib` **and** the native `libsecretspec_ffi` cdylib staged under `lib/`.
2. **Encrypted vault** — `~/.config/etsi-portal-tool/<profile>/vault.enc`, encrypted with
   Argon2id + AES-256-GCM. This is the source available in the standard
   pre-built binary.

`ETSI_USERNAME` and `ETSI_PASSWORD` are **not** read from the environment.
The only environment variables the tool reads are `ETSI_VAULT_PASSPHRASE` (the
vault master passphrase, for headless/agent use) and the `SECRETSPEC_*` pair.

### Configuration directory

Everything per-user lives under `~/.config/etsi-portal-tool/` on every
platform (Windows included — no `%AppData%` dig), in one directory per
**profile**:

```text
~/.config/etsi-portal-tool/
├── <profile>/        # any name you choose (required; no implicit default)
│   ├── vault.enc      # encrypted credentials
│   ├── session.json   # cached login session
│   └── config.json    # optional non-secret settings
└── acct2/             # another profile
    └── ...
```

Set `ETSI_PORTAL_TOOL_HOME` to relocate the whole tree (any platform), or
`XDG_CONFIG_HOME` to follow the XDG convention.

### Profiles

A profile is a complete, isolated identity: its own vault, cached session and
settings. Use one per account so two logins coexist without logging out.

The profile is **required** — there is no implicit default, and your OS login
name is never used (an ETSI login name has no relation to the local account,
so silently picking it would leak a personal identity into the state path):

| Priority | Source |
|----------|--------|
| 1 | `-p, --profile <name>` |
| 2 | `ETSI_PORTAL_TOOL_PROFILE` environment variable |

State lives under `~/.config/etsi-portal-tool/<profile>/`.

```bash
# Account 1 — profile "mywork"
etsi-portal-tool -p mywork vault init && etsi-portal-tool -p mywork vault set <your-username>
etsi-portal-tool -p mywork auth login --vault

# Account 2 — separate vault and session, same binary
etsi-portal-tool -p acct2 vault init && etsi-portal-tool -p acct2 vault set <other-username>
etsi-portal-tool -p acct2 auth login --vault

etsi-portal-tool -p acct2 meetings list --tc STQ -r   # as bob
etsi-portal-tool meetings list --tc STQ -r            # as alice
```

Names are limited to letters, digits, `.`, `_` and `-`, starting with a letter
or digit (they become directory components, so separators and `..` are rejected
before anything touches disk).

### Settings file

`config.json` holds non-secret per-profile defaults. Currently the TDoc source
organisation and main contact, which have **no built-in default**:

```json
{ "source": "<your-org>", "contact": "<your-name>" }
```

`tdoc create` resolves each in order: the `--source`/`--contact` flag, then
`ETSI_SOURCE`/`ETSI_CONTACT`, then `config.json`. If none is set the command
errors out rather than attributing the contribution to someone else.

### Login modes

Pick exactly one mode per `auth login` call:

| Mode | Flag | Use when |
|------|------|----------|
| Credentials | *(default)* | SecretSpec or the vault is configured |
| Vault | `--vault` | Read credentials from the encrypted vault |
| Cookies | `--cookies "<header>"` | Your network's WAF blocks programmatic login — paste a `Cookie:` header from a working browser session |
| Browser | `--browser` | Same problem, automated: launches Camoufox (anti-detect Firefox) to log in and harvest all cookies, including HttpOnly |

Add `--verify` to probe `IsLoggedIn` after authenticating.

```bash
etsi-portal-tool -p mywork auth login --vault --verify
etsi-portal-tool -p mywork auth login --cookies "GItbid=275; ASPSESSIONID...=...; .ASPXAUTH=..."
etsi-portal-tool -p mywork auth login --browser
```

### Managing the vault

The vault stores exactly one ETSI credential pair (username + password) —
there are no per-service entries. Two different secrets are involved: the
**vault master passphrase** (chosen at `vault init`, protects the file) and
your **ETSI account password** (stored inside it).

```bash
etsi-portal-tool -p mywork vault init            # create vault.enc; prompts "Vault master passphrase (new):" twice
etsi-portal-tool -p mywork vault set <username>  # store the ETSI pair; prompts "ETSI account password:" then the master passphrase
etsi-portal-tool -p mywork vault get             # show the stored username (--show-password to reveal)
etsi-portal-tool -p mywork vault rm              # remove the stored credential pair
etsi-portal-tool -p mywork vault passwd          # change the master passphrase
```

For headless or agent use, set the passphrase in the environment so nothing
prompts:

```bash
export ETSI_VAULT_PASSPHRASE="your-master-passphrase"
etsi-portal-tool -p mywork auth login --vault
```

### Multiple accounts

Every command accepts the global `-p, --profile <name>` flag to keep separate
credentials and session state per delegate.

### Troubleshooting

- **`Failed` on a correct password** — ETSI rate-limits logins per source IP
  (1–2 attempts, then a 5–15 minute block). Reuse the cached session, or
  authenticate via `--browser` / `--cookies` from a different network.
- **Session expired** — `etsi-portal-tool auth status`, then `auth refresh`.
- **Anything else** — `etsi-portal-tool diagnose` prints a full login and
  session report.

The full auth protocol (EOL flow, cookies, WAF notes) is documented in
[docs/AUTHENTICATION.md](docs/AUTHENTICATION.md).

## Usage

### Committees and meetings

```bash
etsi-portal-tool tc list
etsi-portal-tool tc get STQ

etsi-portal-tool meetings list --tc STQ -r                      # recursive, incl. sub-committees
etsi-portal-tool meetings list --tc STQ -s 2026-06-01 -e 2026-12-31 -l 5
etsi-portal-tool meetings list --tc STQ -a                      # include past meetings
etsi-portal-tool meetings get 82821 --tc STQ
```

### Documents

```bash
etsi-portal-tool documents list -m 82821 -t stq --type Draft
etsi-portal-tool documents list -m 82821 -t stq --head 5
etsi-portal-tool documents list -m 82821 -t stq --search "study item"
etsi-portal-tool documents get 339450
etsi-portal-tool documents url 339450
etsi-portal-tool documents download 339463                 # into the download cache
etsi-portal-tool documents download "STQ(26)082030" -o report.pdf   # explicit path instead
```

### Bulk download

Downloads go into the per-user cache by default
(`~/.cache/etsi-portal-tool/meetings/<YYYY-MM-DD>-<MeetingID>/<official TDoc number>.<ext>`),
so a document is fetched once and later runs are cache hits. ZIP payloads are
extracted into a folder named after the archive, which is then removed.

```bash
etsi-portal-tool download meeting -m 82821 -t stq            # all docs into the cache
etsi-portal-tool download meeting -m 82821 -t stq --overwrite # re-download, ignoring the cache
etsi-portal-tool download meeting -m 82821 -t stq -o ./tdocs  # explicit directory instead
etsi-portal-tool download meeting -m 82821 -t stq --no-extract # keep the .zip archives
etsi-portal-tool download list                                # list the cache
etsi-portal-tool download open "$HOME/.cache/etsi-portal-tool" # open the cache folder
```

### Meeting registration

```bash
etsi-portal-tool register whoami                # am I logged in?
etsi-portal-tool register status 82821          # registration status for a meeting
etsi-portal-tool register roles 82821           # roles available for a meeting
etsi-portal-tool register signup 82821
etsi-portal-tool register cancel 82821
etsi-portal-tool register person
```

### Uploading a contribution (TDoc)

```bash
etsi-portal-tool tdoc create --meeting 82821 --tbid 275 \
  --title "Report of STQ#81" --type 9 --source "<your-org>" --contact "<your-name>"
etsi-portal-tool tdoc upload <contribution-id> ./report.pdf
etsi-portal-tool tdoc show <contribution-id>
```

`--source` and `--contact` have no default — see
[Settings file](#settings-file).

### Web GUI

```bash
export ETSI_VAULT_PASSPHRASE="your-master-passphrase"   # so the server can read the vault
etsi-portal-tool serve                                  # http://127.0.0.1:8080
```

Open the URL in a modern browser. On Android Chrome or Edge use *Install app* /
*Add to Home Screen*; on iOS Safari use the share menu → *Add to Home Screen*.
The installed app gets its own launcher icon and runs standalone.

> **Security:** `serve` binds to `127.0.0.1:8080` by default. `--bind-public`
> allows other interfaces, but there is no built-in authentication for
> LAN/internet exposure — put a reverse proxy with real auth in front of it.

### MCP server (AI agents)

Expose the portal operations as typed MCP tools over stdio:

```bash
etsi-portal-tool mcp
```

It speaks the MCP stdio transport (newline-delimited JSON-RPC 2.0; protocol
versions 2024-11-05, 2025-03-26, 2025-06-18). Any MCP-capable client can
launch it:

```json
{
  "mcpServers": {
    "etsi-portal-tool": {
      "command": "etsi-portal-tool",
      "args": ["mcp"]
    }
  }
}
```

Tools: `etsi_committees`, `etsi_meetings_list`, `etsi_meeting_get`,
`etsi_tdoc_list`, `etsi_tdoc_get`, `etsi_auth_status`, `etsi_whoami`,
`etsi_registration_status`, `etsi_registration_signup`,
`etsi_registration_cancel`. The public queries need no login; session and
registration tools reuse the cached session and auto-login via
SecretSpec/vault, exactly like the CLI.

## Documentation

| Document | Contents |
|----------|----------|
| [docs/README.md](docs/README.md) | Documentation index |
| [docs/AUTHENTICATION.md](docs/AUTHENTICATION.md) | EOL auth protocol, cookies, WAF workarounds |
| [docs/reverse-engineering-api.md](docs/reverse-engineering-api.md) | How the portal's REST/ASPX endpoints were discovered |
| [AGENTS.md](AGENTS.md) | Contributor/agent work contract for this repository |

## Development

```bash
mise run build     # go build ./...
mise run vet       # go vet ./...
mise run test      # go test ./...
```

Releases use CalVer (`vYYYY.M.N`). The forge has **no usable CI runner**
(pipelines are created but never picked up), so the release is built and
published locally by `mise run release`:

```bash
mise run release-check   # dry run: next CalVer + changelog preview + cross-compile into dist/
mise run release         # sync, bump, changelog, test, tag, push, build, upload + verify
```

`ETSI_FORGE_TOKEN` (forge GitLab PAT, `api` scope) must be set — `release` aborts
before tagging if it is missing. The task syncs with `origin/main` first
(pushes unpushed local commits, aborts when behind), renders a deterministic
conventional-commit changelog (`scripts/release_notes.py`) as the release
notes, and after publishing anonymously re-downloads one binary to verify
its SHA-256 against `SHA256SUMS.txt`. `scripts/release_build.sh` builds the
five target binaries (`linux/darwin` × `amd64/arm64`, `windows-amd64`);
`.github/workflows/publish_forge.py` uploads them to the release.

### Project layout

```text
etsi-portal-tool/
├── cmd/etsi-portal-tool/       # main entry point
├── cmd/probe/                  # reverse-engineering probes
├── internal/
│   ├── auth/                   # EOL login, cookie import, session verify
│   ├── cli/                    # Cobra commands
│   ├── mcp/                    # MCP stdio server
│   ├── portal/                 # portal API + HTML scraping (read + write ops)
│   ├── secretspec/             # SecretSpec credential resolution
│   ├── session/                # persistent cookie storage
│   ├── vault/                  # Argon2id + AES-256-GCM credential vault
│   └── web/                    # Chi + html/template + HTMX server (PWA)
├── scripts/                    # Camoufox login bridge, RE probes
├── docs/                       # protocol + reverse-engineering notes
├── .agents/                    # demand-loaded agent/contributor context
└── go.mod / go.sum
```

### Issue tracking

Local-first via [beads](https://github.com/gastownhall/beads), an embedded
Dolt-based tracker:

```bash
bd list           # all issues
bd ready          # issues ready to work
bd show <id>      # issue details
```

## Hosting

The repository is hosted at
**[forge.etsi.org/rep/reimes/etsi-portal-tool](https://forge.etsi.org/rep/reimes/etsi-portal-tool)**;
mirrors are permitted.

## License

MIT — see [LICENSE](LICENSE).
