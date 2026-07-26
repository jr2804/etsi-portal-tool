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

| Date       | Decision                                                                                                                                                                                                                                                                                                                            | Rationale                                                                                             | Git ref               |
| ---------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- | --------------------- |
| 2026-07-26 | Adopted agents-scaffold DOX framework: lean root `AGENTS.md` + `.agents/` demand-load files (ONBOARDING, POLICIES, FILES, HISTORY, MAINTENANCE). Existing verbose DOX content moved into `.agents/`; beads tool-patch block removed from root AGENTS.md per "No Patching" rule (legitimate workflow kept in `.agents/POLICIES.md`). | Max signal density on every LLM call; root AGENTS.md is injected every call, so bloat dilutes signal. | chore/agents-scaffold |
