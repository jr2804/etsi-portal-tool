package session

import (
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	s := &Store{path: filepath.Join(dir, "session.json")}

	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse("https://portal.etsi.org")
	jar.SetCookies(u, []*http.Cookie{
		{Name: "session", Value: "abc123"},
		{Name: ".ASPXAUTH", Value: "ticket123"},
	})

	if err := s.Save(jar, "https://portal.etsi.org"); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Verify file exists and is nonempty.
	info, err := os.Stat(s.path)
	if err != nil {
		t.Fatalf("Stat saved file: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("saved session file is empty")
	}

	// Load into a fresh jar.
	jar2, _ := cookiejar.New(nil)
	if err := s.Load(jar2, "https://portal.etsi.org"); err != nil {
		t.Fatalf("Load: %v", err)
	}

	loaded := jar2.Cookies(u)
	if len(loaded) != 2 {
		t.Fatalf("expected 2 cookies, got %d", len(loaded))
	}

	m := make(map[string]string)
	for _, c := range loaded {
		m[c.Name] = c.Value
	}
	if m["session"] != "abc123" {
		t.Errorf("session cookie = %q, want %q", m["session"], "abc123")
	}
	if m[".ASPXAUTH"] != "ticket123" {
		t.Errorf(".ASPXAUTH cookie = %q, want %q", m[".ASPXAUTH"], "ticket123")
	}
}

func TestStoreLoadNonexistent(t *testing.T) {
	dir := t.TempDir()
	s := &Store{path: filepath.Join(dir, "nosession.json")}

	jar, _ := cookiejar.New(nil)
	err := s.Load(jar, "https://portal.etsi.org")
	if err != nil {
		t.Fatalf("Load on nonexistent file should return nil, got: %v", err)
	}
}

func TestStoreClear(t *testing.T) {
	dir := t.TempDir()
	s := &Store{path: filepath.Join(dir, "session.json")}

	// Create a session file.
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse("https://portal.etsi.org")
	jar.SetCookies(u, []*http.Cookie{{Name: "x", Value: "y"}})
	if err := s.Save(jar, "https://portal.etsi.org"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !s.Exists() {
		t.Fatal("Exists() should be true after save")
	}

	if err := s.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if s.Exists() {
		t.Fatal("Exists() should be false after clear")
	}
}

func TestStoreClearNonexistent(t *testing.T) {
	dir := t.TempDir()
	s := &Store{path: filepath.Join(dir, "nosession.json")}
	if err := s.Clear(); err != nil {
		t.Fatalf("Clear on nonexistent file should return nil, got: %v", err)
	}
}

func TestStoreExists(t *testing.T) {
	dir := t.TempDir()
	s := &Store{path: filepath.Join(dir, "session.json")}

	if s.Exists() {
		t.Fatal("Exists() should be false before save")
	}

	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse("https://portal.etsi.org")
	jar.SetCookies(u, []*http.Cookie{{Name: "x", Value: "y"}})
	if err := s.Save(jar, "https://portal.etsi.org"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !s.Exists() {
		t.Fatal("Exists() should be true after save")
	}
}
