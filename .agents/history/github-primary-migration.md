# GitHub primary, ETSI Forge mirror (2026-12-10)

## What changed

- `origin` is now `github.com/jr2804/etsi-portal-tool`; the ETSI Forge
  project is the `forge` remote and receives a mirror push.
- The Go module path moved from `forge.etsi.org/reimes/etsi-portal-tool` to
  `github.com/jr2804/etsi-portal-tool` (breaking; approved, no consumers).
- `.github/workflows/release.yml` replaces `build-release.yml`: a tag push
  resolves the tag to its commit, applies the `[skip release]` rule and the
  version guard, runs the tests, builds the five archives once, attaches
  them to a GitHub Release, then mirrors branch + tag + archives to the
  Forge generic registry.
- `mise run release` stops at the tag push.

## Why

The forge has no usable CI runner, so ADR 0006 moved the build onto a
workstation. The old GitHub mirror built binaries on runners but published
them to the Forge - two homes, one build, and a workflow that ran whether
or not a release was wanted. Now one build feeds both release pages and
the skip rule has a home.

## Consequences

- The mirror job needs the GitHub secret `FORGE_MIRROR_TOKEN` (a forge
  GitLab PAT with `api` scope); without it the Forge falls behind.
- The mirror pushes the branch and the released tag, not the whole tag set:
  the two tags that only ever existed on GitHub would otherwise become
  Forge tags for versions that were never released there.
- The two repositories are mirrored by push, not by a two-way sync.
- Git pushes authenticate with `Authorization: Basic` (`oauth2:<token>`),
  not with the API's `PRIVATE-TOKEN` header: with the latter the push stays
  unauthenticated and git aborts asking for a username on a non-tty runner.
  Both mirror jobs preflight the token against `/api/v4/user` so a missing or
  under-scoped secret fails with a clear message instead.
