# 0001 — Lean DOX framework instead of one verbose agent file

**Date**: 2026-07-26
**Status**: Accepted

## Context

The root `AGENTS.md` is injected into every agent call. The previous verbose
documentation-of-record diluted the signal that matters for the current task,
and agent tooling repeatedly tried to append its own managed sections to it.

## Decision

Keep a lean root `AGENTS.md` as the rails (one-sentence description, core
contract, project rules, child index) and move detail into demand-loaded
`.agents/` files (ONBOARDING, POLICIES, FILES, HISTORY, MAINTENANCE) plus a
child `AGENTS.md` per source subtree. Nothing may inject managed sections into
the root file.

## Consequences

### Positive

- Every call carries only the rules, not the full history.
- Subtree contracts live next to the code they govern.

### Negative / Trade-offs

- Contributors must walk the DOX chain (root → subtree) before editing.
- Structural changes require updating the owning `AGENTS.md` in the same change.
