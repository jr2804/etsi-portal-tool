# DOX — internal/config

## Purpose

Owns the single per-user, per-profile configuration directory and the
non-secret settings file inside it. No other package may hardcode a config path.

Layout — identical on every platform, one directory per profile:

```text
<config root>/etsi-portal-tool/
├── <profile>/               (selected by -p / $ETSI_PORTAL_TOOL_PROFILE; NO implicit default)
│   ├── vault.enc            (0600, internal/vault)
│   ├── session.json         (0600, internal/session)
│   └── config.json          (0600, optional, Settings)
└── acct2/
    └── ...
```

The download cache is the one path that is *not* per profile (documents are
account-independent), and it lives under the platform cache root instead:

```text
<cache root>/etsi-portal-tool/
└── meetings/<YYYY-MM-DD>-<MeetingID>/<official TDoc number>.<ext>
```

`CacheRoot()` is its only resolver: `$ETSI_PORTAL_TOOL_HOME/cache` when that
sandbox override is set, else `$XDG_CACHE_HOME/etsi-portal-tool`, else
`$HOME/.cache/etsi-portal-tool` (the platform-native cache root only as a last
resort). The per-meeting layout below that root belongs to `internal/portal`
(`internal/portal/cache.go`).

## Local Contracts

- **One resolver.** `Dir(profile)` is the only place a config path is computed.
  `internal/vault` and `internal/session` call `config.File(profile, ...)`; the
  CLI calls `config.Dir(activeProfile)`. `CacheRoot()` is the only place the
  download cache root is computed (see the layout above). Never reintroduce a
  local path computation.
- **Profile = a complete isolated identity.** Its own vault, session and
  settings. That isolation is the feature: several accounts stay logged in
  simultaneously. Never share state across profiles.
- **There is NO implicit default profile.** The OS / Windows login name is
  never used as a profile. ETSI assigns login names that have no relation
  to the local account, so silently picking the OS login would leak a
  personal identity into the vault directory name and mask the fact that
  the user never chose one. `DefaultProfileName()` returns `""` — a single
  hook for "no profile set." A command run without `-p` or
  `$ETSI_PORTAL_TOOL_PROFILE` fails with an actionable error. Resolution
  precedence lives in the CLI: `-p/--profile` flag → `$ETSI_PORTAL_TOOL_PROFILE`
  → empty (CLI errors). See `internal/cli/root.go` (`resolveProfile`,
  `PersistentPreRunE`).
- **The profile is a directory component, validated first.** `ValidateProfile`
  rejects empty, `.`/`..`, separators, >64 chars, and anything outside
  `[A-Za-z0-9._-]` (must start with a letter or digit). Root's
  `PersistentPreRunE` validates once, so no command can reach the filesystem
  with an unsafe name. `ProfileNameFromLogin` sanitizes an OS login name (drops
  a Windows `DOMAIN\` prefix, replaces unusable characters rather than dropping
  them so distinct logins stay distinct, trims leading punctuation).
- **Resolution order** (`resolveRoot`): `$ETSI_PORTAL_TOOL_HOME` →
  `$XDG_CONFIG_HOME/etsi-portal-tool` → `~/.config/etsi-portal-tool` →
  `os.UserConfigDir()/etsi-portal-tool`.
- **`~/.config` on every OS, Windows included.** `~/.config` is reachable and
  predictable; `%AppData%` buries it several levels deep. `os.UserConfigDir()`
  is a last resort only, for when the home directory cannot be resolved. Do not
  "fix" this back to `os.UserConfigDir()` for platform purity.
- **`Dir()` creates the directory (0700).** It is called on every command, so
  it must stay cheap and idempotent.
- **Settings carry no secrets.** Only non-secret defaults (TDoc source and
  contact). Credentials belong to SecretSpec or the vault.
- **Missing settings file is not an error.** `Load()` returns the zero
  `Settings`; callers must not substitute a default identity — an unset value is
  an error at the call site (`ResolveTDocIdentity` is that call site for TDoc
  source/contact).
- **One TDoc-identity resolver.** `ResolveTDocIdentity(profile, flagSource,
  flagContact)` owns the flag → `EnvTDocSource`/`EnvTDocContact` → settings
  precedence and its error messages; surfaces that need an identity (CLI now,
  MCP tools later) call it instead of reimplementing the chain.

## When Touching This

- New setting: add the field to `Settings` and the resolution chain with its
  consumer (for TDoc source/contact the chain is `ResolveTDocIdentity` here);
  keep flag → env → file precedence.
- The config-root env var name lives here (`EnvHome`), and so are the TDoc
  identity env names (`EnvTDocSource`, `EnvTDocContact`) next to their
  resolver; other per-setting env var names live with their consumer.
- `config_test.go` asserts the resolution order, the cross-platform `~/.config`
  layout, per-profile isolation, and that `ValidateProfile` rejects path
  traversal — update it with any change to `Dir` or `ValidateProfile`.
- The CLI flag lives in `internal/cli/root.go` (`activeProfile`, `resolveProfile`);
  it is the only place the profile is read from argv or the environment.
- `config_test.go` covers `ValidateProfile` (path-traversal rejection,
  valid characters) and asserts `DefaultProfileName()` returns `""` (no
  implicit default); `profile_test.go` in `internal/cli` covers the
  flag / env / empty precedence and that `activeProfile` stays empty when
  neither is set.
