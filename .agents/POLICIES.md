# AGENTS.md — POLICIES

Always applicable. Boundaries, priorities, verification, checklist.

## Priorities

1. Correctness
2. Evidence
3. Safety
4. Minimal changes
5. Consistency
6. Performance

## Boundaries

- NEVER fabricate paths, commits, APIs, config keys, env vars, test results, or
  benchmark numbers. If you don't know, say so.
- NEVER guess at command names, flags, or paths. Read source or run `--help`.
- NEVER add secrets, API keys, or tokens to files. Use env vars or the vault.
- NEVER run destructive commands (`rm -rf`, `git reset --hard`,
  `git push --force`) without explicit confirmation.
- NEVER delete or move files without explicit instruction.
- NEVER create temp files in project root. Use dedicated temp dir.
- NEVER commit to `main` **without judgment**: substantial or multi-commit work
  needs a feature branch (`--no-ff` merge); trivial fixes, docs, and config
  tweaks may land directly on main (relaxed 2026-10-04 by owner).
- NEVER log or print vault passphrases or plaintext passwords.
- NEVER put real personal data in the repository. Portal rosters, work-item
  rapporteurs, TDoc contacts and any other ETSI record identify real people
  (names, e-mail, phone, organisation, registration/presence timestamps): they
  may appear in gitignored captures under `tmp/`, never in tracked files.
  Test fixtures, doc examples, CLI/MCP help strings and ADR prose use synthetic
  values only — `example.org` mail, the `555` phone range, invented portal IDs
  (`12345`, `1000001`), invented organisations. When a fixture must mirror a
  real payload's shape, copy the shape from a gitignored HAR and replace every
  value. Found live 2026-10-14 (bd etsi-afm): a fixture pasted a real roster row
  (name, e-mail, mobile, org) straight from the capture.

## Change constraints

- Minimal, surgical edits. Preserve existing style.
- No new dependencies without explicit instruction (project is deliberately
  low-dep; CGO is forbidden).
- No unrelated refactoring while fixing a bug.
- When changing tests, update only directly affected tests.
- Bulk/repetitive changes must be done via a script, not by hand. Scripts must
  be idempotent (check state before mutating) and followed by a verification run.

## Feature-surface alignment

- **CLI, web GUI/HTTP API, and MCP tools must always align.** Every portal
  capability lives in `internal/portal` as the single core; CLI, web GUI, and
  MCP tools are surfaces over that core. A feature landing in one surface must
  be wired into the others in the same change — or the deviation is recorded
  in the owning `AGENTS.md` with a reason.
- Feature-parity gaps discovered later are filed as `bd` issues immediately,
  not left as silent drift.

## Parallel work (several sessions on one repository)

Multiple sessions may work this repository at once; these are not optional:

- **Stage explicit paths.** `git add <path> …`, never `git add -A` or
  `git add .`. In a worktree cut before another session's commit, `-A` silently
  stages the *stale* copies of files you never touched.
- **The repo-wide linter is not yours.** `mise run format-md` reformats the
  whole tree. After running it, `git checkout --` every file it touched outside
  your scope *before* staging: reformatting is a content change, and committing
  it makes your branch look like the authority for someone else's files.
- **Verify the delta before pushing.** `git diff origin/main...<branch> --stat`
  before landing, and `git diff <merge>^1 <merge> --stat` after creating a merge,
  must list only the files you intended. A merge can silently revert a peer's
  work: the strict docs build only covers site pages and the Go gates only cover
  code, so neither sees a vanished README or a reverted DOX file.
- Work in your own worktree (`git worktree add`); the shared tree stays on
  `main` for merges and pushes.

## Code quality

Universal defaults. Project-specific standards live in child `AGENTS.md`.

- **SRP** — one reason to change per module/function. If a name needs "and",
  split it.
- **DRY** — before adding a function/constant/config block, check whether one
  already exists. Extract on the *third* occurrence (Rule of Three), not earlier.
- **Redundant code** — remove dead branches, unreachable conditions, and unused
  params/imports before finishing.
- **Duplication vs. abstraction** — prefer a little duplication over the wrong
  premature abstraction.
- No new code-quality tooling, patterns, or value-object rules by default — opt
  in per project.
- Go: idiomatic, godoc comments on exported symbols, `gofmt`-clean.

## ETSI portal specifics

- **Rate limits:** ETSI throttles ~1-2 logins per 5-15 min per source IP.
  Reuse the cached session; do NOT re-login on every command.
- **Session cache:** `~/.config/etsi-portal-tool/<profile>/session.json` — reuse it.
- **Credentials:** provision via **SecretSpec** (`secretspec.toml` + provider),
  falling back to the Argon2id + AES-256-GCM vault at
  `~/.config/etsi-portal-tool/<profile>/vault.enc`, or browser Cookie header import. Pure
  `ETSI_USERNAME`/`ETSI_PASSWORD` env-var reads were removed when SecretSpec
  was adopted — do not reintroduce them.

## Completion checklist

- Change solves the stated problem
- Relevant validation ran (or gaps explicitly stated)
- No unintended side effects introduced
- No secrets added or exposed

## Content rules (keep AGENTS.md lean)

- **No tree views.** Generate on demand with `rg --files | tree-cli --fromfile`.
- **No history.** Git log has it. Only record decisions costly to rediscover
  (in `.agents/HISTORY.md` with commit refs).
- **No TODO lists.** Use `bd` (beads) for task tracking.

## Verification

```bash
mise run build    # go build ./...   — must compile without errors
mise run vet      # go vet ./...      — must pass
mise run test     # go test ./...     — must pass (when tests exist)
```

Every mutation must be followed by an automated check proving it succeeded.

## Response format

Concise and specific. No filler, intros, or restated requirements. Answer
direct questions directly. For review/debugging/analysis: findings with
references, conclusion, approach. Mention caveats.

## Closeout

1. Run verification
2. DOX pass — update nearest owning `AGENTS.md` for any contract change
3. Report docs intentionally left unchanged and why
