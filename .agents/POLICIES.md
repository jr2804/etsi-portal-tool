# AGENTS.md — POLICIES

Always applicable. Boundaries, priorities, verification, checklist.

## Priorities

Correctness, evidence, safety, minimal changes, consistency, performance — in that order.

## Boundaries

- NEVER fabricate paths, commits, APIs, config keys, env vars, test results, or
  benchmark numbers. If you don't know, say so.
- NEVER guess at command names, flags, or paths. Read source or run `--help`.
- NEVER add secrets, API keys, or tokens to files. Use env vars or the vault.
- NEVER run destructive commands (`rm -rf`, `git reset --hard`, `git push --force`)
  without explicit confirmation.
- NEVER write to the portal without explicit authorization for that change; adding to an ended meeting's documents is agreed only within 2-3 weeks of it.
- NEVER delete or move files without explicit instruction.
- NEVER create temp files in project root. Use dedicated temp dir.
- NEVER log or print vault passphrases or plaintext passwords.
- NEVER put real personal data in tracked files: fixtures, doc examples, CLI/MCP
  help and ADR prose use synthetic values only (`example.org`, the `555` phone
  range, invented portal IDs), copying a real payload's *shape* from a gitignored
  HAR, never its values. Live find 2026-10-14 (bd etsi-afm).

## Change constraints

- Minimal, surgical edits. Preserve existing style.
- No unrelated refactoring while fixing a bug.
- When changing tests, update only directly affected tests.
- New dependencies, code-quality tooling, patterns, and value-object rules need
  explicit instruction — see root `AGENTS.md`; the project is deliberately low-dep.
- Bulk or repetitive changes go through an idempotent script, not by hand.

## DOX authoring (keep AGENTS.md and `.agents/` lean)

- **Where a rule lives.** The **highest tier that fully applies**: all work in the
  project → this file (default); one subtree only → that subtree's `AGENTS.md`.
- **Reference, don't restate.** A rule appears in **exactly one file**; every other
  mention is a pointer line ("see `.agents/FILES.md`"), never a copy.
- **Rule first, rationale second, never third.** A DOX line *is* the rule; add one
  short clause when the rationale is costly to rediscover. Explanations and code
  pairs belong in a skill or `docs/`, linked once.
- **No tree views.** `rg --files | tree-cli --fromfile` on demand.
- **No history in AGENTS.md files.** Only decisions costly to rediscover —
  `.agents/HISTORY.md`, overflow in `.agents/history/` (version-controlled).
- **No TODO lists.** Use `bd` (beads).
- **No stale text.** State files describe current contracts; delete what no longer
  applies instead of appending — `.agents/HISTORY.md` is the only exception.
- **Size budget:** `.agents/` files ≤ **120 lines** (always-injected context),
  subtree `AGENTS.md` ≤ **250 lines** (cumulative). Over budget means restating
  instead of pointing, or hoarding rationale — cut first, split last.

## Implementation plans

- New work starts as a plan under `.agents/plans/<name>/` — phase-numbered
  (`01-sub-feature.md`), gitignored, never committed.
- When a plan ships, consolidate it into `.agents/history/<date>.md`
  (implementation date) and delete the plan directory.
- Shipped user-facing docs go in `docs/` and ARE committed.

## Parallel work (several sessions on one repository)

- **Work in your own worktree** (`git worktree add` off `origin/main`); never
  checkout, merge or rebase the shared tree while peers run in it.
- **Stage explicit paths.** `git add <path> …`, never `git add -A` or `git add .`:
  in a stale worktree, `-A` stages other sessions' copies of files you never touched.
- **The repo-wide linter is not yours.** After `mise run format-md`,
  `git checkout --` every out-of-scope file it touched *before* staging.
- **Verify before and after landing:** `git diff origin/main...<branch> --stat`
  before your push, and `git diff <previous-main-tip>..<new-main-tip> --stat`
  after — both list only your files. A linear landing leaves no merge commit to
  inspect, so the post-landing diff replaces the merge-delta check that caught
  silent reverts.
- **Land linearly — no merge commits.** `git rebase origin/main` (already-applied
  commits drop out; the "skipped previously applied commit" warning is correct),
  then `git push origin HEAD:main`; if rejected, a peer landed first — fetch,
  rebase, retry.

## Feature-surface alignment

- **CLI, web GUI/HTTP API, and MCP tools always align.** Every portal capability
  lives in `internal/portal` as the single core; the surfaces are wired in the
  same change, or the deviation is recorded in the owning `AGENTS.md`.
- Feature-parity gaps found later are filed as `bd` issues immediately, not drift.

## ETSI portal specifics

- **Logins are throttled** (~1-2 per 5-15 min per source IP): reuse the cached
  session — never re-login per command. Credential sources: `.agents/FILES.md`.

## Code quality

- **SRP** — one reason to change per module/function. If a name needs "and", split it.
- **DRY** — check whether one exists before adding; extract on the *third*
  occurrence (Rule of Three), not earlier.
- **Redundant code** — remove dead branches, unreachable conditions and unused
  params/imports before finishing.
- **Duplication vs. abstraction** — prefer a little duplication over the wrong
  premature abstraction.
- Go: idiomatic, godoc comments on exported symbols, `gofmt`-clean; project-specific
  standards live in child `AGENTS.md`.

## Completion checklist

- Change solves the stated problem; relevant validation ran (or gaps stated).
- No unintended side effects; no secrets exposed.
- Closeout: DOX pass — update the nearest owning `AGENTS.md` for any contract
  change; report docs intentionally left unchanged, and why.

## Verification

`mise run build && mise run vet && mise run test` (see `.agents/ONBOARDING.md`).
Every mutation must be followed by an automated check proving it succeeded.

## Response format

Concise and specific: no filler or restated requirements; answer direct questions
directly. For analysis: findings, references, conclusion, caveats.
