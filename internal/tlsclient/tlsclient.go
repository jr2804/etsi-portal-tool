// Package tlsclient provides HTTP clients with browser TLS fingerprint
// impersonation using bogdanfinn/tls-client.
//
// ETSI's portal rate-limits non-browser TLS fingerprints. tls-client wraps
// utls and handles HTTP/2 settings properly, producing a wire image that
// looks like a real browser (ClientHello + SETTINGS frames + header order).
//
// The library speaks its own forked HTTP types (bogdanfinn/fhttp), so this
// package exposes a standard *http.Client via a RoundTripper adapter: the
// rest of the codebase keeps using plain net/http, while every connection
// underneath carries the browser fingerprint. Cookie handling and redirect
// following stay at the net/http layer; tls-client only does transport work.
package tlsclient

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	fhttp "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
)

// Profile-matching User-Agents. tls-client does NOT set a User-Agent on its
// own — sending a fingerprinted ClientHello without a matching UA is itself
// a bot signal, so the adapter injects the UA when the caller did not set
// one. Keep these in sync with the profiles passed to newClient.
const (
	chromeUA  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0.0.0 Safari/537.36"
	firefoxUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:135.0) Gecko/20100101 Firefox/135.0"
)

// NewChromeClient creates a standard *http.Client whose TLS handshake and
// HTTP/2 SETTINGS frames impersonate Chrome 150. The client has a fresh
// cookie jar and follows redirects (needed to capture .DOTNETNUKE from
// the 302 response during login).
func NewChromeClient() (*http.Client, error) {
	return newClient(ImpersonateChrome)
}

// NewFirefoxClient creates a standard *http.Client impersonating Firefox.
// Use this when the Chrome fingerprint is rate-limited by the target.
func NewFirefoxClient() (*http.Client, error) {
	return newClient(ImpersonateFirefox)
}

type impersonation int

const (
	ImpersonateChrome impersonation = iota
	ImpersonateFirefox
)

func newClient(imp impersonation) (*http.Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("creating cookie jar: %w", err)
	}

	var profile profiles.ClientProfile
	var userAgent string
	switch imp {
	case ImpersonateFirefox:
		profile = profiles.Firefox_135
		userAgent = firefoxUA
	default:
		profile = profiles.Chrome_150
		userAgent = chromeUA
	}

	inner, err := tls_client.NewHttpClient(tls_client.NewNoopLogger(),
		tls_client.WithTimeoutSeconds(60),
		tls_client.WithClientProfile(profile),
		// One hop per Do call: the outer standard client owns redirect
		// handling and cookie re-sending (same behavior as the old SURF
		// client via .Std()).
		tls_client.WithNotFollowRedirects(),
	)
	if err != nil {
		return nil, fmt.Errorf("building tls-client: %w", err)
	}

	return &http.Client{
		Transport:     &fingerprintTransport{client: inner, userAgent: userAgent},
		Jar:           jar,
		Timeout:       90 * time.Second,
		CheckRedirect: checkRedirect,
	}, nil
}

// checkRedirect is the client's redirect policy.
//
// The portal answers an unauthenticated request for a protected page with a
// redirect to its login page, emitted as a plain-http URL with a doubled slash
// (http://portal.etsi.org//LoginRedirection.aspx). Following it is both
// impossible for the fingerprinted transport and pointless: the answer is
// "authenticate again". Reporting it as its own error class makes a stale session
// self-diagnosing instead of surfacing as a transport error.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if isLoginRedirect(req.URL) {
		return fmt.Errorf("%w: the portal redirected to %s — the session is not (or no longer) authenticated; run `auth login` for this profile",
			ErrLoginRedirect, req.URL.Path)
	}
	if req.URL.Scheme != "https" {
		return fmt.Errorf("refusing to follow a %s:// redirect to %s: the fingerprinted transport speaks https only",
			req.URL.Scheme, req.URL.Host)
	}
	if len(via) >= 10 {
		return fmt.Errorf("stopped after 10 redirects")
	}
	return nil
}

// ErrLoginRedirect reports that the portal answered with its login redirect:
// the request was not authenticated. Callers match it with errors.Is.
var ErrLoginRedirect = errors.New("portal session not authenticated (login redirect)")

// isLoginRedirect reports whether a redirect target is the portal's login
// redirection page.
func isLoginRedirect(u *url.URL) bool {
	return strings.Contains(strings.ToLower(u.Path), "loginredirection.aspx")
}

// fingerprintTransport adapts tls-client (fhttp fork types) to the standard
// net/http RoundTripper interface. Requests are converted in, responses out;
// bodies and contexts pass through unchanged.
type fingerprintTransport struct {
	client    tls_client.HttpClient
	userAgent string
}

// RoundTrip implements http.RoundTripper.
func (t *fingerprintTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	fReq, err := fhttp.NewRequestWithContext(req.Context(), req.Method, req.URL.String(), req.Body)
	if err != nil {
		return nil, fmt.Errorf("building fingerprinted request: %w", err)
	}
	fReq.ContentLength = req.ContentLength

	// Copy headers (both Header types share canonicalization rules).
	for k, vv := range req.Header {
		if len(vv) == 0 {
			continue
		}
		cp := make([]string, len(vv))
		copy(cp, vv)
		fReq.Header[k] = cp
	}

	// UA consistency: a fingerprinted ClientHello with no User-Agent (or a
	// mismatched one) is a bot signal. Inject the profile-matching UA when
	// the caller left it empty.
	if fReq.Header.Get("User-Agent") == "" {
		fReq.Header.Set("User-Agent", t.userAgent)
	}

	fResp, err := t.client.Do(fReq)
	if err != nil {
		return nil, fmt.Errorf("fingerprinted request to %s: %w", req.URL.Host, err)
	}

	// Convert response; Body passes through (caller closes it).
	resp := &http.Response{
		Status:        fResp.Status,
		StatusCode:    fResp.StatusCode,
		Proto:         fResp.Proto,
		ProtoMajor:    fResp.ProtoMajor,
		ProtoMinor:    fResp.ProtoMinor,
		Header:        make(http.Header, len(fResp.Header)),
		Body:          fResp.Body,
		ContentLength: fResp.ContentLength,
		Request:       req,
	}
	for k, vv := range fResp.Header {
		if len(vv) == 0 {
			continue
		}
		cp := make([]string, len(vv))
		copy(cp, vv)
		resp.Header[k] = cp
	}
	return resp, nil
}

// CloseIdleConnections implements the http.Client transport idle-connection
// hook so the inner tls-client releases its pooled connections on shutdown.
func (t *fingerprintTransport) CloseIdleConnections() {
	t.client.CloseIdleConnections()
}
