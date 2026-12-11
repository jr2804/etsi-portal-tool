# AGENTS.md — TOOLS

State file: inventory of development tooling — CLIs, MCP servers, skills,
runtimes, and project scripts. Demand-loaded like every state file; keep it
current (see `.agents/MAINTENANCE.md`).

## Rules

- Use an existing tool before adding a new one. No new tools, MCP servers,
  skills, or dependencies without explicit instruction (`.agents/POLICIES.md`).
- Each tool appears exactly once, in its primary table.
- Tables describe current usage — delete rows when tools leave; not a log.

## CLI tools & runtimes

| Tool | When | Purpose |
| ---- | ---- | ------- |
| mise | build, test, toolchain | task runner + tool pins (`.config/mise/`) |
| bd (beads) | task tracking, blockers | Embedded Dolt tracker (`.beads/`), history on the GitHub `origin` ref `refs/dolt/data`: fresh clone `bd bootstrap && bd hooks install`; `bd ready`, `bd show`, `bd update --claim`; `bd sync` after edits. Pinned to 1.3.4 in `.config/mise/config.toml`: 1.4.0 exits with "CPU ISA level is lower than required" on this hardware and blocks the git hooks |
| uv | Python scripts, docs | PEP 723 `scripts/*.py` without a venv; `uv run` |
| Go 1.27.2 (exact pin) | all Go work | build/vet/test, `GOTOOLCHAIN=local`, no CGO |
| rumdl | markdown lint/format | `mise run format-md`, config `.config/rumdl.toml` |
| pyreorder | Python module order | `mise run pyreorder-check`, config `.config/pyreorder.toml` |
| ruff, ty, codespell | Python lint, types, spelling | dev features, invoked directly |
| rg + tree-cli | finding files | `rg --files \| tree-cli --fromfile` for a tree view |
| glab | forge releases, issues | GitLab CLI against `forge.etsi.org` (host `subfolder: rep`) |
| gh | GitHub releases, PRs | GitHub CLI; `origin` is the GitHub repo, `forge` the ETSI mirror |
| obscura | browser work | stealth browser/CDP; preferred over in-product scraping |
| ketch | web research | search, code, docs, scrape, crawl |
| codegraph | code navigation | symbol and call-graph queries over an indexed graph |
| camoufox | portal login bridging | `scripts/camoufox_login.py` feeds `auth login --cookies` |
| jev-mcp, jev-browser | typed judgments, browser actions | npm dev features registered in `.config/mise/` |

## MCP servers

| Server | When | Purpose |
| ------ | ---- | ------- |
| beads | task tracking | the bd issue graph as typed tools |
| codegraph | code questions | symbol search, callers/callees, impact |
| ketch | research | web search, scrape, crawl |
| jev, jev_browser | judgments, real sites | typed classification and driven browsing |
| obscura | browser automation | stealth browsing and screenshots over MCP |
| etsi-portal-tool (product) | agent access to the portal | `etsi-portal-tool mcp` — the shipped stdio server, not a dev aid |

## Skills

| Skill | When | Purpose |
| ----- | ---- | ------- |
| etsi-portal-tool | working this repo | project skill: commands, conventions (`skills/`) |
| etsi-meeting-report | ETSI meeting reports | report pipeline + references (`skills/`) |
| vendored set | language, docs, quality tasks | `mise run add-skills`, driven by `.config/mise/data/skills.csv` |

## Project scripts & tasks

| Command | Purpose |
| ------- | ------- |
| `mise run build` / `vet` / `test` | the Go verification gates |
| `mise run docs` / `docs-serve` / `docs-gen-reference` | strict site build; live reload; regenerate CLI/MCP reference from the binary |
| `mise run release` / `release-check` / `build-release` / `publish-release` | CalVer release path; the tag push triggers the GitHub release workflow |
| `mise run browser` / `browser-status` / `browser-stop` | CDP debug browser for portal work |
| `mise run add-skills` / `add-mcp-servers` | re-sync skills and MCP registrations from the CSV data |
| `uv run scripts/*.py` | repo scripts — inventory and rules: `scripts/AGENTS.md` (HAR parsing, upload trace, generic flow recorder `trace_flow.py`, reference generators) |

Tool pins and dev features are declared in `.config/mise/config.toml` and
`.config/mise/data/*.csv`; path facts live in `.agents/FILES.md`.
