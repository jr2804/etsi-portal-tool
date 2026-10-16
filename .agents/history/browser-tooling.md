# Browser tooling (added, then reversed)

An in-product chromedp scraper was built and then deliberately retracted.

Archived detail for `.agents/HISTORY.md`, which carries a one-line summary. Decision and rationale text is
preserved verbatim from the original entry; only line wrapping was reflowed.

## 2026-10-13 — chromedp added; `internal/scraper` and `debug render` built

**Decision.** **chromedp (v0.21.0) added as a dependency; internal/scraper + debug render built.** The portal increasingly
ships SPA shells whose data arrives via XHR; rendering once in headless Chromium (Edge/Chrome auto-detected)
reveals the endpoint, after which the HTTP client calls it directly. The owner explicitly asked for library
research after the participants-list hunt closed every plain-HTTP route.

**Rationale.** Browser as discovery tool, not runtime; no CGO (CDP over websocket); dev-aid scope (not in the MCP surface).

**Git ref.** 78cda92

## 2026-10-15 — Browser tooling reversed

**Decision.** **Browser tooling reversed: no in-product scraper, no analysis commands.** The 2026-10-13 decision (chromedp
dependency, `internal/scraper`, `debug render`) is retracted. The owner pointed out that a browser-testing
stack was already available in the environment (obscura), so building and vendoring our own CDP driver
"re-invented the wheel" and put a dev aid into the shipped product. Removed: `internal/scraper/` (+ its
AGENTS.md), the `debug` command (`debug fetch`, `debug render`), the `form` command (`form test`,
`form submit`), the `contrib` command, and the ad-hoc `cmd/probe` + `cmd/debug_endpoints` binaries; go.mod
drops `chromedp` and `cdproto`. The participants endpoint they were written to find was captured instead from
an owner DevTools HAR and shipped as a plain HTTP call (`internal/portal/participant.go`, bd etsi-afm).
`diagnose` stays — it is a user-facing login/session report, not a reverse-engineering aid. Rule: the tool
carries no analysis/RE surface; browser discovery happens outside the product.

**Rationale.** Owner: browser engines are external tools; the product ships capability, not diagnostics. Discovery is a
one-shot external step, the endpoint is the artifact.

**Git ref.** 4ca8189
