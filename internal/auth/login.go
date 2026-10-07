// Package auth handles ETSI portal authentication.
//
// ETSI and 3GPP share the same EOL (ETSI Online) login system via
// /ETSIPages/LoginEOL.ashx. The auth flow:
//
//  1. (Optional) GET the portal landing page to establish session cookies.
//  2. POST a JSON body {"username":..., "password":...} to LoginEOL.ashx
//     with Content-type: application/json; charset=UTF-8.
//     The server replies with empty body on success or "Failed" on bad creds.
//
// Reverse-engineered from the portal's own login() JS handler at
// portal.etsi.org/tb.aspx (the one bound to EOLPassword's onkeydown=Enter).
//
// Some corporate networks may have their login attempts rejected by
// ETSI-side IP throttling/lockout even with valid credentials. As a fallback,
// users may import session cookies captured from a successful browser login
// (see ImportCookies / "etsi-portal-tool login --cookies").
package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/tlsclient"
)

const (
	// PortalBase is the ETSI portal root.
	PortalBase = "https://portal.etsi.org"
	// LoginEndpoint is the EOL login handler (JSON POST).
	LoginEndpoint = PortalBase + "/ETSIPages/LoginEOL.ashx"
	// LoginURL is the dedicated login page that establishes the ASP.NET session.
	// The 3gpp-crawler warms up against this page (not a content page) before
	// posting credentials — it sets session cookies that the login handler ties
	// authentication to.
	LoginURL = PortalBase + "/login.aspx"
	// WarmupURL is a page that establishes the ASP.NET session cookies.
	WarmupURL = PortalBase + "/tb.aspx"
	// DefaultUserAgent is empty — SURF sets the correct UA for the chosen
	// impersonation profile (Chrome or Firefox). Do NOT override it or the
	// TLS/UA mismatch will trigger bot detection.
	DefaultUserAgent = ""
)

// ErrInvalidCredentials is returned when the server replies with "Failed".
// Note: ETSI may also return Failed when the account is temporarily locked
// after repeated failed attempts (typically clears in 15-30 min) or when the
// source IP is rate-limited — not necessarily a wrong password.
var ErrInvalidCredentials = errors.New("ETSI portal rejected login (\"Failed\" — bad credentials, account lockout, or IP rate limit)")

// Client is an authenticated HTTP client for the ETSI portal.
// Its cookie jar carries the session across requests.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	Username  string
}

// NewClient creates an unauthenticated client with a fresh cookie jar.
//
// The HTTP transport uses SURF to impersonate Chrome's TLS fingerprint AND
// HTTP/2 settings, bypassing the TLS-fingerprint-based blocking that ETSI
// applies to Go's default crypto/tls ClientHello. Without this, the login
// POST returns "Failed" from corporate IPs even with correct credentials.
func NewClient() (*Client, error) {
	httpClient, err := tlsclient.NewFirefoxClient()
	if err != nil {
		return nil, fmt.Errorf("creating Firefox-impersonating HTTP client: %w", err)
	}
	return &Client{
		HTTP:      httpClient,
		UserAgent: DefaultUserAgent,
	}, nil
}

// Login performs the EOL authentication flow against the portal.
// On success, the Client's cookie jar holds session cookies usable for
// subsequent authenticated requests.
func (c *Client) Login(username, password string) error {
	// Step 1: warmup GET to establish session cookies.
	// This is critical — the login handler ties auth to the session created
	// by this initial page load (same as the browser loading tb.aspx).
	if err := c.warmup(); err != nil {
		_ = err // non-fatal
	}

	// Step 2: POST credentials as JSON to LoginEOL.ashx.
	payload, err := json.Marshal(map[string]string{
		"username": username,
		"password": password,
	})
	if err != nil {
		return fmt.Errorf("marshalling login payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, LoginEndpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("building login request: %w", err)
	}
	c.SetUserAgent(req)
	req.Header.Set("Content-type", "application/json; charset=UTF-8")
	req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Origin", PortalBase)
	req.Header.Set("Referer", LoginURL)
	c.SetUserAgent(req)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("posting login: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return fmt.Errorf("reading login response: %w", err)
	}
	bodyStr := strings.TrimSpace(string(body))

	// EOL convention: "Failed" body → bad credentials / lockout / rate limit.
	if strings.EqualFold(bodyStr, "failed") {
		return ErrInvalidCredentials
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("unexpected status %d: %s", resp.StatusCode, truncate(bodyStr, 200))
	}

	// Step 3: The login POST marks the session as authenticated server-side
	// but does NOT set the .ASPXAUTH cookie. The browser's login() JS calls
	// location.reload() after success, which triggers a GET that picks up the
	// Forms Authentication cookie. We replicate that here.
	if err := c.fetchAuthCookie(); err != nil {
		return fmt.Errorf("fetching auth cookie after login: %w", err)
	}

	c.Username = username
	return nil
}

// sessionCookieURL is the Classic ASP page fetched after the credential POST to
// complete the cookie chain: fetching it makes the server issue an ASPSESSIONID*
// cookie. It must stay committee-agnostic — it used to carry an STQ work-item
// query string, which pinned one committee into every login.
const sessionCookieURL = PortalBase + "/Portal_Pub/form1.asp"

// fetchAuthCookie completes the authentication chain after the login POST.
//
// The login POST sets .DOTNETNUKE (DNN auth ticket) via a 302 redirect.
// However, the ETSI portal also uses Classic ASP components that need their
// own session cookies (ASPSESSIONID*). Loading a Classic ASP page (normally
// loaded as an iframe during a full page load) establishes these sessions.
func (c *Client) fetchAuthCookie() error {
	// Load a Classic ASP page to pick up ASPSESSIONID* cookies. The page carries
	// no query string on purpose: verified anonymously on 2026-10-07 that
	// /Portal_Pub/form1.asp sets ASPSESSIONID by itself, so the committee
	// parameters it used to carry (?tbid=275&SubTB=275,634&Alone=1) only baked
	// one committee into every login. The directory matters — each ASP
	// application path issues its own ASPSESSIONID* cookie, and Portal_Pub is
	// the one the pages this tool uses are served from.
	aspURL := sessionCookieURL
	req, err := http.NewRequest(http.MethodGet, aspURL, nil)
	if err != nil {
		return err
	}
	c.SetUserAgent(req)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return nil
}

// ImportCookies populates the client's cookie jar from a browser-captured
// Cookie header string (e.g. "GItbid=275; ASPSESSIONIDxxx=...; .ASPXAUTH=...").
// Use this as a fallback when programmatic login is rate-limited.
func (c *Client) ImportCookies(cookieHeader string) error {
	u, err := url.Parse(PortalBase)
	if err != nil {
		return err
	}
	// Wrap in a fake request to leverage Go's parser.
	req := &http.Request{Header: http.Header{"Cookie": []string{cookieHeader}}}
	cookies := req.Cookies()
	if len(cookies) == 0 {
		return errors.New("no cookies parsed from header")
	}
	c.HTTP.Jar.SetCookies(u, cookies)
	return nil
}

// VerifySession does an authenticated GET against a protected endpoint to
// confirm the session is alive. Returns nil if the session is valid.
//
// IMPORTANT: Do NOT check for EOLUsername in the HTML — it is ALWAYS present
// in the page HTML, even when authenticated (the login form is hidden by
// CSS/JS). Instead, we call the REST API IsLoggedIn endpoint.
func (c *Client) VerifySession() error {
	req, err := http.NewRequest(http.MethodGet,
		PortalBase+"/webservices/Rest/Meetings.svc/IsLoggedIn?t="+fmt.Sprintf("%d", time.Now().UnixMilli()), nil)
	if err != nil {
		return err
	}
	c.SetUserAgent(req)
	req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("verify GET: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	bodyStr := strings.TrimSpace(string(body))

	// Accept raw "true", "<boolean ...>true</boolean>", or {"d": true} JSON.
	if bodyStr == "true" || strings.Contains(bodyStr, ">true<") || strings.Contains(bodyStr, `"d":true`) {
		return nil
	}
	return fmt.Errorf("session not authenticated (IsLoggedIn returned %q)", bodyStr)
}

// SetUserAgent sets the User-Agent header only if non-empty.
// When empty (default), SURF's impersonation provides the correct UA.
func (c *Client) SetUserAgent(req *http.Request) {
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
}

func (c *Client) warmup() error {
	req, err := http.NewRequest(http.MethodGet, LoginURL, nil)
	if err != nil {
		return err
	}
	c.SetUserAgent(req)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Accept-Encoding", "gzip, deflate, br")
	req.Header.Set("Connection", "keep-alive")
	req.Header.Set("Upgrade-Insecure-Requests", "1")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return nil
}

// Cookies returns the current cookies for the portal domain (debug aid).
func (c *Client) Cookies() []*http.Cookie {
	u, _ := url.Parse(PortalBase)
	return c.HTTP.Jar.Cookies(u)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
