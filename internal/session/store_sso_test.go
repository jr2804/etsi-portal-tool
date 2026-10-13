package session

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	t.Setenv(config.EnvHome, t.TempDir())
	s, err := NewStore("test")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return s
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("url.Parse(%q): %v", raw, err)
	}
	return u
}

// The session is one SSO session spanning portal.etsi.org and docbox.etsi.org, but
// Go's cookiejar never reports Domain on the cookies it hands out — so a session
// saved naively came back host-only for the portal, and docbox refused every
// restored session while a fresh login worked. Save must pin the SSO domain.
func TestSavePinsSSODomain(t *testing.T) {
	store := newTestStore(t)
	jar, _ := cookiejar.New(nil)
	jar.SetCookies(mustURL(t, "https://portal.etsi.org/"), []*http.Cookie{
		{Name: ".DOTNETNUKE", Value: "ticket", Path: "/"},
	})

	if err := store.Save(jar, "https://portal.etsi.org"); err != nil {
		t.Fatalf("Save: %v", err)
	}

	raw, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatalf("reading session file: %v", err)
	}
	var entries []cookieEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatalf("parsing session file: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if entries[0].Domain != ".etsi.org" || entries[0].Path != "/" {
		t.Errorf("domain/path = %q/%q, want .etsi.org and /", entries[0].Domain, entries[0].Path)
	}
}

// Load must repair legacy session files (cookies saved without a domain) the same
// way: scoped to the SSO domain, so the cookies travel to docbox too.
func TestLoadBackfillsLegacySessionFile(t *testing.T) {
	store := newTestStore(t)
	legacy := `[{"name":".DOTNETNUKE","value":"ticket"},{"name":"ASPSESSIONIDABC","value":"s"}]`
	if err := os.WriteFile(store.path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}

	jar, _ := cookiejar.New(nil)
	if err := store.Load(jar, "https://portal.etsi.org"); err != nil {
		t.Fatalf("Load: %v", err)
	}

	for _, host := range []string{"https://portal.etsi.org/", "https://docbox.etsi.org/STQ/STQ/"} {
		var names []string
		for _, c := range jar.Cookies(mustURL(t, host)) {
			names = append(names, c.Name)
		}
		if len(names) < 2 {
			t.Errorf("cookies for %s = %v, want the session on both SSO hosts", host, names)
		}
	}
}

// A docbox-issued cookie must survive a restart as well, so Save collects from
// both hosts of the SSO domain.
func TestSaveCollectsDocboxCookies(t *testing.T) {
	store := newTestStore(t)
	jar, _ := cookiejar.New(nil)
	jar.SetCookies(mustURL(t, "https://portal.etsi.org/"), []*http.Cookie{{Name: ".DOTNETNUKE", Value: "p"}})
	jar.SetCookies(mustURL(t, "https://docbox.etsi.org/"), []*http.Cookie{{Name: "ASPSESSIONIDDOCBOX", Value: "d"}})

	if err := store.Save(jar, "https://portal.etsi.org"); err != nil {
		t.Fatalf("Save: %v", err)
	}

	raw, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatal(err)
	}
	var entries []cookieEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, e := range entries {
		found[e.Name] = true
	}
	if !found[".DOTNETNUKE"] || !found["ASPSESSIONIDDOCBOX"] {
		t.Errorf("session file = %v, want cookies from both SSO hosts", found)
	}
}

// End to end: whatever a live session held must reach both hosts after a
// save/load round trip through the file.
func TestSessionRoundTripServesBothHosts(t *testing.T) {
	store := newTestStore(t)
	fresh, _ := cookiejar.New(nil)
	fresh.SetCookies(mustURL(t, "https://portal.etsi.org/"), []*http.Cookie{
		{Name: ".DOTNETNUKE", Value: "ticket", Path: "/"},
	})
	if err := store.Save(fresh, "https://portal.etsi.org"); err != nil {
		t.Fatalf("Save: %v", err)
	}

	restored, _ := cookiejar.New(nil)
	if err := store.Load(restored, "https://portal.etsi.org"); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(restored.Cookies(mustURL(t, "https://docbox.etsi.org/STQ/STQ/05-CONTRIBUTIONS/"))) == 0 {
		t.Error("restored session carries no cookies for docbox — downloads would be refused")
	}
}

// Sanity for the file's privacy: the auth tickets live 0600 in the profile dir.
// Windows does not map Unix file modes, so the guarantee is checked where it
// exists.
func TestSessionFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix file modes are not represented on Windows")
	}
	store := newTestStore(t)
	jar, _ := cookiejar.New(nil)
	jar.SetCookies(mustURL(t, "https://portal.etsi.org/"), []*http.Cookie{{Name: "x", Value: "y"}})
	if err := store.Save(jar, "https://portal.etsi.org"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(filepath.Dir(store.path), "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("session file mode = %v, want 0600", info.Mode().Perm())
	}
}
