---
title: Configuration reference
---

Every runtime setting of `etsi-portal-tool` resolves from three places, in
fixed order: the command-line flag, an environment variable, then the
profile's settings file. This page lists every knob the tool actually reads —
profiles, the on-disk layout, settings keys, environment variables, and the
download cache location.

## Profiles

A **profile** is a named, self-contained workspace holding its own credential
vault, cached session, and settings. Several accounts can coexist without
logging in and out; ETSI throttles logins per source IP, so switching profiles
does not trigger a new portal login.

A profile is **required** for every command:

1. `-p` / `--profile` flag
2. `ETSI_PORTAL_TOOL_PROFILE` environment variable

There is no implicit default. The OS or Windows login name is never used as a
profile: ETSI assigns login names that have no relation to the local account,
and silently picking the OS login would leak a personal identity into the
vault directory name. A command run without an explicit profile fails with an
error pointing at `-p` and `ETSI_PORTAL_TOOL_PROFILE`.

Profile names must start with a letter or digit and may contain only letters,
digits, `.`, `_`, `-` (maximum 64 characters) — a profile is a directory
component and can never escape its directory.

## On-disk layout

Identical on every platform, one directory per profile:

```text
<config root>/etsi-portal-tool/
├── <profile>/
│   ├── vault.enc      encrypted credential vault (0600)
│   ├── session.json   cached portal session (0600)
│   └── config.json    optional settings file (0600)
└── stq/
    └── ...
```

The profile directory is created on demand with `0700` permissions.

The config root resolves in this order (first non-empty wins):

| Order | Source | Applies to |
| ----- | ------ | ---------- |
| 1 | `ETSI_PORTAL_TOOL_HOME` | every platform (tests, sandboxes) |
| 2 | `$XDG_CONFIG_HOME/etsi-portal-tool` | when `XDG_CONFIG_HOME` is set |
| 3 | `~/.config/etsi-portal-tool` | Linux, and the documented default everywhere |
| 4 | OS config dir (`%AppData%`, `~/Library/Application Support`) | only when the home directory cannot be determined |

## Settings file (`config.json`)

Optional JSON file holding non-secret per-profile defaults:

| Key | Type | Used by | Missing behaviour |
| --- | ---- | ------- | ----------------- |
| `source` | string | `tdoc create` (source organisation) | error unless `--source` or `ETSI_SOURCE` supplies it |
| `contact` | string | `tdoc create` (main contact) | error unless `--contact` or `ETSI_CONTACT` supplies it |

```json
{ "source": "<your-org>", "contact": "<your-name>" }
```

A missing file is not an error. Empty fields mean "not configured" — the tool
never invents a value, because a defaulted organisation or person would
attribute a contribution to whoever wrote the binary.

## Environment variables

| Variable | Purpose |
| -------- | ------- |
| `ETSI_PORTAL_TOOL_PROFILE` | Selects the profile (after the `-p` flag) |
| `ETSI_PORTAL_TOOL_HOME` | Overrides the config root (and puts the download cache in `<override>/cache`) |
| `ETSI_VAULT_PASSPHRASE` | Vault master passphrase for headless use (otherwise prompted) |
| `ETSI_SOURCE` | TDoc source organisation (between the `--source` flag and `config.json` in precedence) |
| `ETSI_CONTACT` | TDoc main contact (between the `--contact` flag and `config.json` in precedence) |
| `XDG_CONFIG_HOME` | Base for the config root when set |
| `XDG_CACHE_HOME` | Base for the download cache when set |
| `SECRETSPEC_PROVIDER` | SecretSpec provider backing `secretspec.toml` (e.g. `keyring`, `env`, `dotenv`) |
| `SECRETSPEC_PROFILE` | SecretSpec profile |

There are no `ETSI_USERNAME` / `ETSI_PASSWORD` environment variables: raw
env-var credential reads were removed when SecretSpec was adopted. Provision
credentials through a SecretSpec provider or the encrypted vault instead.

## Download cache

Downloaded documents cache under a per-day, per-meeting layout (see
[Download cache](../architecture/download-cache.md) for the design):

```text
<cache root>/meetings/<YYYY-MM-DD>-<MeetingID>/<UID>.<ext>
```

An already-cached document is not downloaded again. The cache root resolves in
this order (first non-empty wins):

| Order | Source | Path |
| ----- | ------ | ---- |
| 1 | `ETSI_PORTAL_TOOL_HOME` | `<override>/cache` |
| 2 | `XDG_CACHE_HOME` | `$XDG_CACHE_HOME/etsi-portal-tool` |
| 3 | home directory | `~/.cache/etsi-portal-tool` |
| 4 | OS cache dir (`%LocalAppData%`, `~/Library/Caches`) | only when the home directory cannot be determined |
