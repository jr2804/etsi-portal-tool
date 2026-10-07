package portal

import (
	"net/http"
	"strings"
	"testing"
)

// Login must not accept a session the portal never authenticated: the login
// endpoint can answer 200 while IsLoggedIn still says false (a WAF handshake that
// did not run, throttling, or credentials the portal rejects without an error
// status). Without the confirmation every later fetch fails with a login redirect
// and the real cause stays hidden — which is exactly what a report run hit.
func TestLoginConfirmsSession(t *testing.T) {
	newClient := func(t *testing.T, loggedIn string) *Client {
		t.Helper()
		mux := http.NewServeMux()
		// Catch-all: the warmup page, the credential POST and the ASP cookie fetch
		// all answer 200 with a harmless body.
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("ok"))
		})
		mux.HandleFunc("/webservices/Rest/Meetings.svc/IsLoggedIn", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(loggedIn))
		})
		return newTestPortalClient(t, mux)
	}

	failing := newClient(t, "false")
	err := failing.Login("user", "pw")
	if err == nil {
		t.Fatal("Login accepted a session that was never established")
	}
	if !strings.Contains(err.Error(), "did not establish a session") {
		t.Errorf("err = %v, want it to name the unconfirmed session", err)
	}

	honest := newClient(t, "true")
	if err := honest.Login("user", "pw"); err != nil {
		t.Fatalf("Login against an authenticating portal: %v", err)
	}
}

// IsLoggedIn keeps its "not an error" semantics for callers that ask politely.
func TestIsLoggedInReportsFalseWithoutError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("/webservices/Rest/Meetings.svc/IsLoggedIn", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("false"))
	})
	client := newTestPortalClient(t, mux)

	ok, err := client.Meetings().IsLoggedIn()
	if err != nil {
		t.Fatalf("IsLoggedIn returned an error for a plain false: %v", err)
	}
	if ok {
		t.Error("IsLoggedIn reported true for a session the portal denies")
	}
}
