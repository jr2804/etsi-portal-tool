// Package tlsclient provides an http.Transport that uses uTLS to impersonate
// real browser TLS fingerprints, bypassing TLS-fingerprint-based blocking.
//
// ETSI's portal and corporate WAFs distinguish between browsers and
// programmatic clients by analysing the TLS ClientHello. Go's default
// crypto/tls has a distinctive fingerprint that gets rate-limited or blocked.
// uTLS replaces the handshake with an exact reproduction of Chrome/Firefox.
package tlsclient

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"time"

	utls "github.com/refraction-networking/utls"
)

// NewChromeTransport creates an http.Transport that impersonates Chrome's
// TLS fingerprint.
func NewChromeTransport() *http.Transport {
	return newTransport(utls.HelloChrome_Auto)
}

// NewFirefoxTransport creates an http.Transport that impersonates Firefox.
func NewFirefoxTransport() *http.Transport {
	return newTransport(utls.HelloFirefox_Auto)
}

func newTransport(helloID utls.ClientHelloID) *http.Transport {
	d := &tlsDialer{helloID: helloID}
	return &http.Transport{
		DialTLSContext:        d.DialTLSContext,
		ForceAttemptHTTP2:     false, // uTLS + HTTP/2 needs extra wiring; HTTP/1.1 works
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

type tlsDialer struct {
	helloID utls.ClientHelloID
}

func (d *tlsDialer) DialTLSContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("splitting address: %w", err)
	}

	rawConn, err := (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, network, addr)
	if err != nil {
		return nil, fmt.Errorf("dialing TCP: %w", err)
	}

	config := &utls.Config{
		ServerName:         host,
		InsecureSkipVerify: false,
	}

	tlsConn := utls.UClient(rawConn, config, d.helloID)

	// Override the ALPN extension in the ClientHello to only offer http/1.1.
	// Chrome's fingerprint includes h2 in ALPN; the server negotiates h2, but
	// Go's net/http can't use HTTP/2 with a custom DialTLSContext because
	// utls.UConn is not *tls.Conn. Removing h2 from ALPN forces HTTP/1.1.
	if err := tlsConn.BuildHandshakeState(); err == nil {
		for _, ext := range tlsConn.Extensions {
			if alpn, ok := ext.(*utls.ALPNExtension); ok {
				alpn.AlpnProtocols = []string{"http/1.1"}
			}
		}
	}

	if err := tlsConn.HandshakeContext(ctx); err != nil {
		rawConn.Close()
		return nil, fmt.Errorf("uTLS handshake: %w", err)
	}

	return tlsConn, nil
}

// NewClient creates an http.Client with a Chrome-impersonating transport.
func NewClient() (*http.Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("creating cookie jar: %w", err)
	}
	return &http.Client{
		Transport: NewChromeTransport(),
		Jar:       jar,
		Timeout:   30 * time.Second,
	}, nil
}

// Ensure tls.Config is referenced for potential future use.
var _ = tls.Config{}
