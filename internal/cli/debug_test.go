package cli

import "testing"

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
