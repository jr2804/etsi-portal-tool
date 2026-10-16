# Local release build and distribution

Releases are built and published locally, through the generic package registry.

Archived detail for `.agents/HISTORY.md`, which carries a one-line summary. Decision and rationale text is
preserved verbatim from the original entry; only line wrapping was reflowed.

## 2026-09-18 — Releases built and published locally, not by CI

**Decision.** **Releases are built and published locally, not by CI.** Verified the forge has no usable runner (21
pipelines, zero jobs ever picked up — all `stuck_or_timeout_failure`/`canceled`) and the GitHub mirror repo
referenced by the release task does not exist. Deleted `.gitlab-ci.yml`; `mise run release` now cross-compiles
via `scripts/release_build.sh` and uploads with `publish_forge.py`.

**Rationale.** No runner will ever pick the pipeline up, so a CI file is dead weight; also removed three copies of the
target-platform list.

**Git ref.** bbb2f7c, 601739d

## 2026-09-18 — Binary distribution via the generic package registry

**Decision.** **Binary distribution: the generic package registry, with API-route asset links.** An earlier assumption here
— "this forge has no package registry" — was **wrong**: `v0.1.0` shipped all five binaries through it.
`POST /projects/:id/uploads` is the endpoint that does not work (HTTP 413 `entity is too large` for ~40 MB
files), and it was that wrong assumption which put the publish step on it. Rewrote `publish_forge.py` to
`PUT /projects/:id/packages/generic/...`; asset links use
`/api/v4/projects/reimes%2Fetsi-portal-tool/packages/generic/...` because the web `/-/packages/generic/...`
route 302s to the sign-in page even for a public project. Verified by downloading every asset anonymously and
matching SHA-256 against the published checksums.

**Rationale.** The uploads endpoint cannot carry the artifacts; the generic registry already carried them for `v0.1.0`.

**Git ref.** 5bec688

## 2026-10-04 — Release pipeline hardening

**Decision.** **Release pipeline: origin-sync precheck, deterministic changelog, post-publish download verification.**
`mise run release` now syncs with `origin/main` *before* tagging (pushes unpushed local commits; aborts when
behind — previously a stale local main would fail the push *after* commit+tag, orphaning the tag), renders a
deterministic conventional-commit changelog via `scripts/release_notes.py` (grouped
Added/Fixed/Changed/Docs/Internal, merge commits excluded, emoji-prefix-tolerant, UTF-8 pinned both directions
for Windows cp1252) as the release description, and after publishing anonymously re-downloads one binary to
verify its SHA-256. **glab evaluated and deliberately not adopted yet**: probe found
`glab release upload --use-package-registry` exists (same registry route), but forge.etsi.org is
unauthenticated in glab on this machine, `GITLAB_HOST` defaults to forge.3gpp.org (misroutes every call), and
glab's link-URL shape on this forge is unverified (the web-route 302-to-sign-in bug `publish_forge.py` works
around). Migration is a follow-up once `glab auth login --hostname forge.etsi.org` is done and one release
verifies glab's links.

**Rationale.** A push failure after tagging orphans the tag; changelogs must be reproducible (no LLM in the release path);
unverified link shapes risk breaking public downloads that were explicitly fixed on 2026-09-18.

**Git ref.** feat/release-notes-and-sync-prechecks
