# 0002 — SecretSpec as the primary credential source

**Date**: 2026-07-26
**Status**: Accepted

## Context

Credentials were read from `ETSI_USERNAME`/`ETSI_PASSWORD` environment
variables. That couples declaration to provisioning, leaks the password into
every child process environment, and offers no path to a real secret manager.

## Decision

Adopt [SecretSpec](https://secretspec.dev/) — `secretspec.toml` declares which
secrets exist, the provider provisions them — as the primary source, wrapped in
`internal/secretspec` behind the build tag `embed_lib` so the default build
compiles without the SDK. Keep the Argon2id + AES-256-GCM vault as the offline
fallback, and remove the pure environment-variable reads.

## Consequences

### Positive

- Declaration and provisioning are separate concerns; any provider can back it.
- No CGO: the SDK is reached through purego/`dlopen`.

### Negative / Trade-offs

- Released binaries are default builds, so SecretSpec is inert there (see
  [0009](0009-secretspec-inert-in-released-binaries.md)) and the vault is the
  working credential path today.
- A second credential mechanism (vault) has to be documented and maintained.
