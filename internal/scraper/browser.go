// Package scraper provides headless browser scraping for the ETSI portal.
//
// It uses chromedp (Chrome DevTools Protocol in pure Go) to load the
// SPA-rendered meetings page and extract structured meeting data from
// the DOM. This is needed because the Meetings.svc/GetMeetings REST API
// payload format is obfuscated in the minified webpack bundle.
package scraper

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// PortalBase is the ETSI portal root URL.
const PortalBase = "https://portal.etsi.org"

// DefaultChromePaths are checked in order when locating the Chrome binary.
var DefaultChromePaths = []string{
	// Playwright Chromium (most common on dev machines)
	"~/.cache/ms-playwright/chromium-1223/chrome-linux64/chrome",
	"~/.cache/ms-playwright/chromium_headless_shell-1223/chrome-linux64/chrome",
	// Common system installs
	"chromium-browser",
	"chromium",
	"google-chrome",
	"google-chrome-stable",
	"chrome",
}

// Browser wraps a chromedp context for headless portal scraping.
type Browser struct {
	chromeBin string
	allocCtx  context.Context
	cancel    context.CancelFunc
}

// ChromeBin resolves the Chrome/Chromium binary path.
// Priority: ETSI_CHROME_BIN env var > Playwright cache > PATH.
func ChromeBin() (string, error) {
	if bin := os.Getenv("ETSI_CHROME_BIN"); bin != "" {
		if _, err := os.Stat(bin); err == nil {
			return bin, nil
		}
		if p, err := exec.LookPath(bin); err == nil {
			return p, nil
		}
		return "", fmt.Errorf("ETSI_CHROME_BIN=%s: %w", bin, os.ErrNotExist)
	}

	for _, p := range DefaultChromePaths {
		expanded := p
		if strings.HasPrefix(p, "~/") {
			home, _ := os.UserHomeDir()
			expanded = filepath.Join(home, p[2:])
		}
		if fi, err := os.Stat(expanded); err == nil && !fi.IsDir() {
			return expanded, nil
		}
		if !strings.Contains(p, "/") {
			if fp, err := exec.LookPath(p); err == nil {
				return fp, nil
			}
		}
	}

	return "", fmt.Errorf("no Chrome/Chromium binary found; set ETSI_CHROME_BIN or install Playwright Chromium")
}

// NewBrowser creates a new headless browser instance.
func NewBrowser() (*Browser, error) {
	bin, err := ChromeBin()
	if err != nil {
		return nil, err
	}

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(bin),
		chromedp.Flag("headless", "new"),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("window-size", "1280,1024"),
	)

	allocCtx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)

	return &Browser{
		chromeBin: bin,
		allocCtx:  allocCtx,
		cancel:    cancel,
	}, nil
}

// NewContext creates a new chromedp browsing context with an optional timeout.
func (b *Browser) NewContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := chromedp.NewContext(b.allocCtx)
	if timeout > 0 {
		return context.WithTimeout(ctx, timeout)
	}
	return ctx, cancel
}

// Close releases the browser allocator resources.
func (b *Browser) Close() {
	if b.cancel != nil {
		b.cancel()
	}
}

// ChromeBinary returns the resolved Chrome binary path.
func (b *Browser) ChromeBinary() string {
	return b.chromeBin
}
