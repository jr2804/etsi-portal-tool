# Agents-scaffold DOX framework

Adoption of the lean-`AGENTS.md` + demand-loaded `.agents/` convention.

Archived detail for `.agents/HISTORY.md`, which carries a one-line summary. Decision and rationale text is
preserved verbatim from the original entry; only line wrapping was reflowed.

## 2026-07-26 — Adopted the agents-scaffold DOX framework

**Decision.** Adopted agents-scaffold DOX framework: lean root `AGENTS.md` + `.agents/` demand-load files (ONBOARDING,
POLICIES, FILES, HISTORY, MAINTENANCE). Existing verbose DOX content moved into `.agents/`; beads tool-patch
block removed from root AGENTS.md per "No Patching" rule (legitimate workflow kept in `.agents/POLICIES.md`).

**Rationale.** Max signal density on every LLM call; root AGENTS.md is injected every call, so bloat dilutes signal.

**Git ref.** chore/agents-scaffold
