# DOX — scripts

## Purpose

Standalone Python utility scripts for the ETSI portal. Two roles:

1. **Camoufox login bridge** — driven by the Go CLI's `auth login --browser` mode
   to authenticate against `portal.etsi.org`, bypass per-IP login rate limits,
   and extract all cookies (including `HttpOnly`) for import into the session.
2. **Reverse-engineering probes** — one-off captures of the SPA's undocumented
   request formats (e.g. the `GetMeetings` payload) used to inform the Go
   portal client in `internal/portal/`.

`release_build.sh` (bash, not Python) is the release cross-compile step and owns
the list of target platforms; see `scripts/AGENTS.md` ownership table and
`.agents/ONBOARDING.md` for the release flow.

These Python scripts are **not** part of the Go binary and are **not** a Python
package. They run via `uv` with PEP 723 inline dependencies (no project-level
`pyproject.toml`, no `uv init`).

## Ownership

| Responsibility | Owned by |
|----------------|----------|
| Login bridge: drive Camoufox, POST to `LoginEOL.ashx`, verify via `IsLoggedIn`, print Cookie header to stdout | `camoufox_login.py` |
| Browser trace: drive the portal UI through CDP (jev-ultrafast → `browser_harness`), inject the cached session, record pages/verdict under `tmp/trace-upload/` | `trace_upload.py` |
| RE probe: capture `GetMeetings` request + response via route interception (non-headless, interactive) | `capture_meetings_payload.py` |
| RE probe: capture exact `GetMeetings` request body + headers via route interception (headless) | `intercept_meetings.py` |
| Go side that locates and invokes the bridge script | `internal/cli/auth.go` → `authLoginViaBrowser()` / `resolveScript()` |
| Release cross-compile step (owns the target platform list) | `release_build.sh` |
| Release changelog generator (deterministic, conventional-commit → Markdown) | `release_notes.py` |
| Committee-registry generator: parses tb.aspx TB selector → Go literals | `gen_committees.go.js` (node, stdin→stdout) |

## Browser tracing (`trace_upload.py`)

Browser-driven tracing lives here, in Python - never inside the Go binary.
The Go tool stays a clean client; when a wire question needs a real browser,
a script in this directory answers it and the finding is written into
`docs/architecture/portal-protocol.md` or the Go code.

- **Runtime:** the repo-root `.venv` (git-ignored) has `jev-ultrafast`
  installed; run with `.venv/Scripts/python.exe scripts/trace_upload.py`. The
  PEP 723 header also names the git source so `uv run` can rebuild it.
- **The daemon needs a browser exposing CDP.** `browser_harness` does not
  launch one on Windows here; start Edge/Chrome with a debugging port and
  point `BU_CDP_WS` at it:

  ```powershell
  Start-Process msedge.exe -ArgumentList '--headless=new','--remote-debugging-port=9333',"--user-data-dir=$env:TEMP\jev-cdp-profile",'about:blank'
  $v = Invoke-RestMethod http://127.0.0.1:9333/json/version
  $env:BU_CDP_WS = $v.webSocketDebuggerUrl
  ```

  (The port's HTTP endpoint yields the WebSocket URL even where the browser
  prints nothing on stdout - reading the port back is the reliable way.)
- **Sessions:** the cached profile session
  (`~/.config/etsi-portal-tool/<profile>/session.json`) is injected as
  cookies, so no login happens and the IP rate limit is untouched. Recorded
  pages land under `tmp/` (git-ignored) - they carry personal data.
- **Verdicts must be read off the page that owns the evidence.** The upload
  page never shows the attached file; the contribution page's file link does.
  Checking the wrong page produced a false negative once (bd etsi-bp6).

## Local Contracts

- **No Python project.** Each script declares its dependencies inline via a
  PEP 723 `# /// script` header (`requires-python` + `dependencies`). Do **not**
  add a root `pyproject.toml` or run `uv init` — that would duplicate the
  dependency declaration and collide with the Go module name. Run with
  `uv run scripts/<name>.py`.
- **Camoufox package reconciliation** (a recurring source of confusion):
  - **Install name** is `cloverlabs-camoufox` — the alpha fork with advanced
    fingerprint spoofing, chosen for evading ETSI rate limits.
  - **Import name** is `from camoufox...` — identical for *both* the official
    `camoufox` package and the `cloverlabs-camoufox` fork.
  - **`camoufox-browser` is unrelated** — a third-party CLI by a different
    author that does **not** provide the `camoufox` module. Never use it.
- **Go→Python bridge contract:** `camoufox_login.py` takes `<username>
  <password>` as argv, prints diagnostics to **stderr**, and prints **only**
  the `Cookie:` header string to **stdout** on success. `internal/cli/auth.go`
  runs `uv run <resolved-path> <u> <p>`.
- **Cross-platform paths:** use `tempfile.gettempdir()`, never hardcoded
  `/tmp/...` (breaks on Windows). All scripts already follow this.
- **stdout discipline:** bridge/consumed scripts keep stdout machine-readable;
  everything human-facing goes to stderr. (`release_notes.py` is an exception
  on purpose: its stdout IS the product — the Markdown changelog the release
  task redirects into the notes file.)
- **Encoding on Windows:** scripts that touch git output or non-ASCII text
  must pin `encoding="utf-8"` on subprocess pipes AND
  `sys.stdout.reconfigure(encoding="utf-8")` — cp1252 mangles emoji/dashes in
  commit subjects both coming in and going out (verified:
  `release_notes.py` initially crashed on `🔧`/`—` bytes).
- **Node maintenance scripts** (e.g. `gen_committees.go.js`) read stdin and
  write Go source to stdout — run them with `node`, no project dependencies.
  They regenerate data blocks embedded in `internal/`; re-run them when the
  upstream portal data changes, then rebuild.
- **Runtime dependency:** a Camoufox-compatible browser is fetched by the
  `camoufox` package on first use. It is **not** needed to edit or syntax-check
  the scripts.

## Work Guidance

- **New standalone script:** add a PEP 723 header (`requires-python` +
  `dependencies`), keep stdout machine-clean if it will be consumed by Go.
- **Switching camoufox package:** to move from the alpha fork to the official
  stable build, change `cloverlabs-camoufox` → `camoufox` in every PEP 723
  header. Imports stay `from camoufox...` unchanged.
- These scripts are dev/diagnostic tooling, not shipped code. They may be
  removed once their findings are encoded in the Go portal client.
- Prefer Go (in `internal/portal/`) for any operation once the request format
  is known; keep Python here only for discovery / browser-only flows.

## Verification

- `uv run scripts/<name>.py` runs (dependencies auto-install on first run).
- `uv run python -m py_compile scripts/*.py` — syntax check without a browser.
- `mise run pyreorder-check` — structural sort gate (exits 1 on any unsorted
  file). Replaces the legacy `clean-sort check` / `csort check` workflow;
  config lives at `pyreorder.toml` at the repo root, with `stepdown` strategy
  for functions/classes and `alpha` for enums.
- `mise run pyreorder-run` — apply structural sorting in place.
- Go build is unaffected by edits here: `go build ./...` (the bridge is
  invoked at runtime via `exec`, never compiled in).

## Child DOX Index

No child AGENTS.md files — this directory is a leaf node.
