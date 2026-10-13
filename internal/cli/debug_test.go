package cli

import (
	"io"
	"net/http"
	"testing"
)

// buildDebugRequest must keep the cookie-bearing session on the two portal hosts and
// only switch to POST when a body is given — the RE aid is safe because of the first
// rule, and useful because of the second (the directory search is POST-only).
func TestBuildDebugRequest(t *testing.T) {
	get, err := buildDebugRequest("https://portal.etsi.org/webapp/TelDir/TelDirectory.asp", "", "")
	if err != nil {
		t.Fatalf("GET request: %v", err)
	}
	if get.Method != http.MethodGet || get.Body != nil {
		t.Errorf("method/body = %s/%v, want GET with no body", get.Method, get.Body)
	}

	post, err := buildDebugRequest("https://portal.etsi.org/webapp/TelDir/TelDirectory.asp", "LastName=pabst&Organization=", "")
	if err != nil {
		t.Fatalf("POST request: %v", err)
	}
	if post.Method != http.MethodPost {
		t.Errorf("method = %s, want POST when --data is given", post.Method)
	}
	if ct := post.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
		t.Errorf("Content-Type = %q, want the form default", ct)
	}
	body, err := io.ReadAll(post.Body)
	if err != nil || string(body) != "LastName=pabst&Organization=" {
		t.Errorf("body = %q (%v), want the given form data", body, err)
	}

	explicit, err := buildDebugRequest("https://portal.etsi.org/x", `{"a":1}`, "application/json")
	if err != nil {
		t.Fatalf("explicit content type: %v", err)
	}
	if ct := explicit.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want the explicit one", ct)
	}
}

// The debug fetch exists to inspect portal pages with the profile's session, so it
// must never send those cookies to another host — the guard is the whole reason the
// command is safe to keep in the binary.
func TestDebugFetchHostGuard(t *testing.T) {
	allowed := []string{
		"https://portal.etsi.org/webapp/MeetingManagement/MeetingParticipants.asp?MeetingId=84544",
		"https://portal.etsi.org/",
		"https://docbox.etsi.org/STQ/STQ/",
		"https://PORTAL.ETSI.ORG/x",
	}
	for _, u := range allowed {
		if err := checkDebugFetchHost(u); err != nil {
			t.Errorf("checkDebugFetchHost(%q) = %v, want nil", u, err)
		}
	}

	rejected := []string{
		"http://portal.etsi.org/plain",
		"https://portal.etsi.org.evil.example/x",
		"https://evil.example/portal.etsi.org",
		"https://example.com/",
		"file:///etc/passwd",
		"",
	}
	for _, u := range rejected {
		if err := checkDebugFetchHost(u); err == nil {
			t.Errorf("checkDebugFetchHost(%q) = nil, want a refusal (cookies must not leave the portal)", u)
		}
	}
}
