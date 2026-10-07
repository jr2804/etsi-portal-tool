package tlsclient

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func req(t *testing.T, raw string) *http.Request {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parsing %q: %v", raw, err)
	}
	return &http.Request{URL: u}
}

// The portal's login redirect is the fingerprint of a stale session: it must be
// reported as its own error class (with an actionable hint), not as a transport
// failure. The observed shape is plain http with a doubled slash.
func TestCheckRedirectReportsLoginRedirect(t *testing.T) {
	err := checkRedirect(
		req(t, "http://portal.etsi.org//LoginRedirection.aspx?ReturnUrl=%2fngppapp%2fContributionCreation.aspx"),
		[]*http.Request{req(t, "https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=338667")},
	)
	if err == nil {
		t.Fatal("expected an error for a login redirect")
	}
	if !errors.Is(err, ErrLoginRedirect) {
		t.Errorf("err = %v, want it to wrap ErrLoginRedirect", err)
	}
	if !strings.Contains(err.Error(), "auth login") {
		t.Errorf("err = %v, want an actionable `auth login` hint", err)
	}
}

// The fingerprinted transport speaks https only: a downgrade redirect is
// refused with a clear message rather than an "unsupported scheme" error from
// deep inside the transport.
func TestCheckRedirectRefusesNonHTTPS(t *testing.T) {
	err := checkRedirect(req(t, "http://portal.etsi.org/ngppapp/Other.aspx"), nil)
	if err == nil || !strings.Contains(err.Error(), "https only") {
		t.Fatalf("err = %v, want an https-only refusal", err)
	}
}

func TestCheckRedirectAllowsPlainHTTPSAndCapsHops(t *testing.T) {
	if err := checkRedirect(req(t, "https://portal.etsi.org/ngppapp/Other.aspx"), nil); err != nil {
		t.Errorf("https redirect rejected: %v", err)
	}

	via := make([]*http.Request, 10)
	err := checkRedirect(req(t, "https://portal.etsi.org/ngppapp/Other.aspx"), via)
	if err == nil || !strings.Contains(err.Error(), "10 redirects") {
		t.Errorf("err = %v, want a redirect-loop cap", err)
	}
}
