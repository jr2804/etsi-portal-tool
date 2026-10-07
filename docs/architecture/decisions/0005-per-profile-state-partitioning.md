# 0005 — State partitioned per profile; a profile is required

**Date**: 2026-09-18 (amended 2026-10-06)
**Status**: Accepted

## Context

A delegate commonly holds several ETSI accounts. With a single shared session,
switching accounts meant logging out and back in — and ETSI throttles logins per
source IP, so that is expensive. The first implementation defaulted the profile
name to the OS login name, which silently tied state to the local account and
leaked a personal name into the state path.

## Decision

`~/.config/etsi-portal-tool/<profile>/` holds a complete identity: its own
`vault.enc`, `session.json` and `config.json`, validated by name so it can never
escape the directory. The profile is selected by `-p/--profile` or
`ETSI_PORTAL_TOOL_PROFILE` and is **required**: there is no implicit default and
the OS login name is never used (`DefaultProfileName()` returns `""`).

## Consequences

### Positive

- Several accounts stay logged in at once; no re-login churn.
- State is isolated per identity, which is what makes the vault usable.

### Negative / Trade-offs

- Every command needs a profile or the environment variable; scripts must pass
  `-p` explicitly.
- Replaces the earlier implicit default (the OS login name, via
  `DefaultProfileName()`), which silently tied state to the local account and
  leaked a personal name into the state path. The OS-login default shipped in
  the 2026-09-09 changeset alongside the per-user state move recorded in
  [0004](0004-per-user-state-directory.md); this record makes it explicit that
  the requirement is a deliberate invariant, not an oversight, and is the
  reason every CLI command surfaces a profile-missing error from the same
  pre-run hook.
