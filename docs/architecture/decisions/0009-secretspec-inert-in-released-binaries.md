# 0009 — SecretSpec stays a build-variant question; no Bitwarden wrapper

**Date**: 2026-10-07
**Status**: Accepted

## Context

A user asked to read their ETSI credential from Bitwarden. SecretSpec 0.21.1
does ship both providers — `bw://` (Password Manager, via the `bw` CLI) and
`bws://` (Secrets Manager, token-based); that was verified on 2026-10-07 by
scanning the installed `secretspec` 0.21.1 binary for the provider scheme
strings and their parameters. The SDK only compiles under the `embed_lib` tag
and then needs a per-platform `libsecretspec` cdylib of 40–59 MB (sizes taken
from the published cachix/secretspec v0.21.1 release assets) staged next to the
binary. Released builds are plain `CGO_ENABLED=0` without the tag, so SecretSpec
always reports "not configured" there. The vault is what actually works today.

## Decision

Keep the default artefact dependency-free. Treat Bitwarden/SecretSpec as a
build-variant question in the backlog: validate `bw://`/`bws://` locally first,
then decide whether to ship two variants (standard plus SecretSpec-enabled).
Reject an in-tool wrapper around the `bw` CLI: SecretSpec's own `bw://` provider
already shells out to `bw`, so wrapping it again would duplicate upstream
behaviour.

## Consequences

### Positive

- The shipped binary stays small, static and free of native dependencies.
- The provider question is answered by upstream (SecretSpec), not reimplemented.

### Negative / Trade-offs

- Bitwarden users cannot use released binaries until an enabled variant exists;
  they must build with `-tags embed_lib` and set `SECRETSPEC_FFI_LIB`.
- A future enabled variant triples the download size (≈20 MB → ≈60–80 MB).
