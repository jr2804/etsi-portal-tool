// Package auth — session diagnostics with full HTTP wire logging.
package auth

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

// DiagnoseSession does a full login + follow-up GET and reports what happened.
// It checks whether the authenticated state persists across requests.
func (c *Client) DiagnoseSession(username, password string) (string, error) {
	var report strings.Builder

	// Step 1: Warmup
	report.WriteString("=== STEP 1: Warmup GET ===\n")
	warmupReq, _ := http.NewRequest(http.MethodGet, WarmupURL, nil)
	c.setBrowserHeaders(warmupReq, "navigate")
	warmupResp, err := c.HTTP.Do(warmupReq)
	if err != nil {
		return report.String(), fmt.Errorf("warmup: %w", err)
	}
	warmupBody, _ := io.ReadAll(io.LimitReader(warmupResp.Body, 1<<20))
	warmupResp.Body.Close()
	hasLoginFormWarmup := strings.Contains(string(warmupBody), "EOLUsername")
	report.WriteString(fmt.Sprintf("  Status: %d, BodyLen: %d, HasLoginForm: %v\n",
		warmupResp.StatusCode, len(warmupBody), hasLoginFormWarmup))

	// Print raw Set-Cookie headers from warmup
	report.WriteString("  Raw Set-Cookie headers:\n")
	for _, sc := range warmupResp.Header.Values("Set-Cookie") {
		report.WriteString(fmt.Sprintf("    %s\n", truncate(sc, 120)))
	}

	// Step 2: Login POST
	report.WriteString("\n=== STEP 2: Login POST ===\n")
	payload := fmt.Sprintf(`{"username":%q,"password":%q}`, username, password)
	req, _ := http.NewRequest(http.MethodPost, LoginEndpoint, strings.NewReader(payload))
	req.Header.Set("Content-type", "application/json; charset=UTF-8")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Origin", PortalBase)
	req.Header.Set("Referer", WarmupURL)
	req.Header.Set("User-Agent", c.UserAgent)
	// Browser-like XHR headers
	req.Header.Set("Sec-Fetch-Dest", "empty")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	report.WriteString("  Cookies sent with POST:\n")
	for _, ck := range c.Cookies() {
		v := ck.Value
		if len(v) > 30 {
			v = v[:30] + "…"
		}
		report.WriteString(fmt.Sprintf("    %s=%s\n", ck.Name, v))
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return report.String(), fmt.Errorf("login POST: %w", err)
	}
	loginBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	report.WriteString(fmt.Sprintf("  Status: %d, Body: %q\n", resp.StatusCode, string(loginBody)))

	// Print ALL raw Set-Cookie headers
	report.WriteString("  ALL raw response headers:\n")
	for k, vs := range resp.Header {
		for _, v := range vs {
			report.WriteString(fmt.Sprintf("    %s: %s\n", k, truncate(v, 120)))
		}
	}

	// Check if login succeeded
	if strings.EqualFold(strings.TrimSpace(string(loginBody)), "failed") {
		report.WriteString("\n*** LOGIN FAILED — rate limited or bad creds. Stop here. ***\n")
		return report.String(), nil
	}

	// Step 3: Follow-up GET with browser-like navigation headers
	report.WriteString("\n=== STEP 3: Follow-up GET (simulating location.reload) ===\n")
	req2, _ := http.NewRequest(http.MethodGet, WarmupURL, nil)
	// Match EXACTLY what a browser sends for location.reload()
	c.setBrowserHeaders(req2, "navigate")
	req2.Header.Set("Sec-Fetch-User", "?1")
	req2.Header.Set("Upgrade-Insecure-Requests", "1")
	req2.Header.Set("Cache-Control", "max-age=0")

	resp2, err := c.HTTP.Do(req2)
	if err != nil {
		return report.String(), fmt.Errorf("follow-up GET: %w", err)
	}
	followupBody, _ := io.ReadAll(io.LimitReader(resp2.Body, 1<<20))
	resp2.Body.Close()
	hasLoginFormAfter := strings.Contains(string(followupBody), "EOLUsername")
	report.WriteString(fmt.Sprintf("  Status: %d, BodyLen: %d\n", resp2.StatusCode, len(followupBody)))
	report.WriteString(fmt.Sprintf("  HasLoginForm: %v\n", hasLoginFormAfter))

	// Print Set-Cookie from follow-up
	report.WriteString("  Raw Set-Cookie headers from follow-up:\n")
	for _, sc := range resp2.Header.Values("Set-Cookie") {
		report.WriteString(fmt.Sprintf("    %s\n", truncate(sc, 120)))
	}

	// Step 4: Full cookie jar dump
	report.WriteString("\n=== STEP 4: All cookies in jar ===\n")
	for _, ck := range c.Cookies() {
		v := ck.Value
		if len(v) > 40 {
			v = v[:40] + "…"
		}
		report.WriteString(fmt.Sprintf("  %s=%s\n", ck.Name, v))
	}

	// Check if .DOTNETNUKE cookie is present (DNN auth ticket)
	hasDnn := false
	for _, ck := range c.Cookies() {
		if ck.Name == ".DOTNETNUKE" {
			hasDnn = true
		}
	}
	report.WriteString(fmt.Sprintf("\n  .DOTNETNUKE present: %v\n", hasDnn))
	report.WriteString(fmt.Sprintf("  Session authenticated: %v\n", !hasLoginFormAfter))

	if hasLoginFormAfter {
		// Extract a snippet around the login form to see what the page looks like
		idx := strings.Index(string(followupBody), "EOLUsername")
		if idx >= 0 {
			start := idx - 300
			if start < 0 {
				start = 0
			}
			end := idx + 200
			if end > len(followupBody) {
				end = len(followupBody)
			}
			report.WriteString("\n=== Context around login form ===\n")
			report.WriteString(string(followupBody[start:end]))
		}
	}

	return report.String(), nil
}

// setBrowserHeaders sets standard browser headers on a request.
func (c *Client) setBrowserHeaders(req *http.Request, mode string) {
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Sec-Fetch-Dest", "document")
	req.Header.Set("Sec-Fetch-Mode", mode)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
}
