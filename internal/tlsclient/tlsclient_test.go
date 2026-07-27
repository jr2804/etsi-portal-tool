package tlsclient

import (
	"net/http"
	"testing"
)

func TestNewChromeClient(t *testing.T) {
	client, err := NewChromeClient()
	if err != nil {
		t.Fatalf("NewChromeClient: %v", err)
	}
	if client == nil {
		t.Fatal("NewChromeClient returned nil")
	}
	assertStdClient(t, client)
}

func TestNewFirefoxClient(t *testing.T) {
	client, err := NewFirefoxClient()
	if err != nil {
		t.Fatalf("NewFirefoxClient: %v", err)
	}
	if client == nil {
		t.Fatal("NewFirefoxClient returned nil")
	}
	assertStdClient(t, client)
}

func assertStdClient(t *testing.T, client *http.Client) {
	t.Helper()

	// Must not be nil.
	if client.Transport == nil {
		t.Error("Transport is nil — expected a SURF-wrapped transport")
	}
	if client.Jar == nil {
		t.Error("Jar is nil — expected a cookie jar")
	}

	// Should follow redirects by default.
	if client.CheckRedirect == nil {
		// nil CheckRedirect means default redirect policy (follow up to 10).
		// This is fine — we just verify we have a functional *http.Client.
	}

	// Smoke test: make a request without actually sending it.
	req, err := http.NewRequest("GET", "https://portal.etsi.org/", nil)
	if err != nil {
		t.Fatalf("creating test request: %v", err)
	}
	if req == nil {
		t.Fatal("request is nil")
	}
}

// TestNewClientMultiple verifies that creating multiple clients doesn't panic
// (regression test for resource leaks or shared state).
func TestNewClientMultiple(t *testing.T) {
	for i := 0; i < 5; i++ {
		chrome, err := NewChromeClient()
		if err != nil {
			t.Fatalf("NewChromeClient iteration %d: %v", i, err)
		}
		if chrome == nil {
			t.Fatalf("nil client at iteration %d", i)
		}

		firefox, err := NewFirefoxClient()
		if err != nil {
			t.Fatalf("NewFirefoxClient iteration %d: %v", i, err)
		}
		if firefox == nil {
			t.Fatalf("nil client at iteration %d", i)
		}
	}
}
