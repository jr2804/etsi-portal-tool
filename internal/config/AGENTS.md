# DOX — internal/config

## Purpose

Owns the single per-user, per-profile configuration directory and the
non-secret settings file inside it. No other package may hardcode a config path.

Layout — identical on every platform, one directory per profile:

```text
<config root>/etsi-portal-tool/
├── jan.reimes/              (default profile = the OS login name)
│   ├── vault.enc            (0600, internal/vault)
│   ├── session.json         (0600, internal/session)
│   └── config.json          (0600, optional, Settings)
└── acct2/
    └── ...
```

## Local Contracts

- **One resolver.** `Dir(profile)` is the only place a config path is computed.
  `internal/vault` and `internal/session` call `config.File(profile, ...)`; the
  CLI calls `config.Dir(activeProfile)`. Never reintroduce a local path
  computation.
- **Profile = a complete isolated identity.** Its own vault, session and
  settings. That isolation is the feature: several accounts stay logged in
  simultaneously. Never share state across profiles.
- **The default profile is the OS login name**, not a fixed literal:
  `DefaultProfileName()` → `ProfileNameFromLogin(CurrentLoginName())`, with
  `DefaultProfile` ("default") only as the fallback when the login name is
  unavailable or unsanitizable. Resolution precedence lives in the CLI:
  `-p/--profile` flag → `$ETSI_PORTAL_TOOL_PROFILE` → login name
  (`resolveProfile` in `internal/cli/root.go`).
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
  an error at the call site (see `resolveTDocIdentity`).

## When Touching This

- New setting: add the field to `Settings` and the resolution chain in its
  consumer (e.g. `internal/cli/tdoc.go`); keep flag → env → file precedence.
- The env var name lives here (`EnvHome`); the per-setting env var names live
  with their consumer (e.g. `envTDocSource` in `internal/cli/tdoc.go`).
- `config_test.go` asserts the resolution order, the cross-platform `~/.config`
  layout, per-profile isolation, and that `ValidateProfile` rejects path
  traversal — update it with any change to `Dir` or `ValidateProfile`.
- The CLI flag lives in `internal/cli/root.go` (`activeProfile`, `resolveProfile`);
  it is the only place the profile is read from argv or the environment.
- `config_test.go` covers `ProfileNameFromLogin` (Windows `DOMAIN\user`, replaced
  characters, leading punctuation, empty → fallback, truncation); `profile_test.go`
  in `internal/cli` covers the flag/env/login-name precedence.
