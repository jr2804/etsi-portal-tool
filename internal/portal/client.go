// Package portal client — wraps auth.Client and provides ETSI portal API.
package portal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/auth"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/session"
)

// Client is a high-level ETSI portal client.
// It wraps an authenticated auth.Client for API calls.
type Client struct {
	auth *auth.Client
	sess *session.Store
}

// NewClient creates a portal client for profile, trying to restore a cached
// session first. If no session is cached, the client is unauthenticated —
// call Login() or ImportCookies() before making API calls.
func NewClient(profile string) (*Client, error) {
	a, err := auth.NewClient()
	if err != nil {
		return nil, fmt.Errorf("creating auth client: %w", err)
	}

	s, err := session.NewStore(profile)
	if err != nil {
		return nil, fmt.Errorf("creating session store: %w", err)
	}

	// Try to load cached session.
	if s.Exists() {
		if err := s.Load(a.HTTP.Jar, auth.PortalBase); err == nil {
			// Session loaded — optionally verify it's still valid.
			// Caller should check with VerifySession() if needed.
		}
	}

	return &Client{auth: a, sess: s}, nil
}

// Login authenticates against the ETSI portal with the given credentials.
// Login authenticates against the portal and then confirms the session.
//
// The confirmation matters: the portal's login endpoint can answer 200 while the
// session stays unauthenticated (a WAF handshake that did not run, throttling, or
// credentials it rejects without an error status). Without this check the caller
// proceeds happily and every later fetch fails with a login redirect instead of
// naming the real cause.
func (c *Client) Login(username, password string) error {
	if err := c.auth.Login(username, password); err != nil {
		return err
	}
	if err := c.VerifySession(); err != nil {
		return fmt.Errorf("login did not establish a session: %w", err)
	}
	return nil
}

// ImportCookies imports a browser Cookie header into the session.
func (c *Client) ImportCookies(cookieHeader string) error {
	return c.auth.ImportCookies(cookieHeader)
}

// Meetings returns the MeetingService for this client.
func (c *Client) Meetings() *MeetingService {
	return &MeetingService{client: c}
}

// Documents returns the DocumentService for this client.
func (c *Client) Documents() *DocumentService {
	return &DocumentService{client: c}
}

// WorkItems returns the WorkItemService for this client.
func (c *Client) WorkItems() *WorkItemService {
	return &WorkItemService{client: c}
}

// Participants returns the ParticipantService for this client. The participants
// endpoint is authenticated; the caller must ensure the session is logged in
// (e.g. via Login or by reloading a valid cached session) before calling List.
func (c *Client) Participants() *ParticipantService {
	return &ParticipantService{client: c}
}

// VerifySession checks if the current session is still valid.
func (c *Client) VerifySession() error {
	return c.auth.VerifySession()
}

// SaveSession persists the current session cookies to disk.
func (c *Client) SaveSession() error {
	return c.sess.Save(c.auth.HTTP.Jar, auth.PortalBase)
}

// Close flushes any pending state. Currently a no-op.
func (c *Client) Close() error {
	return nil
}

// AuthClient returns the underlying auth client (for direct use if needed).
func (c *Client) AuthClient() *auth.Client {
	return c.auth
}

// authURL builds a full URL for a portal API path.
func (c *Client) authURL(path string) string {
	return auth.PortalBase + path
}

// doGet performs an authenticated GET, returning the response body.
func (c *Client) doGet(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	c.auth.SetUserAgent(req)
	req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")

	resp, err := c.auth.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20)) // 10MB max
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("GET %s: HTTP %d: %s", url, resp.StatusCode, truncate(string(body), 200))
	}
	return body, nil
}

// doPostJSON performs an authenticated POST with JSON body, returning the response body.
func (c *Client) doPostJSON(url string, payload interface{}) ([]byte, error) {
	// A nil payload posts no body at all — some endpoints (GetPermissions) take
	// none, and the portal's own SPA calls them bare.
	var reqBody io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshalling payload: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequest(http.MethodPost, url, reqBody)
	if err != nil {
		return nil, err
	}
	c.auth.SetUserAgent(req)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	}
	req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")

	resp, err := c.auth.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("POST %s: %w", url, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("POST %s: HTTP %d: %s", url, resp.StatusCode, truncate(string(body), 200))
	}
	return body, nil
}

// doGetHTML performs an authenticated GET returning the raw HTML body.
func (c *Client) doGetHTML(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	c.auth.SetUserAgent(req)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := c.auth.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)
	}
	return body, nil
}

// SetUserAgent sets the User-Agent header on outgoing requests (delegates to auth).
func (c *Client) SetUserAgent(req *http.Request) {
	c.auth.SetUserAgent(req)
}

// newGetRequest creates a GET request with standard headers set.
func (c *Client) newGetRequest(url string) (*http.Request, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	c.SetUserAgent(req)
	return req, nil
}

// readResponse reads the full response body (with a 10 MB limit).
func readResponse(resp *http.Response) ([]byte, error) {
	return io.ReadAll(io.LimitReader(resp.Body, 10<<20))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
