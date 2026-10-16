# Bitwarden credentials deferred

Why Bitwarden credential support is backlog work rather than in-tool code.

Archived detail for `.agents/HISTORY.md`, which carries a one-line summary. Decision and rationale text is
preserved verbatim from the original entry; only line wrapping was reflowed.

## 2026-10-07 — Bitwarden credential support deferred

**Decision.** **Bitwarden credential support deferred to backlog.** Filed as a dependency chain: `etsi-3fm` (spike: validate
`bw://`/`bws://` resolution with a local `-tags embed_lib` build) blocks `etsi-2xl` (credential support +
strict `ErrMissingSecret` handling) blocks `etsi-uec` (release dual artifacts: the standard build, plus a
SecretSpec-enabled variant carrying the staged per-platform `libsecretspec` cdylib, ~20 MB vs ~60-80 MB).
**The in-tool `bw` CLI wrapper is rejected** — SecretSpec's own `bw://` provider already shells out to `bw`,
so wrapping it ourselves would duplicate upstream functionality. Released binaries today are default builds
(no `-tags embed_lib`, no `lib/`), which makes SecretSpec — and therefore Bitwarden — inert in them; the vault
remains the working source.

**Rationale.** Owner decision: no duplicate functionality, keep the default artifact dependency-free. Provider feasibility
verified by scanning the installed `secretspec` 0.21.1 binary and the cachix/secretspec v0.21.1 release
assets.

**Git ref.** 125b7d9
