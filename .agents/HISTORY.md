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
| 2026-09-18 | **Releases are built and published locally, not by CI.** Verified the forge has no usable runner (21 pipelines, zero jobs ever picked up — all `stuck_or_timeout_failure`/`canceled`), the GitHub mirror repo referenced by the release task does not exist, and `.gitlab-ci.yml`'s release job targets a package registry this forge lacks. Deleted `.gitlab-ci.yml`; `mise run release` now cross-compiles via `scripts/release_build.sh` and uploads with `publish_forge.py`. | The only working path; also removes three copies of the target-platform list. | bbb2f7c, 601739d      |
| 2026-09-18 | **Per-user state moved to `~/.config/etsi-portal-tool/`** on every platform (was `~/.etsi-portal-tool/`), resolved only by the new `internal/config` package; `~/.config` deliberately preferred over `%AppData%` on Windows. Also removed the hardcoded TDoc source/contact defaults (`HEAD acoustics GmbH`, a personal name) — they now come from flag/env/`config.json`, with no default. | The old path was a non-standard dotfile and the personal defaults leaked one individual's identity into a tool for all committees. | —                     |
| 2026-09-18 | **State is partitioned per profile:** `~/.config/etsi-portal-tool/<profile>/` holds a complete identity (own `vault.enc`, `session.json`, `config.json`). The previously dead `-p/--profile` flag now selects it, validated in root's `PersistentPreRunE` (`[A-Za-z0-9._-]`, must start alphanumeric) so a name can never escape the directory. `portal.NewClient(profile)` and `session.NewStore(profile)` take the profile through. The profile name defaults to the **OS login name** (`DefaultProfileName()`), overridable by the flag or `ETSI_PORTAL_TOOL_PROFILE`. | Delegates hold several accounts; a single shared session meant logging out and back in (ETSI throttles logins per source IP). A per-machine login name means each user on a shared workstation gets isolated state by default. | —                     |
