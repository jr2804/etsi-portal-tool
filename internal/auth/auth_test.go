package auth

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// portalTransport rewrites requests to portal.etsi.org to point at a test
// server, while preserving the original URL for the cookie jar (so cookies
// are stored/retrieved as if they belong to the real portal domain).
type portalTransport struct {
	target *url.URL
	parent http.RoundTripper
}

func (t *portalTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	saved := req.URL
	rewritten := *saved
	rewritten.Scheme = t.target.Scheme
	rewritten.Host = t.target.Host
	req.URL = &rewritten

	resp, err := t.parent.RoundTrip(req)

	req.URL = saved // restore for the cookie jar
	return resp, err
}

// newAuthTestServer creates an httptest.Server with handlers simulating the
// ETSI portal auth flow and returns the server + an auth.Client wired to it.
func newAuthTestServer(t *testing.T) (*httptest.Server, *Client) {
	t.Helper()
	mux := http.NewServeMux()

	// Warmup page — establishes ASP.NET session.
	mux.HandleFunc("/login.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "ASP.NET_SessionId=warmup123; path=/")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("<html><body>Login page</body></html>"))
	})

	// Login EOL handler.
	mux.HandleFunc("/ETSIPages/LoginEOL.ashx", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("Content-type") != "application/json; charset=UTF-8" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
		var payload map[string]string
		if err := json.Unmarshal(body, &payload); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		// Trigger failure via a sentinel password.
		if payload["password"] == "bad" {
			w.Write([]byte("Failed"))
			return
		}
		// Success: 302 redirect to success.txt (followed by Go's client).
		http.Redirect(w, r, "/success.txt", http.StatusFound)
	})

	mux.HandleFunc("/success.txt", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// Classic ASP page — picks up ASPSESSIONID cookie.
	mux.HandleFunc("/Portal_Pub/form1.asp", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "ASPSESSIONID=asp456; path=/")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("<html>ASP form</html>"))
	})

	// Session verification endpoint.
	mux.HandleFunc("/webservices/Rest/Meetings.svc/IsLoggedIn", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("true"))
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	srvURL, _ := url.Parse(srv.URL)
	jar, _ := cookiejar.New(nil)

	client := &Client{
		HTTP: &http.Client{
			Transport: &portalTransport{
				target: srvURL,
				parent: http.DefaultTransport,
			},
			Jar: jar,
		},
		UserAgent: DefaultUserAgent,
	}
	return srv, client
}

// newAuthTestClient creates a minimal Client wired to a test server without
// a server with a dedicated handler map. Pass a handler function for cases
// where you need per-test control over the mock behaviour.
func newAuthTestClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	srvURL, _ := url.Parse(srv.URL)
	jar, _ := cookiejar.New(nil)

	return &Client{
		HTTP: &http.Client{
			Transport: &portalTransport{
				target: srvURL,
				parent: http.DefaultTransport,
			},
			Jar: jar,
		},
		UserAgent: DefaultUserAgent,
	}
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

// The post-login Classic ASP fetch must stay committee-agnostic: it exists only
// to make the server issue an ASPSESSIONID* cookie, and it used to carry an STQ
// work-item query string (?tbid=275&SubTB=275,634&Alone=1), which pinned one
// committee into every login on every platform.
func TestLoginSessionCookieFetchIsCommitteeAgnostic(t *testing.T) {
	var paths []string
	mux := http.NewServeMux()
	record := func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		w.Header().Set("Set-Cookie", "ASPSESSIONIDTEST=abc; path=/")
		_, _ = w.Write([]byte("ok"))
	}
	mux.HandleFunc("/login.aspx", record)
	mux.HandleFunc("/ETSIPages/LoginEOL.ashx", record)
	mux.HandleFunc("/Portal_Pub/form1.asp", record)

	srv := httptest.NewServer(mux)
	defer srv.Close()

	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	client := &Client{
		HTTP:      &http.Client{Transport: &portalTransport{target: target, parent: http.DefaultTransport}, Jar: jar},
		UserAgent: "test-agent",
	}

	if err := client.Login("user", "pw"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cookieFetch := ""
	for _, p := range paths {
		if strings.HasPrefix(p, "/Portal_Pub/form1.asp") {
			cookieFetch = p
		}
	}
	if cookieFetch == "" {
		t.Fatalf("no Classic ASP cookie fetch happened (requests: %v)", paths)
	}
	if cookieFetch != "/Portal_Pub/form1.asp" {
		t.Errorf("cookie fetch = %q, want exactly /Portal_Pub/form1.asp with no query", cookieFetch)
	}
	for _, forbidden := range []string{"tbid", "SubTB", "MeetingID", "?"} {
		if strings.Contains(sessionCookieURL, forbidden) {
			t.Errorf("sessionCookieURL %q contains %q — it must stay committee-agnostic", sessionCookieURL, forbidden)
		}
	}
}

func TestNewClient(t *testing.T) {
	// NewClient uses SURF to build the transport. We can't easily intercept
	// that, but we can at least verify it doesn't error and returns a usable client.
	c, err := NewClient()
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if c == nil {
		t.Fatal("NewClient returned nil")
	}
	if c.HTTP == nil {
		t.Error("HTTP client is nil")
	}
}

func TestLoginSuccess(t *testing.T) {
	_, client := newAuthTestServer(t)

	if err := client.Login("user", "pass"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if client.Username != "user" {
		t.Errorf("Username = %q, want %q", client.Username, "user")
	}

	// Should have cookies from warmup, login redirect, and auth page.
	cookies := client.Cookies()
	if len(cookies) == 0 {
		t.Fatal("no cookies after login")
	}

	hasASPNET := false
	hasASPSESSION := false
	for _, c := range cookies {
		if c.Name == "ASP.NET_SessionId" {
			hasASPNET = true
		}
		if c.Name == "ASPSESSIONID" {
			hasASPSESSION = true
		}
	}
	if !hasASPNET {
		t.Error("ASP.NET_SessionId cookie not found after login")
	}
	if !hasASPSESSION {
		t.Error("ASPSESSIONID cookie not found after login")
	}
}

func TestLoginFailed(t *testing.T) {
	_, client := newAuthTestServer(t)

	err := client.Login("user", "bad")
	if err != ErrInvalidCredentials {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
}

func TestErrInvalidCredentialsSentinel(t *testing.T) {
	if ErrInvalidCredentials.Error() == "" {
		t.Fatal("ErrInvalidCredentials has empty message")
	}
}

func TestVerifySession(t *testing.T) {
	_, client := newAuthTestServer(t)

	// Pre-populate a minimal session so VerifySession can run.
	if err := client.Login("user", "pass"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	if err := client.VerifySession(); err != nil {
		t.Fatalf("VerifySession: %v", err)
	}
}

func TestVerifySessionUnauthenticated(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/IsLoggedIn", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("false"))
	})
	client := newAuthTestClient(t, mux)

	// Pre-populate dummy cookies so warmup doesn't create other side effects.
	u, _ := url.Parse(PortalBase)
	client.HTTP.Jar.SetCookies(u, []*http.Cookie{{Name: "dummy", Value: "x"}})

	err := client.VerifySession()
	if err == nil {
		t.Fatal("expected error for unauthenticated session")
	}
}

func TestImportCookies(t *testing.T) {
	_, client := newAuthTestServer(t)

	header := ".ASPXAUTH=ticket123; ASPSESSIONID=sess456; ASP.NET_SessionId=abc"
	if err := client.ImportCookies(header); err != nil {
		t.Fatalf("ImportCookies: %v", err)
	}

	cookies := client.Cookies()
	if len(cookies) == 0 {
		t.Fatal("no cookies after import")
	}

	m := make(map[string]string)
	for _, c := range cookies {
		m[c.Name] = c.Value
	}
	if m[".ASPXAUTH"] != "ticket123" {
		t.Errorf(".ASPXAUTH = %q, want %q", m[".ASPXAUTH"], "ticket123")
	}
}

func TestImportCookiesEmpty(t *testing.T) {
	_, client := newAuthTestServer(t)

	err := client.ImportCookies("")
	if err == nil {
		t.Fatal("expected error for empty cookie header")
	}
}

func TestSetUserAgent(t *testing.T) {
	_, client := newAuthTestServer(t)
	req, _ := http.NewRequest("GET", "https://portal.etsi.org/", nil)

	// With empty UserAgent (default), SetUserAgent should do nothing.
	req.Header.Set("User-Agent", "existing")
	client.SetUserAgent(req)
	if req.Header.Get("User-Agent") != "existing" {
		t.Error("SetUserAgent should not overwrite when UserAgent is empty")
	}

	// With non-empty UserAgent, it should set the header.
	client.UserAgent = "TestAgent/1.0"
	client.SetUserAgent(req)
	if req.Header.Get("User-Agent") != "TestAgent/1.0" {
		t.Errorf("User-Agent = %q, want %q", req.Header.Get("User-Agent"), "TestAgent/1.0")
	}
}

func TestCookies(t *testing.T) {
	_, client := newAuthTestServer(t)

	u, _ := url.Parse(PortalBase)
	client.HTTP.Jar.SetCookies(u, []*http.Cookie{
		{Name: "a", Value: "1"},
		{Name: "b", Value: "2"},
	})

	cookies := client.Cookies()
	if len(cookies) != 2 {
		t.Fatalf("expected 2 cookies, got %d", len(cookies))
	}
}

func TestWarmupErrorNonFatal(t *testing.T) {
	// Set up a server that returns an error for warmup.
	callCount := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/login.aspx", func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusInternalServerError)
	})
	mux.HandleFunc("/ETSIPages/LoginEOL.ashx", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/success.txt", http.StatusFound)
	})
	mux.HandleFunc("/success.txt", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/Portal_Pub/form1.asp", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	client := newAuthTestClient(t, mux)
	// Login should succeed even though warmup returns 500 (error is swallowed).
	if err := client.Login("user", "pass"); err != nil {
		t.Fatalf("Login despite warmup error: %v", err)
	}
	if callCount == 0 {
		t.Error("warmup was never called")
	}
}

func TestDiagnoseSession(t *testing.T) {
	mux := http.NewServeMux()

	// Warmup — tb.aspx (DiagnoseSession uses WarmupURL, not LoginURL).
	mux.HandleFunc("/tb.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "ASP.NET_SessionId=diag; path=/")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("<html>EOLUsername</html>"))
	})

	mux.HandleFunc("/ETSIPages/LoginEOL.ashx", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		// Check whether it's a "bad" password for failure test.
		if strings.Contains(string(body), `"bad"`) {
			w.Write([]byte("Failed"))
			return
		}
		http.Redirect(w, r, "/success.txt", http.StatusFound)
	})
	mux.HandleFunc("/success.txt", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/Portal_Pub/form1.asp", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "ASPSESSIONID=diag; path=/")
		w.Write([]byte("<html></html>"))
	})

	client := newAuthTestClient(t, mux)

	t.Run("successful login report", func(t *testing.T) {
		report, err := client.DiagnoseSession("user", "pass")
		if err != nil {
			t.Fatalf("DiagnoseSession: %v", err)
		}
		if !strings.Contains(report, "=== STEP 1:") {
			t.Error("report missing STEP 1 header")
		}
		if !strings.Contains(report, "=== STEP 4:") {
			t.Error("report missing STEP 4 header")
		}
		if !strings.Contains(report, ".DOTNETNUKE present:") {
			t.Error("report missing .DOTNETNUKE check")
		}
		if !strings.Contains(report, "Session authenticated:") {
			t.Error("report missing session authenticated check")
		}
	})

	t.Run("failed login report", func(t *testing.T) {
		report, err := client.DiagnoseSession("user", "bad")
		if err != nil {
			t.Fatalf("DiagnoseSession (bad): %v", err)
		}
		if !strings.Contains(report, "LOGIN FAILED") {
			t.Error("report missing LOGIN FAILED marker for bad credentials")
		}
	})
}

func TestTruncate(t *testing.T) {
	if s := truncate("hello", 10); s != "hello" {
		t.Errorf("truncate short: got %q", s)
	}
	if s := truncate("hello world", 5); s != "hello…" {
		t.Errorf("truncate long: got %q", s)
	}
}
