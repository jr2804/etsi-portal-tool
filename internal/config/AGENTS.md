# DOX — internal/config

## Purpose

Owns the single per-user configuration directory and the non-secret settings
file inside it. No other package may hardcode a config path.

Layout — identical on every platform:

```text
<config dir>/etsi-portal-tool/
├── vault.enc      (0600, internal/vault)
├── session.json   (0600, internal/session)
└── config.json    (0600, optional, Settings)
```

## Local Contracts

- **One resolver.** `Dir()` is the only place a config path is computed.
  `internal/vault` and `internal/session` call `config.File(...)`; the CLI calls
  `config.Dir()`. Never reintroduce a local path computation.
- **Resolution order** (`resolveDir`): `$ETSI_PORTAL_TOOL_HOME` →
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
- `config_test.go` asserts the resolution order and the cross-platform
  `~/.config` layout — update it with any change to `resolveDir`.
