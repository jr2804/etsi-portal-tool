# AGENTS.md — MAINTENANCE

How to keep `.agents/` files current.

## Process

1. When a rule changes, update the owning file — never another file.
2. When adding a new state file or directory under `.agents/`, add it to the
   index table in root `AGENTS.md` and to **File update triggers** below.
3. After any `.agents/` change, check the index for stale entries.

## Principles

- **Single source of truth.** Each rule lives in exactly one file. The tier,
  pointer, rationale and size rules are in **DOX authoring**
  (`.agents/POLICIES.md`) — consult it on every DOX change.
- **AGENTS.md is an index.** It points to `.agents/` files, does not replace them.
- **No logbooks.** State files describe current contracts; git owns history.
- **No tree figures.** Use `rg --files | tree-cli --fromfile` on demand.

## File update triggers

| File / Dir       | Update when                                                 |
| ---------------- | ----------------------------------------------------------- |
| `ONBOARDING.md`  | Project structure, tooling, or entry points change          |
| `POLICIES.md`    | Boundaries, priorities, or verification change              |
| `FILES.md`       | Path constants, config keys, or naming conventions change   |
| `TOOLS.md`       | A tool, MCP server, skill, or CLI is added, removed, changed |
| `HISTORY.md`     | Notable decision made or resolved                           |
| `history/`       | HISTORY.md overflow, or a decision or plan is archived      |
| `plans/`         | New work starts as a plan, or a plan is retired             |
| `MAINTENANCE.md` | Maintenance procedures, triggers, or principles change      |

## Subtree AGENTS.md files

Subtree `internal/*/AGENTS.md` and `docs/AGENTS.md` files own their own local
contracts and Child DOX Index. When a package or docs boundary changes, update
both the subtree file and the root Child DOX Index.
