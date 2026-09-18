# AGENTS.md — HISTORY

Recorded decisions with git references. Read when relevant to current task.
Acts as simple long-term memory for the project.

## Format

| Date       | Decision      | Rationale | Git ref           |
| ---------- | ------------- | --------- | ----------------- |
| YYYY-MM-DD | [description] | [why]     | [commit hash/tag] |

## Guidance

- Record decisions that would be costly to rediscover.
- Note false turns and why they were rejected.
- Link to relevant commits.
- Keep entries brief — enough to reconstruct reasoning.

## Entries

| Date       | Decision                                                                                                                                                                                                                                                                                                                                            | Rationale                                                                                                                                                                        | Git ref               |
| ---------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------- |
| 2026-07-26 | Adopted agents-scaffold DOX framework: lean root `AGENTS.md` + `.agents/` demand-load files (ONBOARDING, POLICIES, FILES, HISTORY, MAINTENANCE). Existing verbose DOX content moved into `.agents/`; beads tool-patch block removed from root AGENTS.md per "No Patching" rule (legitimate workflow kept in `.agents/POLICIES.md`).                 | Max signal density on every LLM call; root AGENTS.md is injected every call, so bloat dilutes signal.                                                                            | chore/agents-scaffold |
| 2026-07-26 | Adopted **SecretSpec** (`secretspec.toml` + Go SDK `github.com/cachix/secretspec/secretspec-go`) as the primary credential source; removed pure `ETSI_USERNAME`/`ETSI_PASSWORD` env-var reads. Kept the Argon2id+AES-256-GCM vault as fallback. SDK wrapped in `internal/secretspec/` behind `-tags embed_lib` so the default build still compiles. | User instruction. SecretSpec separates declaration from provisioning; honors "no CGO" (purego/dlopen). Vault kept to preserve offline use and the no-runtime-deps default build. | feat/secretspec       |
| 2026-08-26 | Switched release versioning from semver to **CalVer `vYYYY.M.N`** (N increments per release within a month, resets on a new month). Computed and bumped by `mise run release`; tag push triggers the GitHub mirror build (`build-release.yml`). First CalVer release: `v2026.8.1`. | Calendar versioning maps releases to when they shipped, avoids fake "semantic" major bumps for an app (not a library). | 8d9697b               |
