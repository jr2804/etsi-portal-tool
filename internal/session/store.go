// Package session provides persistent cookie storage so the tool doesn't
// need to re-authenticate on every invocation.
//
// Cookies are stored as JSON in ~/.etsi-portal-tool/session.json.
// For production use with sensitive credentials, the session file should be
// protected by filesystem permissions (0600) — it contains auth tickets.
package session

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// Store manages persistent session cookies.
type Store struct {
	path string
}

// NewStore creates a session store at the default location
// (~/.etsi-portal-tool/session.json).
func NewStore() (*Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("getting home dir: %w", err)
	}
	dir := filepath.Join(home, ".etsi-portal-tool")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("creating config dir: %w", err)
	}
	return &Store{path: filepath.Join(dir, "session.json")}, nil
}

// cookieEntry is a serializable cookie representation.
type cookieEntry struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain,omitempty"`
	Path     string    `json:"path,omitempty"`
	Expires  time.Time `json:"expires,omitempty"`
	Secure   bool      `json:"secure,omitempty"`
	HttpOnly bool      `json:"httpOnly,omitempty"`
}

// Save serialises all cookies from the jar to the session file.
func (s *Store) Save(jar http.CookieJar, portalURL string) error {
	u, err := url.Parse(portalURL)
	if err != nil {
		return err
	}
	cookies := jar.Cookies(u)
	entries := make([]cookieEntry, len(cookies))
	for i, c := range cookies {
		entries[i] = cookieEntry{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Secure:   c.Secure,
			HttpOnly: c.HttpOnly,
		}
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0600)
}

// Load reads cookies from the session file and populates the jar.
// Returns nil if no session file exists (not an error).
func (s *Store) Load(jar http.CookieJar, portalURL string) error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // No saved session — fine
		}
		return err
	}
	var entries []cookieEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("parsing session file: %w", err)
	}

	u, err := url.Parse(portalURL)
	if err != nil {
		return err
	}

	cookies := make([]*http.Cookie, len(entries))
	for i, e := range entries {
		cookies[i] = &http.Cookie{
			Name:     e.Name,
			Value:    e.Value,
			Domain:   e.Domain,
			Path:     e.Path,
			Secure:   e.Secure,
			HttpOnly: e.HttpOnly,
		}
	}
	jar.SetCookies(u, cookies)
	return nil
}

// Clear removes the session file.
func (s *Store) Clear() error {
	err := os.Remove(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Exists returns true if a session file exists.
func (s *Store) Exists() bool {
	_, err := os.Stat(s.path)
	return err == nil
}
