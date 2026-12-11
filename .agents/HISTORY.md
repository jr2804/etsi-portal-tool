# AGENTS.md — HISTORY

State file. The one file that may reference the past — sparingly. Read when
relevant to the current task; long-term memory for decisions, not a log.
Routine history lives in git; only record what is costly to rediscover.
Detailed entries are archived under `.agents/history/`.

## Format

| Date       | Decision      | Rationale | Git ref           |
| ---------- | ------------- | --------- | ----------------- |
| YYYY-MM-DD | [description] | [why]     | [commit hash/tag] |

## Record

- High-level architectural decisions and breaking changes.
- Dependency, tooling, and platform choices — including the alternative that lost.
- False turns and rejected approaches, with the reason.

## Do not record

- Routine commits, refactor logs, session activity, release notes.
- Anything obvious from git, the code, or current AGENTS.md/state files.

## Guidance

- Keep entries brief — enough to reconstruct the reasoning.
- Link the relevant commits or tags, and the archive file that holds the detail.
- Archive older entries to `.agents/history/` when this file grows large.

## Entries

| Date | Decision | Rationale | Git ref |
| ---- | -------- | --------- | ------- |
| 2026-07-26 | **Adopted the agents-scaffold DOX framework** — lean root `AGENTS.md` plus demand-loaded `.agents/` state files; the beads tool-patch block was removed ([detail](history/dox-framework.md)) | Max signal density on every LLM call; the root rail is injected every call. | chore/agents-scaffold |
| 2026-07-26 | **Adopted SecretSpec as the primary credential source** (`secretspec.toml` + Go SDK); the vault stays as fallback and the pure `ETSI_USERNAME`/`ETSI_PASSWORD` env reads were removed ([detail](history/secretspec-adoption.md)) | Separates declaration from provisioning; keeps the no-CGO default build. | feat/secretspec |
| 2026-08-26 | **Switched release versioning from semver to CalVer `vYYYY.M.N`**; first CalVer release `v2026.8.1` ([detail](history/calver-versioning.md)) | Calendar versioning maps releases to ship dates; an app needs no semantic majors. | 8d9697b |
| 2026-09-18 | **Releases are built and published locally, not by CI** — `.gitlab-ci.yml` deleted; `mise run release` cross-compiles and uploads ([detail](history/local-release-pipeline.md)) | The forge has no usable runner, so a CI file is dead weight. | bbb2f7c, 601739d |
| 2026-09-18 | **Binary distribution went to the generic package registry**, with API-route asset links; the uploads endpoint is the one that cannot carry them ([detail](history/local-release-pipeline.md)) | The uploads endpoint rejects ~40 MB files; the web route 302s to sign-in. | 5bec688 |
| 2026-09-18 | **Per-user state moved to `~/.config/etsi-portal-tool/`** on every platform; the hardcoded TDoc source/contact defaults were removed ([detail](history/config-paths-and-profiles.md)) | The old path was a non-standard dotfile; the defaults leaked one identity. | 255386c |
| 2026-09-18 | **State is partitioned per profile** — `-p/--profile` selects an isolated identity, defaulting to the OS login name ([detail](history/config-paths-and-profiles.md)) | Delegates hold several accounts; ETSI throttles logins per source IP. | 8cc27c0, c75767c |
| 2026-10-04 | **Release pipeline hardened** — origin-sync precheck before tagging, deterministic conventional-commit changelog, post-publish download verification; glab evaluated and not adopted ([detail](history/local-release-pipeline.md)) | A push failure after tagging orphaned a tag; changelogs must be reproducible. | feat/release-notes-and-sync-prechecks |
| 2026-10-07 | **Documentation site on MkDocs Material; README reduced to a front door** (451 to 100 lines) ([detail](history/docs-site.md)) | The reference must not drift from the binary; the README is the short front door. | e8da307, 1487995 |
| 2026-10-07 | **Download cache** at `~/.cache/etsi-portal-tool/meetings/<YYYY-MM-DD>-<MeetingID>/`, checked before any network request ([detail](history/download-cache.md)) | Repeat runs re-scraped a whole committee (3399 docs, ~500 MB). | 0d6461f, 1024da8, dfefa4d |
| 2026-10-07 | **TDoc writes are not gated client-side** — the per-meeting `GetPermissions` gate was removed from create/edit/upload ([detail](history/tdoc-write-gating.md)) | Live evidence disproved the object-shaped permission model; the portal enforces writes. | 72062be |
| 2026-10-07 | **Per-meeting `manifest.json`** holds the derived UID to DL-ID to file mapping; the files on disk stay the source of truth ([detail](history/download-cache.md)) | A report workflow needed one canonical document record; docbox names cannot be reconstructed. | f0891d2 |
| 2026-10-07 | **A stale session diagnoses itself and a login must confirm** — `ErrLoginRedirect` replaces the transport error, and `Client.Login` verifies the session ([detail](history/login-and-session-hardening.md)) | A silent login failure saved an unauthenticated session and poisoned every later fetch. | 5661178 |
| 2026-10-07 | **mise install form** is the `[tools."gitlab:..."]` table with `api_url`; the inline form and `GITLAB_API_URL` do not work — documented recipe, not a repo commit; the form lives in the consumer's own mise config ([detail](history/mise-install-form.md)) - **superseded by the `github:` backend on 2026-12-10** | The consumer install path must track releases with no hardcoded URL. | — |
| 2026-10-07 | **Bitwarden credential support deferred to the backlog** — the in-tool `bw` wrapper is rejected; SecretSpec's own `bw://` provider already shells out ([detail](history/bitwarden-deferred.md)) | No duplicate upstream functionality; keep the default artifact dependency-free. | 125b7d9 |
| 2026-10-13 | **Session cookies are pinned to the ETSI SSO domain** (`.etsi.org`) ([detail](history/login-and-session-hardening.md)) | One login, two hosts: portal.etsi.org and docbox.etsi.org. | 78cda92 |
| 2026-10-13 | **chromedp added as a dependency, with `internal/scraper` and `debug render`** (retracted 2026-10-15) ([detail](history/browser-tooling.md)) | Browser as a discovery tool, not a runtime; no CGO (CDP over websocket). | 78cda92 |
| 2026-10-15 | **Browser tooling reversed: no in-product scraper, no analysis commands** — `chromedp` and `cdproto` dropped from `go.mod` ([detail](history/browser-tooling.md)) | A browser-testing stack already existed; the product ships capability, not diagnostics. | 4ca8189 |
| 2026-10-16 | **Revisions are a first-class capability** — `tdoc revise <id>` / `etsi_tdoc_revise` create the child revision (rN) and land on it, with no file bytes and no new write mechanism ([detail](history/tdoc-revisions.md)) | The portal refuses to re-point a contribution that already carries a payload, so a revision is the way to republish one. | feat/tdoc-revise |
| 2026-10-16 | **No portal write without explicit authorization for that change** — adding to an ended meeting's documents is agreed only within 2-3 weeks of it, and the tool warns rather than blocks ([detail](history/portal-write-authorization.md)) | A revision is a write and shows as recent portal activity; the boundary is a window, not a wall. | d337734, db93df1 |
| 2026-12-10 | **GitHub became the primary home; ETSI Forge is a push mirror** - the Go module path moved to `github.com/jr2804/etsi-portal-tool`, and `.github/workflows/release.yml` builds, publishes and mirrors every release ([detail](history/github-primary-migration.md)) | The forge has no usable CI runner; one build now feeds both release pages, and no consumer depends on the project yet | feat/github-primary |
| 2026-12-11 | **PyPI auto-publication added as a third release channel** — `scripts/build_wheels.py` repacks the 5 compiled `dist/` binaries into PEP 427 `.data/scripts/` wheels and `.github/workflows/release.yml` publishes via OIDC Trusted Publishing (empty environment; ADR 0015) | Lets users install via `uvx`/`uv tool`/`pip`/`mise pypi:` with zero Python wrapper overhead and without polluting `pyproject.toml` | — |
| 2026-12-11 | **Beads storage is Dolt on the GitHub origin (`refs/dolt/data`), not the forge** — `sync.remote` pointed at the forge mirror, which carries no Dolt data, so every `bd` command failed with `no beads database found` and `bd bootstrap` could not clone; the 16 JSONL issues were imported into embedded Dolt and pushed to `origin` | bd ≥ 1.3 keeps tracker history as a git ref; a mirror without that ref cannot be the backend, and the JSONL export had been stale since 2026-07-27 | main |
