# Per-user config paths and profiles

Where per-user state lives and how one machine hosts several identities.

Archived detail for `.agents/HISTORY.md`, which carries a one-line summary. Decision and rationale text is
preserved verbatim from the original entry; only line wrapping was reflowed.

## 2026-09-18 — Per-user state at `~/.config/etsi-portal-tool/`

**Decision.** **Per-user state moved to `~/.config/etsi-portal-tool/`** on every platform (was `~/.etsi-portal-tool/`),
resolved only by the new `internal/config` package; `~/.config` deliberately preferred over `%AppData%` on
Windows. Also removed the hardcoded TDoc source/contact defaults (an ETSI member organisation and a personal
name) — they now come from flag/env/`config.json`, with no default.

**Rationale.** The old path was a non-standard dotfile and the personal defaults leaked one individual's identity into a tool
for all committees.

**Git ref.** 255386c

## 2026-09-18 — State partitioned per profile

**Decision.** **State is partitioned per profile:** `~/.config/etsi-portal-tool/<profile>/` holds a complete identity (own
`vault.enc`, `session.json`, `config.json`). The previously dead `-p/--profile` flag now selects it, validated
in root's `PersistentPreRunE` (`[A-Za-z0-9._-]`, must start alphanumeric) so a name can never escape the
directory. `portal.NewClient(profile)` and `session.NewStore(profile)` take the profile through. The profile
name defaults to the **OS login name** (`DefaultProfileName()`), overridable by the flag or
`ETSI_PORTAL_TOOL_PROFILE`.

**Rationale.** Delegates hold several accounts; a single shared session meant logging out and back in (ETSI throttles logins
per source IP). A per-machine login name means each user on a shared workstation gets isolated state by
default.

**Git ref.** 8cc27c0, c75767c
