# skills/

Agent skills for the etsi-portal-tool project. Each skill is a
self-contained directory: a `SKILL.md` (with YAML frontmatter), plus
optional `references/` (docs loaded on demand), `assets/` (files used
in output — templates, examples), `evals/` (eval definitions used by
the `skill-creator` loop) and `tools/` (executable helpers the skill's
workflow calls — currently only `etsi-meeting-report`'s Python agenda
pipeline; its `.gitignore` keeps local working data out of the tree).

## Conventions

- **Naming:** `etsi-<domain>` in kebab-case (e.g. `etsi-portal-tool`,
  `etsi-meeting-report`). Match the domain the skill covers.
- **Frontmatter:** every `SKILL.md` MUST carry a YAML frontmatter with at
  minimum `name` (matching the directory) and `description` (the primary
  triggering mechanism — make it specific and "pushy" so the agent picks
  the skill up reliably; include both what it does and the user phrasings
  that should trigger it). Optional `compatibility` lists required tools /
  assets.
- **Pointer principle:** skills reference other skills rather than
  duplicating their content. If a skill needs CLI command reference, point
  at `etsi-portal-tool`; if it needs Word I/O mechanics, point at
  `officecli-docx`.
- **References vs assets:** `references/*.md` is markdown loaded into the
  agent's context as needed. `assets/*` is a binary / file payload (a
  Word template, an anonymised prior report) used in the output, not loaded
  as text. Binary assets must be name-free: a real report, roster or contact
  list carries personal data and must never be committed (see
  `.agents/POLICIES.md`). TODO / placeholder assets get a `README.md`
  inside the directory explaining what's expected.
- **Scrubbing a `.docx`:** replace on the **concatenated `w:t` text**, never
  the raw XML — Word splits a name across `w:r` runs
  (`<w:t>Pinar Er</w:t><w:t>ü</w:t><w:t>rk</w:t>`), so a raw-XML replace and a
  raw-XML check both miss it silently. Concatenate each `w:p`'s `w:t` values
  to get the visible paragraph text, replace there, redistribute into the
  covering runs, then verify by scanning the same concatenated text. Keep the
  zip entry list unchanged and re-scan case-insensitively.
- **Related skills:** every skill ends with a "Related skills" pointer,
  and every new skill is added to `skills/etsi-portal-tool/SKILL.md`'s
  Related skills list (it's the central hub for portal-facing workflow
  skills).

## Authoring

The `skill-creator` skill (env-level) owns the full create → test →
iterate loop (drafting, eval queries, description optimization,
benchmarking). For a first scaffold, follow its frontmatter / anatomy
guidance and its "Principle of Lack of Surprise" (no malware, no
unauthorized-access facilitation). Then iterate via real usage.

## Skills in this directory

| Skill | Purpose |
|---|---|
| `etsi-portal-tool/` | CLI + MCP command reference for the etsi-portal-tool binary: auth, committees, meetings, documents, TDocs, registration, work items. The central hub other portal-facing skills point at. |
| `etsi-meeting-report/` | Prepare, conduct and document ETSI TC meetings — draft the meeting report (agenda + schedule matrix + per-document statuses). Composes `etsi-portal-tool` (reads/writes) and `officecli-docx` (Word I/O). |
