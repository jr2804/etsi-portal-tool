# DOX — internal/scraper

## Purpose

Headless browser (chromedp) scraping for the ETSI portal.
Used when the REST API payload format is unknown or the
SPA-rendered DOM is the only reliable data source.

## Ownership

| Responsibility | Owned by |
|----------------|----------|
| Browser lifecycle (launch, context, cleanup) | `scraper.Browser` |
| Meeting list extraction from SPA DOM | `scraper.Scraper` |

## Local Contracts

- **Chrome binary path** resolved in order:
  1. `ETSI_CHROME_BIN` env var
  2. Playwright default: `~/.cache/ms-playwright/chromium-<ver>/chrome-linux64/chrome`
  3. Common locations: `chromium-browser`, `google-chrome`, `chromium`
- **Headless mode:** Always headless (`chromedp.ExecAllocatorOptions` with `--headless=new`).
- **Timeout:** 30s default for page load; 10s for element wait.
- **Authentication:** The scraper loads the page with existing cookies.
  Login credentials must be provided separately (the portal client handles auth).
- **SPA version:** The meetings SPA renders `<li class="meetingInList">` for each meeting.
  The scraper parses this structure, which is more stable than the obfuscated API.
- **Dependency:** `github.com/chromedp/chromedp` — pure Go CDP client.
  Binary requirement: a Chrome/Chromium-compatible browser at runtime.

## Work Guidance

- The scraper supplements the REST API client — not a replacement.
- REST API calls should be preferred when the payload format is known.
- The scraper is a fallback activated by the `--browser` CLI flag or when
  the REST API returns 400.

## Verification

- `go vet ./internal/scraper/...` — no issues.
- `go build ./internal/scraper/...` — must compile without errors.
- Integration test requires a running ETSI portal session.
