// Package scraper renders JavaScript-driven portal pages in a headless
// Chromium-family browser and reports both the resulting DOM and every network
// request the page made.
//
// It exists because a growing share of the ETSI portal is served as an SPA shell:
// the HTML the server sends contains no data, and the payload arrives through
// XHR/fetch calls that only run in a browser. Rendering the page once reveals the
// data endpoint, after which the portal client can usually call it directly — the
// browser is the discovery tool, not the runtime.
//
// No CGO: chromedp drives the browser through the Chrome DevTools protocol.
package scraper

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// Options configures a render pass.
type Options struct {
	// ExecPath overrides the browser binary; when empty the first Chromium-family
	// browser found by FindBrowser is used.
	ExecPath string
	// Settle is extra time after the load event for late XHR round trips and the
	// rendering they trigger. Two seconds catches most SPAs.
	Settle time.Duration
	// Timeout bounds the whole pass including browser start. Defaults to 30s.
	Timeout time.Duration
}

// Result is what a render pass produced.
type Result struct {
	// HTML is the document's outerHTML after JavaScript ran.
	HTML string
	// Requests lists every URL the page requested while loading — deduplicated,
	// in first-seen order, and including the XHR/fetch calls the data comes from,
	// which is how an SPA's JSON API is discovered.
	Requests []string
}

// browserCandidates are the usual install locations of Chromium-family browsers,
// in preference order (Chrome first, then the preinstalled Edge on Windows).
var browserCandidates = []string{
	`C:\Program Files\Google\Chrome\Application\chrome.exe`,
	`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
	`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
	"/usr/bin/google-chrome",
	"/usr/bin/chromium",
	"/usr/bin/chromium-browser",
	"/usr/bin/microsoft-edge",
	"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
}

// FindBrowser returns a Chromium-family browser binary, ok=false when none is
// installed. The CHROMEDP_BROWSER environment variable overrides the search,
// matching chromedp's own convention.
func FindBrowser() (string, bool) {
	if p := os.Getenv("CHROMEDP_BROWSER"); p != "" {
		return p, true
	}
	for _, p := range browserCandidates {
		if _, err := os.Stat(p); err == nil {
			return p, true
		}
	}
	return "", false
}

// Render loads pageURL in a headless browser with the given cookies set, waits
// for the load event plus opts.Settle, and returns the rendered DOM together with
// the requests the page made. Cookies are set for their own domain (the session
// store scopes portal cookies across the SSO domain, so one session authenticates
// docbox as well).
func Render(ctx context.Context, pageURL string, cookies []*http.Cookie, opts Options) (*Result, error) {
	execPath := opts.ExecPath
	if execPath == "" {
		p, ok := FindBrowser()
		if !ok {
			return nil, fmt.Errorf("no Chromium-family browser found (install one or set CHROMEDP_BROWSER)")
		}
		execPath = p
	}
	if opts.Timeout == 0 {
		opts.Timeout = 30 * time.Second
	}
	if opts.Settle == 0 {
		opts.Settle = 2 * time.Second
	}

	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	allocCtx, allocCancel := chromedp.NewExecAllocator(ctx,
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.Headless,
		chromedp.DisableGPU,
		chromedp.Flag("hide-scrollbars", true),
		chromedp.ExecPath(execPath),
	)
	defer allocCancel()

	browserCtx, browserCancel := chromedp.NewContext(allocCtx)
	defer browserCancel()

	// Subscribe BEFORE navigating — the subscription starts when Events returns
	// (and, as the first operation, lazily starts the browser — the reliable path
	// on Edge here; an explicit upfront Navigate failed to start) — and range
	// concurrently like the chromedp docs/tests do, treating the end-of-context
	// error as the terminator. A subscription that races the navigation captures
	// nothing (tried, lost events). Do NOT cancel the browser context explicitly
	// to "stop" the pump: chromedp v0.21.0's allocator then panics with "close of
	// closed channel" at teardown — the deferred cancels are the only teardown.
	events := chromedp.Events(browserCtx, network.RequestWillBeSent)
	var mu sync.Mutex
	var requests []string
	seen := map[string]bool{}
	go func() {
		for ev, err := range events {
			if err != nil {
				return
			}
			u := ev.Request.URL
			if u == "" {
				continue
			}
			mu.Lock()
			if !seen[u] {
				seen[u] = true
				requests = append(requests, u)
			}
			mu.Unlock()
		}
	}()

	// Cookies first: one rejected cookie (expired, host-only mismatch) must not
	// abort the pass — the page decides what it needs.
	for _, c := range cookies {
		domain := c.Domain
		if domain == "" {
			domain = hostOf(pageURL)
		}
		params := network.SetCookieParams{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   domain,
			Path:     "/",
			HTTPOnly: &c.HttpOnly,
			Secure:   &c.Secure,
		}
		if _, err := chromedp.Call(browserCtx, network.SetCookie, params); err != nil {
			continue
		}
	}

	// The network domain must be enabled before its events flow; without this the
	// request capture stays empty while everything else works.
	if _, err := chromedp.Call(browserCtx, network.Enable, network.EnableParams{}); err != nil {
		return nil, fmt.Errorf("enabling the network domain: %w", err)
	}

	if err := chromedp.Do(browserCtx,
		chromedp.Navigate(pageURL),
		chromedp.WaitReady("body"),
		chromedp.Sleep(opts.Settle),
	); err != nil {
		return nil, fmt.Errorf("rendering %s: %w", pageURL, err)
	}

	html, err := chromedp.Run(browserCtx, chromedp.OuterHTML("html"))
	if err != nil {
		return nil, fmt.Errorf("reading the rendered DOM: %w", err)
	}

	// Give the event pump a moment to collect late round trips, then snapshot
	// the request list. The deferred cancels (browser, allocator, timeout) tear
	// everything down after the return; cancelling here instead panics inside
	// chromedp's allocator (double close).
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	return &Result{HTML: html, Requests: requests}, nil
}

// hostOf returns a URL's host without the port, for cookie domains.
func hostOf(raw string) string {
	s := raw
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, ":"); i >= 0 {
		s = s[:i]
	}
	return s
}

// SortedRequests returns the observed requests sorted, for stable output.
func (r *Result) SortedRequests() []string {
	out := append([]string(nil), r.Requests...)
	sort.Strings(out)
	return out
}
