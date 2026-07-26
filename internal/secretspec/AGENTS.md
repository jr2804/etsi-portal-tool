# DOX — internal/secretspec

## Purpose

Wrap the SecretSpec Go SDK (`github.com/cachix/secretspec/secretspec-go`) so
the rest of the codebase resolves ETSI portal credentials through a single,
typed entry point. SecretSpec separates secret _declaration_
(`secretspec.toml`, committed at the repo root) from secret _provisioning_
(each user/CI/prod environment supplies values via their chosen provider:
keyring, dotenv, 1Password, Vault, ...).

## Ownership

| Responsibility                                            | Owned by              |
| --------------------------------------------------------- | --------------------- |
| Public API surface (`Credentials`, `LoadETSI`, `Profile`) | `secretspec.go`       |
| Real SDK call (build tag `embed_lib`)                     | `loader_embed_lib.go` |
| Stub when native lib is absent (default build)            | `loader_stub.go`      |
| Sentinel errors (`ErrNotConfigured`, `ErrMissingSecret`)  | `secretspec.go`       |

## Local Contracts

- **No CGO.** The SDK loads `libsecretspec_ffi` at runtime via purego (dlopen),
  not the cgo toolchain. This honors the project's "no CGO" rule.
- **Build tags.** Default build compiles `loader_stub.go` → `LoadETSI()`
  returns `ErrNotConfigured` and callers fall back to the vault. Build with
  `-tags embed_lib` (and stage the per-platform cdylib under `lib/`) to enable
  real resolution.
- **Credential precedence** (owned by callers, not this package): SecretSpec →
  encrypted vault → error. See `.agents/POLICIES.md`.
- **Read keys** are string literals here (`ETSI_USERNAME`, `ETSI_PASSWORD`);
  `secretspec.toml` is the source of truth for the _declaration_ but this
  package does not parse TOML, to avoid a new dep.
- **`ErrMissingSecret` is not silently fallback-able.** It means the user
  declared a required secret but did not provision it; callers should surface
  it rather than mask it with a vault lookup.
- **Never log secret values.** Only keys, provider, profile, and error kinds.

## Work Guidance

- New secret keys: add to `secretspec.toml` first, then add a typed accessor
  here (or extend `LoadETSI`). Do not add a second ad-hoc loader.
- Do not introduce a TOML parser dependency — read keys are stable literals.
- The SDK's `MissingRequiredError` and `Error` types are the only typed errors
  to switch on; everything else is wrapped via `fmt.Errorf("%w", ...)`.

## Verification

- `go vet ./internal/secretspec/...` — no issues (default and `-tags embed_lib`).
- Default build compiles without `libsecretspec_ffi` staged.
- `LoadETSI()` returns `ErrNotConfigured` under the default build.
- Under `-tags embed_lib` with the lib staged and a provisioned provider,
  `LoadETSI()` returns the resolved `Credentials`.

## Child DOX Index

No child AGENTS.md files — this package is a leaf node.
