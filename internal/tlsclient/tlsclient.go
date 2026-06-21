// Package tlsclient provides HTTP clients with browser TLS fingerprint
// impersonation using SURF (github.com/enetx/surf).
//
// ETSI's portal rate-limits non-browser TLS fingerprints. SURF wraps uTLS
// and handles HTTP/2 properly (unlike raw uTLS + Go's net/http), producing
// a standard *http.Client that looks like Chrome at the wire level.
package tlsclient

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"

	"github.com/enetx/surf"
)

// NewChromeClient creates a standard *http.Client whose TLS handshake and
// HTTP/2 SETTINGS frames impersonate Chrome 145. The client has a fresh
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

	builder := surf.NewClient().Builder()

	switch imp {
	case ImpersonateFirefox:
		builder = builder.Impersonate().Firefox()
	default:
		builder = builder.Impersonate().Chrome()
	}

	result := builder.Build()
	if result.IsErr() {
		return nil, fmt.Errorf("building SURF client: %w", result.Err())
	}

	surfClient := result.Ok()
	std := surfClient.Std()
	std.Jar = jar
	return std, nil
}
