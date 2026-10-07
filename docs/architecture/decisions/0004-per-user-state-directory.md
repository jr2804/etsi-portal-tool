# 0004 — Per-user state under ~/.config, no personal identity defaults

**Date**: 2026-09-18
**Status**: Accepted

## Context

State lived in a non-standard `~/.etsi-portal-tool/` directory, and TDoc source
and contact fell back to a hardcoded company name and one person's name. The
tool is used by delegates of many organisations, so those defaults leaked one
individual's identity into everyone's contributions.

## Decision

Store state under `~/.config/etsi-portal-tool/` on **every** platform (a
deliberate choice over `%AppData%` on Windows), resolved only by
`internal/config` — no other package computes a state path. TDoc source and
contact come from the command flag, `ETSI_SOURCE`/`ETSI_CONTACT`, or
`config.json`, with no default at all.

## Consequences

### Positive

- One documented location, identical across platforms and shells.
- No organisation or person is baked into the binary.

### Negative / Trade-offs

- Windows users do not get the platform-native location; the layout is
  uniform instead.
- Every TDoc-creating caller must supply (or configure) its identity.
