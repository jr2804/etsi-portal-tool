# DOX — scripts

## Purpose

Standalone Python (plus a little bash and PowerShell) utility scripts for the
ETSI portal. **Python scripts are generally allowed here** — this directory is
the home for tooling that is not part of the shipped Go binary, including
browser-driven tracing and crawl/logging scripts. Current roles:

1. **Camoufox login bridge** — driven by the Go CLI's `auth login --browser` mode
   to authenticate against `portal.etsi.org`, bypass per-IP login rate limits,
   and extract all cookies (including `HttpOnly`) for import into the session.
2. **Browser tracing** — drives the portal UI through CDP to answer wire
   questions no plain HTTP client can (see the browser-tracing section below).
3. **Generators and release steps** — the CLI/MCP reference generators
   (`gen_*_reference.py`), the committee-registry generator
   (`gen_committees.go.js`) and the release scripts, all invoked by mise tasks.

`release_build.sh` (bash, not Python) is the release cross-compile step and owns
the list of target platforms; see the ownership table below and
`.agents/ONBOARDING.md` for the release flow.

These scripts are **not** part of the Go binary. Each Python script keeps a
PEP 723 header so it stays runnable on its own, while the repo-root `.venv`
(owner-provisioned, git-ignored) is the runtime for the browser-tracing
toolchain — see "Local Contracts".

## Ownership

| Responsibility | Owned by |
|----------------|----------|
| Login bridge: drive Camoufox, POST to `LoginEOL.ashx`, verify via `IsLoggedIn`, print Cookie header to stdout | `camoufox_login.py` |
| Browser trace (upload, specific): drive the contribution/upload flow through CDP (jev-ultrafast → `browser_harness`), inject the cached session, record pages/verdict under `tmp/trace-upload/` | `trace_upload.py` |
| Browser trace (generic): drive any page with an ordered `--click`/`--fill`/`--wait` list, record every request/response under `tmp/trace-flow/` | `trace_flow.py` |
| Form-field diff: compare two contributions' hidden fields through `tdoc show --json` | `diff_form_fields.py` |
| Debug-browser lifecycle for tracing: start/stop/status a CDP-enabled Chrome/Edge and publish its WebSocket URL | `browser_debug.ps1` (via `mise run browser` / `browser-stop` / `browser-status`) |
| Go side that locates and invokes the bridge script | `internal/cli/auth.go` → `authLoginViaBrowser()` / `resolveScript()` |
| Release cross-compile step (owns the target platform list) | `release_build.sh` |
| PyPI wheel packer: repacks the 5 compiled `dist/` archives into PEP 427 `.data/scripts/` binary wheels under `dist/wheels/` | `build_wheels.py` |
| Release changelog generator (deterministic, conventional-commit → Markdown) | `release_notes.py` |
| Release note text embedded by `release_build.sh` at build time | `release-readme.txt` (data, not a script) |
| HAR digester: parses a saved DevTools HAR into the request shape (the work-item chain's provenance; also used for externally supplied HARs) | `parse_har.py` |
| PWA icon generator (one-shot, Windows) — documented in `internal/web/AGENTS.md` | `gen_pwa_icons.ps1` |
| Reference generators: CLI and MCP docs from the built binary | `gen_cli_reference.py`, `gen_mcp_reference.py` |
| Committee-registry generator: parses tb.aspx TB selector → Go literals | `gen_committees.go.js` (node, stdin→stdout) |

**Audit, 2026-10-16.** Every file in this directory is referenced by a mise
task, the Go bridge (`internal/cli/auth.go`), a generator contract (a Go
comment documenting how the embedded data was produced), a DOX page, or the
release build. The only file nothing referenced was the pre-mise
`release.sh`, which `release_build.sh` + `mise run release` replaced — it was
removed. Re-run that check before deleting anything here: `git grep -l
--fixed-strings <name>` plus a grep of the mise task definitions.

## Browser tracing (`trace_upload.py`, `trace_flow.py`)

Browser-driven tracing lives here, in Python - never inside the Go binary.
The Go tool stays a clean client; when a wire question needs a real browser,
a script in this directory answers it and the finding is written into
`docs/architecture/portal-protocol.md` or the Go code.

- **Runtime:** the repo-root `.venv` (git-ignored) has `jev-ultrafast`
  installed; run with `.venv/Scripts/python.exe scripts/trace_upload.py`. The
  PEP 723 header also names the git source so `uv run` can rebuild it.
- **The daemon needs a browser exposing CDP.** `browser_harness` does not
  launch one on Windows here, so the browser is owned by a mise task:

  ```bash
  mise run browser         # start headless Chrome/Edge with --remote-debugging-port
  mise run browser-status  # port reachable? which CDP WebSocket URL?
  mise run browser-stop    # stop only the debug instances
  ```

  `mise run browser` writes the WebSocket URL to
  `<TEMP>/etsi-portal-tool-browser/ws.txt`, which `trace_upload.py` reads when
  `BU_CDP_WS` is not set — so the tracer needs no hand-set environment. The
  tasks match instances by debug port/profile and never touch a browser window
  the user opened normally. (The port's HTTP `/json/version` endpoint yields
  the WebSocket URL even where the browser prints nothing on stdout.)
- **Sessions:** the cached profile session
  (`~/.config/etsi-portal-tool/<profile>/session.json`) is injected as
  cookies, so no login happens and the IP rate limit is untouched. Recorded
  pages land under `tmp/` (git-ignored) - they carry personal data.
- **The capture is the point.** The tracer records the upload's own CDP traffic
  into `capture.json` beside the snapshots: the request line, query string and
  headers of every page/handler/postback exchange, the *shape* of each body (a
  multipart body is summarised per part — name, filename, content type, size) and
  the handler's own JSON reply. Document bytes are never written out. The staging
  handler's reply and the postbacks that carry the staged file are what describe
  the protocol, and they are readable only while their requests are alive, so the
  bodies are taken at each point where they still exist.
- **Staging is not a read: the page registers (and thereby PUBLISHES) on its own.**
  Attaching a file runs the control's upload and then the page's own success
  callback, `OnClientFileUploaded` → `updateFileName()` → a click on
  `btnReloadFileName`, which is the registration postback — the publish step
  (bd etsi-5xy, bd etsi-0ql). `--stage-only` therefore disarms that chain before it
  attaches anything (removes the trigger element, replaces `__doPostBack` with one
  that only records the attempt, blocks the upload page's postbacks at the network
  layer), **refuses to attach when the disarm fails**, and checks afterwards that no
  postback reached the page — it fails the run if one did. `--dry-run` attaches
  nothing at all, disarms the chain and proves the disarm by running the page's own
  trigger and showing that no request left the browser: use it for inspection work.
- **The upload page closes its own window when the postback is done.** It is a
  RadWindow in the portal's UI, and a tab opened over CDP really does close, so a
  snapshot of that tab afterwards hangs on a dead session: the tracer detects the
  closed target and reads the final state in a fresh tab.
- **Verdicts must be read off the page that owns the evidence.** The upload page
  never shows the attached file; the contribution page's file link does.
  Checking the wrong page produced a false negative once (bd etsi-bp6). A file link
  (or `hidLongName`) only says that a payload *exists*, though, so the verdict is
  read from the contribution's upload history, which gains a row only on a real
  attach (bd etsi-hro).

### Generic flow recorder (`trace_flow.py`)

`trace_upload.py` is hardcoded to the upload pages. `trace_flow.py` records any
page: `--url` alone navigates and observes, and `--click` / `--fill` / `--wait`
steps run in the order they are given. It records *every* request and response
after navigation (no URL allow-list), threads request→response by requestId, and
writes `flow.json`, `summary.md`, `final.html` and `final.json` under
`tmp/trace-flow/<timestamp>/`. `summary.md` puts the `.aspx`/`.svc`/`.ashx`
POSTs first with their field names, because that is the part a human reads.

- **The default run cannot write to the portal.** With no steps it only
  navigates, so its flow is a GET flow by construction. A `--click` or `--fill`
  step can make an ASP.NET page POST, so it is refused without `--allow-writes`,
  and the refusal prints the URL and method the step would have hit (from the
  form the control belongs to; a JS-driven control has no statically knowable
  target and says so). Only a plain `<a href>` — no `javascript:`, no
  `__doPostBack`, no onclick/onchange — counts as read-only; everything else is
  treated as a write. A refusal still writes the capture, and exits 2.
- **No document or file bytes are captured.** A multipart body is summarised per
  part (name, filename, content type, size) and a field value is kept only for
  the names the summary needs (`hid*`, `txt*`, `ddl*`, `chk*`, `rdo*`, `__EVENT*`),
  bounded at 2100 chars; `__VIEWSTATE` is only sized. Response bodies are kept
  for text-ish types only, bounded at 20000 chars with the full length noted.
- **Settle on the network, never on a guessed sleep.**
  `wait_for_network_idle()` from `browser_harness.helpers` cannot be used here:
  it drains the same one-shot event buffer the capture reads from, so calling it
  would discard the traffic being recorded. The script polls `drain_events()`
  itself until nothing is in flight and no event has arrived for 500 ms;
  `--settle` caps that wait.
- **Reach for this before writing another tracer.** A one-off script is only
  justified when the step list cannot express the interaction.

## Local Contracts

- **Python is allowed here, and each script is standalone.** No shared
  imports between scripts: a script declares what it needs in a PEP 723
  `# /// script` header (`requires-python` + `dependencies`) so
  `uv run scripts/<name>.py` works on its own. The repo-root `.venv` and
  `pyproject.toml` (owner-provisioned, `.venv/` is git-ignored) cover the
  browser-tracing toolchain — `jev-ultrafast` is GitHub-only
  (`git+https://github.com/browser-use/jev-ultrafast`) and cannot resolve from
  PyPI, so a script that needs it either uses that venv or names the git source
  in its PEP 723 header.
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
- **Reach for `trace_flow.py` before writing a new tracer:** `--url` plus
  `--click`/`--fill`/`--wait` answers most wire questions, and its capture
  already threads requests to responses.
- **Switching camoufox package:** to move from the alpha fork to the official
  stable build, change `cloverlabs-camoufox` → `camoufox` in every PEP 723
  header. Imports stay `from camoufox...` unchanged.
- These scripts are dev/diagnostic tooling, not shipped code. They may be
  removed once their findings are encoded in the Go portal client.
- Prefer Go (in `internal/portal/`) for any operation once the request format
  is known; keep Python here only for discovery / browser-only flows.

## Verification

- `mise run browser` / `browser-stop` / `browser-status` — the debug browser the
  tracing scripts attach to (see the browser-tracing section).
- `uv run scripts/<name>.py` runs (dependencies auto-install on first run).
- `uv run python -m py_compile scripts/*.py` — syntax check without a browser.
- `mise run pyreorder-check` — structural sort gate (exits 1 on any unsorted
  file). Replaces the legacy `clean-sort check` / `csort check` workflow;
  config lives at `.config/pyreorder.toml` (moved there in `d7d302e`), with
  `stepdown` strategy for functions/classes and `alpha` for enums.
- `mise run pyreorder-run` — apply structural sorting in place.
- Go build is unaffected by edits here: `go build ./...` (the bridge is
  invoked at runtime via `exec`, never compiled in).

## Child DOX Index

No child AGENTS.md files — this directory is a leaf node.
