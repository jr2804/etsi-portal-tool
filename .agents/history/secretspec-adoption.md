# SecretSpec credential source

Why SecretSpec became the primary credential source and the vault stayed.

Archived detail for `.agents/HISTORY.md`, which carries a one-line summary. Decision and rationale text is
preserved verbatim from the original entry; only line wrapping was reflowed.

## 2026-07-26 — SecretSpec as the primary credential source

**Decision.** Adopted **SecretSpec** (`secretspec.toml` + Go SDK `github.com/cachix/secretspec/secretspec-go`) as the
primary credential source; removed pure `ETSI_USERNAME`/`ETSI_PASSWORD` env-var reads. Kept the
Argon2id+AES-256-GCM vault as fallback. SDK wrapped in `internal/secretspec/` behind `-tags embed_lib` so the
default build still compiles.

**Rationale.** User instruction. SecretSpec separates declaration from provisioning; honors "no CGO" (purego/dlopen). Vault
kept to preserve offline use and the no-runtime-deps default build.

**Git ref.** feat/secretspec
