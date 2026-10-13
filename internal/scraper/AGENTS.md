# internal/scraper

Headless-Chromium (chromedp) rendering for JavaScript-driven portal pages.

## Purpose

- A share of the ETSI portal ships as SPA shells: the server HTML carries no data;
  XHR/fetch calls made by JavaScript deliver it. `scraper.Render` loads a page once
  in a headless browser (with the profile's portal session cookies injected) and
  returns the rendered DOM plus **every network request the page made** — which is
  how an SPA's data endpoint is discovered. Once the endpoint is known, the portal
  client calls it directly; the browser is the discovery tool, not the runtime.
- No CGO: chromedp speaks the Chrome DevTools protocol over a local websocket.
  Requires a Chromium-family browser on the machine (Chrome or Edge; auto-detected,
  overridable via `CHROMEDP_BROWSER`).

## Contract

- **Session hygiene**: cookies passed in are set for the target host (and the
  cookie's own domain). Callers must restrict the target to the portal hosts —
  the CLI's `debug render` enforces this with the same host guard as
  `debug fetch`. Never render arbitrary URLs with the session attached.
- **Dev-only surface**: consumed by the `debug render` command; deliberately not
  mirrored in the MCP surface. If a production capability is built on rendering
  (e.g. a participants scraper), it graduates into `internal/portal` behind a
  service method, and the alignment rule applies.
- **Determinism**: rendering depends on the live page; tests that render run only
  when a browser is present and use local `httptest` servers, never the portal.
